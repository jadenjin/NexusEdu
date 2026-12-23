-- =============================================================================
-- Migration 000004 (PostgreSQL): 支持校内试卷(school_exam)、试卷季节/讲次、扣分项与教师姓名
-- =============================================================================

ALTER TABLE exam_paper DROP CONSTRAINT IF EXISTS exam_paper_paper_type_check;
ALTER TABLE exam_paper ADD CONSTRAINT exam_paper_paper_type_check
    CHECK (paper_type IN ('diagnostic', 'school_exam', 'quiz'));

ALTER TABLE exam_paper ADD COLUMN IF NOT EXISTS season VARCHAR(32) NOT NULL DEFAULT '';
ALTER TABLE exam_paper ADD COLUMN IF NOT EXISTS lecture_no VARCHAR(32) NOT NULL DEFAULT '';

ALTER TABLE biz_diagnostic_record ADD COLUMN IF NOT EXISTS teacher_name VARCHAR(64) NOT NULL DEFAULT '';
ALTER TABLE biz_diagnostic_record ADD COLUMN IF NOT EXISTS diag_kind VARCHAR(20) NOT NULL DEFAULT 'diagnostic';
ALTER TABLE biz_diagnostic_record ADD COLUMN IF NOT EXISTS generate_variants BOOLEAN NOT NULL DEFAULT TRUE;
