import React, { useEffect, useRef, useState } from 'react';
import { Button, Card, DatePicker, Empty, message, Modal, Progress, Select, Space, Statistic, Table, Tabs, Tag } from 'antd';
import {
  AlertOutlined,
  ArrowRightOutlined,
  BarChartOutlined,
  DatabaseOutlined,
  LineChartOutlined,
  PieChartOutlined,
  TeamOutlined,
  TrophyOutlined,
} from '@ant-design/icons';
import * as echarts from 'echarts';
import { useNavigate } from 'react-router-dom';
import { api } from '../../api/client';
import { useAuthStore } from '../../stores/authStore';

const { RangePicker } = DatePicker;

export const DashboardPage: React.FC = () => {
  const { dictionaries } = useAuthStore();
  const navigate = useNavigate();

  const [dateRange, setDateRange] = useState<any>(null);
  const [campusId, setCampusId] = useState<number | undefined>();
  const [gradeId, setGradeId] = useState<number | undefined>();
  const [subjectId, setSubjectId] = useState<number | undefined>();

  const [data, setData] = useState<any>(null);
  const [loading, setLoading] = useState(false);

  const [compareModal, setCompareModal] = useState<{ open: boolean; nodeName: string; rows: any[] }>({
    open: false,
    nodeName: '',
    rows: [],
  });

  const trendChartRef = useRef<HTMLDivElement>(null);
  const classPieRef = useRef<HTMLDivElement>(null);
  const campusChartRef = useRef<HTMLDivElement>(null);
  const weakChartRef = useRef<HTMLDivElement>(null);
  const pieChartRef = useRef<HTMLDivElement>(null);

  const load = async () => {
    setLoading(true);
    try {
      const res = await api.getDashboard({
        start_date: dateRange?.[0]?.format('YYYY-MM-DD'),
        end_date: dateRange?.[1]?.format('YYYY-MM-DD'),
        campus_id: campusId,
        grade_id: gradeId,
        subject_id: subjectId,
      });
      setData(res);
    } catch (e: any) {
      message.error(e.message);
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => {
    load();
  }, [campusId, gradeId, subjectId, dateRange]);

  const openCrossCampusCompare = async (nodeId: number, nodeName: string) => {
    try {
      const rows = await api.compareNodeCampuses(nodeId);
      setCompareModal({ open: true, nodeName, rows });
    } catch (e: any) {
      message.error(e.message);
    }
  };

  // 1. Dual Area Line Chart: 近期分班测引流 vs 校内诊断趋势
  useEffect(() => {
    const trend: any[] = data?.daily_trend || [];
    if (!trendChartRef.current || trend.length === 0) return;
    const chart = echarts.init(trendChartRef.current);
    chart.setOption({
      tooltip: { trigger: 'axis' },
      legend: { bottom: 0 },
      grid: { left: 40, right: 20, top: 20, bottom: 38 },
      xAxis: { type: 'category', data: trend.map((t) => t.day.slice(5)), boundaryGap: false },
      yAxis: { type: 'value', minInterval: 1 },
      series: [
        {
          name: '分班测（新生引流）',
          type: 'line',
          smooth: true,
          itemStyle: { color: '#5B33B5' },
          areaStyle: { color: 'rgba(91, 51, 181, 0.16)' },
          data: trend.map((t) => t.placement_count),
        },
        {
          name: '校内试卷诊断（在读）',
          type: 'line',
          smooth: true,
          itemStyle: { color: '#0EA5E9' },
          areaStyle: { color: 'rgba(14, 165, 233, 0.14)' },
          data: trend.map((t) => t.school_exam_count),
        },
      ],
    });
    const onResize = () => chart.resize();
    window.addEventListener('resize', onResize);
    return () => {
      window.removeEventListener('resize', onResize);
      chart.dispose();
    };
  }, [data?.daily_trend]);

  // 2. Donut Chart: 全机构推荐班型占比（指导排班与1对1师资配置）
  useEffect(() => {
    const slices: any[] = data?.class_type_pie || [];
    if (!classPieRef.current || slices.length === 0) return;
    const chart = echarts.init(classPieRef.current);
    chart.setOption({
      tooltip: { trigger: 'item', formatter: '{b}: {c} 人 ({d}%)' },
      legend: { bottom: 0 },
      series: [
        {
          type: 'pie',
          radius: ['44%', '72%'],
          center: ['50%', '44%'],
          itemStyle: { borderRadius: 6, borderColor: '#fff', borderWidth: 2 },
          label: { formatter: '{b}\n{c}人 ({d}%)', fontSize: 11 },
          data: slices.map((s) => ({
            name: s.name,
            value: s.value,
            itemStyle: { color: s.color || '#5B33B5' },
          })),
        },
      ],
    });
    const onResize = () => chart.resize();
    window.addEventListener('resize', onResize);
    return () => {
      window.removeEventListener('resize', onResize);
      chart.dispose();
    };
  }, [data?.class_type_pie]);

  // 3. Stacked Bar: 8大校区诊断量与推荐班型结构
  useEffect(() => {
    const breakdown: any[] = data?.placement_breakdown || [];
    if (!campusChartRef.current || breakdown.length === 0) return;
    const campuses = Array.from(new Set(breakdown.map((b) => b.campus_name)));
    const classTypes = Array.from(new Set(breakdown.map((b) => b.class_type_name)));
    const colorMap: Record<string, string> = {};
    breakdown.forEach((b) => {
      colorMap[b.class_type_name] = b.badge_color || '#5B33B5';
    });

    const chart = echarts.init(campusChartRef.current);
    chart.setOption({
      tooltip: { trigger: 'axis', axisPointer: { type: 'shadow' } },
      legend: { bottom: 0 },
      grid: { left: 36, right: 16, top: 18, bottom: 52 },
      xAxis: {
        type: 'category',
        data: campuses.map((c) => c.replace('学习中心', '')),
        axisLabel: { rotate: 20, fontSize: 11 },
      },
      yAxis: { type: 'value', minInterval: 1 },
      series: classTypes.map((ct) => ({
        name: ct,
        type: 'bar',
        stack: 'total',
        barMaxWidth: 32,
        itemStyle: { color: colorMap[ct] },
        data: campuses.map((cp) => {
          const hit = breakdown.find((b) => b.campus_name === cp && b.class_type_name === ct);
          return hit ? hit.class_count : 0;
        }),
      })),
    });
    const onResize = () => chart.resize();
    window.addEventListener('resize', onResize);
    return () => {
      window.removeEventListener('resize', onResize);
      chart.dispose();
    };
  }, [data?.placement_breakdown]);

  // 4. Horizontal Bar: 薄弱知识点 Top 10 (点击查看8大校区对比)
  useEffect(() => {
    const weakNodes: any[] = data?.weak_nodes || [];
    if (!weakChartRef.current || weakNodes.length === 0) return;
    const chart = echarts.init(weakChartRef.current);
    chart.setOption({
      tooltip: { trigger: 'axis', formatter: '{b}<br/>平均得分率：{c}%（点击查看跨校区对比）' },
      grid: { left: 105, right: 28, top: 12, bottom: 24 },
      xAxis: { type: 'value', max: 100, axisLabel: { formatter: '{value}%' } },
      yAxis: { type: 'category', data: weakNodes.map((n) => n.node_name).reverse(), axisLabel: { fontSize: 11 } },
      series: [
        {
          type: 'bar',
          barMaxWidth: 18,
          data: weakNodes
            .map((n) => ({
              value: n.avg_score_rate,
              nodeId: n.node_id,
              nodeName: n.node_name,
              itemStyle: {
                color: n.avg_score_rate < 60 ? '#EF4444' : n.avg_score_rate < 80 ? '#F59E0B' : '#10B981',
                borderRadius: [0, 4, 4, 0],
              },
            }))
            .reverse(),
        },
      ],
    });
    chart.on('click', (params: any) => {
      if (params?.data?.nodeId) {
        openCrossCampusCompare(params.data.nodeId, params.data.nodeName);
      }
    });
    const onResize = () => chart.resize();
    window.addEventListener('resize', onResize);
    return () => {
      window.removeEventListener('resize', onResize);
      chart.dispose();
    };
  }, [data?.weak_nodes]);

  // 5. Pie Chart: 高频错题知识点分布
  useEffect(() => {
    const slices: any[] = data?.weak_distribution_pie || [];
    if (!pieChartRef.current || slices.length === 0) return;
    const chart = echarts.init(pieChartRef.current);
    chart.setOption({
      tooltip: { trigger: 'item', formatter: '{b}: {c} 题次 ({d}%)' },
      legend: { bottom: 0, type: 'scroll' },
      series: [
        {
          type: 'pie',
          radius: ['36%', '64%'],
          center: ['50%', '43%'],
          itemStyle: { borderRadius: 6, borderColor: '#fff', borderWidth: 2 },
          label: { formatter: '{b}\n{d}%', fontSize: 11 },
          data: slices,
        },
      ],
    });
    const onResize = () => chart.resize();
    window.addEventListener('resize', onResize);
    return () => {
      window.removeEventListener('resize', onResize);
      chart.dispose();
    };
  }, [data?.weak_distribution_pie]);

  const kpi = data?.kpi || {};

  return (
    <div className="space-y-4">
      {/* Filter Bar */}
      <Card size="small" className="shadow-xs border-[#EAE6F7]">
        <Space wrap>
          <RangePicker value={dateRange} onChange={setDateRange} placeholder={['开始日期', '结束日期']} />
          <Select
            allowClear
            style={{ width: 170 }}
            placeholder="全部 8 个学习中心"
            value={campusId}
            onChange={setCampusId}
            options={dictionaries.campuses.map((c) => ({ value: c.id, label: c.name }))}
          />
          <Select
            allowClear
            style={{ width: 120 }}
            placeholder="全部年级"
            value={gradeId}
            onChange={setGradeId}
            options={dictionaries.grades.map((g) => ({ value: g.id, label: g.name }))}
          />
          <Select
            allowClear
            style={{ width: 120 }}
            placeholder="全部科目"
            value={subjectId}
            onChange={setSubjectId}
            options={dictionaries.subjects.map((s) => ({ value: s.id, label: s.name }))}
          />
          <Button type="primary" ghost onClick={load} loading={loading}>
            刷新数据
          </Button>
        </Space>
      </Card>

      {/* Row 1: 6 Core Training-Institution Executive KPIs */}
      <div className="grid grid-cols-2 sm:grid-cols-3 lg:grid-cols-6 gap-3.5">
        <Card size="small" className="shadow-xs border-[#EAE6F7]">
          <Statistic
            title="分班测人次（新生池）"
            value={kpi.placement_count || 0}
            suffix="人"
            valueStyle={{ color: '#5B33B5', fontWeight: 700 }}
          />
        </Card>
        <Card size="small" className="shadow-xs border-[#EAE6F7]">
          <Statistic
            title="校内卷诊断（在读）"
            value={kpi.school_exam_count || 0}
            suffix="人次"
            valueStyle={{ color: '#0EA5E9', fontWeight: 700 }}
          />
        </Card>
        <Card size="small" className="shadow-xs border-[#EAE6F7]">
          <Statistic
            title="全机构平均得分率"
            value={kpi.avg_accuracy_rate || 0}
            suffix="%"
            valueStyle={{ color: (kpi.avg_accuracy_rate || 0) >= 75 ? '#10B981' : '#F59E0B', fontWeight: 700 }}
          />
        </Card>
        <Card size="small" className="shadow-xs border-[#EAE6F7]">
          <Statistic
            title="高潜班型占比（创/实）"
            value={kpi.high_tier_rate || 0}
            suffix="%"
            valueStyle={{ color: '#7C3AED', fontWeight: 700 }}
          />
        </Card>
        <Card size="small" className="shadow-xs border-[#EAE6F7]">
          <Statistic
            title="一对一转化机会"
            value={kpi.one_on_one_count || 0}
            suffix="人"
            valueStyle={{ color: '#D97706', fontWeight: 700 }}
          />
        </Card>
        <Card size="small" className="shadow-xs border-[#EAE6F7]">
          <Statistic
            title={
              <span>
                <DatabaseOutlined className="text-[#5B33B5] mr-1" />
                题库储备 / 命中率
              </span>
            }
            value={kpi.question_bank_total || 0}
            suffix={<span className="text-xs text-slate-400">题 ({kpi.bank_hit_rate || 0}%)</span>}
          />
        </Card>
      </div>

      {/* Row 2: Daily Enrollment Trend + Class-Type Opening Structure */}
      <div className="grid grid-cols-1 lg:grid-cols-12 gap-4">
        <Card
          size="small"
          className="lg:col-span-7 shadow-xs border-[#EAE6F7]"
          title={
            <span>
              <LineChartOutlined className="text-[#5B33B5] mr-1.5" />
              近期测评走势（分班测新生引流 vs 校内卷诊断）
            </span>
          }
        >
          {(data?.daily_trend || []).length > 0 ? (
            <div ref={trendChartRef} className="w-full h-[270px]" />
          ) : (
            <Empty description="暂无测评趋势数据" className="py-12" />
          )}
        </Card>

        <Card
          size="small"
          className="lg:col-span-5 shadow-xs border-[#EAE6F7]"
          title={
            <span>
              <PieChartOutlined className="text-[#7C3AED] mr-1.5" />
              推荐班型整体结构（指导开班排课与师资配置）
            </span>
          }
        >
          {(data?.class_type_pie || []).length > 0 ? (
            <div ref={classPieRef} className="w-full h-[270px]" />
          ) : (
            <Empty description="暂无分班统计数据" className="py-12" />
          )}
        </Card>
      </div>

      {/* Row 3: 8-Campus Structure + Weak Knowledge Points + Wrong Distribution Pie */}
      <div className="grid grid-cols-1 lg:grid-cols-3 gap-4">
        <Card size="small" className="shadow-xs border-[#EAE6F7]" title="各学习中心测评量与分班结构">
          {(data?.placement_breakdown || []).length > 0 ? (
            <div ref={campusChartRef} className="w-full h-[285px]" />
          ) : (
            <Empty description="暂无校区测评数据" className="py-12" />
          )}
        </Card>

        <Card
          size="small"
          className="shadow-xs border-[#EAE6F7]"
          title={
            <span>
              <BarChartOutlined className="text-red-500 mr-1.5" />
              薄弱知识点 Top 10（点柱看各校区对比）
            </span>
          }
        >
          {(data?.weak_nodes || []).length > 0 ? (
            <div ref={weakChartRef} className="w-full h-[285px]" />
          ) : (
            <Empty description="暂无薄弱知识点数据" className="py-12" />
          )}
        </Card>

        <Card size="small" className="shadow-xs border-[#EAE6F7]" title="高频失分知识点分布（扇形图）">
          {(data?.weak_distribution_pie || []).length > 0 ? (
            <div ref={pieChartRef} className="w-full h-[285px]" />
          ) : (
            <Empty description="暂无错题分布数据" className="py-12" />
          )}
        </Card>
      </div>

      {/* Row 4: Institution Operational Tables */}
      <div className="grid grid-cols-1 lg:grid-cols-12 gap-4">
        <Card
          size="small"
          className="lg:col-span-8 shadow-xs border-[#EAE6F7]"
          title={
            <span>
              <TrophyOutlined className="text-amber-500 mr-1.5" />
              机构经营与教研明细分析
            </span>
          }
        >
          <Tabs
            items={[
              {
                key: 'campus-rank',
                label: '8 大校区运营排行',
                children: (
                  <Table
                    rowKey="campus_id"
                    size="small"
                    pagination={false}
                    dataSource={data?.campus_leaderboard || []}
                    columns={[
                      { title: '学习中心', dataIndex: 'campus_name', render: (v) => <span className="font-medium">{v}</span> },
                      { title: '总测评人次', dataIndex: 'total_count', width: 95, render: (v) => <b className="tabular-nums">{v}</b> },
                      { title: '分班测', dataIndex: 'placement_count', width: 80, render: (v) => <Tag color="purple">{v}</Tag> },
                      { title: '校内卷', dataIndex: 'school_exam_count', width: 80, render: (v) => <Tag color="blue">{v}</Tag> },
                      { title: '一对一机会', dataIndex: 'one_on_one_count', width: 95, render: (v) => <Tag color="orange">{v} 人</Tag> },
                      {
                        title: '平均得分率',
                        dataIndex: 'avg_accuracy_rate',
                        width: 140,
                        render: (v) => (
                          <div className="flex items-center gap-2">
                            <Progress percent={v} size="small" showInfo={false} className="w-16 m-0" strokeColor={v >= 75 ? '#10B981' : '#F59E0B'} />
                            <span className="text-xs tabular-nums">{v}%</span>
                          </div>
                        ),
                      },
                    ]}
                  />
                ),
              },
              {
                key: 'grade-subject',
                label: '年级 × 学科生源与均分',
                children: (
                  <Table
                    rowKey={(r: any) => `${r.grade_name}-${r.subject_name}`}
                    size="small"
                    pagination={false}
                    dataSource={data?.grade_subject_matrix || []}
                    columns={[
                      { title: '年级', dataIndex: 'grade_name', width: 100, render: (v) => <Tag color="purple">{v}</Tag> },
                      { title: '学科', dataIndex: 'subject_name', width: 100 },
                      { title: '参测人次', dataIndex: 'total_count', width: 100, render: (v) => <b className="tabular-nums">{v} 人次</b> },
                      {
                        title: '平均得分率',
                        dataIndex: 'avg_accuracy_rate',
                        render: (v) => (
                          <div className="flex items-center gap-2">
                            <Progress percent={v} size="small" showInfo={false} className="w-28 m-0" strokeColor={v >= 75 ? '#10B981' : v >= 60 ? '#F59E0B' : '#EF4444'} />
                            <span className="text-xs font-semibold tabular-nums">{v}%</span>
                          </div>
                        ),
                      },
                    ]}
                  />
                ),
              },
              {
                key: 'wrong',
                label: '全机构高频错题 Top 10',
                children: (
                  <Table
                    rowKey="question_id"
                    size="small"
                    pagination={{ pageSize: 6 }}
                    dataSource={data?.top_wrong_questions || []}
                    columns={[
                      { title: 'ID', dataIndex: 'question_id', width: 65, render: (v) => `#${v}` },
                      { title: '题干摘要', dataIndex: 'stem_md', ellipsis: true },
                      { title: '失分次数', dataIndex: 'wrong_count', width: 90, render: (v) => <Tag color="red">{v}次</Tag> },
                      { title: '平均得分率', dataIndex: 'avg_score_rate', width: 100, render: (v) => `${v}%` },
                    ]}
                  />
                ),
              },
              {
                key: 'health',
                label: (
                  <span>
                    <AlertOutlined className="text-amber-500 mr-1" />
                    题库补题预警
                  </span>
                ),
                children: (
                  <Table
                    rowKey="node_id"
                    size="small"
                    pagination={{ pageSize: 6 }}
                    dataSource={data?.syllabus_health || []}
                    columns={[
                      {
                        title: '大纲知识点',
                        dataIndex: 'node_name',
                        render: (v, r: any) => (
                          <Space>
                            <span className="font-medium">{v}</span>
                            <Tag>{r.class_type_name}</Tag>
                          </Space>
                        ),
                      },
                      { title: '库内题数', dataIndex: 'question_count', width: 90 },
                      {
                        title: '状态',
                        width: 100,
                        render: (_, r: any) =>
                          r.alert_level === 'critical' ? (
                            <Tag color="red">急需MCP补题</Tag>
                          ) : r.alert_level === 'warning' ? (
                            <Tag color="gold">题量偏少</Tag>
                          ) : (
                            <Tag color="green">健康</Tag>
                          ),
                      },
                      {
                        title: '操作',
                        width: 85,
                        render: () => (
                          <Button size="small" type="link" icon={<ArrowRightOutlined />} onClick={() => navigate('/admin/mcp')}>
                            MCP导入
                          </Button>
                        ),
                      },
                    ]}
                  />
                ),
              },
            ]}
          />
        </Card>

        <Card
          size="small"
          className="lg:col-span-4 shadow-xs border-[#EAE6F7]"
          title={
            <span>
              <TeamOutlined className="text-[#5B33B5] mr-1.5" />
              诊断教师工作量排行
            </span>
          }
        >
          <Table
            rowKey="teacher_name"
            size="small"
            pagination={{ pageSize: 8 }}
            dataSource={data?.teacher_by_name || []}
            columns={[
              { title: '教师姓名', dataIndex: 'teacher_name', render: (v) => <span className="font-medium">{v}</span> },
              { title: '分班测', dataIndex: 'diag_count', width: 70, render: (v) => <Tag color="purple">{v}</Tag> },
              { title: '校内卷', dataIndex: 'school_count', width: 70, render: (v) => <Tag color="blue">{v}</Tag> },
              { title: '均分率', dataIndex: 'avg_accuracy_rate', width: 75, render: (v) => <span className="tabular-nums text-xs">{v}%</span> },
            ]}
          />
        </Card>
      </div>

      {/* Cross-Campus Knowledge Point Comparison Modal */}
      <Modal
        open={compareModal.open}
        title={`各学习中心同一知识点掌握度对比：${compareModal.nodeName}`}
        footer={null}
        onCancel={() => setCompareModal({ open: false, nodeName: '', rows: [] })}
      >
        <Table
          rowKey="campus_id"
          size="small"
          pagination={false}
          dataSource={compareModal.rows}
          columns={[
            { title: '学习中心', dataIndex: 'campus_name' },
            { title: '测评样本量', dataIndex: 'sample_count', render: (v) => `${v} 题次` },
            {
              title: '平均得分率',
              dataIndex: 'avg_score_rate',
              render: (v) => <Tag color={v < 60 ? 'red' : v < 80 ? 'gold' : 'green'}>{v}%</Tag>,
            },
          ]}
        />
      </Modal>
    </div>
  );
};
