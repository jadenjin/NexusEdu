package parser

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
)

var (
	rePDFStream   = regexp.MustCompile(`(?s)stream\r?\n(.*?)\r?\nendstream`)
	rePDFParenStr = regexp.MustCompile(`\(([^()\\]*(?:\\.[^()\\]*)*)\)`)
	rePDFHexStr   = regexp.MustCompile(`<([0-9A-Fa-f\s]{4,})>`)
)

// ParsePDF parses a PDF exam paper.
// Priority:
// 1. External layout/OCR engine (MinerU / PaddleOCR) if Config.OCREndpoint is configured.
// 2. Built-in pure-Go PDF text & embedded JPEG image stream extractor.
// 3. Optional Vision LLM fallback when scanned image PDF yields little text and VisionAPIKey is set.
func ParsePDF(filename string, data []byte, cfg Config) (*ParsedPaperResult, error) {
	if !bytes.HasPrefix(data, []byte("%PDF")) {
		return nil, fmt.Errorf("invalid PDF header")
	}

	// Path 1: External OCR / Layout Engine (recommended for production scanned K12 PDFs)
	if strings.TrimSpace(cfg.OCREndpoint) != "" {
		if res, err := parseViaExternalOCR(filename, data, cfg); err == nil && res != nil {
			return res, nil
		}
	}

	// Path 2: Built-in pure-Go stream extractor (extracts FlateDecode text + embedded JPEG images)
	lines, assets := extractPDFStreams(data)
	var warnings []string

	// Path 3: AI-First structured JSON parsing (prefer Vision LLM on rendered PDF pages for 2-column/tables/formulas)
	if cfg.EnableAIParse && (strings.TrimSpace(cfg.VisionAPIKey) != "" || strings.TrimSpace(cfg.ChatAPIKey) != "") {
		if aiRes, err := ParsePDFWithVisionAI(filename, data, assets, cfg); err == nil && len(aiRes.Questions) > 0 {
			return aiRes, nil
		} else if err != nil {
			warnings = append(warnings, fmt.Sprintf("PDF 多模态视觉解析未就绪（%v），尝试文本 AI 解析...", err))
		}

		// Fallback to text AI parsing if PDF has extracted text
		joined := strings.TrimSpace(strings.Join(lines, "\n"))
		if len([]rune(joined)) >= 40 && strings.TrimSpace(cfg.ChatAPIKey) != "" {
			if aiRes, err := ParseTextWithAI(filename, "pdf", joined, assets, cfg); err == nil && len(aiRes.Questions) > 0 {
				aiRes.Warnings = append(warnings, aiRes.Warnings...)
				return aiRes, nil
			} else if err != nil {
				warnings = append(warnings, fmt.Sprintf("PDF 文本 AI 解析失败：%v", err))
			}
		}
	}

	parserUsed := "builtin-pdf-stream"
	if strings.TrimSpace(cfg.ChatAPIKey) == "" && strings.TrimSpace(cfg.VisionAPIKey) == "" {
		warnings = append(warnings, "当前未配置 AI 模型！请前往「系统与校区配置 -> AI 大模型配置」填写 Base URL / API Key / Model，配置后 PDF（含双栏排版、分班表、数学公式与红字解析）将由 AI 直接输出精准 JSON。")
	} else if len([]rune(strings.TrimSpace(strings.Join(lines, "\n")))) < 20 {
		warnings = append(warnings, "该 PDF 可能是扫描件或使用了自定义字体编码，内置文本提取内容较少；请确认配置了支持多模态识图的 Vision Model。")
		if len(assets) > 0 && len(lines) == 0 {
			for i, a := range assets {
				lines = append(lines, fmt.Sprintf("%d. 请核对识别 PDF 图片内容\n![PDF提取图%d](asset://%s)", i+1, i+1, a.ID))
			}
		}
	}

	result := SplitIntoQuestions(filename, "pdf", parserUsed, lines, assets)
	result.RawMarkdown = strings.Join(lines, "\n")
	result.Warnings = append(warnings, result.Warnings...)
	return result, nil
}

// ParseImage parses an uploaded exam image (.png/.jpg/.webp) using Vision LLM JSON extraction when configured,
// or creates an editable image-based draft question for immediate teacher review.
func ParseImage(filename string, data []byte, cfg Config) (*ParsedPaperResult, error) {
	asset := buildAsset("img_1", filename, data)
	assets := []ExtractedAsset{asset}

	if cfg.EnableAIParse && (strings.TrimSpace(cfg.VisionAPIKey) != "" || strings.TrimSpace(cfg.ChatAPIKey) != "") {
		if res, err := ParseImageWithVisionAI(filename, asset, cfg); err == nil && len(res.Questions) > 0 {
			return res, nil
		}
	}

	lines := []string{
		fmt.Sprintf("1. （未配置 AI 视觉模型，已保留原图供人工核对或补充）\n![上传试题图](asset://%s)", asset.ID),
	}
	res := SplitIntoQuestions(filename, "image", "builtin-image-draft", lines, assets)
	res.Warnings = append(res.Warnings, "请前往「系统与校区配置 -> AI 大模型配置」填写多模态 Vision Model，即可一键识图输出结构化试题 JSON。")
	return res, nil
}

func extractPDFStreams(data []byte) ([]string, []ExtractedAsset) {
	var lines []string
	var assets []ExtractedAsset
	seenHash := make(map[string]bool)
	imgSeq := 0

	matches := rePDFStream.FindAllSubmatchIndex(data, -1)
	for _, m := range matches {
		if len(m) < 4 {
			continue
		}
		rawStream := data[m[2]:m[3]]
		// Look backward a bit for dictionary metadata
		dictStart := m[0] - 400
		if dictStart < 0 {
			dictStart = 0
		}
		dictBytes := data[dictStart:m[0]]
		dictStr := string(dictBytes)

		// 1. Check embedded JPEG image (/DCTDecode or JPEG magic bytes)
		if strings.Contains(dictStr, "/DCTDecode") || (len(rawStream) > 3 && rawStream[0] == 0xFF && rawStream[1] == 0xD8 && rawStream[2] == 0xFF) {
			if len(rawStream) > 2048 { // skip tiny 1x1 masks
				imgSeq++
				asset := buildAsset(fmt.Sprintf("img_%d", imgSeq), fmt.Sprintf("pdf_img_%d.jpg", imgSeq), rawStream)
				if !seenHash[asset.SHA256] {
					seenHash[asset.SHA256] = true
					assets = append(assets, asset)
				}
			}
			continue
		}

		// 2. Skip non-text XObject image streams
		if strings.Contains(dictStr, "/Subtype /Image") || strings.Contains(dictStr, "/Subtype/Image") {
			continue
		}

		// 3. Try FlateDecode decompression for text content streams
		decoded := rawStream
		if strings.Contains(dictStr, "/FlateDecode") {
			zr, err := zlib.NewReader(bytes.NewReader(rawStream))
			if err == nil {
				out, rerr := io.ReadAll(zr)
				_ = zr.Close()
				if rerr == nil && len(out) > 0 {
					decoded = out
				}
			}
		}

		// Extract text only from streams that appear to contain PDF text blocks (BT ... ET)
		streamText := string(decoded)
		if !strings.Contains(streamText, "BT") || (!strings.Contains(streamText, "Tj") && !strings.Contains(streamText, "TJ")) {
			continue
		}

		extracted := extractPDFTextOperators(streamText)
		lines = append(lines, extracted...)
	}
	return lines, assets
}

func extractPDFTextOperators(content string) []string {
	var lines []string
	blocks := strings.Split(content, "BT")
	for _, blk := range blocks[1:] {
		if idx := strings.Index(blk, "ET"); idx >= 0 {
			blk = blk[:idx]
		}
		var lineBuf strings.Builder
		for _, sub := range rePDFParenStr.FindAllStringSubmatch(blk, -1) {
			if len(sub) > 1 {
				s := unescapePDFString(sub[1])
				if isPrintableText(s) {
					lineBuf.WriteString(s)
				}
			}
		}
		for _, sub := range rePDFHexStr.FindAllStringSubmatch(blk, -1) {
			if len(sub) > 1 {
				s := decodePDFHexString(sub[1])
				if isPrintableText(s) {
					lineBuf.WriteString(s)
				}
			}
		}
		cleaned := strings.TrimSpace(lineBuf.String())
		if cleaned != "" {
			lines = append(lines, cleaned)
		}
	}
	return lines
}

func unescapePDFString(s string) string {
	replacer := strings.NewReplacer(
		`\n`, "\n",
		`\r`, "",
		`\t`, " ",
		`\(`, "(",
		`\)`, ")",
		`\\`, `\`,
	)
	return replacer.Replace(s)
}

func decodePDFHexString(hexStr string) string {
	clean := strings.ReplaceAll(strings.ReplaceAll(strings.TrimSpace(hexStr), " ", ""), "\n", "")
	if len(clean)%2 == 1 {
		clean += "0"
	}
	raw := make([]byte, 0, len(clean)/2)
	for i := 0; i+1 < len(clean); i += 2 {
		v, err := strconv.ParseUint(clean[i:i+2], 16, 8)
		if err != nil {
			return ""
		}
		raw = append(raw, byte(v))
	}
	// UTF-16BE with BOM
	if len(raw) >= 2 && raw[0] == 0xFE && raw[1] == 0xFF {
		u16 := make([]uint16, 0, (len(raw)-2)/2)
		for i := 2; i+1 < len(raw); i += 2 {
			u16 = append(u16, uint16(raw[i])<<8|uint16(raw[i+1]))
		}
		return string(utf16.Decode(u16))
	}
	return string(raw)
}

func isPrintableText(s string) bool {
	if len(s) == 0 {
		return false
	}
	valid := 0
	total := 0
	for _, r := range s {
		total++
		if r == '\n' || r == '\t' || (r >= 32 && r <= 126) || (r >= 0x4E00 && r <= 0x9FFF) || (r >= 0x3000 && r <= 0x303F) || (r >= 0xFF00 && r <= 0xFFEF) {
			valid++
		}
	}
	return total > 0 && float64(valid)/float64(total) >= 0.75
}

// parseViaExternalOCR delegates PDF parsing to a MinerU / PaddleOCR / custom layout service.
func parseViaExternalOCR(filename string, data []byte, cfg Config) (*ParsedPaperResult, error) {
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, err := mw.CreateFormFile("file", filename)
	if err != nil {
		return nil, err
	}
	if _, err := fw.Write(data); err != nil {
		return nil, err
	}
	_ = mw.Close()

	req, err := http.NewRequest(http.MethodPost, cfg.OCREndpoint, &body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	if cfg.OCRAPIKey != "" {
		req.Header.Set("Authorization", "Bearer "+cfg.OCRAPIKey)
	}

	client := &http.Client{Timeout: 90 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("external ocr returned status %d", resp.StatusCode)
	}

	var payload struct {
		Markdown string           `json:"markdown"`
		Assets   []ExtractedAsset `json:"assets"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, err
	}
	if strings.TrimSpace(payload.Markdown) == "" {
		return nil, fmt.Errorf("empty markdown from external ocr")
	}

	for i := range payload.Assets {
		if len(payload.Assets[i].RawBytes) == 0 && payload.Assets[i].Base64Data != "" {
			if raw, err := base64.StdEncoding.DecodeString(payload.Assets[i].Base64Data); err == nil {
				payload.Assets[i].RawBytes = raw
			}
		}
	}
	lines := strings.Split(payload.Markdown, "\n")
	res := SplitIntoQuestions(filename, "pdf", "external-ocr", lines, payload.Assets)
	res.RawMarkdown = payload.Markdown
	return res, nil
}

