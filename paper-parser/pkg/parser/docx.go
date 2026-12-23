package parser

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/xml"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"path"
	"strings"
)

type docxRels struct {
	Relationships []struct {
		ID     string `xml:"Id,attr"`
		Target string `xml:"Target,attr"`
	} `xml:"Relationship"`
}

// ParseDocx extracts paragraphs, OMML math text, tables, and embedded images from a .docx file.
// When AI parsing is enabled and configured, delegates structured JSON extraction to the AI model.
func ParseDocx(filename string, data []byte, cfg Config) (*ParsedPaperResult, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("invalid docx zip archive: %w", err)
	}

	files := make(map[string]*zip.File, len(zr.File))
	for _, f := range zr.File {
		files[f.Name] = f
	}

	// 1. Parse relationships to map rId -> word/media/...
	relMap := make(map[string]string)
	if relFile, ok := files["word/_rels/document.xml.rels"]; ok {
		rc, err := relFile.Open()
		if err == nil {
			var rels docxRels
			if xml.NewDecoder(rc).Decode(&rels) == nil {
				for _, r := range rels.Relationships {
					target := strings.TrimPrefix(r.Target, "/")
					if !strings.HasPrefix(target, "word/") {
						target = path.Clean("word/" + target)
					}
					relMap[r.ID] = target
				}
			}
			_ = rc.Close()
		}
	}

	// 2. Extract embedded media assets
	assetByPath := make(map[string]ExtractedAsset)
	var assets []ExtractedAsset
	imgSeq := 0
	for name, zf := range files {
		if !strings.HasPrefix(name, "word/media/") || zf.FileInfo().IsDir() {
			continue
		}
		raw, err := readZipFile(zf)
		if err != nil || len(raw) == 0 {
			continue
		}
		imgSeq++
		asset := buildAsset(fmt.Sprintf("img_%d", imgSeq), path.Base(name), raw)
		assetByPath[name] = asset
		assets = append(assets, asset)
	}

	// 3. Parse word/document.xml sequentially preserving paragraph order and inline image anchors
	docFile, ok := files["word/document.xml"]
	if !ok {
		return nil, fmt.Errorf("word/document.xml not found in docx")
	}
	docBytes, err := readZipFile(docFile)
	if err != nil {
		return nil, fmt.Errorf("read document.xml: %w", err)
	}

	lines := extractDocxParagraphs(docBytes, relMap, assetByPath)
	rawMD := strings.Join(lines, "\n")

	if cfg.EnableAIParse && strings.TrimSpace(cfg.ChatAPIKey) != "" {
		aiRes, aiErr := ParseTextWithAI(filename, "docx", rawMD, assets, cfg)
		if aiErr == nil && len(aiRes.Questions) > 0 {
			return aiRes, nil
		}
		fallback := SplitIntoQuestions(filename, "docx", "builtin-docx-xml", lines, assets)
		fallback.RawMarkdown = rawMD
		if aiErr != nil {
			fallback.Warnings = append(fallback.Warnings, fmt.Sprintf("AI 解析回退为规则拆分：%v", aiErr))
		}
		return fallback, nil
	}

	result := SplitIntoQuestions(filename, "docx", "builtin-docx-xml", lines, assets)
	result.RawMarkdown = rawMD
	if strings.TrimSpace(cfg.ChatAPIKey) == "" {
		result.Warnings = append(result.Warnings, "当前未配置 AI 模型（可在「系统设置 -> AI 大模型配置」中填入 URL / API Key / Model），已使用基础规则拆分。")
	}
	if len(result.Questions) == 0 {
		result.Warnings = append(result.Warnings, "未识别到标准题号结构，已保留全文内容，建议配置 AI 模型以精准解析双栏/复杂排版试卷。")
	}
	return result, nil
}

func extractDocxParagraphs(xmlBytes []byte, relMap map[string]string, assetByPath map[string]ExtractedAsset) []string {
	dec := xml.NewDecoder(bytes.NewReader(xmlBytes))
	var lines []string
	var cur strings.Builder
	inParagraph := false

	flush := func() {
		text := strings.TrimSpace(cur.String())
		if text != "" {
			lines = append(lines, text)
		}
		cur.Reset()
	}

	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			break
		}

		switch t := tok.(type) {
		case xml.StartElement:
			local := t.Name.Local
			switch local {
			case "p":
				if inParagraph {
					flush()
				}
				inParagraph = true
			case "br":
				cur.WriteString("\n")
			case "tab":
				cur.WriteString(" ")
			case "t":
				// Handles both w:t (regular text) and m:t (Office Math text)
				var s string
				if err := dec.DecodeElement(&s, &t); err == nil {
					cur.WriteString(s)
				}
			case "blip":
				// DrawingML image reference: <a:blip r:embed="rId5"/>
				for _, attr := range t.Attr {
					if attr.Name.Local == "embed" {
						if target, ok := relMap[attr.Value]; ok {
							if asset, exists := assetByPath[target]; exists {
								cur.WriteString(fmt.Sprintf("\n![配图](asset://%s)\n", asset.ID))
							}
						}
					}
				}
			case "imagedata":
				// Legacy VML image reference: <v:imagedata r:id="rId5"/>
				for _, attr := range t.Attr {
					if attr.Name.Local == "id" {
						if target, ok := relMap[attr.Value]; ok {
							if asset, exists := assetByPath[target]; exists {
								cur.WriteString(fmt.Sprintf("\n![配图](asset://%s)\n", asset.ID))
							}
						}
					}
				}
			}
		case xml.EndElement:
			if t.Name.Local == "p" {
				flush()
				inParagraph = false
			}
		}
	}
	flush()
	return lines
}

func readZipFile(zf *zip.File) ([]byte, error) {
	rc, err := zf.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(rc)
}

func buildAsset(id, originalName string, raw []byte) ExtractedAsset {
	sum := sha256.Sum256(raw)
	mimeType := detectMimeType(originalName, raw)
	width, height := 0, 0
	if cfg, _, err := image.DecodeConfig(bytes.NewReader(raw)); err == nil {
		width = cfg.Width
		height = cfg.Height
	}
	return ExtractedAsset{
		ID:           id,
		OriginalName: originalName,
		MimeType:     mimeType,
		Width:        width,
		Height:       height,
		SHA256:       hex.EncodeToString(sum[:]),
		Base64Data:   base64.StdEncoding.EncodeToString(raw),
		RawBytes:     raw,
	}
}

func detectMimeType(name string, raw []byte) string {
	lower := strings.ToLower(name)
	switch {
	case strings.HasSuffix(lower, ".png"):
		return "image/png"
	case strings.HasSuffix(lower, ".jpg"), strings.HasSuffix(lower, ".jpeg"):
		return "image/jpeg"
	case strings.HasSuffix(lower, ".gif"):
		return "image/gif"
	case strings.HasSuffix(lower, ".webp"):
		return "image/webp"
	case strings.HasSuffix(lower, ".svg"):
		return "image/svg+xml"
	}
	if len(raw) >= 8 && bytes.Equal(raw[:4], []byte{0x89, 0x50, 0x4E, 0x47}) {
		return "image/png"
	}
	if len(raw) >= 3 && raw[0] == 0xFF && raw[1] == 0xD8 && raw[2] == 0xFF {
		return "image/jpeg"
	}
	return "application/octet-stream"
}
