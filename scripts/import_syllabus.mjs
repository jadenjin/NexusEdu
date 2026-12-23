import fs from 'fs';

const BASE_URL = process.env.NEXUSEDU_URL || 'http://localhost:8080/api/v1';
const USERNAME = process.env.NEXUSEDU_USER || 'admin';
const PASSWORD = process.env.NEXUSEDU_PASS || 'Admin123!';
const DATA_PATH = process.argv[2] || './data/syllabus_3_to_6.json';

async function request(path, options = {}, token = '') {
  const headers = { 'Content-Type': 'application/json', ...(options.headers || {}) };
  if (token) headers.Authorization = `Bearer ${token}`;
  const resp = await fetch(`${BASE_URL}${path}`, { ...options, headers });
  const json = await resp.json();
  if (!resp.ok || json.code !== 0) {
    throw new Error(`${path} failed (${resp.status}): ${json.message || JSON.stringify(json)}`);
  }
  return json.data;
}

function buildLessonNodes(lessons) {
  return [...lessons]
    .sort((a, b) => (a.lessonNo || 0) - (b.lessonNo || 0))
    .map((l) => ({
      name: `第${l.lessonNo}讲：${l.topic}`,
      description: `第${l.lessonNo}讲`,
      children: (l.points || []).map((pt) => ({ name: pt })),
    }));
}

function buildTreeNodes(ctObj) {
  if (Array.isArray(ctObj.modules)) {
    return ctObj.modules.map((m) => ({
      name: m.module,
      children: buildLessonNodes(m.lessons || []),
    }));
  }
  return buildLessonNodes(ctObj.lessons || []);
}

async function main() {
  const syllabus = JSON.parse(fs.readFileSync(DATA_PATH, 'utf8'));

  // 1. Login as admin
  const { token } = await request('/auth/login', {
    method: 'POST',
    body: JSON.stringify({ username: USERNAME, password: PASSWORD }),
  });

  // 2. Load dictionaries & ensure all needed grades, subjects, and class types exist
  let dict = await request('/dictionaries', {}, token);

  const ensureMap = (arr) => new Map(arr.map((x) => [x.name, x.id]));
  let gradeMap = ensureMap(dict.grades);
  let subjectMap = ensureMap(dict.subjects);
  let classTypeMap = ensureMap(dict.class_types);

  const classTypeMeta = {
    创新班: { code: 'INNOVATION', badge_color: '#7C3AED', description: '拔尖培优与思维拓展', sort_order: 1 },
    实验班: { code: 'EXPERIMENTAL', badge_color: '#0EA5E9', description: '专题突破与思维能力进阶', sort_order: 2 },
    成长班: { code: 'GROWTH', badge_color: '#2563EB', description: '夯实同步基础与稳步进阶', sort_order: 3 },
    一对一: { code: 'ONE_ON_ONE', badge_color: '#D97706', description: '针对性查漏补缺与个性化定制', sort_order: 4 },
  };

  for (const gObj of syllabus) {
    if (!gradeMap.has(gObj.grade)) {
      const created = await request('/grades', { method: 'POST', body: JSON.stringify({ name: gObj.grade }) }, token);
      gradeMap.set(created.name, created.id);
      console.log(`+ Created grade: ${gObj.grade} (#${created.id})`);
    }
    for (const sObj of gObj.subjects) {
      if (!subjectMap.has(sObj.subject)) {
        const created = await request('/subjects', { method: 'POST', body: JSON.stringify({ name: sObj.subject }) }, token);
        subjectMap.set(created.name, created.id);
        console.log(`+ Created subject: ${sObj.subject} (#${created.id})`);
      }
      for (const ctObj of sObj.classTypes) {
        if (!classTypeMap.has(ctObj.classType)) {
          const meta = classTypeMeta[ctObj.classType] || { badge_color: '#0EA5E9', description: '' };
          const created = await request(
            '/class-types',
            { method: 'POST', body: JSON.stringify({ name: ctObj.classType, ...meta }) },
            token,
          );
          classTypeMap.set(created.name, created.id);
          console.log(`+ Created class type: ${ctObj.classType} (#${created.id})`);
        }
      }
    }
  }

  // 3. Batch import each (grade, subject, classType) tree
  let totalTrees = 0;
  let totalNodes = 0;
  const summary = [];

  for (const gObj of syllabus) {
    const gradeId = gradeMap.get(gObj.grade);
    for (const sObj of gObj.subjects) {
      const subjectId = subjectMap.get(sObj.subject);
      for (const ctObj of sObj.classTypes) {
        const classTypeId = classTypeMap.get(ctObj.classType);
        const nodes = buildTreeNodes(ctObj);
        const res = await request(
          '/syllabus/import/confirm',
          {
            method: 'POST',
            body: JSON.stringify({
              grade_id: gradeId,
              subject_id: subjectId,
              class_type_id: classTypeId,
              clear_old: true,
              nodes,
            }),
          },
          token,
        );
        totalTrees++;
        totalNodes += res.created_count;
        summary.push(`${gObj.grade} · ${sObj.subject} · ${ctObj.classType}: ${res.created_count} 节点`);
      }
    }
  }

  console.log('\n=== Import Summary ===');
  summary.forEach((line) => console.log('  ✓', line));
  console.log(`\nTotal: ${totalTrees} syllabus trees, ${totalNodes} knowledge nodes imported!`);
}

main().catch((err) => {
  console.error('IMPORT ERROR:', err);
  process.exit(1);
});
