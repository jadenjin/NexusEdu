-- =============================================================================
-- Migration 000003 (PostgreSQL): AI 模型与试卷解析配置表
-- =============================================================================

CREATE TABLE IF NOT EXISTS sys_ai_config (
    id              BIGSERIAL PRIMARY KEY,
    provider_name   VARCHAR(64) NOT NULL DEFAULT 'OpenAI 兼容',
    base_url        VARCHAR(255) NOT NULL DEFAULT 'https://api.openai.com/v1',
    api_key         VARCHAR(512) NOT NULL DEFAULT '',
    chat_model      VARCHAR(128) NOT NULL DEFAULT 'gpt-4o-mini',
    vision_model    VARCHAR(128) NOT NULL DEFAULT '',
    ocr_endpoint    VARCHAR(255) NOT NULL DEFAULT '',
    ocr_api_key     VARCHAR(512) NOT NULL DEFAULT '',
    enable_ai_parse BOOLEAN NOT NULL DEFAULT TRUE,
    updated_by      BIGINT NULL,
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
