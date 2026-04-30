import { Navigate, Route, Routes } from 'react-router-dom'
import ProtectedRoute from './components/routing/ProtectedRoute'
import { AppSessionProvider } from './context/AppSessionContext'
import { HierarchyProvider } from './context/HierarchyContext'
import RootLayout from './layouts/RootLayout'
import ActivityFeedPage from './pages/overview/ActivityFeedPage'
import DashboardPage from './pages/overview/DashboardPage'
import RecentRunsPage from './pages/overview/RecentRunsPage'
import SystemHealthPage from './pages/overview/SystemHealthPage'
import LoginPage from './pages/auth/LoginPage'
import ComingSoonPage from './pages/workspaces/ComingSoonPage'
import ConnectionsPage from './pages/workspaces/ConnectionsPage'
import DeploymentsPage from './pages/workspaces/DeploymentsPage'
import EnvironmentsPage from './pages/workspaces/EnvironmentsPage'
import OAuthCallbackPage from './pages/workspaces/OAuthCallbackPage'
import ProjectDashboard from './pages/workspaces/ProjectDashboard'
import ProjectLayout from './pages/workspaces/ProjectLayout'
import ProjectsPage from './pages/workspaces/ProjectsPage'
import RunDetailPage from './pages/workspaces/RunDetailPage'
import RunsPage from './pages/workspaces/RunsPage'
import WorkspacesPage from './pages/workspaces/WorkspacesPage'

const comingSoonRoutes = [
  { path: 'pipelines', title: 'Pipelines', section: 'Partic' },
  { path: 'users', title: 'Users & Teams', section: 'Partic' },
  { path: 'roles', title: 'Roles & Permissions', section: 'Partic' },
  { path: 'transformations', title: 'Transformation Library', section: 'Integrations' },
  { path: 'credentials', title: 'Credentials', section: 'Integrations' },
  { path: 'secrets', title: 'Secrets', section: 'Integrations' },
  { path: 'healthchecks', title: 'Healthchecks & Alerts', section: 'Integrations' },
  { path: 'build', title: 'Build', section: 'Pipelines' },
  { path: 'build/sources', title: 'Sources', section: 'Build' },
  { path: 'build/schemas', title: 'Schemas', section: 'Build' },
  { path: 'build/transformations', title: 'Transformations', section: 'Build' },
  { path: 'build/destinations', title: 'Destinations', section: 'Build' },
  { path: 'build/lookups', title: 'Lookups', section: 'Build' },
  { path: 'build/dq-rules', title: 'Data Quality Rules', section: 'Build' },
  { path: 'build/webhooks', title: 'Webhooks', section: 'Build' },
  { path: 'run/schedules', title: 'Schedules', section: 'Run' },
  { path: 'run/tests', title: 'Tests', section: 'Run' },
  { path: 'run/logs', title: 'Execution Logs', section: 'Run' },
  { path: 'run/sla', title: 'SLA Policies', section: 'Run' },
  { path: 'publish/api-endpoints', title: 'API Endpoints', section: 'Publish' },
  { path: 'publish/authentication', title: 'Authentication', section: 'Publish' },
  { path: 'publish/versions', title: 'Versions', section: 'Publish' },
  { path: 'publish/usage', title: 'Usage & Quotas', section: 'Publish' },
  { path: 'monitoring/status', title: 'Health Status', section: 'Monitoring' },
  { path: 'monitoring/monitor', title: 'Monitoring', section: 'Monitoring' },
  { path: 'monitoring/alerts', title: 'Health Check & Alerts', section: 'Monitoring' },
  { path: 'monitoring/sla', title: 'SLA Compliance', section: 'Monitoring' },
  { path: 'monitoring/logs', title: 'Logs', section: 'Monitoring' },
  { path: 'monitoring/changes', title: 'Change History', section: 'Monitoring' },
  { path: 'monitoring/access-reviews', title: 'Access Reviews', section: 'Monitoring' },
]

export default function App() {
  return (
    <HierarchyProvider>
      <AppSessionProvider>
        <Routes>
          <Route path="/login" element={<LoginPage />} />
          <Route path="/integrations/klaviyo/callback" element={<OAuthCallbackPage />} />
          <Route element={<ProtectedRoute />}>
            <Route element={<RootLayout />}>
              <Route index element={<Navigate to="/workspaces" replace />} />
              <Route path="/overview/dashboard" element={<DashboardPage />} />
              <Route path="/overview/activity" element={<ActivityFeedPage />} />
              <Route path="/overview/health" element={<SystemHealthPage />} />
              <Route path="/overview/runs" element={<RecentRunsPage />} />
              <Route path="/workspaces" element={<WorkspacesPage />} />
              <Route path="/workspaces/:workspaceId/projects" element={<ProjectsPage />} />
              <Route path="/workspaces/:workspaceId/projects/:projectId" element={<ProjectLayout />}>
                <Route index element={<ProjectDashboard />} />
                <Route path="environments" element={<EnvironmentsPage />} />
                <Route path="connections" element={<ConnectionsPage />} />
                <Route path="deployments" element={<DeploymentsPage />} />
                <Route path="runs" element={<RunsPage />} />
                <Route path="runs/:runId" element={<RunDetailPage />} />
                <Route path="run/deployments" element={<DeploymentsPage />} />
                <Route path="run/history" element={<RunsPage />} />
                {comingSoonRoutes.map(route => (
                  <Route
                    key={route.path}
                    path={route.path}
                    element={<ComingSoonPage title={route.title} section={route.section} />}
                  />
                ))}
              </Route>
            </Route>
          </Route>
          <Route path="*" element={<Navigate to="/workspaces" replace />} />
        </Routes>
      </AppSessionProvider>
    </HierarchyProvider>
  )
}
