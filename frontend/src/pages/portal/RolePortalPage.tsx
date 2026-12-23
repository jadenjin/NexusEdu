import React, { useEffect } from 'react';
import { useNavigate } from 'react-router-dom';
import { SparkHero } from '../../components/SparkHero';
import { useAuthStore } from '../../stores/authStore';
import type { UserRole } from '../../types/api';

const ROLE_CARDS: {
  role: UserRole;
  badge: string;
  title: string;
  desc: string;
  cta: string;
}[] = [
  {
    role: 'teacher',
    badge: '师',
    title: '教师端',
    desc: '分班测诊断、校内试卷诊断（含单题得分率与总分排名）以及随堂测验在线解析与班级学情分析；不展示后台统计数据。',
    cta: '进入教师端 →',
  },
  {
    role: 'consultant',
    badge: '顾',
    title: '顾问端',
    desc: '专注分班测诊断：按年级与学科打开分班测卷，逐题录入学生得分，生成班型推荐、课程大纲与错题变式，导出打印版 PDF。',
    cta: '进入顾问端 →',
  },
  {
    role: 'admin',
    badge: '管',
    title: '管理员端',
    desc: '分班测、校内试卷诊断与随堂测验；查看全机构运营统计看板、年级薄弱点分布，管理课程大纲、题库、试卷库、校区与 MCP 配置。',
    cta: '进入管理员端 →',
  },
];

export const RolePortalPage: React.FC = () => {
  const navigate = useNavigate();
  const { setRole, loadDictionaries } = useAuthStore();

  useEffect(() => {
    loadDictionaries().catch(() => {});
  }, [loadDictionaries]);

  const enterRole = (r: UserRole) => {
    setRole(r);
    navigate(`/hub/${r}`);
  };

  return (
    <div className="min-h-screen py-10 px-4 sm:px-6">
      <div className="max-w-[920px] mx-auto space-y-6">
        <SparkHero
          title="星火诊断系统"
          subtitle="打开分班测与校内诊断试卷，逐题录入学生得分，生成班型建议、课程大纲与错题变式"
        />

        <div className="grid grid-cols-1 md:grid-cols-2 gap-5">
          {ROLE_CARDS.map((card) => (
            <div
              key={card.role}
              onClick={() => enterRole(card.role)}
              className="spark-card spark-card-hover p-6 cursor-pointer flex flex-col justify-between min-h-[190px]"
            >
              <div>
                <div className="w-10 h-10 rounded-xl bg-[#F1ECFE] text-[#5B33B5] font-bold text-base flex items-center justify-center mb-4">
                  {card.badge}
                </div>
                <h2 className="text-lg font-bold text-slate-900 m-0">{card.title}</h2>
                <p className="text-sm text-slate-500 mt-2 mb-0 leading-relaxed">{card.desc}</p>
              </div>
              <div className="mt-5 text-sm font-semibold text-[#5B33B5]">{card.cta}</div>
            </div>
          ))}
        </div>

        <div className="text-xs text-slate-500 pl-1">
          无需登录，选择身份直接进入；学生姓名、教师及所属校区信息可在试卷录分完成后填写。
        </div>
      </div>
    </div>
  );
};
