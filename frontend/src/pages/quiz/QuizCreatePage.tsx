import React, { useEffect, useState } from 'react';
import { Alert, Button, Card, DatePicker, Empty, Input, InputNumber, message, Select, Slider, Space, Tag } from 'antd';
import { ArrowLeftOutlined, CloudUploadOutlined, ThunderboltOutlined } from '@ant-design/icons';
import dayjs from 'dayjs';
import { useNavigate } from 'react-router-dom';
import { api } from '../../api/client';
import { useAuthStore } from '../../stores/authStore';
import type { ExamPaper } from '../../types/api';
import { MathRenderer } from '../../components/MathRenderer';
import { PaperImportModal } from '../../components/PaperImportModal';

export const QuizCreatePage: React.FC = () => {
  const { dictionaries, loadDictionaries } = useAuthStore();
  const navigate = useNavigate();

  const [lessonName, setLessonName] = useState('');
  const [quizDate, setQuizDate] = useState(dayjs());
  const [campusId, setCampusId] = useState<number | undefined>();
  const [classTypeId, setClassTypeId] = useState<number | undefined>();

  const [papers, setPapers] = useState<ExamPaper[]>([]);
  const [paperId, setPaperId] = useState<number | undefined>();
  const [paperDetail, setPaperDetail] = useState<ExamPaper | null>(null);
  const [rates, setRates] = useState<Record<number, number>>({});
  const [submitting, setSubmitting] = useState(false);
  const [importOpen, setImportOpen] = useState(false);

  const loadQuizPapers = () => {
    api.listPapers({ paper_type: 'quiz' }).then(setPapers).catch(() => {});
  };

  useEffect(() => {
    loadDictionaries().catch(() => {});
    loadQuizPapers();
  }, [loadDictionaries]);

  const handleSelectPaper = async (id: number) => {
    setPaperId(id);
    const full = await api.getPaper(id);
    setPaperDetail(full);
    const init: Record<number, number> = {};
    full.questions?.forEach((pq) => {
      init[pq.id] = 75;
    });
    setRates(init);
  };

  const handleSubmit = async () => {
    if (!lessonName.trim() || !paperDetail?.questions?.length) {
      message.warning('请填写课次名称并选择随堂测验卷');
      return;
    }
    setSubmitting(true);
    try {
      const rec = await api.createQuiz({
        paper_id: paperDetail.id,
        lesson_name: lessonName.trim(),
        quiz_date: quizDate.format('YYYY-MM-DD'),
        campus_id: campusId,
        class_type_id: classTypeId,
        generate_report: true,
        rates: paperDetail.questions.map((pq) => ({
          paper_question_id: pq.id,
          question_id: pq.question_id,
          score_rate: Number(rates[pq.id] ?? 0),
        })),
      });
      message.success('随堂测验已录入，正在打开《随堂学情与变式分析报告》');
      navigate(`/quizzes/${rec.id}/report`);
    } catch (e: any) {
      message.error(e.message);
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div className="min-h-screen py-8 px-4 sm:px-6">
    <div className="max-w-[1040px] mx-auto space-y-4">
      <div className="flex items-center justify-between">
        <Button icon={<ArrowLeftOutlined />} onClick={() => navigate('/quizzes')}>
          返回随堂测验列表
        </Button>
        <Button icon={<CloudUploadOutlined />} onClick={() => setImportOpen(true)}>
          上传随堂测验在线解析
        </Button>
      </div>

      <Card size="small" title="1. 课次信息与随堂测验卷选择" className="shadow-xs">
        <div className="grid grid-cols-1 md:grid-cols-5 gap-3">
          <Input
            placeholder="课次名称 *（如 秋季第3讲：巧算）"
            value={lessonName}
            onChange={(e) => setLessonName(e.target.value)}
            className="md:col-span-2"
          />
          <DatePicker value={quizDate} onChange={(d) => d && setQuizDate(d)} className="w-full" />
          <Select
            allowClear
            placeholder="关联校区（选填）"
            value={campusId}
            onChange={setCampusId}
            options={dictionaries.campuses.map((c) => ({ value: c.id, label: c.name }))}
          />
          <Select
            allowClear
            placeholder="授课班型（选填）"
            value={classTypeId}
            onChange={setClassTypeId}
            options={dictionaries.class_types.map((c) => ({ value: c.id, label: c.name }))}
          />
          <Select
            className="md:col-span-3"
            placeholder="选择随堂测验卷 *"
            value={paperId}
            onChange={handleSelectPaper}
            options={papers.map((p) => ({ value: p.id, label: `${p.title}（${p.question_count}题）` }))}
          />
        </div>
      </Card>

      {!paperDetail && (
        <Card className="shadow-xs">
          {papers.length === 0 ? (
            <Empty description="目前还没有「随堂测验卷」，可直接点击下方上传 Word / PDF 在线解析">
              <Button type="primary" icon={<CloudUploadOutlined />} onClick={() => setImportOpen(true)}>
                立即上传随堂测验在线解析
              </Button>
            </Empty>
          ) : (
            <Alert type="info" showIcon message="请在上方「选择随堂测验卷」后录入各题班级得分率，点击「保存并生成随堂学情报告」。" />
          )}
        </Card>
      )}

      {paperDetail && (
        <Card
          size="small"
          title="2. 逐题录入班级整体得分率（< 60% 将自动标红为共性错题并推荐巩固变式）"
          extra={
            <Button type="primary" icon={<ThunderboltOutlined />} loading={submitting} onClick={handleSubmit}>
              保存并生成随堂学情报告
            </Button>
          }
        >
          <div className="space-y-3">
            {paperDetail.questions?.map((pq) => {
              const val = Number(rates[pq.id] ?? 0);
              const color = val >= 80 ? 'green' : val >= 60 ? 'gold' : 'red';
              return (
                <div
                  key={pq.id}
                  className={`p-3.5 rounded-lg border ${
                    val < 60 ? 'border-red-300 bg-red-50/30' : 'border-slate-200 bg-white'
                  }`}
                >
                  <div className="flex flex-wrap items-center justify-between gap-3 mb-2">
                    <Space>
                      <Tag color="blue">第 {pq.question_no} 题</Tag>
                      {pq.question?.nodes?.map((n) => (
                        <Tag key={n.node_id}>{n.node_name}</Tag>
                      ))}
                      <Tag color={color}>{val < 60 ? '🔴 低分共性错题' : val < 80 ? '🟡 需巩固' : '🟢 掌握良好'}</Tag>
                    </Space>
                    <Space className="w-72">
                      <Slider
                        className="w-40"
                        min={0}
                        max={100}
                        value={val}
                        onChange={(v) => setRates((p) => ({ ...p, [pq.id]: v }))}
                      />
                      <InputNumber
                        min={0}
                        max={100}
                        value={val}
                        addonAfter="%"
                        style={{ width: 95 }}
                        onChange={(v) => setRates((p) => ({ ...p, [pq.id]: Number(v || 0) }))}
                      />
                    </Space>
                  </div>
                  {pq.question && <MathRenderer content={pq.question.stem_md} className="text-sm" />}
                </div>
              );
            })}
          </div>
        </Card>
      )}
      <PaperImportModal
        open={importOpen}
        onClose={() => setImportOpen(false)}
        onSuccess={loadQuizPapers}
      />
    </div>
    </div>
  );
};
