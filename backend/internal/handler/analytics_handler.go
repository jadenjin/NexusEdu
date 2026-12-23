package handler

import (
	"math"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"nexusedu/backend/internal/pkg/response"
)

type AnalyticsHandler struct {
	db *gorm.DB
}

func NewAnalyticsHandler(db *gorm.DB) *AnalyticsHandler {
	return &AnalyticsHandler{db: db}
}

// Dashboard returns the K12 Training-Institution Executive & Teaching Analytics payload
// filtered by date range, campus, grade, and subject.
func (h *AnalyticsHandler) Dashboard(c *gin.Context) {
	startDate := strings.TrimSpace(c.Query("start_date"))
	endDate := strings.TrimSpace(c.Query("end_date"))
	campusID, _ := strconv.ParseInt(c.Query("campus_id"), 10, 64)
	gradeID, _ := strconv.ParseInt(c.Query("grade_id"), 10, 64)
	subjectID, _ := strconv.ParseInt(c.Query("subject_id"), 10, 64)

	applyDiagFilters := func(q *gorm.DB) *gorm.DB {
		if startDate != "" {
			q = q.Where("d.created_at >= ?", startDate)
		}
		if endDate != "" {
			q = q.Where("d.created_at <= ?", endDate+" 23:59:59")
		}
		if campusID > 0 {
			q = q.Where("d.campus_id = ?", campusID)
		}
		if gradeID > 0 {
			q = q.Where("p.grade_id = ?", gradeID)
		}
		if subjectID > 0 {
			q = q.Where("p.subject_id = ?", subjectID)
		}
		return q
	}

	// 1. Core Training-Institution KPI Totals
	var diagCount, placementCount, schoolExamCount, quizCount, questionBankTotal int64
	_ = applyDiagFilters(h.db.Table("biz_diagnostic_record d").Joins("JOIN exam_paper p ON p.id = d.paper_id")).Count(&diagCount).Error
	_ = applyDiagFilters(h.db.Table("biz_diagnostic_record d").Joins("JOIN exam_paper p ON p.id = d.paper_id").Where("COALESCE(d.diag_kind, 'diagnostic') <> 'school_exam'")).Count(&placementCount).Error
	_ = applyDiagFilters(h.db.Table("biz_diagnostic_record d").Joins("JOIN exam_paper p ON p.id = d.paper_id").Where("d.diag_kind = 'school_exam'")).Count(&schoolExamCount).Error

	quizQ := h.db.Table("biz_quiz_record q").Joins("JOIN exam_paper p ON p.id = q.paper_id")
	if startDate != "" {
		quizQ = quizQ.Where("q.quiz_date >= ?", startDate)
	}
	if endDate != "" {
		quizQ = quizQ.Where("q.quiz_date <= ?", endDate)
	}
	if campusID > 0 {
		quizQ = quizQ.Where("q.campus_id = ?", campusID)
	}
	if gradeID > 0 {
		quizQ = quizQ.Where("p.grade_id = ?", gradeID)
	}
	if subjectID > 0 {
		quizQ = quizQ.Where("p.subject_id = ?", subjectID)
	}
	_ = quizQ.Count(&quizCount).Error

	qbQ := h.db.Table("exam_question").Where("source <> 'ai_generated'")
	if gradeID > 0 {
		qbQ = qbQ.Where("grade_id = ?", gradeID)
	}
	if subjectID > 0 {
		qbQ = qbQ.Where("subject_id = ?", subjectID)
	}
	_ = qbQ.Count(&questionBankTotal).Error

	// Average accuracy rate across filtered diagnostics
	var avgAccuracy float64
	_ = applyDiagFilters(h.db.Table("biz_diagnostic_record d").Joins("JOIN exam_paper p ON p.id = d.paper_id")).
		Select("COALESCE(AVG(CASE WHEN d.paper_total_score > 0 THEN d.total_score * 100.0 / d.paper_total_score ELSE 0 END), 0)").
		Scan(&avgAccuracy).Error

	// Class-type overall distribution (Donut chart + high-tier / 1-on-1 opportunity KPIs)
	type classPieRow struct {
		Name  string `json:"name"`
		Color string `json:"color"`
		Value int64  `json:"value"`
	}
	classTypePie := make([]classPieRow, 0)
	_ = applyDiagFilters(
		h.db.Table("biz_diagnostic_record d").
			Select("COALESCE(ct.name, '未匹配') AS name, COALESCE(ct.badge_color, '#94A3B8') AS color, COUNT(*) AS value").
			Joins("JOIN exam_paper p ON p.id = d.paper_id").
			Joins("LEFT JOIN edu_class_type ct ON ct.id = d.recommended_class_type_id").
			Where("COALESCE(d.diag_kind, 'diagnostic') <> 'school_exam'"),
	).Group("ct.name, ct.badge_color").Order("value DESC").Scan(&classTypePie).Error

	var highTierCount, oneOnOneCount, totalPlaced int64
	for _, r := range classTypePie {
		totalPlaced += r.Value
		if strings.Contains(r.Name, "创新") || strings.Contains(r.Name, "实验") {
			highTierCount += r.Value
		}
		if strings.Contains(r.Name, "一对一") {
			oneOnOneCount += r.Value
		}
	}
	highTierRate := 0.0
	if totalPlaced > 0 {
		highTierRate = math.Round(float64(highTierCount)*1000.0/float64(totalPlaced)) / 10.0
	}

	// Bank hit rate for variant recommendations
	var totalRecs, bankRecs int64
	_ = h.db.Table("biz_variant_recommendation").Count(&totalRecs).Error
	_ = h.db.Table("biz_variant_recommendation").Where("rec_source = 'bank'").Count(&bankRecs).Error
	bankHitRate := 0.0
	if totalRecs > 0 {
		bankHitRate = math.Round(float64(bankRecs)*1000.0/float64(totalRecs)) / 10.0
	}

	// 2. Daily Diagnostic Trend (for ECharts Dual Area/Line Chart: 分班测引流 vs 校内卷诊断)
	type trendRow struct {
		Day             string `json:"day"`
		PlacementCount  int64  `json:"placement_count"`
		SchoolExamCount int64  `json:"school_exam_count"`
	}
	dailyTrend := make([]trendRow, 0)
	dayExpr := "TO_CHAR(d.created_at, 'YYYY-MM-DD')"
	if h.db.Dialector.Name() == "mysql" {
		dayExpr = "DATE_FORMAT(d.created_at, '%Y-%m-%d')"
	}
	_ = applyDiagFilters(
		h.db.Table("biz_diagnostic_record d").
			Select(dayExpr + ` AS day,
				SUM(CASE WHEN COALESCE(d.diag_kind, 'diagnostic') <> 'school_exam' THEN 1 ELSE 0 END) AS placement_count,
				SUM(CASE WHEN d.diag_kind = 'school_exam' THEN 1 ELSE 0 END) AS school_exam_count`).
			Joins("JOIN exam_paper p ON p.id = d.paper_id"),
	).Group(dayExpr).Order("day ASC").Limit(30).Scan(&dailyTrend).Error

	// 3. Campus Placement Class-Type Breakdown (Stacked Bar across 8 Learning Centers)
	type campusActivity struct {
		CampusID      int64  `json:"campus_id"`
		CampusName    string `json:"campus_name"`
		ClassTypeName string `json:"class_type_name"`
		BadgeColor    string `json:"badge_color"`
		ClassCount    int64  `json:"class_count"`
	}
	placementBreakdown := make([]campusActivity, 0)
	_ = applyDiagFilters(
		h.db.Table("biz_diagnostic_record d").
			Select("d.campus_id, c.name AS campus_name, COALESCE(ct.name, '未匹配') AS class_type_name, COALESCE(ct.badge_color, '#94A3B8') AS badge_color, COUNT(*) AS class_count").
			Joins("JOIN sys_campus c ON c.id = d.campus_id").
			Joins("JOIN exam_paper p ON p.id = d.paper_id").
			Joins("LEFT JOIN edu_class_type ct ON ct.id = d.recommended_class_type_id"),
	).Group("d.campus_id, c.name, ct.name, ct.badge_color").Scan(&placementBreakdown).Error

	// 4. Campus Operational Leaderboard (All 8 Learning Centers)
	type campusBoardRow struct {
		CampusID        int64   `json:"campus_id"`
		CampusName      string  `json:"campus_name"`
		TotalCount      int64   `json:"total_count"`
		PlacementCount  int64   `json:"placement_count"`
		SchoolExamCount int64   `json:"school_exam_count"`
		OneOnOneCount   int64   `json:"one_on_one_count"`
		AvgAccuracyRate float64 `json:"avg_accuracy_rate"`
	}
	campusLeaderboard := make([]campusBoardRow, 0)
	_ = applyDiagFilters(
		h.db.Table("biz_diagnostic_record d").
			Select(`c.id AS campus_id, c.name AS campus_name,
				COUNT(*) AS total_count,
				SUM(CASE WHEN COALESCE(d.diag_kind, 'diagnostic') <> 'school_exam' THEN 1 ELSE 0 END) AS placement_count,
				SUM(CASE WHEN d.diag_kind = 'school_exam' THEN 1 ELSE 0 END) AS school_exam_count,
				SUM(CASE WHEN ct.name LIKE '%一对一%' THEN 1 ELSE 0 END) AS one_on_one_count,
				ROUND(COALESCE(AVG(CASE WHEN d.paper_total_score > 0 THEN d.total_score * 100.0 / d.paper_total_score ELSE 0 END), 0), 1) AS avg_accuracy_rate`).
			Joins("JOIN sys_campus c ON c.id = d.campus_id").
			Joins("JOIN exam_paper p ON p.id = d.paper_id").
			Joins("LEFT JOIN edu_class_type ct ON ct.id = d.recommended_class_type_id"),
	).Group("c.id, c.name").Order("total_count DESC").Scan(&campusLeaderboard).Error

	// 5. Grade × Subject Enrollment & Average Score Matrix (for Teaching Research planning)
	type gradeSubjectRow struct {
		GradeName       string  `json:"grade_name"`
		SubjectName     string  `json:"subject_name"`
		TotalCount      int64   `json:"total_count"`
		AvgAccuracyRate float64 `json:"avg_accuracy_rate"`
	}
	gradeSubjectMatrix := make([]gradeSubjectRow, 0)
	_ = applyDiagFilters(
		h.db.Table("biz_diagnostic_record d").
			Select(`g.name AS grade_name, s.name AS subject_name,
				COUNT(*) AS total_count,
				ROUND(COALESCE(AVG(CASE WHEN d.paper_total_score > 0 THEN d.total_score * 100.0 / d.paper_total_score ELSE 0 END), 0), 1) AS avg_accuracy_rate`).
			Joins("JOIN exam_paper p ON p.id = d.paper_id").
			Joins("JOIN edu_grade g ON g.id = p.grade_id").
			Joins("JOIN edu_subject s ON s.id = p.subject_id"),
	).Group("g.sort_order, g.name, s.sort_order, s.name").Order("g.sort_order ASC, s.sort_order ASC").Scan(&gradeSubjectMatrix).Error

	// 6. Weakest Knowledge Points Top 10 (click bar for 8-campus comparison)
	type weakNodeRow struct {
		NodeID       int64   `json:"node_id"`
		NodeName     string  `json:"node_name"`
		AvgScoreRate float64 `json:"avg_score_rate"`
		SampleCount  int64   `json:"sample_count"`
	}
	weakNodes := make([]weakNodeRow, 0)
	_ = applyDiagFilters(
		h.db.Table("biz_diagnostic_detail dd").
			Select("n.id AS node_id, n.name AS node_name, ROUND(AVG(dd.score_rate) * 100, 1) AS avg_score_rate, COUNT(*) AS sample_count").
			Joins("JOIN biz_diagnostic_record d ON d.id = dd.record_id").
			Joins("JOIN exam_paper p ON p.id = d.paper_id").
			Joins("JOIN exam_question_node_rel r ON r.question_id = dd.question_id").
			Joins("JOIN edu_syllabus_node n ON n.id = r.node_id"),
	).Group("n.id, n.name").Order("avg_score_rate ASC").Limit(10).Scan(&weakNodes).Error

	// 7. High-Frequency Wrong Points Pie Distribution
	type pieSlice struct {
		Name  string `json:"name"`
		Value int64  `json:"value"`
	}
	weakPie := make([]pieSlice, 0)
	_ = applyDiagFilters(
		h.db.Table("biz_diagnostic_detail dd").
			Select("COALESCE(n.name, q.display_type, q.question_type) AS name, COUNT(*) AS value").
			Joins("JOIN biz_diagnostic_record d ON d.id = dd.record_id").
			Joins("JOIN exam_paper p ON p.id = d.paper_id").
			Joins("JOIN exam_question q ON q.id = dd.question_id").
			Joins("LEFT JOIN exam_question_node_rel r ON r.question_id = dd.question_id").
			Joins("LEFT JOIN edu_syllabus_node n ON n.id = r.node_id").
			Where("dd.is_wrong = ?", true),
	).Group("COALESCE(n.name, q.display_type, q.question_type)").Order("value DESC").Limit(8).Scan(&weakPie).Error

	// 8. High-Frequency Wrong Questions Top 10
	type wrongQRow struct {
		QuestionID   int64   `json:"question_id"`
		StemMD       string  `json:"stem_md"`
		QuestionType string  `json:"question_type"`
		WrongCount   int64   `json:"wrong_count"`
		AvgScoreRate float64 `json:"avg_score_rate"`
	}
	topWrongQuestions := make([]wrongQRow, 0)
	_ = applyDiagFilters(
		h.db.Table("biz_diagnostic_detail dd").
			Select("q.id AS question_id, q.stem_md, q.question_type, SUM(CASE WHEN dd.is_wrong THEN 1 ELSE 0 END) AS wrong_count, ROUND(AVG(dd.score_rate)*100, 1) AS avg_score_rate").
			Joins("JOIN biz_diagnostic_record d ON d.id = dd.record_id").
			Joins("JOIN exam_paper p ON p.id = d.paper_id").
			Joins("JOIN exam_question q ON q.id = dd.question_id"),
	).Group("q.id, q.stem_md, q.question_type").
		Having("SUM(CASE WHEN dd.is_wrong THEN 1 ELSE 0 END) > 0").
		Order("wrong_count DESC, avg_score_rate ASC").Limit(10).Scan(&topWrongQuestions).Error

	// 9. Syllabus Question Bank Coverage Alert (helps director decide which chapters need MCP question bank import)
	type healthRow struct {
		NodeID          int64  `json:"node_id"`
		NodeName        string `json:"node_name"`
		GradeID         int64  `json:"grade_id"`
		SubjectID       int64  `json:"subject_id"`
		ClassTypeID     int64  `json:"class_type_id"`
		ClassTypeName   string `json:"class_type_name"`
		QuestionCount   int64  `json:"question_count"`
		AIFallbackCount int64  `json:"ai_fallback_count"`
		AlertLevel      string `json:"alert_level"`
	}
	healthList := make([]healthRow, 0)
	hQ := h.db.Table("edu_syllabus_node n").
		Select(`n.id AS node_id, n.name AS node_name, n.grade_id, n.subject_id, n.class_type_id, ct.name AS class_type_name,
			COUNT(DISTINCT r.question_id) AS question_count,
			COUNT(DISTINCT CASE WHEN vr.rec_source = 'ai_generated' THEN vr.id END) AS ai_fallback_count`).
		Joins("JOIN edu_class_type ct ON ct.id = n.class_type_id").
		Joins("LEFT JOIN exam_question_node_rel r ON r.node_id = n.id").
		Joins("LEFT JOIN biz_variant_recommendation vr ON vr.node_id = n.id").
		Where("n.level >= 2")
	if gradeID > 0 {
		hQ = hQ.Where("n.grade_id = ?", gradeID)
	}
	if subjectID > 0 {
		hQ = hQ.Where("n.subject_id = ?", subjectID)
	}
	_ = hQ.Group("n.id, n.name, n.grade_id, n.subject_id, n.class_type_id, ct.name").
		Order("ai_fallback_count DESC, question_count ASC").Limit(15).Scan(&healthList).Error
	for i := range healthList {
		if healthList[i].QuestionCount == 0 {
			healthList[i].AlertLevel = "critical"
		} else if healthList[i].QuestionCount < 3 {
			healthList[i].AlertLevel = "warning"
		} else {
			healthList[i].AlertLevel = "healthy"
		}
	}

	// 10. Teacher Workload & Avg Accuracy Leaderboard
	type teacherNamedStat struct {
		TeacherName     string  `json:"teacher_name"`
		DiagCount       int64   `json:"diag_count"`
		SchoolCount     int64   `json:"school_count"`
		AvgAccuracyRate float64 `json:"avg_accuracy_rate"`
	}
	teacherByName := make([]teacherNamedStat, 0)
	_ = applyDiagFilters(
		h.db.Table("biz_diagnostic_record d").
			Select(`COALESCE(NULLIF(d.teacher_name, ''), '未填教师') AS teacher_name,
				SUM(CASE WHEN COALESCE(d.diag_kind, 'diagnostic') <> 'school_exam' THEN 1 ELSE 0 END) AS diag_count,
				SUM(CASE WHEN d.diag_kind = 'school_exam' THEN 1 ELSE 0 END) AS school_count,
				ROUND(COALESCE(AVG(CASE WHEN d.paper_total_score > 0 THEN d.total_score * 100.0 / d.paper_total_score ELSE 0 END), 0), 1) AS avg_accuracy_rate`).
			Joins("JOIN exam_paper p ON p.id = d.paper_id"),
	).Group("COALESCE(NULLIF(d.teacher_name, ''), '未填教师')").
		Order("diag_count DESC, school_count DESC").Limit(20).Scan(&teacherByName).Error

	response.OK(c, gin.H{
		"kpi": gin.H{
			"diagnostic_count":    diagCount,
			"placement_count":     placementCount,
			"school_exam_count":   schoolExamCount,
			"quiz_count":          quizCount,
			"avg_accuracy_rate":   math.Round(avgAccuracy*10) / 10,
			"high_tier_rate":      highTierRate,
			"one_on_one_count":    oneOnOneCount,
			"bank_hit_rate":       bankHitRate,
			"question_bank_total": questionBankTotal,
		},
		"daily_trend":           dailyTrend,
		"class_type_pie":        classTypePie,
		"placement_breakdown":   placementBreakdown,
		"campus_leaderboard":    campusLeaderboard,
		"grade_subject_matrix":  gradeSubjectMatrix,
		"weak_nodes":            weakNodes,
		"weak_distribution_pie": weakPie,
		"syllabus_health":       healthList,
		"top_wrong_questions":   topWrongQuestions,
		"teacher_by_name":       teacherByName,
	})
}

// CompareNodeAcrossCampuses compares mastery rate of a specific syllabus node across all campuses.
func (h *AnalyticsHandler) CompareNodeAcrossCampuses(c *gin.Context) {
	nodeID, _ := strconv.ParseInt(c.Param("nodeId"), 10, 64)
	type row struct {
		CampusID     int64   `json:"campus_id"`
		CampusName   string  `json:"campus_name"`
		AvgScoreRate float64 `json:"avg_score_rate"`
		SampleCount  int64   `json:"sample_count"`
	}
	rows := make([]row, 0)
	_ = h.db.Table("biz_diagnostic_detail dd").
		Select("d.campus_id, c.name AS campus_name, ROUND(AVG(dd.score_rate)*100, 1) AS avg_score_rate, COUNT(*) AS sample_count").
		Joins("JOIN biz_diagnostic_record d ON d.id = dd.record_id").
		Joins("JOIN sys_campus c ON c.id = d.campus_id").
		Joins("JOIN exam_question_node_rel r ON r.question_id = dd.question_id").
		Where("r.node_id = ?", nodeID).
		Group("d.campus_id, c.name").
		Order("avg_score_rate ASC").Scan(&rows).Error

	response.OK(c, rows)
}
