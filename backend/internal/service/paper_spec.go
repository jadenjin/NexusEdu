package service

import (
	"encoding/base64"
	"fmt"
	"strings"

	"gorm.io/gorm"
	"nexusedu/backend/internal/model"
	"nexusedu/backend/internal/pkg/storage"
)

// OfficialPaperParsePrompt is the standardized prompt exposed by both the SDK and MCP `get_paper_import_spec`
// so users can parse any messy Word/PDF/hand-photographed exam locally using their own AI quota (Claude Code / Codex / Cursor / WorkBuddy)
// and push the exact validated JSON into NexusEdu.
const OfficialPaperParsePrompt = `你是 NexusEdu 教研试卷标准结构化解析引擎。请将用户提供的试卷（Word / PDF / 拍照图片 / 双栏卷 / 手写标注卷等任意复杂版式）严格解析为以下 JSON 格式，只输出合法 JSON，不要输出任何额外说明文字：

{
  "title": "试卷完整标题（如：四年级数学秋季分班评估卷）",
  "paper_type": "diagnostic",
  "grade": "四年级",
  "subject": "数学",
  "season": "秋",
  "lecture_no": "",
  "description": "试卷说明（选填）",
  "auto_classify": true,
  "placement_rules": [
    { "class_type": "一对一", "min_score": 0, "max_score": 20, "recommendation_text": "基础薄弱，建议一对一定制补弱" },
    { "class_type": "成长班", "min_score": 21, "max_score": 33, "recommendation_text": "夯实校内基础，推荐成长班" },
    { "class_type": "实验班", "min_score": 34, "max_score": 42, "recommendation_text": "专题突破与能力进阶，推荐实验班" },
    { "class_type": "创新班", "min_score": 43, "max_score": 50, "recommendation_text": "拔尖思维拓展，推荐创新班" }
  ],
  "images": [
    { "id": "img_1", "filename": "q11_1.png", "mime_type": "image/png", "base64": "<可选，若有题目配图填纯base64>" }
  ],
  "questions": [
    {
      "question_no": "1",
      "section_title": "一、选择题",
      "question_type": "single_choice",
      "display_type": "单选题",
      "difficulty": 2,
      "difficulty_label": "基础",
      "score": 4,
      "knowledge_point": "整数四则混合运算",
      "knowledge_analysis": "先算除法再算减法：96-54÷6=96-9=87；乘除同级按从左到右顺序依次计算。",
      "syllabus_node_ids": [],
      "stem_md": "题干内容（数学公式用 LaTeX $...$，若有配图用 ![配图](asset://img_1) 引用）",
      "answer_md": "B",
      "analysis_md": "详细解析（数学公式用 LaTeX $...$ 或 $$...$$）",
      "content_json": {
        "options": [
          { "key": "A", "md": "50" },
          { "key": "B", "md": "100" },
          { "key": "C", "md": "600" },
          { "key": "D", "md": "1200" }
        ],
        "answer": ["B"]
      }
    }
  ]
}

强制约束：
1. paper_type 仅允许三个枚举值：
   - "diagnostic"：分班测 / 入学评估卷（必须提供 placement_rules 分班分数段）
   - "school_exam"：校内试卷诊断（期中/期末/月考/结课考试，placement_rules 可为空数组）
   - "quiz"：随堂测验卷
2. question_type 仅允许七种标准内核：single_choice | multi_choice | true_false | fill_blank | short_answer | essay | composite。
3. 数学/物理公式全部用 LaTeX（行内 $...$，独立 $$...$$）；严禁丢失双栏跨页内容，忽略密封线与页眉页脚。
4. 若题目无明确对应大纲考点，syllabus_node_ids 填 []，切勿编造或强行套用无关大纲节点。
5. 【必填考点讲解 knowledge_analysis】：每道题都必须提供简洁清晰的「知识点解析 / 考点讲解」（1~3 句话点明本题考点与关键解题步骤，用于诊断报告「逐题错题分析」中的「考点讲解」展示），以及 difficulty_label（"基础" / "进阶" / "拔高"）。`

// PaperImportJSONSchema returns the strict JSON Schema object for SDK & MCP clients.
func PaperImportJSONSchema() map[string]any {
	return map[string]any{
		"type":     "object",
		"required": []string{"title", "paper_type", "grade", "subject", "questions"},
		"properties": map[string]any{
			"title":         map[string]any{"type": "string", "description": "试卷标题"},
			"paper_type":    map[string]any{"type": "string", "enum": []string{"diagnostic", "school_exam", "quiz"}, "description": "diagnostic=分班测, school_exam=校内试卷诊断, quiz=随堂测验"},
			"grade":         map[string]any{"type": "string", "description": "年级名称（如 三年级/四年级/五年级/六年级）"},
			"subject":       map[string]any{"type": "string", "description": "学科名称（如 数学/语文/英语）"},
			"season":        map[string]any{"type": "string", "description": "季节（春/暑/秋/寒，可选）"},
			"lecture_no":    map[string]any{"type": "string", "description": "讲次（如 第1讲，可选）"},
			"description":   map[string]any{"type": "string"},
			"auto_classify": map[string]any{"type": "boolean", "default": true},
			"placement_rules": map[string]any{
				"type": "array",
				"items": map[string]any{
					"type":     "object",
					"required": []string{"class_type", "min_score", "max_score"},
					"properties": map[string]any{
						"class_type":          map[string]any{"type": "string", "description": "班型名（创新班/实验班/成长班/一对一）"},
						"min_score":           map[string]any{"type": "number"},
						"max_score":           map[string]any{"type": "number"},
						"recommendation_text": map[string]any{"type": "string"},
					},
				},
			},
			"images": map[string]any{
				"type": "array",
				"items": map[string]any{
					"type":     "object",
					"required": []string{"id", "base64"},
					"properties": map[string]any{
						"id":        map[string]any{"type": "string", "description": "如 img_1，在题干中用 asset://img_1 引用"},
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
					"required": []string{"question_no", "question_type", "score", "stem_md"},
					"properties": map[string]any{
						"question_no":       map[string]any{"type": "string"},
						"section_title":     map[string]any{"type": "string"},
						"question_type":     map[string]any{"type": "string", "enum": []string{"single_choice", "multi_choice", "true_false", "fill_blank", "short_answer", "essay", "composite"}},
						"display_type":      map[string]any{"type": "string"},
						"difficulty":         map[string]any{"type": "integer", "minimum": 1, "maximum": 5},
						"difficulty_label":   map[string]any{"type": "string", "enum": []string{"基础", "进阶", "拔高"}, "description": "难度层次标签"},
						"score":              map[string]any{"type": "number"},
						"knowledge_point":    map[string]any{"type": "string", "description": "本题核心考点名称（如 整数四则混合运算）"},
						"knowledge_analysis": map[string]any{"type": "string", "description": "知识点解析/考点讲解：1~3句话直白点明考点与核心解法，直接展示在诊断报告逐题错题分析中"},
						"syllabus_node_ids":  map[string]any{"type": "array", "items": map[string]any{"type": "integer"}},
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

type StructuredPaperImage struct {
	ID       string `json:"id"`
	Filename string `json:"filename"`
	MimeType string `json:"mime_type"`
	Base64   string `json:"base64"`
}

type StructuredPlacementRule struct {
	ClassType          string  `json:"class_type"`
	ClassTypeID        int64   `json:"class_type_id"`
	MinScore           float64 `json:"min_score"`
	MaxScore           float64 `json:"max_score"`
	RecommendationText string  `json:"recommendation_text"`
}

type StructuredQuestion struct {
	QuestionNo        string               `json:"question_no"`
	SectionTitle      string               `json:"section_title"`
	QuestionType      string               `json:"question_type"`
	DisplayType       string               `json:"display_type"`
	Difficulty        int16                `json:"difficulty"`
	DifficultyLabel   string               `json:"difficulty_label"`
	Score             float64              `json:"score"`
	KnowledgePoint    string               `json:"knowledge_point"`
	KnowledgeAnalysis string               `json:"knowledge_analysis"`
	SyllabusNodeIDs   []int64              `json:"syllabus_node_ids"`
	StemMD            string               `json:"stem_md"`
	AnswerMD          string               `json:"answer_md"`
	AnalysisMD        string               `json:"analysis_md"`
	ContentJSON       model.JSONMap        `json:"content_json"`
	Children          []StructuredQuestion `json:"children"`
}

type StructuredPaperImportRequest struct {
	Title          string                    `json:"title"`
	PaperType      string                    `json:"paper_type"` // diagnostic | school_exam | quiz
	Grade          string                    `json:"grade"`
	GradeID        int64                     `json:"grade_id"`
	Subject        string                    `json:"subject"`
	SubjectID      int64                     `json:"subject_id"`
	Season         string                    `json:"season"`
	LectureNo      string                    `json:"lecture_no"`
	Description    string                    `json:"description"`
	AutoClassify   *bool                     `json:"auto_classify"`
	Images         []StructuredPaperImage    `json:"images"`
	PlacementRules []StructuredPlacementRule `json:"placement_rules"`
	Questions      []StructuredQuestion      `json:"questions"`
}

// ImportStructuredPaper validates and persists a standard JSON exam paper (from SDK, local MCP Agent, or Admin JSON paste).
func ImportStructuredPaper(db *gorm.DB, store storage.Provider, ai *AIService, req StructuredPaperImportRequest, createdBy *int64) (*model.ExamPaper, error) {
	if strings.TrimSpace(req.Title) == "" {
		return nil, fmt.Errorf("缺少试卷标题 title")
	}
	if req.PaperType == "" {
		req.PaperType = "diagnostic"
	}
	if req.PaperType != "diagnostic" && req.PaperType != "school_exam" && req.PaperType != "quiz" {
		return nil, fmt.Errorf("paper_type 仅支持 diagnostic / school_exam / quiz")
	}
	if len(req.Questions) == 0 {
		return nil, fmt.Errorf("questions 不能为空")
	}

	// 1. Resolve Grade & Subject strictly against existing system dictionaries (3~6年级)
	gradeObj, err := ResolveGrade(db, req.GradeID, req.Grade)
	if err != nil {
		return nil, err
	}
	gradeID := gradeObj.ID

	subjectObj, err := ResolveSubject(db, req.SubjectID, req.Subject)
	if err != nil {
		return nil, err
	}
	subjectID := subjectObj.ID

	// 2. Persist optional base64 images & build asset://img_N -> /uploads/... map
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

	// 3. Load syllabus nodes for grade+subject (only match when explicit IDs or knowledge_point provided)
	var syllabusNodes []model.EduSyllabusNode
	_ = db.Where("grade_id = ? AND subject_id = ?", gradeID, subjectID).Find(&syllabusNodes).Error
	validNodeSet := map[int64]bool{}
	for _, sn := range syllabusNodes {
		validNodeSet[sn.ID] = true
	}

	var classTypes []model.EduClassType
	_ = db.Find(&classTypes).Error

	autoClassify := true
	if req.AutoClassify != nil {
		autoClassify = *req.AutoClassify
	}

	validTypes := map[string]bool{
		"single_choice": true, "multi_choice": true, "true_false": true,
		"fill_blank": true, "short_answer": true, "essay": true, "composite": true,
	}

	var paper model.ExamPaper
	err = db.Transaction(func(tx *gorm.DB) error {
		totalScore := 0.0
		for _, q := range req.Questions {
			totalScore += q.Score
		}

		paper = model.ExamPaper{
			Title:       strings.TrimSpace(req.Title),
			PaperType:   req.PaperType,
			GradeID:     gradeID,
			SubjectID:   subjectID,
			TotalScore:  totalScore,
			Season:      strings.TrimSpace(req.Season),
			LectureNo:   strings.TrimSpace(req.LectureNo),
			Description: req.Description,
			Status:      "published",
			CreatedBy:   createdBy,
		}
		if err := tx.Create(&paper).Error; err != nil {
			return err
		}

		saveSingleQ := func(item StructuredQuestion, parentID *int64, order int) (*model.ExamQuestion, error) {
			qType := item.QuestionType
			if !validTypes[qType] {
				qType = "short_answer"
			}
			diff := item.Difficulty
			if diff < 1 || diff > 5 {
				diff = 2
			}
			content := item.ContentJSON
			if content == nil {
				content = model.JSONMap{}
			}
			if strings.TrimSpace(item.KnowledgePoint) != "" {
				content["knowledge_point_hint"] = strings.TrimSpace(item.KnowledgePoint)
			}
			if strings.TrimSpace(item.KnowledgeAnalysis) != "" {
				content["knowledge_analysis"] = replaceURLs(strings.TrimSpace(item.KnowledgeAnalysis))
			}
			if strings.TrimSpace(item.DifficultyLabel) != "" {
				content["difficulty_label"] = strings.TrimSpace(item.DifficultyLabel)
			}
			stem := replaceURLs(item.StemMD)
			ans := replaceURLs(item.AnswerMD)
			anal := replaceURLs(item.AnalysisMD)

			q := &model.ExamQuestion{
				GradeID:      gradeID,
				SubjectID:    subjectID,
				ParentID:     parentID,
				QuestionType: qType,
				DisplayType:  item.DisplayType,
				StemMD:       stem,
				AnswerMD:     ans,
				AnalysisMD:   anal,
				ContentJSON:  content,
				AssetIDs:     model.JSONInt64Array(ResolveAssetIDsFromText(tx, stem+"\n"+ans+"\n"+anal)),
				DefaultScore: item.Score,
				Difficulty:   diff,
				Source:       "docx_import",
				SortOrder:    order,
				CreatedBy:    createdBy,
			}
			if err := tx.Create(q).Error; err != nil {
				return nil, err
			}

			// Map syllabus nodes only if valid within this grade+subject syllabus (never fabricate invalid IDs)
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

		sortIdx := 1
		for _, item := range req.Questions {
			parentQ, err := saveSingleQ(item, nil, sortIdx)
			if err != nil {
				return err
			}
			if item.QuestionType == "composite" && len(item.Children) > 0 {
				pid := parentQ.ID
				for cIdx, ch := range item.Children {
					kid, err := saveSingleQ(ch, &pid, cIdx+1)
					if err != nil {
						return err
					}
					pq := model.ExamPaperQuestion{
						PaperID:      paper.ID,
						QuestionID:   kid.ID,
						SectionTitle: item.SectionTitle,
						QuestionNo:   fmt.Sprintf("%s(%d)", item.QuestionNo, cIdx+1),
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
					QuestionID:   parentQ.ID,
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

		// Save placement rules for diagnostic papers
		usedCT := map[int64]bool{}
		for idx, r := range req.PlacementRules {
			ctID := r.ClassTypeID
			if ctID == 0 && strings.TrimSpace(r.ClassType) != "" {
				for _, ct := range classTypes {
					if strings.Contains(r.ClassType, ct.Name) || strings.Contains(ct.Name, r.ClassType) {
						ctID = ct.ID
						break
					}
				}
			}
			if ctID == 0 || usedCT[ctID] {
				continue
			}
			usedCT[ctID] = true
			rule := model.ExamPlacementRule{
				PaperID:            paper.ID,
				ClassTypeID:        ctID,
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
		return nil, err
	}
	return &paper, nil
}
