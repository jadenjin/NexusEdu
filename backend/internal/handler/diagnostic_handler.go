package handler

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"nexusedu/backend/internal/middleware"
	"nexusedu/backend/internal/model"
	"nexusedu/backend/internal/pkg/response"
	"nexusedu/backend/internal/service"
)

type DiagnosticHandler struct {
	db     *gorm.DB
	engine *service.ReportEngine
}

func NewDiagnosticHandler(db *gorm.DB, engine *service.ReportEngine) *DiagnosticHandler {
	return &DiagnosticHandler{db: db, engine: engine}
}

func (h *DiagnosticHandler) ListStudents(c *gin.Context) {
	campusID, _ := strconv.ParseInt(c.Query("campus_id"), 10, 64)
	keyword := strings.TrimSpace(c.Query("keyword"))

	q := h.db.Model(&model.BizStudent{})
	if campusID > 0 {
		q = q.Where("campus_id = ?", campusID)
	}
	if keyword != "" {
		q = q.Where("LOWER(name) LIKE LOWER(?) OR LOWER(parent_phone) LIKE LOWER(?)", "%"+keyword+"%", "%"+keyword+"%")
	}
	var students []model.BizStudent
	_ = q.Order("id DESC").Limit(100).Find(&students).Error

	campusMap := loadNameMap(h.db, "sys_campus")
	gradeMap := loadNameMap(h.db, "edu_grade")
	for i := range students {
		students[i].CampusName = campusMap[students[i].CampusID]
		if students[i].GradeID != nil {
			students[i].GradeName = gradeMap[*students[i].GradeID]
		}
	}
	response.OK(c, students)
}

func (h *DiagnosticHandler) CreateStudent(c *gin.Context) {
	var req struct {
		Name        string `json:"name" binding:"required"`
		CampusID    int64  `json:"campus_id" binding:"required"`
		GradeID     *int64 `json:"grade_id"`
		ParentName  string `json:"parent_name"`
		ParentPhone string `json:"parent_phone"`
		Remark      string `json:"remark"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请填写学员姓名并选择所属校区")
		return
	}
	uid := middleware.CurrentUserID(c)
	stu := model.BizStudent{
		Name:        strings.TrimSpace(req.Name),
		CampusID:    req.CampusID,
		GradeID:     req.GradeID,
		ParentName:  strings.TrimSpace(req.ParentName),
		ParentPhone: strings.TrimSpace(req.ParentPhone),
		Remark:      req.Remark,
		CreatedBy:   &uid,
	}
	if err := h.db.Create(&stu).Error; err != nil {
		response.ServerError(c, "保存学员档案失败")
		return
	}
	response.Created(c, stu)
}

func (h *DiagnosticHandler) UpdateStudent(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	var req struct {
		Name        string `json:"name"`
		CampusID    *int64 `json:"campus_id"`
		GradeID     *int64 `json:"grade_id"`
		ParentName  string `json:"parent_name"`
		ParentPhone string `json:"parent_phone"`
		Remark      string `json:"remark"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数无效")
		return
	}
	updates := map[string]any{
		"parent_name":  req.ParentName,
		"parent_phone": req.ParentPhone,
		"remark":       req.Remark,
	}
	if strings.TrimSpace(req.Name) != "" {
		updates["name"] = strings.TrimSpace(req.Name)
	}
	if req.CampusID != nil && *req.CampusID > 0 {
		updates["campus_id"] = *req.CampusID
	}
	updates["grade_id"] = req.GradeID
	if err := h.db.Model(&model.BizStudent{}).Where("id = ?", id).Updates(updates).Error; err != nil {
		response.ServerError(c, "更新学员档案失败")
		return
	}
	response.OK(c, gin.H{"id": id})
}

func (h *DiagnosticHandler) DeleteStudent(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	if err := h.db.Delete(&model.BizStudent{}, id).Error; err != nil {
		response.BadRequest(c, "该学员已有关联的入学诊断记录，请先删除对应诊断记录后再删学员")
		return
	}
	response.OK(c, gin.H{"deleted": id})
}

func (h *DiagnosticHandler) ListDiagnostics(c *gin.Context) {
	campusID, _ := strconv.ParseInt(c.Query("campus_id"), 10, 64)
	keyword := strings.TrimSpace(c.Query("keyword"))

	q := h.db.Model(&model.BizDiagnosticRecord{})
	if campusID > 0 {
		q = q.Where("biz_diagnostic_record.campus_id = ?", campusID)
	}
	if keyword != "" {
		q = q.Joins("JOIN biz_student s ON s.id = biz_diagnostic_record.student_id").
			Where("LOWER(s.name) LIKE LOWER(?)", "%"+keyword+"%")
	}

	var list []model.BizDiagnosticRecord
	if err := q.Order("biz_diagnostic_record.id DESC").Limit(100).Find(&list).Error; err != nil {
		response.ServerError(c, "查询诊断记录失败")
		return
	}

	campusMap := loadNameMap(h.db, "sys_campus")
	studentMap := loadNameMap(h.db, "biz_student")
	paperMap := loadTitleMap(h.db, "exam_paper")
	ctMap := loadClassTypeMap(h.db)

	for i := range list {
		list[i].CampusName = campusMap[list[i].CampusID]
		list[i].StudentName = studentMap[list[i].StudentID]
		list[i].PaperTitle = paperMap[list[i].PaperID]
		if list[i].RecommendedClassTypeID != nil {
			if ct, ok := ctMap[*list[i].RecommendedClassTypeID]; ok {
				list[i].RecommendedClassType = ct.Name
				list[i].RecommendedBadgeColor = ct.BadgeColor
			}
		}
	}
	response.OK(c, list)
}

// CreateDiagnostic creates a student (or reuses existing), records per-question scores, matches placement rule,
// and optionally generates the complete diagnostic report immediately.
func (h *DiagnosticHandler) CreateDiagnostic(c *gin.Context) {
	var req struct {
		StudentID        *int64 `json:"student_id"`
		StudentName      string `json:"student_name"`
		TeacherName      string `json:"teacher_name"`
		DiagKind         string `json:"diag_kind"` // diagnostic | school_exam
		CampusID         int64  `json:"campus_id" binding:"required"`
		GradeID          *int64 `json:"grade_id"`
		ParentName       string `json:"parent_name"`
		ParentPhone      string `json:"parent_phone"`
		Remark           string `json:"remark"`
		PaperID          int64  `json:"paper_id" binding:"required"`
		GenerateReport   bool   `json:"generate_report"`
		GenerateVariants *bool  `json:"generate_variants"`
		Scores           []struct {
			PaperQuestionID int64         `json:"paper_question_id" binding:"required"`
			QuestionID      int64         `json:"question_id" binding:"required"`
			MaxScore        float64       `json:"max_score"`
			ActualScore     float64       `json:"actual_score"`
			RubricScores    model.JSONMap `json:"rubric_scores"`
		} `json:"scores" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请完整填写学员归属校区、试卷及逐题得分")
		return
	}

	genVariants := true
	if req.GenerateVariants != nil {
		genVariants = *req.GenerateVariants
	}
	diagKind := strings.TrimSpace(req.DiagKind)
	if diagKind == "" {
		var p model.ExamPaper
		if h.db.Select("paper_type").First(&p, req.PaperID).Error == nil && p.PaperType != "" {
			diagKind = p.PaperType
		} else {
			diagKind = "diagnostic"
		}
	}

	uid := middleware.CurrentUserID(c)
	var record model.BizDiagnosticRecord

	err := h.db.Transaction(func(tx *gorm.DB) error {
		var studentID int64
		if req.StudentID != nil && *req.StudentID > 0 {
			studentID = *req.StudentID
		} else {
			if strings.TrimSpace(req.StudentName) == "" {
				return fmt.Errorf("请填写学员姓名")
			}
			stu := model.BizStudent{
				Name:        strings.TrimSpace(req.StudentName),
				CampusID:    req.CampusID,
				GradeID:     req.GradeID,
				ParentName:  req.ParentName,
				ParentPhone: req.ParentPhone,
				Remark:      req.Remark,
				CreatedBy:   &uid,
			}
			if err := tx.Create(&stu).Error; err != nil {
				return err
			}
			studentID = stu.ID
		}

		totalScore := 0.0
		paperTotal := 0.0
		for _, s := range req.Scores {
			if s.ActualScore < 0 {
				s.ActualScore = 0
			}
			if s.ActualScore > s.MaxScore {
				s.ActualScore = s.MaxScore
			}
			totalScore += s.ActualScore
			paperTotal += s.MaxScore
		}

		// Match placement rule by total score
		var rules []model.ExamPlacementRule
		_ = tx.Where("paper_id = ?", req.PaperID).Order("min_score ASC").Find(&rules).Error
		var recClassID *int64
		for _, r := range rules {
			if totalScore >= r.MinScore && totalScore <= r.MaxScore {
				cid := r.ClassTypeID
				recClassID = &cid
				break
			}
		}

		record = model.BizDiagnosticRecord{
			StudentID:              studentID,
			CampusID:               req.CampusID,
			PaperID:                req.PaperID,
			TotalScore:             totalScore,
			PaperTotalScore:        paperTotal,
			RecommendedClassTypeID: recClassID,
			ReportStatus:           "draft",
			TeacherName:            strings.TrimSpace(req.TeacherName),
			DiagKind:               diagKind,
			GenerateVariants:       genVariants,
			CreatedBy:              &uid,
		}
		if err := tx.Create(&record).Error; err != nil {
			return err
		}

		for _, s := range req.Scores {
			rubric := s.RubricScores
			if rubric == nil {
				rubric = model.JSONMap{}
			}
			detail := model.BizDiagnosticDetail{
				RecordID:        record.ID,
				PaperQuestionID: s.PaperQuestionID,
				QuestionID:      s.QuestionID,
				MaxScore:        s.MaxScore,
				ActualScore:     s.ActualScore,
				RubricScores:    rubric,
			}
			if err := tx.Create(&detail).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}

	if req.GenerateReport {
		snapshot, genErr := h.engine.GenerateDiagnosticReport(record.ID, nil)
		if genErr == nil {
			record.ReportStatus = "ready"
			record.ReportSnapshot = snapshot
		}
	}
	response.Created(c, record)
}

func (h *DiagnosticHandler) GenerateReport(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	snapshot, err := h.engine.GenerateDiagnosticReport(id, nil)
	if err != nil {
		response.ServerError(c, "生成诊断报告失败: "+err.Error())
		return
	}
	response.OK(c, snapshot)
}

// GenerateReportStream streams report generation progress over Server-Sent Events (SSE).
func (h *DiagnosticHandler) GenerateReportStream(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")

	flusher, _ := c.Writer.(interface{ Flush() })
	sendEvent := func(event string, payload any) {
		raw, _ := json.Marshal(payload)
		_, _ = fmt.Fprintf(c.Writer, "event: %s\ndata: %s\n\n", event, string(raw))
		if flusher != nil {
			flusher.Flush()
		}
	}

	snapshot, err := h.engine.GenerateDiagnosticReport(id, func(stage, message string) {
		sendEvent("progress", gin.H{"stage": stage, "message": message})
	})
	if err != nil {
		sendEvent("error", gin.H{"message": err.Error()})
		return
	}
	sendEvent("complete", snapshot)
}

// GetReport returns the full diagnostic report and logs a view event (tracks Consultant views for Module 5).
func (h *DiagnosticHandler) GetReport(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	var rec model.BizDiagnosticRecord
	if err := h.db.First(&rec, id).Error; err != nil {
		response.NotFound(c, "诊断记录不存在")
		return
	}

	// Auto-generate snapshot if still draft
	if rec.ReportStatus != "ready" || len(rec.ReportSnapshot) == 0 {
		if snap, err := h.engine.GenerateDiagnosticReport(rec.ID, nil); err == nil {
			rec.ReportStatus = "ready"
			rec.ReportSnapshot = snap
		}
	}

	// Record report view log for analytics
	cid := rec.CampusID
	_ = h.db.Create(&model.BizReportViewLog{
		BizType:     "diagnostic",
		BizRecordID: rec.ID,
		ViewerID:    middleware.CurrentUserID(c),
		ViewerRole:  middleware.CurrentRole(c),
		CampusID:    &cid,
	}).Error

	var student model.BizStudent
	_ = h.db.First(&student, rec.StudentID).Error
	var campus model.SysCampus
	_ = h.db.First(&campus, rec.CampusID).Error
	var paper model.ExamPaper
	_ = h.db.First(&paper, rec.PaperID).Error

	rec.StudentName = student.Name
	rec.CampusName = campus.Name
	rec.PaperTitle = paper.Title
	if rec.RecommendedClassTypeID != nil {
		var ct model.EduClassType
		if h.db.First(&ct, *rec.RecommendedClassTypeID).Error == nil {
			rec.RecommendedClassType = ct.Name
			rec.RecommendedBadgeColor = ct.BadgeColor
		}
	}

	response.OK(c, rec)
}

func (h *DiagnosticHandler) UpdateConsultantNote(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	var req struct {
		ConsultantNote string `json:"consultant_note"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数无效")
		return
	}
	if err := h.db.Model(&model.BizDiagnosticRecord{}).Where("id = ?", id).Update("consultant_note", req.ConsultantNote).Error; err != nil {
		response.ServerError(c, "保存备注失败")
		return
	}
	response.OK(c, gin.H{"id": id})
}

// UpdateReportVariants allows manually editing or removing variant questions inside a diagnostic report snapshot.
func (h *DiagnosticHandler) UpdateReportVariants(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	var req struct {
		VariantQuestions []map[string]any `json:"variant_questions"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "参数无效")
		return
	}
	var rec model.BizDiagnosticRecord
	if err := h.db.First(&rec, id).Error; err != nil {
		response.NotFound(c, "诊断记录不存在")
		return
	}
	snap := rec.ReportSnapshot
	if snap == nil {
		snap = model.JSONMap{}
	}
	snap["variant_questions"] = req.VariantQuestions
	if err := h.db.Model(&rec).Update("report_snapshot", snap).Error; err != nil {
		response.ServerError(c, "保存变式题修改失败")
		return
	}
	response.OK(c, gin.H{"id": id, "variant_questions": req.VariantQuestions})
}

func (h *DiagnosticHandler) DeleteDiagnostic(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	err := h.db.Transaction(func(tx *gorm.DB) error {
		_ = tx.Where("biz_type = ? AND biz_record_id = ?", "diagnostic", id).Delete(&model.BizVariantRecommendation{}).Error
		_ = tx.Where("biz_type = ? AND biz_record_id = ?", "diagnostic", id).Delete(&model.BizReportViewLog{}).Error
		return tx.Delete(&model.BizDiagnosticRecord{}, id).Error
	})
	if err != nil {
		response.ServerError(c, "删除诊断记录失败")
		return
	}
	response.OK(c, gin.H{"deleted": id})
}

func loadTitleMap(db *gorm.DB, table string) map[int64]string {
	var rows []struct {
		ID    int64
		Title string
	}
	_ = db.Table(table).Select("id, title").Scan(&rows).Error
	m := make(map[int64]string, len(rows))
	for _, r := range rows {
		m[r.ID] = r.Title
	}
	return m
}
