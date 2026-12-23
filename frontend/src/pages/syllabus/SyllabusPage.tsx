import React, { useEffect, useMemo, useState } from 'react';
import {
  Badge,
  Button,
  Card,
  Checkbox,
  Drawer,
  Empty,
  Form,
  Input,
  InputNumber,
  message,
  Modal,
  Popconfirm,
  Segmented,
  Select,
  Space,
  Tag,
  Tree,
  Upload,
} from 'antd';
import {
  DeleteOutlined,
  EditOutlined,
  PlusOutlined,
  RobotOutlined,
  SearchOutlined,
  UploadOutlined,
} from '@ant-design/icons';
import { useNavigate, useSearchParams } from 'react-router-dom';
import { api } from '../../api/client';
import { useAuthStore } from '../../stores/authStore';
import {
  QUESTION_TYPE_LABELS,
  type ExamQuestion,
  type QuestionType,
  type SyllabusNode,
} from '../../types/api';
import { MathMarkdownEditor } from '../../components/MathMarkdownEditor';
import { MathRenderer } from '../../components/MathRenderer';

interface SyllabusPageProps {
  mode?: 'combined' | 'syllabus' | 'questions';
}

export const SyllabusPage: React.FC<SyllabusPageProps> = ({ mode = 'combined' }) => {
  const { dictionaries } = useAuthStore();
  const navigate = useNavigate();
  const [searchParams] = useSearchParams();
  const showTree = mode !== 'questions';
  const showQuestions = mode !== 'syllabus';

  const [gradeId, setGradeId] = useState<number | undefined>();
  const [subjectId, setSubjectId] = useState<number | undefined>();
  const [classTypeId, setClassTypeId] = useState<number | undefined>();
  const [treeData, setTreeData] = useState<SyllabusNode[]>([]);
  const [selectedNode, setSelectedNode] = useState<SyllabusNode | null>(null);
  const [treeSearch, setTreeSearch] = useState('');
  const [syllabusImg, setSyllabusImg] = useState<{ id: number; image_url: string; title?: string } | null>(null);
  const [uploadingImg, setUploadingImg] = useState(false);

  const [questions, setQuestions] = useState<ExamQuestion[]>([]);
  const [loadingQ, setLoadingQ] = useState(false);
  const [qTypeFilter, setQTypeFilter] = useState<string>('');
  const [onlyAI, setOnlyAI] = useState(false);

  // Node Create/Edit Modal
  const [nodeModalOpen, setNodeModalOpen] = useState(false);
  const [editingNode, setEditingNode] = useState<SyllabusNode | null>(null);
  const [parentForNew, setParentForNew] = useState<number | null>(null);
  const [nodeForm] = Form.useForm();

  // Question Edit Drawer
  const [qDrawerOpen, setQDrawerOpen] = useState(false);
  const [editingQ, setEditingQ] = useState<ExamQuestion | null>(null);
  const [qForm] = Form.useForm();
  const [qTypeWatch, setQTypeWatch] = useState<QuestionType>('single_choice');
  const [aiClassifying, setAiClassifying] = useState(false);

  useEffect(() => {
    const initG = Number(searchParams.get('grade_id')) || dictionaries.grades[0]?.id;
    const initS = Number(searchParams.get('subject_id')) || dictionaries.subjects[0]?.id;
    const initC = Number(searchParams.get('class_type_id')) || dictionaries.class_types[0]?.id;
    if (!gradeId && initG) setGradeId(initG);
    if (!subjectId && initS) setSubjectId(initS);
    if (!classTypeId && initC) setClassTypeId(initC);
  }, [dictionaries, gradeId, subjectId, classTypeId, searchParams]);

  const loadTree = async () => {
    if (!gradeId || !subjectId || !classTypeId) return;
    try {
      const nodes = await api.getSyllabusTree({
        grade_id: gradeId,
        subject_id: subjectId,
        class_type_id: classTypeId,
      });
      setTreeData(nodes);
    } catch (e: any) {
      message.error(e.message);
    }
  };

  const loadQuestions = async () => {
    if (!gradeId || !subjectId) return;
    setLoadingQ(true);
    try {
      const list = await api.listQuestions({
        grade_id: gradeId,
        subject_id: subjectId,
        node_id: selectedNode?.id,
        question_type: qTypeFilter || undefined,
        ai_fallback: onlyAI ? 'true' : undefined,
      });
      setQuestions(list);
    } catch (e: any) {
      message.error(e.message);
    } finally {
      setLoadingQ(false);
    }
  };

  const loadSyllabusImage = async () => {
    if (!gradeId || !subjectId || !classTypeId || !showTree) return;
    try {
      const img = await api.getSyllabusImage({
        grade_id: gradeId,
        subject_id: subjectId,
        class_type_id: classTypeId,
      });
      setSyllabusImg(img || null);
    } catch {
      setSyllabusImg(null);
    }
  };

  const handleUploadSyllabusImg = async (file: File) => {
    if (!gradeId || !subjectId || !classTypeId) return false;
    if (!file.type.startsWith('image/')) {
      message.error('原始课程大纲仅支持上传图片格式（PNG / JPG / WEBP）');
      return false;
    }
    setUploadingImg(true);
    try {
      const saved = await api.uploadSyllabusImage({
        grade_id: gradeId,
        subject_id: subjectId,
        class_type_id: classTypeId,
        file,
      });
      setSyllabusImg(saved);
      message.success('原始课程大纲图片已保存，将在分班测报告中自动展示');
    } catch (e: any) {
      message.error(e.message || '上传失败');
    } finally {
      setUploadingImg(false);
    }
    return false;
  };

  useEffect(() => {
    setSelectedNode(null);
    loadTree();
    loadSyllabusImage();
  }, [gradeId, subjectId, classTypeId]);

  useEffect(() => {
    loadQuestions();
  }, [gradeId, subjectId, selectedNode, qTypeFilter, onlyAI]);

  const flatNodes = useMemo(() => {
    const out: SyllabusNode[] = [];
    const walk = (list: SyllabusNode[]) => {
      for (const n of list) {
        out.push(n);
        if (n.children?.length) walk(n.children);
      }
    };
    walk(treeData);
    return out;
  }, [treeData]);

  const antTreeData = useMemo(() => {
    const mapNode = (list: SyllabusNode[]): any[] =>
      list
        .filter((n) => !treeSearch || n.name.includes(treeSearch) || (n.children && mapNode(n.children).length > 0))
        .map((n) => {
          const lowHealth = n.question_count === 0 || n.ai_fallback_count >= 2;
          return {
            key: n.id,
            raw: n,
            title: (
              <div className="flex items-center justify-between gap-2 pr-1 group">
                <span className="truncate text-sm">{n.name}</span>
                <Space size={4}>
                  {lowHealth && <Badge status="error" title="题量不足或高频触发AI兜底" />}
                  <Tag className="m-0 text-[11px] tabular-nums">{n.question_count}题</Tag>
                </Space>
              </div>
            ),
            children: n.children ? mapNode(n.children) : [],
          };
        });
    return mapNode(treeData);
  }, [treeData, treeSearch]);

  const handleSaveNode = async (values: any) => {
    try {
      if (editingNode) {
        await api.updateSyllabusNode(editingNode.id, values);
        message.success('节点已更新');
      } else {
        await api.createSyllabusNode({
          grade_id: gradeId,
          subject_id: subjectId,
          class_type_id: classTypeId,
          parent_id: parentForNew,
          ...values,
        });
        message.success('节点已添加');
      }
      setNodeModalOpen(false);
      nodeForm.resetFields();
      loadTree();
    } catch (e: any) {
      message.error(e.message);
    }
  };

  const openQuestionDrawer = (q?: ExamQuestion) => {
    setEditingQ(q || null);
    if (q) {
      setQTypeWatch(q.question_type);
      qForm.setFieldsValue({
        question_type: q.question_type,
        display_type: q.display_type,
        stem_md: q.stem_md,
        answer_md: q.answer_md,
        analysis_md: q.analysis_md,
        default_score: q.default_score,
        difficulty: q.difficulty,
        knowledge_point: q.content_json?.knowledge_point_hint || '',
        knowledge_analysis: q.content_json?.knowledge_analysis || '',
        difficulty_label: q.content_json?.difficulty_label || (q.difficulty <= 2 ? '基础' : q.difficulty === 3 ? '进阶' : '拔高'),
        node_ids: q.nodes?.map((n) => n.node_id) || [],
        options: q.content_json?.options || [
          { key: 'A', md: '' },
          { key: 'B', md: '' },
          { key: 'C', md: '' },
          { key: 'D', md: '' },
        ],
        rubric: q.content_json?.rubric || [
          { dim: '审题立意', max_score: 8 },
          { dim: '结构层次', max_score: 7 },
          { dim: '语言表达', max_score: 10 },
          { dim: '书写卷面', max_score: 5 },
        ],
      });
    } else {
      setQTypeWatch('single_choice');
      qForm.setFieldsValue({
        question_type: 'single_choice',
        display_type: '单选题',
        stem_md: '',
        answer_md: '',
        analysis_md: '',
        default_score: 5,
        difficulty: 2,
        node_ids: selectedNode ? [selectedNode.id] : [],
        auto_classify: !selectedNode,
        options: [
          { key: 'A', md: '' },
          { key: 'B', md: '' },
          { key: 'C', md: '' },
          { key: 'D', md: '' },
        ],
        rubric: [
          { dim: '审题立意', max_score: 8 },
          { dim: '结构层次', max_score: 7 },
          { dim: '语言表达', max_score: 10 },
          { dim: '书写卷面', max_score: 5 },
        ],
      });
    }
    setQDrawerOpen(true);
  };

  const handleAIClassify = async () => {
    const stem = qForm.getFieldValue('stem_md');
    if (!stem || !gradeId || !subjectId) {
      message.warning('请先输入题干内容');
      return;
    }
    setAiClassifying(true);
    try {
      const res = await api.aiClassifyQuestion({ grade_id: gradeId, subject_id: subjectId, stem_md: stem });
      if (res.matches?.length) {
        qForm.setFieldValue('node_ids', res.matches.map((m) => m.node_id));
        message.success(`已匹配知识点：${res.matches.map((m) => m.node_name).join('、')} (${res.match_source})`);
      } else {
        message.info('当前年级科目下暂无大纲节点，请先导入大纲');
      }
    } catch (e: any) {
      message.error(e.message);
    } finally {
      setAiClassifying(false);
    }
  };

  const handleSaveQuestion = async (values: any) => {
    const content_json: Record<string, any> = { ...(editingQ?.content_json || {}) };
    if (values.question_type === 'single_choice' || values.question_type === 'multi_choice') {
      content_json.options = values.options || [];
    } else if (values.question_type === 'essay') {
      content_json.rubric = values.rubric || [];
    }
    if (values.knowledge_point !== undefined) content_json.knowledge_point_hint = values.knowledge_point || '';
    if (values.knowledge_analysis !== undefined) content_json.knowledge_analysis = values.knowledge_analysis || '';
    if (values.difficulty_label) content_json.difficulty_label = values.difficulty_label;

    const payload = {
      grade_id: gradeId,
      subject_id: subjectId,
      question_type: values.question_type,
      display_type: values.display_type || QUESTION_TYPE_LABELS[values.question_type as QuestionType],
      stem_md: values.stem_md,
      answer_md: values.answer_md || '',
      analysis_md: values.analysis_md || '',
      default_score: values.default_score || 5,
      difficulty: values.difficulty || 2,
      node_ids: values.node_ids || [],
      auto_classify: !values.node_ids?.length,
      content_json,
    };

    try {
      if (editingQ) {
        await api.updateQuestion(editingQ.id, payload);
        message.success('题目已更新');
      } else {
        await api.createQuestion(payload);
        message.success('题目已入库');
      }
      setQDrawerOpen(false);
      loadTree();
      loadQuestions();
    } catch (e: any) {
      message.error(e.message);
    }
  };

  return (
    <div className="space-y-4">
      {/* Top 3-level filter bar */}
      <Card size="small" className="shadow-xs">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <Space wrap>
            <Select
              style={{ width: 130 }}
              placeholder="选择年级"
              value={gradeId}
              onChange={setGradeId}
              options={dictionaries.grades.map((g) => ({ value: g.id, label: g.name }))}
            />
            <Select
              style={{ width: 130 }}
              placeholder="选择科目"
              value={subjectId}
              onChange={setSubjectId}
              options={dictionaries.subjects.map((s) => ({ value: s.id, label: s.name }))}
            />
            {showTree && dictionaries.class_types.length > 0 && (
              <Segmented
                value={classTypeId}
                onChange={(v) => setClassTypeId(Number(v))}
                options={dictionaries.class_types.map((ct) => ({
                  value: ct.id,
                  label: (
                    <span className="flex items-center gap-1.5">
                      <span className="w-2 h-2 rounded-full inline-block" style={{ backgroundColor: ct.badge_color }} />
                      {ct.name}
                    </span>
                  ),
                }))}
              />
            )}
            {mode === 'questions' && (
              <Select
                allowClear
                style={{ width: 220 }}
                placeholder="按大纲知识点筛选（可选）"
                value={selectedNode?.id}
                onChange={(v) => setSelectedNode(flatNodes.find((n) => n.id === v) || null)}
                options={flatNodes.map((n) => ({ value: n.id, label: n.name }))}
              />
            )}
          </Space>
          <Space>
            {showTree && (
              <Upload
                accept="image/png,image/jpeg,image/webp,image/gif"
                showUploadList={false}
                beforeUpload={handleUploadSyllabusImg}
              >
                <Button type="primary" ghost icon={<UploadOutlined />} loading={uploadingImg}>
                  {syllabusImg ? '替换原始大纲图片' : '上传原始大纲图片（仅限图片）'}
                </Button>
              </Upload>
            )}
            {showQuestions && (
              <Button type="primary" ghost icon={<RobotOutlined />} onClick={() => navigate('/admin/mcp')}>
                通过本地 AI (MCP) 导入题库
              </Button>
            )}
          </Space>
        </div>
      </Card>

      {/* Original Curriculum Syllabus Poster Image Card (Image-only upload for placement test PDF report) */}
      {showTree && (
        <Card
          size="small"
          className="shadow-xs"
          title={
            <Space>
              <span>原始课程大纲图片（仅限图片上传 · 将原图展示在分班测报告与打印版 PDF 中）</span>
              {syllabusImg ? <Tag color="green">已上传</Tag> : <Tag color="default">未上传</Tag>}
            </Space>
          }
          extra={
            <Space size="small">
              <Upload
                accept="image/png,image/jpeg,image/webp,image/gif"
                showUploadList={false}
                beforeUpload={handleUploadSyllabusImg}
              >
                <Button size="small" type="primary" icon={<UploadOutlined />} loading={uploadingImg}>
                  {syllabusImg ? '更换图片' : '选择图片上传'}
                </Button>
              </Upload>
              {syllabusImg && gradeId && subjectId && classTypeId && (
                <Popconfirm
                  title="确认删除当前班型的原始大纲图片？"
                  onConfirm={async () => {
                    await api.deleteSyllabusImage({
                      grade_id: gradeId,
                      subject_id: subjectId,
                      class_type_id: classTypeId,
                    });
                    setSyllabusImg(null);
                    message.success('已删除原始大纲图片');
                  }}
                >
                  <Button size="small" danger icon={<DeleteOutlined />}>
                    删除图片
                  </Button>
                </Popconfirm>
              )}
            </Space>
          }
        >
          {syllabusImg ? (
            <div className="flex flex-col md:flex-row items-start gap-4">
              <img
                src={syllabusImg.image_url}
                alt="原始课程大纲"
                className="max-h-[260px] rounded-lg border border-slate-200 shadow-xs object-contain bg-white"
              />
              <div className="text-xs text-slate-500 space-y-1.5 pt-1">
                <div className="font-medium text-slate-700">当前班型原始大纲图已就绪</div>
                <div>· 仅支持上传 PNG / JPG / WEBP 图片文件</div>
                <div>· 分班测报告生成及导出 PDF 时将独立分页原样展示此大纲图</div>
                <div>· 如需批量更新下方结构化大纲节点树，请在「AI 与 MCP / SDK」中心通过 MCP 导入</div>
              </div>
            </div>
          ) : (
            <div className="text-xs text-slate-400 py-2">
              当前所选年级·科目·班型尚未上传原始课程大纲图片。点击右上角「选择图片上传」（仅支持 PNG / JPG / WEBP 图片）即可配置。
            </div>
          )}
        </Card>
      )}

      {/* Main Split Workbench */}
      <div className="grid grid-cols-1 lg:grid-cols-12 gap-4">
        {/* Left: Syllabus Tree */}
        {showTree && (
        <Card
          size="small"
          className={showQuestions ? 'lg:col-span-4 shadow-xs' : 'lg:col-span-12 shadow-xs'}
          title="班型大纲知识点树"
          extra={
            <Space size="small">
              <Button
                size="small"
                type="link"
                icon={<PlusOutlined />}
                onClick={() => {
                  setEditingNode(null);
                  setParentForNew(selectedNode?.id || null);
                  nodeForm.resetFields();
                  setNodeModalOpen(true);
                }}
              >
                {selectedNode ? '加子节点' : '加顶级章'}
              </Button>
              {selectedNode && (
                <>
                  <Button
                    size="small"
                    type="text"
                    icon={<EditOutlined />}
                    onClick={() => {
                      setEditingNode(selectedNode);
                      nodeForm.setFieldsValue(selectedNode);
                      setNodeModalOpen(true);
                    }}
                  />
                  <Popconfirm
                    title="删除节点将同时删除其子节点，确认吗？"
                    onConfirm={async () => {
                      await api.deleteSyllabusNode(selectedNode.id);
                      setSelectedNode(null);
                      loadTree();
                    }}
                  >
                    <Button size="small" type="text" danger icon={<DeleteOutlined />} />
                  </Popconfirm>
                </>
              )}
            </Space>
          }
        >
          <Input
            prefix={<SearchOutlined className="text-slate-400" />}
            placeholder="搜索大纲知识点..."
            value={treeSearch}
            onChange={(e) => setTreeSearch(e.target.value)}
            allowClear
            className="mb-3"
          />
          {selectedNode && (
            <div className="mb-2 flex items-center justify-between bg-blue-50 text-blue-700 px-2.5 py-1 rounded text-xs">
              <span>当前筛选：{selectedNode.name}</span>
              <a onClick={() => setSelectedNode(null)}>查看全部</a>
            </div>
          )}
          {antTreeData.length > 0 ? (
            <Tree
              blockNode
              defaultExpandAll
              treeData={antTreeData}
              selectedKeys={selectedNode ? [selectedNode.id] : []}
              onSelect={(_, info: any) => {
                setSelectedNode(info.selected ? info.node.raw : null);
              }}
            />
          ) : (
            <Empty description="暂无大纲节点，点击右上角导入大纲或手动新增" />
          )}
        </Card>
        )}

        {/* Right: Question Bank */}
        {showQuestions && (
        <Card
          size="small"
          className={showTree ? 'lg:col-span-8 shadow-xs' : 'lg:col-span-12 shadow-xs'}
          title={
            <Space>
              <span>{selectedNode ? `节点题库：${selectedNode.name}` : '当前年级科目全部题目'}</span>
              <Tag color="blue">{questions.length} 题</Tag>
            </Space>
          }
          extra={
            <Space>
              <Select
                size="small"
                style={{ width: 130 }}
                value={qTypeFilter}
                onChange={setQTypeFilter}
                options={[
                  { value: '', label: '全部题型' },
                  ...Object.entries(QUESTION_TYPE_LABELS).map(([k, label]) => ({ value: k, label })),
                ]}
              />
              <Checkbox checked={onlyAI} onChange={(e) => setOnlyAI(e.target.checked)}>
                <span className="text-xs">仅看 AI 兜底</span>
              </Checkbox>
            </Space>
          }
          loading={loadingQ}
        >
          {questions.length === 0 ? (
            <Empty description="该条件下暂无题目，请通过本地 AI (MCP) 自动解析考点与大纲节点并导入题库" />
          ) : (
            <div className="space-y-3">
              {questions.map((q) => (
                <div
                  key={q.id}
                  className="p-3.5 rounded-lg border border-slate-200 hover:border-blue-300 transition bg-white"
                >
                  <div className="flex items-center justify-between gap-2 mb-2 flex-wrap">
                    <Space size="small" wrap>
                      <Tag color="blue">#{q.id}</Tag>
                      <Tag color="geekblue">{q.display_type || QUESTION_TYPE_LABELS[q.question_type]}</Tag>
                      {q.content_json?.knowledge_point_hint && (
                        <Tag color="purple">考点：{q.content_json.knowledge_point_hint}</Tag>
                      )}
                      {q.content_json?.difficulty_label && (
                        <Tag color="cyan">{q.content_json.difficulty_label}</Tag>
                      )}
                      <Tag className="tabular-nums">{q.default_score} 分</Tag>
                      {q.source === 'ai_generated' && <Tag className="ai-badge">✨ AI 生成变式</Tag>}
                      {q.need_review && <Tag color="red">待人工复核</Tag>}
                      {q.nodes?.map((n) => (
                        <Tag
                          key={n.node_id}
                          color={n.match_source === 'ai_fallback' ? 'purple' : 'default'}
                        >
                          {n.match_source === 'ai_fallback' ? '✨ AI归类: ' : ''}
                          {n.node_name}
                        </Tag>
                      ))}
                    </Space>
                    <Space size="small">
                      <Button size="small" type="link" onClick={() => openQuestionDrawer(q)}>
                        编辑
                      </Button>
                      <Popconfirm
                        title="确认删除该题目？"
                        onConfirm={async () => {
                          await api.deleteQuestion(q.id);
                          loadTree();
                          loadQuestions();
                        }}
                      >
                        <Button size="small" type="link" danger>
                          删除
                        </Button>
                      </Popconfirm>
                    </Space>
                  </div>
                  <MathRenderer content={q.stem_md} className="text-sm" />
                  {Array.isArray(q.content_json?.options) && q.content_json.options.length > 0 && (
                    <div className="mt-2 grid grid-cols-1 sm:grid-cols-2 gap-1.5 text-sm pl-2">
                      {q.content_json.options.map((opt: any) => (
                        <div key={opt.key} className="flex gap-1.5 text-slate-700">
                          <span className="font-semibold">{opt.key}.</span>
                          <MathRenderer content={opt.md} />
                        </div>
                      ))}
                    </div>
                  )}
                  {q.content_json?.knowledge_analysis && (
                    <div className="mt-2 px-3 py-2 rounded-lg bg-[#F6F3FD] border-l-4 border-[#5B33B5] text-xs text-slate-700">
                      <b className="text-[#4B2E9B]">考点讲解：</b>
                      <MathRenderer content={q.content_json.knowledge_analysis} inline className="text-xs text-slate-700" />
                    </div>
                  )}
                  {(q.answer_md || q.analysis_md) && (
                    <div className="mt-2 pt-2 border-t border-slate-100 text-xs text-slate-600 space-y-1.5">
                      {q.answer_md && (
                        <div className="flex items-start gap-1">
                          <span className="font-medium text-emerald-700 shrink-0">参考答案：</span>
                          <MathRenderer content={q.answer_md} inline className="text-xs text-slate-700" />
                        </div>
                      )}
                      {q.analysis_md && (
                        <div>
                          <div className="font-medium text-slate-700 mb-0.5">教研解析：</div>
                          <MathRenderer content={q.analysis_md} className="text-xs text-slate-600 pl-2 border-l-2 border-slate-200" />
                        </div>
                      )}
                    </div>
                  )}
                </div>
              ))}
            </div>
          )}
        </Card>
        )}
      </div>

      {/* Add/Edit Syllabus Node Modal */}
      <Modal
        open={nodeModalOpen}
        title={editingNode ? '编辑大纲节点' : parentForNew ? '新增子知识点' : '新增顶级章节'}
        onCancel={() => setNodeModalOpen(false)}
        onOk={() => nodeForm.submit()}
      >
        <Form form={nodeForm} layout="vertical" onFinish={handleSaveNode}>
          <Form.Item name="name" label="节点名称" rules={[{ required: true, message: '请输入名称' }]}>
            <Input placeholder="例如：一、20以内进位加法 / 凑十法" />
          </Form.Item>
          <Form.Item name="description" label="知识点说明（可选）">
            <Input.TextArea rows={2} placeholder="辅助教研与 AI 归类的关键词说明" />
          </Form.Item>
          <Form.Item name="sort_order" label="排序号" initialValue={1}>
            <InputNumber min={0} className="w-full" />
          </Form.Item>
        </Form>
      </Modal>

      {/* Multi-Type Question Edit Drawer */}
      <Drawer
        open={qDrawerOpen}
        title={editingQ ? `编辑题目 #${editingQ.id}` : '编辑题目'}
        width={760}
        onClose={() => setQDrawerOpen(false)}
        extra={
          <Button type="primary" onClick={() => qForm.submit()}>
            保存题目
          </Button>
        }
      >
        <Form form={qForm} layout="vertical" onFinish={handleSaveQuestion}>
          <div className="grid grid-cols-1 md:grid-cols-3 gap-3">
            <Form.Item name="question_type" label="标准题型内核" rules={[{ required: true }]}>
              <Select
                onChange={(v: QuestionType) => {
                  setQTypeWatch(v);
                  qForm.setFieldValue('display_type', QUESTION_TYPE_LABELS[v]);
                }}
                options={Object.entries(QUESTION_TYPE_LABELS).map(([k, label]) => ({ value: k, label }))}
              />
            </Form.Item>
            <Form.Item name="display_type" label="教研展示题型名">
              <Input placeholder="如 竖式计算 / 看图写话" />
            </Form.Item>
            <Form.Item name="default_score" label="默认分值">
              <InputNumber min={0} step={0.5} className="w-full" />
            </Form.Item>
          </div>

          <Form.Item name="stem_md" label="题干内容（支持 LaTeX 公式与 Ctrl+V 粘贴截图）" rules={[{ required: true, message: '请输入题干' }]}>
            <MathMarkdownEditor rows={5} />
          </Form.Item>

          {/* Choice Options */}
          {(qTypeWatch === 'single_choice' || qTypeWatch === 'multi_choice') && (
            <Form.List name="options">
              {(fields, { add, remove }) => (
                <Card size="small" title="选项配置（支持填公式或图片 Markdown）" className="mb-4">
                  <div className="space-y-2">
                    {fields.map((field) => (
                      <div key={field.key} className="flex gap-2 items-center">
                        <Form.Item name={[field.name, 'key']} className="mb-0 w-16">
                          <Input placeholder="A" />
                        </Form.Item>
                        <Form.Item name={[field.name, 'md']} className="mb-0 flex-1">
                          <Input placeholder="选项文本、公式或 ![图](/uploads/...)" />
                        </Form.Item>
                        <Button type="text" danger icon={<DeleteOutlined />} onClick={() => remove(field.name)} />
                      </div>
                    ))}
                    <Button size="small" type="dashed" onClick={() => add({ key: String.fromCharCode(65 + fields.length), md: '' })}>
                      + 添加选项
                    </Button>
                  </div>
                </Card>
              )}
            </Form.List>
          )}

          {/* Essay Rubric */}
          {qTypeWatch === 'essay' && (
            <Form.List name="rubric">
              {(fields, { add, remove }) => (
                <Card size="small" title="作文分维度评分细则（Rubric）" className="mb-4">
                  <div className="space-y-2">
                    {fields.map((field) => (
                      <div key={field.key} className="flex gap-2 items-center">
                        <Form.Item name={[field.name, 'dim']} className="mb-0 flex-1">
                          <Input placeholder="评分维度（如 审题立意）" />
                        </Form.Item>
                        <Form.Item name={[field.name, 'max_score']} className="mb-0 w-28">
                          <InputNumber min={1} addonAfter="分" />
                        </Form.Item>
                        <Button type="text" danger icon={<DeleteOutlined />} onClick={() => remove(field.name)} />
                      </div>
                    ))}
                    <Button size="small" type="dashed" onClick={() => add({ dim: '', max_score: 5 })}>
                      + 添加维度
                    </Button>
                  </div>
                </Card>
              )}
            </Form.List>
          )}

          <Form.Item
            label={
              <div className="flex items-center gap-3">
                <span>挂载大纲知识点（留空保存将自动触发 AI 兜底归类）</span>
                <Button size="small" icon={<RobotOutlined />} loading={aiClassifying} onClick={handleAIClassify}>
                  ✨ AI 智能匹配节点
                </Button>
              </div>
            }
            name="node_ids"
          >
            <Select
              mode="multiple"
              placeholder="选择大纲知识点节点"
              options={flatNodes.map((n) => ({ value: n.id, label: n.name }))}
            />
          </Form.Item>

          <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
            <Form.Item name="knowledge_point" label="核心考点名称（展示于错题分析标题）">
              <Input placeholder="如：整数四则混合运算 / 和倍问题" />
            </Form.Item>
            <Form.Item name="difficulty_label" label="难度层次标签" initialValue="基础">
              <Select
                options={[
                  { value: '基础', label: '基础' },
                  { value: '进阶', label: '进阶' },
                  { value: '拔高', label: '拔高' },
                ]}
              />
            </Form.Item>
          </div>
          <Form.Item name="knowledge_analysis" label="知识点解析 / 考点讲解（直接展示在诊断报告「逐题错题分析」中）">
            <Input.TextArea rows={3} placeholder="1~3句话直白点明考点与核心解题步骤，如：先算除法再算减法：96-54÷6=96-9=87..." />
          </Form.Item>
          <Form.Item name="answer_md" label="标准答案">
            <Input.TextArea rows={2} placeholder="如 A / 16 / 标准步骤答案" />
          </Form.Item>
          <Form.Item name="analysis_md" label="教研解析">
            <MathMarkdownEditor rows={3} />
          </Form.Item>
        </Form>
      </Drawer>
    </div>
  );
};
