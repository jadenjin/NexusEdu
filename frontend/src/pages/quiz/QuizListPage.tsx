import React, { useEffect, useState } from 'react';
import { Button, Card, message, Popconfirm, Select, Space, Table, Tag } from 'antd';
import { CloudUploadOutlined, DeleteOutlined, FileTextOutlined, PlusOutlined } from '@ant-design/icons';
import dayjs from 'dayjs';
import { useNavigate } from 'react-router-dom';
import { api } from '../../api/client';
import { useAuthStore } from '../../stores/authStore';
import { SparkHero } from '../../components/SparkHero';
import { PaperImportModal } from '../../components/PaperImportModal';
import type { QuizRecord } from '../../types/api';

interface QuizListPageProps {
  embedded?: boolean;
}

export const QuizListPage: React.FC<QuizListPageProps> = ({ embedded = false }) => {
  const { role, dictionaries, loadDictionaries } = useAuthStore();
  const navigate = useNavigate();
  const [campusId, setCampusId] = useState<number | undefined>();
  const [list, setList] = useState<QuizRecord[]>([]);
  const [loading, setLoading] = useState(false);
  const [importOpen, setImportOpen] = useState(false);

  useEffect(() => {
    loadDictionaries().catch(() => {});
  }, [loadDictionaries]);

  const load = async () => {
    setLoading(true);
    try {
      setList(await api.listQuizzes({ campus_id: campusId }));
    } catch (e: any) {
      message.error(e.message);
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    load();
  }, [campusId]);

  const canOperate = role === 'admin' || role === 'teacher';

  const card = (
    <Card
      className="shadow-xs"
      title="随堂测验与班级学情报告"
      extra={
        <Space wrap>
          <Select
            allowClear
            style={{ width: 160 }}
            placeholder="按校区筛选"
            value={campusId}
            onChange={setCampusId}
            options={dictionaries.campuses.map((c) => ({ value: c.id, label: c.name }))}
          />
          {canOperate && (
            <>
              <Button icon={<CloudUploadOutlined />} onClick={() => setImportOpen(true)}>
                上传随堂测验在线解析
              </Button>
              <Button type="primary" icon={<PlusOutlined />} onClick={() => navigate('/quizzes/new')}>
                录入随堂测验得分率
              </Button>
            </>
          )}
        </Space>
      }
    >
      <Table
        rowKey="id"
        loading={loading}
        dataSource={list}
        pagination={{ pageSize: 12 }}
        columns={[
          {
            title: '课次名称',
            dataIndex: 'lesson_name',
            render: (v, r) => (
              <div>
                <div className="font-medium text-slate-900">{v}</div>
                <div className="text-xs text-slate-400">测验卷：{r.paper_title}</div>
              </div>
            ),
          },
          {
            title: '校区 / 班型',
            width: 180,
            render: (_, r) => (
              <Space size={4}>
                {r.campus_name && <Tag>{r.campus_name}</Tag>}
                {r.class_type_name && <Tag color="purple">{r.class_type_name}</Tag>}
                {!r.campus_name && !r.class_type_name && <span className="text-xs text-slate-400">未限定</span>}
              </Space>
            ),
          },
          {
            title: '班级平均得分率',
            width: 150,
            render: (_, r) => {
              const pct = Number((r.avg_score_rate * 100).toFixed(1));
              return (
                <Tag color={pct >= 80 ? 'green' : pct >= 60 ? 'gold' : 'red'} className="tabular-nums font-semibold">
                  {pct}%
                </Tag>
              );
            },
          },
          {
            title: '授课日期',
            dataIndex: 'quiz_date',
            width: 130,
            render: (v) => dayjs(v).format('YYYY-MM-DD'),
          },
          {
            title: '操作',
            width: 210,
            render: (_, r) => (
              <Space size="small">
                <Button
                  type="primary"
                  ghost
                  size="small"
                  icon={<FileTextOutlined />}
                  onClick={() => navigate(`/quizzes/${r.id}/report`)}
                >
                  查看报告
                </Button>
                {canOperate && (
                  <Popconfirm
                    title={`确认删除随堂记录「${r.lesson_name}」？`}
                    onConfirm={async () => {
                      try {
                        await api.deleteQuiz(r.id);
                        message.success('随堂测验记录已删除');
                        load();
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

      <PaperImportModal
        open={importOpen}
        onClose={() => setImportOpen(false)}
        onSuccess={() => {
          message.success('随堂测验卷已入库，现在可以点击「录入随堂测验得分率」使用');
        }}
      />
    </Card>
  );

  if (embedded) return card;

  return (
    <div className="min-h-screen py-8 px-4 sm:px-6">
      <div className="max-w-[1080px] mx-auto space-y-5">
        <SparkHero
          title="星火诊断系统 · 随堂测验与在线解析"
          subtitle="保留随堂测验在线 Word / PDF 解析入口，快速录入班级得分率并产出共性错题与课前巩固小测"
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
        {card}
      </div>
    </div>
  );
};
