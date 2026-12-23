import React, { useEffect, useState } from 'react';
import {
  Alert,
  Button,
  Card,
  Checkbox,
  Collapse,
  Input,
  InputNumber,
  message,
  Modal,
  Rate,
  Select,
  Space,
  Tabs,
  Tag,
  Upload,
} from 'antd';
import {
  CodeOutlined,
  DeleteOutlined,
  FilePdfOutlined,
  FileWordOutlined,
  InboxOutlined,
  RobotOutlined,
  SettingOutlined,
} from '@ant-design/icons';
import { useNavigate } from 'react-router-dom';
import { api } from '../api/client';
import { useAuthStore } from '../stores/authStore';
import {
  QUESTION_TYPE_LABELS,
  type AIConfig,
  type ParsedPaperDraft,
  type ParsedQuestionDraft,
  type QuestionType,
} from '../types/api';
import { MathRenderer } from './MathRenderer';

interface PaperImportModalProps {
  open: boolean;
  onClose: () => void;
  onSuccess: () => void;
}

export const PaperImportModal: React.FC<PaperImportModalProps> = ({ open, onClose, onSuccess }) => {
  const { role, dictionaries } = useAuthStore();
  const isAdmin = role === 'admin';
  const navigate = useNavigate();

  const [aiConfig, setAiConfig] = useState<AIConfig | null>(null);
  const [aiStatus, setAiStatus] = useState<{ ai_enabled: boolean; ready: boolean } | null>(null);
  const [parsing, setParsing] = useState(false);
  const [saving, setSaving] = useState(false);
  const [draft, setDraft] = useState<ParsedPaperDraft | null>(null);

  const [title, setTitle] = useState('');
  const [gradeId, setGradeId] = useState<number | undefined>();
  const [subjectId, setSubjectId] = useState<number | undefined>();
  const [autoClassify, setAutoClassify] = useState(true);
  const [questions, setQuestions] = useState<ParsedQuestionDraft[]>([]);
  const [rawJsonText, setRawJsonText] = useState('');

  useEffect(() => {
    if (!open) return;
    if (isAdmin) {
      api.getAIConfig().then(setAiConfig).catch(() => {});
    } else {
      api.getAIStatus().then(setAiStatus).catch(() => {});
    }
  }, [open, isAdmin]);

  const reset = () => {
    setDraft(null);
    setQuestions([]);
    setTitle('');
    setRawJsonText('');
  };

  const applyParsedDraftToForm = (res: ParsedPaperDraft, fallbackTitle?: string) => {
    setDraft(res);
    setTitle(res.title || fallbackTitle || '');
    setQuestions(res.questions || []);

    // Auto-match grade & subject hints returned by AI
    if (res.grade_hint) {
      const g = dictionaries.grades.find(
        (item) => res.grade_hint!.includes(item.name) || item.name.includes(res.grade_hint!),
      );
      if (g) setGradeId(g.id);
    }
    if (res.subject_hint) {
      const s = dictionaries.subjects.find(
        (item) => res.subject_hint!.includes(item.name) || item.name.includes(res.subject_hint!),
      );
      if (s) setSubjectId(s.id);
    }

    const prettyJSON = res.raw_ai_json
      ? (() => {
          try {
            return JSON.stringify(JSON.parse(res.raw_ai_json), null, 2);
          } catch {
            return res.raw_ai_json;
          }
        })()
      : JSON.stringify(
          {
            title: res.title,
            grade_hint: res.grade_hint,
            subject_hint: res.subject_hint,
            total_score: res.total_score,
            placement_rules: res.placement_rules || [],
            questions: res.questions,
          },
          null,
          2,
        );
    setRawJsonText(prettyJSON);
  };

  const handleUpload = async (file: File) => {
    setParsing(true);
    try {
      const res = await api.parsePaperFile(file);
      applyParsedDraftToForm(res, file.name.replace(/\.[^.]+$/, ''));
      message.success(
        `解析完成（${res.parser_used}）：共识别 ${res.questions?.length || 0} 道题，提取 ${res.assets?.length || 0} 张配图`,
      );
    } catch (e: any) {
      message.error(e.message || '试卷解析失败');
    } finally {
      setParsing(false);
    }
    return false;
  };

  const handleApplyRawJSON = () => {
    try {
      const parsed = JSON.parse(rawJsonText);
      const merged: ParsedPaperDraft = {
        ...(draft || {
          title: '',
          file_type: 'json',
          parser_used: 'manual-json',
          total_score: 0,
          questions: [],
          assets: [],
          raw_markdown: '',
          warnings: [],
        }),
        title: parsed.title || title,
        grade_hint: parsed.grade_hint,
        subject_hint: parsed.subject_hint,
        total_score: parsed.total_score || 0,
        placement_rules: parsed.placement_rules || [],
        questions: parsed.questions || [],
        raw_ai_json: rawJsonText,
      };
      applyParsedDraftToForm(merged);
      message.success('已将修改后的 JSON 应用到可视化表单');
    } catch (e: any) {
      message.error('JSON 格式有误：' + e.message);
    }
  };

  const totalScore = questions.reduce((acc, q) => acc + (Number(q.score) || 0), 0);

  const updateQuestion = (idx: number, patch: Partial<ParsedQuestionDraft>) => {
    setQuestions((prev) => prev.map((q, i) => (i === idx ? { ...q, ...patch } : q)));
  };

  const handleConfirm = async () => {
    if (!title.trim() || !gradeId || !subjectId) {
      message.warning('请填写试卷名称并选择年级、科目');
      return;
    }
    if (questions.length === 0) {
      message.warning('试卷至少包含一道题目');
      return;
    }
    setSaving(true);
    try {
      await api.confirmPaperImport({
        title: title.trim(),
        paper_type: 'quiz',
        grade_id: gradeId,
        subject_id: subjectId,
        auto_classify: autoClassify,
        questions,
        placement_rules: [],
      });
      message.success('随堂测验卷与题目已成功入库！');
      reset();
      onSuccess();
      onClose();
    } catch (e: any) {
      message.error(e.message || '保存试卷失败');
    } finally {
      setSaving(false);
    }
  };

  return (
    <Modal
      open={open}
      title="上传随堂测验卷 · 在线解析组卷"
      width={1100}
      onCancel={() => {
        reset();
        onClose();
      }}
      footer={
        draft
          ? [
              <Button key="reupload" onClick={reset}>
                重新上传文件
              </Button>,
              <Button key="cancel" onClick={onClose}>
                取消
              </Button>,
              <Button key="ok" type="primary" loading={saving} onClick={handleConfirm}>
                确认入库（共 {questions.length} 题 / {totalScore} 分）
              </Button>,
            ]
          : null
      }
    >
      {/* AI Configuration Status Banner (Config details & button visible to Admin only) */}
      <div className="mb-3">
        {isAdmin ? (
          aiConfig?.has_api_key && aiConfig?.enable_ai_parse ? (
            <Alert
              type="success"
              showIcon
              icon={<RobotOutlined />}
              message={
                <div className="flex flex-wrap items-center justify-between gap-2 text-xs">
                  <span>
                    <b>AI 试卷解析已就绪</b> · 服务商：{aiConfig.provider_name} · 文本模型：
                    <Tag color="blue" className="mx-1">{aiConfig.chat_model}</Tag>
                    视觉模型（PDF/图片）：
                    <Tag color="purple" className="mx-1">{aiConfig.vision_model || aiConfig.chat_model}</Tag>
                  </span>
                  <Button
                    size="small"
                    type="link"
                    icon={<SettingOutlined />}
                    onClick={() => {
                      onClose();
                      navigate('/admin/ai-config');
                    }}
                  >
                    修改 AI 配置
                  </Button>
                </div>
              }
            />
          ) : (
            <Alert
              type="warning"
              showIcon
              message={
                <div className="flex flex-wrap items-center justify-between gap-2 text-xs">
                  <span>
                    <b>尚未配置 AI 模型 API Key</b>：上传双栏 PDF / 教师版含红字解析试卷时，配置 AI 后可直接输出完整结构化 JSON（含分班表、考点、难度、答案与解析）。
                  </span>
                  <Button
                    size="small"
                    type="primary"
                    icon={<SettingOutlined />}
                    onClick={() => {
                      onClose();
                      navigate('/admin/ai-config');
                    }}
                  >
                    去填写 URL / API Key / Model
                  </Button>
                </div>
              }
            />
          )
        ) : aiStatus?.ready ? (
          <Alert
            type="success"
            showIcon
            icon={<RobotOutlined />}
            message={<span className="text-xs"><b>AI 智能试卷解析已就绪</b>：上传 Word / PDF / 图片试卷将自动提取题干、分班标准、考点与解析。</span>}
          />
        ) : (
          <Alert
            type="info"
            showIcon
            message={<span className="text-xs">当前使用基础规则拆题模式；如需启用 AI 智能解析，请联系管理员在后台开启。</span>}
          />
        )}
      </div>

      {!draft ? (
        <div className="py-4">
          <Upload.Dragger
            accept=".docx,.pdf,.png,.jpg,.jpeg,.webp,.md,.txt"
            showUploadList={false}
            beforeUpload={handleUpload}
            disabled={parsing}
          >
            <p className="ant-upload-drag-icon">
              <InboxOutlined />
            </p>
            <p className="ant-upload-text font-medium text-base">
              {parsing
                ? '正在调用 AI 大模型解析试卷结构、双栏题干、分班标准表、难度与解析（约需 15~60 秒）...'
                : '点击或拖拽上传 Word (.docx) / PDF (.pdf) / 试卷图片'}
            </p>
            <p className="ant-upload-hint text-slate-500">
              自动忽略密封线与页眉页脚，支持双栏跨页合并、自动提取《入学评估标准》分班分数段、难度星级、考点、答案解析与插图
            </p>
          </Upload.Dragger>
          <div className="mt-4 flex justify-center gap-6 text-xs text-slate-500 flex-wrap">
            <span><FilePdfOutlined className="text-red-500 mr-1" />PDF (.pdf)：逐页高清转图 → 多模态 AI 直接输出标准 JSON</span>
            <span><FileWordOutlined className="text-blue-600 mr-1" />Word (.docx)：提取段落/表格/原始插图 → AI 结构化 JSON</span>
          </div>
        </div>
      ) : (
        <div className="space-y-4 max-h-[68vh] overflow-y-auto pr-1">
          <Alert
            type="info"
            showIcon
            message={
              <div className="flex flex-wrap items-center gap-3 text-xs">
                <span>解析引擎：<Tag color="blue">{draft.parser_used}</Tag></span>
                <span>文件类型：<Tag>{draft.file_type.toUpperCase()}</Tag></span>
                <span>提取插图：<Tag color="purple">{draft.assets?.length || 0} 张</Tag></span>
                <span>识别题目：<b>{questions.length}</b> 道（卷面总分 <b className="tabular-nums">{totalScore}</b> 分）</span>
                {draft.grade_hint && <span>识别年级：<Tag color="cyan">{draft.grade_hint}</Tag></span>}
                {draft.subject_hint && <span>识别科目：<Tag color="cyan">{draft.subject_hint}</Tag></span>}
              </div>
            }
          />

          {draft.warnings?.map((w, i) => (
            <Alert key={i} type="warning" showIcon message={w} />
          ))}

          {/* Paper Metadata */}
          <Card size="small" title="1. 试卷基础信息">
            <div className="grid grid-cols-1 md:grid-cols-4 gap-3">
              <Input
                className="md:col-span-2"
                addonBefore="试卷名称"
                value={title}
                onChange={(e) => setTitle(e.target.value)}
              />
              <Tag color="purple" className="flex items-center justify-center m-0 text-sm h-8">
                随堂测验卷（在线解析）
              </Tag>
              <div className="flex items-center">
                <Checkbox checked={autoClassify} onChange={(e) => setAutoClassify(e.target.checked)}>
                  <span className="text-xs"><RobotOutlined className="text-indigo-500 mr-1" />按考点自动挂载大纲树</span>
                </Checkbox>
              </div>
              <Select
                placeholder="选择年级（必选）"
                value={gradeId}
                onChange={setGradeId}
                options={dictionaries.grades.map((g) => ({ value: g.id, label: g.name }))}
              />
              <Select
                placeholder="选择科目（必选）"
                value={subjectId}
                onChange={setSubjectId}
                options={dictionaries.subjects.map((s) => ({ value: s.id, label: s.name }))}
              />
            </div>
          </Card>

          {/* Visual Review + Raw AI JSON Tabs */}
          <Card size="small">
            <Tabs
              items={[
                {
                  key: 'visual',
                  label: `3. 可视化试题校对（共 ${questions.length} 题）`,
                  children: (
                    <Collapse
                      defaultActiveKey={['0', '1', '2']}
                      items={questions.map((q, idx) => ({
                        key: String(idx),
                        label: (
                          <div className="flex items-center justify-between w-full pr-2 gap-2">
                            <Space size="small" wrap>
                              <Tag color="blue">第 {q.question_no || idx + 1} 题</Tag>
                              <Tag color="geekblue">{QUESTION_TYPE_LABELS[q.question_type] || q.question_type}</Tag>
                              {q.knowledge_point && <Tag color="purple">考点：{q.knowledge_point}</Tag>}
                              <span className="text-amber-500 text-xs">{'★'.repeat(q.difficulty || 1)}</span>
                              <span className="text-slate-700 truncate max-w-[360px]">
                                {q.stem_md.replace(/\n/g, ' ').slice(0, 55)}
                              </span>
                            </Space>
                            <Space onClick={(e) => e.stopPropagation()}>
                              <Tag className="tabular-nums">{q.score} 分</Tag>
                              <Button
                                size="small"
                                danger
                                type="text"
                                icon={<DeleteOutlined />}
                                onClick={() => setQuestions((prev) => prev.filter((_, i) => i !== idx))}
                              />
                            </Space>
                          </div>
                        ),
                        children: (
                          <div className="space-y-3">
                            <div className="grid grid-cols-1 md:grid-cols-5 gap-2 items-center">
                              <Input
                                addonBefore="题号"
                                value={q.question_no}
                                onChange={(e) => updateQuestion(idx, { question_no: e.target.value })}
                              />
                              <Select
                                value={q.question_type}
                                onChange={(v: QuestionType) =>
                                  updateQuestion(idx, { question_type: v, display_type: QUESTION_TYPE_LABELS[v] })
                                }
                                options={Object.entries(QUESTION_TYPE_LABELS).map(([k, label]) => ({ value: k, label }))}
                              />
                              <Input
                                addonBefore="考点"
                                value={q.knowledge_point || ''}
                                onChange={(e) => updateQuestion(idx, { knowledge_point: e.target.value })}
                              />
                              <InputNumber
                                className="w-full"
                                min={0}
                                step={0.5}
                                addonBefore="满分"
                                value={q.score}
                                onChange={(v) => updateQuestion(idx, { score: Number(v || 0) })}
                              />
                              <div className="flex items-center gap-1.5 text-xs text-slate-500">
                                难度：
                                <Rate
                                  count={3}
                                  value={q.difficulty || 1}
                                  onChange={(v) => updateQuestion(idx, { difficulty: v })}
                                />
                              </div>
                            </div>
                            <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
                              <Input.TextArea
                                rows={4}
                                value={q.stem_md}
                                onChange={(e) => updateQuestion(idx, { stem_md: e.target.value })}
                                placeholder="题干（Markdown / LaTeX / 图片）"
                              />
                              <div className="p-3 rounded border border-slate-200 bg-slate-50/50 text-sm max-h-[180px] overflow-y-auto">
                                <MathRenderer content={q.stem_md} />
                              </div>
                            </div>
                            <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
                              <div className="space-y-1.5">
                                <Input.TextArea
                                  rows={2}
                                  placeholder="标准答案（支持 LaTeX 公式）"
                                  value={q.answer_md}
                                  onChange={(e) => updateQuestion(idx, { answer_md: e.target.value })}
                                />
                                {q.answer_md && (
                                  <div className="px-2.5 py-1.5 rounded bg-emerald-50/50 border border-emerald-100 text-xs">
                                    <span className="text-emerald-700 font-medium mr-1">答案预览：</span>
                                    <MathRenderer content={q.answer_md} inline className="text-xs" />
                                  </div>
                                )}
                              </div>
                              <div className="space-y-1.5">
                                <Input.TextArea
                                  rows={2}
                                  placeholder="教研解析（支持 LaTeX 公式）"
                                  value={q.analysis_md}
                                  onChange={(e) => updateQuestion(idx, { analysis_md: e.target.value })}
                                />
                                {q.analysis_md && (
                                  <div className="px-2.5 py-1.5 rounded bg-slate-50 border border-slate-200 text-xs max-h-[140px] overflow-y-auto">
                                    <MathRenderer content={q.analysis_md} className="text-xs" />
                                  </div>
                                )}
                              </div>
                            </div>
                          </div>
                        ),
                      }))}
                    />
                  ),
                },
                {
                  key: 'json',
                  label: (
                    <span>
                      <CodeOutlined className="mr-1" />
                      AI 返回原始 JSON（可查看/微调）
                    </span>
                  ),
                  children: (
                    <div className="space-y-2">
                      <Input.TextArea
                        rows={16}
                        className="font-mono text-xs"
                        value={rawJsonText}
                        onChange={(e) => setRawJsonText(e.target.value)}
                      />
                      <Button type="primary" ghost size="small" onClick={handleApplyRawJSON}>
                        应用 JSON 修改到上方表单
                      </Button>
                    </div>
                  ),
                },
              ]}
            />
          </Card>
        </div>
      )}
    </Modal>
  );
};
