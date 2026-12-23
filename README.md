# NexusEdu · 星火诊断系统

[![License: MIT](https://img.shields.io/badge/License-MIT-purple.svg)](LICENSE)

面向 K12 教培机构的轻量化智能教研与学情诊断系统，基于 **Go 1.24 + Gin + GORM（PostgreSQL 16 / MySQL 8 双驱动） + React 18 + TypeScript + Vite + Ant Design v5 + Tailwind CSS v4 + ECharts + KaTeX** 构建，支持单二进制低内存（~6 MB RSS）部署与本地 AI MCP 全链路导入。

## 核心功能

- **免登录三端分流工作台**：首页直接选择 **教师端 / 顾问端 / 管理员端**，按「选年级 → 选学科 → 选试卷 → 按钮逐题打分 → 生成报告」三步完成测评。
- **三类诊断场景全覆盖**：
  - **分班测诊断**：按分数段推荐班型、展示逐题考点讲解、错题对应课程大纲、原始课程大纲海报图与按知识点分组的错题变式练习，支持单页 A4 封面与分页 PDF 导出。
  - **校内试卷诊断**：逐题考点解析、薄弱知识点汇总、同卷总分与单题排名（页面可见、导出 PDF 自动隐藏）及错题变式练习。
  - **随堂测验**：保留 Word / PDF 在线解析入口、班级逐题得分率分布图（60% 红线预警）、共性错题讲解与课前巩固变式小测（不含排名）。
- **本地 AI MCP 全链路接入（含版本号自动检查与自更新）**：
  - 服务端暴露 `/mcp` 与 `/mcp/version`（支持 Streamable HTTP 与自动升级的 Stdio 桥接脚本 [sdk/mcp-local-bridge.mjs](sdk/mcp-local-bridge.mjs)）。
  - 支持 **试卷导入**（先指定年级+学科下发实时大纲，由本地 AI 自主判断试卷类型、题型、考点讲解与大纲节点）、**课程大纲导入**（替换大纲自动清理旧题库）与 **独立题库批量导入**。
- **培训机构运营与教研数据看板**：分班测新生引流 vs 校内诊断趋势图、推荐班型排班结构环形图、各学习中心运营排行、薄弱知识点 Top 10（支持跨校区横向对比）、年级×学科均分矩阵与教师工作量排行。

## 目录结构

```text
├── backend/         # Go 后端服务（API、报告引擎、双库驱动、MCP Server）
├── paper-parser/    # 独立试卷解析模块（支持 Word / PDF / 图片解析）
├── frontend/        # React 18 + TypeScript + Ant Design v5 前端应用
├── sdk/             # 零依赖 Node SDK 与自动更新 MCP Stdio 桥接脚本
├── data/            # 示例 3~6 年级课程大纲结构化数据
├── scripts/         # 数据导入工具脚本
└── docker-compose.yml
```

## 快速启动

### 1. 后端与解析服务
```bash
cd backend
go run ./cmd/server
```

### 2. 前端开发与构建
```bash
cd frontend
npm install
npm run dev     # 本地开发
npm run build   # 生产构建
```

## 开源协议

本项目基于 [MIT License](LICENSE) 开源。
