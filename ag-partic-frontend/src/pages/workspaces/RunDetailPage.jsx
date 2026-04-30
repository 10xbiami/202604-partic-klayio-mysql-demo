import { useEffect, useState } from 'react'
import { useOutletContext, useParams } from 'react-router-dom'
import { RefreshCcw } from 'lucide-react'
import Badge from '../../components/ui/Badge'
import Button from '../../components/ui/Button'
import Loader from '../../components/ui/Loader'
import Metric from '../../components/ui/Metric'
import Notice from '../../components/ui/Notice'
import { useAppSession } from '../../context/AppSessionContext'
import { duration, formatDate, isRunActive, runProgress, statusTone } from '../../utils/format'

export default function RunDetailPage() {
  const { api } = useAppSession()
  const { projectId } = useOutletContext()
  const { runId } = useParams()
  const [run, setRun] = useState(null)
  const [error, setError] = useState('')

  const refresh = async () => {
    const row = await api.run(projectId, runId)
    setRun(row)
    return row
  }

  useEffect(() => {
    let active = true
    let timer
    const poll = async () => {
      try {
        const row = await api.run(projectId, runId)
        if (!active) return
        setRun(row)
        if (isRunActive(row?.status)) timer = window.setTimeout(poll, 4000)
      } catch (err) {
        if (active) setError(err.message)
      }
    }
    poll()
    return () => {
      active = false
      if (timer) window.clearTimeout(timer)
    }
  }, [projectId, runId])

  if (error) return <Notice tone="danger">{error}</Notice>
  if (!run) return <Loader label="Loading run" />

  const progress = runProgress(run)
  const indeterminate = progress === null

  return (
    <div className="stack">
      <div className="panel">
        <div className="detail-head">
          <div>
            <div className="eyebrow">Run detail</div>
            <h2>{run.id || run.run_id || runId}</h2>
          </div>
          <Badge tone={statusTone(run.status)}>{run.status || 'unknown'}</Badge>
        </div>
        <div className={`progress${indeterminate ? ' indeterminate' : ''}`}>
          {!indeterminate && <span style={{ width: `${progress}%` }} />}
        </div>
        <div className="metric-grid small">
          <Metric label="Sync type" value={run.sync_type || '-'} />
          <Metric label="Profiles" value={run.total_profiles ?? '-'} />
          {/* <Metric label="Upserted" value={run.total_upserted ?? '-'} /> */}
          <Metric label="Progress" value={indeterminate ? 'Syncing...' : `${progress}%`} />
        </div>
        {run.error_message ? <Notice tone="danger">{run.error_message}</Notice> : null}
      </div>
      <div className="panel">
        <h2>Timing</h2>
        <KeyValue label="Created" value={formatDate(run.created_at)} />
        <KeyValue label="Started" value={formatDate(run.started_at)} />
        <KeyValue label="Completed" value={formatDate(run.completed_at)} />
        <KeyValue label="Duration" value={duration(run.started_at, run.completed_at)} />
        <Button variant="secondary" onClick={() => refresh().catch(err => setError(err.message))}><RefreshCcw size={14} /> Refresh</Button>
      </div>
    </div>
  )
}

function KeyValue({ label, value }) {
  return <div className="key-value"><span>{label}</span><strong>{value || '-'}</strong></div>
}
