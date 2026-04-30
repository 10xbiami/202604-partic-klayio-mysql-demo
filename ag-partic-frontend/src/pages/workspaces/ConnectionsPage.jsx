import { useEffect, useMemo, useState } from 'react'
import { useOutletContext, useSearchParams } from 'react-router-dom'
import { Database, KeyRound, Plug, RefreshCcw, ShieldCheck } from 'lucide-react'
import Badge from '../../components/ui/Badge'
import Button from '../../components/ui/Button'
import EmptyState from '../../components/ui/EmptyState'
import Notice from '../../components/ui/Notice'
import PageHeader from '../../components/ui/PageHeader'
import Select from '../../components/ui/Select'
import StatusDot from '../../components/ui/StatusDot'
import { useAppSession } from '../../context/AppSessionContext'
import { connectionPayload, defaultConnectionForm } from '../../utils/connectionForm'
import { statusTone } from '../../utils/format'

function connectionId(connection) {
  return connection.id || connection.connection_id
}

function displayStatus(connection) {
  if (connection.disconnected_at) return 'disconnected'
  return connection.status || 'active'
}

export default function ConnectionsPage() {
  const { api } = useAppSession()
  const [searchParams, setSearchParams] = useSearchParams()
  const { projectId, project, environments } = useOutletContext()
  const requestedEnvironmentId = searchParams.get('environmentId') || ''
  const [environmentId, setEnvironmentId] = useState(requestedEnvironmentId)
  const [connections, setConnections] = useState([])
  const [mode, setMode] = useState('private')
  const [form, setForm] = useState(defaultConnectionForm())
  const [reconnectId, setReconnectId] = useState('')
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')

  const activeEnvironment = useMemo(() => environments.find(env => env.id === environmentId), [environments, environmentId])
  const connectedCount = connections.filter(connection => !connection.disconnected_at).length

  useEffect(() => {
    const nextId = requestedEnvironmentId || environmentId || environments[0]?.id || ''
    if (nextId && nextId !== environmentId) setEnvironmentId(nextId)
  }, [requestedEnvironmentId, environments, environmentId])

  useEffect(() => {
    if (environmentId && requestedEnvironmentId !== environmentId) setSearchParams({ environmentId })
  }, [environmentId, requestedEnvironmentId, setSearchParams])

  const refresh = async (envId = environmentId) => {
    if (!envId) {
      setConnections([])
      return
    }
    setConnections(await api.connections(projectId, envId))
  }

  useEffect(() => {
    refresh().catch(err => setError(err.message))
  }, [projectId, environmentId])

  const submit = async (event) => {
    event.preventDefault()
    setError('')
    setNotice('')
    try {
      const input = connectionPayload(form)
      if (mode === 'oauth') {
        const frontendUrl = `${window.location.origin}/integrations/klaviyo/callback`
        const payload = await api.startOAuth(projectId, environmentId, {
          name: form.name,
          scope: form.scope,
          frontend_redirect_url: frontendUrl,
          mysql: input.mysql,
        })
        const url = payload?.authorization_url || payload?.url
        if (url) window.location.href = url
        else setNotice('OAuth started, but no authorization_url was returned.')
      } else if (reconnectId) {
        await api.updateConnection(projectId, environmentId, reconnectId, input)
        setReconnectId('')
        setForm(defaultConnectionForm())
        await refresh()
      } else {
        await api.connectPrivateKey(projectId, environmentId, input)
        setForm(defaultConnectionForm())
        await refresh()
      }
    } catch (err) {
      setError(err.message)
    }
  }

  const disconnect = async (id) => {
    setError('')
    try {
      await api.disconnect(projectId, environmentId, id)
      await refresh()
    } catch (err) {
      setError(err.message)
    }
  }

  return (
    <div className="project-page">
      <PageHeader
        title="Connections"
        subtitle={`Klaviyo and MySQL credentials for ${project?.name || 'this project'}`}
        actions={<Button variant="secondary" size="small" onClick={() => refresh().catch(err => setError(err.message))}><RefreshCcw size={14} /> Refresh</Button>}
      />
      <div className="project-content stack">
        {error ? <Notice tone="danger">{error}</Notice> : null}
        {notice ? <Notice>{notice}</Notice> : null}

        <section className="connection-hero">
          <div>
            <div className="resource-icon"><Plug size={20} /></div>
            <div>
              <h2>{activeEnvironment?.name || 'Select an environment'}</h2>
              <p>{connectedCount} active credentials, {connections.length} total connection records</p>
            </div>
          </div>
          <Select label="Environment" value={environmentId} onChange={setEnvironmentId} options={environments.map(env => ({ value: env.id, label: env.name }))} />
        </section>

        <section className="project-split wide-left">
          <ConnectionForm
            mode={mode}
            setMode={setMode}
            form={form}
            setForm={setForm}
            reconnectId={reconnectId}
            onCancelReconnect={() => {
              setReconnectId('')
              setForm(defaultConnectionForm())
            }}
            onSubmit={submit}
            environmentId={environmentId}
          />
          <ConnectionsPanel
            connections={connections}
            onReconnect={(connection) => {
              setReconnectId(connectionId(connection))
              setMode(connection.auth_type === 'oauth' ? 'oauth' : 'private')
              setForm(prev => ({ ...prev, name: connection.name || '' }))
            }}
            onDisconnect={disconnect}
          />
        </section>
      </div>
    </div>
  )
}

function ConnectionForm({ mode, setMode, form, setForm, reconnectId, onCancelReconnect, onSubmit, environmentId }) {
  return (
    <form className="project-card connector-form" onSubmit={onSubmit}>
      <div className="card-head compact">
        <div>
          <h2>{reconnectId ? 'Reconnect credential' : 'Add credential'}</h2>
          <p>Klaviyo source plus MySQL destination settings are stored by the backend.</p>
        </div>
        {reconnectId ? <Button variant="text" onClick={onCancelReconnect}>Cancel</Button> : null}
      </div>
      <div className="segmented">
        <button className={mode === 'private' ? 'active' : ''} type="button" onClick={() => setMode('private')}>Private key</button>
        <button className={mode === 'oauth' ? 'active' : ''} type="button" onClick={() => setMode('oauth')}>OAuth</button>
      </div>
      <label><span>Connection name</span><input value={form.name} onChange={event => setForm({ ...form, name: event.target.value })} placeholder="testing-mysql" /></label>
      {mode === 'private' ? <label><span>Klaviyo private key</span><input type="password" value={form.klaviyo_api_key} onChange={event => setForm({ ...form, klaviyo_api_key: event.target.value })} required={!reconnectId} /></label> : null}
      {mode === 'oauth' ? <label><span>OAuth scope</span><input value={form.scope} onChange={event => setForm({ ...form, scope: event.target.value })} /></label> : null}
      <div className="connector-form-section">
        <div><Database size={15} /> MySQL target</div>
        <div className="field-grid">
          <label><span>Host</span><input value={form.host} onChange={event => setForm({ ...form, host: event.target.value })} required /></label>
          <label><span>Port</span><input type="number" value={form.port} onChange={event => setForm({ ...form, port: event.target.value })} required /></label>
          <label><span>Database</span><input value={form.database} onChange={event => setForm({ ...form, database: event.target.value })} required /></label>
          <label><span>Username</span><input value={form.username} onChange={event => setForm({ ...form, username: event.target.value })} required /></label>
          <label className="span-2"><span>Password</span><input type="password" value={form.password} onChange={event => setForm({ ...form, password: event.target.value })} required /></label>
        </div>
      </div>
      <Button type="submit" disabled={!environmentId}><KeyRound size={15} /> {mode === 'oauth' ? 'Connect via Klaviyo' : reconnectId ? 'Reconnect' : 'Save credential'}</Button>
    </form>
  )
}

function ConnectionsPanel({ connections, onReconnect, onDisconnect }) {
  return (
    <div className="project-card connector-panel">
      <div className="card-head compact">
        <div>
          <h2>Environment credentials</h2>
          <p>Credentials available to deployments in this environment.</p>
        </div>
      </div>
      <div className="connector-list">
        {connections.map(connection => {
          const status = displayStatus(connection)
          const id = connectionId(connection)
          return (
            <div className="connector-card" key={id}>
              <div className="connector-card-head">
                <div className="connector-avatar"><ShieldCheck size={16} /></div>
                <div>
                  <strong>{connection.name || id}</strong>
                  <span>{connection.auth_type || 'private_key'} credential</span>
                </div>
                <Badge tone={connection.disconnected_at ? 'muted' : statusTone(status)}>{status}</Badge>
              </div>
              <div className="connector-details">
                <span><StatusDot status={status} /> MySQL: {connection.mysql_database || connection.mysql?.database || '-'}</span>
                <span>Versions: {Array.isArray(connection.deployment_versions) ? connection.deployment_versions.join(', ') : connection.deployment_versions || '-'}</span>
              </div>
              <div className="connector-actions">
                <Button variant="secondary" size="small" onClick={() => onReconnect(connection)}>Reconnect</Button>
                <Button variant="danger" size="small" onClick={() => onDisconnect(id)}>Disconnect</Button>
              </div>
            </div>
          )
        })}
        {!connections.length ? <EmptyState title="No credentials" text="Add a Klaviyo credential with MySQL target settings." /> : null}
      </div>
    </div>
  )
}
