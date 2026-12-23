import axios from 'axios';
import type {
  AIConfig,
  BizStudent,
  Dictionaries,
  DiagnosticRecord,
  ExamPaper,
  ExamQuestion,
  ParsedPaperDraft,
  QuizRecord,
  SyllabusNode,
  SysUser,
} from '../types/api';

export const http = axios.create({
  baseURL: '/api/v1',
  timeout: 60000,
});

http.interceptors.request.use((config) => {
  const role = localStorage.getItem('nexusedu_role') || 'admin';
  config.headers['X-Nexus-Role'] = role;
  return config;
});

http.interceptors.response.use(
  (resp) => {
    const body = resp.data;
    if (body && typeof body === 'object' && 'code' in body) {
      if (body.code === 0) return body.data;
      return Promise.reject(new Error(body.message || '请求失败'));
    }
    return body;
  },
  (err) => {
    const msg = err.response?.data?.message || err.message || '网络异常';
    return Promise.reject(new Error(msg));
  },
);

export const api = {
  // Auth & Dictionaries
  login: (username: string, password: string) =>
    http.post<any, { token: string; user: SysUser }>('/auth/login', { username, password }),
  me: () => http.get<any, SysUser>('/auth/me'),
  dictionaries: () => http.get<any, Dictionaries>('/dictionaries'),

  // Admin settings (full CRUD)
  createCampus: (payload: { name: string; code?: string; address?: string }) =>
    http.post('/campuses', payload),
  updateCampus: (id: number, payload: { name?: string; code?: string; address?: string; status?: number }) =>
    http.put(`/campuses/${id}`, payload),
  deleteCampus: (id: number) => http.delete(`/campuses/${id}`),

  createGrade: (payload: { name: string; sort_order?: number }) => http.post('/grades', payload),
  updateGrade: (id: number, payload: { name?: string; sort_order?: number }) => http.put(`/grades/${id}`, payload),
  deleteGrade: (id: number) => http.delete(`/grades/${id}`),

  createSubject: (payload: { name: string; sort_order?: number }) => http.post('/subjects', payload),
  updateSubject: (id: number, payload: { name?: string; sort_order?: number }) => http.put(`/subjects/${id}`, payload),
  deleteSubject: (id: number) => http.delete(`/subjects/${id}`),

  createClassType: (payload: { name: string; code?: string; badge_color?: string; description?: string; sort_order?: number }) =>
    http.post('/class-types', payload),
  updateClassType: (id: number, payload: { name?: string; code?: string; badge_color?: string; description?: string; sort_order?: number }) =>
    http.put(`/class-types/${id}`, payload),
  deleteClassType: (id: number) => http.delete(`/class-types/${id}`),

  listUsers: () => http.get<any, SysUser[]>('/users'),
  createUser: (payload: any) => http.post('/users', payload),
  updateUser: (id: number, payload: any) => http.put(`/users/${id}`, payload),
  deleteUser: (id: number) => http.delete(`/users/${id}`),

  // AI Model Settings (full config is Admin-only; status is safe for Admin + Teacher)
  getAIStatus: () => http.get<any, { ai_enabled: boolean; ready: boolean }>('/ai/status'),
  getAIConfig: () => http.get<any, AIConfig>('/settings/ai'),
  updateAIConfig: (payload: {
    provider_name: string;
    base_url: string;
    api_key?: string;
    chat_model: string;
    vision_model?: string;
    ocr_endpoint?: string;
    ocr_api_key?: string;
    enable_ai_parse: boolean;
  }) => http.put('/settings/ai', payload),
  testAIConfig: (payload: { base_url?: string; api_key?: string; chat_model?: string }) =>
    http.post<any, { ok: boolean; reply: string; latency_ms: number }>('/settings/ai/test', payload, {
      timeout: 45000,
    }),

  // Media upload
  uploadImage: (file: File) => {
    const fd = new FormData();
    fd.append('file', file);
    return http.post<any, { id: number; url: string; width: number; height: number }>('/media/upload', fd, {
      headers: { 'Content-Type': 'multipart/form-data' },
    });
  },

  // Module 1: Syllabus & Question Bank
  getSyllabusTree: (params: { grade_id?: number; subject_id?: number; class_type_id?: number }) =>
    http.get<any, SyllabusNode[]>('/syllabus/tree', { params }),
  getSyllabusImage: (params: { grade_id: number; subject_id: number; class_type_id: number }) =>
    http.get<any, { id: number; image_url: string; title?: string } | null>('/syllabus/image', { params }),
  uploadSyllabusImage: (payload: { grade_id: number; subject_id: number; class_type_id: number; file: File; title?: string }) => {
    const fd = new FormData();
    fd.append('grade_id', String(payload.grade_id));
    fd.append('subject_id', String(payload.subject_id));
    fd.append('class_type_id', String(payload.class_type_id));
    if (payload.title) fd.append('title', payload.title);
    fd.append('file', payload.file);
    return http.post<any, { id: number; image_url: string; title?: string }>('/syllabus/image', fd, {
      headers: { 'Content-Type': 'multipart/form-data' },
    });
  },
  deleteSyllabusImage: (params: { grade_id: number; subject_id: number; class_type_id: number }) =>
    http.delete('/syllabus/image', { params }),
  createSyllabusNode: (payload: any) => http.post<any, SyllabusNode>('/syllabus/nodes', payload),
  updateSyllabusNode: (id: number, payload: any) => http.put(`/syllabus/nodes/${id}`, payload),
  deleteSyllabusNode: (id: number) => http.delete(`/syllabus/nodes/${id}`),
  previewSyllabusImport: (file?: File, text?: string) => {
    const fd = new FormData();
    if (file) fd.append('file', file);
    if (text) fd.append('text', text);
    return http.post<any, { nodes: any[] }>('/syllabus/import/preview', fd);
  },
  confirmSyllabusImport: (payload: any) => http.post('/syllabus/import/confirm', payload),

  listQuestions: (params: Record<string, any>) => http.get<any, ExamQuestion[]>('/questions', { params }),
  createQuestion: (payload: any) => http.post<any, ExamQuestion>('/questions', payload),
  updateQuestion: (id: number, payload: any) => http.put(`/questions/${id}`, payload),
  deleteQuestion: (id: number) => http.delete(`/questions/${id}`),
  aiClassifyQuestion: (payload: { grade_id: number; subject_id: number; stem_md: string }) =>
    http.post<any, { match_source: string; matches: { node_id: number; node_name: string; confidence: number; reason: string }[] }>(
      '/questions/ai-classify',
      payload,
    ),

  // SDK / MCP Structured Spec & Import (Paper / Syllabus / Question Bank)
  getSDKPaperSpec: (params?: { grade?: string; subject?: string; grade_id?: number; subject_id?: number }) =>
    http.get<any, any>('/sdk/paper-spec', { params }),
  importPaperJSON: (payload: any) => http.post<any, ExamPaper>('/sdk/papers/import', payload),
  getSDKSyllabusSpec: () => http.get<any, any>('/sdk/syllabus-spec'),
  importSyllabusJSON: (payload: any) => http.post<any, any>('/sdk/syllabus/import', payload),
  getSDKQuestionBankSpec: (params?: { grade?: string; subject?: string; grade_id?: number; subject_id?: number }) =>
    http.get<any, any>('/sdk/question-bank-spec', { params }),
  importQuestionBankJSON: (payload: any) => http.post<any, any>('/sdk/questions/import', payload),

  // Module 2: Exam Papers (Online parser kept only for Quiz)
  parsePaperFile: (file: File) => {
    const fd = new FormData();
    fd.append('file', file);
    return http.post<any, ParsedPaperDraft>('/papers/parse', fd, {
      headers: { 'Content-Type': 'multipart/form-data' },
      timeout: 210000,
    });
  },
  confirmPaperImport: (payload: any) => http.post<any, ExamPaper>('/papers/import-confirm', payload),
  listPapers: (params?: Record<string, any>) => http.get<any, ExamPaper[]>('/papers', { params }),
  getPaper: (id: number) => http.get<any, ExamPaper>(`/papers/${id}`),
  createPaper: (payload: any) => http.post<any, ExamPaper>('/papers', payload),
  updatePaper: (id: number, payload: any) => http.put(`/papers/${id}`, payload),
  deletePaper: (id: number) => http.delete(`/papers/${id}`),

  // Module 3: Students & Diagnostics
  listStudents: (params?: Record<string, any>) => http.get<any, BizStudent[]>('/students', { params }),
  createStudent: (payload: any) => http.post<any, BizStudent>('/students', payload),
  updateStudent: (id: number, payload: any) => http.put(`/students/${id}`, payload),
  deleteStudent: (id: number) => http.delete(`/students/${id}`),
  listDiagnostics: (params?: Record<string, any>) => http.get<any, DiagnosticRecord[]>('/diagnostics', { params }),
  createDiagnostic: (payload: any) => http.post<any, DiagnosticRecord>('/diagnostics', payload),
  deleteDiagnostic: (id: number) => http.delete(`/diagnostics/${id}`),
  getDiagnosticReport: (id: number) => http.get<any, DiagnosticRecord>(`/diagnostics/${id}/report`),
  regenerateDiagnosticReport: (id: number) => http.post(`/diagnostics/${id}/generate-report`),
  updateDiagnosticVariants: (id: number, variant_questions: any[]) =>
    http.patch(`/diagnostics/${id}/variants`, { variant_questions }),
  updateConsultantNote: (id: number, consultant_note: string) =>
    http.patch(`/diagnostics/${id}/consultant-note`, { consultant_note }),

  // Module 4: Classroom Quiz
  listQuizzes: (params?: Record<string, any>) => http.get<any, QuizRecord[]>('/quizzes', { params }),
  createQuiz: (payload: any) => http.post<any, QuizRecord>('/quizzes', payload),
  deleteQuiz: (id: number) => http.delete(`/quizzes/${id}`),
  getQuizReport: (id: number) => http.get<any, QuizRecord>(`/quizzes/${id}/report`),
  regenerateQuizReport: (id: number) => http.post(`/quizzes/${id}/regenerate-report`),

  // Module 5: Admin Analytics Dashboard
  getDashboard: (params?: Record<string, any>) => http.get<any, any>('/analytics/dashboard', { params }),
  compareNodeCampuses: (nodeId: number) =>
    http.get<any, { campus_id: number; campus_name: string; avg_score_rate: number; sample_count: number }[]>(
      `/analytics/nodes/${nodeId}/campus-compare`,
    ),
};
