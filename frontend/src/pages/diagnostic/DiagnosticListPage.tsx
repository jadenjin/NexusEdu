import React, { useEffect, useState } from 'react';
import {
  Button,
  Card,
  Form,
  Input,
  message,
  Modal,
  Popconfirm,
  Select,
  Space,
  Table,
  Tabs,
  Tag,
} from 'antd';
import {
  DeleteOutlined,
  EditOutlined,
  FileTextOutlined,
  PlusOutlined,
  SearchOutlined,
  ThunderboltOutlined,
} from '@ant-design/icons';
import dayjs from 'dayjs';
import { useNavigate } from 'react-router-dom';
import { api } from '../../api/client';
import { useAuthStore } from '../../stores/authStore';
import { SparkHero } from '../../components/SparkHero';
import type { BizStudent, DiagnosticRecord } from '../../types/api';

interface DiagnosticListPageProps {
  embedded?: boolean;
}

export const DiagnosticListPage: React.FC<DiagnosticListPageProps> = ({ embedded = false }) => {
  const { role, dictionaries, loadDictionaries } = useAuthStore();
  const navigate = useNavigate();
  const canManage = role === 'admin' || role === 'teacher';

  const [campusId, setCampusId] = useState<number | undefined>();
  const [keyword, setKeyword] = useState('');
  const [list, setList] = useState<DiagnosticRecord[]>([]);
  const [loading, setLoading] = useState(false);

  // Student management tab state
  const [students, setStudents] = useState<BizStudent[]>([]);
  const [loadingStu, setLoadingStu] = useState(false);
  const [stuModalOpen, setStuModalOpen] = useState(false);
  const [editingStu, setEditingStu] = useState<BizStudent | null>(null);
  const [stuForm] = Form.useForm();

  useEffect(() => {
    loadDictionaries().catch(() => {});
  }, [loadDictionaries]);

  const loadDiagnostics = async () => {
    setLoading(true);
    try {
      const res = await api.listDiagnostics({
        campus_id: campusId,
        keyword: keyword || undefined,
      });
      setList(role === 'consultant' ? res.filter((r) => (r.diag_kind || 'diagnostic') !== 'school_exam') : res);
    } catch (e: any) {
      message.error(e.message);
    } finally {
      setLoading(false);
    }
  };

  const loadStudents = async () => {
    if (!canManage) return;
    setLoadingStu(true);
    try {
      const res = await api.listStudents({
        campus_id: campusId,
        keyword: keyword || undefined,
      });
      setStudents(res);
    } catch (e: any) {
      message.error(e.message);
    } finally {
      setLoadingStu(false);
    }
  };

  const reloadAll = () => {
    loadDiagnostics();
    loadStudents();
  };

  useEffect(() => {
    reloadAll();
  }, [campusId, role]);

  const openStudentModal = (stu?: BizStudent) => {
    setEditingStu(stu || null);
    if (stu) {
      stuForm.setFieldsValue(stu);
    } else {
      stuForm.resetFields();
    }
    setStuModalOpen(true);
  };

  const handleSaveStudent = async (values: any) => {
    try {
      if (editingStu) {
        await api.updateStudent(editingStu.id, values);
        message.success('学员档案已更新');
      } else {
        await api.createStudent(values);
        message.success('学员档案已保存');
      }
      setStuModalOpen(false);
      loadStudents();
    } catch (e: any) {
      message.error(e.message);
    }
  };

  const diagTable = (
    <Table
      rowKey="id"
      loading={loading}
      dataSource={list}
      pagination={{ pageSize: 12 }}
      columns={[
        {
          title: '学员姓名 / 校区',
          dataIndex: 'student_name',
          render: (v, r) => (
            <div>
              <div className="font-medium text-slate-900">{v}</div>
              <Space size={4} className="mt-0.5">
                <Tag className="m-0 text-[11px]">{r.campus_name}</Tag>
                {r.teacher_name && <Tag color="purple" className="m-0 text-[11px]">师：{r.teacher_name}</Tag>}
              </Space>
            </div>
          ),
        },
        {
          title: '诊断类型 / 试卷',
          dataIndex: 'paper_title',
          render: (v, r) => (
            <div>
              <Tag color={r.diag_kind === 'school_exam' ? 'cyan' : 'purple'} className="mb-0.5">
                {r.diag_kind === 'school_exam' ? '校内试卷' : '分班测'}
              </Tag>
              <div className="text-sm text-slate-800">{v}</div>
            </div>
          ),
        },
        {
          title: '总分 / 卷面',
          width: 130,
          render: (_, r) => (
            <span className="tabular-nums font-semibold">
              {r.total_score} <span className="text-slate-400 font-normal">/ {r.paper_total_score}</span>
            </span>
          ),
        },
        {
          title: '推荐班型',
          width: 120,
          render: (_, r) =>
            r.diag_kind === 'school_exam' ? (
              <Tag color="blue">按错题出大纲</Tag>
            ) : r.recommended_class_type ? (
              <Tag color={r.recommended_badge_color || '#5B33B5'} className="font-medium">
                {r.recommended_class_type}
              </Tag>
            ) : (
              <Tag>未匹配</Tag>
            ),
        },
        {
          title: '测评时间',
          width: 155,
          dataIndex: 'created_at',
          render: (v) => <span className="text-xs text-slate-500">{dayjs(v).format('YYYY-MM-DD HH:mm')}</span>,
        },
        {
          title: '操作',
          width: canManage ? 210 : 140,
          render: (_, r) => (
            <Space size="small">
              <Button
                type="primary"
                ghost
                size="small"
                icon={<FileTextOutlined />}
                onClick={() => navigate(`/diagnostics/${r.id}/report`)}
              >
                查看报告
              </Button>
              {canManage && (
                <Popconfirm
                  title="确认删除该条诊断记录？"
                  onConfirm={async () => {
                    try {
                      await api.deleteDiagnostic(r.id);
                      message.success('诊断记录已删除');
                      loadDiagnostics();
                    } catch (e: any) {
                      message.error(e.message);
                    }
                  }}
                >
                  <Button size="small" type="link" danger icon={<DeleteOutlined />}>
                    删除
                  </Button>
                </Popconfirm>
              )}
            </Space>
          ),
        },
      ]}
    />
  );

  const studentTable = (
    <Table
      rowKey="id"
      loading={loadingStu}
      dataSource={students}
      pagination={{ pageSize: 12 }}
      columns={[
        { title: '学员姓名', dataIndex: 'name', render: (v) => <span className="font-medium">{v}</span> },
        { title: '所属校区', dataIndex: 'campus_name', render: (v) => <Tag color="blue">{v}</Tag> },
        { title: '在读年级', dataIndex: 'grade_name', render: (v) => v || '-' },
        { title: '家长称呼', dataIndex: 'parent_name', render: (v) => v || '-' },
        { title: '联系电话', dataIndex: 'parent_phone', render: (v) => v || '-' },
        { title: '备注', dataIndex: 'remark', ellipsis: true },
        {
          title: '操作',
          width: 220,
          render: (_, stu: BizStudent) => (
            <Space size="small">
              <Button
                size="small"
                type="primary"
                ghost
                icon={<ThunderboltOutlined />}
                onClick={() => navigate(`/select/${role}/diagnostic`)}
              >
                去录分
              </Button>
              <Button size="small" type="link" icon={<EditOutlined />} onClick={() => openStudentModal(stu)}>
                编辑
              </Button>
              <Popconfirm
                title={`确认删除学员「${stu.name}」？`}
                onConfirm={async () => {
                  try {
                    await api.deleteStudent(stu.id);
                    message.success('学员档案已删除');
                    loadStudents();
                  } catch (e: any) {
                    message.error(e.message);
                  }
                }}
              >
                <Button size="small" type="link" danger icon={<DeleteOutlined />}>
                  删除
                </Button>
              </Popconfirm>
            </Space>
          ),
        },
      ]}
    />
  );

  const mainCard = (
    <Card
      className="shadow-xs"
      title={role === 'consultant' ? '历史分班测报告查询' : '诊断记录与学员档案'}
      extra={
        <Space wrap>
          <Select
            allowClear
            style={{ width: 150 }}
            placeholder="按校区筛选"
            value={campusId}
            onChange={setCampusId}
            options={dictionaries.campuses.map((c) => ({ value: c.id, label: c.name }))}
          />
          <Input
            placeholder="搜索学员姓名/电话"
            value={keyword}
            onChange={(e) => setKeyword(e.target.value)}
            onPressEnter={reloadAll}
            prefix={<SearchOutlined className="text-slate-400" />}
            style={{ width: 180 }}
          />
          <Button onClick={reloadAll}>查询</Button>
          {canManage && (
            <Button icon={<PlusOutlined />} onClick={() => openStudentModal()}>
              新建学员档案
            </Button>
          )}
          <Button
            type="primary"
            icon={<ThunderboltOutlined />}
            onClick={() => navigate(`/select/${role}/diagnostic`)}
          >
            新建分班测诊断
          </Button>
        </Space>
      }
    >
      {canManage ? (
        <Tabs
          items={[
            { key: 'diagnostics', label: `诊断记录 (${list.length})`, children: diagTable },
            { key: 'students', label: `学员档案 (${students.length})`, children: studentTable },
          ]}
        />
      ) : (
        diagTable
      )}

      <Modal
        open={stuModalOpen}
        title={editingStu ? `编辑学员档案：${editingStu.name}` : '新建学员档案'}
        onCancel={() => setStuModalOpen(false)}
        onOk={() => stuForm.submit()}
      >
        <Form form={stuForm} layout="vertical" onFinish={handleSaveStudent}>
          <Form.Item name="name" label="学员姓名" rules={[{ required: true, message: '请输入学员姓名' }]}>
            <Input />
          </Form.Item>
          <Form.Item name="campus_id" label="所属校区（必选）" rules={[{ required: true, message: '请选择所属校区' }]}>
            <Select options={dictionaries.campuses.map((c) => ({ value: c.id, label: c.name }))} />
          </Form.Item>
          <Form.Item name="grade_id" label="在读年级（选填）">
            <Select allowClear options={dictionaries.grades.map((g) => ({ value: g.id, label: g.name }))} />
          </Form.Item>
          <Form.Item name="parent_name" label="家长称呼（选填）">
            <Input />
          </Form.Item>
          <Form.Item name="parent_phone" label="家长电话（选填）">
            <Input />
          </Form.Item>
          <Form.Item name="remark" label="备注（选填）">
            <Input.TextArea rows={2} />
          </Form.Item>
        </Form>
      </Modal>
    </Card>
  );

  if (embedded) return mainCard;

  return (
    <div className="min-h-screen py-8 px-4 sm:px-6">
      <div className="max-w-[1080px] mx-auto space-y-5">
        <SparkHero
          title={role === 'consultant' ? '星火诊断系统 · 历史分班测报告中心' : '星火诊断系统 · 诊断记录与报告查阅'}
          subtitle="按预设校区与学员姓名快速检索诊断报告，支持微调变式题与导出分页打印版 PDF"
          actions={
            <>
              <button
                onClick={() => navigate(`/hub/${role}`)}
                className="px-3.5 py-1.5 rounded-lg border border-white/30 bg-white/10 hover:bg-white/20 text-white text-xs cursor-pointer transition"
              >
                ← 返回工作台
              </button>
              <button
                onClick={() => navigate('/')}
                className="px-3.5 py-1.5 rounded-lg border border-white/30 bg-white/10 hover:bg-white/20 text-white text-xs cursor-pointer transition"
              >
                ← 切换角色
              </button>
            </>
          }
        />
        {mainCard}
      </div>
    </div>
  );
};
