import { useEffect, useState } from 'react'
import { useNavigate, useOutletContext } from 'react-router-dom'
import { Play, RefreshCcw } from 'lucide-react'
import Badge from '../../components/ui/Badge'
import Button from '../../components/ui/Button'
import EmptyState from '../../components/ui/EmptyState'
import Notice from '../../components/ui/Notice'
import PageHeader from '../../components/ui/PageHeader'
import Select from '../../components/ui/Select'
import { useAppSession } from '../../context/AppSessionContext'
import { deploymentLabel, duration, formatDate, isRunActive, runProgress, statusTone } from '../../utils/format'

export default function RunsPage() {
  const { api } = useAppSession()
  const navigate = useNavigate()
  const { workspaceId, projectId, project, pipelines, environments } = useOutletContext()
  const [environmentId, setEnvironmentId] = useState('')
  const [runs, setRuns] = useState([])
  const [deployments, setDeployments] = useState([])
  const [runForm, setRunForm] = useState({ environment_id: '', deployment_id: '', sync_type: 'incremental' })
  const [error, setError] = useState('')
  const [runError, setRunError] = useState('')
  const [running, setRunning] = useState(false)

  const pipeline = pipelines[0]

  const refresh = async () => {
    setRuns(await api.runs(projectId, environmentId || undefined))
  }

  useEffect(() => {
    setRunForm(prev => ({ ...prev, environment_id: prev.environment_id || environments[0]?.id || '' }))
  }, [environments])

  useEffect(() => {
    api.deployments(projectId).then(setDeployments).catch(() => setDeployments([]))
  }, [projectId])

  useEffect(() => {
    refresh().catch(err => setError(err.message))
  }, [projectId, environmentId])

  useEffect(() => {
    if (!runs.some(run => isRunActive(run.status))) return undefined
    const timer = window.setTimeout(() => {
      refresh().catch(err => setError(err.message))
    }, 4000)
    return () => window.clearTimeout(timer)
  }, [runs, projectId, environmentId])

  const execute = async (event) => {
    event.preventDefault()
    if (!pipeline) return
    setRunError('')
    setRunning(true)
    try {
      const payload = await api.execute(projectId, pipeline.id, {
        environment_id: runForm.environment_id,
        deployment_id: runForm.deployment_id || undefined,
        sync_type: runForm.sync_type,
      })
      const runId = payload?.run_id || payload?.id || payload?.run?.id
      if (runId) {
        navigate(`/workspaces/${workspaceId}/projects/${projectId}/runs/${runId}`)
      } else {
        await refresh()
      }
    } catch (err) {
      setRunError(err.message)
    } finally {
      setRunning(false)
    }
  }

  return (
    <div className="project-page">
      <PageHeader title="Runs" subtitle={`Pipeline executions for ${project?.name || 'this project'}`} />
      <div className="project-content stack">
        {error ? <Notice tone="danger">{error}</Notice> : null}

        <form className="project-card run-now-card" onSubmit={execute}>
          <div className="card-head compact">
            <div>
              <h2>Run now</h2>
              <p>Start the backend default pipeline from the selected environment.</p>
            </div>
          </div>
          {runError ? <Notice tone="danger">{runError}</Notice> : null}
          <div className="run-now-fields">
            <Select
              label="Environment"
              value={runForm.environment_id}
              onChange={value => setRunForm(prev => ({ ...prev, environment_id: value }))}
              options={environments.map(env => ({ value: env.id, label: env.name }))}
            />
            <Select
              label="Deployment"
              value={runForm.deployment_id}
              onChange={value => setRunForm(prev => ({ ...prev, deployment_id: value }))}
              options={[
                { value: '', label: 'Let backend choose' },
                ...deployments.map(dep => ({ value: dep.id, label: deploymentLabel(dep) })),
              ]}
            />
            <Select
              label="Sync type"
              value={runForm.sync_type}
              onChange={value => setRunForm(prev => ({ ...prev, sync_type: value }))}
              options={[
                { value: 'incremental', label: 'Incremental' },
                { value: 'full', label: 'Full' },
              ]}
            />
            <Button type="submit" disabled={!pipeline || !runForm.environment_id || running || runs.some(run => isRunActive(run.status))}>
              <Play size={15} /> {running ? 'Starting...' : runs.some(run => isRunActive(run.status)) ? 'Pipeline running...' : 'Run sync'}
            </Button>
          </div>
          {!pipeline ? <Notice tone="warning">No pipeline found for this project.</Notice> : null}
        </form>

        <div className="project-card table-panel">
          <div className="card-head compact">
            <h2>Run history</h2>
          </div>
          <div className="runs-filter-bar">
            <Select label="Environment filter" value={environmentId} onChange={setEnvironmentId} options={[{ value: '', label: 'All environments' }, ...environments.map(env => ({ value: env.id, label: env.name }))]} />
            <Button variant="secondary" onClick={() => refresh().catch(err => setError(err.message))}><RefreshCcw size={14} /> Refresh</Button>
          </div>
          <table>
            <thead>
              <tr>
                <th>Created</th>
                <th>Status</th>
                <th>Type</th>
                <th>Environment</th>
                <th>Profiles</th>
                <th>Upserted</th>
                <th>Progress</th>
                <th>Duration</th>
              </tr>
            </thead>
            <tbody>
              {runs.map(run => {
                const progress = runProgress(run)
                const runId = run.id || run.run_id
                return (
                  <tr key={runId} onClick={() => navigate(`/workspaces/${workspaceId}/projects/${projectId}/runs/${runId}`)} style={{ cursor: 'pointer' }}>
                    <td>{formatDate(run.created_at)}</td>
                    <td><Badge tone={statusTone(run.status)}>{run.status || 'unknown'}</Badge></td>
                    <td>{run.sync_type || '-'}</td>
                    <td>{run.environment_name || run.environment_id || '-'}</td>
                    <td>{run.total_profiles ?? '-'}</td>
                    <td>{run.total_upserted ?? '-'}</td>
                    <td>{progress === null ? 'Syncing...' : `${progress}%`}</td>
                    <td>{duration(run.started_at, run.completed_at)}</td>
                  </tr>
                )
              })}
            </tbody>
          </table>
          {!runs.length ? <EmptyState title="No runs" text="Manual and API-key triggered runs will appear here." /> : null}
        </div>
      </div>
    </div>
  )
}
