package handler

import (
	"os/exec"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"nexusedu/backend/internal/config"
	"nexusedu/backend/internal/middleware"
	"nexusedu/backend/internal/model"
	"nexusedu/backend/internal/pkg/response"
	"nexusedu/backend/internal/service"
)

type AIConfigHandler struct {
	db  *gorm.DB
	cfg config.Config
	ai  *service.AIService
}

func NewAIConfigHandler(db *gorm.DB, cfg config.Config, ai *service.AIService) *AIConfigHandler {
	return &AIConfigHandler{db: db, cfg: cfg, ai: ai}
}

func (h *AIConfigHandler) GetStatus(c *gin.Context) {
	eff := service.LoadEffectiveAIConfig(h.db, h.cfg)
	response.OK(c, gin.H{
		"ai_enabled": eff.EnableAIParse,
		"ready":      eff.EnableAIParse && strings.TrimSpace(eff.APIKey) != "",
	})
}

func (h *AIConfigHandler) Get(c *gin.Context) {
	eff := service.LoadEffectiveAIConfig(h.db, h.cfg)
	_, pdftoppmErr := exec.LookPath("pdftoppm")
	response.OK(c, gin.H{
		"provider_name":      eff.ProviderName,
		"base_url":           eff.BaseURL,
		"has_api_key":        strings.TrimSpace(eff.APIKey) != "",
		"api_key_masked":     maskKey(eff.APIKey),
		"chat_model":         eff.ChatModel,
		"vision_model":       eff.VisionModel,
		"ocr_endpoint":       eff.OCREndpoint,
		"has_ocr_api_key":    strings.TrimSpace(eff.OCRAPIKey) != "",
		"enable_ai_parse":    eff.EnableAIParse,
		"pdftoppm_available": pdftoppmErr == nil,
	})
}

func (h *AIConfigHandler) Update(c *gin.Context) {
	var req struct {
		ProviderName  string `json:"provider_name"`
		BaseURL       string `json:"base_url" binding:"required"`
		APIKey        string `json:"api_key"` // Optional: leave empty to keep existing saved key
		ChatModel     string `json:"chat_model" binding:"required"`
		VisionModel   string `json:"vision_model"`
		OCREndpoint   string `json:"ocr_endpoint"`
		OCRAPIKey     string `json:"ocr_api_key"`
		EnableAIParse *bool  `json:"enable_ai_parse"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "请至少填写 Base URL 和模型名称（Chat Model）")
		return
	}

	uid := middleware.CurrentUserID(c)
	var row model.SysAIConfig
	err := h.db.Order("id ASC").First(&row).Error

	enable := true
	if req.EnableAIParse != nil {
		enable = *req.EnableAIParse
	}

	if err != nil {
		// Insert initial row
		row = model.SysAIConfig{
			ProviderName:  strings.TrimSpace(req.ProviderName),
			BaseURL:       strings.TrimSpace(req.BaseURL),
			APIKey:        strings.TrimSpace(req.APIKey),
			ChatModel:     strings.TrimSpace(req.ChatModel),
			VisionModel:   strings.TrimSpace(req.VisionModel),
			OCREndpoint:   strings.TrimSpace(req.OCREndpoint),
			OCRAPIKey:     strings.TrimSpace(req.OCRAPIKey),
			EnableAIParse: enable,
			UpdatedBy:     &uid,
		}
		if row.ProviderName == "" {
			row.ProviderName = "OpenAI 兼容"
		}
		if err := h.db.Create(&row).Error; err != nil {
			response.ServerError(c, "保存 AI 配置失败: "+err.Error())
			return
		}
	} else {
		updates := map[string]any{
			"provider_name":   strings.TrimSpace(req.ProviderName),
			"base_url":        strings.TrimSpace(req.BaseURL),
			"chat_model":      strings.TrimSpace(req.ChatModel),
			"vision_model":    strings.TrimSpace(req.VisionModel),
			"ocr_endpoint":    strings.TrimSpace(req.OCREndpoint),
			"enable_ai_parse": enable,
			"updated_by":      &uid,
		}
		if strings.TrimSpace(req.APIKey) != "" {
			updates["api_key"] = strings.TrimSpace(req.APIKey)
		}
		if strings.TrimSpace(req.OCRAPIKey) != "" {
			updates["ocr_api_key"] = strings.TrimSpace(req.OCRAPIKey)
		}
		if err := h.db.Model(&row).Updates(updates).Error; err != nil {
			response.ServerError(c, "更新 AI 配置失败: "+err.Error())
			return
		}
	}

	response.OK(c, gin.H{"saved": true})
}

func (h *AIConfigHandler) Test(c *gin.Context) {
	var req struct {
		BaseURL   string `json:"base_url"`
		APIKey    string `json:"api_key"`
		ChatModel string `json:"chat_model"`
	}
	_ = c.ShouldBindJSON(&req)
	reply, latencyMs, err := h.ai.TestConnection(req.BaseURL, req.APIKey, req.ChatModel)
	if err != nil {
		response.BadRequest(c, "连接失败："+err.Error())
		return
	}
	response.OK(c, gin.H{"ok": true, "reply": reply, "latency_ms": latencyMs})
}

func maskKey(k string) string {
	k = strings.TrimSpace(k)
	if len(k) == 0 {
		return ""
	}
	if len(k) <= 8 {
		return "****"
	}
	return k[:4] + "****" + k[len(k)-4:]
}
