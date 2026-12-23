-- =============================================================================
-- Migration 000004 (MySQL 8): 支持校内试卷(school_exam)、试卷季节/讲次与教师姓名
-- (服务端启动时已通过 GORM Migrator.HasColumn 安全幂等执行，本文件供手工参考)
-- =============================================================================

ALTER TABLE exam_paper ADD COLUMN season VARCHAR(32) NOT NULL DEFAULT '';
ALTER TABLE exam_paper ADD COLUMN lecture_no VARCHAR(32) NOT NULL DEFAULT '';

ALTER TABLE biz_diagnostic_record ADD COLUMN teacher_name VARCHAR(64) NOT NULL DEFAULT '';
ALTER TABLE biz_diagnostic_record ADD COLUMN diag_kind VARCHAR(20) NOT NULL DEFAULT 'diagnostic';
ALTER TABLE biz_diagnostic_record ADD COLUMN generate_variants BOOLEAN NOT NULL DEFAULT TRUE;
