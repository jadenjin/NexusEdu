import React, { useEffect, useMemo, useState } from 'react';
import { Empty, Spin, Tag } from 'antd';
import { useNavigate, useParams } from 'react-router-dom';
import { api } from '../../api/client';
import { SparkHero } from '../../components/SparkHero';
import { useAuthStore } from '../../stores/authStore';
import type { ExamPaper, PaperType, UserRole } from '../../types/api';

const ROLE_TITLES: Record<UserRole, string> = {
  admin: '管理员端',
  teacher: '教师端',
  consultant: '顾问端',
};

export const SelectPaperPage: React.FC = () => {
  const { role: paramRole, kind: paramKind } = useParams();
  const role: UserRole =
    paramRole === 'admin' || paramRole === 'teacher' || paramRole === 'consultant'
      ? paramRole
      : 'consultant';
  const kind: PaperType = paramKind === 'school_exam' ? 'school_exam' : 'diagnostic';
  const kindLabel = kind === 'school_exam' ? '校内试卷诊断' : '分班测诊断';

  const navigate = useNavigate();
  const { dictionaries, loadDictionaries, setRole } = useAuthStore();

  const [selectedGradeId, setSelectedGradeId] = useState<number | null>(null);
  const [selectedSubjectId, setSelectedSubjectId] = useState<number | null>(null);
  const [papers, setPapers] = useState<ExamPaper[]>([]);
  const [loadingPapers, setLoadingPapers] = useState(false);

  useEffect(() => {
    setRole(role);
    loadDictionaries().catch(() => {});
  }, [role, setRole, loadDictionaries]);

  useEffect(() => {
    setLoadingPapers(true);
    api
      .listPapers({ paper_type: kind })
      .then(setPapers)
      .catch(() => setPapers([]))
      .finally(() => setLoadingPapers(false));
  }, [kind]);

  // Show all grades (prioritize grades that already have papers or grades 3~6)
  const gradeOptions = useMemo(() => {
    const withPaper = new Set(papers.map((p) => p.grade_id));
    if (withPaper.size > 0) {
      // Show grades that have papers plus standard 3~6 grades
      return dictionaries.grades.filter(
        (g) => withPaper.has(g.id) || ['三年级', '四年级', '五年级', '六年级'].includes(g.name),
      );
    }
    return dictionaries.grades.filter((g) => ['三年级', '四年级', '五年级', '六年级'].includes(g.name)).length > 0
      ? dictionaries.grades.filter((g) => ['三年级', '四年级', '五年级', '六年级'].includes(g.name))
      : dictionaries.grades;
  }, [dictionaries.grades, papers]);

  const matchingPapers = useMemo(() => {
    if (!selectedGradeId || !selectedSubjectId) return [];
    return papers.filter((p) => p.grade_id === selectedGradeId && p.subject_id === selectedSubjectId);
  }, [papers, selectedGradeId, selectedSubjectId]);

  return (
    <div className="min-h-screen py-10 px-4 sm:px-6">
      <div className="max-w-[920px] mx-auto space-y-5">
        <SparkHero
          title={`星火诊断系统 · ${ROLE_TITLES[role]} · ${kindLabel}`}
          subtitle="选择年级与学科 · 查看完整题目 · 手动录分或按项扣分"
          actions={
            <>
              <button
                onClick={() => navigate(`/hub/${role}`)}
                className="px-3.5 py-1.5 rounded-lg border border-white/30 bg-white/10 hover:bg-white/20 text-white text-xs cursor-pointer transition"
              >
                ← 返回诊断类型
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

        {/* Step 1: Grade */}
        <div className="spark-card p-6">
          <div className="text-base font-bold text-slate-900">第一步 · 选择年级</div>
          <div className="text-xs text-slate-500 mt-1 mb-4">先选年级，再选该年级对应的学科试卷。</div>
          <div className="flex flex-wrap gap-2.5">
            {gradeOptions.map((g) => {
              const active = selectedGradeId === g.id;
              const count = papers.filter((p) => p.grade_id === g.id).length;
              return (
                <button
                  key={g.id}
                  onClick={() => {
                    setSelectedGradeId(g.id);
                    setSelectedSubjectId(null);
                  }}
                  className={`px-5 py-2.5 rounded-xl text-sm font-medium border cursor-pointer transition ${
                    active
                      ? 'bg-[#5B33B5] text-white border-[#5B33B5] shadow-sm'
                      : 'bg-white text-slate-700 border-slate-200 hover:border-[#633BBF] hover:text-[#5B33B5]'
                  }`}
                >
                  {g.name}
                  {count > 0 && (
                    <span className={`ml-1.5 text-xs ${active ? 'text-purple-200' : 'text-slate-400'}`}>
                      ({count}卷)
                    </span>
                  )}
                </button>
              );
            })}
          </div>
        </div>

        {/* Step 2: Subject */}
        <div className="spark-card p-6">
          <div className="text-base font-bold text-slate-900">第二步 · 选择学科</div>
          {!selectedGradeId ? (
            <div className="text-xs text-slate-400 mt-2">请先选择年级。</div>
          ) : (
            <div className="flex flex-wrap gap-2.5 mt-4">
              {dictionaries.subjects.map((s) => {
                const active = selectedSubjectId === s.id;
                const count = papers.filter((p) => p.grade_id === selectedGradeId && p.subject_id === s.id).length;
                return (
                  <button
                    key={s.id}
                    onClick={() => setSelectedSubjectId(s.id)}
                    className={`px-5 py-2.5 rounded-xl text-sm font-medium border cursor-pointer transition ${
                      active
                        ? 'bg-[#5B33B5] text-white border-[#5B33B5] shadow-sm'
                        : 'bg-white text-slate-700 border-slate-200 hover:border-[#633BBF] hover:text-[#5B33B5]'
                    }`}
                  >
                    {s.name}
                    {count > 0 && (
                      <span className={`ml-1.5 text-xs ${active ? 'text-purple-200' : 'text-slate-400'}`}>
                        ({count}卷)
                      </span>
                    )}
                  </button>
                );
              })}
            </div>
          )}
        </div>

        {/* Step 3: Enter Diagnosis */}
        <div className="spark-card p-6">
          <div className="text-base font-bold text-slate-900">第三步 · 进入诊断</div>
          <div className="text-xs text-slate-500 mt-1">
            进入后查看完整题目，在每道题旁填写学生得分或勾选扣分项，系统自动汇总总成绩。
          </div>

          {selectedGradeId && selectedSubjectId && (
            <div className="mt-4">
              {loadingPapers ? (
                <div className="py-6 text-center">
                  <Spin />
                </div>
              ) : matchingPapers.length === 0 ? (
                <Empty
                  description={
                    <span className="text-xs text-slate-500">
                      当前年级与学科下暂无「{kindLabel}」试卷（管理员可通过本地 AI / MCP 或后台试卷库导入标准 JSON 试卷）
                    </span>
                  }
                />
              ) : (
                <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
                  {matchingPapers.map((p) => (
                    <div
                      key={p.id}
                      onClick={() => navigate(`/score/${p.id}?role=${role}&kind=${kind}`)}
                      className="p-4 rounded-xl border border-[#E5DDFB] bg-[#FAF8FF] hover:border-[#5B33B5] hover:bg-white cursor-pointer transition flex flex-col justify-between"
                    >
                      <div>
                        <div className="font-bold text-slate-900 text-sm">{p.title}</div>
                        <div className="mt-2 flex flex-wrap gap-1.5">
                          <Tag color="purple" className="m-0">{p.question_count || 0} 题</Tag>
                          <Tag color="blue" className="m-0 tabular-nums">满分 {p.total_score} 分</Tag>
                          {p.season && <Tag className="m-0">{p.season}</Tag>}
                          {p.lecture_no && <Tag className="m-0">{p.lecture_no}</Tag>}
                        </div>
                      </div>
                      <div className="mt-3 text-xs font-semibold text-[#5B33B5]">打开试卷并录分 →</div>
                    </div>
                  ))}
                </div>
              )}
            </div>
          )}
        </div>

        {/* Bottom lavender callout matching Screenshot 3 */}
        <div className="rounded-xl bg-[#F3EFFE] border-l-4 border-[#633BBF] px-5 py-3.5 text-xs text-slate-600 leading-relaxed">
          题目通过标准 JSON / MCP 完整导入；每题满分与分班标准由系统预设，老师/顾问只需填写学生得分或点击扣分项。后台更新试卷后刷新即可看到新版；提交记录自动汇总至管理员统计后台，教师端与顾问端不展示统计数据。
        </div>
      </div>
    </div>
  );
};
