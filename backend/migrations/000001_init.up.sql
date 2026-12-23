-- =============================================================================
-- NexusEdu (智枢教研) PostgreSQL 16+ 初始化建表脚本
-- 版本: 000001
-- 特性: 多题型内核(JSONB) / 复合父子题 / 大纲物化路径(path) / 图片资产去重 / 报告快照
-- =============================================================================

BEGIN;

-- 启用三元组扩展，用于题干模糊检索与去重
CREATE EXTENSION IF NOT EXISTS pg_trgm;
-- 后续演进：启用 pgvector 实现题目语义相似度检索
-- CREATE EXTENSION IF NOT EXISTS vector;

-- 通用 updated_at 自动更新触发器函数
CREATE OR REPLACE FUNCTION set_updated_at()
RETURNS TRIGGER AS $$
BEGIN
    NEW.updated_at = NOW();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

-- =============================================================================
-- 一、 组织架构、账号权限与媒体资产 (sys_*)
-- =============================================================================

-- 1. 校区表（仅作学员归属与随堂测验可选标签，题库/大纲跨校区全局共享）
CREATE TABLE sys_campus (
    id          BIGSERIAL PRIMARY KEY,
    name        VARCHAR(64) NOT NULL UNIQUE,
    code        VARCHAR(32) NOT NULL UNIQUE,
    address     VARCHAR(255) DEFAULT '',
    status      SMALLINT NOT NULL DEFAULT 1 CHECK (status IN (0, 1)), -- 1启用 0停用
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TRIGGER trg_sys_campus_updated_at
    BEFORE UPDATE ON sys_campus
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- 2. 系统用户表（Admin / Teacher / Consultant）
CREATE TABLE sys_user (
    id                BIGSERIAL PRIMARY KEY,
    username          VARCHAR(64) NOT NULL UNIQUE,
    password_hash     VARCHAR(255) NOT NULL,
    real_name         VARCHAR(64) NOT NULL,
    role              VARCHAR(20) NOT NULL CHECK (role IN ('admin', 'teacher', 'consultant')),
    phone             VARCHAR(32) DEFAULT '',
    default_campus_id BIGINT REFERENCES sys_campus(id) ON DELETE SET NULL, -- 可选：顾问常用筛选校区，不做强隔离限制
    status            SMALLINT NOT NULL DEFAULT 1 CHECK (status IN (0, 1)),
    last_login_at     TIMESTAMPTZ,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_sys_user_role ON sys_user(role);

CREATE TRIGGER trg_sys_user_updated_at
    BEFORE UPDATE ON sys_user
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- 3. 媒体图片资产表（支撑试卷/题目/选项配图、SHA-256 去重与打印防抖动）
CREATE TABLE sys_media_asset (
    id               BIGSERIAL PRIMARY KEY,
    sha256           CHAR(64) NOT NULL UNIQUE,
    storage_provider VARCHAR(32) NOT NULL DEFAULT 'local', -- local / oss / cos / r2 / minio
    storage_key      VARCHAR(512) NOT NULL,                -- 如 2026/12/<sha256>.webp
    url              VARCHAR(512) NOT NULL,                -- 如 /uploads/2026/12/<sha256>.webp
    original_name    VARCHAR(255) DEFAULT '',
    mime_type        VARCHAR(64) NOT NULL,
    file_size        BIGINT NOT NULL DEFAULT 0,
    width            INT NOT NULL DEFAULT 0,
    height           INT NOT NULL DEFAULT 0,
    uploaded_by      BIGINT REFERENCES sys_user(id) ON DELETE SET NULL,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- =============================================================================
-- 二、 基础教学字典与班型大纲树 (edu_*)
-- =============================================================================

-- 4. 年级字典
CREATE TABLE edu_grade (
    id          BIGSERIAL PRIMARY KEY,
    name        VARCHAR(32) NOT NULL UNIQUE, -- 如 一年级、二年级、初一
    sort_order  INT NOT NULL DEFAULT 0,
    status      SMALLINT NOT NULL DEFAULT 1 CHECK (status IN (0, 1)),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 5. 科目字典
CREATE TABLE edu_subject (
    id          BIGSERIAL PRIMARY KEY,
    name        VARCHAR(32) NOT NULL UNIQUE, -- 如 数学、语文、英语
    sort_order  INT NOT NULL DEFAULT 0,
    status      SMALLINT NOT NULL DEFAULT 1 CHECK (status IN (0, 1)),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 6. 班型字典（平级班型：创新班、成长班、一对一等，全系统统一便于跨校区/全学科聚合统计）
CREATE TABLE edu_class_type (
    id          BIGSERIAL PRIMARY KEY,
    name        VARCHAR(32) NOT NULL UNIQUE,
    code        VARCHAR(32) NOT NULL UNIQUE,
    badge_color VARCHAR(16) NOT NULL DEFAULT '#2563EB', -- 前端徽章展示色
    description VARCHAR(255) DEFAULT '',
    sort_order  INT NOT NULL DEFAULT 0,
    status      SMALLINT NOT NULL DEFAULT 1 CHECK (status IN (0, 1)),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- 7. 班型课程大纲树节点（年级 + 科目 + 班型 下独立挂载多级知识点树）
CREATE TABLE edu_syllabus_node (
    id             BIGSERIAL PRIMARY KEY,
    grade_id       BIGINT NOT NULL REFERENCES edu_grade(id) ON DELETE RESTRICT,
    subject_id     BIGINT NOT NULL REFERENCES edu_subject(id) ON DELETE RESTRICT,
    class_type_id  BIGINT NOT NULL REFERENCES edu_class_type(id) ON DELETE RESTRICT,
    parent_id      BIGINT REFERENCES edu_syllabus_node(id) ON DELETE CASCADE, -- NULL 表示顶级章节
    path           VARCHAR(512) NOT NULL DEFAULT '/', -- 物化路径，如 /1/12/45/，支持高速子树聚合
    level          SMALLINT NOT NULL DEFAULT 1 CHECK (level >= 1),
    name           VARCHAR(128) NOT NULL,
    description    TEXT DEFAULT '',
    sort_order     INT NOT NULL DEFAULT 0,
    created_by     BIGINT REFERENCES sys_user(id) ON DELETE SET NULL,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_syllabus_scope_parent ON edu_syllabus_node(grade_id, subject_id, class_type_id, parent_id, sort_order);
CREATE INDEX idx_syllabus_path_prefix  ON edu_syllabus_node(path varchar_pattern_ops);

CREATE TRIGGER trg_edu_syllabus_node_updated_at
    BEFORE UPDATE ON edu_syllabus_node
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- =============================================================================
-- 三、 题库、多题型结构、试卷与分班规则 (exam_*)
-- =============================================================================

-- 8. 题库表（独立一等实体，支持多题型内核 + 复合父子题 + 图文公式 + AI兜底标记）
CREATE TABLE exam_question (
    id             BIGSERIAL PRIMARY KEY,
    grade_id       BIGINT NOT NULL REFERENCES edu_grade(id) ON DELETE RESTRICT,
    subject_id     BIGINT NOT NULL REFERENCES edu_subject(id) ON DELETE RESTRICT,
    parent_id      BIGINT REFERENCES exam_question(id) ON DELETE CASCADE, -- 非空表示为复合大题(composite)下的子题
    question_type  VARCHAR(24) NOT NULL CHECK (question_type IN (
                       'single_choice', -- 单选题
                       'multi_choice',  -- 多选题
                       'true_false',    -- 判断题
                       'fill_blank',    -- 填空题
                       'short_answer',  -- 计算/简答/解答题
                       'essay',         -- 作文/看图写话/写作题
                       'composite'      -- 复合/材料大题（阅读理解、一题多问）
                   )),
    display_type   VARCHAR(32) NOT NULL DEFAULT '', -- 教研展示名称，如“竖式计算”“古诗默写”“阅读理解”
    stem_md        TEXT NOT NULL,                   -- 题干（Markdown + LaTeX + 图片链接）
    answer_md      TEXT DEFAULT '',                 -- 标准答案（Markdown + LaTeX）
    analysis_md    TEXT DEFAULT '',                 -- 教研解析（Markdown + LaTeX）
    -- 题型差异扩展结构：
    -- single/multi_choice: {"options":[{"key":"A","md":"...","asset_ids":[]}],"answer":["A"],"partial_score":false}
    -- true_false:          {"answer":true}
    -- fill_blank:          {"blanks":[{"idx":1,"answers":["42"],"score":2}]}
    -- short_answer:        {"scoring_points":[{"point":"列式正确","score":3}]}
    -- essay:               {"word_limit":300,"rubric":[{"dim":"审题立意","max_score":10},{"dim":"结构层次","max_score":10}]}
    content_json   JSONB NOT NULL DEFAULT '{}'::jsonb,
    asset_ids      JSONB NOT NULL DEFAULT '[]'::jsonb,  -- 关联的 sys_media_asset.id 列表
    default_score  NUMERIC(6,2) NOT NULL DEFAULT 5.00 CHECK (default_score >= 0),
    difficulty     SMALLINT NOT NULL DEFAULT 2 CHECK (difficulty BETWEEN 1 AND 5), -- 1简单 ~ 5压轴
    source         VARCHAR(20) NOT NULL DEFAULT 'manual' CHECK (source IN ('manual', 'docx_import', 'ai_generated')),
    ai_meta        JSONB NOT NULL DEFAULT '{}'::jsonb, -- 记录模型名、置信度、Prompt版本等
    need_review    BOOLEAN NOT NULL DEFAULT FALSE,     -- AI 生成或带图变式待老师复核标记
    sort_order     INT NOT NULL DEFAULT 0,             -- 复合大题下子题排序
    created_by     BIGINT REFERENCES sys_user(id) ON DELETE SET NULL,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_question_scope_type ON exam_question(grade_id, subject_id, question_type);
CREATE INDEX idx_question_parent     ON exam_question(parent_id) WHERE parent_id IS NOT NULL;
CREATE INDEX idx_question_source     ON exam_question(source, need_review);
CREATE INDEX idx_question_stem_trgm  ON exam_question USING GIN (stem_md gin_trgm_ops);

CREATE TRIGGER trg_exam_question_updated_at
    BEFORE UPDATE ON exam_question
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- 9. 题目与大纲知识点多对多挂载表（支持一题挂载多个班型大纲节点，并追踪 AI 归类兜底）
CREATE TABLE exam_question_node_rel (
    id            BIGSERIAL PRIMARY KEY,
    question_id   BIGINT NOT NULL REFERENCES exam_question(id) ON DELETE CASCADE,
    node_id       BIGINT NOT NULL REFERENCES edu_syllabus_node(id) ON DELETE CASCADE,
    match_source  VARCHAR(20) NOT NULL DEFAULT 'manual' CHECK (match_source IN ('manual', 'auto_rule', 'ai_fallback')),
    confidence    NUMERIC(4,3), -- AI 归类置信度 0.000 ~ 1.000
    is_verified   BOOLEAN NOT NULL DEFAULT TRUE, -- AI 归类默认 false 待老师确认
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (question_id, node_id)
);

CREATE INDEX idx_qnr_node_source ON exam_question_node_rel(node_id, match_source);

-- 10. 试卷表（入学诊断卷 / 随堂测验卷）
CREATE TABLE exam_paper (
    id           BIGSERIAL PRIMARY KEY,
    title        VARCHAR(128) NOT NULL,
    paper_type   VARCHAR(20) NOT NULL CHECK (paper_type IN ('diagnostic', 'quiz')),
    grade_id     BIGINT NOT NULL REFERENCES edu_grade(id) ON DELETE RESTRICT,
    subject_id   BIGINT NOT NULL REFERENCES edu_subject(id) ON DELETE RESTRICT,
    total_score  NUMERIC(6,2) NOT NULL DEFAULT 0 CHECK (total_score >= 0),
    description  TEXT DEFAULT '',
    status       VARCHAR(16) NOT NULL DEFAULT 'published' CHECK (status IN ('draft', 'published', 'archived')),
    created_by   BIGINT REFERENCES sys_user(id) ON DELETE SET NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_paper_scope_type ON exam_paper(paper_type, grade_id, subject_id, status);

CREATE TRIGGER trg_exam_paper_updated_at
    BEFORE UPDATE ON exam_paper
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- 11. 试卷题目关联表（允许同一题目复用于不同试卷并独立设定本题满分与题号）
CREATE TABLE exam_paper_question (
    id             BIGSERIAL PRIMARY KEY,
    paper_id       BIGINT NOT NULL REFERENCES exam_paper(id) ON DELETE CASCADE,
    question_id    BIGINT NOT NULL REFERENCES exam_question(id) ON DELETE RESTRICT,
    section_title  VARCHAR(64) DEFAULT '', -- 如“一、选择题”“四、阅读理解”
    question_no    VARCHAR(16) NOT NULL,   -- 如 “1”“2”“4(1)”
    max_score      NUMERIC(6,2) NOT NULL CHECK (max_score >= 0),
    sort_order     INT NOT NULL DEFAULT 0,
    UNIQUE (paper_id, question_id)
);

CREATE INDEX idx_paper_question_order ON exam_paper_question(paper_id, sort_order);

-- 12. 入学诊断卷分班分数段规则表
CREATE TABLE exam_placement_rule (
    id                   BIGSERIAL PRIMARY KEY,
    paper_id             BIGINT NOT NULL REFERENCES exam_paper(id) ON DELETE CASCADE,
    class_type_id        BIGINT NOT NULL REFERENCES edu_class_type(id) ON DELETE RESTRICT,
    min_score            NUMERIC(6,2) NOT NULL CHECK (min_score >= 0),
    max_score            NUMERIC(6,2) NOT NULL CHECK (max_score >= min_score),
    recommendation_text  TEXT DEFAULT '', -- 该分数段默认分班建议话术
    sort_order           INT NOT NULL DEFAULT 0,
    UNIQUE (paper_id, class_type_id)
);

CREATE INDEX idx_placement_rule_paper ON exam_placement_rule(paper_id, min_score);

-- =============================================================================
-- 四、 学员建档、新生分班诊断与随堂测验 (biz_*)
-- =============================================================================

-- 13. 学员档案表（校区必选归属）
CREATE TABLE biz_student (
    id            BIGSERIAL PRIMARY KEY,
    name          VARCHAR(64) NOT NULL,
    campus_id     BIGINT NOT NULL REFERENCES sys_campus(id) ON DELETE RESTRICT,
    grade_id      BIGINT REFERENCES edu_grade(id) ON DELETE SET NULL,
    parent_name   VARCHAR(64) DEFAULT '',
    parent_phone  VARCHAR(32) DEFAULT '',
    remark        TEXT DEFAULT '',
    created_by    BIGINT REFERENCES sys_user(id) ON DELETE SET NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_student_campus ON biz_student(campus_id, created_at DESC);
CREATE INDEX idx_student_name   ON biz_student(name);

CREATE TRIGGER trg_biz_student_updated_at
    BEFORE UPDATE ON biz_student
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- 14. 新生入学诊断记录表（单人维度）
CREATE TABLE biz_diagnostic_record (
    id                         BIGSERIAL PRIMARY KEY,
    student_id                 BIGINT NOT NULL REFERENCES biz_student(id) ON DELETE RESTRICT,
    campus_id                  BIGINT NOT NULL REFERENCES sys_campus(id) ON DELETE RESTRICT, -- 冗余快照，保障历史校区统计稳定
    paper_id                   BIGINT NOT NULL REFERENCES exam_paper(id) ON DELETE RESTRICT,
    total_score                NUMERIC(6,2) NOT NULL DEFAULT 0,
    paper_total_score          NUMERIC(6,2) NOT NULL DEFAULT 0,
    recommended_class_type_id  BIGINT REFERENCES edu_class_type(id) ON DELETE SET NULL,
    report_status              VARCHAR(16) NOT NULL DEFAULT 'draft' CHECK (report_status IN ('draft', 'generating', 'ready')),
    -- 固化报告快照：知识点掌握度、AI 错题剖析、推荐变式题内容，防历史报告随题库改动错乱
    report_snapshot            JSONB NOT NULL DEFAULT '{}'::jsonb,
    consultant_note            TEXT DEFAULT '', -- 顾问跟进备注（打印报告时可选隐藏）
    created_by                 BIGINT REFERENCES sys_user(id) ON DELETE SET NULL,
    created_at                 TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at                 TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_diag_campus_time ON biz_diagnostic_record(campus_id, created_at DESC);
CREATE INDEX idx_diag_student     ON biz_diagnostic_record(student_id, created_at DESC);
CREATE INDEX idx_diag_paper       ON biz_diagnostic_record(paper_id);
CREATE INDEX idx_diag_class_type  ON biz_diagnostic_record(recommended_class_type_id);

CREATE TRIGGER trg_biz_diagnostic_record_updated_at
    BEFORE UPDATE ON biz_diagnostic_record
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- 15. 新生入学诊断逐题得分明细表
CREATE TABLE biz_diagnostic_detail (
    id                 BIGSERIAL PRIMARY KEY,
    record_id          BIGINT NOT NULL REFERENCES biz_diagnostic_record(id) ON DELETE CASCADE,
    paper_question_id  BIGINT NOT NULL REFERENCES exam_paper_question(id) ON DELETE RESTRICT,
    question_id        BIGINT NOT NULL REFERENCES exam_question(id) ON DELETE RESTRICT,
    max_score          NUMERIC(6,2) NOT NULL CHECK (max_score >= 0),
    actual_score       NUMERIC(6,2) NOT NULL CHECK (actual_score >= 0 AND actual_score <= max_score),
    score_rate         NUMERIC(5,4) GENERATED ALWAYS AS (
                           CASE WHEN max_score > 0 THEN ROUND(actual_score / max_score, 4) ELSE 0 END
                       ) STORED,
    is_wrong           BOOLEAN GENERATED ALWAYS AS (actual_score < max_score) STORED,
    -- 作文题 Rubric 分项打分，如 {"审题立意": 8, "结构层次": 6, "语言表达": 7}
    rubric_scores      JSONB NOT NULL DEFAULT '{}'::jsonb,
    UNIQUE (record_id, paper_question_id)
);

CREATE INDEX idx_diag_detail_record   ON biz_diagnostic_detail(record_id);
CREATE INDEX idx_diag_detail_question ON biz_diagnostic_detail(question_id, is_wrong);

-- 16. 随堂测验记录表（课次/群体维度）
CREATE TABLE biz_quiz_record (
    id              BIGSERIAL PRIMARY KEY,
    paper_id        BIGINT NOT NULL REFERENCES exam_paper(id) ON DELETE RESTRICT,
    lesson_name     VARCHAR(128) NOT NULL, -- 如“秋季第3讲：巧算与凑十法”
    quiz_date       DATE NOT NULL DEFAULT CURRENT_DATE,
    campus_id       BIGINT REFERENCES sys_campus(id) ON DELETE SET NULL,      -- 可选关联校区
    class_type_id   BIGINT REFERENCES edu_class_type(id) ON DELETE SET NULL,  -- 可选关联班型
    avg_score_rate  NUMERIC(5,4) NOT NULL DEFAULT 0 CHECK (avg_score_rate BETWEEN 0 AND 1),
    report_status   VARCHAR(16) NOT NULL DEFAULT 'draft' CHECK (report_status IN ('draft', 'generating', 'ready')),
    report_snapshot JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_by      BIGINT REFERENCES sys_user(id) ON DELETE SET NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_quiz_campus_date ON biz_quiz_record(campus_id, quiz_date DESC);
CREATE INDEX idx_quiz_paper       ON biz_quiz_record(paper_id);

CREATE TRIGGER trg_biz_quiz_record_updated_at
    BEFORE UPDATE ON biz_quiz_record
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- 17. 随堂测验单题得分率明细表
CREATE TABLE biz_quiz_detail (
    id                 BIGSERIAL PRIMARY KEY,
    record_id          BIGINT NOT NULL REFERENCES biz_quiz_record(id) ON DELETE CASCADE,
    paper_question_id  BIGINT NOT NULL REFERENCES exam_paper_question(id) ON DELETE RESTRICT,
    question_id        BIGINT NOT NULL REFERENCES exam_question(id) ON DELETE RESTRICT,
    score_rate         NUMERIC(5,4) NOT NULL CHECK (score_rate BETWEEN 0 AND 1), -- 0.0000 ~ 1.0000
    is_low_rate        BOOLEAN GENERATED ALWAYS AS (score_rate < 0.6000) STORED,
    UNIQUE (record_id, paper_question_id)
);

CREATE INDEX idx_quiz_detail_record   ON biz_quiz_detail(record_id);
CREATE INDEX idx_quiz_detail_question ON biz_quiz_detail(question_id, is_low_rate);

-- =============================================================================
-- 五、 变式题推荐追踪与报告调阅审计 (支撑模块 5 统计看板)
-- =============================================================================

-- 18. 变式题推荐追踪表（精确统计各知识点“库内命中 vs AI兜底”比例，支撑题库健康度红榜预警）
CREATE TABLE biz_variant_recommendation (
    id                       BIGSERIAL PRIMARY KEY,
    biz_type                 VARCHAR(16) NOT NULL CHECK (biz_type IN ('diagnostic', 'quiz')),
    biz_record_id            BIGINT NOT NULL,
    source_question_id       BIGINT NOT NULL REFERENCES exam_question(id) ON DELETE CASCADE,
    node_id                  BIGINT REFERENCES edu_syllabus_node(id) ON DELETE SET NULL,
    recommended_question_id  BIGINT REFERENCES exam_question(id) ON DELETE SET NULL,
    rec_source               VARCHAR(20) NOT NULL CHECK (rec_source IN ('bank', 'ai_generated')),
    sort_order               INT NOT NULL DEFAULT 0,
    created_at               TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_variant_rec_biz  ON biz_variant_recommendation(biz_type, biz_record_id);
CREATE INDEX idx_variant_rec_node ON biz_variant_recommendation(node_id, rec_source, created_at DESC);

-- 19. 报告调阅日志表（支撑模块 5“顾问报告调阅量”团队产出统计）
CREATE TABLE biz_report_view_log (
    id             BIGSERIAL PRIMARY KEY,
    biz_type       VARCHAR(16) NOT NULL CHECK (biz_type IN ('diagnostic', 'quiz')),
    biz_record_id  BIGINT NOT NULL,
    viewer_id      BIGINT NOT NULL REFERENCES sys_user(id) ON DELETE CASCADE,
    viewer_role    VARCHAR(20) NOT NULL,
    campus_id      BIGINT REFERENCES sys_campus(id) ON DELETE SET NULL,
    viewed_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_report_view_viewer ON biz_report_view_log(viewer_id, viewed_at DESC);
CREATE INDEX idx_report_view_biz    ON biz_report_view_log(biz_type, biz_record_id);

COMMIT;
