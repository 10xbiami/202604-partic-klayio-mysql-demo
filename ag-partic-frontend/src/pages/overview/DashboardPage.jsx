import { Bar, BarChart, Cell, Pie, PieChart, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts'
import { ArrowUpRight, CheckCircle, GitBranch, TrendingUp } from 'lucide-react'
import { useNavigate } from 'react-router-dom'
import Badge from '../../components/ui/Badge'
import Button from '../../components/ui/Button'
import Loader from '../../components/ui/Loader'
import Notice from '../../components/ui/Notice'
import StatusDot from '../../components/ui/StatusDot'
import { duration, formatDate } from '../../utils/format'
import { useOverviewData } from './useOverviewData'

function compactNumber(value) {
  if (value >= 1000000) return `${(value / 1000000).toFixed(1)}M`
  if (value >= 1000) return `${(value / 1000).toFixed(1)}K`
  return value
}

function KpiCard({ label, value, change, icon: Icon, color }) {
  return (
    <div className="kpi-card">
      <div className="kpi-card-head">
        <span>{label}</span>
        <div style={{ background: `${color}15`, color }}><Icon size={16} /></div>
      </div>
      <strong>{value}</strong>
      <small>{change}</small>
    </div>
  )
}

function dayLabel(date) {
  return new Intl.DateTimeFormat(undefined, { month: 'short', day: 'numeric' }).format(date)
}

function chartData(runs) {
  return Array.from({ length: 10 }, (_, index) => {
    const date = new Date()
    date.setDate(date.getDate() - (9 - index))
    const key = date.toISOString().slice(0, 10)
    const dayRuns = runs.filter(run => String(run.createdAt || '').slice(0, 10) === key)
    return {
      date: dayLabel(date),
      runs: dayRuns.filter(run => run.statusGroup !== 'failed').length,
      failed: dayRuns.filter(run => run.statusGroup === 'failed').length,
    }
  })
}

export default function DashboardPage() {
  const navigate = useNavigate()
  const data = useOverviewData()
  const completedRuns = data.runs.filter(run => run.statusGroup !== 'running')
  const successfulRuns = completedRuns.filter(run => run.statusGroup === 'done')
  const failedRuns = data.runs.filter(run => run.statusGroup === 'failed')
  const runningRuns = data.runs.filter(run => run.statusGroup === 'running')
  const rowsSynced = data.runs.reduce((sum, run) => sum + run.rowsSynced, 0)
  const successRate = completedRuns.length ? Math.round((successfulRuns.length / completedRuns.length) * 1000) / 10 : 100
  const statusData = [
    { name: 'Active', value: data.pipelines.length, color: '#0071e3' },
    { name: 'Healthy connections', value: data.healthSummary.healthy, color: '#34c759' },
    { name: 'Degraded', value: data.healthSummary.degraded, color: '#ff9500' },
    { name: 'Needs attention', value: data.healthSummary.failed + failedRuns.length, color: '#ff3b30' },
  ]
  const primaryActionPath = data.scope.projectId
    ? `/workspaces/${data.scope.workspaceId}/projects/${data.scope.projectId}/runs`
    : data.scope.workspaceId
      ? `/workspaces/${data.scope.workspaceId}/projects`
      : '/workspaces'

  return (
    <div className="overview-page">
      <div className="overview-hero">
        <div>
          <div className="eyebrow">Overview</div>
          <h1 className="text-page-title">Dashboard</h1>
          <p>{data.contextLabel}</p>
        </div>
        <div className="page-header-actions">
          <Button size="small" onClick={() => navigate(primaryActionPath)}>{data.scope.projectId ? 'Open Runs' : 'Choose Project'}</Button>
        </div>
      </div>

      <div className="overview-content">
        {data.loading ? <Loader label="Loading overview" /> : null}
        {data.error ? <Notice tone="danger">{data.error}</Notice> : null}
        <div className="kpi-grid">
          <KpiCard label="Active Pipelines" value={data.pipelines.length} change={`${runningRuns.length} runs active`} icon={GitBranch} color="#0071e3" />
          <KpiCard label="Recent Runs" value={data.runs.length} change={`${failedRuns.length} failed`} icon={TrendingUp} color="#34c759" />
          <KpiCard label="Success Rate" value={`${successRate}%`} change={`${completedRuns.length} completed`} icon={CheckCircle} color="#ff9500" />
          <KpiCard label="Rows Synced" value={compactNumber(rowsSynced)} change={`${data.deployments.length} deployments`} icon={ArrowUpRight} color="#5856d6" />
        </div>

        <div className="overview-chart-grid">
          <section className="overview-card">
            <div className="card-head">
              <div>
                <h2>Runs Over Time</h2>
                <p>Last 10 days</p>
              </div>
              <div className="chart-legend">
                <span><i style={{ background: '#0071e3' }} /> Successful</span>
                <span><i style={{ background: '#ff3b30' }} /> Failed</span>
              </div>
            </div>
            <ResponsiveContainer width="100%" height={190}>
              <BarChart data={chartData(data.runs)} barSize={14}>
                <XAxis dataKey="date" tick={{ fontSize: 11, fill: 'rgba(0,0,0,0.4)' }} axisLine={false} tickLine={false} />
                <YAxis tick={{ fontSize: 11, fill: 'rgba(0,0,0,0.4)' }} axisLine={false} tickLine={false} width={24} allowDecimals={false} />
                <Tooltip contentStyle={{ background: '#fff', border: '1px solid rgba(0,0,0,0.08)', borderRadius: 8, fontSize: 12 }} />
                <Bar dataKey="runs" fill="#0071e3" radius={[3, 3, 0, 0]} />
                <Bar dataKey="failed" fill="#ff3b30" radius={[3, 3, 0, 0]} />
              </BarChart>
            </ResponsiveContainer>
          </section>

          <section className="overview-card">
            <div className="card-head">
              <div>
                <h2>Backend Status</h2>
                <p>Pipeline and credential health</p>
              </div>
            </div>
            <ResponsiveContainer width="100%" height={150}>
              <PieChart>
                <Pie data={statusData} cx="50%" cy="50%" innerRadius={42} outerRadius={64} paddingAngle={3} dataKey="value">
                  {statusData.map(item => <Cell key={item.name} fill={item.color} />)}
                </Pie>
                <Tooltip contentStyle={{ background: '#fff', border: '1px solid rgba(0,0,0,0.08)', borderRadius: 8, fontSize: 12 }} />
              </PieChart>
            </ResponsiveContainer>
            <div className="status-list">
              {statusData.map(item => <span key={item.name}><i style={{ background: item.color }} />{item.name}<strong>{item.value}</strong></span>)}
            </div>
          </section>
        </div>

        <section className="overview-card table-card">
          <div className="card-head">
            <h2>Recent Runs</h2>
            <Button variant="ghost" size="small" onClick={() => navigate('/overview/runs')}>View all</Button>
          </div>
          <table>
            <thead><tr><th>Pipeline</th><th>Status</th><th>Type</th><th>Rows</th><th>Duration</th><th>Started</th></tr></thead>
            <tbody>
              {data.runs.slice(0, 8).map(run => (
                <tr key={run.id}>
                  <td>{run.pipelineName}</td>
                  <td><Badge variant={run.statusGroup === 'failed' ? 'failed' : run.statusGroup === 'running' ? 'running' : 'success'}>{run.status}</Badge></td>
                  <td>{run.sync_type || '-'}</td>
                  <td>{run.rowsSynced || '-'}</td>
                  <td>{duration(run.started_at, run.completed_at)}</td>
                  <td>{formatDate(run.createdAt)}</td>
                </tr>
              ))}
            </tbody>
          </table>
          {!data.runs.length ? <div className="empty-inline">No backend runs returned for this scope.</div> : null}
        </section>

        <section className="overview-card">
          <div className="card-head">
            <h2>System Health</h2>
            <Button variant="ghost" size="small" onClick={() => navigate('/overview/health')}>Details</Button>
          </div>
          <div className="health-strip">
            {data.connections.slice(0, 6).map(connection => (
              <div key={connection.id}>
                <span><StatusDot status={connection.status} />{connection.name}</span>
                <Badge variant={connection.status === 'healthy' ? 'success' : connection.status === 'degraded' ? 'warning' : 'failed'}>{connection.status}</Badge>
              </div>
            ))}
            {!data.connections.length ? <div className="empty-inline">No environment credentials returned yet.</div> : null}
          </div>
        </section>
      </div>
    </div>
  )
}
