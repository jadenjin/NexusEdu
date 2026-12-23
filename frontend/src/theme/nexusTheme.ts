import type { ThemeConfig } from 'antd';

export const nexusTheme: ThemeConfig = {
  token: {
    colorPrimary: '#5B33B5',
    colorLink: '#5B33B5',
    colorSuccess: '#10B981',
    colorWarning: '#F59E0B',
    colorError: '#EF4444',
    colorBgLayout: '#F6F4FE',
    borderRadius: 10,
    fontFamily: 'Inter, -apple-system, "PingFang SC", "Microsoft YaHei", sans-serif',
  },
  components: {
    Layout: {
      siderBg: '#FFFFFF',
      headerBg: '#FFFFFF',
    },
    Card: {
      borderRadiusLG: 14,
    },
    Table: {
      headerBg: '#F8F7FC',
    },
  },
};
