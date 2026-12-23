package parser

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const examParseSystemPrompt = `你是专业的中国 K12 教研试卷结构化解析引擎。请仔细阅读上传的试卷内容（可能是双栏排版、含密封线、跨页续题、教师版含红字【难度】【考点】【解析】【答案】及开头《入学评估标准》分班表格），忽略密封线和页眉页脚，严格输出合法 JSON（不要输出任何解释或多余文字）。

JSON 格式规范：
{
  "title": "试卷完整标题",
  "grade_hint": "年级，如 四年级",
  "subject_hint": "科目，如 数学",
  "total_score": 50,
  "placement_rules": [
    { "class_type_name": "一对一", "min_score": 0, "max_score": 20, "recommendation_text": "" },
    { "class_type_name": "成长班", "min_score": 21, "max_score": 33, "recommendation_text": "" }
  ],
  "questions": [
    {
      "section_title": "第一部分 一、计算",
      "question_no": "1",
      "question_type": "short_answer",
      "display_type": "计算题",
      "difficulty": 1,
      "knowledge_point": "混合运算与数量关系",
      "score": 6,
      "stem_md": "题干内容（数学公式使用 LaTeX $...$；保留原有的 ![配图](asset://img_N) 占位符）",
      "answer_md": "标准答案（纯答案）",
      "analysis_md": "详细教研解析（含步骤分说明）",
      "content_json": {}
    }
  ]
}

关键规则：
1. question_type 必须严格是以下 7 种之一：
   - "single_choice"（单选题，content_json 放 {"options":[{"key":"A","md":"..."},...], "answer":["B"]}）
   - "multi_choice"（多选题，content_json 放 {"options":[...], "answer":["A","C"], "partial_score":true}）
   - "true_false"（判断题，content_json 放 {"answer":true}）
   - "fill_blank"（填空题，content_json 放 {"blanks":[{"idx":1,"answers":["..."],"score":2}]}）
   - "short_answer"（计算/应用/简答/解答/竖式谜题）
   - "essay"（作文/看图写话/写作题，content_json 放 {"word_limit":300,"rubric":[{"dim":"审题立意","max_score":8},...]}）
   - "composite"（阅读理解或共享材料的复合大题，children 数组中放子题）
2. 如果双栏或跨页导致一道题的题干、解析、答案被拆在不同页/不同栏，请完整合并到同一道题中！
3. 如果题目有【难度】★/★★/★★★，请转换为 difficulty 整数 1/2/3（无则默认 2）。
4. 如果题目有【考点】或题干括号标注（如“（长方形周长）”），请提取核心考点名称写入 knowledge_point。
5. 如果试卷开头包含《入学评估标准》或分班分数段表格，务必完整提取到 placement_rules 中（如将“建议一对一”规范为“一对一”）。
6. 严禁遗漏题目；每题 score 尽量准确提取，若大题标明“每题2分”请自动填到各小题。`

type aiParsedPayload struct {
	Title          string                `json:"title"`
	GradeHint      string                `json:"grade_hint"`
	SubjectHint    string                `json:"subject_hint"`
	TotalScore     float64               `json:"total_score"`
	PlacementRules []ParsedPlacementRule `json:"placement_rules"`
	Questions      []ParsedQuestion      `json:"questions"`
}

// ParseTextWithAI sends extracted document text (with inline asset://img_N markers) to the configured Chat LLM
// and returns a clean ParsedPaperResult.
func ParseTextWithAI(filename, fileType, rawText string, assets []ExtractedAsset, cfg Config) (*ParsedPaperResult, error) {
	if strings.TrimSpace(cfg.ChatAPIKey) == "" {
		return nil, fmt.Errorf("未配置 AI API Key")
	}
	userPrompt := fmt.Sprintf("文件名：%s\n以下是提取出的试卷全文（包含表格与图片占位符 asset://img_N，请保留这些图片占位符到对应题目的 stem_md 中）：\n\n%s", filename, rawText)
	rawJSON, modelUsed, err := callChatCompletionJSON(cfg.ChatBaseURL, cfg.ChatAPIKey, cfg.ChatModel, []map[string]any{
		{"role": "system", "content": examParseSystemPrompt},
		{"role": "user", "content": userPrompt},
	})
	if err != nil {
		return nil, err
	}
	return buildResultFromAIJSON(filename, fileType, "ai-llm ("+modelUsed+")", rawJSON, rawText, assets)
}

// ParsePDFWithVisionAI renders PDF pages to PNG via pdftoppm (when installed) and sends them to Vision LLM
// to obtain strict structured JSON — ideal for 2-column Chinese exams, custom fonts, tables, and diagrams.
func ParsePDFWithVisionAI(filename string, pdfBytes []byte, embeddedAssets []ExtractedAsset, cfg Config) (*ParsedPaperResult, error) {
	apiKey := firstNonEmpty(cfg.VisionAPIKey, cfg.ChatAPIKey)
	baseURL := firstNonEmpty(cfg.VisionBaseURL, cfg.ChatBaseURL)
	model := firstNonEmpty(cfg.VisionModel, cfg.ChatModel)
	if strings.TrimSpace(apiKey) == "" {
		return nil, fmt.Errorf("未配置 AI API Key")
	}

	pageImages, err := renderPDFToPNGs(pdfBytes, 12)
	if err != nil || len(pageImages) == 0 {
		return nil, fmt.Errorf("render pdf pages failed: %w", err)
	}

	assetNote := ""
	if len(embeddedAssets) > 0 {
		var ids []string
		for _, a := range embeddedAssets {
			ids = append(ids, a.ID)
		}
		assetNote = fmt.Sprintf("（系统已从 PDF 中提取出内嵌图片 %s，若某题含插图可标注对应占位符或在解析中说明含图）", strings.Join(ids, ", "))
	}

	userContent := []map[string]any{
		{
			"type": "text",
			"text": fmt.Sprintf("文件名：%s。共 %d 页试卷图片，请按双栏阅读顺序（每页先左栏后右栏）完整解析整份试卷并严格返回 JSON。%s", filename, len(pageImages), assetNote),
		},
	}
	for _, imgBytes := range pageImages {
		userContent = append(userContent, map[string]any{
			"type": "image_url",
			"image_url": map[string]string{
				"url": "data:image/png;base64," + base64.StdEncoding.EncodeToString(imgBytes),
			},
		})
	}

	rawJSON, modelUsed, err := callChatCompletionJSON(baseURL, apiKey, model, []map[string]any{
		{"role": "system", "content": examParseSystemPrompt},
		{"role": "user", "content": userContent},
	})
	if err != nil {
		return nil, err
	}

	// Keep embedded assets; if none embedded, also keep page renders as reference assets if needed
	allAssets := embeddedAssets
	res, err := buildResultFromAIJSON(filename, "pdf", "ai-vision ("+modelUsed+")", rawJSON, "", allAssets)
	if err != nil {
		return nil, err
	}
	return res, nil
}

// ParseImageWithVisionAI parses an uploaded exam photo/screenshot directly into structured JSON via Vision LLM.
func ParseImageWithVisionAI(filename string, asset ExtractedAsset, cfg Config) (*ParsedPaperResult, error) {
	apiKey := firstNonEmpty(cfg.VisionAPIKey, cfg.ChatAPIKey)
	baseURL := firstNonEmpty(cfg.VisionBaseURL, cfg.ChatBaseURL)
	model := firstNonEmpty(cfg.VisionModel, cfg.ChatModel)
	if strings.TrimSpace(apiKey) == "" {
		return nil, fmt.Errorf("未配置 AI API Key")
	}

	userContent := []map[string]any{
		{
			"type": "text",
			"text": fmt.Sprintf("文件名：%s。请识别图中全部题目并严格返回标准 JSON。如果题目含几何图/配图，请在题干保留 ![配图](asset://%s)。", filename, asset.ID),
		},
		{
			"type": "image_url",
			"image_url": map[string]string{
				"url": fmt.Sprintf("data:%s;base64,%s", asset.MimeType, asset.Base64Data),
			},
		},
	}

	rawJSON, modelUsed, err := callChatCompletionJSON(baseURL, apiKey, model, []map[string]any{
		{"role": "system", "content": examParseSystemPrompt},
		{"role": "user", "content": userContent},
	})
	if err != nil {
		return nil, err
	}
	return buildResultFromAIJSON(filename, "image", "ai-vision ("+modelUsed+")", rawJSON, "", []ExtractedAsset{asset})
}

func renderPDFToPNGs(pdfBytes []byte, maxPages int) ([][]byte, error) {
	pdftoppm, err := exec.LookPath("pdftoppm")
	if err != nil {
		return nil, fmt.Errorf("pdftoppm 未安装")
	}
	tmpDir, err := os.MkdirTemp("", "nexusedu-pdf-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmpDir)

	inFile := filepath.Join(tmpDir, "input.pdf")
	if err := os.WriteFile(inFile, pdfBytes, 0o600); err != nil {
		return nil, err
	}

	outPrefix := filepath.Join(tmpDir, "page")
	cmd := exec.Command(pdftoppm, "-png", "-r", "150", "-f", "1", "-l", fmt.Sprintf("%d", maxPages), inFile, outPrefix)
	if out, err := cmd.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("pdftoppm failed: %v (%s)", err, string(out))
	}

	matches, err := filepath.Glob(filepath.Join(tmpDir, "page-*.png"))
	if err != nil || len(matches) == 0 {
		return nil, fmt.Errorf("no png pages rendered")
	}
	sort.Strings(matches)

	var pages [][]byte
	for _, p := range matches {
		b, err := os.ReadFile(p)
		if err == nil && len(b) > 0 {
			pages = append(pages, b)
		}
	}
	return pages, nil
}

func callChatCompletionJSON(baseURL, apiKey, model string, messages []map[string]any) (string, string, error) {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		baseURL = "https://api.openai.com/v1"
	}
	if strings.TrimSpace(model) == "" {
		model = "gpt-4o-mini"
	}

	reqBody := map[string]any{
		"model":       model,
		"messages":    messages,
		"temperature": 0.1,
	}
	raw, _ := json.Marshal(reqBody)

	req, err := http.NewRequest(http.MethodPost, baseURL+"/chat/completions", bytes.NewReader(raw))
	if err != nil {
		return "", model, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(apiKey))

	client := &http.Client{Timeout: 180 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", model, fmt.Errorf("请求 AI 模型失败: %w", err)
	}
	defer resp.Body.Close()

	respBytes, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return "", model, fmt.Errorf("AI 模型返回状态 %d: %s", resp.StatusCode, strings.TrimSpace(string(respBytes)))
	}

	var parsed struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(respBytes, &parsed); err != nil {
		return "", model, fmt.Errorf("解析 AI 响应失败: %w", err)
	}
	if len(parsed.Choices) == 0 || strings.TrimSpace(parsed.Choices[0].Message.Content) == "" {
		return "", model, fmt.Errorf("AI 模型返回空内容")
	}
	return extractCleanJSON(parsed.Choices[0].Message.Content), model, nil
}

func buildResultFromAIJSON(filename, fileType, parserUsed, rawJSON, rawMD string, assets []ExtractedAsset) (*ParsedPaperResult, error) {
	var p aiParsedPayload
	if err := json.Unmarshal([]byte(rawJSON), &p); err != nil {
		return nil, fmt.Errorf("AI 返回的 JSON 结构无法解析: %w", err)
	}

	title := strings.TrimSpace(p.Title)
	if title == "" {
		title = strings.TrimSuffix(filepath.Base(filename), filepath.Ext(filename))
	}

	validTypes := map[string]bool{
		"single_choice": true,
		"multi_choice":  true,
		"true_false":    true,
		"fill_blank":    true,
		"short_answer":  true,
		"essay":         true,
		"composite":     true,
	}

	calcTotal := 0.0
	for i := range p.Questions {
		q := &p.Questions[i]
		if !validTypes[q.QuestionType] {
			q.QuestionType = "short_answer"
		}
		if q.DisplayType == "" {
			q.DisplayType = q.QuestionType
		}
		if q.Difficulty < 1 || q.Difficulty > 5 {
			q.Difficulty = 2
		}
		if q.ContentJSON == nil {
			q.ContentJSON = map[string]any{}
		}
		if q.Confidence == 0 {
			q.Confidence = 0.95
		}
		q.AssetRefs = extractAssetRefs(q.StemMD + "\n" + q.AnswerMD + "\n" + q.AnalysisMD)
		calcTotal += q.Score
	}

	totalScore := p.TotalScore
	if totalScore <= 0 {
		totalScore = calcTotal
	}

	return &ParsedPaperResult{
		Title:          title,
		GradeHint:      p.GradeHint,
		SubjectHint:    p.SubjectHint,
		FileType:       fileType,
		ParserUsed:     parserUsed,
		TotalScore:     totalScore,
		PlacementRules: p.PlacementRules,
		Questions:      p.Questions,
		Assets:         assets,
		RawMarkdown:    rawMD,
		RawAIJSON:      rawJSON,
	}, nil
}

func extractCleanJSON(s string) string {
	s = strings.TrimSpace(s)
	if idx := strings.Index(s, "```json"); idx >= 0 {
		s = s[idx+7:]
		if end := strings.Index(s, "```"); end >= 0 {
			s = s[:end]
		}
	} else if idx := strings.Index(s, "```"); idx >= 0 {
		s = s[idx+3:]
		if end := strings.Index(s, "```"); end >= 0 {
			s = s[:end]
		}
	}
	s = strings.TrimSpace(s)
	// Strip any preamble before first '{' and trailing text after last '}'
	first := strings.IndexByte(s, '{')
	last := strings.LastIndexByte(s, '}')
	if first >= 0 && last > first {
		return s[first : last+1]
	}
	return s
}
