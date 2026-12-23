-- =============================================================================
-- NexusEdu (智枢教研) MySQL 8.0+ 初始化建表脚本
-- 版本: 000001 (与 PostgreSQL 版本字段 100% 对齐)
-- =============================================================================

CREATE TABLE IF NOT EXISTS sys_campus (
    id          BIGINT AUTO_INCREMENT PRIMARY KEY,
    name        VARCHAR(64) NOT NULL UNIQUE,
    code        VARCHAR(32) NOT NULL UNIQUE,
    address     VARCHAR(255) DEFAULT '',
    status      TINYINT NOT NULL DEFAULT 1,
    created_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS sys_user (
    id                BIGINT AUTO_INCREMENT PRIMARY KEY,
    username          VARCHAR(64) NOT NULL UNIQUE,
    password_hash     VARCHAR(255) NOT NULL,
    real_name         VARCHAR(64) NOT NULL,
    role              VARCHAR(20) NOT NULL,
    phone             VARCHAR(32) DEFAULT '',
    default_campus_id BIGINT NULL,
    status            TINYINT NOT NULL DEFAULT 1,
    last_login_at     DATETIME NULL,
    created_at        DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at        DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    INDEX idx_sys_user_role (role),
    CONSTRAINT fk_user_campus FOREIGN KEY (default_campus_id) REFERENCES sys_campus(id) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS sys_media_asset (
    id               BIGINT AUTO_INCREMENT PRIMARY KEY,
    sha256           CHAR(64) NOT NULL UNIQUE,
    storage_provider VARCHAR(32) NOT NULL DEFAULT 'local',
    storage_key      VARCHAR(512) NOT NULL,
    url              VARCHAR(512) NOT NULL,
    original_name    VARCHAR(255) DEFAULT '',
    mime_type        VARCHAR(64) NOT NULL,
    file_size        BIGINT NOT NULL DEFAULT 0,
    width            INT NOT NULL DEFAULT 0,
    height           INT NOT NULL DEFAULT 0,
    uploaded_by      BIGINT NULL,
    created_at       DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT fk_asset_user FOREIGN KEY (uploaded_by) REFERENCES sys_user(id) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS edu_grade (
    id          BIGINT AUTO_INCREMENT PRIMARY KEY,
    name        VARCHAR(32) NOT NULL UNIQUE,
    sort_order  INT NOT NULL DEFAULT 0,
    status      TINYINT NOT NULL DEFAULT 1,
    created_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS edu_subject (
    id          BIGINT AUTO_INCREMENT PRIMARY KEY,
    name        VARCHAR(32) NOT NULL UNIQUE,
    sort_order  INT NOT NULL DEFAULT 0,
    status      TINYINT NOT NULL DEFAULT 1,
    created_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS edu_class_type (
    id          BIGINT AUTO_INCREMENT PRIMARY KEY,
    name        VARCHAR(32) NOT NULL UNIQUE,
    code        VARCHAR(32) NOT NULL UNIQUE,
    badge_color VARCHAR(16) NOT NULL DEFAULT '#2563EB',
    description VARCHAR(255) DEFAULT '',
    sort_order  INT NOT NULL DEFAULT 0,
    status      TINYINT NOT NULL DEFAULT 1,
    created_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS edu_syllabus_node (
    id             BIGINT AUTO_INCREMENT PRIMARY KEY,
    grade_id       BIGINT NOT NULL,
    subject_id     BIGINT NOT NULL,
    class_type_id  BIGINT NOT NULL,
    parent_id      BIGINT NULL,
    path           VARCHAR(512) NOT NULL DEFAULT '/',
    level          SMALLINT NOT NULL DEFAULT 1,
    name           VARCHAR(128) NOT NULL,
    description    TEXT,
    sort_order     INT NOT NULL DEFAULT 0,
    created_by     BIGINT NULL,
    created_at     DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at     DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    INDEX idx_syllabus_scope_parent (grade_id, subject_id, class_type_id, parent_id, sort_order),
    INDEX idx_syllabus_path (path(255)),
    CONSTRAINT fk_syl_grade FOREIGN KEY (grade_id) REFERENCES edu_grade(id) ON DELETE RESTRICT,
    CONSTRAINT fk_syl_subject FOREIGN KEY (subject_id) REFERENCES edu_subject(id) ON DELETE RESTRICT,
    CONSTRAINT fk_syl_ct FOREIGN KEY (class_type_id) REFERENCES edu_class_type(id) ON DELETE RESTRICT,
    CONSTRAINT fk_syl_parent FOREIGN KEY (parent_id) REFERENCES edu_syllabus_node(id) ON DELETE CASCADE,
    CONSTRAINT fk_syl_user FOREIGN KEY (created_by) REFERENCES sys_user(id) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS exam_question (
    id             BIGINT AUTO_INCREMENT PRIMARY KEY,
    grade_id       BIGINT NOT NULL,
    subject_id     BIGINT NOT NULL,
    parent_id      BIGINT NULL,
    question_type  VARCHAR(24) NOT NULL,
    display_type   VARCHAR(32) NOT NULL DEFAULT '',
    stem_md        MEDIUMTEXT NOT NULL,
    answer_md      TEXT,
    analysis_md    TEXT,
    content_json   JSON NOT NULL DEFAULT (JSON_OBJECT()),
    asset_ids      JSON NOT NULL DEFAULT (JSON_ARRAY()),
    default_score  DECIMAL(6,2) NOT NULL DEFAULT 5.00,
    difficulty     SMALLINT NOT NULL DEFAULT 2,
    source         VARCHAR(20) NOT NULL DEFAULT 'manual',
    ai_meta        JSON NOT NULL DEFAULT (JSON_OBJECT()),
    need_review    BOOLEAN NOT NULL DEFAULT FALSE,
    sort_order     INT NOT NULL DEFAULT 0,
    created_by     BIGINT NULL,
    created_at     DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at     DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    INDEX idx_question_scope_type (grade_id, subject_id, question_type),
    INDEX idx_question_parent (parent_id),
    INDEX idx_question_source (source, need_review),
    CONSTRAINT fk_q_grade FOREIGN KEY (grade_id) REFERENCES edu_grade(id) ON DELETE RESTRICT,
    CONSTRAINT fk_q_subject FOREIGN KEY (subject_id) REFERENCES edu_subject(id) ON DELETE RESTRICT,
    CONSTRAINT fk_q_parent FOREIGN KEY (parent_id) REFERENCES exam_question(id) ON DELETE CASCADE,
    CONSTRAINT fk_q_user FOREIGN KEY (created_by) REFERENCES sys_user(id) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS exam_question_node_rel (
    id            BIGINT AUTO_INCREMENT PRIMARY KEY,
    question_id   BIGINT NOT NULL,
    node_id       BIGINT NOT NULL,
    match_source  VARCHAR(20) NOT NULL DEFAULT 'manual',
    confidence    DECIMAL(4,3) NULL,
    is_verified   BOOLEAN NOT NULL DEFAULT TRUE,
    created_at    DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE KEY uk_qnr_q_node (question_id, node_id),
    INDEX idx_qnr_node_source (node_id, match_source),
    CONSTRAINT fk_qnr_q FOREIGN KEY (question_id) REFERENCES exam_question(id) ON DELETE CASCADE,
    CONSTRAINT fk_qnr_node FOREIGN KEY (node_id) REFERENCES edu_syllabus_node(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS exam_paper (
    id           BIGINT AUTO_INCREMENT PRIMARY KEY,
    title        VARCHAR(128) NOT NULL,
    paper_type   VARCHAR(20) NOT NULL,
    grade_id     BIGINT NOT NULL,
    subject_id   BIGINT NOT NULL,
    total_score  DECIMAL(6,2) NOT NULL DEFAULT 0,
    description  TEXT,
    status       VARCHAR(16) NOT NULL DEFAULT 'published',
    created_by   BIGINT NULL,
    created_at   DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at   DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    INDEX idx_paper_scope_type (paper_type, grade_id, subject_id, status),
    CONSTRAINT fk_paper_grade FOREIGN KEY (grade_id) REFERENCES edu_grade(id) ON DELETE RESTRICT,
    CONSTRAINT fk_paper_subject FOREIGN KEY (subject_id) REFERENCES edu_subject(id) ON DELETE RESTRICT,
    CONSTRAINT fk_paper_user FOREIGN KEY (created_by) REFERENCES sys_user(id) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS exam_paper_question (
    id             BIGINT AUTO_INCREMENT PRIMARY KEY,
    paper_id       BIGINT NOT NULL,
    question_id    BIGINT NOT NULL,
    section_title  VARCHAR(64) DEFAULT '',
    question_no    VARCHAR(16) NOT NULL,
    max_score      DECIMAL(6,2) NOT NULL,
    sort_order     INT NOT NULL DEFAULT 0,
    UNIQUE KEY uk_pq (paper_id, question_id),
    INDEX idx_pq_order (paper_id, sort_order),
    CONSTRAINT fk_pq_paper FOREIGN KEY (paper_id) REFERENCES exam_paper(id) ON DELETE CASCADE,
    CONSTRAINT fk_pq_question FOREIGN KEY (question_id) REFERENCES exam_question(id) ON DELETE RESTRICT
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS exam_placement_rule (
    id                   BIGINT AUTO_INCREMENT PRIMARY KEY,
    paper_id             BIGINT NOT NULL,
    class_type_id        BIGINT NOT NULL,
    min_score            DECIMAL(6,2) NOT NULL,
    max_score            DECIMAL(6,2) NOT NULL,
    recommendation_text  TEXT,
    sort_order           INT NOT NULL DEFAULT 0,
    UNIQUE KEY uk_pr_paper_ct (paper_id, class_type_id),
    INDEX idx_pr_paper (paper_id, min_score),
    CONSTRAINT fk_pr_paper FOREIGN KEY (paper_id) REFERENCES exam_paper(id) ON DELETE CASCADE,
    CONSTRAINT fk_pr_ct FOREIGN KEY (class_type_id) REFERENCES edu_class_type(id) ON DELETE RESTRICT
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS biz_student (
    id            BIGINT AUTO_INCREMENT PRIMARY KEY,
    name          VARCHAR(64) NOT NULL,
    campus_id     BIGINT NOT NULL,
    grade_id      BIGINT NULL,
    parent_name   VARCHAR(64) DEFAULT '',
    parent_phone  VARCHAR(32) DEFAULT '',
    remark        TEXT,
    created_by    BIGINT NULL,
    created_at    DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at    DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    INDEX idx_student_campus (campus_id, created_at),
    INDEX idx_student_name (name),
    CONSTRAINT fk_stu_campus FOREIGN KEY (campus_id) REFERENCES sys_campus(id) ON DELETE RESTRICT,
    CONSTRAINT fk_stu_grade FOREIGN KEY (grade_id) REFERENCES edu_grade(id) ON DELETE SET NULL,
    CONSTRAINT fk_stu_user FOREIGN KEY (created_by) REFERENCES sys_user(id) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS biz_diagnostic_record (
    id                         BIGINT AUTO_INCREMENT PRIMARY KEY,
    student_id                 BIGINT NOT NULL,
    campus_id                  BIGINT NOT NULL,
    paper_id                   BIGINT NOT NULL,
    total_score                DECIMAL(6,2) NOT NULL DEFAULT 0,
    paper_total_score          DECIMAL(6,2) NOT NULL DEFAULT 0,
    recommended_class_type_id  BIGINT NULL,
    report_status              VARCHAR(16) NOT NULL DEFAULT 'draft',
    report_snapshot            JSON NOT NULL DEFAULT (JSON_OBJECT()),
    consultant_note            TEXT,
    created_by                 BIGINT NULL,
    created_at                 DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at                 DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    INDEX idx_diag_campus_time (campus_id, created_at),
    INDEX idx_diag_student (student_id, created_at),
    INDEX idx_diag_paper (paper_id),
    CONSTRAINT fk_diag_stu FOREIGN KEY (student_id) REFERENCES biz_student(id) ON DELETE RESTRICT,
    CONSTRAINT fk_diag_campus FOREIGN KEY (campus_id) REFERENCES sys_campus(id) ON DELETE RESTRICT,
    CONSTRAINT fk_diag_paper FOREIGN KEY (paper_id) REFERENCES exam_paper(id) ON DELETE RESTRICT,
    CONSTRAINT fk_diag_ct FOREIGN KEY (recommended_class_type_id) REFERENCES edu_class_type(id) ON DELETE SET NULL,
    CONSTRAINT fk_diag_user FOREIGN KEY (created_by) REFERENCES sys_user(id) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS biz_diagnostic_detail (
    id                 BIGINT AUTO_INCREMENT PRIMARY KEY,
    record_id          BIGINT NOT NULL,
    paper_question_id  BIGINT NOT NULL,
    question_id        BIGINT NOT NULL,
    max_score          DECIMAL(6,2) NOT NULL,
    actual_score       DECIMAL(6,2) NOT NULL,
    score_rate         DECIMAL(5,4) GENERATED ALWAYS AS (
                           CASE WHEN max_score > 0 THEN ROUND(actual_score / max_score, 4) ELSE 0 END
                       ) STORED,
    is_wrong           BOOLEAN GENERATED ALWAYS AS (actual_score < max_score) STORED,
    rubric_scores      JSON NOT NULL DEFAULT (JSON_OBJECT()),
    UNIQUE KEY uk_diag_detail (record_id, paper_question_id),
    INDEX idx_diag_detail_q (question_id, is_wrong),
    CONSTRAINT fk_dd_rec FOREIGN KEY (record_id) REFERENCES biz_diagnostic_record(id) ON DELETE CASCADE,
    CONSTRAINT fk_dd_pq FOREIGN KEY (paper_question_id) REFERENCES exam_paper_question(id) ON DELETE RESTRICT,
    CONSTRAINT fk_dd_q FOREIGN KEY (question_id) REFERENCES exam_question(id) ON DELETE RESTRICT
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS biz_quiz_record (
    id              BIGINT AUTO_INCREMENT PRIMARY KEY,
    paper_id        BIGINT NOT NULL,
    lesson_name     VARCHAR(128) NOT NULL,
    quiz_date       DATE NOT NULL,
    campus_id       BIGINT NULL,
    class_type_id   BIGINT NULL,
    avg_score_rate  DECIMAL(5,4) NOT NULL DEFAULT 0,
    report_status   VARCHAR(16) NOT NULL DEFAULT 'draft',
    report_snapshot JSON NOT NULL DEFAULT (JSON_OBJECT()),
    created_by      BIGINT NULL,
    created_at      DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at      DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    INDEX idx_quiz_campus_date (campus_id, quiz_date),
    INDEX idx_quiz_paper (paper_id),
    CONSTRAINT fk_quiz_paper FOREIGN KEY (paper_id) REFERENCES exam_paper(id) ON DELETE RESTRICT,
    CONSTRAINT fk_quiz_campus FOREIGN KEY (campus_id) REFERENCES sys_campus(id) ON DELETE SET NULL,
    CONSTRAINT fk_quiz_ct FOREIGN KEY (class_type_id) REFERENCES edu_class_type(id) ON DELETE SET NULL,
    CONSTRAINT fk_quiz_user FOREIGN KEY (created_by) REFERENCES sys_user(id) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS biz_quiz_detail (
    id                 BIGINT AUTO_INCREMENT PRIMARY KEY,
    record_id          BIGINT NOT NULL,
    paper_question_id  BIGINT NOT NULL,
    question_id        BIGINT NOT NULL,
    score_rate         DECIMAL(5,4) NOT NULL,
    is_low_rate        BOOLEAN GENERATED ALWAYS AS (score_rate < 0.6000) STORED,
    UNIQUE KEY uk_quiz_detail (record_id, paper_question_id),
    INDEX idx_quiz_detail_q (question_id, is_low_rate),
    CONSTRAINT fk_qd_rec FOREIGN KEY (record_id) REFERENCES biz_quiz_record(id) ON DELETE CASCADE,
    CONSTRAINT fk_qd_pq FOREIGN KEY (paper_question_id) REFERENCES exam_paper_question(id) ON DELETE RESTRICT,
    CONSTRAINT fk_qd_q FOREIGN KEY (question_id) REFERENCES exam_question(id) ON DELETE RESTRICT
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS biz_variant_recommendation (
    id                       BIGINT AUTO_INCREMENT PRIMARY KEY,
    biz_type                 VARCHAR(16) NOT NULL,
    biz_record_id            BIGINT NOT NULL,
    source_question_id       BIGINT NOT NULL,
    node_id                  BIGINT NULL,
    recommended_question_id  BIGINT NULL,
    rec_source               VARCHAR(20) NOT NULL,
    sort_order               INT NOT NULL DEFAULT 0,
    created_at               DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    INDEX idx_vr_biz (biz_type, biz_record_id),
    INDEX idx_vr_node (node_id, rec_source, created_at),
    CONSTRAINT fk_vr_src FOREIGN KEY (source_question_id) REFERENCES exam_question(id) ON DELETE CASCADE,
    CONSTRAINT fk_vr_node FOREIGN KEY (node_id) REFERENCES edu_syllabus_node(id) ON DELETE SET NULL,
    CONSTRAINT fk_vr_rec FOREIGN KEY (recommended_question_id) REFERENCES exam_question(id) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS biz_report_view_log (
    id             BIGINT AUTO_INCREMENT PRIMARY KEY,
    biz_type       VARCHAR(16) NOT NULL,
    biz_record_id  BIGINT NOT NULL,
    viewer_id      BIGINT NOT NULL,
    viewer_role    VARCHAR(20) NOT NULL,
    campus_id      BIGINT NULL,
    viewed_at      DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    INDEX idx_rv_viewer (viewer_id, viewed_at),
    INDEX idx_rv_biz (biz_type, biz_record_id),
    CONSTRAINT fk_rv_user FOREIGN KEY (viewer_id) REFERENCES sys_user(id) ON DELETE CASCADE,
    CONSTRAINT fk_rv_campus FOREIGN KEY (campus_id) REFERENCES sys_campus(id) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
