package handler

import (
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"nexusedu/backend/internal/middleware"
	"nexusedu/backend/internal/model"
	"nexusedu/backend/internal/pkg/response"
	"nexusedu/backend/internal/pkg/storage"
	"nexusedu/backend/internal/service"
)

type PaperHandler struct {
	db        *gorm.DB
	store     storage.Provider
	ai        *service.AIService
	parser    *service.PaperParserClient
	questionH *QuestionHandler
}

func NewPaperHandler(db *gorm.DB, store storage.Provider, ai *service.AIService, parserClient *service.PaperParserClient, questionH *QuestionHandler) *PaperHandler {
	return &PaperHandler{db: db, store: store, ai: ai, parser: parserClient, questionH: questionH}
}

// GetSDKSpec returns the official AI parsing prompt (with live Syllabus Tree embedded when grade & subject are specified!),
// strict JSON schema, and live dictionaries for external SDK clients & local AI agents.
func (h *PaperHandler) GetSDKSpec(c *gin.Context) {
	var grades []model.EduGrade
	var subjects []model.EduSubject
	var classTypes []model.EduClassType
	_ = h.db.Order("sort_order ASC, id ASC").Find(&grades).Error
	_ = h.db.Order("sort_order ASC, id ASC").Find(&subjects).Error
	_ = h.db.Order("sort_order ASC, id ASC").Find(&classTypes).Error

	gradeID, _ := strconv.ParseInt(c.Query("grade_id"), 10, 64)
	subjectID, _ := strconv.ParseInt(c.Query("subject_id"), 10, 64)
	gradeName := strings.TrimSpace(c.Query("grade"))
	if gradeName == "" {
		gradeName = strings.TrimSpace(c.Query("grade_name"))
	}
	subjectName := strings.TrimSpace(c.Query("subject"))
	if subjectName == "" {
		subjectName = strings.TrimSpace(c.Query("subject_name"))
	}

	prompt := service.OfficialPaperParsePrompt
	var syllabusCtx *service.SyllabusContext
	if gradeID > 0 || gradeName != "" || subjectID > 0 || subjectName != "" {
		ctx, err := service.BuildSyllabusContext(h.db, gradeID, gradeName, subjectID, subjectName)
		if err != nil {
			response.BadRequest(c, err.Error())
			return
		}
		syllabusCtx = ctx
		prompt = service.BuildPaperParsePromptWithSyllabus(ctx)
	}

	res := gin.H{
		"prompt":          prompt,
		"json_schema":     service.PaperImportJSONSchema(),
		"upload_endpoint": "/api/v1/sdk/papers/import",
		"mcp_endpoint":    "/mcp",
		"dictionaries": gin.H{
			"grades":      grades,
			"subjects":    subjects,
			"class_types": classTypes,
		},
	}
	if syllabusCtx != nil {
		res["grade"] = syllabusCtx.Grade
		res["subject"] = syllabusCtx.Subject
		res["syllabus_tree"] = syllabusCtx.ClassTypes
		res["syllabus_text"] = syllabusCtx.SyllabusText
		res["syllabus_node_count"] = syllabusCtx.NodeCount
	}
	response.OK(c, res)
}

// ImportStructuredJSON accepts standard Paper JSON from SDK / local AI / Admin JSON import modal.
func (h *PaperHandler) ImportStructuredJSON(c *gin.Context) {
	var req service.StructuredPaperImportRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "JSON 格式解析失败："+err.Error())
		return
	}
	uid := middleware.CurrentUserID(c)
	paper, err := service.ImportStructuredPaper(h.db, h.store, h.ai, req, &uid)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Created(c, paper)
}

// GetSDKSyllabusSpec returns official Syllabus Import Prompt, JSON Schema, and dictionaries.
func (h *PaperHandler) GetSDKSyllabusSpec(c *gin.Context) {
	var grades []model.EduGrade
	var subjects []model.EduSubject
	var classTypes []model.EduClassType
	_ = h.db.Order("sort_order ASC, id ASC").Find(&grades).Error
	_ = h.db.Order("sort_order ASC, id ASC").Find(&subjects).Error
	_ = h.db.Order("sort_order ASC, id ASC").Find(&classTypes).Error

	response.OK(c, gin.H{
		"prompt":          service.OfficialSyllabusImportPrompt,
		"json_schema":     service.SyllabusImportJSONSchema(),
		"upload_endpoint": "/api/v1/sdk/syllabus/import",
		"mcp_endpoint":    "/mcp",
		"dictionaries": gin.H{
			"grades":      grades,
			"subjects":    subjects,
			"class_types": classTypes,
		},
	})
}

// ImportSDKSyllabus imports or replaces a syllabus tree via SDK / JSON paste (and purges old question bank when replacing).
func (h *PaperHandler) ImportSDKSyllabus(c *gin.Context) {
	var req service.StructuredSyllabusImportRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "大纲 JSON 格式解析失败："+err.Error())
		return
	}
	uid := middleware.CurrentUserID(c)
	res, err := service.ImportStructuredSyllabus(h.db, req, &uid)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Created(c, res)
}

// GetSDKQuestionBankSpec returns Question Bank Import Prompt (with live Syllabus Tree embedded) & JSON Schema.
func (h *PaperHandler) GetSDKQuestionBankSpec(c *gin.Context) {
	var grades []model.EduGrade
	var subjects []model.EduSubject
	var classTypes []model.EduClassType
	_ = h.db.Order("sort_order ASC, id ASC").Find(&grades).Error
	_ = h.db.Order("sort_order ASC, id ASC").Find(&subjects).Error
	_ = h.db.Order("sort_order ASC, id ASC").Find(&classTypes).Error

	gradeID, _ := strconv.ParseInt(c.Query("grade_id"), 10, 64)
	subjectID, _ := strconv.ParseInt(c.Query("subject_id"), 10, 64)
	gradeName := strings.TrimSpace(c.Query("grade"))
	if gradeName == "" {
		gradeName = strings.TrimSpace(c.Query("grade_name"))
	}
	subjectName := strings.TrimSpace(c.Query("subject"))
	if subjectName == "" {
		subjectName = strings.TrimSpace(c.Query("subject_name"))
	}

	prompt := service.OfficialQuestionBankPrompt
	var syllabusCtx *service.SyllabusContext
	if gradeID > 0 || gradeName != "" || subjectID > 0 || subjectName != "" {
		ctx, err := service.BuildSyllabusContext(h.db, gradeID, gradeName, subjectID, subjectName)
		if err != nil {
			response.BadRequest(c, err.Error())
			return
		}
		syllabusCtx = ctx
		prompt = service.BuildQuestionBankPromptWithSyllabus(ctx)
	}

	res := gin.H{
		"prompt":          prompt,
		"json_schema":     service.QuestionBankImportJSONSchema(),
		"upload_endpoint": "/api/v1/sdk/questions/import",
		"mcp_endpoint":    "/mcp",
		"dictionaries": gin.H{
			"grades":      grades,
			"subjects":    subjects,
			"class_types": classTypes,
		},
	}
	if syllabusCtx != nil {
		res["grade"] = syllabusCtx.Grade
		res["subject"] = syllabusCtx.Subject
		res["syllabus_tree"] = syllabusCtx.ClassTypes
		res["syllabus_text"] = syllabusCtx.SyllabusText
		res["syllabus_node_count"] = syllabusCtx.NodeCount
	}
	response.OK(c, res)
}

// ImportSDKQuestionBank batch-imports standalone questions into the Question Bank via SDK / JSON paste.
func (h *PaperHandler) ImportSDKQuestionBank(c *gin.Context) {
	var req service.StructuredQuestionBankImportRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "题库 JSON 格式解析失败："+err.Error())
		return
	}
	uid := middleware.CurrentUserID(c)
	res, err := service.ImportStructuredQuestionBank(h.db, h.store, h.ai, req, &uid)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Created(c, res)
}

// ParseUpload invokes the standalone paper-parser module (.docx / .pdf / image / .md / .txt)
// and returns a structured draft for teacher review before persisting.
func (h *PaperHandler) ParseUpload(c *gin.Context) {
	file, header, err := c.Request.FormFile("file")
	if err != nil {
		response.BadRequest(c, "请上传试卷文件（支持 .docx / .pdf / .png / .jpg / .md）")
		return
	}
	defer file.Close()

	if header.Size > 32<<20 {
		response.BadRequest(c, "试卷文件不能超过 32MB")
		return
	}
	data, err := io.ReadAll(file)
	if err != nil {
		response.BadRequest(c, "读取试卷文件失败")
		return
	}

	uid := middleware.CurrentUserID(c)
	draft, err := h.parser.ParseAndStoreAssets(header.Filename, data, &uid)
	if err != nil {
		response.BadRequest(c, "试卷解析失败: "+err.Error())
		return
	}
	response.OK(c, draft)
}

// ImportConfirm batch-persists a reviewed parsed paper draft into exam_question + exam_paper + exam_paper_question.
func (h *PaperHandler) ImportConfirm(c *gin.Context) {
	var req struct {
		Title          string `json:"title" binding:"required"`
		PaperType      string `json:"paper_type" binding:"required"` // diagnostic | quiz
		GradeID        int64  `json:"grade_id" binding:"required"`
		SubjectID      int64  `json:"subject_id" binding:"required"`
		Description    string `json:"description"`
		AutoClassify   bool   `json:"auto_classify"`
		Questions      []struct {
			SectionTitle   string          `json:"section_title"`
			QuestionNo     string          `json:"question_no"`
			QuestionType   string          `json:"question_type"`
			DisplayType    string          `json:"display_type"`
			Difficulty     int16           `json:"difficulty"`
			KnowledgePoint string          `json:"knowledge_point"`
			StemMD         string          `json:"stem_md"`
			AnswerMD     string          `json:"answer_md"`
			AnalysisMD   string          `json:"analysis_md"`
			Score        float64         `json:"score"`
			ContentJSON  model.JSONMap   `json:"content_json"`
			NodeIDs      []int64         `json:"node_ids"`
			Children     []QuestionInput `json:"children"`
		} `json:"questions" binding:"required"`
		PlacementRules []PlacementRuleInput `json:"placement_rules"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请检查试卷标题、学科与题目列表")
		return
	}

	if req.PaperType == "diagnostic" && len(req.PlacementRules) > 0 {
		if err := validatePlacementRules(req.PlacementRules); err != nil {
			response.BadRequest(c, err.Error())
			return
		}
	}

	uid := middleware.CurrentUserID(c)
	var paper model.ExamPaper

	err := h.db.Transaction(func(tx *gorm.DB) error {
		totalScore := 0.0
		for _, q := range req.Questions {
			totalScore += q.Score
		}
		paper = model.ExamPaper{
			Title:       strings.TrimSpace(req.Title),
			PaperType:   req.PaperType,
			GradeID:     req.GradeID,
			SubjectID:   req.SubjectID,
			TotalScore:  totalScore,
			Description: req.Description,
			Status:      "published",
			CreatedBy:   &uid,
		}
		if err := tx.Create(&paper).Error; err != nil {
			return err
		}

		sortIdx := 1
		for _, item := range req.Questions {
			qIn := QuestionInput{
				GradeID:      req.GradeID,
				SubjectID:    req.SubjectID,
				QuestionType: item.QuestionType,
				DisplayType:  item.DisplayType,
				StemMD:       item.StemMD,
				AnswerMD:     item.AnswerMD,
				AnalysisMD:   item.AnalysisMD,
				ContentJSON:  item.ContentJSON,
				DefaultScore:   item.Score,
				Difficulty:     item.Difficulty,
				KnowledgePoint: item.KnowledgePoint,
				NodeIDs:        item.NodeIDs,
				AutoClassify: req.AutoClassify,
				Children:     item.Children,
			}
			savedQ, err := h.questionH.saveQuestion(tx, qIn, nil, &uid, "docx_import")
			if err != nil {
				return err
			}

			// If composite question with children, attach child questions directly to paper for granular scoring
			if savedQ.QuestionType == "composite" && len(item.Children) > 0 {
				var kids []model.ExamQuestion
				_ = tx.Where("parent_id = ?", savedQ.ID).Order("sort_order ASC, id ASC").Find(&kids).Error
				for kIdx, kid := range kids {
					pq := model.ExamPaperQuestion{
						PaperID:      paper.ID,
						QuestionID:   kid.ID,
						SectionTitle: item.SectionTitle,
						QuestionNo:   fmt.Sprintf("%s(%d)", item.QuestionNo, kIdx+1),
						MaxScore:     kid.DefaultScore,
						SortOrder:    sortIdx,
					}
					if err := tx.Create(&pq).Error; err != nil {
						return err
					}
					sortIdx++
				}
			} else {
				pq := model.ExamPaperQuestion{
					PaperID:      paper.ID,
					QuestionID:   savedQ.ID,
					SectionTitle: item.SectionTitle,
					QuestionNo:   item.QuestionNo,
					MaxScore:     item.Score,
					SortOrder:    sortIdx,
				}
				if err := tx.Create(&pq).Error; err != nil {
					return err
				}
				sortIdx++
			}
		}

		for idx, rule := range req.PlacementRules {
			r := model.ExamPlacementRule{
				PaperID:            paper.ID,
				ClassTypeID:        rule.ClassTypeID,
				MinScore:           rule.MinScore,
				MaxScore:           rule.MaxScore,
				RecommendationText: rule.RecommendationText,
				SortOrder:          idx + 1,
			}
			if err := tx.Create(&r).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		response.ServerError(c, "确认导入试卷失败: "+err.Error())
		return
	}
	response.Created(c, paper)
}

func (h *PaperHandler) List(c *gin.Context) {
	paperType := strings.TrimSpace(c.Query("paper_type"))
	gradeID, _ := strconv.ParseInt(c.Query("grade_id"), 10, 64)
	subjectID, _ := strconv.ParseInt(c.Query("subject_id"), 10, 64)

	q := h.db.Model(&model.ExamPaper{})
	if paperType != "" {
		q = q.Where("paper_type = ?", paperType)
	}
	if gradeID > 0 {
		q = q.Where("grade_id = ?", gradeID)
	}
	if subjectID > 0 {
		q = q.Where("subject_id = ?", subjectID)
	}

	var papers []model.ExamPaper
	if err := q.Order("id DESC").Find(&papers).Error; err != nil {
		response.ServerError(c, "查询试卷列表失败")
		return
	}

	// Enrich grade/subject names, question count, and placement rules
	gradeMap := loadNameMap(h.db, "edu_grade")
	subjectMap := loadNameMap(h.db, "edu_subject")
	classTypes := loadClassTypeMap(h.db)

	for i := range papers {
		papers[i].GradeName = gradeMap[papers[i].GradeID]
		papers[i].SubjectName = subjectMap[papers[i].SubjectID]
		var cnt int64
		_ = h.db.Model(&model.ExamPaperQuestion{}).Where("paper_id = ?", papers[i].ID).Count(&cnt).Error
		papers[i].QuestionCount = cnt

		var rules []model.ExamPlacementRule
		_ = h.db.Where("paper_id = ?", papers[i].ID).Order("min_score ASC").Find(&rules).Error
		for rIdx := range rules {
			if ct, ok := classTypes[rules[rIdx].ClassTypeID]; ok {
				rules[rIdx].ClassTypeName = ct.Name
				rules[rIdx].BadgeColor = ct.BadgeColor
			}
		}
		papers[i].PlacementRules = rules
	}
	response.OK(c, papers)
}

func (h *PaperHandler) Detail(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	var paper model.ExamPaper
	if err := h.db.First(&paper, id).Error; err != nil {
		response.NotFound(c, "试卷不存在")
		return
	}

	gradeMap := loadNameMap(h.db, "edu_grade")
	subjectMap := loadNameMap(h.db, "edu_subject")
	classTypes := loadClassTypeMap(h.db)
	paper.GradeName = gradeMap[paper.GradeID]
	paper.SubjectName = subjectMap[paper.SubjectID]

	var pqs []model.ExamPaperQuestion
	_ = h.db.Preload("Question").Where("paper_id = ?", id).Order("sort_order ASC, id ASC").Find(&pqs).Error
	// Enrich node bindings on each question
	qs := make([]model.ExamQuestion, 0, len(pqs))
	for _, pq := range pqs {
		if pq.Question != nil {
			qs = append(qs, *pq.Question)
		}
	}
	h.questionH.enrichQuestions(qs)
	qMap := make(map[int64]*model.ExamQuestion, len(qs))
	for i := range qs {
		qMap[qs[i].ID] = &qs[i]
	}
	for i := range pqs {
		if enriched, ok := qMap[pqs[i].QuestionID]; ok {
			pqs[i].Question = enriched
		}
	}
	paper.Questions = pqs

	var rules []model.ExamPlacementRule
	_ = h.db.Where("paper_id = ?", id).Order("min_score ASC").Find(&rules).Error
	for i := range rules {
		if ct, ok := classTypes[rules[i].ClassTypeID]; ok {
			rules[i].ClassTypeName = ct.Name
			rules[i].BadgeColor = ct.BadgeColor
		}
	}
	paper.PlacementRules = rules
	response.OK(c, paper)
}

type PlacementRuleInput struct {
	ClassTypeID        int64   `json:"class_type_id" binding:"required"`
	MinScore           float64 `json:"min_score"`
	MaxScore           float64 `json:"max_score"`
	RecommendationText string  `json:"recommendation_text"`
}

func (h *PaperHandler) Create(c *gin.Context) {
	var req struct {
		Title          string               `json:"title" binding:"required"`
		PaperType      string               `json:"paper_type" binding:"required"`
		GradeID        int64                `json:"grade_id" binding:"required"`
		SubjectID      int64                `json:"subject_id" binding:"required"`
		Season         string               `json:"season"`
		LectureNo      string               `json:"lecture_no"`
		Description    string               `json:"description"`
		Questions      []PaperQuestionInput `json:"questions"`
		PlacementRules []PlacementRuleInput `json:"placement_rules"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请完整填写试卷信息")
		return
	}
	if req.PaperType == "diagnostic" && len(req.PlacementRules) > 0 {
		if err := validatePlacementRules(req.PlacementRules); err != nil {
			response.BadRequest(c, err.Error())
			return
		}
	}

	uid := middleware.CurrentUserID(c)
	var paper model.ExamPaper
	err := h.db.Transaction(func(tx *gorm.DB) error {
		total := 0.0
		for _, q := range req.Questions {
			total += q.MaxScore
		}
		paper = model.ExamPaper{
			Title:       strings.TrimSpace(req.Title),
			PaperType:   req.PaperType,
			GradeID:     req.GradeID,
			SubjectID:   req.SubjectID,
			Season:      strings.TrimSpace(req.Season),
			LectureNo:   strings.TrimSpace(req.LectureNo),
			TotalScore:  total,
			Description: req.Description,
			Status:      "published",
			CreatedBy:   &uid,
		}
		if err := tx.Create(&paper).Error; err != nil {
			return err
		}
		for idx, item := range req.Questions {
			pq := model.ExamPaperQuestion{
				PaperID:      paper.ID,
				QuestionID:   item.QuestionID,
				SectionTitle: item.SectionTitle,
				QuestionNo:   item.QuestionNo,
				MaxScore:     item.MaxScore,
				SortOrder:    idx + 1,
			}
			if err := tx.Create(&pq).Error; err != nil {
				return err
			}
		}
		for idx, r := range req.PlacementRules {
			rule := model.ExamPlacementRule{
				PaperID:            paper.ID,
				ClassTypeID:        r.ClassTypeID,
				MinScore:           r.MinScore,
				MaxScore:           r.MaxScore,
				RecommendationText: r.RecommendationText,
				SortOrder:          idx + 1,
			}
			if err := tx.Create(&rule).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		response.ServerError(c, "创建试卷失败: "+err.Error())
		return
	}
	response.Created(c, paper)
}

type PaperQuestionInput struct {
	QuestionID   int64   `json:"question_id" binding:"required"`
	SectionTitle string  `json:"section_title"`
	QuestionNo   string  `json:"question_no" binding:"required"`
	MaxScore     float64 `json:"max_score"`
}

func (h *PaperHandler) UpdatePaper(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	var req struct {
		Title          string               `json:"title"`
		Season         *string              `json:"season"`
		LectureNo      *string              `json:"lecture_no"`
		Description    string               `json:"description"`
		Questions      []PaperQuestionInput `json:"questions"`
		PlacementRules []PlacementRuleInput `json:"placement_rules"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数无效")
		return
	}
	if len(req.PlacementRules) > 0 {
		if err := validatePlacementRules(req.PlacementRules); err != nil {
			response.BadRequest(c, err.Error())
			return
		}
	}

	err := h.db.Transaction(func(tx *gorm.DB) error {
		updates := map[string]any{}
		if strings.TrimSpace(req.Title) != "" {
			updates["title"] = strings.TrimSpace(req.Title)
		}
		if req.Season != nil {
			updates["season"] = strings.TrimSpace(*req.Season)
		}
		if req.LectureNo != nil {
			updates["lecture_no"] = strings.TrimSpace(*req.LectureNo)
		}
		updates["description"] = req.Description

		if req.Questions != nil {
			if err := tx.Where("paper_id = ?", id).Delete(&model.ExamPaperQuestion{}).Error; err != nil {
				return err
			}
			total := 0.0
			for idx, item := range req.Questions {
				total += item.MaxScore
				pq := model.ExamPaperQuestion{
					PaperID:      id,
					QuestionID:   item.QuestionID,
					SectionTitle: item.SectionTitle,
					QuestionNo:   item.QuestionNo,
					MaxScore:     item.MaxScore,
					SortOrder:    idx + 1,
				}
				if err := tx.Create(&pq).Error; err != nil {
					return err
				}
			}
			updates["total_score"] = total
		}
		if req.PlacementRules != nil {
			if err := tx.Where("paper_id = ?", id).Delete(&model.ExamPlacementRule{}).Error; err != nil {
				return err
			}
			for idx, r := range req.PlacementRules {
				rule := model.ExamPlacementRule{
					PaperID:            id,
					ClassTypeID:        r.ClassTypeID,
					MinScore:           r.MinScore,
					MaxScore:           r.MaxScore,
					RecommendationText: r.RecommendationText,
					SortOrder:          idx + 1,
				}
				if err := tx.Create(&rule).Error; err != nil {
					return err
				}
			}
		}
		return tx.Model(&model.ExamPaper{}).Where("id = ?", id).Updates(updates).Error
	})
	if err != nil {
		response.ServerError(c, "更新试卷失败: "+err.Error())
		return
	}
	response.OK(c, gin.H{"id": id})
}

func (h *PaperHandler) DeletePaper(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	if err := h.db.Delete(&model.ExamPaper{}, id).Error; err != nil {
		response.BadRequest(c, "该试卷已有诊断或随堂测验记录引用，无法直接删除")
		return
	}
	response.OK(c, gin.H{"deleted": id})
}

func validatePlacementRules(rules []PlacementRuleInput) error {
	sorted := make([]PlacementRuleInput, len(rules))
	copy(sorted, rules)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].MinScore < sorted[j].MinScore })

	for i, r := range sorted {
		if r.MinScore < 0 || r.MaxScore < r.MinScore {
			return fmt.Errorf("分班分数段配置不合法（最低分需小于等于最高分）")
		}
		if i > 0 && r.MinScore <= sorted[i-1].MaxScore {
			return fmt.Errorf("分班分数段存在重叠区间（%.1f~%.1f 与 %.1f~%.1f）", sorted[i-1].MinScore, sorted[i-1].MaxScore, r.MinScore, r.MaxScore)
		}
	}
	return nil
}

func loadNameMap(db *gorm.DB, table string) map[int64]string {
	var rows []struct {
		ID   int64
		Name string
	}
	_ = db.Table(table).Select("id, name").Scan(&rows).Error
	m := make(map[int64]string, len(rows))
	for _, r := range rows {
		m[r.ID] = r.Name
	}
	return m
}

func loadClassTypeMap(db *gorm.DB) map[int64]model.EduClassType {
	var list []model.EduClassType
	_ = db.Find(&list).Error
	m := make(map[int64]model.EduClassType, len(list))
	for _, ct := range list {
		m[ct.ID] = ct
	}
	return m
}
