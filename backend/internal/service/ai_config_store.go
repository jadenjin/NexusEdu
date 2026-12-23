package service

import (
	"strings"

	"gorm.io/gorm"
	"nexusedu/backend/internal/config"
	"nexusedu/backend/internal/model"
)

// EffectiveAIConfig merges DB-stored sys_ai_config (priority) with environment variables (fallback).
type EffectiveAIConfig struct {
	ProviderName  string
	BaseURL       string
	APIKey        string
	ChatModel     string
	VisionModel   string
	OCREndpoint   string
	OCRAPIKey     string
	EnableAIParse bool
}

func LoadEffectiveAIConfig(db *gorm.DB, envCfg config.Config) EffectiveAIConfig {
	eff := EffectiveAIConfig{
		ProviderName:  "OpenAI 兼容",
		BaseURL:       envCfg.AIBaseURL,
		APIKey:        envCfg.AIAPIKey,
		ChatModel:     envCfg.AIModel,
		VisionModel:   envCfg.VisionModel,
		OCREndpoint:   envCfg.OCREndpoint,
		OCRAPIKey:     envCfg.OCRAPIKey,
		EnableAIParse: true,
	}
	if db == nil {
		return eff
	}
	var row model.SysAIConfig
	if err := db.Order("id ASC").First(&row).Error; err == nil && row.ID > 0 {
		if strings.TrimSpace(row.ProviderName) != "" {
			eff.ProviderName = row.ProviderName
		}
		if strings.TrimSpace(row.BaseURL) != "" {
			eff.BaseURL = strings.TrimSpace(row.BaseURL)
		}
		if strings.TrimSpace(row.APIKey) != "" {
			eff.APIKey = strings.TrimSpace(row.APIKey)
		}
		if strings.TrimSpace(row.ChatModel) != "" {
			eff.ChatModel = strings.TrimSpace(row.ChatModel)
		}
		if strings.TrimSpace(row.VisionModel) != "" {
			eff.VisionModel = strings.TrimSpace(row.VisionModel)
		}
		if strings.TrimSpace(row.OCREndpoint) != "" {
			eff.OCREndpoint = strings.TrimSpace(row.OCREndpoint)
		}
		if strings.TrimSpace(row.OCRAPIKey) != "" {
			eff.OCRAPIKey = strings.TrimSpace(row.OCRAPIKey)
		}
		eff.EnableAIParse = row.EnableAIParse
	}
	if eff.VisionModel == "" {
		eff.VisionModel = eff.ChatModel
	}
	return eff
}
