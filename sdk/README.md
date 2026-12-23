# NexusEdu 试卷 / 课程大纲 / 题库 SDK & 本地 AI (MCP) 接入指南

为降低服务端 API Key 成本并适配拍照/双栏/手写等任意复杂版式，系统在 `http://localhost:8080/mcp` 提供完整 MCP Server，支持三大本地 AI 直连工作流：
1. **导入试卷**：先传「年级 + 学科」给 `get_paper_import_spec`，系统把该科实时课程大纲随 Prompt 一起发给本地 AI，由本地 AI 自主判断试卷类型（分班测/校内试卷/随堂测验）、题型与大纲节点，再调 `upload_parsed_paper` 入库。
2. **导入/替换课程大纲**：调 `get_syllabus_import_spec` 获取规范，调 `upload_syllabus` 入库（默认 `replace_existing=true` 且 `clear_question_bank=true`，**替换大纲时自动删除该年级+学科旧题库**）。
3. **导入本地题库**：先传「年级 + 学科」给 `get_question_bank_import_spec` 拿实时大纲节点，整理后调 `upload_question_bank` 批量导入独立题库。

## 方式一：本地 AI 工具直连 MCP（零服务器 API 成本，推荐）

### 1. HTTP 直连配置（支持 Streamable HTTP 的客户端）
```json
{
  "mcpServers": {
    "nexusedu": {
      "url": "http://localhost:8080/mcp"
    }
  }
}
```

### 2. Stdio 桥接配置（适用于仅支持 stdio 的客户端）
```json
{
  "mcpServers": {
    "nexusedu": {
      "command": "node",
      "args": ["/绝对路径/sdk/mcp-local-bridge.mjs"],
      "env": {
        "NEXUSEDU_MCP_URL": "http://localhost:8080/mcp"
      }
    }
  }
}
```

### 3. 本地对话指令示例
- **导入试卷**：
  > “请先调用 `nexusedu` 的 `get_paper_import_spec`（grade=四年级, subject=数学）拿最新大纲与标准格式，解析我本地的 `四年级数学测试卷.pdf`，由你判断试卷类型（分班测/校内/随堂）、题型和对应大纲节点，最后调用 `upload_parsed_paper` 入库。”
- **替换课程大纲**：
  > “请先调用 `get_syllabus_import_spec` 获取格式，把这份 `五年级数学大纲.xlsx` 整理好后调用 `upload_syllabus` 替换入库。”
- **导入本地题库**：
  > “请先调用 `get_question_bank_import_spec`（grade=四年级, subject=数学）拿大纲节点，把这份本地题库整理后调用 `upload_question_bank` 入库。”

## 方式二：使用 API Key 调用 Node SDK 脚本
```js
import { parsePaperWithAPIKey, uploadPaperJSON } from './nexusedu-paper-sdk.mjs';

const paperJSON = await parsePaperWithAPIKey({
  serverUrl: 'http://localhost:8080',
  grade: '四年级',
  subject: '数学',
  baseURL: 'https://api.deepseek.com/v1',
  apiKey: process.env.AI_API_KEY,
  model: 'deepseek-chat',
  textContent: '...试卷文本...',
});

const saved = await uploadPaperJSON('http://localhost:8080', paperJSON);
console.log('已入库试卷 ID:', saved.id, '自动判定类型:', saved.paper_type);
```
