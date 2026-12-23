package parser

// ExtractedAsset represents an image extracted from a Word or PDF exam paper.
type ExtractedAsset struct {
	ID           string `json:"id"`            // Temporary placeholder ID, e.g. "img_1"
	OriginalName string `json:"original_name"` // Original filename inside archive
	MimeType     string `json:"mime_type"`
	Width        int    `json:"width"`
	Height       int    `json:"height"`
	SHA256       string `json:"sha256"`
	Base64Data   string `json:"base64_data,omitempty"` // For HTTP microservice transport
	RawBytes     []byte `json:"-"`                     // For in-process embedded transport
}

// ChoiceOption represents an option for single/multi-choice questions.
type ChoiceOption struct {
	Key string `json:"key"`
	MD  string `json:"md"`
}

// BlankItem represents a single blank in a fill-in-the-blank question.
type BlankItem struct {
	Idx     int      `json:"idx"`
	Answers []string `json:"answers"`
	Score   float64  `json:"score"`
}

// RubricDimension represents a grading dimension for essay questions.
type RubricDimension struct {
	Dim      string  `json:"dim"`
	MaxScore float64 `json:"max_score"`
}

// ParsedPlacementRule represents a placement score band extracted directly from the exam paper header/table.
type ParsedPlacementRule struct {
	ClassTypeName      string  `json:"class_type_name"`
	MinScore           float64 `json:"min_score"`
	MaxScore           float64 `json:"max_score"`
	RecommendationText string  `json:"recommendation_text,omitempty"`
}

// ParsedQuestion is the standardized output for a single question (or composite parent).
type ParsedQuestion struct {
	SectionTitle   string           `json:"section_title"`
	QuestionNo     string           `json:"question_no"`
	QuestionType   string           `json:"question_type"` // single_choice | multi_choice | true_false | fill_blank | short_answer | essay | composite
	DisplayType    string           `json:"display_type"`
	Difficulty     int              `json:"difficulty"`      // 1 ~ 5 stars
	KnowledgePoint string           `json:"knowledge_point"` // Extracted 【考点】 hint for precise syllabus matching
	StemMD         string           `json:"stem_md"`
	AnswerMD       string           `json:"answer_md"`
	AnalysisMD     string           `json:"analysis_md"`
	Score          float64          `json:"score"`
	ContentJSON    map[string]any   `json:"content_json"`
	AssetRefs      []string         `json:"asset_refs"` // References to ExtractedAsset.ID
	Children       []ParsedQuestion `json:"children,omitempty"`
	Confidence     float64          `json:"confidence"`
}

// ParsedPaperResult is the unified JSON response returned by the paper-parser module.
type ParsedPaperResult struct {
	Title          string                `json:"title"`
	GradeHint      string                `json:"grade_hint,omitempty"`
	SubjectHint    string                `json:"subject_hint,omitempty"`
	FileType       string                `json:"file_type"` // docx | pdf | image | txt
	ParserUsed     string                `json:"parser_used"`
	TotalScore     float64               `json:"total_score"`
	PlacementRules []ParsedPlacementRule `json:"placement_rules,omitempty"`
	Questions      []ParsedQuestion      `json:"questions"`
	Assets         []ExtractedAsset      `json:"assets"`
	RawMarkdown    string                `json:"raw_markdown"`
	RawAIJSON      string                `json:"raw_ai_json,omitempty"`
	Warnings       []string              `json:"warnings"`
}

// Config configures AI LLM / Vision LLM and optional external OCR engines.
type Config struct {
	EnableAIParse bool
	ChatBaseURL   string
	ChatAPIKey    string
	ChatModel     string
	VisionBaseURL string
	VisionAPIKey  string
	VisionModel   string
	OCREndpoint   string
	OCRAPIKey     string
}
