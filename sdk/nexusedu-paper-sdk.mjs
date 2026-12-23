/**
 * NexusEdu Paper / Syllabus / Question Bank Parsing & Upload SDK (Zero external dependencies, Node 18+)
 *
 * 三条标准链路：
 * 1) 试卷导入：先指定 grade + subject 获取内嵌该科完整大纲的 Prompt -> 本地 AI 自主判断试卷类型(分班测/校内/随堂)、题型与大纲 node_id -> uploadPaperJSON
 * 2) 课程大纲导入：fetchSyllabusSpec -> 本地 AI 整理大纲 JSON -> uploadSyllabusJSON（替换大纲时自动删除该年级+学科旧题库）
 * 3) 本地题库导入：fetchQuestionBankSpec(grade, subject) -> 本地 AI 整理题库并打标大纲 node_id -> uploadQuestionBankJSON
 */
import fs from 'fs';
import path from 'path';

export async function fetchImportSpec(serverUrl, { grade, subject } = {}) {
  const base = serverUrl.replace(/\/$/, '');
  const qs = new URLSearchParams();
  if (grade) qs.set('grade', grade);
  if (subject) qs.set('subject', subject);
  const query = qs.toString() ? `?${qs.toString()}` : '';
  const resp = await fetch(`${base}/api/v1/sdk/paper-spec${query}`, {
    headers: { 'X-Nexus-Role': 'admin' },
  });
  const json = await resp.json();
  if (!resp.ok || json.code !== 0) {
    throw new Error(`获取试卷解析规范失败: ${json.message || resp.status}`);
  }
  return json.data;
}

export async function fetchSyllabusSpec(serverUrl) {
  const base = serverUrl.replace(/\/$/, '');
  const resp = await fetch(`${base}/api/v1/sdk/syllabus-spec`, {
    headers: { 'X-Nexus-Role': 'admin' },
  });
  const json = await resp.json();
  if (!resp.ok || json.code !== 0) {
    throw new Error(`获取大纲导入规范失败: ${json.message || resp.status}`);
  }
  return json.data;
}

export async function fetchQuestionBankSpec(serverUrl, { grade, subject }) {
  if (!grade || !subject) throw new Error('获取题库规范必须传入 grade 和 subject');
  const base = serverUrl.replace(/\/$/, '');
  const qs = new URLSearchParams({ grade, subject });
  const resp = await fetch(`${base}/api/v1/sdk/question-bank-spec?${qs.toString()}`, {
    headers: { 'X-Nexus-Role': 'admin' },
  });
  const json = await resp.json();
  if (!resp.ok || json.code !== 0) {
    throw new Error(`获取题库解析规范失败: ${json.message || resp.status}`);
  }
  return json.data;
}

/**
 * 使用任意 OpenAI 兼容 API Key 解析试卷（自动拉取该年级+学科实时大纲，让 AI 自主判断试卷类型、题型和大纲归属）。
 */
export async function parsePaperWithAPIKey({
  serverUrl,
  grade,
  subject,
  baseURL = 'https://api.openai.com/v1',
  apiKey,
  model = 'gpt-4o-mini',
  textContent = '',
  imagePaths = [],
}) {
  if (!apiKey) throw new Error('请提供 apiKey');
  if (!grade || !subject) throw new Error('解析试卷前必须指定 grade（如 四年级）和 subject（如 数学）');
  const spec = await fetchImportSpec(serverUrl, { grade, subject });

  const userContent = [
    {
      type: 'text',
      text: `这是一份「${grade} · ${subject}」试卷，请结合 system prompt 中下发的实时课程大纲，自主判断它属于 diagnostic（分班测）/ school_exam（校内试卷）/ quiz（随堂测验）中的哪一类，并严格输出标准 JSON。\n${textContent ? `\n试卷文本内容：\n${textContent}` : ''}`,
    },
  ];

  const uploadedImages = [];
  for (let i = 0; i < imagePaths.length; i++) {
    const p = imagePaths[i];
    const ext = path.extname(p).toLowerCase();
    const mime = ext === '.jpg' || ext === '.jpeg' ? 'image/jpeg' : ext === '.webp' ? 'image/webp' : 'image/png';
    const b64 = fs.readFileSync(p).toString('base64');
    const imgId = `img_${i + 1}`;
    uploadedImages.push({ id: imgId, filename: path.basename(p), mime_type: mime, base64: b64 });
    userContent.push({
      type: 'image_url',
      image_url: { url: `data:${mime};base64,${b64}` },
    });
  }

  const resp = await fetch(`${baseURL.replace(/\/$/, '')}/chat/completions`, {
    method: 'POST',
    headers: {
      'Content-Type': 'application/json',
      Authorization: `Bearer ${apiKey}`,
    },
    body: JSON.stringify({
      model,
      temperature: 0.1,
      messages: [
        { role: 'system', content: spec.prompt },
        { role: 'user', content: userContent },
      ],
    }),
  });
  const data = await resp.json();
  if (!resp.ok) {
    throw new Error(`AI API 返回错误 (${resp.status}): ${JSON.stringify(data)}`);
  }

  let content = data.choices?.[0]?.message?.content || '';
  const start = content.indexOf('{');
  const end = content.lastIndexOf('}');
  if (start >= 0 && end > start) content = content.slice(start, end + 1);
  const parsed = JSON.parse(content);

  if (!parsed.grade) parsed.grade = grade;
  if (!parsed.subject) parsed.subject = subject;
  if (uploadedImages.length > 0 && (!parsed.images || parsed.images.length === 0)) {
    parsed.images = uploadedImages;
  }
  return parsed;
}

export async function uploadPaperJSON(serverUrl, paperJSON) {
  const base = serverUrl.replace(/\/$/, '');
  const resp = await fetch(`${base}/api/v1/sdk/papers/import`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', 'X-Nexus-Role': 'admin' },
    body: JSON.stringify(paperJSON),
  });
  const json = await resp.json();
  if (!resp.ok || json.code !== 0) {
    throw new Error(`上传试卷入库失败: ${json.message || JSON.stringify(json)}`);
  }
  return json.data;
}

export async function uploadSyllabusJSON(serverUrl, syllabusJSON) {
  const base = serverUrl.replace(/\/$/, '');
  const resp = await fetch(`${base}/api/v1/sdk/syllabus/import`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', 'X-Nexus-Role': 'admin' },
    body: JSON.stringify(syllabusJSON),
  });
  const json = await resp.json();
  if (!resp.ok || json.code !== 0) {
    throw new Error(`上传课程大纲失败: ${json.message || JSON.stringify(json)}`);
  }
  return json.data;
}

export async function uploadQuestionBankJSON(serverUrl, bankJSON) {
  const base = serverUrl.replace(/\/$/, '');
  const resp = await fetch(`${base}/api/v1/sdk/questions/import`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', 'X-Nexus-Role': 'admin' },
    body: JSON.stringify(bankJSON),
  });
  const json = await resp.json();
  if (!resp.ok || json.code !== 0) {
    throw new Error(`上传本地题库失败: ${json.message || JSON.stringify(json)}`);
  }
  return json.data;
}
