import React, { useEffect, useMemo, useRef, useState } from 'react';
import { Button, Card, message, Space, Switch } from 'antd';
import { ArrowLeftOutlined, PrinterOutlined } from '@ant-design/icons';
import * as echarts from 'echarts';
import { useNavigate, useParams } from 'react-router-dom';
import { api } from '../../api/client';
import type { QuizRecord } from '../../types/api';
import { MathRenderer } from '../../components/MathRenderer';

export const QuizReportPage: React.FC = () => {
  const { id } = useParams();
  const navigate = useNavigate();
  const [record, setRecord] = useState<QuizRecord | null>(null);
  const [showStems, setShowStems] = useState(false);
  const [showVariantAnswers, setShowVariantAnswers] = useState(false);
  const chartRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!id) return;
    api
      .getQuizReport(Number(id))
      .then(setRecord)
      .catch((e) => message.error(e.message));
  }, [id]);

  const snap = record?.report_snapshot || {};
  const questionRates: any[] = snap.question_rates || [];
  const commonErrors: any[] = snap.common_errors || [];
  const variants: any[] = snap.variant_questions || [];

  const groupedVariants = useMemo(() => {
    const map = new Map<string, any[]>();
    variants.forEach((vq, idx) => {
      const group = vq.knowledge_point || vq.node_name || `第 ${vq.source_question_no || idx + 1} 题变式`;
      if (!map.has(group)) map.set(group, []);
      map.get(group)!.push(vq);
    });
    return Array.from(map.entries());
  }, [variants]);

  useEffect(() => {
    if (!chartRef.current || questionRates.length === 0) return;
    const chart = echarts.init(chartRef.current);
    chart.setOption({
      tooltip: { trigger: 'axis' },
      grid: { left: 45, right: 20, top: 30, bottom: 35 },
      xAxis: {
        type: 'category',
        data: questionRates.map((q) => `第${q.question_no}题`),
      },
      yAxis: { type: 'value', max: 100, axisLabel: { formatter: '{value}%' } },
      series: [
        {
          type: 'bar',
          barMaxWidth: 38,
          data: questionRates.map((q) => ({
            value: q.score_rate,
            itemStyle: {
              color: q.score_rate < 60 ? '#EF4444' : q.score_rate < 80 ? '#F59E0B' : '#10B981',
              borderRadius: [4, 4, 0, 0],
            },
          })),
          markLine: {
            symbol: 'none',
            data: [{ yAxis: 60, name: '预警线' }],
            lineStyle: { color: '#EF4444', type: 'dashed' },
            label: { formatter: '60% 警戒线', color: '#EF4444' },
          },
        },
      ],
    });
    const onResize = () => chart.resize();
    window.addEventListener('resize', onResize);
    return () => {
      window.removeEventListener('resize', onResize);
      chart.dispose();
    };
  }, [questionRates]);

  if (!record) return <Card loading />;

  return (
    <div className="report-page-wrapper min-h-screen py-6 px-4 space-y-4">
      <div className="no-print max-w-[900px] mx-auto flex flex-wrap items-center justify-between gap-2 bg-white p-3.5 rounded-xl border border-[#EAE6F7]">
        <Button icon={<ArrowLeftOutlined />} onClick={() => navigate('/quizzes')}>
          返回随堂测验列表
        </Button>
        <Space wrap>
          <span className="text-xs text-slate-600 flex items-center gap-1.5">
            显示错题原题
            <Switch size="small" checked={showStems} onChange={setShowStems} />
          </span>
          <span className="text-xs text-slate-600 flex items-center gap-1.5">
            显示变式答案
            <Switch size="small" checked={showVariantAnswers} onChange={setShowVariantAnswers} />
          </span>
          <Button type="primary" icon={<PrinterOutlined />} onClick={() => window.print()}>
            打印 / 导出 PDF
          </Button>
        </Space>
      </div>

      {/* Note: Classroom Quiz report intentionally does NOT include student rankings or syllabus posters */}
      <div className="report-container max-w-[900px] mx-auto bg-white rounded-2xl shadow-md border border-[#EAE6F7] overflow-hidden">
        <div className="bg-gradient-to-r from-[#4B2E9B] to-[#633BBF] text-white px-8 py-6">
          <div className="text-xs opacity-80">星火诊断系统 · 随堂测验班级学情复盘与变式巩固（不含排名）</div>
          <h1 className="text-2xl font-bold mt-1 mb-0 text-white">{record.lesson_name}</h1>
          <div className="text-xs opacity-90 mt-2 flex flex-wrap gap-4">
            <span>测验卷：{record.paper_title}</span>
            {snap.grade_name && <span>年级：{snap.grade_name}</span>}
            {snap.subject_name && <span>学科：{snap.subject_name}</span>}
            {record.campus_name && <span>校区：{record.campus_name}</span>}
            {record.class_type_name && <span>班型：{record.class_type_name}</span>}
            <span>班级平均得分率：<b>{snap.avg_score_rate}%</b></span>
          </div>
        </div>

        <div className="p-7 space-y-6">
          <div className="print-break-avoid">
            <h2 className="text-base font-extrabold text-[#3B2378] border-l-4 border-[#5B33B5] pl-3 mb-3">
              一、 逐题班级得分率分布（60% 红线预警）
            </h2>
            <div ref={chartRef} className="w-full h-[240px]" />
            <div className="mt-3 p-3.5 rounded-xl bg-[#F6F3FD] border border-[#E5DDF7] text-sm text-slate-700">
              <b className="text-[#4B2E9B]">教学复盘摘要：</b>
              {snap.teaching_summary}
            </div>
          </div>

          <div>
            <h2 className="text-base font-extrabold text-[#3B2378] border-l-4 border-[#EF4444] pl-3 mb-3">
              二、 共性低分错题分析（共 {commonErrors.length} 题）
            </h2>
            <div className="space-y-3.5">
              {commonErrors.map((ce, idx) => {
                const kpTitle = ce.knowledge_point || ce.node_name || `第 ${ce.question_no} 题`;
                const explanation = ce.knowledge_analysis || ce.analysis_md || ce.review_tip || '';
                return (
                  <div key={idx} className="p-4 rounded-2xl border border-[#E5DDF7] bg-white print-break-avoid">
                    <div className="flex justify-between items-center flex-wrap gap-2">
                      <div className="flex items-center gap-2 flex-wrap">
                        <span className="text-[15px] font-bold text-[#4B2E9B]">{kpTitle}</span>
                        {ce.difficulty_label && (
                          <span className="px-2.5 py-0.5 rounded-full text-xs font-medium bg-[#EFEAFF] text-[#5B33B5]">
                            {ce.difficulty_label}
                          </span>
                        )}
                        <span className="px-2.5 py-0.5 rounded-full text-xs font-medium bg-[#FEECEC] text-[#C83B3B] tabular-nums">
                          班级得分率 {ce.score_rate}%
                        </span>
                      </div>
                      <span className="text-xs text-slate-500">
                        {ce.section_title ? `${ce.section_title} · ` : ''}第 {ce.question_no} 题
                      </span>
                    </div>

                    {explanation && (
                      <div className="mt-3 px-4 py-3 rounded-xl bg-[#F6F3FD] border-l-4 border-[#5B33B5] text-sm text-slate-700 leading-relaxed">
                        <span className="font-bold text-[#4B2E9B]">考点讲解：</span>
                        <MathRenderer content={explanation} inline className="text-sm text-slate-700" />
                      </div>
                    )}

                    {showStems && (
                      <div className="mt-3 pt-3 border-t border-slate-100 space-y-1.5 text-xs text-slate-600">
                        {ce.stem_md && <MathRenderer content={ce.stem_md} className="text-sm text-slate-800" />}
                        {ce.answer_md && (
                          <div className="flex items-start gap-1">
                            <b className="text-emerald-700 shrink-0">参考答案：</b>
                            <MathRenderer content={ce.answer_md} inline className="text-xs text-slate-700" />
                          </div>
                        )}
                      </div>
                    )}
                  </div>
                );
              })}
            </div>
          </div>

          {snap.variant_notice && (
            <div className="no-print p-3.5 rounded-xl bg-amber-50 border border-amber-200 text-xs text-amber-900">
              <b>变式题匹配说明：</b>
              {snap.variant_notice}
            </div>
          )}

          {variants.length > 0 && (
            <div className="print-page-break pt-2 space-y-5">
              <h2 className="text-base font-extrabold text-[#3B2378] border-l-4 border-[#6366F1] pl-3 m-0">
                三、 班级巩固变式练习（可直接打印为下节课前小测）
              </h2>
              <div className="space-y-5">
                {groupedVariants.map(([groupName, items], gIdx) => (
                  <div key={gIdx} className="space-y-3.5">
                    <div className="text-[15px] font-bold text-[#4B2E9B]">{groupName}</div>
                    {items.map((vq, localIdx) => (
                      <div key={localIdx} className="space-y-2 print-break-avoid">
                        <div className="flex items-start gap-1.5 text-sm text-slate-900">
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
                        <div className="h-[125px] rounded-xl border border-slate-300 bg-white" />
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
        </div>
      </div>
    </div>
  );
};
