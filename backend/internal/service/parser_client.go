package service

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
	"time"

	"gorm.io/gorm"
	"nexusedu/backend/internal/config"
	"nexusedu/backend/internal/model"
	"nexusedu/backend/internal/pkg/storage"
	"nexusedu/paper-parser/pkg/parser"
)

// PaperParserClient connects backend to the decoupled paper-parser module.
// If PARSER_SERVICE_URL is configured, it calls the standalone HTTP microservice;
// otherwise it executes paper-parser/pkg/parser in-process for lightweight single-binary deployments.
type PaperParserClient struct {
	cfg     config.Config
	db      *gorm.DB
	storage storage.Provider
}

func NewPaperParserClient(cfg config.Config, db *gorm.DB, store storage.Provider) *PaperParserClient {
	return &PaperParserClient{cfg: cfg, db: db, storage: store}
}

type PersistedAsset struct {
	TempID  string `json:"temp_id"`
	AssetID int64  `json:"asset_id"`
	URL     string `json:"url"`
	Width   int    `json:"width"`
	Height  int    `json:"height"`
}

type ParsedPaperDraft struct {
	Title          string                       `json:"title"`
	GradeHint      string                       `json:"grade_hint,omitempty"`
	SubjectHint    string                       `json:"subject_hint,omitempty"`
	FileType       string                       `json:"file_type"`
	ParserUsed     string                       `json:"parser_used"`
	TotalScore     float64                      `json:"total_score"`
	PlacementRules []parser.ParsedPlacementRule `json:"placement_rules,omitempty"`
	Questions      []parser.ParsedQuestion      `json:"questions"`
	Assets         []PersistedAsset             `json:"assets"`
	RawMarkdown    string                       `json:"raw_markdown"`
	RawAIJSON      string                       `json:"raw_ai_json,omitempty"`
	Warnings       []string                     `json:"warnings"`
}

func (c *PaperParserClient) ParseAndStoreAssets(filename string, data []byte, uploadedBy *int64) (*ParsedPaperDraft, error) {
	eff := LoadEffectiveAIConfig(c.db, c.cfg)
	var parsed *parser.ParsedPaperResult
	var err error

	if strings.TrimSpace(c.cfg.ParserServiceURL) != "" {
		parsed, err = c.callRemoteService(filename, data, eff)
	} else {
		parsed, err = parser.ParseFile(filename, data, parser.Config{
			EnableAIParse: eff.EnableAIParse,
			ChatBaseURL:   eff.BaseURL,
			ChatAPIKey:    eff.APIKey,
			ChatModel:     eff.ChatModel,
			VisionBaseURL: eff.BaseURL,
			VisionAPIKey:  eff.APIKey,
			VisionModel:   eff.VisionModel,
			OCREndpoint:   eff.OCREndpoint,
			OCRAPIKey:     eff.OCRAPIKey,
		})
	}
	if err != nil {
		return nil, err
	}

	// Persist extracted assets into sys_media_asset and replace asset://img_N with real URLs
	urlMap := make(map[string]string, len(parsed.Assets))
	var persisted []PersistedAsset
	for _, a := range parsed.Assets {
		raw := a.RawBytes
		if len(raw) == 0 && a.Base64Data != "" {
			if decoded, decErr := base64.StdEncoding.DecodeString(a.Base64Data); decErr == nil {
				raw = decoded
			}
		}
		if len(raw) == 0 {
			continue
		}
		saved, saveErr := c.storage.SaveBytes(c.db, a.OriginalName, a.MimeType, raw, uploadedBy)
		if saveErr != nil {
			continue
		}
		urlMap["asset://"+a.ID] = saved.URL
		persisted = append(persisted, PersistedAsset{
			TempID:  a.ID,
			AssetID: saved.ID,
			URL:     saved.URL,
			Width:   saved.Width,
			Height:  saved.Height,
		})
	}

	replacePlaceholders := func(s string) string {
		for k, v := range urlMap {
			s = strings.ReplaceAll(s, k, v)
		}
		return s
	}

	for i := range parsed.Questions {
		rewriteQuestionAssets(&parsed.Questions[i], replacePlaceholders)
	}
	parsed.RawMarkdown = replacePlaceholders(parsed.RawMarkdown)

	return &ParsedPaperDraft{
		Title:          parsed.Title,
		GradeHint:      parsed.GradeHint,
		SubjectHint:    parsed.SubjectHint,
		FileType:       parsed.FileType,
		ParserUsed:     parsed.ParserUsed,
		TotalScore:     parsed.TotalScore,
		PlacementRules: parsed.PlacementRules,
		Questions:      parsed.Questions,
		Assets:         persisted,
		RawMarkdown:    parsed.RawMarkdown,
		RawAIJSON:      replacePlaceholders(parsed.RawAIJSON),
		Warnings:       parsed.Warnings,
	}, nil
}

func rewriteQuestionAssets(q *parser.ParsedQuestion, fn func(string) string) {
	q.StemMD = fn(q.StemMD)
	q.AnswerMD = fn(q.AnswerMD)
	q.AnalysisMD = fn(q.AnalysisMD)
	switch opts := q.ContentJSON["options"].(type) {
	case []parser.ChoiceOption:
		for idx := range opts {
			opts[idx].MD = fn(opts[idx].MD)
		}
		q.ContentJSON["options"] = opts
	case []any:
		for idx := range opts {
			if m, ok := opts[idx].(map[string]any); ok {
				if md, ok := m["md"].(string); ok {
					m["md"] = fn(md)
				}
			}
		}
	}
	for i := range q.Children {
		rewriteQuestionAssets(&q.Children[i], fn)
	}
}

func (c *PaperParserClient) callRemoteService(filename string, data []byte, eff EffectiveAIConfig) (*parser.ParsedPaperResult, error) {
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

	endpoint := strings.TrimRight(c.cfg.ParserServiceURL, "/") + "/v1/parse"
	req, err := http.NewRequest(http.MethodPost, endpoint, &body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	if eff.EnableAIParse && eff.APIKey != "" {
		req.Header.Set("X-AI-Base-URL", eff.BaseURL)
		req.Header.Set("X-AI-API-Key", eff.APIKey)
		req.Header.Set("X-AI-Model", eff.ChatModel)
		req.Header.Set("X-AI-Vision-Model", eff.VisionModel)
	}

	client := &http.Client{Timeout: 180 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("call paper-parser service failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		msg, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("paper-parser error (%d): %s", resp.StatusCode, strings.TrimSpace(string(msg)))
	}

	var result parser.ParsedPaperResult
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("decode paper-parser response: %w", err)
	}
	return &result, nil
}

// Helper to bind a parsed question's URL refs back to sys_media_asset IDs when saving to DB.
func ResolveAssetIDsFromText(db *gorm.DB, text string) []int64 {
	ids := make([]int64, 0)
	var assets []model.SysMediaAsset
	if err := db.Select("id, url").Find(&assets).Error; err != nil {
		return ids
	}
	for _, a := range assets {
		if a.URL != "" && strings.Contains(text, a.URL) {
			ids = append(ids, a.ID)
		}
	}
	return ids
}
