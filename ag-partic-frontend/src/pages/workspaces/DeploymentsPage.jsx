import { useEffect, useMemo, useState } from 'react'
import { useOutletContext, useSearchParams } from 'react-router-dom'
import { Clipboard, Code2, KeyRound, RefreshCcw, Rocket, X } from 'lucide-react'
import Badge from '../../components/ui/Badge'
import Button from '../../components/ui/Button'
import EmptyState from '../../components/ui/EmptyState'
import Notice from '../../components/ui/Notice'
import PageHeader from '../../components/ui/PageHeader'
import Select from '../../components/ui/Select'
import { useAppSession } from '../../context/AppSessionContext'
import { formatDate } from '../../utils/format'

function itemId(item) {
  return item.id || item.deployment_id || item.connection_id
}

export default function DeploymentsPage() {
  const { api } = useAppSession()
  const [searchParams, setSearchParams] = useSearchParams()
  const { projectId, project, pipelines, environments } = useOutletContext()
  const requestedEnvironmentId = searchParams.get('environmentId') || ''
  const [environmentId, setEnvironmentId] = useState(requestedEnvironmentId)
  const [connections, setConnections] = useState([])
  const [deployments, setDeployments] = useState([])
  const [form, setForm] = useState({ name: '', pipeline_id: '', connection_id: '' })
  const [apiKey, setApiKey] = useState('')
  const [error, setError] = useState('')

  const activeEnvironment = useMemo(() => environments.find(env => env.id === environmentId), [environments, environmentId])
  const selectedConnection = connections.find(connection => itemId(connection) === form.connection_id)

  useEffect(() => {
    const nextEnvironmentId = requestedEnvironmentId || environmentId || environments[0]?.id || ''
    if (nextEnvironmentId && nextEnvironmentId !== environmentId) setEnvironmentId(nextEnvironmentId)
    setForm(prev => ({ ...prev, pipeline_id: prev.pipeline_id || pipelines[0]?.id || '' }))
  }, [requestedEnvironmentId, environmentId, environments, pipelines])

  useEffect(() => {
    if (environmentId && requestedEnvironmentId !== environmentId) setSearchParams({ environmentId })
  }, [environmentId, requestedEnvironmentId, setSearchParams])

  const refresh = async (envId = environmentId) => {
    if (!envId) {
      setConnections([])
      setDeployments([])
      return
    }
    const [connectionRows, deploymentRows] = await Promise.all([api.connections(projectId, envId), api.deployments(projectId, envId)])
    setConnections(connectionRows)
    setDeployments(deploymentRows)
  }

  useEffect(() => {
    refresh().catch(err => setError(err.message))
  }, [projectId, environmentId])

  const create = async (event) => {
    event.preventDefault()
    setError('')
    try {
      const payload = await api.createDeployment(projectId, form.pipeline_id, {
        name: form.name,
        environment_id: environmentId,
        connection_id: form.connection_id || undefined,
      })
      setApiKey(payload?.api_key || payload?.deployment?.api_key || '')
      setForm(prev => ({ ...prev, name: '' }))
      await refresh()
    } catch (err) {
      setError(err.message)
    }
  }

  return (
    <div className="project-page">
      <PageHeader
        title="Deployments"
        subtitle={`Publish and trigger versions for ${project?.name || 'this project'}`}
        actions={<Button variant="secondary" size="small" onClick={() => refresh().catch(err => setError(err.message))}><RefreshCcw size={14} /> Refresh</Button>}
      />
      <div className="project-content stack">
        {error ? <Notice tone="danger">{error}</Notice> : null}
        {apiKey ? <ApiKeyModal apiKey={apiKey} onClose={() => setApiKey('')} /> : null}

        <section className="deployment-hero">
          <div>
            <div className="resource-icon"><Rocket size={20} /></div>
            <div>
              <h2>{activeEnvironment?.name || 'Select an environment'}</h2>
              <p>{deployments.length} deployment versions, {connections.length} available credentials</p>
            </div>
          </div>
          <Select label="Environment" value={environmentId} onChange={setEnvironmentId} options={environments.map(env => ({ value: env.id, label: env.name }))} />
        </section>

        <section className="project-split">
          <form className="project-card deploy-form" onSubmit={create}>
            <div className="card-head compact">
              <div>
                <h2>Publish deployment</h2>
                <p>Create a versioned public trigger and one-time API key.</p>
              </div>
              <Code2 size={18} />
            </div>
            <label><span>Name</span><input value={form.name} onChange={event => setForm({ ...form, name: event.target.value })} placeholder={`${activeEnvironment?.name || 'env'}-v${deployments.length + 1}`} required /></label>
            <Select label="Pipeline" value={form.pipeline_id} onChange={value => setForm({ ...form, pipeline_id: value })} options={pipelines.map(item => ({ value: item.id, label: item.name }))} />
            <Select label="Connection" value={form.connection_id} onChange={value => setForm({ ...form, connection_id: value })} options={[{ value: '', label: connections.length === 1 ? 'Let backend choose the only connection' : 'Select when multiple exist' }, ...connections.map(item => ({ value: itemId(item), label: item.name || itemId(item) }))]} />
            <div className="deploy-preview">
              <span>Selected credential</span>
              <strong>{selectedConnection?.name || selectedConnection?.id || (connections.length === 1 ? connections[0]?.name || itemId(connections[0]) : 'Backend will decide')}</strong>
            </div>
            <Button type="submit" disabled={!environmentId || !form.pipeline_id}><Rocket size={15} /> Publish</Button>
          </form>

          <DeploymentList deployments={deployments} />
        </section>
      </div>
    </div>
  )
}

function DeploymentList({ deployments }) {
  return (
    <div className="project-card deployment-panel">
      <div className="card-head compact">
        <div>
          <h2>Deployment versions</h2>
          <p>Published API-key runnable versions for this environment.</p>
        </div>
      </div>
      <div className="deployment-list">
        {deployments.map(deployment => (
          <div className="deployment-card" key={itemId(deployment)}>
            <div className="deployment-card-head">
              <div className="deployment-avatar"><Rocket size={16} /></div>
              <div>
                <strong>{deployment.name || itemId(deployment)}</strong>
                <span>{formatDate(deployment.created_at)}</span>
              </div>
              <Badge variant="success">v{deployment.version ?? '-'}</Badge>
            </div>
            <div className="deployment-meta">
              <span>Connection: {deployment.connection_id || '-'}</span>
              <span>ID: {itemId(deployment)}</span>
            </div>
          </div>
        ))}
        {!deployments.length ? <EmptyState title="No deployments" text="Publish the pipeline to get a version and one-time API key." /> : null}
      </div>
    </div>
  )
}

function ApiKeyModal({ apiKey, onClose }) {
  const snippet = `curl -X POST ${window.location.origin}/api/public/trigger \\
  -H 'Content-Type: application/json' \\
  -H 'X-API-Key: ${apiKey}' \\
  -d '{"sync_type":"incremental"}'`

  return (
    <div className="modal-backdrop">
      <div className="modal">
        <div className="form-head">
          <h2>Deployment API key</h2>
          <button className="icon-button" onClick={onClose}><X size={16} /></button>
        </div>
        <Notice tone="warning">This key is shown once by the backend. Keep it before closing this dialog.</Notice>
        <pre>{apiKey}</pre>
        <Button variant="secondary" onClick={() => navigator.clipboard?.writeText(apiKey)}><Clipboard size={14} /> Copy key</Button>
        <h3><KeyRound size={14} /> External trigger</h3>
        <pre>{snippet}</pre>
      </div>
    </div>
  )
}
