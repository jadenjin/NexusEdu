import React from 'react';
import { ConfigProvider, Tabs } from 'antd';
import zhCN from 'antd/locale/zh_CN';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { BrowserRouter, Navigate, Route, Routes } from 'react-router-dom';
import { nexusTheme } from './theme/nexusTheme';
import { RolePortalPage } from './pages/portal/RolePortalPage';
import { RoleHubPage } from './pages/portal/RoleHubPage';
import { SelectPaperPage } from './pages/portal/SelectPaperPage';
import { ScorePaperPage } from './pages/portal/ScorePaperPage';
import { AdminLayout } from './pages/admin/AdminLayout';
import { MCPCenterPage } from './pages/admin/MCPCenterPage';
import { DashboardPage } from './pages/dashboard/DashboardPage';
import { SyllabusPage } from './pages/syllabus/SyllabusPage';
import { PapersPage } from './pages/papers/PapersPage';
import { DiagnosticListPage } from './pages/diagnostic/DiagnosticListPage';
import { DiagnosticReportPage } from './pages/diagnostic/DiagnosticReportPage';
import { QuizListPage } from './pages/quiz/QuizListPage';
import { QuizCreatePage } from './pages/quiz/QuizCreatePage';
import { QuizReportPage } from './pages/quiz/QuizReportPage';
import { SettingsPage } from './pages/settings/SettingsPage';
import { AISettingsPanel } from './pages/settings/AISettingsPanel';

const queryClient = new QueryClient();

const AdminRecordsPage: React.FC = () => (
  <Tabs
    items={[
      { key: 'diag', label: '分班测与校内试卷诊断记录', children: <DiagnosticListPage embedded /> },
      { key: 'quiz', label: '随堂测验记录', children: <QuizListPage embedded /> },
    ]}
  />
);

export const App: React.FC = () => {
  return (
    <ConfigProvider theme={nexusTheme} locale={zhCN}>
      <QueryClientProvider client={queryClient}>
        <BrowserRouter>
          <Routes>
            {/* Passwordless Role Entry & Spark-style Diagnostic Flow */}
            <Route path="/" element={<RolePortalPage />} />
            <Route path="/hub/:role" element={<RoleHubPage />} />
            <Route path="/select/:role/:kind" element={<SelectPaperPage />} />
            <Route path="/score/:paperId" element={<ScorePaperPage />} />

            {/* Diagnostic & Quiz Standalone Flows (Teacher / Consultant / Admin) */}
            <Route path="/diagnostics" element={<DiagnosticListPage />} />
            <Route path="/diagnostics/:id/report" element={<DiagnosticReportPage />} />
            <Route path="/quizzes" element={<QuizListPage />} />
            <Route path="/quizzes/new" element={<QuizCreatePage />} />
            <Route path="/quizzes/:id/report" element={<QuizReportPage />} />

            {/* Admin Independent Console */}
            <Route path="/admin" element={<AdminLayout />}>
              <Route index element={<Navigate to="/admin/dashboard" replace />} />
              <Route path="dashboard" element={<DashboardPage />} />
              <Route path="syllabus" element={<SyllabusPage mode="syllabus" />} />
              <Route path="questions" element={<SyllabusPage mode="questions" />} />
              <Route path="papers" element={<PapersPage />} />
              <Route path="records" element={<AdminRecordsPage />} />
              <Route path="settings" element={<SettingsPage />} />
              <Route path="mcp" element={<MCPCenterPage />} />
              <Route path="ai-config" element={<AISettingsPanel />} />
            </Route>

            {/* Legacy redirects */}
            <Route path="/login" element={<Navigate to="/" replace />} />
            <Route path="/dashboard" element={<Navigate to="/admin/dashboard" replace />} />
            <Route path="/papers" element={<Navigate to="/admin/papers" replace />} />
            <Route path="/syllabus" element={<Navigate to="/admin/syllabus" replace />} />
            <Route path="/ai-settings" element={<Navigate to="/admin/ai-config" replace />} />
            <Route path="*" element={<Navigate to="/" replace />} />
          </Routes>
        </BrowserRouter>
      </QueryClientProvider>
    </ConfigProvider>
  );
};

export default App;
