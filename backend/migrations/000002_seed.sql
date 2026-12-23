-- =============================================================================
-- NexusEdu (智枢教研) 初始基础字典种子数据（8大校区 + 3~6年级）
-- =============================================================================

BEGIN;

-- 1. 固定学习中心（校区）
INSERT INTO sys_campus (name, code, address, status) VALUES
    ('滨湖学习中心', 'BH', '', 1),
    ('锡东学习中心', 'XD', '', 1),
    ('新区学习中心', 'XQ', '', 1),
    ('县前西街学习中心', 'XQXJ', '', 1),
    ('东亭东泰学习中心', 'DTDT', '', 1),
    ('惠山理想学习中心', 'HSLX', '', 1),
    ('太湖广场学习中心', 'THGC', '', 1),
    ('太湖新城学习中心', 'THXC', '', 1)
ON CONFLICT (code) DO NOTHING;

-- 2. 基础年级字典（仅保留 3~6 年级）
INSERT INTO edu_grade (name, sort_order) VALUES
    ('三年级', 3),
    ('四年级', 4),
    ('五年级', 5),
    ('六年级', 6)
ON CONFLICT (name) DO NOTHING;

-- 3. 基础科目字典
INSERT INTO edu_subject (name, sort_order) VALUES
    ('数学', 1),
    ('语文', 2),
    ('英语', 3)
ON CONFLICT (name) DO NOTHING;

-- 4. 基础班型字典
INSERT INTO edu_class_type (name, code, badge_color, description, sort_order) VALUES
    ('创新班', 'INNOVATION',   '#7C3AED', '拔尖培优与思维拓展', 1),
    ('实验班', 'EXPERIMENTAL', '#0EA5E9', '专题突破与思维能力进阶', 2),
    ('成长班', 'GROWTH',       '#2563EB', '夯实同步基础与稳步进阶', 3),
    ('一对一', 'ONE_ON_ONE',   '#D97706', '针对性查漏补缺与个性化定制', 4)
ON CONFLICT (code) DO NOTHING;

COMMIT;
