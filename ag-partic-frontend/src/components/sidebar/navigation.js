import {
  Activity,
  AlertCircle,
  BarChart3,
  Bell,
  Boxes,
  CheckCircle,
  Clock,
  Database,
  FileText,
  FolderOpen,
  Gauge,
  GitBranch,
  GitCommit,
  Globe,
  HeartPulse,
  History,
  Key,
  KeyRound,
  LayoutDashboard,
  Lock,
  MessageSquare,
  Monitor,
  Plug,
  Rocket,
  ScrollText,
  Search,
  Server,
  ShieldCheck,
  Table2,
  Target,
  TestTube,
  Timer,
  UserCheck,
  Webhook,
  Zap,
} from 'lucide-react'

export function buildSidebarNav({ hierarchy, scope }) {
  const base = scope.workspaceId && scope.projectId ? hierarchy.projectPath(scope.workspaceId, scope.projectId) : ''
  const projectsPath = scope.workspaceId ? hierarchy.workspacePath(scope.workspaceId) : '/workspaces'

  const overviewNav = {
    group: 'Overview',
    items: [
      { label: 'Dashboard', icon: LayoutDashboard, path: '/overview/dashboard' },
      { label: 'Activity Feed', icon: Activity, path: '/overview/activity' },
      { label: 'System Health', icon: HeartPulse, path: '/overview/health' },
      { label: 'Recent Runs', icon: History, path: '/overview/runs' },
    ],
  }

  const particEntries = [
    { label: 'Workspaces', icon: Boxes, path: '/workspaces', end: true },
    ...(scope.workspaceId ? [{ label: 'Projects', icon: FolderOpen, path: projectsPath, end: true }] : []),
    ...(base ? [
      { label: 'Project Dashboard', icon: Database, path: base, end: true },
      { label: 'Environments', icon: Server, path: `${base}/environments` },
      { label: 'Connections', icon: Plug, path: `${base}/connections` },
      { label: 'Deployments', icon: Rocket, path: `${base}/deployments` },
      { label: 'Runs', icon: Activity, path: `${base}/runs` },
      { label: 'Pipelines', icon: GitBranch, path: `${base}/pipelines` },
      { label: 'Users & Teams', icon: UserCheck, path: `${base}/users` },
      { label: 'Roles & Permissions', icon: ShieldCheck, path: `${base}/roles` },
      {
        group: 'Integrations',
        icon: Plug,
        entries: [
          { label: 'Transformation Library', icon: Zap, path: `${base}/transformations` },
          { label: 'Credentials', icon: Key, path: `${base}/credentials` },
          { label: 'Secrets', icon: Lock, path: `${base}/secrets` },
          { label: 'Healthchecks & Alerts', icon: AlertCircle, path: `${base}/healthchecks`, badge: '3' },
        ],
      },
    ] : []),
  ]

  const nav = [
    overviewNav,
    {
      group: 'Partic',
      entries: particEntries,
    },
  ]

  if (!base) return nav

  nav.push({
    group: 'Pipelines',
    entries: [
      {
        group: 'Build (Chat + Visual)',
        icon: MessageSquare,
        path: `${base}/build`,
        entries: [
          { label: 'Sources', icon: Database, path: `${base}/build/sources` },
          { label: 'Schemas', icon: Table2, path: `${base}/build/schemas` },
          { label: 'Transformations', icon: Zap, path: `${base}/build/transformations` },
          { label: 'Destinations', icon: Target, path: `${base}/build/destinations` },
          { label: 'Lookups', icon: Search, path: `${base}/build/lookups` },
          { label: 'Data Quality Rules', icon: ShieldCheck, path: `${base}/build/dq-rules` },
          { label: 'Webhooks', icon: Webhook, path: `${base}/build/webhooks` },
        ],
      },
      {
        group: 'Run',
        icon: Rocket,
        entries: [
          { label: 'Deployments', icon: Rocket, path: `${base}/deployments` },
          { label: 'Schedules', icon: Clock, path: `${base}/run/schedules` },
          { label: 'Tests', icon: TestTube, path: `${base}/run/tests` },
          { label: 'Execution Logs', icon: ScrollText, path: `${base}/run/logs` },
          { label: 'Run History', icon: BarChart3, path: `${base}/runs` },
          { label: 'SLA Policies', icon: Timer, path: `${base}/run/sla` },
        ],
      },
      {
        group: 'Publish',
        icon: Globe,
        entries: [
          { label: 'API Endpoints', icon: Globe, path: `${base}/publish/api-endpoints` },
          { label: 'Authentication', icon: KeyRound, path: `${base}/publish/authentication` },
          { label: 'Versions', icon: GitBranch, path: `${base}/publish/versions` },
          { label: 'Usage & Quotas', icon: Gauge, path: `${base}/publish/usage` },
          { label: 'Monitoring', icon: Monitor, path: `${base}/monitoring/monitor` },
          { label: 'Health Status', icon: HeartPulse, path: `${base}/monitoring/status` },
        ],
      },
      {
        group: 'Monitor',
        icon: Monitor,
        entries: [
          { label: 'Health Check & Alerts', icon: Bell, path: `${base}/monitoring/alerts`, badge: '2' },
          { label: 'SLA Compliance', icon: CheckCircle, path: `${base}/monitoring/sla` },
          { label: 'Logs', icon: FileText, path: `${base}/monitoring/logs` },
          { label: 'Change History', icon: GitCommit, path: `${base}/monitoring/changes` },
          { label: 'Access Reviews', icon: UserCheck, path: `${base}/monitoring/access-reviews` },
        ],
      },
    ],
  })

  return nav
}
