import { useState } from 'react'
import { ArrowRight, Plus, Server } from 'lucide-react'
import Badge from '../../components/ui/Badge'
import Button from '../../components/ui/Button'
import EmptyState from '../../components/ui/EmptyState'
import Modal from '../../components/ui/Modal'
import Notice from '../../components/ui/Notice'
import PageHeader from '../../components/ui/PageHeader'
import { useAppSession } from '../../context/AppSessionContext'
import { useNavigate, useOutletContext, useSearchParams } from 'react-router-dom'

function statusVariant(status = '') {
  const normalized = String(status).toLowerCase()
  if (['healthy', 'active', 'connected'].includes(normalized)) return 'success'
  if (['degraded', 'warning'].includes(normalized)) return 'warning'
  if (['failed', 'error'].includes(normalized)) return 'failed'
  return 'draft'
}

export default function EnvironmentsPage() {
  const { api } = useAppSession()
  const navigate = useNavigate()
  const [searchParams] = useSearchParams()
  const { workspaceId, projectId, project, environments, refreshProject } = useOutletContext()
  const [name, setName] = useState('')
  const [createOpen, setCreateOpen] = useState(() => searchParams.get('action') === 'new')
  const [error, setError] = useState('')

  const create = async () => {
    if (!name.trim()) return
    setError('')
    try {
      await api.createEnvironment(projectId, name.trim())
      setName('')
      setCreateOpen(false)
      await refreshProject()
    } catch (err) {
      setError(err.message)
    }
  }

  const openConnectionSetup = (environmentId) => {
    navigate(`/workspaces/${workspaceId}/projects/${projectId}/connections?environmentId=${environmentId}`)
  }

  return (
    <div className="project-page">
      <PageHeader
        title="Environments"
        subtitle={`Runtime environments inside ${project?.name || 'this project'}`}
        actions={<Button size="small" icon={<Plus size={13} />} onClick={() => setCreateOpen(true)}>New Environment</Button>}
      />
      <div className="project-content">
        {error ? <Notice tone="danger">{error}</Notice> : null}
        <div className="resource-list">
          {environments.map(env => (
            <button className="resource-row clickable" key={env.id} onClick={() => openConnectionSetup(env.id)}>
              <div className="resource-icon"><Server size={20} /></div>
              <div className="resource-main">
                <div className="resource-title">
                  <strong>{env.name}</strong>
                  <Badge variant={statusVariant(env.status)}>{env.status || 'healthy'}</Badge>
                  <Badge variant="draft">environment scoped</Badge>
                </div>
                <p>{env.description || `Backend environment ${env.id}`}</p>
                <div className="resource-meta">
                  <span>{env.id}</span>
                  <span>{project?.name || 'Project'}</span>
                </div>
              </div>
              <div className="resource-action">Use in connections <ArrowRight size={13} /></div>
            </button>
          ))}
          {!environments.length ? <EmptyState title="No environments yet" text="Create testing or production before adding credentials." /> : null}
        </div>
      </div>

      <Modal
        open={createOpen}
        onClose={() => setCreateOpen(false)}
        title="New Project Environment"
        actions={(
          <>
            <Button variant="secondary" onClick={() => setCreateOpen(false)}>Cancel</Button>
            <Button onClick={create}>Create Environment</Button>
          </>
        )}
      >
        <label className="modal-field">
          <span>Environment Name</span>
          <input placeholder="e.g. testing" value={name} onChange={event => setName(event.target.value)} />
        </label>
      </Modal>
    </div>
  )
}
