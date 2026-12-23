package handler

import (
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"nexusedu/backend/internal/middleware"
	"nexusedu/backend/internal/model"
	"nexusedu/backend/internal/pkg/response"
	"nexusedu/backend/internal/service"
)

type QuizHandler struct {
	db     *gorm.DB
	engine *service.ReportEngine
}

func NewQuizHandler(db *gorm.DB, engine *service.ReportEngine) *QuizHandler {
	return &QuizHandler{db: db, engine: engine}
}

func (h *QuizHandler) List(c *gin.Context) {
	campusID, _ := strconv.ParseInt(c.Query("campus_id"), 10, 64)
	q := h.db.Model(&model.BizQuizRecord{})
	if campusID > 0 {
		q = q.Where("campus_id = ?", campusID)
	}
	var list []model.BizQuizRecord
	if err := q.Order("quiz_date DESC, id DESC").Limit(100).Find(&list).Error; err != nil {
		response.ServerError(c, "查询随堂测验记录失败")
		return
	}

	campusMap := loadNameMap(h.db, "sys_campus")
	paperMap := loadTitleMap(h.db, "exam_paper")
	ctMap := loadClassTypeMap(h.db)

	for i := range list {
		list[i].PaperTitle = paperMap[list[i].PaperID]
		if list[i].CampusID != nil {
			list[i].CampusName = campusMap[*list[i].CampusID]
		}
		if list[i].ClassTypeID != nil {
			if ct, ok := ctMap[*list[i].ClassTypeID]; ok {
				list[i].ClassTypeName = ct.Name
			}
		}
	}
	response.OK(c, list)
}

func (h *QuizHandler) Create(c *gin.Context) {
	var req struct {
		PaperID        int64  `json:"paper_id" binding:"required"`
		LessonName     string `json:"lesson_name" binding:"required"`
		QuizDate       string `json:"quiz_date"`
		CampusID       *int64 `json:"campus_id"`
		ClassTypeID    *int64 `json:"class_type_id"`
		GenerateReport bool   `json:"generate_report"`
		Rates          []struct {
			PaperQuestionID int64   `json:"paper_question_id" binding:"required"`
			QuestionID      int64   `json:"question_id" binding:"required"`
			ScoreRate       float64 `json:"score_rate"` // accepts 0~1 or 0~100
		} `json:"rates" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请完整填写课次名称、随堂测验卷与每题得分率")
		return
	}

	quizDate := time.Now()
	if strings.TrimSpace(req.QuizDate) != "" {
		if parsed, err := time.Parse("2006-01-02", req.QuizDate); err == nil {
			quizDate = parsed
		}
	}

	sum := 0.0
	normRates := make([]float64, len(req.Rates))
	for i, item := range req.Rates {
		r := item.ScoreRate
		if r > 1.0 {
			r = r / 100.0
		}
		if r < 0 {
			r = 0
		}
		if r > 1 {
			r = 1
		}
		normRates[i] = r
		sum += r
	}
	avg := 0.0
	if len(normRates) > 0 {
		avg = sum / float64(len(normRates))
	}

	uid := middleware.CurrentUserID(c)
	var rec model.BizQuizRecord
	err := h.db.Transaction(func(tx *gorm.DB) error {
		rec = model.BizQuizRecord{
			PaperID:      req.PaperID,
			LessonName:   strings.TrimSpace(req.LessonName),
			QuizDate:     quizDate,
			CampusID:     req.CampusID,
			ClassTypeID:  req.ClassTypeID,
			AvgScoreRate: avg,
			ReportStatus: "draft",
			CreatedBy:    &uid,
		}
		if err := tx.Create(&rec).Error; err != nil {
			return err
		}
		for i, item := range req.Rates {
			d := model.BizQuizDetail{
				RecordID:        rec.ID,
				PaperQuestionID: item.PaperQuestionID,
				QuestionID:      item.QuestionID,
				ScoreRate:       normRates[i],
			}
			if err := tx.Create(&d).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		response.ServerError(c, "保存随堂测验失败: "+err.Error())
		return
	}

	if req.GenerateReport {
		if snap, genErr := h.engine.GenerateQuizReport(rec.ID, nil); genErr == nil {
			rec.ReportStatus = "ready"
			rec.ReportSnapshot = snap
		}
	}
	response.Created(c, rec)
}

func (h *QuizHandler) GetReport(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	var rec model.BizQuizRecord
	if err := h.db.First(&rec, id).Error; err != nil {
		response.NotFound(c, "随堂测验记录不存在")
		return
	}
	if rec.ReportStatus != "ready" || len(rec.ReportSnapshot) == 0 {
		if snap, err := h.engine.GenerateQuizReport(rec.ID, nil); err == nil {
			rec.ReportStatus = "ready"
			rec.ReportSnapshot = snap
		}
	}

	// Track report view
	_ = h.db.Create(&model.BizReportViewLog{
		BizType:     "quiz",
		BizRecordID: rec.ID,
		ViewerID:    middleware.CurrentUserID(c),
		ViewerRole:  middleware.CurrentRole(c),
		CampusID:    rec.CampusID,
	}).Error

	paperMap := loadTitleMap(h.db, "exam_paper")
	campusMap := loadNameMap(h.db, "sys_campus")
	ctMap := loadClassTypeMap(h.db)
	rec.PaperTitle = paperMap[rec.PaperID]
	if rec.CampusID != nil {
		rec.CampusName = campusMap[*rec.CampusID]
	}
	if rec.ClassTypeID != nil {
		rec.ClassTypeName = ctMap[*rec.ClassTypeID].Name
	}

	response.OK(c, rec)
}

func (h *QuizHandler) RegenerateReport(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	snap, err := h.engine.GenerateQuizReport(id, nil)
	if err != nil {
		response.ServerError(c, "生成随堂报告失败: "+err.Error())
		return
	}
	response.OK(c, snap)
}

func (h *QuizHandler) DeleteQuiz(c *gin.Context) {
	id, _ := strconv.ParseInt(c.Param("id"), 10, 64)
	err := h.db.Transaction(func(tx *gorm.DB) error {
		_ = tx.Where("biz_type = ? AND biz_record_id = ?", "quiz", id).Delete(&model.BizVariantRecommendation{}).Error
		_ = tx.Where("biz_type = ? AND biz_record_id = ?", "quiz", id).Delete(&model.BizReportViewLog{}).Error
		return tx.Delete(&model.BizQuizRecord{}, id).Error
	})
	if err != nil {
		response.ServerError(c, "删除随堂测验记录失败")
		return
	}
	response.OK(c, gin.H{"deleted": id})
}
