-- =============================================================================
-- NexusEdu (智枢教研) MySQL 8.0 初始基础字典种子数据
-- =============================================================================

INSERT IGNORE INTO sys_campus (name, code, address) VALUES
    ('总部旗舰校区', 'HQ', '主城区教研中心'),
    ('海淀校区', 'HD', '海淀中关村大街'),
    ('朝阳校区', 'CY', '朝阳望京商圈');

INSERT IGNORE INTO edu_grade (name, sort_order) VALUES
    ('一年级', 1), ('二年级', 2), ('三年级', 3),
    ('四年级', 4), ('五年级', 5), ('六年级', 6),
    ('初一', 7),   ('初二', 8),   ('初三', 9);

INSERT IGNORE INTO edu_subject (name, sort_order) VALUES
    ('数学', 1),
    ('语文', 2),
    ('英语', 3),
    ('物理', 4);

INSERT IGNORE INTO edu_class_type (name, code, badge_color, description, sort_order) VALUES
    ('创新班', 'INNOVATION',   '#7C3AED', '拔尖培优与思维拓展', 1),
    ('实验班', 'EXPERIMENTAL', '#0EA5E9', '专题突破与思维能力进阶', 2),
    ('成长班', 'GROWTH',       '#2563EB', '夯实同步基础与稳步进阶', 3),
    ('一对一', 'ONE_ON_ONE',   '#D97706', '针对性查漏补缺与个性化定制', 4);
