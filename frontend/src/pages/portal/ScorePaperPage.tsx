import React, { useEffect, useMemo, useState } from 'react';
import {
  Alert,
  Button,
  Card,
  Divider,
  Input,
  message,
  Select,
  Slider,
  Space,
  Spin,
  Switch,
  Tag,
} from 'antd';
import { ThunderboltOutlined } from '@ant-design/icons';
import { useNavigate, useParams, useSearchParams } from 'react-router-dom';
import { api } from '../../api/client';
import { MathRenderer } from '../../components/MathRenderer';
import { SparkHero } from '../../components/SparkHero';
import { useAuthStore } from '../../stores/authStore';
import { QUESTION_TYPE_LABELS, type ExamPaper, type PaperType, type UserRole } from '../../types/api';

export const ScorePaperPage: React.FC = () => {
  const { paperId } = useParams();
  const [searchParams] = useSearchParams();
  const navigate = useNavigate();
  const { dictionaries, loadDictionaries, role: storeRole } = useAuthStore();

  const role = (searchParams.get('role') as UserRole) || storeRole || 'teacher';
  const kind = (searchParams.get('kind') as PaperType) || 'diagnostic';

  const [paper, setPaper] = useState<ExamPaper | null>(null);
  const [loading, setLoading] = useState(true);

  // Per-question score & essay rubric tracking
  const [scores, setScores] = useState<Record<number, number>>({});
  const [rubricScores, setRubricScores] = useState<Record<number, Record<string, number>>>({});

  // Student & submission metadata (filled right before submit, matching reference UX!)
  const [studentName, setStudentName] = useState('');
  const [campusId, setCampusId] = useState<number | undefined>();
  const [teacherName, setTeacherName] = useState('');
  const [parentName, setParentName] = useState('');
  const [parentPhone, setParentPhone] = useState('');
  const [remark, setRemark] = useState('');
  const [generateVariants, setGenerateVariants] = useState(true);
  const [submitting, setSubmitting] = useState(false);

  useEffect(() => {
    loadDictionaries().catch(() => {});
  }, [loadDictionaries]);

  useEffect(() => {
    if (!paperId) return;
    setLoading(true);
    api
      .getPaper(Number(paperId))
      .then((full) => {
        setPaper(full);
        const init: Record<number, number> = {};
        full.questions?.forEach((pq) => {
          init[pq.id] = pq.max_score;
        });
        setScores(init);
      })
      .catch((e) => message.error(e.message || '加载试卷失败'))
      .finally(() => setLoading(false));
  }, [paperId]);

  const totalScore = useMemo(() => {
    if (!paper?.questions) return 0;
    return paper.questions.reduce((acc, pq) => acc + (Number(scores[pq.id]) || 0), 0);
  }, [paper, scores]);

  const paperTotal = paper?.total_score || 0;

  const matchedRule = useMemo(() => {
    if (kind !== 'diagnostic' || !paper?.placement_rules?.length) return null;
    return paper.placement_rules.find((r) => totalScore >= r.min_score && totalScore <= r.max_score) || null;
  }, [paper, totalScore, kind]);

  const wrongQuestions = useMemo(() => {
    if (!paper?.questions) return [];
    return paper.questions.filter((pq) => (Number(scores[pq.id]) || 0) < pq.max_score);
  }, [paper, scores]);

  const buildScoreButtons = (maxScore: number): number[] => {
    const m = Math.max(0, Number(maxScore) || 0);
    const step = m <= 25 ? 1 : m <= 50 ? 2 : 5;
    const list: number[] = [];
    for (let v = 0; v <= m; v = Number((v + step).toFixed(2))) {
      list.push(v);
    }
    if (list[list.length - 1] !== m) list.push(m);
    return list;
  };

  const handleSubmit = async () => {
    if (!paper?.questions?.length) return;
    if (!studentName.trim()) {
      message.warning('请在下方填写学生姓名后再提交');
      return;
    }
    if (!campusId) {
      message.warning('请在下方选择预设所属校区');
      return;
    }
    setSubmitting(true);
    try {
      const rec = await api.createDiagnostic({
        student_name: studentName.trim(),
        teacher_name: teacherName.trim(),
        diag_kind: kind,
        campus_id: campusId,
        grade_id: paper.grade_id,
        parent_name: parentName.trim(),
        parent_phone: parentPhone.trim(),
        remark,
        paper_id: paper.id,
        generate_report: true,
        generate_variants: generateVariants,
        scores: paper.questions.map((pq) => ({
          paper_question_id: pq.id,
          question_id: pq.question_id,
          max_score: pq.max_score,
          actual_score: Number(scores[pq.id]) || 0,
          rubric_scores: rubricScores[pq.id] || {},
        })),
      });
      message.success('成绩已提交，正在打开诊断报告...');
      navigate(`/diagnostics/${rec.id}/report`);
    } catch (e: any) {
      message.error(e.message || '提交成绩失败');
    } finally {
      setSubmitting(false);
    }
  };

  if (loading || !paper) {
    return (
      <div className="min-h-screen flex items-center justify-center">
        <Spin size="large" />
      </div>
    );
  }

  return (
    <div className="min-h-screen py-8 px-4 sm:px-6">
      <div className="max-w-[1140px] mx-auto space-y-5">
        <SparkHero
          title={paper.title}
          subtitle={`${paper.grade_name || ''} · ${paper.subject_name || ''} · ${kind === 'school_exam' ? '校内试卷诊断（含排名）' : '分班测诊断'} · 满分 ${paper.total_score} 分`}
          actions={
            <>
              <button
                onClick={() => navigate(`/select/${role}/${kind}`)}
                className="px-3.5 py-1.5 rounded-lg border border-white/30 bg-white/10 hover:bg-white/20 text-white text-xs cursor-pointer transition"
              >
                ← 重新选卷
              </button>
              <button
                onClick={() => navigate('/')}
                className="px-3.5 py-1.5 rounded-lg border border-white/30 bg-white/10 hover:bg-white/20 text-white text-xs cursor-pointer transition"
              >
                ← 返回入口
              </button>
            </>
          }
        />

        <div className="grid grid-cols-1 lg:grid-cols-12 gap-5 items-start">
          {/* Left: Questions + Manual Scoring / Deduction */}
          <div className="lg:col-span-8 space-y-4">
            <Card
              size="small"
              className="spark-card"
              title={`逐题录分 / 扣分（共 ${paper.questions?.length || 0} 题）`}
              extra={
                <Space>
                  <Button
                    size="small"
                    onClick={() => {
                      const next: Record<number, number> = {};
                      paper.questions?.forEach((pq) => (next[pq.id] = pq.max_score));
                      setScores(next);
                    }}
                  >
                    全部满分
                  </Button>
                  <Button
                    size="small"
                    onClick={() => {
                      const next: Record<number, number> = {};
                      paper.questions?.forEach((pq) => (next[pq.id] = 0));
                      setScores(next);
                    }}
                  >
                    全部清零
                  </Button>
                </Space>
              }
            >
              <div className="space-y-3">
                {paper.questions?.map((pq) => {
                  const q = pq.question;
                  const qType = q?.question_type || 'short_answer';
                  const curVal = Number(scores[pq.id] ?? 0);
                  const scoreButtons = buildScoreButtons(pq.max_score);
                  const rubric: { dim: string; max_score: number }[] = q?.content_json?.rubric || [];

                  return (
                    <div
                      key={pq.id}
                      className={`p-4 rounded-xl border transition ${
                        curVal < pq.max_score ? 'border-amber-300 bg-amber-50/35' : 'border-slate-200 bg-white'
                      }`}
                    >
                      <div className="flex flex-wrap items-center justify-between gap-2 mb-2">
                        <Space size="small" wrap>
                          <Tag color="purple">第 {pq.question_no} 题</Tag>
                          <Tag>{QUESTION_TYPE_LABELS[qType]}</Tag>
                          {/* Only display mapped syllabus nodes — never invent fake labels when unmapped */}
                          {q?.nodes?.map((n) => (
                            <Tag key={n.node_id} color="geekblue">
                              {n.node_name}
                            </Tag>
                          ))}
                        </Space>
                        <span className="text-xs font-semibold tabular-nums text-[#5B33B5]">
                          当前得分：{curVal} / {pq.max_score} 分
                        </span>
                      </div>

                      {q && <MathRenderer content={q.stem_md} className="text-sm" />}

                      {/* Clickable Score Button Strip (e.g. 10分 -> 11个按钮: 0~10分) */}
                      <div className="mt-3 pt-3 border-t border-slate-100">
                        <div className="flex flex-wrap items-center gap-1.5">
                          <span className="text-xs text-slate-500 mr-1 shrink-0">点击打分：</span>
                          {scoreButtons.map((val) => {
                            const active = curVal === val;
                            let cls =
                              'bg-white text-slate-700 border-slate-200 hover:border-[#5B33B5] hover:text-[#5B33B5]';
                            if (active) {
                              if (val === pq.max_score) {
                                cls = 'bg-[#5B33B5] text-white border-[#5B33B5] shadow-xs';
                              } else if (val === 0) {
                                cls = 'bg-[#E53935] text-white border-[#E53935] shadow-xs';
                              } else {
                                cls = 'bg-[#7C3AED] text-white border-[#7C3AED] shadow-xs';
                              }
                            }
                            return (
                              <button
                                key={val}
                                type="button"
                                onClick={() => setScores((p) => ({ ...p, [pq.id]: val }))}
                                className={`min-w-[38px] h-8 px-2.5 rounded-lg border text-xs font-semibold tabular-nums cursor-pointer transition ${cls}`}
                              >
                                {val}分
                              </button>
                            );
                          })}
                        </div>
                      </div>

                      {/* Essay Rubric Sliders */}
                      {qType === 'essay' && rubric.length > 0 && (
                        <div className="mt-3 p-3 rounded-lg bg-slate-50 border border-slate-200 space-y-2">
                          <div className="text-xs font-medium text-slate-600">作文维度打分：</div>
                          <div className="grid grid-cols-1 md:grid-cols-2 gap-x-6 gap-y-2">
                            {rubric.map((r) => {
                              const val = rubricScores[pq.id]?.[r.dim] ?? r.max_score;
                              return (
                                <div key={r.dim} className="flex items-center gap-3">
                                  <span className="text-xs text-slate-600 w-20 shrink-0">{r.dim}</span>
                                  <Slider
                                    className="flex-1"
                                    min={0}
                                    max={r.max_score}
                                    step={0.5}
                                    value={val}
                                    onChange={(v) => {
                                      const nextRubric = {
                                        ...(rubricScores[pq.id] || Object.fromEntries(rubric.map((x) => [x.dim, x.max_score]))),
                                        [r.dim]: v,
                                      };
                                      setRubricScores((prev) => ({ ...prev, [pq.id]: nextRubric }));
                                      const sum = Object.values(nextRubric).reduce((a, b) => a + b, 0);
                                      setScores((prev) => ({ ...prev, [pq.id]: Math.min(sum, pq.max_score) }));
                                    }}
                                  />
                                  <span className="text-xs tabular-nums w-12 text-right">
                                    {val}/{r.max_score}
                                  </span>
                                </div>
                              );
                            })}
                          </div>
                        </div>
                      )}
                    </div>
                  );
                })}
              </div>
            </Card>

            {/* Student info filled right after scoring */}
            <Card size="small" className="spark-card" title="填写学生、教师与预设校区信息（提交前必填）">
              <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
                <Input
                  placeholder="学生姓名 *"
                  value={studentName}
                  onChange={(e) => setStudentName(e.target.value)}
                />
                <Select
                  placeholder="选择所属校区（后台预设）*"
                  value={campusId}
                  onChange={setCampusId}
                  options={dictionaries.campuses
                    .filter((c) => c.status === 1)
                    .map((c) => ({ value: c.id, label: c.name }))}
                />
                <Input
                  placeholder="录入/授课教师姓名（选填）"
                  value={teacherName}
                  onChange={(e) => setTeacherName(e.target.value)}
                />
                <Input
                  placeholder="家长称呼（选填）"
                  value={parentName}
                  onChange={(e) => setParentName(e.target.value)}
                />
                <Input
                  placeholder="联系电话（选填）"
                  value={parentPhone}
                  onChange={(e) => setParentPhone(e.target.value)}
                />
                <Input
                  placeholder="备注（选填）"
                  value={remark}
                  onChange={(e) => setRemark(e.target.value)}
                />
              </div>
            </Card>
          </div>

          {/* Right: Live Sticky Summary & Submit */}
          <Card className="lg:col-span-4 spark-card sticky top-5" title="实时得分与诊断配置">
            <div className="text-center py-4 bg-[#FAF8FF] rounded-xl border border-[#EAE6F7]">
              <div className="text-xs text-slate-500">当前汇总总分</div>
              <div className="text-4xl font-extrabold text-[#5B33B5] tabular-nums my-1">
                {totalScore} <span className="text-lg text-slate-400 font-normal">/ {paperTotal}</span>
              </div>
              <div className="text-xs text-slate-500 tabular-nums">
                得分率 {paperTotal > 0 ? ((totalScore / paperTotal) * 100).toFixed(1) : 0}%
              </div>
            </div>

            {kind === 'diagnostic' && (
              <>
                <Divider className="my-4" />
                <div className="space-y-2">
                  <div className="text-xs text-slate-500">实时匹配推荐班型</div>
                  {matchedRule ? (
                    <div
                      className="p-3.5 rounded-xl text-white"
                      style={{ backgroundColor: matchedRule.badge_color || '#5B33B5' }}
                    >
                      <div className="text-lg font-bold">{matchedRule.class_type_name}</div>
                      <div className="text-xs opacity-90 mt-0.5">
                        分数段：{matchedRule.min_score} ~ {matchedRule.max_score} 分
                      </div>
                      {matchedRule.recommendation_text && (
                        <div className="text-xs opacity-90 mt-1">{matchedRule.recommendation_text}</div>
                      )}
                    </div>
                  ) : (
                    <Alert type="warning" message="当前分数未命中试卷预设分班线" />
                  )}
                </div>
              </>
            )}

            <Divider className="my-4" />

            <div className="space-y-2">
              <div className="text-xs text-slate-500">失分题汇总（共 {wrongQuestions.length} 题）</div>
              <div className="flex flex-wrap gap-1.5">
                {wrongQuestions.length === 0 ? (
                  <Tag color="green">全卷满分</Tag>
                ) : (
                  wrongQuestions.map((wq) => (
                    <Tag key={wq.id} color="red">
                      第 {wq.question_no} 题 ({scores[wq.id]}/{wq.max_score})
                    </Tag>
                  ))
                )}
              </div>
            </div>

            <Divider className="my-4" />

            <div className="flex items-center justify-between mb-5 text-sm">
              <div>
                <div className="font-medium text-slate-800">生成错题巩固变式</div>
                <div className="text-[11px] text-slate-400">报告生成后亦支持逐题手动编辑或删除</div>
              </div>
              <Switch checked={generateVariants} onChange={setGenerateVariants} />
            </div>

            <Button
              type="primary"
              size="large"
              block
              icon={<ThunderboltOutlined />}
              loading={submitting}
              onClick={handleSubmit}
            >
              提交成绩并生成诊断报告
            </Button>
          </Card>
        </div>
      </div>
    </div>
  );
};
