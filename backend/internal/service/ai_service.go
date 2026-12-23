package service

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"gorm.io/gorm"
	"nexusedu/backend/internal/config"
	"nexusedu/backend/internal/model"
)

type AIService struct {
	db  *gorm.DB
	cfg config.Config
}

func NewAIService(db *gorm.DB, cfg config.Config) *AIService {
	return &AIService{db: db, cfg: cfg}
}

func (s *AIService) effective() EffectiveAIConfig {
	return LoadEffectiveAIConfig(s.db, s.cfg)
}

// TestConnection verifies the configured OpenAI-compatible BaseURL / APIKey / Model.
func (s *AIService) TestConnection(baseURL, apiKey, modelName string) (string, int64, error) {
	eff := s.effective()
	if strings.TrimSpace(baseURL) == "" {
		baseURL = eff.BaseURL
	}
	if strings.TrimSpace(apiKey) == "" {
		apiKey = eff.APIKey
	}
	if strings.TrimSpace(modelName) == "" {
		modelName = eff.ChatModel
	}
	if strings.TrimSpace(apiKey) == "" {
		return "", 0, fmt.Errorf("请先填写 API Key")
	}
	start := time.Now()
	reply, err := s.chatCompletionWith(baseURL, apiKey, modelName, "请只回复：OK")
	latency := time.Since(start).Milliseconds()
	return strings.TrimSpace(reply), latency, err
}

type AIClassifyMatch struct {
	NodeID     int64   `json:"node_id"`
	NodeName   string  `json:"node_name"`
	Confidence float64 `json:"confidence"`
	Reason     string  `json:"reason"`
}

type GeneratedVariant struct {
	QuestionType string        `json:"question_type"`
	DisplayType  string        `json:"display_type"`
	StemMD       string        `json:"stem_md"`
	AnswerMD     string        `json:"answer_md"`
	AnalysisMD   string        `json:"analysis_md"`
	ContentJSON  model.JSONMap `json:"content_json"`
	NeedReview   bool          `json:"need_review"`
	ModelUsed    string        `json:"model_used"`
}

// ClassifyQuestion matches a question against candidate syllabus nodes.
// Uses OpenAI-compatible LLM when AI_API_KEY is configured, and falls back to smart token overlap scoring otherwise.
func (s *AIService) ClassifyQuestion(stem string, nodes []model.EduSyllabusNode) ([]AIClassifyMatch, string) {
	if len(nodes) == 0 {
		return nil, "none"
	}

	// 1. Direct keyword/rule match first
	var ruleMatches []AIClassifyMatch
	lowerStem := strings.ToLower(stem)
	for _, n := range nodes {
		name := strings.TrimSpace(n.Name)
		if len([]rune(name)) >= 2 && strings.Contains(lowerStem, strings.ToLower(name)) {
			ruleMatches = append(ruleMatches, AIClassifyMatch{
				NodeID:     n.ID,
				NodeName:   n.Name,
				Confidence: 0.92,
				Reason:     "题干直接命中大纲知识点关键词",
			})
		}
	}
	if len(ruleMatches) > 0 {
		return ruleMatches, "auto_rule"
	}

	// 2. LLM classification fallback when AI_API_KEY is configured
	if strings.TrimSpace(s.effective().APIKey) != "" {
		if matches, err := s.classifyWithLLM(stem, nodes); err == nil && len(matches) > 0 {
			return matches, "ai_fallback"
		}
	}

	// 3. Lightweight heuristic fallback (best character bigram overlap with leaf nodes)
	bestIdx := -1
	bestScore := 0.0
	for i, n := range nodes {
		sc := textSimilarity(stem, n.Name+" "+n.Description)
		if sc > bestScore {
			bestScore = sc
			bestIdx = i
		}
	}
	if bestIdx >= 0 {
		conf := 0.68
		if bestScore > 0.2 {
			conf = 0.78
		}
		return []AIClassifyMatch{{
			NodeID:     nodes[bestIdx].ID,
			NodeName:   nodes[bestIdx].Name,
			Confidence: conf,
			Reason:     "AI 语义兜底归类（建议教研复核）",
		}}, "ai_fallback"
	}
	return nil, "ai_fallback"
}

// GenerateVariant produces a type-aware variant question (differentiating text/formula, image-based, and essay).
func (s *AIService) GenerateVariant(source model.ExamQuestion, nodeName string) GeneratedVariant {
	hasImage := len(source.AssetIDs) > 0 || strings.Contains(source.StemMD, "![")

	if strings.TrimSpace(s.effective().APIKey) != "" {
		if v, err := s.generateVariantWithLLM(source, nodeName, hasImage); err == nil {
			return v
		}
	}

	// Never generate fake placeholder questions when AI_API_KEY is unset
	return GeneratedVariant{ModelUsed: "none"}
}

// GenerateWeaknessDiagnosis creates a parent/teacher-friendly diagnostic analysis text.
func (s *AIService) GenerateWeaknessDiagnosis(studentOrLesson string, weakNodes []string, wrongCount int) string {
	if len(weakNodes) == 0 {
		return fmt.Sprintf("%s 整体表现优秀，各考查知识点掌握扎实，建议适度拓展综合拔高题型。", studentOrLesson)
	}
	if strings.TrimSpace(s.effective().APIKey) != "" {
		prompt := fmt.Sprintf("你是资深 K12 教研专家。请针对「%s」本次测评情况（共失分/低分 %d 题，主要薄弱知识点：%s），输出 120 字以内专业、温暖、结构清晰的学情诊断与后续学习建议。", studentOrLesson, wrongCount, strings.Join(weakNodes, "、"))
		if out, err := s.chatCompletion(prompt); err == nil && strings.TrimSpace(out) != "" {
			return strings.TrimSpace(out)
		}
	}
	return fmt.Sprintf("本次测评共定位 %d 道薄弱题目，核心失分点集中在「%s」。建议先回顾基础概念与标准解题步骤，再完成下方定制的巩固变式题组，实现从“听懂”到“做对”的闭环迁移。", wrongCount, strings.Join(weakNodes, "、"))
}

func (s *AIService) classifyWithLLM(stem string, nodes []model.EduSyllabusNode) ([]AIClassifyMatch, error) {
	var sb strings.Builder
	sb.WriteString("你是 K12 教研知识点归类引擎。请根据题目内容，从以下大纲节点中选择最匹配的 1~2 个节点，严格输出 JSON 数组 `[{\"node_id\":1,\"confidence\":0.9,\"reason\":\"...\"}]`：\n")
	sb.WriteString("候选节点：\n")
	limit := len(nodes)
	if limit > 80 {
		limit = 80
	}
	for i := 0; i < limit; i++ {
		sb.WriteString(fmt.Sprintf("- ID:%d 名称:%s\n", nodes[i].ID, nodes[i].Name))
	}
	sb.WriteString("\n题目内容：\n" + stem)

	out, err := s.chatCompletion(sb.String())
	if err != nil {
		return nil, err
	}
	out = extractJSONBlock(out)
	var matches []AIClassifyMatch
	if err := json.Unmarshal([]byte(out), &matches); err != nil {
		return nil, err
	}
	nodeNameMap := make(map[int64]string, len(nodes))
	for _, n := range nodes {
		nodeNameMap[n.ID] = n.Name
	}
	var valid []AIClassifyMatch
	for _, m := range matches {
		if name, ok := nodeNameMap[m.NodeID]; ok {
			m.NodeName = name
			valid = append(valid, m)
		}
	}
	return valid, nil
}

func (s *AIService) generateVariantWithLLM(source model.ExamQuestion, nodeName string, hasImage bool) (GeneratedVariant, error) {
	var prompt string
	if source.QuestionType == "essay" {
		prompt = fmt.Sprintf("你是资深 K12 语文/英语教研员。针对知识点「%s」和原作文题「%s」，生成一道同主题审题立意训练+写作提纲支架变式题。严格返回 JSON: {\"stem_md\":\"...\",\"answer_md\":\"...\",\"analysis_md\":\"...\"}", nodeName, source.StemMD)
	} else {
		imgRule := ""
		if hasImage {
			imgRule = "原题包含插图，请生成不依赖复杂几何图的纯文字同考点变式题，避免虚构图片。"
		}
		prompt = fmt.Sprintf("你是资深 K12 教研专家。请根据知识点「%s」、题型「%s」和原题「%s」，命制一道难度相当、数据或情境全新的巩固变式题（数学公式使用 LaTeX $...$）。%s 严格返回 JSON: {\"stem_md\":\"...\",\"answer_md\":\"...\",\"analysis_md\":\"...\"}", nodeName, source.QuestionType, source.StemMD, imgRule)
	}

	out, err := s.chatCompletion(prompt)
	if err != nil {
		return GeneratedVariant{}, err
	}
	out = extractJSONBlock(out)
	var parsed struct {
		StemMD     string `json:"stem_md"`
		AnswerMD   string `json:"answer_md"`
		AnalysisMD string `json:"analysis_md"`
	}
	if err := json.Unmarshal([]byte(out), &parsed); err != nil || strings.TrimSpace(parsed.StemMD) == "" {
		return GeneratedVariant{}, fmt.Errorf("invalid llm variant json")
	}

	return GeneratedVariant{
		QuestionType: source.QuestionType,
		DisplayType:  firstNonEmptyStr(source.DisplayType, "AI 巩固变式题"),
		StemMD:       parsed.StemMD,
		AnswerMD:     parsed.AnswerMD,
		AnalysisMD:   parsed.AnalysisMD,
		ContentJSON:  model.JSONMap{},
		NeedReview:   hasImage,
		ModelUsed:    s.effective().ChatModel,
	}, nil
}

func (s *AIService) chatCompletion(prompt string) (string, error) {
	eff := s.effective()
	return s.chatCompletionWith(eff.BaseURL, eff.APIKey, eff.ChatModel, prompt)
}

func (s *AIService) chatCompletionWith(baseURL, apiKey, modelName, prompt string) (string, error) {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		baseURL = "https://api.openai.com/v1"
	}
	if strings.TrimSpace(modelName) == "" {
		modelName = "gpt-4o-mini"
	}
	payload := map[string]any{
		"model": modelName,
		"messages": []map[string]string{
			{"role": "user", "content": prompt},
		},
		"temperature": 0.3,
	}
	raw, _ := json.Marshal(payload)
	req, err := http.NewRequest(http.MethodPost, baseURL+"/chat/completions", bytes.NewReader(raw))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(apiKey))

	client := &http.Client{Timeout: 45 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return "", fmt.Errorf("llm status %d", resp.StatusCode)
	}
	var res struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&res); err != nil {
		return "", err
	}
	if len(res.Choices) == 0 {
		return "", fmt.Errorf("empty llm choices")
	}
	return res.Choices[0].Message.Content, nil
}

func extractJSONBlock(s string) string {
	s = strings.TrimSpace(s)
	if start := strings.Index(s, "```json"); start >= 0 {
		s = s[start+7:]
		if end := strings.Index(s, "```"); end >= 0 {
			s = s[:end]
		}
	} else if start := strings.Index(s, "```"); start >= 0 {
		s = s[start+3:]
		if end := strings.Index(s, "```"); end >= 0 {
			s = s[:end]
		}
	}
	return strings.TrimSpace(s)
}

func textSimilarity(a, b string) float64 {
	ra := []rune(strings.ToLower(a))
	rb := []rune(strings.ToLower(b))
	if len(ra) < 2 || len(rb) < 2 {
		return 0
	}
	setA := make(map[string]bool)
	for i := 0; i+1 < len(ra); i++ {
		setA[string(ra[i:i+2])] = true
	}
	hit := 0
	total := 0
	for i := 0; i+1 < len(rb); i++ {
		total++
		if setA[string(rb[i:i+2])] {
			hit++
		}
	}
	if total == 0 {
		return 0
	}
	return float64(hit) / float64(total)
}

func firstNonEmptyStr(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}
