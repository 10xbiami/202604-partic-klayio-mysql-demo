import Badge from '../../components/ui/Badge'
import Loader from '../../components/ui/Loader'
import Notice from '../../components/ui/Notice'
import PageHeader from '../../components/ui/PageHeader'
import StatusDot from '../../components/ui/StatusDot'
import { timeAgo } from '../../utils/format'
import { useOverviewData } from './useOverviewData'

function StatCard({ label, value, tone = 'info' }) {
  const colors = { success: '#34c759', warning: '#ff9500', failed: '#ff3b30', info: '#0071e3' }
  const color = colors[tone] || colors.info
  return (
    <div className="health-stat-card">
      <span>{label}</span>
      <strong><i style={{ background: color }} />{value}</strong>
    </div>
  )
}

function statusLabel(status) {
  if (status === 'healthy') return 'Healthy'
  if (status === 'degraded') return 'Degraded'
  return 'Needs attention'
}

export default function SystemHealthPage() {
  const data = useOverviewData()
  const affectedPipelines = data.pipelines.length

  return (
    <div className="overview-page">
      <PageHeader title="System Health" subtitle={`Connector and credential health for ${data.contextLabel}`} />
      <div className="overview-content">
        {data.loading ? <Loader label="Loading system health" /> : null}
        {data.error ? <Notice tone="danger">{data.error}</Notice> : null}
        <div className="health-stat-grid">
          <StatCard label="Connectors" value={data.healthSummary.total} />
          <StatCard label="Healthy" value={data.healthSummary.healthy} tone="success" />
          <StatCard label="Degraded" value={data.healthSummary.degraded} tone="warning" />
          <StatCard label="Needs attention" value={data.healthSummary.failed} tone="failed" />
        </div>

        <section className="overview-card table-card">
          <div className="card-head">
            <div>
              <h2>Connector Health</h2>
              <p>{affectedPipelines} pipelines and {data.environments.length} environments in this scope</p>
            </div>
            <Badge variant={data.healthSummary.failed ? 'failed' : data.healthSummary.degraded ? 'warning' : 'success'}>
              {data.healthSummary.failed ? `${data.healthSummary.failed} failing` : data.healthSummary.degraded ? `${data.healthSummary.degraded} degraded` : 'All healthy'}
            </Badge>
          </div>
          <table>
            <thead>
              <tr><th>Credential</th><th>Auth</th><th>Status</th><th>Project</th><th>Environment</th><th>MySQL</th><th>Last check</th><th>Details</th></tr>
            </thead>
            <tbody>
              {data.connections.map(connection => (
                <tr key={connection.id}>
                  <td>
                    <div className="connector-cell">
                      <span>{connection.name.slice(0, 2).toUpperCase()}</span>
                      <strong>{connection.name}</strong>
                    </div>
                  </td>
                  <td>{connection.authType}</td>
                  <td><span className="status-cell"><StatusDot status={connection.status} /><Badge variant={connection.status === 'healthy' ? 'success' : connection.status === 'degraded' ? 'warning' : 'failed'}>{statusLabel(connection.status)}</Badge></span></td>
                  <td>{connection.projectName}</td>
                  <td>{connection.environmentName}</td>
                  <td>{connection.mysqlDatabase}</td>
                  <td>{timeAgo(connection.createdAt)}</td>
                  <td>{connection.status === 'healthy' ? 'Credential available for deployments.' : 'Review or reconnect this credential.'}</td>
                </tr>
              ))}
            </tbody>
          </table>
          {!data.connections.length ? <div className="empty-inline">No credentials returned by the backend for this scope.</div> : null}
        </section>
      </div>
    </div>
  )
}
