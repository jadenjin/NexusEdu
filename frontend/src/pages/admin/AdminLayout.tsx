import React, { useEffect, useState } from 'react';
import { Button, Layout, Menu, Space, Tag } from 'antd';
import type { MenuProps } from 'antd';
import {
  ApartmentOutlined,
  ApiOutlined,
  ArrowLeftOutlined,
  BarChartOutlined,
  DatabaseOutlined,
  FileTextOutlined,
  RobotOutlined,
  SettingOutlined,
  SolutionOutlined,
} from '@ant-design/icons';
import { Outlet, useLocation, useNavigate } from 'react-router-dom';
import { useAuthStore } from '../../stores/authStore';
import mascotImg from '../../assets/mascot-384.webp';

const { Header, Sider, Content } = Layout;

const ROUTE_TITLES: Record<string, string> = {
  '/admin/dashboard': '数据统计看板',
  '/admin/syllabus': '课程大纲管理',
  '/admin/questions': '题库管理',
  '/admin/papers': '试卷库管理',
  '/admin/records': '诊断与随堂记录',
  '/admin/settings': '校区与字典配置',
  '/admin/mcp': 'MCP 一键接入配置',
  '/admin/ai-config': '服务端 AI 模型配置',
};

export const AdminLayout: React.FC = () => {
  const [collapsed, setCollapsed] = useState(false);
  const { setRole, loadDictionaries } = useAuthStore();
  const navigate = useNavigate();
  const location = useLocation();

  useEffect(() => {
    setRole('admin');
    loadDictionaries().catch(() => {});
  }, [setRole, loadDictionaries]);

  // Independent modules + clean 2nd-level SubMenu for AI & MCP
  const menuItems: MenuProps['items'] = [
    { key: '/admin/dashboard', icon: <BarChartOutlined />, label: '数据统计看板' },
    { key: '/admin/syllabus', icon: <ApartmentOutlined />, label: '课程大纲管理' },
    { key: '/admin/questions', icon: <DatabaseOutlined />, label: '题库管理' },
    { key: '/admin/papers', icon: <FileTextOutlined />, label: '试卷库管理' },
    { key: '/admin/records', icon: <SolutionOutlined />, label: '诊断与随堂记录' },
    { key: '/admin/settings', icon: <SettingOutlined />, label: '校区与字典配置' },
    {
      key: 'ai-mcp-group',
      icon: <ApiOutlined />,
      label: 'AI 与 MCP 配置',
      children: [
        { key: '/admin/mcp', icon: <ApiOutlined />, label: 'MCP 一键接入' },
        { key: '/admin/ai-config', icon: <RobotOutlined />, label: 'AI 模型配置' },
      ],
    },
  ];

  const activeKey =
    Object.keys(ROUTE_TITLES).find((k) => location.pathname.startsWith(k)) || '/admin/dashboard';

  return (
    <Layout className="min-h-screen">
      <Sider
        collapsible
        collapsed={collapsed}
        onCollapse={setCollapsed}
        width={220}
        className="border-r border-[#EAE6F7] no-print"
        theme="light"
      >
        <div
          className="h-14 flex items-center justify-center px-4 border-b border-slate-100 cursor-pointer"
          onClick={() => navigate('/')}
        >
          <div className="flex items-center gap-2.5 overflow-hidden">
            <img src={mascotImg} alt="星火诊断系统" className="w-8 h-8 object-contain shrink-0 rounded-lg" />
            {!collapsed && (
              <div className="leading-tight truncate">
                <div className="font-bold text-slate-900 text-sm">星火诊断系统</div>
                <div className="text-[11px] text-slate-400">管理员控制台</div>
              </div>
            )}
          </div>
        </div>
        <Menu
          mode="inline"
          selectedKeys={[activeKey]}
          defaultOpenKeys={['ai-mcp-group']}
          items={menuItems}
          onClick={({ key }) => {
            if (key.startsWith('/')) navigate(key);
          }}
          className="border-r-0 pt-2"
        />
      </Sider>

      <Layout>
        <Header className="h-14 px-6 flex items-center justify-between border-b border-[#EAE6F7] leading-none no-print">
          <Space>
            <Button size="small" icon={<ArrowLeftOutlined />} onClick={() => navigate('/hub/admin')}>
              返回诊断入口
            </Button>
            <span className="text-sm font-medium text-slate-700">{ROUTE_TITLES[activeKey]}</span>
          </Space>
          <Space>
            <Tag color="purple" className="m-0">管理员端</Tag>
            <Button size="small" type="link" onClick={() => navigate('/')}>
              切换角色
            </Button>
          </Space>
        </Header>

        <Content className="p-5 overflow-x-hidden">
          <Outlet />
        </Content>
      </Layout>
    </Layout>
  );
};
