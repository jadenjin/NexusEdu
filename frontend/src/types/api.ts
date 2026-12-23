export type UserRole = 'admin' | 'teacher' | 'consultant';

export type QuestionType =
  | 'single_choice'
  | 'multi_choice'
  | 'true_false'
  | 'fill_blank'
  | 'short_answer'
  | 'essay'
  | 'composite';

export const QUESTION_TYPE_LABELS: Record<QuestionType, string> = {
  single_choice: '单选题',
  multi_choice: '多选题',
  true_false: '判断题',
  fill_blank: '填空题',
  short_answer: '解答/问答题',
  essay: '作文/写作题',
  composite: '复合/阅读大题',
};

export interface SysUser {
  id: number;
  username: string;
  real_name: string;
  role: UserRole;
  phone: string;
  default_campus_id?: number | null;
  status: number;
  last_login_at?: string;
  created_at: string;
}

export interface SysCampus {
  id: number;
  name: string;
  code: string;
  address: string;
  status: number;
}

export interface EduGrade {
  id: number;
  name: string;
  sort_order: number;
}

export interface EduSubject {
  id: number;
  name: string;
  sort_order: number;
}

export interface EduClassType {
  id: number;
  name: string;
  code: string;
  badge_color: string;
  description: string;
  sort_order: number;
}

export interface Dictionaries {
  campuses: SysCampus[];
  grades: EduGrade[];
  subjects: EduSubject[];
  class_types: EduClassType[];
}

export interface SyllabusNode {
  id: number;
  grade_id: number;
  subject_id: number;
  class_type_id: number;
  parent_id?: number | null;
  path: string;
  level: number;
  name: string;
  description: string;
  sort_order: number;
  question_count: number;
  ai_fallback_count: number;
  children?: SyllabusNode[];
}

export interface QuestionNodeBinding {
  node_id: number;
  node_name: string;
  class_type_id: number;
  match_source: 'manual' | 'auto_rule' | 'ai_fallback';
  confidence?: number;
  is_verified: boolean;
}

export interface ExamQuestion {
  id: number;
  grade_id: number;
  subject_id: number;
  parent_id?: number | null;
  question_type: QuestionType;
  display_type: string;
  stem_md: string;
  answer_md: string;
  analysis_md: string;
  content_json: Record<string, any>;
  asset_ids?: number[];
  default_score: number;
  difficulty: number;
  source: 'manual' | 'docx_import' | 'ai_generated';
  need_review: boolean;
  children?: ExamQuestion[];
  nodes?: QuestionNodeBinding[];
}

export interface PlacementRule {
  id?: number;
  paper_id?: number;
  class_type_id: number;
  class_type_name?: string;
  badge_color?: string;
  min_score: number;
  max_score: number;
  recommendation_text: string;
}

export interface PaperQuestion {
  id: number;
  paper_id: number;
  question_id: number;
  section_title: string;
  question_no: string;
  max_score: number;
  sort_order: number;
  question?: ExamQuestion;
}

export type PaperType = 'diagnostic' | 'school_exam' | 'quiz';

export interface ExamPaper {
  id: number;
  title: string;
  paper_type: PaperType;
  grade_id: number;
  subject_id: number;
  grade_name?: string;
  subject_name?: string;
  total_score: number;
  season?: string;
  lecture_no?: string;
  description: string;
  status: string;
  question_count?: number;
  questions?: PaperQuestion[];
  placement_rules?: PlacementRule[];
  created_at: string;
}

export interface AIConfig {
  provider_name: string;
  base_url: string;
  has_api_key: boolean;
  api_key_masked: string;
  chat_model: string;
  vision_model: string;
  ocr_endpoint: string;
  has_ocr_api_key: boolean;
  enable_ai_parse: boolean;
  pdftoppm_available: boolean;
}

export interface ParsedPlacementRule {
  class_type_name: string;
  min_score: number;
  max_score: number;
  recommendation_text?: string;
}

export interface ParsedQuestionDraft {
  section_title: string;
  question_no: string;
  question_type: QuestionType;
  display_type: string;
  difficulty?: number;
  knowledge_point?: string;
  stem_md: string;
  answer_md: string;
  analysis_md: string;
  score: number;
  content_json: Record<string, any>;
  asset_refs?: string[];
  children?: ParsedQuestionDraft[];
  confidence?: number;
}

export interface ParsedPaperDraft {
  title: string;
  grade_hint?: string;
  subject_hint?: string;
  file_type: string;
  parser_used: string;
  total_score: number;
  placement_rules?: ParsedPlacementRule[];
  questions: ParsedQuestionDraft[];
  assets: { temp_id: string; asset_id: number; url: string; width: number; height: number }[];
  raw_markdown: string;
  raw_ai_json?: string;
  warnings: string[];
}

export interface BizStudent {
  id: number;
  name: string;
  campus_id: number;
  campus_name?: string;
  grade_id?: number | null;
  grade_name?: string;
  parent_name: string;
  parent_phone: string;
  remark: string;
  created_at: string;
}

export interface DiagnosticRecord {
  id: number;
  student_id: number;
  campus_id: number;
  paper_id: number;
  total_score: number;
  paper_total_score: number;
  recommended_class_type_id?: number | null;
  recommended_class_type?: string;
  recommended_badge_color?: string;
  report_status: string;
  report_snapshot: Record<string, any>;
  consultant_note: string;
  teacher_name?: string;
  diag_kind?: string;
  generate_variants?: boolean;
  student_name?: string;
  campus_name?: string;
  paper_title?: string;
  created_at: string;
}

export interface QuizRecord {
  id: number;
  paper_id: number;
  lesson_name: string;
  quiz_date: string;
  campus_id?: number | null;
  class_type_id?: number | null;
  avg_score_rate: number;
  report_status: string;
  report_snapshot: Record<string, any>;
  paper_title?: string;
  campus_name?: string;
  class_type_name?: string;
  created_at: string;
}
