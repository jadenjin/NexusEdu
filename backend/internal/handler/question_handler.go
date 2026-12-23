package handler

import (
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"nexusedu/backend/internal/middleware"
	"nexusedu/backend/internal/model"
	"nexusedu/backend/internal/pkg/response"
	"nexusedu/backend/internal/service"
)

type QuestionHandler struct {
	db *gorm.DB
	ai *service.AIService
}

func NewQuestionHandler(db *gorm.DB, ai *service.AIService) *QuestionHandler {
	return &QuestionHandler{db: db, ai: ai}
}

func (h *QuestionHandler) List(c *gin.Context) {
	gradeID, _ := strconv.ParseInt(c.Query("grade_id"), 10, 64)
	subjectID, _ := strconv.ParseInt(c.Query("subject_id"), 10, 64)
	nodeID, _ := strconv.ParseInt(c.Query("node_id"), 10, 64)
	qType := strings.TrimSpace(c.Query("question_type"))
	source := strings.TrimSpace(c.Query("source"))
	keyword := strings.TrimSpace(c.Query("keyword"))
	onlyAIFallback := c.Query("ai_fallback") == "true"

	q := h.db.Model(&model.ExamQuestion{}).Where("exam_question.parent_id IS NULL")
	if gradeID > 0 {
		q = q.Where("exam_question.grade_id = ?", gradeID)
	}
	if subjectID > 0 {
		q = q.Where("exam_question.subject_id = ?", subjectID)
	}
	if qType != "" {
		q = q.Where("exam_question.question_type = ?", qType)
	}
	if source != "" {
		q = q.Where("exam_question.source = ?", source)
	}
	if keyword != "" {
		q = q.Where("LOWER(exam_question.stem_md) LIKE LOWER(?)", "%"+keyword+"%")
	}
	if nodeID > 0 {
		// Include questions bound to the node or any descendant node via materialized path
		var target model.EduSyllabusNode
		if h.db.First(&target, nodeID).Error == nil {
			q = q.Joins("JOIN exam_question_node_rel r ON r.question_id = exam_question.id").
				Joins("JOIN edu_syllabus_node n ON n.id = r.node_id").
				Where("n.path LIKE ?", target.Path+"%").
				Distinct("exam_question.*")
		}
	} else if onlyAIFallback {
		q = q.Joins("JOIN exam_question_node_rel r ON r.question_id = exam_question.id").
			Where("r.match_source = 'ai_fallback'").
			Distinct("exam_question.*")
	}

	var list []model.ExamQuestion
	if err := q.Order("exam_question.id DESC").Limit(100).Find(&list).Error; err != nil {
		response.ServerError(c, "查询题库失败")
		return
	}

	h.enrichQuestions(list)
	response.OK(c, list)
}

type QuestionInput struct {
	GradeID      int64           `json:"grade_id" binding:"required"`
	SubjectID    int64           `json:"subject_id" binding:"required"`
	QuestionType string          `json:"question_type" binding:"required"`
	DisplayType  string          `json:"display_type"`
	StemMD       string          `json:"stem_md" binding:"required"`
	AnswerMD     string          `json:"answer_md"`
	AnalysisMD   string          `json:"analysis_md"`
	ContentJSON  model.JSONMap   `json:"content_json"`
	AssetIDs     []int64         `json:"asset_ids"`
	DefaultScore   float64         `json:"default_score"`
	Difficulty     int16           `json:"difficulty"`
	KnowledgePoint string          `json:"knowledge_point"`
	NodeIDs        []int64         `json:"node_ids"`
	AutoClassify bool            `json:"auto_classify"`
	Children     []QuestionInput `json:"children"`
}

func (h *QuestionHandler) Create(c *gin.Context) {
	var req QuestionInput
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请完整填写题目内容")
		return
	}
	uid := middleware.CurrentUserID(c)
	q, err := h.saveQuestion(h.db, req, nil, &uid, "manual")
	if err != nil {
		response.ServerError(c, "保存题目失败: "+err.Error())
		return
	}
	list := []model.ExamQuestion{*q}
	h.enrichQuestions(list)
	response.Created(c, list[0])
}

func (h *QuestionHandler) Update(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	var req QuestionInput
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数无效")
		return
	}
	var existing model.ExamQuestion
	if err := h.db.First(&existing, id).Error; err != nil {
		response.NotFound(c, "题目不存在")
		return
	}

	assetIDs := req.AssetIDs
	if len(assetIDs) == 0 {
		assetIDs = service.ResolveAssetIDsFromText(h.db, req.StemMD+"\n"+req.AnswerMD+"\n"+req.AnalysisMD)
	}

	err := h.db.Transaction(func(tx *gorm.DB) error {
		updates := map[string]any{
			"question_type": req.QuestionType,
			"display_type":  req.DisplayType,
			"stem_md":       req.StemMD,
			"answer_md":     req.AnswerMD,
			"analysis_md":   req.AnalysisMD,
			"content_json":  req.ContentJSON,
			"asset_ids":     model.JSONInt64Array(assetIDs),
			"default_score": req.DefaultScore,
			"difficulty":    req.Difficulty,
			"need_review":   false,
		}
		if err := tx.Model(&existing).Updates(updates).Error; err != nil {
			return err
		}
		if req.NodeIDs != nil {
			if err := tx.Where("question_id = ?", id).Delete(&model.ExamQuestionNodeRel{}).Error; err != nil {
				return err
			}
			for _, nid := range req.NodeIDs {
				_ = tx.Create(&model.ExamQuestionNodeRel{
					QuestionID:  id,
					NodeID:      nid,
					MatchSource: "manual",
					IsVerified:  true,
				}).Error
			}
		}
		return nil
	})
	if err != nil {
		response.ServerError(c, "更新题目失败")
		return
	}
	response.OK(c, gin.H{"id": id})
}

func (h *QuestionHandler) Delete(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	if err := h.db.Delete(&model.ExamQuestion{}, id).Error; err != nil {
		response.BadRequest(c, "该题目已被试卷引用，无法直接删除")
		return
	}
	response.OK(c, gin.H{"deleted": id})
}

// AIClassify matches a question stem against all class-type syllabus nodes under Grade + Subject.
func (h *QuestionHandler) AIClassify(c *gin.Context) {
	var req struct {
		GradeID   int64  `json:"grade_id" binding:"required"`
		SubjectID int64  `json:"subject_id" binding:"required"`
		StemMD    string `json:"stem_md" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请提供年级、科目与题干")
		return
	}
	var nodes []model.EduSyllabusNode
	_ = h.db.Where("grade_id = ? AND subject_id = ?", req.GradeID, req.SubjectID).Find(&nodes).Error
	matches, source := h.ai.ClassifyQuestion(req.StemMD, nodes)
	response.OK(c, gin.H{"match_source": source, "matches": matches})
}

func (h *QuestionHandler) saveQuestion(tx *gorm.DB, req QuestionInput, parentID *int64, uid *int64, source string) (*model.ExamQuestion, error) {
	if req.DefaultScore <= 0 {
		req.DefaultScore = 5
	}
	if req.Difficulty <= 0 {
		req.Difficulty = 2
	}
	if req.ContentJSON == nil {
		req.ContentJSON = model.JSONMap{}
	}
	assetIDs := req.AssetIDs
	if len(assetIDs) == 0 {
		assetIDs = service.ResolveAssetIDsFromText(tx, req.StemMD+"\n"+req.AnswerMD+"\n"+req.AnalysisMD)
	}

	q := &model.ExamQuestion{
		GradeID:      req.GradeID,
		SubjectID:    req.SubjectID,
		ParentID:     parentID,
		QuestionType: req.QuestionType,
		DisplayType:  req.DisplayType,
		StemMD:       req.StemMD,
		AnswerMD:     req.AnswerMD,
		AnalysisMD:   req.AnalysisMD,
		ContentJSON:  req.ContentJSON,
		AssetIDs:     model.JSONInt64Array(assetIDs),
		DefaultScore: req.DefaultScore,
		Difficulty:   req.Difficulty,
		Source:       source,
		CreatedBy:    uid,
	}
	if err := tx.Create(q).Error; err != nil {
		return nil, err
	}

	// Bind syllabus nodes (manual or automatic + AI fallback)
	if len(req.NodeIDs) > 0 {
		for _, nid := range req.NodeIDs {
			_ = tx.Create(&model.ExamQuestionNodeRel{
				QuestionID:  q.ID,
				NodeID:      nid,
				MatchSource: "manual",
				IsVerified:  true,
			}).Error
		}
	} else if req.AutoClassify {
		var nodes []model.EduSyllabusNode
		_ = tx.Where("grade_id = ? AND subject_id = ?", req.GradeID, req.SubjectID).Find(&nodes).Error
		classifyText := req.StemMD
		if strings.TrimSpace(req.KnowledgePoint) != "" {
			classifyText = "【考点】" + req.KnowledgePoint + "\n" + req.StemMD
		}
		matches, matchSrc := h.ai.ClassifyQuestion(classifyText, nodes)
		for _, m := range matches {
			conf := m.Confidence
			_ = tx.Create(&model.ExamQuestionNodeRel{
				QuestionID:  q.ID,
				NodeID:      m.NodeID,
				MatchSource: matchSrc,
				Confidence:  &conf,
				IsVerified:  matchSrc != "ai_fallback",
			}).Error
		}
	}

	// Recursively persist sub-questions for composite parent questions
	if req.QuestionType == "composite" && len(req.Children) > 0 {
		pid := q.ID
		for idx, child := range req.Children {
			child.GradeID = req.GradeID
			child.SubjectID = req.SubjectID
			savedChild, err := h.saveQuestion(tx, child, &pid, uid, source)
			if err == nil {
				_ = tx.Model(savedChild).Update("sort_order", idx+1).Error
			}
		}
	}
	return q, nil
}

func (h *QuestionHandler) enrichQuestions(list []model.ExamQuestion) {
	if len(list) == 0 {
		return
	}
	ids := make([]int64, 0, len(list))
	for _, q := range list {
		ids = append(ids, q.ID)
	}

	// Load child questions for composite questions
	var children []model.ExamQuestion
	_ = h.db.Where("parent_id IN ?", ids).Order("sort_order ASC, id ASC").Find(&children).Error
	childMap := make(map[int64][]model.ExamQuestion)
	for _, ch := range children {
		if ch.ParentID != nil {
			childMap[*ch.ParentID] = append(childMap[*ch.ParentID], ch)
			ids = append(ids, ch.ID)
		}
	}

	// Load syllabus node bindings
	type relRow struct {
		QuestionID  int64
		NodeID      int64
		NodeName    string
		ClassTypeID int64
		MatchSource string
		Confidence  *float64
		IsVerified  bool
	}
	var rels []relRow
	_ = h.db.Table("exam_question_node_rel r").
		Select("r.question_id, r.node_id, n.name AS node_name, n.class_type_id, r.match_source, r.confidence, r.is_verified").
		Joins("JOIN edu_syllabus_node n ON n.id = r.node_id").
		Where("r.question_id IN ?", ids).
		Scan(&rels).Error

	relMap := make(map[int64][]model.QuestionNodeBinding)
	for _, r := range rels {
		relMap[r.QuestionID] = append(relMap[r.QuestionID], model.QuestionNodeBinding{
			NodeID:      r.NodeID,
			NodeName:    r.NodeName,
			ClassTypeID: r.ClassTypeID,
			MatchSource: r.MatchSource,
			Confidence:  r.Confidence,
			IsVerified:  r.IsVerified,
		})
	}

	for i := range list {
		list[i].Nodes = relMap[list[i].ID]
		kids := childMap[list[i].ID]
		for k := range kids {
			kids[k].Nodes = relMap[kids[k].ID]
		}
		list[i].Children = kids
	}
}
