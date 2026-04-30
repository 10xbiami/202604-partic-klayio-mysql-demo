import { useState } from 'react'
import Badge from '../../components/ui/Badge'
import Loader from '../../components/ui/Loader'
import Notice from '../../components/ui/Notice'
import PageHeader from '../../components/ui/PageHeader'
import SearchInput from '../../components/ui/SearchInput'
import Table from '../../components/ui/Table'
import { duration, formatDate } from '../../utils/format'
import { useOverviewData } from './useOverviewData'

export default function RecentRunsPage() {
  const [search, setSearch] = useState('')
  const [statusFilter, setStatusFilter] = useState('all')
  const [expanded, setExpanded] = useState('')
  const data = useOverviewData()
  const filtered = data.runs.filter(run => {
    if (search && !`${run.pipelineName} ${run.projectName} ${run.environmentName}`.toLowerCase().includes(search.toLowerCase())) return false
    if (statusFilter !== 'all' && run.statusGroup !== statusFilter) return false
    return true
  })
  const columns = [
    { key: 'pipelineName', label: 'Pipeline', render: value => <strong>{value}</strong> },
    { key: 'status', label: 'Status', render: (_, run) => <Badge variant={run.statusGroup === 'failed' ? 'failed' : run.statusGroup === 'running' ? 'running' : 'success'}>{run.status}</Badge> },
    { key: 'sync_type', label: 'Mode', render: value => <span className="mode-pill">{value || '-'}</span> },
    { key: 'projectName', label: 'Project' },
    { key: 'environmentName', label: 'Environment', render: value => value || '-' },
    { key: 'rowsSynced', label: 'Rows' },
    { key: 'createdAt', label: 'Started', render: value => formatDate(value) },
  ]

  return (
    <div className="overview-page">
      <PageHeader title="Recent Runs" subtitle={`Pipeline executions for ${data.contextLabel}`} />
      <div className="overview-content">
        {data.loading ? <Loader label="Loading runs" /> : null}
        {data.error ? <Notice tone="danger">{data.error}</Notice> : null}
        <div className="runs-toolbar">
          <SearchInput value={search} onChange={setSearch} placeholder="Search pipelines..." style={{ width: 280 }} />
          <div className="pill-filters compact">
            {['all', 'done', 'running', 'failed'].map(status => <button key={status} className={statusFilter === status ? 'active' : ''} onClick={() => setStatusFilter(status)}>{status === 'all' ? 'All Status' : status}</button>)}
          </div>
          <span>{filtered.length} runs</span>
        </div>
        <section className="overview-card table-card">
          <Table columns={columns} rows={filtered} onRowClick={row => setExpanded(expanded === row.id ? '' : row.id)} />
          {!filtered.length ? <div className="empty-inline">No runs match this filter.</div> : null}
        </section>
        {expanded ? (
          <section className="overview-card run-expanded">
            <h2>Run Details - {expanded}</h2>
            {filtered.filter(run => run.id === expanded).map(run => (
              <div className="key-grid" key={run.id}>
                <div><span>Status</span><strong>{run.status}</strong></div>
                <div><span>Duration</span><strong>{duration(run.started_at, run.completed_at)}</strong></div>
                <div><span>Profiles</span><strong>{run.total_profiles ?? '-'}</strong></div>
                <div><span>Upserted</span><strong>{run.total_upserted ?? '-'}</strong></div>
                <div className="span-2"><span>Error</span><strong>{run.error_message || 'No error returned.'}</strong></div>
              </div>
            ))}
          </section>
        ) : null}
      </div>
    </div>
  )
}
