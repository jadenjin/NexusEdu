import React, { useEffect } from 'react';
import { useNavigate, useParams } from 'react-router-dom';
import { SparkHero } from '../../components/SparkHero';
import { useAuthStore } from '../../stores/authStore';
import type { UserRole } from '../../types/api';

interface HubCard {
  num: string;
  title: string;
  desc: string;
  cta: string;
  to: string;
}

const ROLE_TITLES: Record<UserRole, string> = {
  admin: '管理员端',
  teacher: '教师端',
  consultant: '顾问端',
};

export const RoleHubPage: React.FC = () => {
  const { role: paramRole } = useParams();
  const role: UserRole =
    paramRole === 'admin' || paramRole === 'teacher' || paramRole === 'consultant'
      ? paramRole
      : 'consultant';

  const navigate = useNavigate();
  const { setRole, loadDictionaries } = useAuthStore();

  useEffect(() => {
    setRole(role);
    loadDictionaries().catch(() => {});
  }, [role, setRole, loadDictionaries]);

  const cardsByRole: Record<UserRole, HubCard[]> = {
    admin: [
      {
        num: '1',
        title: '分班测诊断',
        desc: '按年级与学科打开分班测卷，逐题录入学生得分，生成对应班型建议、课程大纲与错题变式。',
        cta: '进入分班测诊断 →',
        to: '/select/admin/diagnostic',
      },
      {
        num: '2',
        title: '校内试卷诊断',
        desc: '按年级与学科打开校内试卷（期中/期末/结课测评），按错题生成课程大纲、单题得分率与总分排名。',
        cta: '进入校内试卷诊断 →',
        to: '/select/admin/school_exam',
      },
      {
        num: '3',
        title: '随堂测验与在线解析',
        desc: '保留随堂测验在线解析入口，录入单次课班级得分率并产出共性错题与课前巩固小测。',
        cta: '进入随堂测验 →',
        to: '/quizzes',
      },
      {
        num: '4',
        title: '数据统计与后台管理',
        desc: '进入独立后台：全局统计看板（含年级错题扇形图、教师/顾问分表）、课程大纲、题库、试卷库、校区与 MCP/SDK 中心。',
        cta: '进入管理后台 →',
        to: '/admin/dashboard',
      },
    ],
    teacher: [
      {
        num: '1',
        title: '分班测诊断',
        desc: '按年级与学科打开分班测卷，逐题录入学生得分，生成对应班型、课程大纲与可手动编辑的错题变式。',
        cta: '进入分班测诊断 →',
        to: '/select/teacher/diagnostic',
      },
      {
        num: '2',
        title: '校内试卷诊断',
        desc: '按年级与学科打开校内试卷（期中/期末/结课考试），输出每题解析、全卷得分率排名与总分排名。',
        cta: '进入校内试卷诊断 →',
        to: '/select/teacher/school_exam',
      },
      {
        num: '3',
        title: '随堂测验与在线解析',
        desc: '支持上传随堂测验在线解析，录入班级各题得分率，自动提取低分共性错题与巩固变式题组。',
        cta: '进入随堂测验 →',
        to: '/quizzes',
      },
      {
        num: '4',
        title: '诊断记录与报告查阅',
        desc: '查阅已提交的分班测与校内试卷诊断报告，支持在线微调变式题与导出分页打印版 PDF。',
        cta: '查看历史记录 →',
        to: '/diagnostics',
      },
    ],
    consultant: [
      {
        num: '1',
        title: '分班测诊断',
        desc: '按年级与学科打开分班测卷，逐题录入学生得分，生成班型推荐、课程大纲与错题变式报告。',
        cta: '进入分班测诊断 →',
        to: '/select/consultant/diagnostic',
      },
      {
        num: '2',
        title: '历史分班测报告查询',
        desc: '按预设校区与学生姓名查阅已生成的《入学诊断与分班报告》，一键导出家长打印版 PDF。',
        cta: '查看历史报告 →',
        to: '/diagnostics',
      },
    ],
  };

  const footerNote: Record<UserRole, string> = {
    admin: '管理员端可访问全部分班测/校内诊断、统计看板、大纲题库试卷库维护以及本地 AI MCP/SDK 试卷导入。',
    teacher: '教师端支持分班测、校内试卷与随堂测验诊断；统计看板与后台配置仅管理员可见。',
    consultant: '顾问端聚焦分班测诊断与家长报告导出；如需导入新试卷，请联系管理员通过 MCP 入库。',
  };

  return (
    <div className="min-h-screen py-10 px-4 sm:px-6">
      <div className="max-w-[920px] mx-auto space-y-6">
        <SparkHero
          title={`${ROLE_TITLES[role]} · 请选择诊断类型`}
          subtitle="分班测按分数生成班型与课程大纲；校内试卷按错题生成课程大纲、单题与总分排名"
          actions={
            <button
              onClick={() => navigate('/')}
              className="px-3.5 py-1.5 rounded-lg border border-white/30 bg-white/10 hover:bg-white/20 text-white text-xs cursor-pointer transition"
            >
              ← 返回角色选择
            </button>
          }
        />

        <div className="grid grid-cols-1 md:grid-cols-2 gap-5">
          {cardsByRole[role].map((item) => (
            <div
              key={item.num}
              onClick={() => navigate(item.to)}
              className="spark-card spark-card-hover p-6 cursor-pointer flex flex-col justify-between min-h-[180px]"
            >
              <div>
                <div className="w-9 h-9 rounded-xl bg-[#F1ECFE] text-[#5B33B5] font-bold text-sm flex items-center justify-center mb-4">
                  {item.num}
                </div>
                <h2 className="text-lg font-bold text-slate-900 m-0">{item.title}</h2>
                <p className="text-sm text-slate-500 mt-2 mb-0 leading-relaxed">{item.desc}</p>
              </div>
              <div className="mt-5 text-sm font-semibold text-[#5B33B5]">{item.cta}</div>
            </div>
          ))}
        </div>

        <div className="text-xs text-slate-500 pl-1">{footerNote[role]}</div>
      </div>
    </div>
  );
};
