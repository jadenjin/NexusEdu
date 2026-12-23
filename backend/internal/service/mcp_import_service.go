package service

import (
	"encoding/base64"
	"fmt"
	"strings"

	"gorm.io/gorm"
	"nexusedu/backend/internal/model"
	"nexusedu/backend/internal/pkg/storage"
)

// =============================================================================
// 1. Shared Scope Resolution & Live Syllabus Context Builder
// =============================================================================

var gradeAliasMap = map[string]string{
	"3年级": "三年级", "小三": "三年级", "三": "三年级",
	"4年级": "四年级", "小四": "四年级", "四": "四年级",
	"5年级": "五年级", "小五": "五年级", "五": "五年级",
	"6年级": "六年级", "小六": "六年级", "六": "六年级",
}

func ResolveGrade(db *gorm.DB, gradeID int64, gradeName string) (*model.EduGrade, error) {
	var g model.EduGrade
	if gradeID > 0 {
		if err := db.First(&g, gradeID).Error; err == nil {
			return &g, nil
		}
	}
	name := strings.TrimSpace(gradeName)
	if alias, ok := gradeAliasMap[name]; ok {
		name = alias
	}
	if name != "" {
		if err := db.Where("name = ?", name).First(&g).Error; err == nil {
			return &g, nil
		}
	}
	var all []model.EduGrade
	_ = db.Order("sort_order ASC, id ASC").Find(&all).Error
	names := make([]string, 0, len(all))
	for _, it := range all {
		names = append(names, it.Name)
	}
	return nil, fmt.Errorf("未找到对应年级「%s」，当前系统仅开放：%s", gradeName, strings.Join(names, " / "))
}

func ResolveSubject(db *gorm.DB, subjectID int64, subjectName string) (*model.EduSubject, error) {
	var s model.EduSubject
	if subjectID > 0 {
		if err := db.First(&s, subjectID).Error; err == nil {
			return &s, nil
		}
	}
	name := strings.TrimSpace(subjectName)
	if name != "" {
		if err := db.Where("name = ?", name).First(&s).Error; err == nil {
			return &s, nil
		}
	}
	var all []model.EduSubject
	_ = db.Order("sort_order ASC, id ASC").Find(&all).Error
	names := make([]string, 0, len(all))
	for _, it := range all {
		names = append(names, it.Name)
	}
	return nil, fmt.Errorf("未找到对应学科「%s」，当前系统可选学科：%s", subjectName, strings.Join(names, " / "))
}

type SyllabusOutlineNode struct {
	ID          int64                 `json:"id"`
	Name        string                `json:"name"`
	Description string                `json:"description,omitempty"`
	Level       int16                 `json:"level"`
	Children    []SyllabusOutlineNode `json:"children,omitempty"`
}

type SyllabusClassOutline struct {
	ClassTypeID   int64                 `json:"class_type_id"`
	ClassTypeName string                `json:"class_type_name"`
	Nodes         []SyllabusOutlineNode `json:"nodes"`
}

type SyllabusContext struct {
	Grade        model.EduGrade         `json:"grade"`
	Subject      model.EduSubject       `json:"subject"`
	ClassTypes   []SyllabusClassOutline `json:"class_types"`
	NodeCount    int                    `json:"node_count"`
	SyllabusText string                 `json:"syllabus_text"`
}

// BuildSyllabusContext loads the complete syllabus tree for a specific Grade + Subject across all class types,
// returning both structured trees and a compact LLM-friendly text block with exact [node_id=...] tags.
func BuildSyllabusContext(db *gorm.DB, gradeID int64, gradeName string, subjectID int64, subjectName string) (*SyllabusContext, error) {
	g, err := ResolveGrade(db, gradeID, gradeName)
	if err != nil {
		return nil, err
	}
	sub, err := ResolveSubject(db, subjectID, subjectName)
	if err != nil {
		return nil, err
	}

	var cts []model.EduClassType
	_ = db.Order("sort_order ASC, id ASC").Find(&cts).Error
	ctNameMap := map[int64]string{}
	for _, ct := range cts {
		ctNameMap[ct.ID] = ct.Name
	}

	var nodes []model.EduSyllabusNode
	_ = db.Where("grade_id = ? AND subject_id = ?", g.ID, sub.ID).
		Order("class_type_id ASC, level ASC, sort_order ASC, id ASC").
		Find(&nodes).Error

	// Group nodes by class_type_id and build nested trees
	byCT := map[int64][]model.EduSyllabusNode{}
	for _, n := range nodes {
		byCT[n.ClassTypeID] = append(byCT[n.ClassTypeID], n)
	}

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("【当前系统 %s · %s 课程大纲树（共 %d 个节点，请优先匹配叶节点 node_id）】\n", g.Name, sub.Name, len(nodes)))

	outlines := make([]SyllabusClassOutline, 0)
	for _, ct := range cts {
		ctNodes := byCT[ct.ID]
		if len(ctNodes) == 0 {
			continue
		}
		childrenMap := map[int64][]model.EduSyllabusNode{}
		roots := make([]model.EduSyllabusNode, 0)
		for _, n := range ctNodes {
			if n.ParentID == nil || *n.ParentID == 0 {
				roots = append(roots, n)
			} else {
				childrenMap[*n.ParentID] = append(childrenMap[*n.ParentID], n)
			}
		}

		var buildTree func(list []model.EduSyllabusNode, depth int) []SyllabusOutlineNode
		buildTree = func(list []model.EduSyllabusNode, depth int) []SyllabusOutlineNode {
			res := make([]SyllabusOutlineNode, 0, len(list))
			indent := strings.Repeat("  ", depth)
			for _, item := range list {
				kids := buildTree(childrenMap[item.ID], depth+1)
				res = append(res, SyllabusOutlineNode{
					ID:          item.ID,
					Name:        item.Name,
					Description: item.Description,
					Level:       item.Level,
					Children:    kids,
				})
				sb.WriteString(fmt.Sprintf("%s- [node_id=%d] %s\n", indent, item.ID, item.Name))
			}
			return res
		}

		sb.WriteString(fmt.Sprintf("\n### 班型：%s (class_type_id=%d)\n", ct.Name, ct.ID))
		// Write text lines cleanly in top-down order
		var renderText func(list []SyllabusOutlineNode, depth int)
		built := func(list []model.EduSyllabusNode) []SyllabusOutlineNode {
			var rec func(arr []model.EduSyllabusNode) []SyllabusOutlineNode
			rec = func(arr []model.EduSyllabusNode) []SyllabusOutlineNode {
				r := make([]SyllabusOutlineNode, 0, len(arr))
				for _, it := range arr {
					r = append(r, SyllabusOutlineNode{
						ID:          it.ID,
						Name:        it.Name,
						Description: it.Description,
						Level:       it.Level,
						Children:    rec(childrenMap[it.ID]),
					})
				}
				return r
			}
			return rec(list)
		}(roots)
		_ = buildTree
		renderText = func(list []SyllabusOutlineNode, depth int) {
			indent := strings.Repeat("  ", depth)
			for _, it := range list {
				if it.Description != "" {
					sb.WriteString(fmt.Sprintf("%s- [node_id=%d] %s（%s）\n", indent, it.ID, it.Name, it.Description))
				} else {
					sb.WriteString(fmt.Sprintf("%s- [node_id=%d] %s\n", indent, it.ID, it.Name))
				}
				if len(it.Children) > 0 {
					renderText(it.Children, depth+1)
				}
			}
		}
		renderText(built, 0)

		outlines = append(outlines, SyllabusClassOutline{
			ClassTypeID:   ct.ID,
			ClassTypeName: ct.Name,
			Nodes:         built,
		})
	}

	if len(nodes) == 0 {
		sb.WriteString("（当前该年级该学科尚未导入课程大纲，因此所有题目的 syllabus_node_ids 请留空 []，knowledge_point 可填写你识别出的考点或留空。）\n")
	}

	return &SyllabusContext{
		Grade:        *g,
		Subject:      *sub,
		ClassTypes:   outlines,
		NodeCount:    len(nodes),
		SyllabusText: sb.String(),
	}, nil
}

// BuildPaperParsePromptWithSyllabus injects the live Grade + Subject + Syllabus Tree into the official Paper Parse Prompt,
// instructing the local AI to judge paper_type, question_type, and exact syllabus_node_ids itself.
func BuildPaperParsePromptWithSyllabus(ctx *SyllabusContext) string {
	if ctx == nil {
		return OfficialPaperParsePrompt
	}
	return fmt.Sprintf(`%s

=====================================================================
【本次试卷所属范围与官方大纲（由系统实时下发，务必严格遵循）】
- 固定年级 grade："%s"
- 固定学科 subject："%s"

请本地 AI 完成以下 3 项智能判断并严格按上述 JSON 格式输出（随后调用 upload_parsed_paper 入库）：
1. 【自主判断试卷类型 paper_type】：根据试卷标题、卷首说明、是否包含分班分数段标准表、以及题量结构，自行判定：
   - 含“分班/入学评估/定级/选拔”或分班分数段标准 → "diagnostic"（分班测）
   - 含“期中/期末/月考/单元测/校内真题/结课测试” → "school_exam"（校内试卷诊断）
   - 含“随堂测/课前测/出门测/第X讲巩固” → "quiz"（随堂测验）
2. 【自主判断每道题题型 question_type】：准确归类为 single_choice | multi_choice | true_false | fill_blank | short_answer | essay | composite，并在 display_type 填写教研展示名（如“竖式计算”“填空题”“应用题”“阅读理解”“习作”）。
3. 【对照下方大纲树精确打标 syllabus_node_ids】：
   - 从下方真实大纲节点中挑选最匹配的知识点（优先精确叶节点，可跨班型匹配多个相关 node_id），填入数字数组 syllabus_node_ids，并填写简明 knowledge_point；
   - 若某道题明显不属于下方任何大纲知识点，请将 syllabus_node_ids 设为 []、knowledge_point 设为 ""，严禁生造或强行套用无关大纲！

%s`, OfficialPaperParsePrompt, ctx.Grade.Name, ctx.Subject.Name, ctx.SyllabusText)
}

// =============================================================================
// 2. Cascade Purge Question Bank when Syllabus is Replaced
// =============================================================================

// PurgeQuestionBankForScope deletes all previous Question Bank items under (grade_id, subject_id)
// when a syllabus is replaced ("如果换了大纲，之前的题库就删掉").
// Questions locked by historical student diagnostic/quiz score details are detached from syllabus nodes
// so historical score records never violate FK constraints, while all deletable questions are purged cleanly.
func PurgeQuestionBankForScope(tx *gorm.DB, gradeID, subjectID int64) (deletedCount int64, keptLockedCount int64, err error) {
	var allQIDs []int64
	if err = tx.Model(&model.ExamQuestion{}).
		Where("grade_id = ? AND subject_id = ?", gradeID, subjectID).
		Pluck("id", &allQIDs).Error; err != nil {
		return 0, 0, err
	}
	if len(allQIDs) == 0 {
		return 0, 0, nil
	}

	// 1. Always clear syllabus node relations for all questions in this scope
	if err = tx.Where("question_id IN ?", allQIDs).Delete(&model.ExamQuestionNodeRel{}).Error; err != nil {
		return 0, 0, err
	}

	// 2. Find questions locked by historical diagnostic_detail or quiz_detail
	lockedSet := map[int64]bool{}
	var lockedDiag []int64
	_ = tx.Model(&model.BizDiagnosticDetail{}).Where("question_id IN ?", allQIDs).Distinct("question_id").Pluck("question_id", &lockedDiag).Error
	for _, id := range lockedDiag {
		lockedSet[id] = true
	}
	var lockedQuiz []int64
	_ = tx.Model(&model.BizQuizDetail{}).Where("question_id IN ?", allQIDs).Distinct("question_id").Pluck("question_id", &lockedQuiz).Error
	for _, id := range lockedQuiz {
		lockedSet[id] = true
	}
	// Also keep parents of any locked child question
	if len(lockedSet) > 0 {
		lockedList := make([]int64, 0, len(lockedSet))
		for id := range lockedSet {
			lockedList = append(lockedList, id)
		}
		var parentIDs []int64
		_ = tx.Model(&model.ExamQuestion{}).Where("id IN ? AND parent_id IS NOT NULL", lockedList).Pluck("parent_id", &parentIDs).Error
		for _, pid := range parentIDs {
			lockedSet[pid] = true
		}
	}

	deletable := make([]int64, 0, len(allQIDs))
	for _, id := range allQIDs {
		if !lockedSet[id] {
			deletable = append(deletable, id)
		}
	}
	keptLockedCount = int64(len(allQIDs) - len(deletable))
	if len(deletable) == 0 {
		return 0, keptLockedCount, nil
	}

	// 3. Remove exam_paper_question links & variant recommendation links pointing to deletable questions
	if err = tx.Where("question_id IN ?", deletable).Delete(&model.ExamPaperQuestion{}).Error; err != nil {
		return 0, keptLockedCount, err
	}
	_ = tx.Where("source_question_id IN ? OR recommended_question_id IN ?", deletable, deletable).
		Delete(&model.BizVariantRecommendation{}).Error

	// 4. Delete child questions first, then parent questions
	if err = tx.Where("id IN ? AND parent_id IS NOT NULL", deletable).Delete(&model.ExamQuestion{}).Error; err != nil {
		return 0, keptLockedCount, err
	}
	res := tx.Where("id IN ?", deletable).Delete(&model.ExamQuestion{})
	if res.Error != nil {
		return 0, keptLockedCount, res.Error
	}
	deletedCount = int64(len(deletable))
	return deletedCount, keptLockedCount, nil
}

// =============================================================================
// 3. Syllabus MCP / SDK Import Spec & Execution
// =============================================================================

const OfficialSyllabusImportPrompt = `你是 NexusEdu 课程大纲结构化解析引擎。请将用户提供的课程大纲（Excel / PDF / Word / 图片 / 讲义目录）严格整理为以下标准 JSON 格式，只输出合法 JSON，随后调用 upload_syllabus 工具入库：

{
  "grade": "四年级",
  "subject": "数学",
  "replace_existing": true,
  "clear_question_bank": true,
  "class_types": [
    {
      "class_type": "成长班",
      "nodes": [
        {
          "name": "计算",
          "description": "模块说明（选填）",
          "children": [
            {
              "name": "第1讲 三位数除以两位数(二)",
              "children": [
                { "name": "商的变化规律" },
                { "name": "数字谜" }
              ]
            }
          ]
        }
      ]
    },
    {
      "class_type": "实验班",
      "nodes": [
        {
          "name": "几何",
          "children": [
            {
              "name": "第2讲 周长进阶",
              "children": [
                { "name": "平移法求周长" },
                { "name": "图形的剪拼" }
              ]
            }
          ]
        }
      ]
    }
  ]
}

重要规则：
1. grade 仅限当前系统开放的年级（三年级 / 四年级 / 五年级 / 六年级），subject 如 数学 / 语文 / 英语。
2. class_types 数组中每一项对应一个班型（成长班 / 实验班 / 创新班 / 一对一）；若仅导入单个班型，也可只放 1 项。
3. nodes 支持任意层级嵌套（常见 3 层：模块 -> 第X讲 专题 -> 细化知识点；无模块分层的学科如英语可为 2 层：第X讲 单元 -> 细化知识点）。
4. replace_existing=true 且 clear_question_bank=true（默认值）时，系统替换该年级该学科的大纲，并自动清空该年级该学科原有题库，确保题库与新大纲严格一致！`

func SyllabusImportJSONSchema() map[string]any {
	nodeSchema := map[string]any{
		"type":     "object",
		"required": []string{"name"},
		"properties": map[string]any{
			"name":        map[string]any{"type": "string", "description": "节点名称（模块 / 讲次主题 / 知识点）"},
			"description": map[string]any{"type": "string", "description": "节点说明（可选）"},
			"children":    map[string]any{"type": "array", "description": "下级子节点列表", "items": map[string]any{"type": "object"}},
		},
	}
	return map[string]any{
		"type":     "object",
		"required": []string{"grade", "subject"},
		"properties": map[string]any{
			"grade":               map[string]any{"type": "string", "description": "年级（三年级 / 四年级 / 五年级 / 六年级）"},
			"subject":             map[string]any{"type": "string", "description": "学科（数学 / 语文 / 英语）"},
			"class_type":          map[string]any{"type": "string", "description": "单班型模式：班型名称（如 成长班），与 nodes 配合使用"},
			"nodes":               map[string]any{"type": "array", "description": "单班型模式的大纲树节点列表", "items": nodeSchema},
			"replace_existing":    map[string]any{"type": "boolean", "default": true, "description": "是否替换原有大纲（默认 true）"},
			"clear_question_bank": map[string]any{"type": "boolean", "default": true, "description": "替换大纲时是否同步删除该年级+学科原有题库（默认 true）"},
			"class_types": map[string]any{
				"type":        "array",
				"description": "多班型批量导入列表（推荐使用）",
				"items": map[string]any{
					"type":     "object",
					"required": []string{"class_type"},
					"properties": map[string]any{
						"class_type": map[string]any{"type": "string", "description": "班型名（成长班 / 实验班 / 创新班 / 一对一）"},
						"nodes":      map[string]any{"type": "array", "items": nodeSchema},
					},
				},
			},
		},
	}
}

type StructuredSyllabusNode struct {
	Name        string                   `json:"name"`
	Description string                   `json:"description"`
	Children    []StructuredSyllabusNode `json:"children"`
}

type StructuredSyllabusLesson struct {
	LessonNo int      `json:"lessonNo"`
	Topic    string   `json:"topic"`
	Points   []string `json:"points"`
}

type StructuredSyllabusModule struct {
	Module  string                     `json:"module"`
	Lessons []StructuredSyllabusLesson `json:"lessons"`
}

type StructuredSyllabusClassBlock struct {
	ClassType   string                     `json:"class_type"`
	ClassTypeID int64                      `json:"class_type_id"`
	Nodes       []StructuredSyllabusNode   `json:"nodes"`
	Modules     []StructuredSyllabusModule `json:"modules"`
	Lessons     []StructuredSyllabusLesson `json:"lessons"`
}

type StructuredSyllabusImportRequest struct {
	Grade             string                         `json:"grade"`
	GradeID           int64                          `json:"grade_id"`
	Subject           string                         `json:"subject"`
	SubjectID         int64                          `json:"subject_id"`
	ClassType         string                         `json:"class_type"`
	ClassTypeID       int64                          `json:"class_type_id"`
	Nodes             []StructuredSyllabusNode       `json:"nodes"`
	ClassTypes        []StructuredSyllabusClassBlock `json:"class_types"`
	ReplaceExisting   *bool                          `json:"replace_existing"`
	ClearQuestionBank *bool                          `json:"clear_question_bank"`
}

type SyllabusImportResult struct {
	Grade                  string `json:"grade"`
	Subject                string `json:"subject"`
	CreatedNodesCount      int    `json:"created_nodes_count"`
	DeletedQuestionsCount  int64  `json:"deleted_questions_count"`
	KeptLockedQuestions    int64  `json:"kept_locked_questions_count"`
	ClassTypesImported     int    `json:"class_types_imported"`
}

func convertClassBlockToNodes(b StructuredSyllabusClassBlock) []StructuredSyllabusNode {
	if len(b.Nodes) > 0 {
		return b.Nodes
	}
	if len(b.Modules) > 0 {
		out := make([]StructuredSyllabusNode, 0, len(b.Modules))
		for _, m := range b.Modules {
			mNode := StructuredSyllabusNode{Name: strings.TrimSpace(m.Module)}
			for _, l := range m.Lessons {
				lName := strings.TrimSpace(l.Topic)
				if l.LessonNo > 0 {
					lName = fmt.Sprintf("第%d讲 %s", l.LessonNo, lName)
				}
				lNode := StructuredSyllabusNode{Name: lName}
				for _, pt := range l.Points {
					if p := strings.TrimSpace(pt); p != "" {
						lNode.Children = append(lNode.Children, StructuredSyllabusNode{Name: p})
					}
				}
				mNode.Children = append(mNode.Children, lNode)
			}
			out = append(out, mNode)
		}
		return out
	}
	if len(b.Lessons) > 0 {
		out := make([]StructuredSyllabusNode, 0, len(b.Lessons))
		for _, l := range b.Lessons {
			lName := strings.TrimSpace(l.Topic)
			if l.LessonNo > 0 {
				lName = fmt.Sprintf("第%d讲 %s", l.LessonNo, lName)
			}
			lNode := StructuredSyllabusNode{Name: lName}
			for _, pt := range l.Points {
				if p := strings.TrimSpace(pt); p != "" {
					lNode.Children = append(lNode.Children, StructuredSyllabusNode{Name: p})
				}
			}
			out = append(out, lNode)
		}
		return out
	}
	return nil
}

// ImportStructuredSyllabus imports/replaces a syllabus tree via MCP or SDK.
// When replace_existing=true and clear_question_bank=true (default), old Question Bank items for that (grade, subject) are purged automatically.
func ImportStructuredSyllabus(db *gorm.DB, req StructuredSyllabusImportRequest, createdBy *int64) (*SyllabusImportResult, error) {
	g, err := ResolveGrade(db, req.GradeID, req.Grade)
	if err != nil {
		return nil, err
	}
	sub, err := ResolveSubject(db, req.SubjectID, req.Subject)
	if err != nil {
		return nil, err
	}

	blocks := req.ClassTypes
	if len(blocks) == 0 && len(req.Nodes) > 0 {
		blocks = []StructuredSyllabusClassBlock{
			{ClassType: req.ClassType, ClassTypeID: req.ClassTypeID, Nodes: req.Nodes},
		}
	}
	if len(blocks) == 0 {
		return nil, fmt.Errorf("请提供 class_types 数组或 nodes 节点树")
	}

	replaceExisting := true
	if req.ReplaceExisting != nil {
		replaceExisting = *req.ReplaceExisting
	}
	clearBank := true
	if req.ClearQuestionBank != nil {
		clearBank = *req.ClearQuestionBank
	}

	var allCTs []model.EduClassType
	_ = db.Order("sort_order ASC, id ASC").Find(&allCTs).Error

	resolveCT := func(id int64, name string) (int64, error) {
		if id > 0 {
			for _, ct := range allCTs {
				if ct.ID == id {
					return ct.ID, nil
				}
			}
		}
		trimmed := strings.TrimSpace(name)
		for _, ct := range allCTs {
			if ct.Name == trimmed || (trimmed != "" && (strings.Contains(ct.Name, trimmed) || strings.Contains(trimmed, ct.Name))) {
				return ct.ID, nil
			}
		}
		if trimmed == "" {
			return 0, fmt.Errorf("缺少班型名称 class_type（如 成长班 / 实验班 / 创新班 / 一对一）")
		}
		// Auto-create new class type if explicitly named
		newCT := model.EduClassType{
			Name:       trimmed,
			Code:       fmt.Sprintf("CT_%d", len(allCTs)+1),
			BadgeColor: "#5B33B5",
			SortOrder:  len(allCTs) + 1,
			Status:     1,
		}
		if err := db.Create(&newCT).Error; err != nil {
			return 0, err
		}
		allCTs = append(allCTs, newCT)
		return newCT.ID, nil
	}

	res := &SyllabusImportResult{
		Grade:   g.Name,
		Subject: sub.Name,
	}

	err = db.Transaction(func(tx *gorm.DB) error {
		// If replacing syllabus & clear_question_bank is true -> purge old question bank for (grade, subject)
		if replaceExisting && clearBank {
			delCnt, keptCnt, err := PurgeQuestionBankForScope(tx, g.ID, sub.ID)
			if err != nil {
				return fmt.Errorf("清理旧题库失败: %w", err)
			}
			res.DeletedQuestionsCount = delCnt
			res.KeptLockedQuestions = keptCnt
		}

		var insertRec func(ctID int64, list []StructuredSyllabusNode, parentID *int64, parentPath string, level int16) error
		insertRec = func(ctID int64, list []StructuredSyllabusNode, parentID *int64, parentPath string, level int16) error {
			for idx, item := range list {
				name := strings.TrimSpace(item.Name)
				if name == "" {
					continue
				}
				node := model.EduSyllabusNode{
					GradeID:     g.ID,
					SubjectID:   sub.ID,
					ClassTypeID: ctID,
					ParentID:    parentID,
					Level:       level,
					Name:        name,
					Description: strings.TrimSpace(item.Description),
					SortOrder:   idx + 1,
					CreatedBy:   createdBy,
				}
				if err := tx.Create(&node).Error; err != nil {
					return err
				}
				node.Path = fmt.Sprintf("%s%d/", parentPath, node.ID)
				if err := tx.Model(&node).Update("path", node.Path).Error; err != nil {
					return err
				}
				res.CreatedNodesCount++
				if len(item.Children) > 0 {
					pid := node.ID
					if err := insertRec(ctID, item.Children, &pid, node.Path, level+1); err != nil {
						return err
					}
				}
			}
			return nil
		}

		for _, blk := range blocks {
			ctID, err := resolveCT(blk.ClassTypeID, blk.ClassType)
			if err != nil {
				return err
			}
			if replaceExisting {
				if err := tx.Where("grade_id = ? AND subject_id = ? AND class_type_id = ?", g.ID, sub.ID, ctID).
					Delete(&model.EduSyllabusNode{}).Error; err != nil {
					return err
				}
			}
			nodes := convertClassBlockToNodes(blk)
			if len(nodes) == 0 {
				continue
			}
			if err := insertRec(ctID, nodes, nil, "/", 1); err != nil {
				return err
			}
			res.ClassTypesImported++
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}

// =============================================================================
// 4. Question Bank MCP / SDK Import Spec & Execution
// =============================================================================

const OfficialQuestionBankPrompt = `你是 NexusEdu 独立题库结构化解析引擎。请将用户本地的题库文件（Word / PDF / Markdown / Excel / 拍照图片）严格整理为以下标准 JSON 格式，只输出合法 JSON，随后调用 upload_question_bank 工具入库：

{
  "grade": "四年级",
  "subject": "数学",
  "replace_existing": false,
  "images": [
    { "id": "img_1", "filename": "q1.png", "mime_type": "image/png", "base64": "<可选，纯base64>" }
  ],
  "questions": [
    {
      "question_type": "short_answer",
      "display_type": "应用题",
      "difficulty": 2,
      "difficulty_label": "基础",
      "default_score": 6,
      "knowledge_point": "相遇问题",
      "knowledge_analysis": "根据相遇时间 = 总路程 ÷ 速度和，先求两车速度和，再用总路程除以速度和即可。",
      "syllabus_node_ids": [123],
      "stem_md": "甲乙两车同时从相距 $360$ 千米的两地相对开出...",
      "answer_md": "$3$ 小时",
      "analysis_md": "根据相遇时间 $= \\text{总路程} \\div \\text{速度和}$...",
      "content_json": {}
    }
  ]
}

强制规则：
1. question_type 仅允许：single_choice | multi_choice | true_false | fill_blank | short_answer | essay | composite。
2. 选择题请在 content_json 中填入 {"options":[{"key":"A","md":"..."},...],"answer":["A"]}；作文题可填 {"rubric":[{"dim":"审题立意","max_score":10},...]}。
3. 数学公式统一使用 LaTeX（行内 $...$，独立 $$...$$）；若有配图则在 images 放 base64 并在题干中用 ![图](asset://img_1) 引用。
4. 务必对照下方系统实时下发的【课程大纲节点】准确填写每道题的考点名称（knowledge_point）、知识点解析/考点讲解（knowledge_analysis，1~3句直白点明考点与关键步骤）、难度层次（difficulty_label：基础/进阶/拔高）以及真实的大纲节点 ID 数组（syllabus_node_ids）；若某题不属于大纲内任何知识点，syllabus_node_ids 填 []，切勿编造！`

func BuildQuestionBankPromptWithSyllabus(ctx *SyllabusContext) string {
	if ctx == nil {
		return OfficialQuestionBankPrompt
	}
	return fmt.Sprintf(`%s

=====================================================================
【本次题库导入范围与官方课程大纲（请精确匹配 node_id）】
- 固定年级 grade："%s"
- 固定学科 subject："%s"

%s`, OfficialQuestionBankPrompt, ctx.Grade.Name, ctx.Subject.Name, ctx.SyllabusText)
}

func QuestionBankImportJSONSchema() map[string]any {
	return map[string]any{
		"type":     "object",
		"required": []string{"grade", "subject", "questions"},
		"properties": map[string]any{
			"grade":            map[string]any{"type": "string", "description": "年级（三年级 / 四年级 / 五年级 / 六年级）"},
			"subject":          map[string]any{"type": "string", "description": "学科（数学 / 语文 / 英语）"},
			"replace_existing": map[string]any{"type": "boolean", "default": false, "description": "导入前是否清空该年级+学科原有题库（默认 false 追加导入）"},
			"auto_classify":    map[string]any{"type": "boolean", "default": true},
			"images": map[string]any{
				"type": "array",
				"items": map[string]any{
					"type":     "object",
					"required": []string{"id", "base64"},
					"properties": map[string]any{
						"id":        map[string]any{"type": "string"},
						"filename":  map[string]any{"type": "string"},
						"mime_type": map[string]any{"type": "string"},
						"base64":    map[string]any{"type": "string"},
					},
				},
			},
			"questions": map[string]any{
				"type": "array",
				"items": map[string]any{
					"type":     "object",
					"required": []string{"question_type", "stem_md"},
					"properties": map[string]any{
						"question_type":      map[string]any{"type": "string", "enum": []string{"single_choice", "multi_choice", "true_false", "fill_blank", "short_answer", "essay", "composite"}},
						"display_type":       map[string]any{"type": "string"},
						"difficulty":         map[string]any{"type": "integer", "minimum": 1, "maximum": 5},
						"difficulty_label":   map[string]any{"type": "string", "enum": []string{"基础", "进阶", "拔高"}, "description": "难度层次标签"},
						"default_score":      map[string]any{"type": "number"},
						"score":              map[string]any{"type": "number", "description": "与 default_score 等价"},
						"knowledge_point":    map[string]any{"type": "string", "description": "核心考点名称"},
						"knowledge_analysis": map[string]any{"type": "string", "description": "知识点解析/考点讲解：1~3句话直白点明考点与核心解题思路"},
						"syllabus_node_ids":  map[string]any{"type": "array", "items": map[string]any{"type": "integer"}, "description": "对应的大纲节点 ID 数组，无匹配留空 []"},
						"stem_md":            map[string]any{"type": "string"},
						"answer_md":    map[string]any{"type": "string"},
						"analysis_md":  map[string]any{"type": "string"},
						"content_json": map[string]any{"type": "object"},
					},
				},
			},
		},
	}
}

type StructuredQuestionBankItem struct {
	QuestionType      string                       `json:"question_type"`
	DisplayType       string                       `json:"display_type"`
	Difficulty        int16                        `json:"difficulty"`
	DifficultyLabel   string                       `json:"difficulty_label"`
	DefaultScore      float64                      `json:"default_score"`
	Score             float64                      `json:"score"`
	KnowledgePoint    string                       `json:"knowledge_point"`
	KnowledgeAnalysis string                       `json:"knowledge_analysis"`
	SyllabusNodeIDs   []int64                      `json:"syllabus_node_ids"`
	StemMD            string                       `json:"stem_md"`
	AnswerMD          string                       `json:"answer_md"`
	AnalysisMD        string                       `json:"analysis_md"`
	ContentJSON       model.JSONMap                `json:"content_json"`
	Children          []StructuredQuestionBankItem `json:"children"`
}

type StructuredQuestionBankImportRequest struct {
	Grade           string                       `json:"grade"`
	GradeID         int64                        `json:"grade_id"`
	Subject         string                       `json:"subject"`
	SubjectID       int64                        `json:"subject_id"`
	ReplaceExisting bool                         `json:"replace_existing"`
	AutoClassify    *bool                        `json:"auto_classify"`
	Images          []StructuredPaperImage       `json:"images"`
	Questions       []StructuredQuestionBankItem `json:"questions"`
}

type QuestionBankImportResult struct {
	Grade                 string  `json:"grade"`
	Subject               string  `json:"subject"`
	ImportedCount         int     `json:"imported_count"`
	QuestionIDs           []int64 `json:"question_ids"`
	DeletedOldCount       int64   `json:"deleted_old_count"`
	KeptLockedOldCount    int64   `json:"kept_locked_old_count"`
}

// ImportStructuredQuestionBank batch-imports standalone questions into the Question Bank (exam_question) via MCP or SDK.
func ImportStructuredQuestionBank(db *gorm.DB, store storage.Provider, ai *AIService, req StructuredQuestionBankImportRequest, createdBy *int64) (*QuestionBankImportResult, error) {
	if len(req.Questions) == 0 {
		return nil, fmt.Errorf("questions 不能为空")
	}
	g, err := ResolveGrade(db, req.GradeID, req.Grade)
	if err != nil {
		return nil, err
	}
	sub, err := ResolveSubject(db, req.SubjectID, req.Subject)
	if err != nil {
		return nil, err
	}

	// Upload optional base64 images
	urlMap := make(map[string]string, len(req.Images))
	for _, img := range req.Images {
		b64 := strings.TrimSpace(img.Base64)
		if idx := strings.Index(b64, ","); idx >= 0 && strings.Contains(b64[:idx], "base64") {
			b64 = b64[idx+1:]
		}
		raw, err := base64.StdEncoding.DecodeString(b64)
		if err != nil || len(raw) == 0 {
			continue
		}
		mime := img.MimeType
		if mime == "" {
			mime = "image/png"
		}
		fname := img.Filename
		if fname == "" {
			fname = img.ID + ".png"
		}
		if saved, err := store.SaveBytes(db, fname, mime, raw, createdBy); err == nil {
			urlMap["asset://"+img.ID] = saved.URL
		}
	}
	replaceURLs := func(s string) string {
		for k, v := range urlMap {
			s = strings.ReplaceAll(s, k, v)
		}
		return s
	}

	var syllabusNodes []model.EduSyllabusNode
	_ = db.Where("grade_id = ? AND subject_id = ?", g.ID, sub.ID).Find(&syllabusNodes).Error
	validNodeSet := map[int64]bool{}
	for _, sn := range syllabusNodes {
		validNodeSet[sn.ID] = true
	}

	autoClassify := true
	if req.AutoClassify != nil {
		autoClassify = *req.AutoClassify
	}

	validTypes := map[string]bool{
		"single_choice": true, "multi_choice": true, "true_false": true,
		"fill_blank": true, "short_answer": true, "essay": true, "composite": true,
	}

	res := &QuestionBankImportResult{
		Grade:       g.Name,
		Subject:     sub.Name,
		QuestionIDs: make([]int64, 0, len(req.Questions)),
	}

	err = db.Transaction(func(tx *gorm.DB) error {
		if req.ReplaceExisting {
			delCnt, keptCnt, err := PurgeQuestionBankForScope(tx, g.ID, sub.ID)
			if err != nil {
				return err
			}
			res.DeletedOldCount = delCnt
			res.KeptLockedOldCount = keptCnt
		}

		saveOne := func(item StructuredQuestionBankItem, parentID *int64, order int) (*model.ExamQuestion, error) {
			qType := item.QuestionType
			if !validTypes[qType] {
				qType = "short_answer"
			}
			diff := item.Difficulty
			if diff < 1 || diff > 5 {
				diff = 2
			}
			score := item.DefaultScore
			if score <= 0 {
				score = item.Score
			}
			if score <= 0 {
				score = 5
			}
			content := item.ContentJSON
			if content == nil {
				content = model.JSONMap{}
			}
			if kp := strings.TrimSpace(item.KnowledgePoint); kp != "" {
				content["knowledge_point_hint"] = kp
			}
			if ka := strings.TrimSpace(item.KnowledgeAnalysis); ka != "" {
				content["knowledge_analysis"] = replaceURLs(ka)
			}
			if dl := strings.TrimSpace(item.DifficultyLabel); dl != "" {
				content["difficulty_label"] = dl
			}
			stem := replaceURLs(item.StemMD)
			ans := replaceURLs(item.AnswerMD)
			anal := replaceURLs(item.AnalysisMD)

			q := &model.ExamQuestion{
				GradeID:      g.ID,
				SubjectID:    sub.ID,
				ParentID:     parentID,
				QuestionType: qType,
				DisplayType:  item.DisplayType,
				StemMD:       stem,
				AnswerMD:     ans,
				AnalysisMD:   anal,
				ContentJSON:  content,
				AssetIDs:     model.JSONInt64Array(ResolveAssetIDsFromText(tx, stem+"\n"+ans+"\n"+anal)),
				DefaultScore: score,
				Difficulty:   diff,
				Source:       "docx_import",
				SortOrder:    order,
				CreatedBy:    createdBy,
			}
			if err := tx.Create(q).Error; err != nil {
				return nil, err
			}

			// Validate & link syllabus nodes
			linked := 0
			for _, nid := range item.SyllabusNodeIDs {
				if validNodeSet[nid] {
					_ = tx.Create(&model.ExamQuestionNodeRel{
						QuestionID:  q.ID,
						NodeID:      nid,
						MatchSource: "manual",
						IsVerified:  true,
					}).Error
					linked++
				}
			}
			if linked == 0 && autoClassify && strings.TrimSpace(item.KnowledgePoint) != "" && len(syllabusNodes) > 0 {
				matches, src := ai.ClassifyQuestion(item.KnowledgePoint, syllabusNodes)
				for _, m := range matches {
					if m.Confidence >= 0.72 {
						conf := m.Confidence
						_ = tx.Create(&model.ExamQuestionNodeRel{
							QuestionID:  q.ID,
							NodeID:      m.NodeID,
							MatchSource: src,
							Confidence:  &conf,
							IsVerified:  src != "ai_fallback",
						}).Error
					}
				}
			}
			return q, nil
		}

		for idx, item := range req.Questions {
			parentQ, err := saveOne(item, nil, idx+1)
			if err != nil {
				return err
			}
			res.QuestionIDs = append(res.QuestionIDs, parentQ.ID)
			res.ImportedCount++
			if item.QuestionType == "composite" && len(item.Children) > 0 {
				pid := parentQ.ID
				for cIdx, ch := range item.Children {
					kid, err := saveOne(ch, &pid, cIdx+1)
					if err != nil {
						return err
					}
					res.QuestionIDs = append(res.QuestionIDs, kid.ID)
					res.ImportedCount++
				}
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return res, nil
}
