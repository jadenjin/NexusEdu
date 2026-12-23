import React, { useEffect, useState } from 'react';
import { Button, Card, message, Tag } from 'antd';
import { ApiOutlined, CheckCircleOutlined, CopyOutlined, SyncOutlined } from '@ant-design/icons';

interface MCPVersionInfo {
  server_version: string;
  updated_at: string;
  tools_count: number;
  changelog: string;
  bridge_download_url: string;
}

export const MCPCenterPage: React.FC = () => {
  const [verInfo, setVerInfo] = useState<MCPVersionInfo | null>(null);
  const [copied, setCopied] = useState(false);

  const origin = window.location.origin;
  const mcpUrl = `${origin}/mcp`;
  const bridgeUrl = `${origin}/api/v1/sdk/mcp-bridge.mjs`;
  const versionStr = verInfo?.server_version || '2.2.0';

  useEffect(() => {
    fetch(`${origin}/mcp/version`)
      .then((r) => r.json())
      .then((json) => {
        if (json?.data) setVerInfo(json.data);
      })
      .catch(() => {});
  }, [origin]);

  // Single non-technical prompt for users to paste into their AI assistant to configure & auto-update MCP
  const setupPrompt = `请帮我接入并配置名为 nexusedu（星火诊断系统）的 MCP 服务，配置方式与运行规则如下：

1. MCP 接入地址（优先使用 HTTP 直连）：
   - HTTP MCP 地址：${mcpUrl}
   - 如果你当前环境仅支持 stdio 本地脚本方式，请先自动下载最新桥接脚本：${bridgeUrl} 到本地，并通过 node 运行（设置环境变量 NEXUSEDU_MCP_URL=${mcpUrl}，该脚本会在每次启动和调用时自动检测并升级到服务端最新版本）。

2. 强制版本自动检查规则（非常重要）：
   - 每次调用 nexusedu 导入试卷、导入本地题库或更新课程大纲之前，务必先调用 check_mcp_version 检查服务端最新版本号（当前最新版本 v${versionStr}）；
   - 如检测到服务端版本高于本地记忆版本，必须先重新刷新工具列表（tools/list）并重新调用对应的 get_*_import_spec 获取最新规范，严禁沿用旧格式。

3. 日常导入工作流（配置完成后，我只需把文件发给你）：
   - 导入试卷：先确认年级和学科，调用 get_paper_import_spec(grade, subject) 拉取最新课程大纲，由你自动判断试卷类型（分班测/校内试卷/随堂测验）、解析每道题的考点、考点讲解与对应大纲节点，再调用 upload_parsed_paper 入库。
   - 导入本地题库：调用 get_question_bank_import_spec(grade, subject) 拉取最新课程大纲，解析每道题的考点、考点讲解、难度层次与对应大纲节点，再调用 upload_question_bank 批量入库。
   - 更换课程大纲：调用 get_syllabus_import_spec 获取格式后调用 upload_syllabus 替换入库（系统会自动同步清空该年级学科旧题库）。

请现在完成 nexusedu MCP 配置，并调用一次 check_mcp_version 验证连接与版本号。`;

  const handleCopy = () => {
    navigator.clipboard?.writeText(setupPrompt);
    setCopied(true);
    message.success('已复制 MCP 配置提示词，直接粘贴发送给你的 AI 工具即可');
    setTimeout(() => setCopied(false), 3000);
  };

  return (
    <div className="max-w-[900px] space-y-5">
      {/* Version & Status Card */}
      <Card className="shadow-xs border-[#EAE6F7]">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex items-center gap-3">
            <div className="w-11 h-11 rounded-2xl bg-[#F1ECFE] text-[#5B33B5] flex items-center justify-center text-xl">
              <ApiOutlined />
            </div>
            <div>
              <div className="text-base font-bold text-slate-900 flex items-center gap-2 flex-wrap">
                <span>星火诊断系统 MCP 服务</span>
                <Tag color="purple" className="m-0 font-semibold">
                  最新版本 v{versionStr}
                </Tag>
                <Tag color="green" icon={<SyncOutlined />} className="m-0">
                  每次调用自动检查更新
                </Tag>
              </div>
              <div className="text-xs text-slate-500 mt-1">
                接入地址：<code className="text-[#5B33B5] font-mono">{mcpUrl}</code>
                {verInfo?.updated_at && <span className="ml-3">更新日期：{verInfo.updated_at}</span>}
              </div>
            </div>
          </div>
          <Button type="primary" size="large" icon={copied ? <CheckCircleOutlined /> : <CopyOutlined />} onClick={handleCopy}>
            {copied ? '已复制提示词' : '一键复制 AI 配置提示词'}
          </Button>
        </div>
      </Card>

      {/* The ONLY Prompt Card for Users */}
      <Card
        className="shadow-xs border-[#EAE6F7]"
        title="发给你的 AI 工具（如 WorkBuddy / Codex / Claude / Cursor）的一句话配置提示词"
        extra={
          <Button type="primary" ghost size="small" icon={<CopyOutlined />} onClick={handleCopy}>
            复制全部内容
          </Button>
        }
      >
        <pre className="bg-[#FAF8FF] border border-[#E5DDF7] text-slate-800 p-4 rounded-xl text-xs sm:text-sm leading-relaxed whitespace-pre-wrap font-sans m-0">
          {setupPrompt}
        </pre>
      </Card>

      {/* Simple Non-Technical 3-Step Usage Guide */}
      <div className="grid grid-cols-1 md:grid-cols-3 gap-4">
        {[
          {
            step: '第一步',
            title: '复制提示词发给 AI',
            desc: '点击上方「一键复制 AI 配置提示词」，直接粘贴发送给你本地的 AI 工具，AI 会自动完成 MCP 接入与版本校验。',
          },
          {
            step: '第二步',
            title: '把文件直接丢给 AI',
            desc: '导入试卷、题库或课程大纲时，直接把 Word / PDF / 拍照图片发给 AI，并告诉它几年级什么科目。',
          },
          {
            step: '第三步',
            title: '自动升级 & 自动入库',
            desc: 'AI 每次调用都会自动检查最新 MCP 版本、拉取系统最新大纲，解析出考点、考点讲解与对应大纲节点后自动入库。',
          },
        ].map((item, idx) => (
          <div key={idx} className="spark-card p-5">
            <Tag color="purple" className="mb-2">
              {item.step}
            </Tag>
            <div className="font-bold text-slate-900 text-sm">{item.title}</div>
            <p className="text-xs text-slate-500 mt-1.5 mb-0 leading-relaxed">{item.desc}</p>
          </div>
        ))}
      </div>
    </div>
  );
};
