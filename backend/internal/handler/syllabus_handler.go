package handler

import (
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"nexusedu/backend/internal/middleware"
	"nexusedu/backend/internal/model"
	"nexusedu/backend/internal/pkg/response"
	"nexusedu/backend/internal/pkg/storage"
	"nexusedu/backend/internal/pkg/syllabusimport"
	"nexusedu/backend/internal/service"
)

type SyllabusHandler struct {
	db    *gorm.DB
	store storage.Provider
}

func NewSyllabusHandler(db *gorm.DB, store storage.Provider) *SyllabusHandler {
	return &SyllabusHandler{db: db, store: store}
}

// GetTree returns the nested syllabus tree with mounted question counts & AI fallback counts per node.
func (h *SyllabusHandler) GetTree(c *gin.Context) {
	gradeID, _ := strconv.ParseInt(c.Query("grade_id"), 10, 64)
	subjectID, _ := strconv.ParseInt(c.Query("subject_id"), 10, 64)
	classTypeID, _ := strconv.ParseInt(c.Query("class_type_id"), 10, 64)

	q := h.db.Model(&model.EduSyllabusNode{})
	if gradeID > 0 {
		q = q.Where("grade_id = ?", gradeID)
	}
	if subjectID > 0 {
		q = q.Where("subject_id = ?", subjectID)
	}
	if classTypeID > 0 {
		q = q.Where("class_type_id = ?", classTypeID)
	}

	var nodes []model.EduSyllabusNode
	if err := q.Order("level ASC, sort_order ASC, id ASC").Find(&nodes).Error; err != nil {
		response.ServerError(c, "查询大纲树失败")
		return
	}

	// Count mounted questions and AI fallback links per node
	type nodeCount struct {
		NodeID          int64
		QuestionCount   int64
		AIFallbackCount int64
	}
	var counts []nodeCount
	_ = h.db.Table("exam_question_node_rel").
		Select("node_id, COUNT(*) AS question_count, SUM(CASE WHEN match_source = 'ai_fallback' THEN 1 ELSE 0 END) AS ai_fallback_count").
		Group("node_id").Scan(&counts).Error
	countMap := make(map[int64]nodeCount, len(counts))
	for _, ct := range counts {
		countMap[ct.NodeID] = ct
	}

	nodeMap := make(map[int64]*model.EduSyllabusNode, len(nodes))
	for i := range nodes {
		n := &nodes[i]
		if ct, ok := countMap[n.ID]; ok {
			n.QuestionCount = ct.QuestionCount
			n.AIFallbackCount = ct.AIFallbackCount
		}
		nodeMap[n.ID] = n
	}

	var roots []*model.EduSyllabusNode
	for i := range nodes {
		n := &nodes[i]
		if n.ParentID != nil {
			if p, ok := nodeMap[*n.ParentID]; ok {
				p.Children = append(p.Children, n)
				continue
			}
		}
		roots = append(roots, n)
	}
	if roots == nil {
		roots = []*model.EduSyllabusNode{}
	}
	response.OK(c, roots)
}

func (h *SyllabusHandler) CreateNode(c *gin.Context) {
	var req struct {
		GradeID     int64  `json:"grade_id" binding:"required"`
		SubjectID   int64  `json:"subject_id" binding:"required"`
		ClassTypeID int64  `json:"class_type_id" binding:"required"`
		ParentID    *int64 `json:"parent_id"`
		Name        string `json:"name" binding:"required"`
		Description string `json:"description"`
		SortOrder   int    `json:"sort_order"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请填写节点名称及所属年级/科目/班型")
		return
	}

	parentPath := "/"
	level := int16(1)
	if req.ParentID != nil && *req.ParentID > 0 {
		var parent model.EduSyllabusNode
		if err := h.db.First(&parent, *req.ParentID).Error; err != nil {
			response.BadRequest(c, "父节点不存在")
			return
		}
		parentPath = parent.Path
		level = parent.Level + 1
	}

	uid := middleware.CurrentUserID(c)
	node := model.EduSyllabusNode{
		GradeID:     req.GradeID,
		SubjectID:   req.SubjectID,
		ClassTypeID: req.ClassTypeID,
		ParentID:    req.ParentID,
		Level:       level,
		Name:        strings.TrimSpace(req.Name),
		Description: req.Description,
		SortOrder:   req.SortOrder,
		CreatedBy:   &uid,
	}
	if err := h.db.Create(&node).Error; err != nil {
		response.ServerError(c, "创建大纲节点失败")
		return
	}
	node.Path = fmt.Sprintf("%s%d/", parentPath, node.ID)
	_ = h.db.Model(&node).Update("path", node.Path).Error

	response.Created(c, node)
}

func (h *SyllabusHandler) UpdateNode(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	var node model.EduSyllabusNode
	if err := h.db.First(&node, id).Error; err != nil {
		response.NotFound(c, "节点不存在")
		return
	}
	var req struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		SortOrder   *int   `json:"sort_order"`
		ParentID    *int64 `json:"parent_id"`
		MoveToRoot  bool   `json:"move_to_root"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数无效")
		return
	}

	updates := map[string]any{}
	if strings.TrimSpace(req.Name) != "" {
		updates["name"] = strings.TrimSpace(req.Name)
	}
	updates["description"] = req.Description
	if req.SortOrder != nil {
		updates["sort_order"] = *req.SortOrder
	}

	// Reparent & rewrite subtree materialized paths if parent changed
	if req.MoveToRoot || (req.ParentID != nil && (node.ParentID == nil || *req.ParentID != *node.ParentID)) {
		oldPath := node.Path
		newParentPath := "/"
		newLevel := int16(1)
		var newParentID *int64

		if !req.MoveToRoot && req.ParentID != nil && *req.ParentID > 0 {
			if *req.ParentID == node.ID {
				response.BadRequest(c, "不能将节点移动到自身之下")
				return
			}
			var parent model.EduSyllabusNode
			if err := h.db.First(&parent, *req.ParentID).Error; err != nil {
				response.BadRequest(c, "目标父节点不存在")
				return
			}
			if strings.HasPrefix(parent.Path, oldPath) {
				response.BadRequest(c, "不能将节点移动到自己的子节点之下")
				return
			}
			newParentPath = parent.Path
			newLevel = parent.Level + 1
			newParentID = req.ParentID
		}

		newPath := fmt.Sprintf("%s%d/", newParentPath, node.ID)
		levelDiff := newLevel - node.Level
		updates["parent_id"] = newParentID
		updates["path"] = newPath
		updates["level"] = newLevel

		err := h.db.Transaction(func(tx *gorm.DB) error {
			if err := tx.Model(&node).Updates(updates).Error; err != nil {
				return err
			}
			if tx.Dialector.Name() == "mysql" {
				return tx.Exec(
					`UPDATE edu_syllabus_node SET path = CONCAT(?, SUBSTRING(path, ?)), level = level + ? WHERE path LIKE ? AND id <> ?`,
					newPath, len(oldPath)+1, levelDiff, oldPath+"%", node.ID,
				).Error
			}
			return tx.Exec(
				`UPDATE edu_syllabus_node SET path = CAST(? AS text) || SUBSTRING(path FROM CAST(? AS int)), level = level + CAST(? AS smallint) WHERE path LIKE ? AND id <> ?`,
				newPath, len(oldPath)+1, levelDiff, oldPath+"%", node.ID,
			).Error
		})
		if err != nil {
			response.ServerError(c, "移动节点失败")
			return
		}
		response.OK(c, gin.H{"id": id})
		return
	}

	if err := h.db.Model(&node).Updates(updates).Error; err != nil {
		response.ServerError(c, "更新节点失败")
		return
	}
	response.OK(c, gin.H{"id": id})
}

func (h *SyllabusHandler) DeleteNode(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	if err := h.db.Delete(&model.EduSyllabusNode{}, id).Error; err != nil {
		response.ServerError(c, "删除节点失败")
		return
	}
	response.OK(c, gin.H{"deleted": id})
}

// ImportPreview parses uploaded .md / .txt / .csv / .xlsx syllabus file and returns tree preview.
func (h *SyllabusHandler) ImportPreview(c *gin.Context) {
	file, header, err := c.Request.FormFile("file")
	if err != nil {
		// Also support raw markdown text paste via JSON/form
		if raw := c.PostForm("text"); strings.TrimSpace(raw) != "" {
			tree := syllabusimport.ParseMarkdown(raw)
			response.OK(c, gin.H{"nodes": tree})
			return
		}
		response.BadRequest(c, "请上传大纲文件（.xlsx / .csv / .md / .txt）或粘贴文本")
		return
	}
	defer file.Close()
	data, err := io.ReadAll(file)
	if err != nil {
		response.BadRequest(c, "读取文件失败")
		return
	}
	tree, err := syllabusimport.ParseFile(header.Filename, data)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.OK(c, gin.H{"filename": header.Filename, "nodes": tree})
}

// ImportConfirm persists the previewed tree under a specific Grade + Subject + ClassType.
func (h *SyllabusHandler) ImportConfirm(c *gin.Context) {
	var req struct {
		GradeID     int64                       `json:"grade_id" binding:"required"`
		SubjectID   int64                       `json:"subject_id" binding:"required"`
		ClassTypeID int64                       `json:"class_type_id" binding:"required"`
		ClearOld    bool                        `json:"clear_old"`
		Nodes       []*syllabusimport.DraftNode `json:"nodes" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数不完整")
		return
	}

	uid := middleware.CurrentUserID(c)
	createdCount := 0
	var deletedQuestions int64
	var keptLockedQuestions int64

	err := h.db.Transaction(func(tx *gorm.DB) error {
		if req.ClearOld {
			// 换了大纲后同步删除该年级+学科原有题库
			delCnt, keptCnt, err := service.PurgeQuestionBankForScope(tx, req.GradeID, req.SubjectID)
			if err != nil {
				return err
			}
			deletedQuestions = delCnt
			keptLockedQuestions = keptCnt

			if err := tx.Where("grade_id = ? AND subject_id = ? AND class_type_id = ?", req.GradeID, req.SubjectID, req.ClassTypeID).
				Delete(&model.EduSyllabusNode{}).Error; err != nil {
				return err
			}
		}

		var insertRec func(list []*syllabusimport.DraftNode, parentID *int64, parentPath string, level int16) error
		insertRec = func(list []*syllabusimport.DraftNode, parentID *int64, parentPath string, level int16) error {
			for idx, item := range list {
				if strings.TrimSpace(item.Name) == "" {
					continue
				}
				n := model.EduSyllabusNode{
					GradeID:     req.GradeID,
					SubjectID:   req.SubjectID,
					ClassTypeID: req.ClassTypeID,
					ParentID:    parentID,
					Level:       level,
					Name:        strings.TrimSpace(item.Name),
					Description: item.Description,
					SortOrder:   idx + 1,
					CreatedBy:   &uid,
				}
				if err := tx.Create(&n).Error; err != nil {
					return err
				}
				n.Path = fmt.Sprintf("%s%d/", parentPath, n.ID)
				if err := tx.Model(&n).Update("path", n.Path).Error; err != nil {
					return err
				}
				createdCount++
				if len(item.Children) > 0 {
					pid := n.ID
					if err := insertRec(item.Children, &pid, n.Path, level+1); err != nil {
						return err
					}
				}
			}
			return nil
		}
		return insertRec(req.Nodes, nil, "/", 1)
	})
	if err != nil {
		response.ServerError(c, "导入大纲入库失败: "+err.Error())
		return
	}
	response.Created(c, gin.H{
		"created_count":           createdCount,
		"deleted_questions_count": deletedQuestions,
		"kept_locked_questions":   keptLockedQuestions,
	})
}

// GetSyllabusImage fetches the original curriculum syllabus poster image for (grade_id, subject_id, class_type_id).
func (h *SyllabusHandler) GetSyllabusImage(c *gin.Context) {
	gradeID, _ := strconv.ParseInt(c.Query("grade_id"), 10, 64)
	subjectID, _ := strconv.ParseInt(c.Query("subject_id"), 10, 64)
	classTypeID, _ := strconv.ParseInt(c.Query("class_type_id"), 10, 64)
	if gradeID == 0 || subjectID == 0 || classTypeID == 0 {
		response.OK(c, nil)
		return
	}
	var img model.EduSyllabusImage
	if err := h.db.Where("grade_id = ? AND subject_id = ? AND class_type_id = ?", gradeID, subjectID, classTypeID).First(&img).Error; err != nil {
		response.OK(c, nil)
		return
	}
	response.OK(c, img)
}

// UploadSyllabusImage strictly accepts ONLY image files (PNG / JPG / WEBP / GIF) for the original curriculum syllabus poster.
func (h *SyllabusHandler) UploadSyllabusImage(c *gin.Context) {
	gradeID, _ := strconv.ParseInt(c.PostForm("grade_id"), 10, 64)
	subjectID, _ := strconv.ParseInt(c.PostForm("subject_id"), 10, 64)
	classTypeID, _ := strconv.ParseInt(c.PostForm("class_type_id"), 10, 64)
	if gradeID == 0 || subjectID == 0 || classTypeID == 0 {
		response.BadRequest(c, "请选择年级、科目与班型")
		return
	}
	file, header, err := c.Request.FormFile("file")
	if err != nil {
		response.BadRequest(c, "请选择原始课程大纲图片")
		return
	}
	defer file.Close()
	if header.Size > 15<<20 {
		response.BadRequest(c, "图片大小不能超过 15MB")
		return
	}
	ext := strings.ToLower(filepath.Ext(header.Filename))
	allowedExt := map[string]bool{".png": true, ".jpg": true, ".jpeg": true, ".webp": true, ".gif": true}
	if !allowedExt[ext] {
		response.BadRequest(c, "原始课程大纲仅支持上传图片格式（PNG / JPG / JPEG / WEBP）")
		return
	}
	data, err := io.ReadAll(file)
	if err != nil || len(data) == 0 {
		response.BadRequest(c, "读取图片失败")
		return
	}
	detectedMime := http.DetectContentType(data)
	if !strings.HasPrefix(detectedMime, "image/") {
		response.BadRequest(c, "文件内容不是合法图片，课程大纲仅支持上传图片文件")
		return
	}

	uid := middleware.CurrentUserID(c)
	asset, err := h.store.SaveBytes(h.db, header.Filename, detectedMime, data, &uid)
	if err != nil {
		response.ServerError(c, "保存大纲图片失败: "+err.Error())
		return
	}

	title := strings.TrimSpace(c.PostForm("title"))
	var existing model.EduSyllabusImage
	err = h.db.Where("grade_id = ? AND subject_id = ? AND class_type_id = ?", gradeID, subjectID, classTypeID).First(&existing).Error
	if err == nil {
		existing.ImageURL = asset.URL
		existing.AssetID = &asset.ID
		if title != "" {
			existing.Title = title
		}
		if err := h.db.Save(&existing).Error; err != nil {
			response.ServerError(c, "更新大纲图片记录失败")
			return
		}
		response.OK(c, existing)
		return
	}

	img := model.EduSyllabusImage{
		GradeID:     gradeID,
		SubjectID:   subjectID,
		ClassTypeID: classTypeID,
		ImageURL:    asset.URL,
		AssetID:     &asset.ID,
		Title:       title,
	}
	if err := h.db.Create(&img).Error; err != nil {
		response.ServerError(c, "保存大纲图片记录失败")
		return
	}
	response.Created(c, img)
}

// DeleteSyllabusImage removes the uploaded original syllabus image for a scope.
func (h *SyllabusHandler) DeleteSyllabusImage(c *gin.Context) {
	gradeID, _ := strconv.ParseInt(c.Query("grade_id"), 10, 64)
	subjectID, _ := strconv.ParseInt(c.Query("subject_id"), 10, 64)
	classTypeID, _ := strconv.ParseInt(c.Query("class_type_id"), 10, 64)
	if gradeID == 0 || subjectID == 0 || classTypeID == 0 {
		response.BadRequest(c, "参数不完整")
		return
	}
	_ = h.db.Where("grade_id = ? AND subject_id = ? AND class_type_id = ?", gradeID, subjectID, classTypeID).Delete(&model.EduSyllabusImage{}).Error
	response.OK(c, gin.H{"deleted": true})
}
