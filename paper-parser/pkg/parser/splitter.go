package parser

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

var (
	reSectionHeader  = regexp.MustCompile(`^([一二三四五六七八九十]+)[、.．\s]+(.+)$`)
	reQuestionStart  = regexp.MustCompile(`^(\d{1,3})\s*[.、．)）]\s*(.*)$`)
	reSubQuestion    = regexp.MustCompile(`^[（(](\d{1,2})[）)]\s*(.+)$`)
	reOptionLine     = regexp.MustCompile(`^([A-F])\s*[.、．)）]\s*(.+)$`)
	reInlineOptions  = regexp.MustCompile(`([A-F])[.、．)）]\s*([^A-F]+?)(?:\s+|$)`)
	reScoreExtract   = regexp.MustCompile(`[（(【\[]\s*(?:每[小]?题)?\s*(\d+(?:\.\d+)?)\s*分\s*[）)】\]]`)
	reAssetRef       = regexp.MustCompile(`asset://(img_\d+)`)
	reBlankMarker    = regexp.MustCompile(`_{2,}|（\s*）|\(\s*\)`)
	reWordLimit      = regexp.MustCompile(`(?:不少于|至少|约)\s*(\d{2,4})\s*字`)
	reAnswerMarker   = regexp.MustCompile(`^(?:【?答案】?|参考答案)[:：]\s*(.*)$`)
	reAnalysisMarker = regexp.MustCompile(`^(?:【?解析】?|解题思路)[:：]\s*(.*)$`)
)

// ParseFile dispatches by filename extension (.docx, .pdf, .png/.jpg/.webp, .txt/.md).
func ParseFile(filename string, data []byte, cfg Config) (*ParsedPaperResult, error) {
	ext := strings.ToLower(filepath.Ext(filename))
	switch ext {
	case ".docx":
		return ParseDocx(filename, data, cfg)
	case ".pdf":
		return ParsePDF(filename, data, cfg)
	case ".png", ".jpg", ".jpeg", ".webp", ".gif":
		return ParseImage(filename, data, cfg)
	case ".txt", ".md":
		rawText := strings.ReplaceAll(string(data), "\r\n", "\n")
		if cfg.EnableAIParse && strings.TrimSpace(cfg.ChatAPIKey) != "" {
			if aiRes, err := ParseTextWithAI(filename, strings.TrimPrefix(ext, "."), rawText, nil, cfg); err == nil && len(aiRes.Questions) > 0 {
				return aiRes, nil
			}
		}
		lines := strings.Split(rawText, "\n")
		res := SplitIntoQuestions(filename, strings.TrimPrefix(ext, "."), "builtin-text", lines, nil)
		res.RawMarkdown = rawText
		return res, nil
	default:
		return nil, fmt.Errorf("不支持的文件格式 %s，仅支持 .docx / .pdf / .png / .jpg / .md / .txt", ext)
	}
}

// SplitIntoQuestions parses extracted document lines into structured K12 multi-type questions.
func SplitIntoQuestions(filename, fileType, parserUsed string, rawLines []string, assets []ExtractedAsset) *ParsedPaperResult {
	title := strings.TrimSuffix(filepath.Base(filename), filepath.Ext(filename))
	var questions []ParsedQuestion
	var warnings []string

	curSection := ""
	curSectionScore := 0.0
	curSectionType := ""
	curSectionDisplay := ""

	var curQ *ParsedQuestion
	curField := "stem" // stem | answer | analysis

	flushQuestion := func() {
		if curQ == nil {
			return
		}
		finalizeQuestion(curQ, curSectionType, curSectionDisplay, curSectionScore)
		questions = append(questions, *curQ)
		curQ = nil
		curField = "stem"
	}

	for idx, raw := range rawLines {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}

		// Use the first non-section, non-question header line as paper title if descriptive
		if idx < 3 && curQ == nil && curSection == "" && !reSectionHeader.MatchString(line) && !reQuestionStart.MatchString(line) {
			if len([]rune(line)) >= 4 && len([]rune(line)) <= 60 && !strings.Contains(line, "asset://") {
				title = line
				continue
			}
		}

		// 1. Section Header (e.g. "一、选择题（每题4分）")
		if m := reSectionHeader.FindStringSubmatch(line); m != nil {
			flushQuestion()
			curSection = line
			curSectionType, curSectionDisplay = inferTypeFromSection(m[2])
			curSectionScore = extractScore(line)
			continue
		}

		// 2. New Top-Level Question (e.g. "1. 下列图形中...")
		if m := reQuestionStart.FindStringSubmatch(line); m != nil {
			flushQuestion()
			qScore := extractScore(m[2])
			curQ = &ParsedQuestion{
				SectionTitle: curSection,
				QuestionNo:   m[1],
				StemMD:       strings.TrimSpace(m[2]),
				Score:        qScore,
				ContentJSON:  map[string]any{},
				Confidence:   0.85,
			}
			curField = "stem"
			continue
		}

		// If no question started yet, skip preamble or create a default question for image/essay
		if curQ == nil {
			if curSectionType == "essay" || strings.Contains(line, "asset://") {
				curQ = &ParsedQuestion{
					SectionTitle: curSection,
					QuestionNo:   fmt.Sprintf("%d", len(questions)+1),
					StemMD:       line,
					Score:        curSectionScore,
					ContentJSON:  map[string]any{},
					Confidence:   0.75,
				}
				curField = "stem"
			}
			continue
		}

		// 3. Answer / Analysis markers
		if m := reAnswerMarker.FindStringSubmatch(line); m != nil {
			curField = "answer"
			curQ.AnswerMD = appendLine(curQ.AnswerMD, m[1])
			continue
		}
		if m := reAnalysisMarker.FindStringSubmatch(line); m != nil {
			curField = "analysis"
			curQ.AnalysisMD = appendLine(curQ.AnalysisMD, m[1])
			continue
		}

		// 4. Append content to active field
		switch curField {
		case "answer":
			curQ.AnswerMD = appendLine(curQ.AnswerMD, line)
		case "analysis":
			curQ.AnalysisMD = appendLine(curQ.AnalysisMD, line)
		default:
			curQ.StemMD = appendLine(curQ.StemMD, line)
		}
	}
	flushQuestion()

	total := 0.0
	for _, q := range questions {
		total += q.Score
	}

	return &ParsedPaperResult{
		Title:      title,
		FileType:   fileType,
		ParserUsed: parserUsed,
		TotalScore: total,
		Questions:  questions,
		Assets:     assets,
		Warnings:   warnings,
	}
}

func finalizeQuestion(q *ParsedQuestion, sectionType, sectionDisplay string, sectionScore float64) {
	// Extract asset references from stem, answer, and analysis
	q.AssetRefs = extractAssetRefs(q.StemMD + "\n" + q.AnswerMD + "\n" + q.AnalysisMD)

	// Detect sub-questions -> composite parent-child question
	lines := strings.Split(q.StemMD, "\n")
	var parentLines []string
	var subLines [][]string
	var curSub []string

	for _, l := range lines {
		trim := strings.TrimSpace(l)
		if reSubQuestion.MatchString(trim) && len(parentLines) > 0 {
			if len(curSub) > 0 {
				subLines = append(subLines, curSub)
			}
			curSub = []string{trim}
		} else if len(curSub) > 0 {
			curSub = append(curSub, trim)
		} else {
			parentLines = append(parentLines, trim)
		}
	}
	if len(curSub) > 0 {
		subLines = append(subLines, curSub)
	}

	if len(subLines) >= 2 && (sectionType == "composite" || len([]rune(strings.Join(parentLines, ""))) >= 30) {
		q.QuestionType = "composite"
		q.DisplayType = firstNonEmpty(sectionDisplay, "阅读/综合复合题")
		q.StemMD = strings.TrimSpace(strings.Join(parentLines, "\n"))
		subTotal := 0.0
		for i, sl := range subLines {
			subText := strings.Join(sl, "\n")
			m := reSubQuestion.FindStringSubmatch(sl[0])
			subNo := fmt.Sprintf("%s(%d)", q.QuestionNo, i+1)
			if m != nil {
				subNo = fmt.Sprintf("%s(%s)", q.QuestionNo, m[1])
				sl[0] = m[2]
				subText = strings.Join(sl, "\n")
			}
			child := ParsedQuestion{
				SectionTitle: q.SectionTitle,
				QuestionNo:   subNo,
				StemMD:       strings.TrimSpace(subText),
				Score:        extractScore(subText),
				ContentJSON:  map[string]any{},
				Confidence:   0.82,
			}
			if child.Score == 0 {
				child.Score = 4
			}
			detectSimpleQuestionType(&child, "", "")
			child.AssetRefs = extractAssetRefs(child.StemMD)
			subTotal += child.Score
			q.Children = append(q.Children, child)
		}
		if q.Score == 0 {
			q.Score = subTotal
		}
		return
	}

	detectSimpleQuestionType(q, sectionType, sectionDisplay)
	if q.Score == 0 {
		if sectionScore > 0 {
			q.Score = sectionScore
		} else {
			q.Score = defaultScoreForType(q.QuestionType)
		}
	}
}

func detectSimpleQuestionType(q *ParsedQuestion, sectionType, sectionDisplay string) {
	// 1. Try extracting choice options (A. B. C. D.)
	stemLines := strings.Split(q.StemMD, "\n")
	var cleanStem []string
	var options []ChoiceOption

	for _, l := range stemLines {
		trim := strings.TrimSpace(l)
		if m := reOptionLine.FindStringSubmatch(trim); m != nil {
			options = append(options, ChoiceOption{Key: m[1], MD: strings.TrimSpace(m[2])})
			continue
		}
		// Check inline options like "A. 12   B. 14   C. 16   D. 18"
		if strings.Contains(trim, "A.") && strings.Contains(trim, "B.") {
			inline := reInlineOptions.FindAllStringSubmatch(trim, -1)
			if len(inline) >= 2 {
				for _, om := range inline {
					options = append(options, ChoiceOption{Key: om[1], MD: strings.TrimSpace(om[2])})
				}
				continue
			}
		}
		cleanStem = append(cleanStem, l)
	}

	if len(options) >= 2 {
		q.StemMD = strings.TrimSpace(strings.Join(cleanStem, "\n"))
		if sectionType == "multi_choice" || strings.Contains(q.StemMD, "多选") {
			q.QuestionType = "multi_choice"
			q.DisplayType = firstNonEmpty(sectionDisplay, "多选题")
			q.ContentJSON = map[string]any{
				"options":       options,
				"answer":        extractChoiceAnswers(q.AnswerMD),
				"partial_score": true,
			}
		} else {
			q.QuestionType = "single_choice"
			q.DisplayType = firstNonEmpty(sectionDisplay, "单选题")
			q.ContentJSON = map[string]any{
				"options": options,
				"answer":  extractChoiceAnswers(q.AnswerMD),
			}
		}
		return
	}

	// 2. Essay / Writing
	if sectionType == "essay" || strings.Contains(q.StemMD, "作文") || strings.Contains(q.StemMD, "看图写话") || reWordLimit.MatchString(q.StemMD) {
		q.QuestionType = "essay"
		q.DisplayType = firstNonEmpty(sectionDisplay, "作文题")
		wordLimit := 300
		if wm := reWordLimit.FindStringSubmatch(q.StemMD); wm != nil {
			if n, err := strconv.Atoi(wm[1]); err == nil {
				wordLimit = n
			}
		}
		q.ContentJSON = map[string]any{
			"word_limit": wordLimit,
			"rubric": []RubricDimension{
				{Dim: "审题立意", MaxScore: 8},
				{Dim: "结构层次", MaxScore: 7},
				{Dim: "语言表达", MaxScore: 10},
				{Dim: "书写卷面", MaxScore: 5},
			},
		}
		return
	}

	// 3. True / False
	if sectionType == "true_false" || strings.Contains(q.StemMD, "√") || strings.Contains(q.StemMD, "对错") {
		q.QuestionType = "true_false"
		q.DisplayType = firstNonEmpty(sectionDisplay, "判断题")
		ans := strings.Contains(q.AnswerMD, "对") || strings.Contains(q.AnswerMD, "√") || strings.EqualFold(strings.TrimSpace(q.AnswerMD), "true")
		q.ContentJSON = map[string]any{"answer": ans}
		return
	}

	// 4. Fill in the blank
	blanks := reBlankMarker.FindAllString(q.StemMD, -1)
	if sectionType == "fill_blank" || len(blanks) >= 1 {
		q.QuestionType = "fill_blank"
		q.DisplayType = firstNonEmpty(sectionDisplay, "填空题")
		count := len(blanks)
		if count == 0 {
			count = 1
		}
		items := make([]BlankItem, 0, count)
		for i := 1; i <= count; i++ {
			items = append(items, BlankItem{Idx: i, Answers: []string{}, Score: 2})
		}
		q.ContentJSON = map[string]any{"blanks": items}
		return
	}

	// 5. Fallback: short_answer (calculation / word problem / open QA)
	q.QuestionType = "short_answer"
	q.DisplayType = firstNonEmpty(sectionDisplay, "解答/问答题")
	q.ContentJSON = map[string]any{
		"scoring_points": []map[string]any{
			{"point": "列式/思路正确", "score": 3},
			{"point": "计算与结论完整", "score": 2},
		},
	}
}

func inferTypeFromSection(title string) (string, string) {
	switch {
	case strings.Contains(title, "多选"):
		return "multi_choice", "多选题"
	case strings.Contains(title, "选择"), strings.Contains(title, "单选"):
		return "single_choice", "单选题"
	case strings.Contains(title, "判断"):
		return "true_false", "判断题"
	case strings.Contains(title, "填空"), strings.Contains(title, "默写"), strings.Contains(title, "口算"):
		return "fill_blank", "填空题"
	case strings.Contains(title, "作文"), strings.Contains(title, "写作"), strings.Contains(title, "写话"), strings.Contains(title, "书面表达"):
		return "essay", "作文题"
	case strings.Contains(title, "阅读"), strings.Contains(title, "完形"), strings.Contains(title, "综合"):
		return "composite", "阅读/综合题"
	case strings.Contains(title, "计算"):
		return "short_answer", "计算题"
	case strings.Contains(title, "应用"), strings.Contains(title, "解答"), strings.Contains(title, "问答"):
		return "short_answer", "解答/应用题"
	default:
		return "", ""
	}
}

func extractScore(s string) float64 {
	if m := reScoreExtract.FindStringSubmatch(s); m != nil {
		if v, err := strconv.ParseFloat(m[1], 64); err == nil {
			return v
		}
	}
	return 0
}

func extractAssetRefs(text string) []string {
	matches := reAssetRef.FindAllStringSubmatch(text, -1)
	seen := make(map[string]bool)
	var refs []string
	for _, m := range matches {
		if len(m) > 1 && !seen[m[1]] {
			seen[m[1]] = true
			refs = append(refs, m[1])
		}
	}
	return refs
}

func extractChoiceAnswers(answerMD string) []string {
	var res []string
	for _, ch := range strings.ToUpper(answerMD) {
		if ch >= 'A' && ch <= 'F' {
			res = append(res, string(ch))
		}
	}
	return res
}

func defaultScoreForType(qType string) float64 {
	switch qType {
	case "single_choice", "true_false":
		return 3
	case "multi_choice", "fill_blank":
		return 4
	case "short_answer":
		return 8
	case "essay":
		return 30
	case "composite":
		return 12
	default:
		return 5
	}
}

func appendLine(base, line string) string {
	line = strings.TrimSpace(line)
	if line == "" {
		return base
	}
	if base == "" {
		return line
	}
	return base + "\n" + line
}

func firstNonEmpty(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}
