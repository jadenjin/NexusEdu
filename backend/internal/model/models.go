package model

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"time"

	"gorm.io/gorm"
)

// JSONMap maps JSON / JSONB columns cleanly in both MySQL 8 and PostgreSQL.
type JSONMap map[string]any

func (j JSONMap) Value() (driver.Value, error) {
	if j == nil {
		return "{}", nil
	}
	b, err := json.Marshal(j)
	return string(b), err
}

func (j *JSONMap) Scan(value any) error {
	if value == nil {
		*j = JSONMap{}
		return nil
	}
	var bytes []byte
	switch v := value.(type) {
	case []byte:
		bytes = v
	case string:
		bytes = []byte(v)
	default:
		return fmt.Errorf("unsupported JSON type %T", value)
	}
	if len(bytes) == 0 {
		*j = JSONMap{}
		return nil
	}
	return json.Unmarshal(bytes, j)
}

// JSONInt64Array stores an int64 slice as JSON array cleanly across MySQL 8 and PostgreSQL.
type JSONInt64Array []int64

func (a JSONInt64Array) Value() (driver.Value, error) {
	if len(a) == 0 {
		return "[]", nil
	}
	b, err := json.Marshal(a)
	return string(b), err
}

func (a *JSONInt64Array) Scan(value any) error {
	if value == nil {
		*a = JSONInt64Array{}
		return nil
	}
	var bytes []byte
	switch v := value.(type) {
	case []byte:
		bytes = v
	case string:
		bytes = []byte(v)
	default:
		return fmt.Errorf("unsupported JSON array type %T", value)
	}
	if len(bytes) == 0 {
		*a = JSONInt64Array{}
		return nil
	}
	return json.Unmarshal(bytes, a)
}

type SysCampus struct {
	ID        int64     `gorm:"primaryKey" json:"id"`
	Name      string    `gorm:"size:64;uniqueIndex;not null" json:"name"`
	Code      string    `gorm:"size:32;uniqueIndex;not null" json:"code"`
	Address   string    `gorm:"size:255" json:"address"`
	Status    int16     `gorm:"default:1" json:"status"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (SysCampus) TableName() string { return "sys_campus" }

type SysUser struct {
	ID              int64      `gorm:"primaryKey" json:"id"`
	Username        string     `gorm:"size:64;uniqueIndex;not null" json:"username"`
	PasswordHash    string     `gorm:"size:255;not null" json:"-"`
	RealName        string     `gorm:"size:64;not null" json:"real_name"`
	Role            string     `gorm:"size:20;not null" json:"role"` // admin | teacher | consultant
	Phone           string     `gorm:"size:32" json:"phone"`
	DefaultCampusID *int64     `json:"default_campus_id"`
	Status          int16      `gorm:"default:1" json:"status"`
	LastLoginAt     *time.Time `json:"last_login_at"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

func (SysUser) TableName() string { return "sys_user" }

type SysMediaAsset struct {
	ID              int64     `gorm:"primaryKey" json:"id"`
	SHA256          string    `gorm:"column:sha256;size:64;uniqueIndex;not null" json:"sha256"`
	StorageProvider string    `gorm:"size:32;default:local" json:"storage_provider"`
	StorageKey      string    `gorm:"size:512;not null" json:"storage_key"`
	URL             string    `gorm:"column:url;size:512;not null" json:"url"`
	OriginalName    string    `gorm:"size:255" json:"original_name"`
	MimeType        string    `gorm:"size:64;not null" json:"mime_type"`
	FileSize        int64     `json:"file_size"`
	Width           int       `json:"width"`
	Height          int       `json:"height"`
	UploadedBy      *int64    `json:"uploaded_by"`
	CreatedAt       time.Time `json:"created_at"`
}

func (SysMediaAsset) TableName() string { return "sys_media_asset" }

type SysAIConfig struct {
	ID            int64     `gorm:"primaryKey" json:"id"`
	ProviderName  string    `gorm:"column:provider_name;size:64;default:OpenAI 兼容" json:"provider_name"`
	BaseURL       string    `gorm:"column:base_url;size:255" json:"base_url"`
	APIKey        string    `gorm:"column:api_key;size:512" json:"-"`
	ChatModel     string    `gorm:"column:chat_model;size:128" json:"chat_model"`
	VisionModel   string    `gorm:"column:vision_model;size:128" json:"vision_model"`
	OCREndpoint   string    `gorm:"column:ocr_endpoint;size:255" json:"ocr_endpoint"`
	OCRAPIKey     string    `gorm:"column:ocr_api_key;size:512" json:"-"`
	EnableAIParse bool      `gorm:"column:enable_ai_parse;default:true" json:"enable_ai_parse"`
	UpdatedBy     *int64    `gorm:"column:updated_by" json:"updated_by"`
	UpdatedAt     time.Time `gorm:"column:updated_at" json:"updated_at"`
}

func (SysAIConfig) TableName() string { return "sys_ai_config" }

type EduGrade struct {
	ID        int64     `gorm:"primaryKey" json:"id"`
	Name      string    `gorm:"size:32;uniqueIndex;not null" json:"name"`
	SortOrder int       `json:"sort_order"`
	Status    int16     `gorm:"default:1" json:"status"`
	CreatedAt time.Time `json:"created_at"`
}

func (EduGrade) TableName() string { return "edu_grade" }

type EduSubject struct {
	ID        int64     `gorm:"primaryKey" json:"id"`
	Name      string    `gorm:"size:32;uniqueIndex;not null" json:"name"`
	SortOrder int       `json:"sort_order"`
	Status    int16     `gorm:"default:1" json:"status"`
	CreatedAt time.Time `json:"created_at"`
}

func (EduSubject) TableName() string { return "edu_subject" }

type EduClassType struct {
	ID          int64     `gorm:"primaryKey" json:"id"`
	Name        string    `gorm:"size:32;uniqueIndex;not null" json:"name"`
	Code        string    `gorm:"size:32;uniqueIndex;not null" json:"code"`
	BadgeColor  string    `gorm:"size:16;default:#2563EB" json:"badge_color"`
	Description string    `gorm:"size:255" json:"description"`
	SortOrder   int       `json:"sort_order"`
	Status      int16     `gorm:"default:1" json:"status"`
	CreatedAt   time.Time `json:"created_at"`
}

func (EduClassType) TableName() string { return "edu_class_type" }

// EduSyllabusImage stores the original uploaded curriculum syllabus poster image per (Grade + Subject + ClassType).
type EduSyllabusImage struct {
	ID          int64     `gorm:"primaryKey" json:"id"`
	GradeID     int64     `gorm:"column:grade_id;not null;uniqueIndex:idx_syllabus_img_scope" json:"grade_id"`
	SubjectID   int64     `gorm:"column:subject_id;not null;uniqueIndex:idx_syllabus_img_scope" json:"subject_id"`
	ClassTypeID int64     `gorm:"column:class_type_id;not null;uniqueIndex:idx_syllabus_img_scope" json:"class_type_id"`
	ImageURL    string    `gorm:"column:image_url;size:512;not null" json:"image_url"`
	AssetID     *int64    `gorm:"column:asset_id" json:"asset_id"`
	Title       string    `gorm:"column:title;size:128" json:"title"`
	UpdatedAt   time.Time `gorm:"column:updated_at" json:"updated_at"`
}

func (EduSyllabusImage) TableName() string { return "edu_syllabus_image" }

type EduSyllabusNode struct {
	ID          int64     `gorm:"primaryKey" json:"id"`
	GradeID     int64     `gorm:"not null" json:"grade_id"`
	SubjectID   int64     `gorm:"not null" json:"subject_id"`
	ClassTypeID int64     `gorm:"not null" json:"class_type_id"`
	ParentID    *int64    `json:"parent_id"`
	Path        string    `gorm:"size:512;default:/" json:"path"`
	Level       int16     `gorm:"default:1" json:"level"`
	Name        string    `gorm:"size:128;not null" json:"name"`
	Description string    `json:"description"`
	SortOrder   int       `json:"sort_order"`
	CreatedBy   *int64    `json:"created_by"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`

	// Computed fields for tree API responses (not persisted)
	QuestionCount   int64              `gorm:"-" json:"question_count"`
	AIFallbackCount int64              `gorm:"-" json:"ai_fallback_count"`
	Children        []*EduSyllabusNode `gorm:"-" json:"children,omitempty"`
}

func (EduSyllabusNode) TableName() string { return "edu_syllabus_node" }

type ExamQuestion struct {
	ID           int64         `gorm:"primaryKey" json:"id"`
	GradeID      int64         `gorm:"not null" json:"grade_id"`
	SubjectID    int64         `gorm:"not null" json:"subject_id"`
	ParentID     *int64        `json:"parent_id"`
	QuestionType string        `gorm:"size:24;not null" json:"question_type"`
	DisplayType  string        `gorm:"size:32" json:"display_type"`
	StemMD       string         `gorm:"column:stem_md;not null" json:"stem_md"`
	AnswerMD     string         `gorm:"column:answer_md" json:"answer_md"`
	AnalysisMD   string         `gorm:"column:analysis_md" json:"analysis_md"`
	ContentJSON  JSONMap        `gorm:"column:content_json;type:json" json:"content_json"`
	AssetIDs     JSONInt64Array `gorm:"column:asset_ids;type:json" json:"asset_ids"`
	DefaultScore float64        `gorm:"column:default_score;default:5" json:"default_score"`
	Difficulty   int16          `gorm:"column:difficulty;default:2" json:"difficulty"`
	Source       string         `gorm:"column:source;size:20;default:manual" json:"source"`
	AIMeta       JSONMap        `gorm:"column:ai_meta;type:json" json:"ai_meta"`
	NeedReview   bool          `gorm:"default:false" json:"need_review"`
	SortOrder    int           `json:"sort_order"`
	CreatedBy    *int64        `json:"created_by"`
	CreatedAt    time.Time     `json:"created_at"`
	UpdatedAt    time.Time     `json:"updated_at"`

	Children []ExamQuestion        `gorm:"-" json:"children,omitempty"`
	Nodes    []QuestionNodeBinding `gorm:"-" json:"nodes,omitempty"`
}

func (ExamQuestion) TableName() string { return "exam_question" }

// BeforeSave guarantees non-nil slice/map values so database/sql + pgx never short-circuit to SQL NULL on NOT NULL JSONB columns.
func (q *ExamQuestion) BeforeSave(tx *gorm.DB) error {
	if q.AssetIDs == nil {
		q.AssetIDs = JSONInt64Array{}
	}
	if q.ContentJSON == nil {
		q.ContentJSON = JSONMap{}
	}
	if q.AIMeta == nil {
		q.AIMeta = JSONMap{}
	}
	return nil
}

type QuestionNodeBinding struct {
	NodeID      int64    `json:"node_id"`
	NodeName    string   `json:"node_name"`
	ClassTypeID int64    `json:"class_type_id"`
	MatchSource string   `json:"match_source"`
	Confidence  *float64 `json:"confidence,omitempty"`
	IsVerified  bool     `json:"is_verified"`
}

type ExamQuestionNodeRel struct {
	ID          int64     `gorm:"primaryKey" json:"id"`
	QuestionID  int64     `gorm:"not null" json:"question_id"`
	NodeID      int64     `gorm:"not null" json:"node_id"`
	MatchSource string    `gorm:"size:20;default:manual" json:"match_source"`
	Confidence  *float64  `json:"confidence"`
	IsVerified  bool      `gorm:"default:true" json:"is_verified"`
	CreatedAt   time.Time `json:"created_at"`
}

func (ExamQuestionNodeRel) TableName() string { return "exam_question_node_rel" }

type ExamPaper struct {
	ID          int64     `gorm:"primaryKey" json:"id"`
	Title       string    `gorm:"size:128;not null" json:"title"`
	PaperType   string    `gorm:"size:20;not null" json:"paper_type"` // diagnostic | quiz
	GradeID     int64     `gorm:"not null" json:"grade_id"`
	SubjectID   int64     `gorm:"not null" json:"subject_id"`
	TotalScore  float64   `json:"total_score"`
	Season      string    `gorm:"column:season;size:32;default:''" json:"season"`
	LectureNo   string    `gorm:"column:lecture_no;size:32;default:''" json:"lecture_no"`
	Description string    `json:"description"`
	Status      string    `gorm:"size:16;default:published" json:"status"`
	CreatedBy   *int64    `json:"created_by"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`

	GradeName      string              `gorm:"-" json:"grade_name,omitempty"`
	SubjectName    string              `gorm:"-" json:"subject_name,omitempty"`
	QuestionCount  int64               `gorm:"-" json:"question_count,omitempty"`
	Questions      []ExamPaperQuestion `gorm:"-" json:"questions,omitempty"`
	PlacementRules []ExamPlacementRule `gorm:"-" json:"placement_rules,omitempty"`
}

func (ExamPaper) TableName() string { return "exam_paper" }

type ExamPaperQuestion struct {
	ID           int64   `gorm:"primaryKey" json:"id"`
	PaperID      int64   `gorm:"not null" json:"paper_id"`
	QuestionID   int64   `gorm:"not null" json:"question_id"`
	SectionTitle string  `gorm:"size:64" json:"section_title"`
	QuestionNo   string  `gorm:"size:16;not null" json:"question_no"`
	MaxScore     float64 `gorm:"not null" json:"max_score"`
	SortOrder    int     `json:"sort_order"`

	Question *ExamQuestion `gorm:"foreignKey:QuestionID" json:"question,omitempty"`
}

func (ExamPaperQuestion) TableName() string { return "exam_paper_question" }

type ExamPlacementRule struct {
	ID                 int64   `gorm:"primaryKey" json:"id"`
	PaperID            int64   `gorm:"not null" json:"paper_id"`
	ClassTypeID        int64   `gorm:"not null" json:"class_type_id"`
	MinScore           float64 `gorm:"not null" json:"min_score"`
	MaxScore           float64 `gorm:"not null" json:"max_score"`
	RecommendationText string  `json:"recommendation_text"`
	SortOrder          int     `json:"sort_order"`

	ClassTypeName string `gorm:"-" json:"class_type_name,omitempty"`
	BadgeColor    string `gorm:"-" json:"badge_color,omitempty"`
}

func (ExamPlacementRule) TableName() string { return "exam_placement_rule" }

type BizStudent struct {
	ID          int64     `gorm:"primaryKey" json:"id"`
	Name        string    `gorm:"size:64;not null" json:"name"`
	CampusID    int64     `gorm:"not null" json:"campus_id"`
	GradeID     *int64    `json:"grade_id"`
	ParentName  string    `gorm:"size:64" json:"parent_name"`
	ParentPhone string    `gorm:"size:32" json:"parent_phone"`
	Remark      string    `json:"remark"`
	CreatedBy   *int64    `json:"created_by"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`

	CampusName string `gorm:"-" json:"campus_name,omitempty"`
	GradeName  string `gorm:"-" json:"grade_name,omitempty"`
}

func (BizStudent) TableName() string { return "biz_student" }

type BizDiagnosticRecord struct {
	ID                     int64     `gorm:"primaryKey" json:"id"`
	StudentID              int64     `gorm:"not null" json:"student_id"`
	CampusID               int64     `gorm:"not null" json:"campus_id"`
	PaperID                int64     `gorm:"not null" json:"paper_id"`
	TotalScore             float64   `json:"total_score"`
	PaperTotalScore        float64   `json:"paper_total_score"`
	RecommendedClassTypeID *int64    `json:"recommended_class_type_id"`
	ReportStatus           string    `gorm:"size:16;default:draft" json:"report_status"`
	ReportSnapshot         JSONMap   `gorm:"type:json" json:"report_snapshot"`
	ConsultantNote         string    `json:"consultant_note"`
	TeacherName            string    `gorm:"column:teacher_name;size:64;default:''" json:"teacher_name"`
	DiagKind               string    `gorm:"column:diag_kind;size:20;default:diagnostic" json:"diag_kind"`
	GenerateVariants       bool      `gorm:"column:generate_variants;default:true" json:"generate_variants"`
	CreatedBy              *int64    `json:"created_by"`
	CreatedAt              time.Time `json:"created_at"`
	UpdatedAt              time.Time `json:"updated_at"`

	StudentName            string                `gorm:"-" json:"student_name,omitempty"`
	CampusName             string                `gorm:"-" json:"campus_name,omitempty"`
	PaperTitle             string                `gorm:"-" json:"paper_title,omitempty"`
	RecommendedClassType   string                `gorm:"-" json:"recommended_class_type,omitempty"`
	RecommendedBadgeColor  string                `gorm:"-" json:"recommended_badge_color,omitempty"`
	Details                []BizDiagnosticDetail `gorm:"-" json:"details,omitempty"`
}

func (BizDiagnosticRecord) TableName() string { return "biz_diagnostic_record" }

func (r *BizDiagnosticRecord) BeforeSave(tx *gorm.DB) error {
	if r.ReportSnapshot == nil {
		r.ReportSnapshot = JSONMap{}
	}
	return nil
}

type BizDiagnosticDetail struct {
	ID              int64   `gorm:"primaryKey" json:"id"`
	RecordID        int64   `gorm:"not null" json:"record_id"`
	PaperQuestionID int64   `gorm:"not null" json:"paper_question_id"`
	QuestionID      int64   `gorm:"not null" json:"question_id"`
	MaxScore        float64 `gorm:"not null" json:"max_score"`
	ActualScore     float64 `gorm:"not null" json:"actual_score"`
	ScoreRate       float64 `gorm:"->;column:score_rate" json:"score_rate"`
	IsWrong         bool    `gorm:"->;column:is_wrong" json:"is_wrong"`
	RubricScores    JSONMap `gorm:"type:json" json:"rubric_scores"`
}

func (BizDiagnosticDetail) TableName() string { return "biz_diagnostic_detail" }

func (d *BizDiagnosticDetail) BeforeSave(tx *gorm.DB) error {
	if d.RubricScores == nil {
		d.RubricScores = JSONMap{}
	}
	return nil
}

type BizQuizRecord struct {
	ID             int64     `gorm:"primaryKey" json:"id"`
	PaperID        int64     `gorm:"not null" json:"paper_id"`
	LessonName     string    `gorm:"size:128;not null" json:"lesson_name"`
	QuizDate       time.Time `gorm:"type:date" json:"quiz_date"`
	CampusID       *int64    `json:"campus_id"`
	ClassTypeID    *int64    `json:"class_type_id"`
	AvgScoreRate   float64   `json:"avg_score_rate"`
	ReportStatus   string    `gorm:"size:16;default:draft" json:"report_status"`
	ReportSnapshot JSONMap   `gorm:"type:json" json:"report_snapshot"`
	CreatedBy      *int64    `json:"created_by"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`

	PaperTitle    string          `gorm:"-" json:"paper_title,omitempty"`
	CampusName    string          `gorm:"-" json:"campus_name,omitempty"`
	ClassTypeName string          `gorm:"-" json:"class_type_name,omitempty"`
	Details       []BizQuizDetail `gorm:"-" json:"details,omitempty"`
}

func (BizQuizRecord) TableName() string { return "biz_quiz_record" }

func (q *BizQuizRecord) BeforeSave(tx *gorm.DB) error {
	if q.ReportSnapshot == nil {
		q.ReportSnapshot = JSONMap{}
	}
	return nil
}

type BizQuizDetail struct {
	ID              int64   `gorm:"primaryKey" json:"id"`
	RecordID        int64   `gorm:"not null" json:"record_id"`
	PaperQuestionID int64   `gorm:"not null" json:"paper_question_id"`
	QuestionID      int64   `gorm:"not null" json:"question_id"`
	ScoreRate       float64 `gorm:"not null" json:"score_rate"`
	IsLowRate       bool    `gorm:"->;column:is_low_rate" json:"is_low_rate"`
}

func (BizQuizDetail) TableName() string { return "biz_quiz_detail" }

type BizVariantRecommendation struct {
	ID                    int64     `gorm:"primaryKey" json:"id"`
	BizType               string    `gorm:"size:16;not null" json:"biz_type"`
	BizRecordID           int64     `gorm:"not null" json:"biz_record_id"`
	SourceQuestionID      int64     `gorm:"not null" json:"source_question_id"`
	NodeID                *int64    `json:"node_id"`
	RecommendedQuestionID *int64    `json:"recommended_question_id"`
	RecSource             string    `gorm:"size:20;not null" json:"rec_source"` // bank | ai_generated
	SortOrder             int       `json:"sort_order"`
	CreatedAt             time.Time `json:"created_at"`
}

func (BizVariantRecommendation) TableName() string { return "biz_variant_recommendation" }

type BizReportViewLog struct {
	ID          int64     `gorm:"primaryKey" json:"id"`
	BizType     string    `gorm:"size:16;not null" json:"biz_type"`
	BizRecordID int64     `gorm:"not null" json:"biz_record_id"`
	ViewerID    int64     `gorm:"not null" json:"viewer_id"`
	ViewerRole  string    `gorm:"size:20;not null" json:"viewer_role"`
	CampusID    *int64    `json:"campus_id"`
	ViewedAt    time.Time `json:"viewed_at"`
}

func (BizReportViewLog) TableName() string { return "biz_report_view_log" }
