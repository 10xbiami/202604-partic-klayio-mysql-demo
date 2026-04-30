import { useEffect, useState } from 'react'
import { useNavigate, useOutletContext } from 'react-router-dom'
import {
  Activity,
  ArrowRight,
  Check,
  Database,
  GitBranch,
  Play,
  Plug,
  RefreshCcw,
  Rocket,
  Server,
} from 'lucide-react'
import Badge from '../../components/ui/Badge'
import Button from '../../components/ui/Button'
import Metric from '../../components/ui/Metric'
import Notice from '../../components/ui/Notice'
import PageHeader from '../../components/ui/PageHeader'
import Select from '../../components/ui/Select'
import { useAppSession } from '../../context/AppSessionContext'
import { deploymentLabel, formatDate, runProgress, statusTone } from '../../utils/format'

function StepCard({ icon: Icon, title, text, ready, action, onClick }) {
  return (
    <button className="workflow-card" onClick={onClick}>
      <div className="workflow-icon"><Icon size={18} /></div>
      <div>
        <div className="workflow-title">
          <strong>{title}</strong>
          <Badge variant={ready ? 'success' : 'draft'}>{ready ? 'Ready' : 'Next'}</Badge>
        </div>
        <p>{text}</p>
        <span>{action} <ArrowRight size={13} /></span>
      </div>
    </button>
  )
}

function ReadinessItem({ ready, children }) {
  return (
    <li className={ready ? 'ready' : ''}>
      <span>{ready ? <Check size={13} /> : null}</span>
      {children}
    </li>
  )
}

export default function ProjectDashboard() {
  const { api } = useAppSession()
  const navigate = useNavigate()
  const { workspaceId, projectId, project, pipelines, environments, refreshProject } = useOutletContext()
  const [runs, setRuns] = useState([])
  const [deployments, setDeployments] = useState([])
  const [connections, setConnections] = useState([])
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(false)
  const [runForm, setRunForm] = useState({ environment_id: '', deployment_id: '', sync_type: 'incremental' })

  const base = `/workspaces/${workspaceId}/projects/${projectId}`
  const pipeline = pipelines[0]
  const activeEnvironment = environments.find(env => env.id === runForm.environment_id) || environments[0]
  const ready = {
    environment: environments.length > 0,
    connection: connections.some(connection => !connection.disconnected_at),
    deployment: deployments.length > 0,
    run: runs.length > 0,
  }

  useEffect(() => {
    setRunForm(prev => ({ ...prev, environment_id: prev.environment_id || environments[0]?.id || '' }))
  }, [environments])

  useEffect(() => {
    let active = true
    async function load() {
      setLoading(true)
      setError('')
      try {
        const [runRows, deploymentRows, connectionGroups] = await Promise.all([
          api.runs(projectId).catch(() => []),
          api.deployments(projectId).catch(() => []),
          Promise.all(environments.map(env => api.connections(projectId, env.id).catch(() => []))),
        ])
        if (!active) return
        setRuns(runRows)
        setDeployments(deploymentRows)
        setConnections(connectionGroups.flat())
      } catch (err) {
        if (active) setError(err.message)
      } finally {
        if (active) setLoading(false)
      }
    }
    load()
    return () => {
      active = false
    }
  }, [api, projectId, environments])

  const execute = async (event) => {
    event.preventDefault()
    if (!pipeline) return
    setError('')
    try {
      const payload = await api.execute(projectId, pipeline.id, {
        environment_id: runForm.environment_id,
        deployment_id: runForm.deployment_id || undefined,
        sync_type: runForm.sync_type,
      })
      const runId = payload?.run_id || payload?.id || payload?.run?.id
      navigate(runId ? `${base}/runs/${runId}` : `${base}/runs`)
    } catch (err) {
      setError(err.message)
    }
  }

  return (
    <div className="project-page">
      <PageHeader
        title={project?.name || 'Project Dashboard'}
        subtitle="Klaviyo to MySQL pipeline control center"
        actions={(
          <>
            <Button variant="secondary" size="small" onClick={() => refreshProject().catch(err => setError(err.message))}><RefreshCcw size={14} /> Refresh</Button>
            <Button size="small" onClick={() => navigate(`${base}/runs`)}>Open runs</Button>
          </>
        )}
      />
      <div className="project-content stack">
        {error ? <Notice tone="danger">{error}</Notice> : null}
        {loading ? <Notice>Refreshing backend status...</Notice> : null}

        <div className="metric-grid">
          <Metric icon={<GitBranch size={18} />} label="Pipelines" value={pipelines.length} />
          <Metric icon={<Server size={18} />} label="Environments" value={environments.length} />
          <Metric icon={<Plug size={18} />} label="Connections" value={connections.length} />
          <Metric icon={<Rocket size={18} />} label="Deployments" value={deployments.length} />
        </div>

        <section className="workflow-grid">
          <StepCard icon={Server} title="Environment" ready={ready.environment} text={ready.environment ? `${environments.length} runtime scopes available` : 'Create testing or production before credentials'} action={ready.environment ? 'Manage environments' : 'Create environment'} onClick={() => navigate(`${base}/environments?action=new`)} />
          <StepCard icon={Plug} title="Connection" ready={ready.connection} text={ready.connection ? `${connections.length} credentials across environments` : 'Add Klaviyo and MySQL credentials'} action="Add connection" onClick={() => navigate(`${base}/connections${activeEnvironment ? `?environmentId=${activeEnvironment.id}` : ''}`)} />
          <StepCard icon={Rocket} title="Deployment" ready={ready.deployment} text={ready.deployment ? `${deployments.length} published versions` : 'Publish a version and copy the API key'} action="Publish deployment" onClick={() => navigate(`${base}/deployments${activeEnvironment ? `?environmentId=${activeEnvironment.id}` : ''}`)} />
          <StepCard icon={Activity} title="Run" ready={ready.run} text={ready.run ? `${runs.length} executions returned` : 'Run manually or trigger with API key'} action="View run history" onClick={() => navigate(`${base}/runs`)} />
        </section>

        <section className="project-dashboard-grid">
          <form className="project-card run-card" onSubmit={execute}>
            <div className="card-head compact">
              <div>
                <h2>Run now</h2>
                <p>Start the backend default pipeline from the selected environment.</p>
              </div>
              <Database size={18} />
            </div>
            <Select label="Environment" value={runForm.environment_id} onChange={value => setRunForm({ ...runForm, environment_id: value })} options={environments.map(env => ({ value: env.id, label: env.name }))} />
            <Select label="Deployment" value={runForm.deployment_id} onChange={value => setRunForm({ ...runForm, deployment_id: value })} options={[{ value: '', label: 'Let backend choose' }, ...deployments.map(dep => ({ value: dep.id, label: deploymentLabel(dep) }))]} />
            <Select label="Sync type" value={runForm.sync_type} onChange={value => setRunForm({ ...runForm, sync_type: value })} options={[{ value: 'incremental', label: 'Incremental' }, { value: 'full', label: 'Full' }]} />
            <Button type="submit" disabled={!pipeline || !runForm.environment_id}><Play size={15} /> Run sync</Button>
          </form>

          <div className="project-card readiness-card">
            <div className="card-head compact">
              <div>
                <h2>Launch readiness</h2>
                <p>Complete these steps to operate the pipeline.</p>
              </div>
            </div>
            <ol className="readiness-list">
              <ReadinessItem ready>Backend created Klaviyo Profile Sync</ReadinessItem>
              <ReadinessItem ready={ready.environment}>Environment exists</ReadinessItem>
              <ReadinessItem ready={ready.connection}>Credential connected</ReadinessItem>
              <ReadinessItem ready={ready.deployment}>Deployment published</ReadinessItem>
              <ReadinessItem ready={ready.run}>Run history available</ReadinessItem>
            </ol>
          </div>
        </section>

        <section className="project-card table-panel">
          <div className="card-head compact">
            <div>
              <h2>Recent backend runs</h2>
              <p>Latest executions for this project.</p>
            </div>
            <Button variant="ghost" size="small" onClick={() => navigate(`${base}/runs`)}>View all</Button>
          </div>
          <table>
            <thead><tr><th>Created</th><th>Status</th><th>Type</th><th>Environment</th><th>Profiles</th><th>Progress</th></tr></thead>
            <tbody>
              {runs.slice(0, 6).map(run => {
                const progress = runProgress(run)
                return (
                  <tr key={run.id || run.run_id}>
                    <td>{formatDate(run.created_at)}</td>
                    <td><Badge tone={statusTone(run.status)}>{run.status || 'unknown'}</Badge></td>
                    <td>{run.sync_type || '-'}</td>
                    <td>{run.environment_name || run.environment_id || '-'}</td>
                    <td>{run.total_profiles ?? '-'}</td>
                    <td>{progress === null ? 'Syncing...' : `${progress}%`}</td>
                  </tr>
                )
              })}
            </tbody>
          </table>
          {!runs.length ? <div className="empty-inline">No executions yet. Create a deployment, then run the pipeline.</div> : null}
        </section>
      </div>
    </div>
  )
}
