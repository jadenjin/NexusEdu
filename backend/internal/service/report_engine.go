package service

import (
	"fmt"
	"math"

	"gorm.io/gorm"
	"nexusedu/backend/internal/model"
)

// ReportEngine implements diagnostic (分班测), school_exam (校内试卷诊断), and quiz (随堂测验) report generation
// with: optional variant toggle, missing-syllabus omission, recommended curriculum outline, and per-question & total score rankings.
type ReportEngine struct {
	db *gorm.DB
	ai *AIService
}

func NewReportEngine(db *gorm.DB, ai *AIService) *ReportEngine {
	return &ReportEngine{db: db, ai: ai}
}

type ProgressCallback func(stage string, message string)

// GenerateDiagnosticReport builds and snapshots the complete report for both 分班测(diagnostic) and 校内试卷诊断(school_exam).
func (e *ReportEngine) GenerateDiagnosticReport(recordID int64, onProgress ProgressCallback) (model.JSONMap, error) {
	emit := func(stage, msg string) {
		if onProgress != nil {
			onProgress(stage, msg)
		}
	}

	var rec model.BizDiagnosticRecord
	if err := e.db.First(&rec, recordID).Error; err != nil {
		return nil, err
	}
	var student model.BizStudent
	_ = e.db.First(&student, rec.StudentID).Error
	var campus model.SysCampus
	_ = e.db.First(&campus, rec.CampusID).Error
	var paper model.ExamPaper
	_ = e.db.First(&paper, rec.PaperID).Error
	var grade model.EduGrade
	_ = e.db.First(&grade, paper.GradeID).Error
	var subject model.EduSubject
	_ = e.db.First(&subject, paper.SubjectID).Error

	diagKind := rec.DiagKind
	if diagKind == "" {
		diagKind = paper.PaperType
	}
	if diagKind == "" {
		diagKind = "diagnostic"
	}

	emit("loading", "正在加载逐题得分、排名数据与大纲映射...")

	var details []model.BizDiagnosticDetail
	if err := e.db.Where("record_id = ?", rec.ID).Order("id ASC").Find(&details).Error; err != nil {
		return nil, err
	}

	// Compute overall total score ranking among all submissions of the same paper
	var totalParticipants int64
	var higherCount int64
	var avgTotal float64
	_ = e.db.Model(&model.BizDiagnosticRecord{}).Where("paper_id = ?", rec.PaperID).Count(&totalParticipants).Error
	_ = e.db.Model(&model.BizDiagnosticRecord{}).Where("paper_id = ? AND total_score > ?", rec.PaperID, rec.TotalScore).Count(&higherCount).Error
	_ = e.db.Model(&model.BizDiagnosticRecord{}).Select("COALESCE(AVG(total_score), 0)").Where("paper_id = ?", rec.PaperID).Scan(&avgTotal).Error

	totalRank := higherCount + 1
	beatPercent := 100.0
	if totalParticipants > 1 {
		beatPercent = round2(float64(totalParticipants-totalRank) * 100.0 / float64(totalParticipants-1))
	}

	type nodeAcc struct {
		NodeID   int64
		NodeName string
		Earned   float64
		Max      float64
	}
	nodeStats := make(map[int64]*nodeAcc)
	var allQuestionAnalysis []map[string]any
	var wrongItems []map[string]any
	var wrongQuestionSyllabus []map[string]any
	var weakNodeNames []string
	seenWeakNode := make(map[string]bool)

	_ = e.db.Where("biz_type = ? AND biz_record_id = ?", "diagnostic", rec.ID).Delete(&model.BizVariantRecommendation{}).Error
	var variantCards []map[string]any
	missingVariantCount := 0

	for idx, d := range details {
		var pq model.ExamPaperQuestion
		_ = e.db.First(&pq, d.PaperQuestionID).Error
		var q model.ExamQuestion
		if err := e.db.First(&q, d.QuestionID).Error; err != nil {
			continue
		}

		// Per-question rank & average rate across all submissions of this paper_question_id
		var qSamples int64
		var qHigher int64
		var qAvgRate float64
		_ = e.db.Model(&model.BizDiagnosticDetail{}).Where("paper_question_id = ?", d.PaperQuestionID).Count(&qSamples).Error
		_ = e.db.Model(&model.BizDiagnosticDetail{}).Where("paper_question_id = ? AND actual_score > ?", d.PaperQuestionID, d.ActualScore).Count(&qHigher).Error
		_ = e.db.Model(&model.BizDiagnosticDetail{}).Select("COALESCE(AVG(score_rate), 0)").Where("paper_question_id = ?", d.PaperQuestionID).Scan(&qAvgRate).Error
		qRank := qHigher + 1

		// Find syllabus nodes bound to this question (if none, keep empty — DO NOT invent fake syllabus label!)
		var rels []struct {
			NodeID   int64
			NodeName string
			Level    int16
			ParentID *int64
		}
		_ = e.db.Table("exam_question_node_rel r").
			Select("r.node_id, n.name AS node_name, n.level, n.parent_id").
			Joins("JOIN edu_syllabus_node n ON n.id = r.node_id").
			Where("r.question_id = ?", q.ID).
			Scan(&rels).Error

		var primaryNodeID *int64
		primaryNodeName := "" // Empty when unmapped so UI hides syllabus hint cleanly
		matchedLessons := make([]string, 0)
		seenLesson := map[string]bool{}

		for _, r := range rels {
			if primaryNodeID == nil {
				nid := r.NodeID
				primaryNodeID = &nid
				primaryNodeName = r.NodeName
			}
			// Walk up to the Level-2 Lesson node (e.g. "第1讲 混合运算与数量关系") when bound to a Level-3 leaf point
			lessonName := r.NodeName
			if r.Level >= 3 && r.ParentID != nil {
				var parent model.EduSyllabusNode
				if e.db.First(&parent, *r.ParentID).Error == nil && parent.Name != "" {
					lessonName = parent.Name
				}
			}
			if lessonName != "" && !seenLesson[lessonName] {
				seenLesson[lessonName] = true
				matchedLessons = append(matchedLessons, lessonName)
			}
			acc, ok := nodeStats[r.NodeID]
			if !ok {
				acc = &nodeAcc{NodeID: r.NodeID, NodeName: r.NodeName}
				nodeStats[r.NodeID] = acc
			}
			acc.Earned += d.ActualScore
			acc.Max += d.MaxScore
		}

		// Extract knowledge_point, knowledge_analysis (考点讲解), difficulty_label from content_json
		knowledgePoint := ""
		if kp, ok := q.ContentJSON["knowledge_point_hint"].(string); ok && kp != "" {
			knowledgePoint = kp
		} else if primaryNodeName != "" {
			knowledgePoint = primaryNodeName
		}

		knowledgeAnalysis := ""
		if ka, ok := q.ContentJSON["knowledge_analysis"].(string); ok && ka != "" {
			knowledgeAnalysis = ka
		} else if q.AnalysisMD != "" {
			knowledgeAnalysis = q.AnalysisMD
		} else {
			knowledgeAnalysis = buildWrongReason(q.QuestionType, knowledgePoint, d.RubricScores)
		}

		diffLabel := ""
		if dl, ok := q.ContentJSON["difficulty_label"].(string); ok && dl != "" {
			diffLabel = dl
		} else if q.Difficulty <= 2 {
			diffLabel = "基础"
		} else if q.Difficulty == 3 {
			diffLabel = "进阶"
		} else {
			diffLabel = "拔高"
		}

		lostScore := round2(d.MaxScore - d.ActualScore)
		lossType := "部分失分"
		if d.ActualScore <= 0 {
			lossType = "整题失分"
		}

		qItem := map[string]any{
			"question_no":        pq.QuestionNo,
			"section_title":      pq.SectionTitle,
			"question_id":        q.ID,
			"question_type":      q.QuestionType,
			"display_type":       q.DisplayType,
			"node_name":          primaryNodeName,
			"knowledge_point":    knowledgePoint,
			"knowledge_analysis": knowledgeAnalysis,
			"difficulty_label":   diffLabel,
			"matched_lessons":    matchedLessons,
			"max_score":          d.MaxScore,
			"actual_score":       d.ActualScore,
			"lost_score":         lostScore,
			"loss_type":          lossType,
			"score_rate":         round2(safeRate(d.ActualScore, d.MaxScore) * 100),
			"question_avg_rate":  round2(qAvgRate * 100),
			"question_rank":      qRank,
			"question_samples":   qSamples,
			"is_wrong":           d.ActualScore < d.MaxScore,
			"stem_md":            q.StemMD,
			"answer_md":          q.AnswerMD,
			"analysis_md":        q.AnalysisMD,
			"rubric_scores":      d.RubricScores,
			"reason":             buildWrongReason(q.QuestionType, knowledgePoint, d.RubricScores),
		}
		allQuestionAnalysis = append(allQuestionAnalysis, qItem)

		if d.ActualScore < d.MaxScore {
			weakLabel := knowledgePoint
			if weakLabel == "" {
				weakLabel = primaryNodeName
			}
			if weakLabel != "" && !seenWeakNode[weakLabel] {
				seenWeakNode[weakLabel] = true
				weakNodeNames = append(weakNodeNames, weakLabel)
			}
			wrongItems = append(wrongItems, qItem)

			// 错题对应的课程大纲：仅分班测(diagnostic)展示，且仅包含实际匹配到课程大纲的错题
			if diagKind == "diagnostic" && len(matchedLessons) > 0 {
				kpTitle := knowledgePoint
				if kpTitle == "" {
					kpTitle = primaryNodeName
				}
				wrongQuestionSyllabus = append(wrongQuestionSyllabus, map[string]any{
					"question_no":     pq.QuestionNo,
					"knowledge_point": kpTitle,
					"lessons":         matchedLessons,
				})
			}

			if rec.GenerateVariants {
				emit("variants", fmt.Sprintf("正在为第 %s 题匹配巩固变式题...", pq.QuestionNo))
				vCard := e.RecommendVariant("diagnostic", rec.ID, q, primaryNodeID, knowledgePoint, idx+1)
				if vCard != nil {
					vCard["source_question_no"] = pq.QuestionNo
					vCard["knowledge_point"] = knowledgePoint
					variantCards = append(variantCards, vCard)
				} else {
					missingVariantCount++
				}
			}
		}
	}

	var masteryList []map[string]any
	for _, acc := range nodeStats {
		rate := round2(safeRate(acc.Earned, acc.Max) * 100)
		masteryList = append(masteryList, map[string]any{
			"node_id":   acc.NodeID,
			"node_name": acc.NodeName,
			"earned":    acc.Earned,
			"max":       acc.Max,
			"rate":      rate,
		})
	}

	// Placement rule text, recommended class syllabus outline & original syllabus image
	var recClassName, recBadgeColor, recRuleText, ruleRange string
	var recommendedSyllabus []map[string]any
	var originalSyllabusImage map[string]any

	if diagKind == "diagnostic" && rec.RecommendedClassTypeID != nil {
		var ct model.EduClassType
		if e.db.First(&ct, *rec.RecommendedClassTypeID).Error == nil {
			recClassName = ct.Name
			recBadgeColor = ct.BadgeColor
		}
		var rule model.ExamPlacementRule
		if e.db.Where("paper_id = ? AND class_type_id = ?", rec.PaperID, *rec.RecommendedClassTypeID).First(&rule).Error == nil {
			recRuleText = rule.RecommendationText
			ruleRange = fmt.Sprintf("%.0f~%.0f分", rule.MinScore, rule.MaxScore)
		}
		recommendedSyllabus = e.buildClassSyllabusSummary(paper.GradeID, paper.SubjectID, *rec.RecommendedClassTypeID)
		originalSyllabusImage = e.resolveOriginalSyllabusImage(paper.GradeID, paper.SubjectID, *rec.RecommendedClassTypeID, grade.Name, subject.Name)
	} else if diagKind == "diagnostic" {
		originalSyllabusImage = e.resolveOriginalSyllabusImage(paper.GradeID, paper.SubjectID, 0, grade.Name, subject.Name)
	}
	// Note: school_exam (校内试卷诊断) intentionally omits recommendedSyllabus, wrongQuestionSyllabus, and originalSyllabusImage!

	emit("summary", "正在生成个性化综合诊断结论...")
	overallSummary := e.ai.GenerateWeaknessDiagnosis(student.Name, weakNodeNames, len(wrongItems))

	variantNotice := ""
	if rec.GenerateVariants && missingVariantCount > 0 {
		variantNotice = fmt.Sprintf("有 %d 道错题在当前题库中尚未找到同考点变式题，且后台尚未配置服务端 AI Key，为保证质量已跳过低质占位题。可通过本地 AI (MCP) 导入对应年级学科的题库，或在后台「AI 与 MCP 配置 → AI 模型配置」填入 API Key 后点击「重新生成」。", missingVariantCount)
	}

	snapshot := model.JSONMap{
		"diag_kind":               diagKind,
		"student_name":            student.Name,
		"teacher_name":            rec.TeacherName,
		"campus_name":             campus.Name,
		"grade_name":              grade.Name,
		"subject_name":            subject.Name,
		"paper_title":             paper.Title,
		"season":                  paper.Season,
		"lecture_no":              paper.LectureNo,
		"total_score":             rec.TotalScore,
		"paper_total_score":       rec.PaperTotalScore,
		"accuracy_rate":           round2(safeRate(rec.TotalScore, rec.PaperTotalScore) * 100),
		"total_rank":              totalRank,
		"total_participants":      totalParticipants,
		"beat_percent":            beatPercent,
		"paper_avg_score":         round2(avgTotal),
		"recommended_class":       recClassName,
		"recommended_color":       recBadgeColor,
		"recommended_range":       ruleRange,
		"recommendation_text":     recRuleText,
		"recommended_syllabus":    recommendedSyllabus,
		"wrong_question_syllabus": wrongQuestionSyllabus,
		"original_syllabus_image": originalSyllabusImage,
		"overall_diagnosis":       overallSummary,
		"weak_knowledge_points":   weakNodeNames,
		"knowledge_mastery":       masteryList,
		"all_questions":           allQuestionAnalysis,
		"wrong_questions":         wrongItems,
		"generate_variants":       rec.GenerateVariants,
		"variant_questions":       variantCards,
		"variant_notice":          variantNotice,
	}

	if err := e.db.Model(&rec).Updates(map[string]any{
		"report_status":   "ready",
		"report_snapshot": snapshot,
	}).Error; err != nil {
		return nil, err
	}
	emit("done", "诊断报告生成完成")
	return snapshot, nil
}

func (e *ReportEngine) resolveOriginalSyllabusImage(gradeID, subjectID, preferredClassTypeID int64, gradeName, subjectName string) map[string]any {
	var img model.EduSyllabusImage
	found := false
	// 1. Exact match for recommended class type
	if preferredClassTypeID > 0 {
		if e.db.Where("grade_id = ? AND subject_id = ? AND class_type_id = ?", gradeID, subjectID, preferredClassTypeID).First(&img).Error == nil {
			found = true
		}
	}
	// 2. Fallback to 成长班 if recommended class (e.g. 一对一) has no separate poster
	if !found {
		var growthCT model.EduClassType
		if e.db.Where("name = ?", "成长班").First(&growthCT).Error == nil {
			if e.db.Where("grade_id = ? AND subject_id = ? AND class_type_id = ?", gradeID, subjectID, growthCT.ID).First(&img).Error == nil {
				found = true
			}
		}
	}
	// 3. Fallback to any uploaded syllabus poster for this grade + subject
	if !found {
		if e.db.Where("grade_id = ? AND subject_id = ?", gradeID, subjectID).Order("id ASC").First(&img).Error == nil {
			found = true
		}
	}
	if !found || img.ImageURL == "" {
		return nil
	}
	var ct model.EduClassType
	_ = e.db.First(&ct, img.ClassTypeID).Error
	return map[string]any{
		"image_url":       img.ImageURL,
		"class_type_id":   img.ClassTypeID,
		"class_type_name": ct.Name,
		"grade_name":      gradeName,
		"subject_name":    subjectName,
		"title":           img.Title,
	}
}

func (e *ReportEngine) buildClassSyllabusSummary(gradeID, subjectID, classTypeID int64) []map[string]any {
	var nodes []model.EduSyllabusNode
	_ = e.db.Where("grade_id = ? AND subject_id = ? AND class_type_id = ? AND level <= 2", gradeID, subjectID, classTypeID).
		Order("level ASC, sort_order ASC, id ASC").Find(&nodes).Error
	if len(nodes) == 0 {
		return nil
	}
	byParent := map[int64][]string{}
	var roots []model.EduSyllabusNode
	for _, n := range nodes {
		if n.ParentID == nil {
			roots = append(roots, n)
		} else {
			byParent[*n.ParentID] = append(byParent[*n.ParentID], n.Name)
		}
	}
	out := make([]map[string]any, 0, len(roots))
	for _, r := range roots {
		out = append(out, map[string]any{
			"module":  r.Name,
			"lessons": byParent[r.ID],
		})
	}
	return out
}

// GenerateQuizReport builds and snapshots the 《随堂学情与变式分析报告》.
func (e *ReportEngine) GenerateQuizReport(recordID int64, onProgress ProgressCallback) (model.JSONMap, error) {
	emit := func(stage, msg string) {
		if onProgress != nil {
			onProgress(stage, msg)
		}
	}

	var rec model.BizQuizRecord
	if err := e.db.First(&rec, recordID).Error; err != nil {
		return nil, err
	}
	var paper model.ExamPaper
	_ = e.db.First(&paper, rec.PaperID).Error
	var grade model.EduGrade
	_ = e.db.First(&grade, paper.GradeID).Error
	var subject model.EduSubject
	_ = e.db.First(&subject, paper.SubjectID).Error

	var details []model.BizQuizDetail
	if err := e.db.Where("record_id = ?", rec.ID).Order("id ASC").Find(&details).Error; err != nil {
		return nil, err
	}

	_ = e.db.Where("biz_type = ? AND biz_record_id = ?", "quiz", rec.ID).Delete(&model.BizVariantRecommendation{}).Error

	var questionRates []map[string]any
	var lowRateItems []map[string]any
	var variantCards []map[string]any
	var weakNodeNames []string
	seenWeak := make(map[string]bool)
	missingQuizVariants := 0

	for idx, d := range details {
		var pq model.ExamPaperQuestion
		_ = e.db.First(&pq, d.PaperQuestionID).Error
		var q model.ExamQuestion
		if err := e.db.First(&q, d.QuestionID).Error; err != nil {
			continue
		}

		var rel struct {
			NodeID   int64
			NodeName string
		}
		_ = e.db.Table("exam_question_node_rel r").
			Select("r.node_id, n.name AS node_name").
			Joins("JOIN edu_syllabus_node n ON n.id = r.node_id").
			Where("r.question_id = ?", q.ID).
			First(&rel).Error

		var nodeID *int64
		nodeName := ""
		if rel.NodeID > 0 {
			nid := rel.NodeID
			nodeID = &nid
			nodeName = rel.NodeName
		}

		knowledgePoint := ""
		if kp, ok := q.ContentJSON["knowledge_point_hint"].(string); ok && kp != "" {
			knowledgePoint = kp
		} else if nodeName != "" {
			knowledgePoint = nodeName
		}
		knowledgeAnalysis := ""
		if ka, ok := q.ContentJSON["knowledge_analysis"].(string); ok && ka != "" {
			knowledgeAnalysis = ka
		} else if q.AnalysisMD != "" {
			knowledgeAnalysis = q.AnalysisMD
		}
		diffLabel := ""
		if dl, ok := q.ContentJSON["difficulty_label"].(string); ok && dl != "" {
			diffLabel = dl
		} else if q.Difficulty <= 2 {
			diffLabel = "基础"
		} else if q.Difficulty == 3 {
			diffLabel = "进阶"
		} else {
			diffLabel = "拔高"
		}

		pct := round2(d.ScoreRate * 100)
		questionRates = append(questionRates, map[string]any{
			"question_no":     pq.QuestionNo,
			"node_name":       nodeName,
			"knowledge_point": knowledgePoint,
			"score_rate":      pct,
			"is_low_rate":     d.ScoreRate < 0.6,
		})

		if d.ScoreRate < 0.6 {
			weakLabel := knowledgePoint
			if weakLabel == "" {
				weakLabel = nodeName
			}
			if weakLabel != "" && !seenWeak[weakLabel] {
				seenWeak[weakLabel] = true
				weakNodeNames = append(weakNodeNames, weakLabel)
			}
			tipTarget := "核心审题切入点"
			if weakLabel != "" {
				tipTarget = fmt.Sprintf("「%s」核心审题切入点", weakLabel)
			}
			lowRateItems = append(lowRateItems, map[string]any{
				"question_no":        pq.QuestionNo,
				"section_title":      pq.SectionTitle,
				"question_id":        q.ID,
				"question_type":      q.QuestionType,
				"node_name":          nodeName,
				"knowledge_point":    knowledgePoint,
				"knowledge_analysis": knowledgeAnalysis,
				"difficulty_label":   diffLabel,
				"score_rate":         pct,
				"stem_md":            q.StemMD,
				"answer_md":          q.AnswerMD,
				"analysis_md":        q.AnalysisMD,
				"review_tip":         fmt.Sprintf("本题班级得分率仅 %.1f%%，建议下节课前用 5 分钟重讲%s并做板演抽查。", pct, tipTarget),
			})

			emit("variants", fmt.Sprintf("正在为低分共性题第 %s 题推荐巩固变式题...", pq.QuestionNo))
			vCard := e.RecommendVariant("quiz", rec.ID, q, nodeID, knowledgePoint, idx+1)
			if vCard != nil {
				vCard["source_question_no"] = pq.QuestionNo
				vCard["knowledge_point"] = knowledgePoint
				variantCards = append(variantCards, vCard)
			} else {
				missingQuizVariants++
			}
		}
	}

	emit("summary", "正在生成随堂教学复盘结论...")
	summary := e.ai.GenerateWeaknessDiagnosis(rec.LessonName, weakNodeNames, len(lowRateItems))
	quizVariantNotice := ""
	if missingQuizVariants > 0 {
		quizVariantNotice = fmt.Sprintf("有 %d 道低分共性题在题库中暂无同考点题目且后台未配置 AI Key，已跳过占位题。", missingQuizVariants)
	}

	snapshot := model.JSONMap{
		"lesson_name":       rec.LessonName,
		"paper_title":       paper.Title,
		"grade_name":        grade.Name,
		"subject_name":      subject.Name,
		"avg_score_rate":    round2(rec.AvgScoreRate * 100),
		"low_rate_count":    len(lowRateItems),
		"weak_nodes":        weakNodeNames,
		"teaching_summary":  summary,
		"question_rates":    questionRates,
		"common_errors":     lowRateItems,
		"variant_questions": variantCards,
		"variant_notice":    quizVariantNotice,
	}

	if err := e.db.Model(&rec).Updates(map[string]any{
		"report_status":   "ready",
		"report_snapshot": snapshot,
	}).Error; err != nil {
		return nil, err
	}
	emit("done", "随堂学情报告生成完成")
	return snapshot, nil
}

// RecommendVariant implements multi-tier "Bank First (Exact Node -> Same Lecture -> Same Knowledge Point), Real AI Fallback (No Fake Placeholders)".
func (e *ReportEngine) RecommendVariant(bizType string, bizRecordID int64, source model.ExamQuestion, nodeID *int64, nodeName string, sortOrder int) map[string]any {
	var bankMatch model.ExamQuestion
	foundBank := false

	// Tier 1: Exact same syllabus node + same question type
	if nodeID != nil {
		if e.db.Table("exam_question q").
			Joins("JOIN exam_question_node_rel r ON r.question_id = q.id").
			Where("r.node_id = ? AND q.id <> ? AND q.source <> 'ai_generated' AND q.question_type = ?", *nodeID, source.ID, source.QuestionType).
			Order("q.id DESC").First(&bankMatch).Error == nil && bankMatch.ID > 0 {
			foundBank = true
		}
		// Tier 2: Exact same syllabus node (any question type)
		if !foundBank {
			if e.db.Table("exam_question q").
				Joins("JOIN exam_question_node_rel r ON r.question_id = q.id").
				Where("r.node_id = ? AND q.id <> ? AND q.source <> 'ai_generated'", *nodeID, source.ID).
				Order("q.id DESC").First(&bankMatch).Error == nil && bankMatch.ID > 0 {
				foundBank = true
			}
		}
		// Tier 3: Sibling nodes under the same Lecture (same parent_id)
		if !foundBank {
			var curNode model.EduSyllabusNode
			if e.db.First(&curNode, *nodeID).Error == nil && curNode.ParentID != nil {
				if e.db.Table("exam_question q").
					Joins("JOIN exam_question_node_rel r ON r.question_id = q.id").
					Joins("JOIN edu_syllabus_node n ON n.id = r.node_id").
					Where("(n.parent_id = ? OR n.id = ?) AND q.id <> ? AND q.source <> 'ai_generated'", *curNode.ParentID, *curNode.ParentID, source.ID).
					Order("q.id DESC").First(&bankMatch).Error == nil && bankMatch.ID > 0 {
					foundBank = true
				}
			}
		}
	}

	// Tier 4: Match by knowledge_point keyword in same grade + subject (for questions imported with knowledge_point)
	if !foundBank && nodeName != "" {
		if e.db.Model(&model.ExamQuestion{}).
			Where("grade_id = ? AND subject_id = ? AND id <> ? AND source <> 'ai_generated' AND CAST(content_json AS TEXT) LIKE ?",
				source.GradeID, source.SubjectID, source.ID, "%"+nodeName+"%").
			Order("id DESC").First(&bankMatch).Error == nil && bankMatch.ID > 0 {
			foundBank = true
		}
	}

	if foundBank && bankMatch.ID > 0 {
		recID := bankMatch.ID
		_ = e.db.Create(&model.BizVariantRecommendation{
			BizType:               bizType,
			BizRecordID:           bizRecordID,
			SourceQuestionID:      source.ID,
			NodeID:                nodeID,
			RecommendedQuestionID: &recID,
			RecSource:             "bank",
			SortOrder:             sortOrder,
		}).Error

		return map[string]any{
			"question_id":   bankMatch.ID,
			"node_name":     nodeName,
			"rec_source":    "bank",
			"question_type": bankMatch.QuestionType,
			"display_type":  bankMatch.DisplayType,
			"stem_md":       bankMatch.StemMD,
			"answer_md":     bankMatch.AnswerMD,
			"analysis_md":   bankMatch.AnalysisMD,
			"content_json":  bankMatch.ContentJSON,
			"need_review":   false,
		}
	}

	generated := e.ai.GenerateVariant(source, nodeName)
	// If no AI API Key is configured, do NOT persist or emit a fake template placeholder question!
	if generated.ModelUsed == "none" || generated.StemMD == "" {
		return nil
	}
	aiQ := model.ExamQuestion{
		GradeID:      source.GradeID,
		SubjectID:    source.SubjectID,
		QuestionType: generated.QuestionType,
		DisplayType:  generated.DisplayType,
		StemMD:       generated.StemMD,
		AnswerMD:     generated.AnswerMD,
		AnalysisMD:   generated.AnalysisMD,
		ContentJSON:  generated.ContentJSON,
		DefaultScore: source.DefaultScore,
		Difficulty:   source.Difficulty,
		Source:       "ai_generated",
		AIMeta:       model.JSONMap{"model": generated.ModelUsed, "source_question_id": source.ID},
		NeedReview:   generated.NeedReview,
	}
	var savedID *int64
	if err := e.db.Create(&aiQ).Error; err == nil {
		id := aiQ.ID
		savedID = &id
		if nodeID != nil {
			_ = e.db.Create(&model.ExamQuestionNodeRel{
				QuestionID:  aiQ.ID,
				NodeID:      *nodeID,
				MatchSource: "ai_fallback",
				IsVerified:  false,
			}).Error
		}
	}

	_ = e.db.Create(&model.BizVariantRecommendation{
		BizType:               bizType,
		BizRecordID:           bizRecordID,
		SourceQuestionID:      source.ID,
		NodeID:                nodeID,
		RecommendedQuestionID: savedID,
		RecSource:             "ai_generated",
		SortOrder:             sortOrder,
	}).Error

	return map[string]any{
		"question_id":   aiQ.ID,
		"node_name":     nodeName,
		"rec_source":    "ai_generated",
		"question_type": generated.QuestionType,
		"display_type":  generated.DisplayType,
		"stem_md":       generated.StemMD,
		"answer_md":     generated.AnswerMD,
		"analysis_md":   generated.AnalysisMD,
		"content_json":  generated.ContentJSON,
		"need_review":   generated.NeedReview,
	}
}

func buildWrongReason(qType, nodeName string, rubric model.JSONMap) string {
	target := "本题核心考点"
	if nodeName != "" {
		target = fmt.Sprintf("「%s」", nodeName)
	}
	if qType == "essay" && len(rubric) > 0 {
		return fmt.Sprintf("写作维度得分存在提升空间，建议结合%s评分细则针对性打磨弱项维度。", target)
	}
	switch qType {
	case "single_choice", "multi_choice", "true_false":
		return fmt.Sprintf("对%s核心概念辨析不够牢固，易受干扰项影响。", target)
	case "fill_blank":
		return fmt.Sprintf("%s基础运算或关键细节记忆存在疏漏。", target)
	default:
		return fmt.Sprintf("%s解题条件转化与分步推导不够完整，需强化规范作答。", target)
	}
}

func safeRate(a, b float64) float64 {
	if b <= 0 {
		return 0
	}
	return a / b
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}
