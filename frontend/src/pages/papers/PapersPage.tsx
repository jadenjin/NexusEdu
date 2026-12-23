import React, { useEffect, useState } from 'react';
import {
  Alert,
  Button,
  Card,
  Drawer,
  Input,
  InputNumber,
  message,
  Modal,
  Popconfirm,
  Select,
  Space,
  Table,
  Tabs,
  Tag,
} from 'antd';
import {
  ApiOutlined,
  CloudUploadOutlined,
  CodeOutlined,
  DeleteOutlined,
  EyeOutlined,
  PlusOutlined,
} from '@ant-design/icons';
import dayjs from 'dayjs';
import { useNavigate } from 'react-router-dom';
import { api } from '../../api/client';
import { useAuthStore } from '../../stores/authStore';
import {
  QUESTION_TYPE_LABELS,
  type ExamPaper,
  type ExamQuestion,
  type PaperType,
  type PlacementRule,
} from '../../types/api';
import { PaperImportModal } from '../../components/PaperImportModal';
import { PlacementRangeBar } from '../../components/PlacementRangeBar';
import { MathRenderer } from '../../components/MathRenderer';

export const PapersPage: React.FC = () => {
  const { dictionaries } = useAuthStore();
  const navigate = useNavigate();
  const [paperTypeTab, setPaperTypeTab] = useState<PaperType>('diagnostic');
  const [papers, setPapers] = useState<ExamPaper[]>([]);
  const [loading, setLoading] = useState(false);

  // Only used on Quiz tab (随堂测验在线解析)
  const [quizImportModalOpen, setQuizImportModalOpen] = useState(false);

  // Standard JSON import modal (for local AI / MCP / SDK outputs)
  const [jsonModalOpen, setJsonModalOpen] = useState(false);
  const [jsonText, setJsonText] = useState('');
  const [importingJson, setImportingJson] = useState(false);

  const [detailPaper, setDetailPaper] = useState<ExamPaper | null>(null);
  const [editTitle, setEditTitle] = useState('');
  const [editDesc, setEditDesc] = useState('');
  const [editingRules, setEditingRules] = useState<PlacementRule[]>([]);
  const [savingRules, setSavingRules] = useState(false);

  // Manual paper creation modal
  const [createOpen, setCreateOpen] = useState(false);
  const [newTitle, setNewTitle] = useState('');
  const [newGradeId, setNewGradeId] = useState<number | undefined>();
  const [newSubjectId, setNewSubjectId] = useState<number | undefined>();
  const [newSeason, setNewSeason] = useState('');
  const [newLectureNo, setNewLectureNo] = useState('');
  const [bankQuestions, setBankQuestions] = useState<ExamQuestion[]>([]);
  const [selectedQIds, setSelectedQIds] = useState<number[]>([]);

  const loadPapers = async () => {
    setLoading(true);
    try {
      const list = await api.listPapers({ paper_type: paperTypeTab });
      setPapers(list);
    } catch (e: any) {
      message.error(e.message);
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    loadPapers();
  }, [paperTypeTab]);

  const openDetail = async (id: number) => {
    try {
      const full = await api.getPaper(id);
      setDetailPaper(full);
      setEditTitle(full.title);
      setEditDesc(full.description || '');
      setEditingRules(full.placement_rules || []);
    } catch (e: any) {
      message.error(e.message);
    }
  };

  const handleSaveRules = async () => {
    if (!detailPaper) return;
    setSavingRules(true);
    try {
      await api.updatePaper(detailPaper.id, {
        title: editTitle.trim() || detailPaper.title,
        description: editDesc,
        placement_rules: detailPaper.paper_type === 'diagnostic' ? editingRules : undefined,
      });
      message.success('试卷信息与分班规则已保存');
      openDetail(detailPaper.id);
      loadPapers();
    } catch (e: any) {
      message.error(e.message);
    } finally {
      setSavingRules(false);
    }
  };

  const handleImportJSON = async () => {
    if (!jsonText.trim()) {
      message.warning('请粘贴标准试卷 JSON');
      return;
    }
    setImportingJson(true);
    try {
      const parsed = JSON.parse(jsonText);
      if (!parsed.paper_type) {
        parsed.paper_type = paperTypeTab;
      }
      const res = await api.importPaperJSON(parsed);
      message.success(`导入成功：${res.title}（共 ${res.question_count} 题 / ${res.total_score} 分）`);
      setJsonModalOpen(false);
      setJsonText('');
      loadPapers();
    } catch (e: any) {
      message.error('JSON 导入失败：' + e.message);
    } finally {
      setImportingJson(false);
    }
  };

  const loadBankForCreate = async (g?: number, s?: number) => {
    if (!g || !s) return;
    const qs = await api.listQuestions({ grade_id: g, subject_id: s });
    setBankQuestions(qs);
  };

  const handleCreateManualPaper = async () => {
    if (!newTitle.trim() || !newGradeId || !newSubjectId || selectedQIds.length === 0) {
      message.warning('请填写试卷名称、年级科目并至少选择一道题目');
      return;
    }
    const chosen = bankQuestions.filter((q) => selectedQIds.includes(q.id));
    const total = chosen.reduce((a, b) => a + b.default_score, 0);
    const cts = dictionaries.class_types;
    const defaultRules =
      paperTypeTab === 'diagnostic' && cts.length >= 3
        ? [
            { class_type_id: cts[2].id, min_score: 0, max_score: Math.round(total * 0.42), recommendation_text: '建议一对一针对性巩固基础。' },
            { class_type_id: cts[1].id, min_score: Math.round(total * 0.42) + 1, max_score: Math.round(total * 0.7), recommendation_text: '推荐成长班系统进阶。' },
            { class_type_id: cts[0].id, min_score: Math.round(total * 0.7) + 1, max_score: total, recommendation_text: '推荐创新班思维拔高。' },
          ]
        : [];
    try {
      await api.createPaper({
        title: newTitle.trim(),
        paper_type: paperTypeTab,
        grade_id: newGradeId,
        subject_id: newSubjectId,
        season: newSeason.trim(),
        lecture_no: newLectureNo.trim(),
        questions: chosen.map((q, idx) => ({
          question_id: q.id,
          question_no: String(idx + 1),
          max_score: q.default_score,
        })),
        placement_rules: defaultRules,
      });
      message.success('试卷创建成功');
      setCreateOpen(false);
      setNewTitle('');
      setNewSeason('');
      setNewLectureNo('');
      setSelectedQIds([]);
      loadPapers();
    } catch (e: any) {
      message.error(e.message);
    }
  };

  const tabLabel =
    paperTypeTab === 'diagnostic' ? '分班测卷' : paperTypeTab === 'school_exam' ? '校内试卷' : '随堂测验卷';

  return (
    <div className="space-y-4">
      {paperTypeTab !== 'quiz' && (
        <Alert
          type="info"
          showIcon
          message={
            <div className="flex flex-wrap items-center justify-between gap-2 text-xs">
              <span>
                <b>分班测与校内试卷已停用在线直接解析</b>：面对格式多变、手拍照片或复杂排版的试卷，请使用本地 AI 客户端（WorkBuddy / Codex / Claude Code）接入本系统 <b>MCP</b> 或 <b>SDK Prompt</b> 解析为标准 JSON 后一键推送/粘贴入库。
              </span>
              <Button size="small" type="link" icon={<ApiOutlined />} onClick={() => navigate('/admin/mcp')}>
                查看 MCP 接入配置与标准 Prompt
              </Button>
            </div>
          }
        />
      )}

      <Card
        size="small"
        className="shadow-xs"
        title={
          <Tabs
            activeKey={paperTypeTab}
            onChange={(k) => setPaperTypeTab(k as PaperType)}
            className="-mb-3"
            items={[
              { key: 'diagnostic', label: '分班测卷（含分班分数段）' },
              { key: 'school_exam', label: '校内试卷（期中/期末/结课）' },
              { key: 'quiz', label: '随堂测验卷（支持在线解析）' },
            ]}
          />
        }
        extra={
          <Space wrap>
            {paperTypeTab === 'quiz' ? (
              <Button
                type="primary"
                icon={<CloudUploadOutlined />}
                onClick={() => setQuizImportModalOpen(true)}
              >
                上传随堂测验在线解析
              </Button>
            ) : (
              <Button
                type="primary"
                icon={<CodeOutlined />}
                onClick={() => setJsonModalOpen(true)}
              >
                导入标准 JSON 试卷
              </Button>
            )}
            {paperTypeTab === 'quiz' && (
              <Button icon={<CodeOutlined />} onClick={() => setJsonModalOpen(true)}>
                粘贴 JSON 导入
              </Button>
            )}
            <Button
              icon={<PlusOutlined />}
              onClick={() => {
                setCreateOpen(true);
                const g = dictionaries.grades[0]?.id;
                const s = dictionaries.subjects[0]?.id;
                setNewGradeId(g);
                setNewSubjectId(s);
                loadBankForCreate(g, s);
              }}
            >
              从题库选题组卷
            </Button>
          </Space>
        }
      >
        <Table
          rowKey="id"
          loading={loading}
          dataSource={papers}
          pagination={{ pageSize: 12 }}
          columns={[
            {
              title: '试卷名称',
              dataIndex: 'title',
              render: (v, row) => (
                <div>
                  <div className="font-medium text-slate-900 flex items-center gap-1.5 flex-wrap">
                    <span>{v}</span>
                    {row.season && <Tag color="purple" className="m-0 text-[11px]">{row.season}</Tag>}
                    {row.lecture_no && <Tag color="cyan" className="m-0 text-[11px]">{row.lecture_no}</Tag>}
                  </div>
                  <div className="text-xs text-slate-400 mt-0.5">
                    {row.grade_name} · {row.subject_name} · 创建于 {dayjs(row.created_at).format('YYYY-MM-DD')}
                  </div>
                </div>
              ),
            },
            {
              title: '题量 / 总分',
              width: 140,
              render: (_, row) => (
                <span className="tabular-nums">
                  <b>{row.question_count || 0}</b> 题 / <b>{row.total_score}</b> 分
                </span>
              ),
            },
            ...(paperTypeTab === 'diagnostic'
              ? [
                  {
                    title: '分班分数段规则',
                    render: (_: any, row: ExamPaper) =>
                      row.placement_rules?.length ? (
                        <Space size={4} wrap>
                          {row.placement_rules.map((r, i) => (
                            <Tag key={i} color={r.badge_color || '#5B33B5'} className="tabular-nums">
                              {r.class_type_name}: {r.min_score}~{r.max_score}分
                            </Tag>
                          ))}
                        </Space>
                      ) : (
                        <Tag color="warning">未预设分班线</Tag>
                      ),
                  },
                ]
              : []),
            {
              title: '操作',
              width: 210,
              render: (_, row) => (
                <Space size="small">
                  <Button size="small" icon={<EyeOutlined />} onClick={() => openDetail(row.id)}>
                    编辑 / 详情
                  </Button>
                  <Popconfirm
                    title={`确认删除试卷「${row.title}」？`}
                    onConfirm={async () => {
                      try {
                        await api.deletePaper(row.id);
                        message.success('试卷已删除');
                        loadPapers();
                      } catch (e: any) {
                        message.error(e.message);
                      }
                    }}
                  >
                    <Button size="small" danger type="link" icon={<DeleteOutlined />}>
                      删除
                    </Button>
                  </Popconfirm>
                </Space>
              ),
            },
          ]}
        />
      </Card>

      {/* Online Parser Modal: ONLY for 随堂测验 */}
      <PaperImportModal
        open={quizImportModalOpen}
        onClose={() => setQuizImportModalOpen(false)}
        onSuccess={loadPapers}
      />

      {/* Standard JSON Import Modal */}
      <Modal
        open={jsonModalOpen}
        title={`导入标准 JSON 试卷（当前默认类型：${tabLabel}）`}
        width={760}
        onCancel={() => setJsonModalOpen(false)}
        onOk={handleImportJSON}
        confirmLoading={importingJson}
        okText="验证并一键入库"
      >
        <div className="space-y-3">
          <Alert
            type="info"
            showIcon
            message={
              <div className="flex items-center justify-between text-xs">
                <span>支持粘贴本地 AI / SDK 按规范输出的标准 JSON（含分班规则、扣分点、大纲匹配、图片 Base64 等）。</span>
                <Button size="small" type="link" onClick={() => { setJsonModalOpen(false); navigate('/admin/mcp'); }}>
                  复制规范 Prompt →
                </Button>
              </div>
            }
          />
          <Input.TextArea
            rows={14}
            className="font-mono text-xs"
            placeholder={`{\n  "title": "四年级秋季数学分班测",\n  "paper_type": "${paperTypeTab}",\n  "grade_name": "四年级",\n  "subject_name": "数学",\n  "season": "秋季",\n  "questions": [\n    {\n      "question_no": "1",\n      "question_type": "short_answer",\n      "score": 10,\n      "stem_md": "...",\n      "answer_md": "...",\n      "analysis_md": "..."\n    }\n  ]\n}`}
            value={jsonText}
            onChange={(e) => setJsonText(e.target.value)}
          />
        </div>
      </Modal>

      {/* Manual Paper Builder Modal */}
      <Modal
        open={createOpen}
        title={`从题库选题创建${tabLabel}`}
        width={820}
        onCancel={() => setCreateOpen(false)}
        onOk={handleCreateManualPaper}
      >
        <div className="space-y-3">
          <div className="grid grid-cols-1 md:grid-cols-5 gap-2">
            <Input
              className="md:col-span-2"
              placeholder="输入试卷标题"
              value={newTitle}
              onChange={(e) => setNewTitle(e.target.value)}
            />
            <Select
              placeholder="选择年级"
              value={newGradeId}
              onChange={(v) => {
                setNewGradeId(v);
                loadBankForCreate(v, newSubjectId);
              }}
              options={dictionaries.grades.map((g) => ({ value: g.id, label: g.name }))}
            />
            <Select
              placeholder="选择科目"
              value={newSubjectId}
              onChange={(v) => {
                setNewSubjectId(v);
                loadBankForCreate(newGradeId, v);
              }}
              options={dictionaries.subjects.map((s) => ({ value: s.id, label: s.name }))}
            />
            <Input
              placeholder="季节（如 秋季）"
              value={newSeason}
              onChange={(e) => setNewSeason(e.target.value)}
            />
          </div>
          <Input
            placeholder="讲次/阶段（选填，如 期中测评、第8讲结课考）"
            value={newLectureNo}
            onChange={(e) => setNewLectureNo(e.target.value)}
          />
          <Table
            rowKey="id"
            size="small"
            dataSource={bankQuestions}
            pagination={{ pageSize: 6 }}
            rowSelection={{
              selectedRowKeys: selectedQIds,
              onChange: (keys) => setSelectedQIds(keys as number[]),
            }}
            columns={[
              { title: '题型', width: 100, render: (_, r) => <Tag>{QUESTION_TYPE_LABELS[r.question_type]}</Tag> },
              { title: '题干摘要', dataIndex: 'stem_md', ellipsis: true },
              { title: '分值', dataIndex: 'default_score', width: 70 },
            ]}
          />
        </div>
      </Modal>

      {/* Paper Detail & Placement Rules Editor Drawer */}
      <Drawer
        open={!!detailPaper}
        title={detailPaper ? `${detailPaper.title}（总分 ${detailPaper.total_score} 分）` : ''}
        width={860}
        onClose={() => setDetailPaper(null)}
        extra={
          <Button type="primary" loading={savingRules} onClick={handleSaveRules}>
            保存修改
          </Button>
        }
      >
        {detailPaper && (
          <div className="space-y-4">
            <Card size="small" title="试卷基本信息">
              <div className="space-y-2">
                <Input addonBefore="试卷标题" value={editTitle} onChange={(e) => setEditTitle(e.target.value)} />
                <Input.TextArea
                  rows={2}
                  placeholder="试卷说明（选填）"
                  value={editDesc}
                  onChange={(e) => setEditDesc(e.target.value)}
                />
              </div>
            </Card>
            {detailPaper.paper_type === 'diagnostic' && (
              <Card
                size="small"
                title="分班推荐分数段配置"
                extra={
                  <Space>
                    <Button
                      size="small"
                      onClick={() => {
                        const ct = dictionaries.class_types[editingRules.length % Math.max(dictionaries.class_types.length, 1)];
                        if (!ct) return;
                        setEditingRules((prev) => [
                          ...prev,
                          {
                            class_type_id: ct.id,
                            class_type_name: ct.name,
                            badge_color: ct.badge_color,
                            min_score: 0,
                            max_score: detailPaper.total_score,
                            recommendation_text: '',
                          },
                        ]);
                      }}
                    >
                      + 添加分数段
                    </Button>
                    <Button size="small" type="primary" loading={savingRules} onClick={handleSaveRules}>
                      保存规则
                    </Button>
                  </Space>
                }
              >
                <PlacementRangeBar rules={editingRules} totalScore={detailPaper.total_score} />
                <div className="mt-3 space-y-2">
                  {editingRules.map((r, idx) => (
                    <div key={idx} className="grid grid-cols-12 gap-2 items-center">
                      <Select
                        className="col-span-3"
                        value={r.class_type_id}
                        onChange={(v) => {
                          const ct = dictionaries.class_types.find((c) => c.id === v);
                          setEditingRules((prev) =>
                            prev.map((it, i) =>
                              i === idx
                                ? { ...it, class_type_id: v, class_type_name: ct?.name, badge_color: ct?.badge_color }
                                : it,
                            ),
                          );
                        }}
                        options={dictionaries.class_types.map((c) => ({ value: c.id, label: c.name }))}
                      />
                      <InputNumber
                        className="col-span-2"
                        min={0}
                        value={r.min_score}
                        onChange={(v) =>
                          setEditingRules((prev) => prev.map((it, i) => (i === idx ? { ...it, min_score: Number(v || 0) } : it)))
                        }
                      />
                      <InputNumber
                        className="col-span-2"
                        min={0}
                        value={r.max_score}
                        onChange={(v) =>
                          setEditingRules((prev) => prev.map((it, i) => (i === idx ? { ...it, max_score: Number(v || 0) } : it)))
                        }
                      />
                      <Input
                        className="col-span-5"
                        placeholder="推荐班型说明语"
                        value={r.recommendation_text}
                        onChange={(e) =>
                          setEditingRules((prev) =>
                            prev.map((it, i) => (i === idx ? { ...it, recommendation_text: e.target.value } : it)),
                          )
                        }
                      />
                    </div>
                  ))}
                </div>
              </Card>
            )}

            <Card size="small" title={`试卷题目明细（共 ${detailPaper.questions?.length || 0} 题）`}>
              <div className="space-y-3">
                {detailPaper.questions?.map((pq) => (
                  <div key={pq.id} className="p-3 rounded-lg border border-slate-200 bg-slate-50/40">
                    <div className="flex items-center justify-between mb-1.5">
                      <Space size="small">
                        <Tag color="blue">第 {pq.question_no} 题</Tag>
                        {pq.question && (
                          <Tag color="geekblue">{QUESTION_TYPE_LABELS[pq.question.question_type]}</Tag>
                        )}
                        {pq.question?.nodes?.map((n) => (
                          <Tag key={n.node_id} color={n.match_source === 'ai_fallback' ? 'purple' : 'default'}>
                            {n.node_name}
                          </Tag>
                        ))}
                      </Space>
                      <Tag className="tabular-nums font-semibold">满分 {pq.max_score} 分</Tag>
                    </div>
                    {pq.question && (
                      <>
                        <MathRenderer content={pq.question.stem_md} className="text-sm" />
                        {(pq.question.answer_md || pq.question.analysis_md) && (
                          <div className="mt-2 pt-2 border-t border-slate-200/70 text-xs text-slate-600 space-y-1">
                            {pq.question.answer_md && (
                              <div className="flex items-start gap-1">
                                <b className="text-emerald-700 shrink-0">参考答案：</b>
                                <MathRenderer content={pq.question.answer_md} inline className="text-xs text-slate-700" />
                              </div>
                            )}
                            {pq.question.analysis_md && (
                              <div>
                                <b className="text-slate-700 block mb-0.5">教研解析：</b>
                                <MathRenderer content={pq.question.analysis_md} className="text-xs text-slate-600 pl-2 border-l-2 border-slate-200" />
                              </div>
                            )}
                          </div>
                        )}
                      </>
                    )}
                  </div>
                ))}
              </div>
            </Card>
          </div>
        )}
      </Drawer>
    </div>
  );
};
