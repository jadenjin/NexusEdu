import React, { useEffect, useMemo, useState } from 'react';
import { Button, Card, Input, message, Modal, Popconfirm, Space, Switch, Tag } from 'antd';
import {
  ArrowLeftOutlined,
  CopyOutlined,
  DeleteOutlined,
  EditOutlined,
  PictureOutlined,
  PrinterOutlined,
  ReloadOutlined,
  SaveOutlined,
} from '@ant-design/icons';
import dayjs from 'dayjs';
import { useNavigate, useParams } from 'react-router-dom';
import { api } from '../../api/client';
import { useAuthStore } from '../../stores/authStore';
import type { DiagnosticRecord } from '../../types/api';
import { MathRenderer } from '../../components/MathRenderer';
import { MathMarkdownEditor } from '../../components/MathMarkdownEditor';
import mascotImg from '../../assets/mascot-384.webp';

const CoverMascot: React.FC = () => (
  <img src={mascotImg} alt="星火诊断系统" className="w-[156px] h-[156px] object-contain" />
);

export const DiagnosticReportPage: React.FC = () => {
  const { id } = useParams();
  const navigate = useNavigate();
  const { role } = useAuthStore();

  const [record, setRecord] = useState<DiagnosticRecord | null>(null);
  const [loading, setLoading] = useState(true);
  const [showStems, setShowStems] = useState(false);
  const [showVariantAnswers, setShowVariantAnswers] = useState(false);
  const [note, setNote] = useState('');
  const [savingNote, setSavingNote] = useState(false);
  const [regenerating, setRegenerating] = useState(false);

  // Manual variant question editor modal
  const [editingVariantIdx, setEditingVariantIdx] = useState<number | null>(null);
  const [editStem, setEditStem] = useState('');
  const [editAnswer, setEditAnswer] = useState('');
  const [editAnalysis, setEditAnalysis] = useState('');
  const [savingVariant, setSavingVariant] = useState(false);

  const load = async () => {
    if (!id) return;
    setLoading(true);
    try {
      const res = await api.getDiagnosticReport(Number(id));
      setRecord(res);
      setNote(res.consultant_note || '');
    } catch (e: any) {
      message.error(e.message);
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    load();
  }, [id]);

  const snap = record?.report_snapshot || {};
  const isSchoolExam = snap.diag_kind === 'school_exam';
  const wrongQuestions: any[] = snap.wrong_questions || [];
  const variantQuestions: any[] = snap.variant_questions || [];
  const wrongQuestionSyllabus: { question_no: string; knowledge_point: string; lessons: string[] }[] =
    snap.wrong_question_syllabus || [];
  const recommendedSyllabus: { module: string; lessons: string[] }[] =
    snap.recommended_syllabus || [];
  const originalSyllabusImage: {
    image_url: string;
    class_type_name: string;
    grade_name: string;
    subject_name: string;
    title?: string;
  } | null = snap.original_syllabus_image || null;

  // Group variant questions by knowledge point (matching PDF Page 6+)
  const groupedVariants = useMemo(() => {
    const map = new Map<string, { vq: any; flatIdx: number }[]>();
    variantQuestions.forEach((vq, idx) => {
      const group = vq.knowledge_point || vq.node_name || `第 ${vq.source_question_no || idx + 1} 题变式`;
      if (!map.has(group)) map.set(group, []);
      map.get(group)!.push({ vq, flatIdx: idx });
    });
    return Array.from(map.entries());
  }, [variantQuestions]);

  const openVariantEditor = (idx: number) => {
    const vq = variantQuestions[idx];
    if (!vq) return;
    setEditingVariantIdx(idx);
    setEditStem(vq.stem_md || '');
    setEditAnswer(vq.answer_md || '');
    setEditAnalysis(vq.analysis_md || '');
  };

  const handleSaveVariantEdit = async () => {
    if (!record || editingVariantIdx === null) return;
    setSavingVariant(true);
    try {
      const nextList = variantQuestions.map((item, idx) =>
        idx === editingVariantIdx
          ? { ...item, stem_md: editStem, answer_md: editAnswer, analysis_md: editAnalysis, edited_manually: true }
          : item,
      );
      await api.updateDiagnosticVariants(record.id, nextList);
      setRecord((prev) =>
        prev ? { ...prev, report_snapshot: { ...prev.report_snapshot, variant_questions: nextList } } : prev,
      );
      setEditingVariantIdx(null);
      message.success('变式题已更新保存');
    } catch (e: any) {
      message.error(e.message || '保存失败');
    } finally {
      setSavingVariant(false);
    }
  };

  const handleDeleteVariant = async (idx: number) => {
    if (!record) return;
    const nextList = variantQuestions.filter((_, i) => i !== idx);
    try {
      await api.updateDiagnosticVariants(record.id, nextList);
      setRecord((prev) =>
        prev ? { ...prev, report_snapshot: { ...prev.report_snapshot, variant_questions: nextList } } : prev,
      );
      message.success('已移除该道变式题');
    } catch (e: any) {
      message.error(e.message);
    }
  };

  const handleCopySummary = () => {
    const rankStr = snap.total_participants
      ? `总分排名：第 ${snap.total_rank} 名 / 共 ${snap.total_participants} 人（超越 ${snap.beat_percent}% 学员）\n`
      : '';
    const classStr =
      !isSchoolExam && (snap.recommended_class || record?.recommended_class_type)
        ? `建议班型：建议${snap.recommended_class || record?.recommended_class_type}\n`
        : '';
    const text = `【星火诊断系统 · ${isSchoolExam ? '校内试卷诊断' : '分班诊断'}摘要】\n学员：${snap.student_name || record?.student_name}（${snap.campus_name || record?.campus_name}）\n试卷：${snap.paper_title || record?.paper_title}\n实测得分：${record?.total_score} / ${record?.paper_total_score}（${snap.accuracy_rate ?? 0}%）· 错题 ${wrongQuestions.length} 道\n${classStr}${rankStr}${snap.recommendation_text || snap.overall_diagnosis || ''}`;
    navigator.clipboard?.writeText(text);
    message.success('家长沟通摘要已复制到剪贴板');
  };

  const handleSaveNote = async () => {
    if (!record) return;
    setSavingNote(true);
    try {
      await api.updateConsultantNote(record.id, note);
      message.success('备注已保存');
    } catch (e: any) {
      message.error(e.message);
    } finally {
      setSavingNote(false);
    }
  };

  const handleRegenerate = async () => {
    if (!record) return;
    setRegenerating(true);
    try {
      await api.regenerateDiagnosticReport(record.id);
      message.success('诊断报告已重新生成（含最新原始大纲图片与考点讲解）');
      load();
    } catch (e: any) {
      message.error(e.message);
    } finally {
      setRegenerating(false);
    }
  };

  if (loading || !record) {
    return (
      <div className="p-8 max-w-[920px] mx-auto">
        <Card loading />
      </div>
    );
  }

  const recClassLabel = snap.recommended_class || record.recommended_class_type || '待评估';
  const generatedDate = dayjs(record.created_at).format('YYYY/MM/DD');

  return (
    <div className="report-page-wrapper min-h-screen py-6 px-4 space-y-4">
      {/* Screen-only Action Toolbar */}
      <div className="no-print max-w-[920px] mx-auto flex flex-wrap items-center justify-between gap-2 bg-white p-3.5 rounded-xl border border-[#EAE6F7] shadow-xs">
        <Space>
          <Button icon={<ArrowLeftOutlined />} onClick={() => navigate(`/hub/${role}`)}>
            返回工作台
          </Button>
          <Button onClick={() => navigate('/diagnostics')}>历史记录</Button>
        </Space>
        <Space wrap>
          <span className="text-xs text-slate-600 flex items-center gap-1.5">
            显示错题原题
            <Switch size="small" checked={showStems} onChange={setShowStems} />
          </span>
          <span className="text-xs text-slate-600 flex items-center gap-1.5">
            显示变式答案
            <Switch size="small" checked={showVariantAnswers} onChange={setShowVariantAnswers} />
          </span>
          <Button icon={<CopyOutlined />} onClick={handleCopySummary}>
            复制话术
          </Button>
          <Button icon={<ReloadOutlined />} loading={regenerating} onClick={handleRegenerate}>
            重新生成
          </Button>
          <Button type="primary" icon={<PrinterOutlined />} onClick={() => window.print()}>
            打印 / 导出 PDF（含封面）
          </Button>
        </Space>
      </div>

      {/* A4 Printable Showcase Report */}
      <div className="report-container max-w-[920px] mx-auto bg-white rounded-2xl shadow-md border border-[#EAE6F7] overflow-hidden">
        {/* ==================== PAGE 1: A4 专属打印封面（参考 PDF 第1页） ==================== */}
        <div className="report-cover-page p-10 sm:p-12 flex flex-col justify-between">
          {/* Decorative soft orbs */}
          <div
            className="pointer-events-none absolute -top-24 -right-20 w-[340px] h-[340px] rounded-full"
            style={{ background: 'radial-gradient(circle, rgba(139,92,246,0.16) 0%, rgba(139,92,246,0) 70%)' }}
          />
          <div
            className="pointer-events-none absolute -bottom-24 -left-24 w-[280px] h-[280px] rounded-full"
            style={{ background: 'radial-gradient(circle, rgba(251,191,36,0.16) 0%, rgba(251,191,36,0) 70%)' }}
          />

          {/* Top Row: Brand & Right Mark */}
          <div className="relative z-10 flex items-start justify-between">
            <div className="text-base font-bold tracking-[0.28em] text-[#4B2E9B]">星火诊断</div>
            <div className="flex items-center gap-2.5 text-right">
              <div>
                <div className="text-lg font-extrabold tracking-wide text-[#4B2E9B] leading-none">XSPARK</div>
                <div className="text-xs font-medium text-[#6B5B95] tracking-wider mt-0.5">Education</div>
              </div>
              <img src={mascotImg} alt="星火诊断" className="w-10 h-10 object-contain" />
            </div>
          </div>

          {/* Main Cover Grid (stays 2-column side-by-side on A4 print so cover fits strictly on 1 page) */}
          <div className="cover-main-grid relative z-10 grid grid-cols-1 md:grid-cols-12 gap-6 items-start my-6">
            {/* Left Title & Student Info */}
            <div className="md:col-span-7 space-y-5">
              <div>
                <h1 className="text-4xl font-extrabold text-[#2B1B54] leading-tight m-0 tracking-tight">
                  学生学业
                  <br />
                  诊断报告
                </h1>
                <div className="w-24 h-1.5 rounded-full bg-[#F5B82E] mt-4" />
                <p className="text-sm text-slate-600 mt-3 mb-0">
                  从错题出发 · 定位薄弱知识点 · 规划后续学习
                </p>
              </div>

              <div className="grid grid-cols-2 gap-x-6 gap-y-4 pt-2">
                <div>
                  <div className="text-xs text-slate-400">学生姓名</div>
                  <div className="text-base font-bold text-slate-900 mt-1">
                    {snap.student_name || record.student_name || '—'}
                  </div>
                </div>
                <div>
                  <div className="text-xs text-slate-400">年级</div>
                  <div className="text-base font-bold text-slate-900 mt-1">{snap.grade_name || '—'}</div>
                </div>
                <div>
                  <div className="text-xs text-slate-400">诊断教师</div>
                  <div className="text-base font-bold text-slate-900 mt-1">{snap.teacher_name || '—'}</div>
                </div>
                <div>
                  <div className="text-xs text-slate-400">所属校区</div>
                  <div className="text-base font-bold text-slate-900 mt-1">
                    {snap.campus_name || record.campus_name || '—'}
                  </div>
                </div>
                <div>
                  <div className="text-xs text-slate-400">诊断类型 / 学科</div>
                  <div className="text-base font-bold text-slate-900 mt-1">
                    {isSchoolExam ? '校内试卷诊断' : '分班测诊断'}
                    {snap.subject_name ? ` · ${snap.subject_name}` : ''}
                  </div>
                </div>
                <div>
                  <div className="text-xs text-slate-400">实测得分</div>
                  <div className="text-base font-bold text-[#4B2E9B] mt-1 tabular-nums">
                    {record.total_score} / {record.paper_total_score}（{snap.accuracy_rate ?? 0}%）
                  </div>
                </div>
                <div className="col-span-2">
                  <div className="text-xs text-slate-400">诊断试卷</div>
                  <div className="text-base font-bold text-slate-900 mt-1">
                    {snap.paper_title || record.paper_title}
                  </div>
                </div>
              </div>
            </div>

            {/* Right 3 Feature Cards + Mascot */}
            <div className="md:col-span-5 flex flex-col justify-between space-y-4">
              <div className="space-y-3.5">
                {[
                  { title: '1、错题分析', desc: '逐题记录失分并匹配对应知识点' },
                  { title: '2、考点讲解', desc: '围绕题目知识点提供对应解释' },
                  isSchoolExam
                    ? { title: '3、变式巩固', desc: '针对薄弱考点定制同源巩固练习' }
                    : { title: '3、学情评估', desc: '匹配课程大纲与后续复习重点' },
                ].map((c, idx) => (
                  <div
                    key={idx}
                    className="bg-white/95 rounded-2xl border border-[#ECE6FB] px-5 py-4 shadow-[0_6px_20px_rgba(91,51,181,0.06)]"
                  >
                    <div className="text-sm font-bold text-[#3B2378]">{c.title}</div>
                    <div className="text-xs text-slate-500 mt-1">{c.desc}</div>
                  </div>
                ))}
              </div>
              <div className="flex justify-end pt-2">
                <CoverMascot />
              </div>
            </div>
          </div>

          {/* Cover Bottom Footer */}
          <div className="relative z-10 pt-4 border-t border-[#E6DFFA] flex items-center justify-between text-xs text-slate-500">
            <span className="font-bold text-[#4B2E9B]">星火诊断</span>
            <span>让每一次错题都成为下一步学习的依据</span>
            <span className="tabular-nums">生成日期：{generatedDate}</span>
          </div>
        </div>

        {/* ==================== PAGE 2+: 建议班型 + 逐题错题分析（封面已设 break-after: page，此处不重复分页） ==================== */}
        <div className="p-7 sm:p-9 space-y-6">
          {/* Screen-only: Overall Paper Ranking Banner (automatically hidden when exporting PDF) */}
          {snap.total_participants > 0 && (
            <div className="no-print px-4 py-3 rounded-xl bg-[#F4F0FE] border border-[#DFD5FA] flex flex-wrap items-center justify-between gap-2 text-xs text-[#3B2378]">
              <Space size="small" wrap>
                <Tag color="purple" className="m-0 font-semibold">本套试卷实时排名（仅页面查看，导出 PDF 自动隐藏）</Tag>
                <span className="font-bold text-sm tabular-nums">
                  总分排名：第 {snap.total_rank} 名 / 共 {snap.total_participants} 人
                </span>
              </Space>
              <Space size="middle" className="tabular-nums">
                <span>超越 <b>{snap.beat_percent ?? 100}%</b> 参测学员</span>
                <span>同卷均分 <b>{snap.paper_avg_score}</b> 分</span>
              </Space>
            </div>
          )}

          {/* Top 2 Summary Cards */}
          <div className="summary-top-grid grid grid-cols-1 md:grid-cols-12 gap-4 print-break-avoid">
            <div className="md:col-span-4 p-5 rounded-2xl border-2 border-[#5B33B5] bg-white flex flex-col justify-center">
              <div className="text-xs text-slate-500">{isSchoolExam ? '校内试卷诊断：' : '建议班型：'}</div>
              <div className="text-2xl font-extrabold text-[#3B2378] mt-1.5 leading-snug">
                {isSchoolExam ? `${record.total_score} / ${record.paper_total_score} 分` : `建议${recClassLabel}`}
              </div>
              <div className="text-xs text-slate-500 mt-2.5 tabular-nums">
                得分 {record.total_score} / {record.paper_total_score}（{snap.accuracy_rate ?? 0}%） · 错题{' '}
                {wrongQuestions.length} 道
              </div>
            </div>

            <div className="md:col-span-8 p-5 rounded-2xl border border-[#DDD5F5] bg-white flex flex-col justify-center">
              <div className="flex items-center justify-between flex-wrap gap-2">
                <div className="text-base font-bold text-[#3B2378]">
                  {isSchoolExam
                    ? `校内试卷学情评估${snap.subject_name ? ` · ${snap.subject_name}` : ''}`
                    : `建议${recClassLabel}${snap.subject_name ? ` · ${snap.subject_name}` : ''}`}
                </div>
                {snap.total_participants > 0 && (
                  <Tag color="purple" className="no-print m-0 tabular-nums font-medium">
                    排名第 {snap.total_rank}/{snap.total_participants} 名 · 超越 {snap.beat_percent ?? 100}%
                  </Tag>
                )}
              </div>
              <p className="text-sm text-slate-600 mt-2 mb-0 leading-relaxed">
                {snap.recommendation_text || snap.overall_diagnosis || '按当前分层匹配对应课程内容。'}
              </p>
              {isSchoolExam && Array.isArray(snap.weak_knowledge_points) && snap.weak_knowledge_points.length > 0 && (
                <div className="mt-2.5 flex items-center flex-wrap gap-1.5">
                  <span className="text-xs text-slate-500">薄弱知识点：</span>
                  {snap.weak_knowledge_points.map((kp: string, ki: number) => (
                    <Tag key={ki} color="purple" className="m-0 text-xs">
                      {kp}
                    </Tag>
                  ))}
                </div>
              )}
            </div>
          </div>

          {/* 逐题错题分析 */}
          <div>
            <h2 className="text-lg font-extrabold text-[#3B2378] mb-4">逐题错题分析</h2>
            {wrongQuestions.length === 0 ? (
              <div className="p-5 rounded-xl bg-emerald-50 border border-emerald-200 text-emerald-700 text-sm">
                本次测评全部满分，无失分错题！建议进入高阶拔高班型继续拓展思维深度。
              </div>
            ) : (
              <div className="space-y-3.5">
                {wrongQuestions.map((wq, idx) => {
                  const kpTitle = wq.knowledge_point || wq.node_name || wq.display_type || `第 ${wq.question_no} 题`;
                  const diffLabel = wq.difficulty_label || '基础';
                  const lostScore = wq.lost_score ?? Math.max(0, Number(wq.max_score || 0) - Number(wq.actual_score || 0));
                  const lossType = wq.loss_type || (Number(wq.actual_score) <= 0 ? '整题失分' : '部分失分');
                  const explanation = wq.knowledge_analysis || wq.analysis_md || wq.reason || '';

                  return (
                    <div
                      key={idx}
                      className="p-4 sm:p-5 rounded-2xl border border-[#E5DDF7] bg-white print-break-avoid"
                    >
                      <div className="flex items-center justify-between flex-wrap gap-2">
                        <div className="flex items-center gap-2 flex-wrap">
                          <span className="text-[15px] font-bold text-[#4B2E9B]">{kpTitle}</span>
                          <span className="px-2.5 py-0.5 rounded-full text-xs font-medium bg-[#EFEAFF] text-[#5B33B5]">
                            {diffLabel}
                          </span>
                          <span className="px-2.5 py-0.5 rounded-full text-xs font-medium bg-[#FEECEC] text-[#C83B3B] tabular-nums">
                            {lossType} · 失 {lostScore} 分
                          </span>
                        </div>
                        <div className="flex items-center gap-2 text-xs text-slate-500">
                          <span>
                            {wq.section_title ? `${wq.section_title} · ` : ''}第 {wq.question_no} 题
                          </span>
                          {/* Per-question rank visible on screen for BOTH diagnostic & school_exam, hidden in PDF export */}
                          {wq.question_samples > 0 && (
                            <Tag color="blue" className="no-print m-0 text-[11px] tabular-nums">
                              本题排名 {wq.question_rank}/{wq.question_samples} · 均分率 {wq.question_avg_rate}%
                            </Tag>
                          )}
                        </div>
                      </div>

                      {/* 考点讲解（紫色左边框淡紫底） */}
                      {explanation && (
                        <div className="mt-3 px-4 py-3 rounded-xl bg-[#F6F3FD] border-l-4 border-[#5B33B5] text-sm text-slate-700 leading-relaxed">
                          <span className="font-bold text-[#4B2E9B]">考点讲解：</span>
                          <MathRenderer content={explanation} inline className="text-sm text-slate-700" />
                        </div>
                      )}

                      {/* Optional full stem & reference answer */}
                      {showStems && (
                        <div className="mt-3 pt-3 border-t border-slate-100 space-y-2 text-xs text-slate-600">
                          {wq.stem_md && (
                            <div>
                              <span className="font-semibold text-slate-700 block mb-1">原题题干：</span>
                              <MathRenderer content={wq.stem_md} className="text-sm text-slate-800" />
                            </div>
                          )}
                          {wq.answer_md && (
                            <div className="flex items-start gap-1">
                              <b className="text-emerald-700 shrink-0">参考答案：</b>
                              <MathRenderer content={wq.answer_md} inline className="text-xs text-slate-700" />
                            </div>
                          )}
                        </div>
                      )}
                    </div>
                  );
                })}
              </div>
            )}
          </div>

          {/* 屏幕专属：总分排名汇总条（导出 PDF 时自动隐藏） */}
          {snap.total_participants > 0 && (
            <div className="no-print p-4 rounded-2xl bg-[#F6F3FD] border border-[#E5DDF7] flex flex-wrap items-center justify-between gap-2 text-sm text-[#3B2378]">
              <span>
                <b>本套试卷总分排名：</b>共 {snap.total_participants} 人参测，平均分 {snap.paper_avg_score} 分（导出 PDF 不显示排名）
              </span>
              <span className="font-bold tabular-nums">
                当前总分排名：第 {snap.total_rank} 名（超越 {snap.beat_percent}% 学员）
              </span>
            </div>
          )}
        </div>

        {/* ==================== PAGE 4 (分班测专属): 错题对应的课程大纲（完全对齐图2 & PDF第4页） ==================== */}
        {!isSchoolExam && wrongQuestionSyllabus.length > 0 && (
          <div className="print-page-break p-7 sm:p-9 space-y-4">
            <h2 className="text-lg font-extrabold text-[#3B2378] mb-4">错题对应的课程大纲</h2>
            <div className="space-y-3.5">
              {wrongQuestionSyllabus.map((item, idx) => (
                <div
                  key={idx}
                  className="px-5 py-4 rounded-2xl border border-[#E5DDF7] bg-white print-break-avoid"
                >
                  <div className="text-[15px] font-bold text-[#4B2E9B]">
                    第{item.question_no}题 · {item.knowledge_point}
                  </div>
                  <ul className="mt-2 mb-0 pl-5 space-y-1 text-sm text-slate-800 list-disc">
                    {(item.lessons || []).map((lesson, li) => (
                      <li key={li}>{lesson}</li>
                    ))}
                  </ul>
                </div>
              ))}
            </div>
          </div>
        )}

        {/* ==================== PAGE 5 (分班测专属): 原始课程大纲图片（完全对齐 PDF 第5页） ==================== */}
        {!isSchoolExam && (originalSyllabusImage || recommendedSyllabus.length > 0) && (
          <div className="print-page-break p-7 sm:p-9 space-y-4">
            <div className="flex items-center justify-between flex-wrap gap-2">
              <h2 className="text-lg font-extrabold text-[#3B2378] m-0">
                {originalSyllabusImage?.class_type_name || recClassLabel}课程大纲
              </h2>
              {!originalSyllabusImage && role === 'admin' && (
                <Button
                  size="small"
                  className="no-print"
                  icon={<PictureOutlined />}
                  onClick={() => navigate('/admin/syllabus')}
                >
                  去上传原始大纲图片
                </Button>
              )}
            </div>

            {originalSyllabusImage ? (
              <div className="p-4 rounded-2xl border border-[#E5DDF7] bg-white print-break-avoid">
                <img
                  src={originalSyllabusImage.image_url}
                  alt={`${originalSyllabusImage.class_type_name}课程大纲`}
                  className="w-full max-h-[225mm] object-contain mx-auto rounded-xl block"
                />
                <div className="mt-3 text-xs text-slate-500">
                  对应大纲图片：{originalSyllabusImage.grade_name} · {originalSyllabusImage.subject_name} ·{' '}
                  {originalSyllabusImage.class_type_name}
                </div>
              </div>
            ) : (
              <div className="grid grid-cols-1 md:grid-cols-2 gap-3.5">
                {recommendedSyllabus.map((mod, idx) => (
                  <div key={idx} className="p-4 rounded-2xl border border-[#E5DDF7] bg-[#FAF8FF] print-break-avoid">
                    <div className="font-bold text-sm text-[#4B2E9B] mb-2">{mod.module}</div>
                    <div className="flex flex-wrap gap-1.5">
                      {(mod.lessons || []).map((l, li) => (
                        <Tag key={li} className="m-0 bg-white border-[#DDD4F6] text-slate-700">
                          {l}
                        </Tag>
                      ))}
                    </div>
                  </div>
                ))}
              </div>
            )}
          </div>
        )}

        {/* Screen-only Variant Notice when bank lacks matching questions & no AI key configured */}
        {snap.variant_notice && (
          <div className="no-print mx-7 sm:mx-9 mb-4 p-4 rounded-xl bg-amber-50 border border-amber-200 text-xs text-amber-900 leading-relaxed">
            <b>变式题匹配说明：</b>
            {snap.variant_notice}
          </div>
        )}

        {/* ==================== PAGE 6+: 错题变式练习（按知识点匹配 + 留白答题框，对齐 PDF 第6页+） ==================== */}
        {variantQuestions.length > 0 && (
          <div className="print-page-break p-7 sm:p-9 space-y-6">
            <h2 className="text-lg font-extrabold text-[#3B2378] m-0">错题变式练习（按知识点匹配）</h2>
            <div className="space-y-6">
              {groupedVariants.map(([groupName, items], gIdx) => (
                <div key={gIdx} className="space-y-4">
                  <div className="text-[15px] font-bold text-[#4B2E9B]">{groupName}</div>
                  {items.map(({ vq, flatIdx }, localIdx) => (
                    <div key={flatIdx} className="space-y-2 print-break-avoid">
                      <div className="flex items-start justify-between gap-2">
                        <div className="flex items-start gap-1.5 flex-1 text-sm text-slate-900">
                          <span className="font-semibold shrink-0">{localIdx + 1}.</span>
                          <div className="flex-1">
                            <MathRenderer content={vq.stem_md} className="text-sm text-slate-900" />
                            {Array.isArray(vq.content_json?.options) && vq.content_json.options.length > 0 && (
                              <div className="mt-1.5 grid grid-cols-1 sm:grid-cols-2 gap-1 text-sm">
                                {vq.content_json.options.map((opt: any) => (
                                  <div key={opt.key} className="flex items-start gap-1">
                                    <b className="shrink-0">{opt.key}.</b>
                                    <MathRenderer content={opt.md} inline className="text-sm" />
                                  </div>
                                ))}
                              </div>
                            )}
                          </div>
                        </div>
                        <Space size={4} className="no-print shrink-0">
                          <Button size="small" icon={<EditOutlined />} onClick={() => openVariantEditor(flatIdx)}>
                            编辑
                          </Button>
                          <Popconfirm title="确认移除这道变式题？" onConfirm={() => handleDeleteVariant(flatIdx)}>
                            <Button size="small" danger icon={<DeleteOutlined />} />
                          </Popconfirm>
                        </Space>
                      </div>

                      {/* Clean rounded student answer blank box matching PDF Page 6+ */}
                      <div className="h-[130px] rounded-xl border border-slate-300 bg-white" />

                      {showVariantAnswers && (vq.answer_md || vq.analysis_md) && (
                        <div className="p-3 rounded-xl bg-slate-50 border border-slate-200 text-xs text-slate-600 space-y-1">
                          {vq.answer_md && (
                            <div className="flex items-start gap-1">
                              <b className="text-emerald-700 shrink-0">参考答案：</b>
                              <MathRenderer content={vq.answer_md} inline className="text-xs text-slate-700" />
                            </div>
                          )}
                          {vq.analysis_md && (
                            <div>
                              <b className="text-slate-700 block mb-0.5">解析：</b>
                              <MathRenderer content={vq.analysis_md} className="text-xs text-slate-600" />
                            </div>
                          )}
                        </div>
                      )}
                    </div>
                  ))}
                </div>
              ))}
            </div>
          </div>
        )}

        {/* Consultant Internal Follow-up Note (screen only) */}
        <div className="no-print px-7 pb-7 pt-4 border-t border-slate-100">
          <div className="flex items-center justify-between mb-2">
            <span className="text-sm font-semibold text-slate-700">内部跟进备注（打印 PDF 时自动隐藏）</span>
            <Button size="small" type="primary" icon={<SaveOutlined />} loading={savingNote} onClick={handleSaveNote}>
              保存备注
            </Button>
          </div>
          <Input.TextArea
            rows={2}
            value={note}
            onChange={(e) => setNote(e.target.value)}
            placeholder="记录家长沟通重点、试听与报班意向..."
          />
        </div>
      </div>

      {/* Inline Manual Variant Question Editor Modal */}
      <Modal
        open={editingVariantIdx !== null}
        title={`手动校订变式题 #${(editingVariantIdx ?? 0) + 1}`}
        width={780}
        onCancel={() => setEditingVariantIdx(null)}
        onOk={handleSaveVariantEdit}
        confirmLoading={savingVariant}
        okText="保存修改"
      >
        <div className="space-y-4">
          <div>
            <div className="text-xs font-medium text-slate-600 mb-1">变式题干（支持 LaTeX 公式与粘贴配图）</div>
            <MathMarkdownEditor rows={4} value={editStem} onChange={setEditStem} />
          </div>
          <div>
            <div className="text-xs font-medium text-slate-600 mb-1">参考答案</div>
            <MathMarkdownEditor rows={2} value={editAnswer} onChange={setEditAnswer} />
          </div>
          <div>
            <div className="text-xs font-medium text-slate-600 mb-1">思路点拨 / 解析</div>
            <MathMarkdownEditor rows={3} value={editAnalysis} onChange={setEditAnalysis} />
          </div>
        </div>
      </Modal>
    </div>
  );
};
