import { useState } from 'react'
import { Activity, AlertCircle, CheckCircle, GitBranch, Plug, Rocket } from 'lucide-react'
import Loader from '../../components/ui/Loader'
import Notice from '../../components/ui/Notice'
import PageHeader from '../../components/ui/PageHeader'
import { timeAgo } from '../../utils/format'
import { useOverviewData } from './useOverviewData'

const iconConfig = {
  run: { icon: Activity, color: '#0071e3', label: 'Run' },
  alert: { icon: AlertCircle, color: '#ff3b30', label: 'Alert' },
  connection: { icon: Plug, color: '#5856d6', label: 'Connection' },
  deployment: { icon: Rocket, color: '#34c759', label: 'Deployment' },
  project: { icon: GitBranch, color: '#0071e3', label: 'Project' },
  workspace: { icon: CheckCircle, color: '#34c759', label: 'Workspace' },
}

export default function ActivityFeedPage() {
  const [filter, setFilter] = useState('all')
  const data = useOverviewData()
  const filters = [
    { id: 'all', label: 'All Events' },
    { id: 'run', label: 'Runs' },
    { id: 'alert', label: 'Alerts' },
    { id: 'connection', label: 'Connections' },
  ]
  const events = data.events.filter(event => filter === 'all' || event.type === filter || (filter === 'run' && event.type === 'deployment'))

  return (
    <div className="overview-page">
      <PageHeader title="Activity Feed" subtitle={`Real-time backend-derived events for ${data.contextLabel}`} />
      <div className="overview-content">
        {data.loading ? <Loader label="Loading activity" /> : null}
        {data.error ? <Notice tone="danger">{data.error}</Notice> : null}
        <div className="pill-filters">
          {filters.map(item => <button key={item.id} className={filter === item.id ? 'active' : ''} onClick={() => setFilter(item.id)}>{item.label}</button>)}
        </div>
        <section className="activity-feed-card">
          {events.map(event => {
            const config = iconConfig[event.type] || iconConfig.run
            const Icon = config.icon
            return (
              <div className="activity-row" key={event.id}>
                <div className={`activity-avatar ${event.actor === 'System' ? 'system' : ''}`}>{event.actor === 'System' ? <Activity size={14} /> : event.actor.slice(0, 2).toUpperCase()}</div>
                <div className="activity-main">
                  <div className="activity-kind" style={{ color: config.color }}>
                    <span style={{ background: `${config.color}15` }}><Icon size={14} /></span>
                    {config.label}
                  </div>
                  <p><strong>{event.actor}</strong> {event.message}</p>
                </div>
                <time>{timeAgo(event.ts)}</time>
              </div>
            )
          })}
          {!events.length ? <div className="empty-inline">No activity for this filter yet.</div> : null}
        </section>
      </div>
    </div>
  )
}
