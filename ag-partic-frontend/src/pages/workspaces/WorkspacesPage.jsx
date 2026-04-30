import { useEffect, useState } from 'react'
import { useNavigate, useOutletContext } from 'react-router-dom'
import { ArrowRight, Boxes, Plus } from 'lucide-react'
import Badge from '../../components/ui/Badge'
import Button from '../../components/ui/Button'
import Modal from '../../components/ui/Modal'
import Notice from '../../components/ui/Notice'
import { useAppSession } from '../../context/AppSessionContext'
import { useHierarchy } from '../../context/HierarchyContext'
import { timeAgo } from '../../utils/format'

const COLORS = ['#0071e3', '#34c759', '#ff9500', '#5856d6', '#ff3b30', '#00c7be']

function Field({ label, children }) {
  return <label className="modal-field"><span>{label}</span>{children}</label>
}

export default function WorkspacesPage() {
  const { api, clearScope, selectWorkspace } = useAppSession()
  const hierarchy = useHierarchy()
  const navigate = useNavigate()
  const { refreshHierarchy } = useOutletContext()
  const [createOpen, setCreateOpen] = useState(false)
  const [form, setForm] = useState({ name: '', description: '', color: COLORS[0] })
  const [error, setError] = useState('')

  useEffect(() => {
    clearScope()
  }, [clearScope])

  const handleCreate = async () => {
    if (!form.name.trim()) return
    setError('')
    try {
      const workspace = await api.createWorkspace(form.name.trim())
      const rows = await refreshHierarchy()
      const workspaceId = workspace?.id || rows.workspaces.find(item => item.name === form.name.trim())?.id
      if (workspaceId) {
        hierarchy.setEntityMeta('workspaces', workspaceId, { description: form.description, color: form.color })
        selectWorkspace(workspaceId)
        navigate(hierarchy.workspacePath(workspaceId))
      }
      setCreateOpen(false)
      setForm({ name: '', description: '', color: COLORS[0] })
    } catch (err) {
      setError(err.message)
    }
  }

  const openWorkspace = (workspace) => {
    selectWorkspace(workspace.id)
    navigate(hierarchy.workspacePath(workspace.id))
  }

  return (
    <div className="chooser-page">
      <div className="chooser-shell">
        <div className="chooser-top">
          <div className="chooser-brand">
            <div className="brand-mark">P</div>
            <div>
              <strong>Patric</strong>
              <span>Step 1 of 2</span>
            </div>
          </div>
          <Button size="small" icon={<Plus size={13} />} onClick={() => setCreateOpen(true)}>New Workspace</Button>
        </div>

        <div className="chooser-intro">
          <div className="eyebrow">Choose workspace</div>
          <h1 className="text-page-title">Where are you working today?</h1>
          <p>Select a workspace first. The overview tabs stay available with all-workspace data until you choose a project.</p>
        </div>

        {error ? <Notice tone="danger">{error}</Notice> : null}

        <div className="chooser-grid workspace-grid">
          {hierarchy.workspaces.map(workspace => (
            <button className="chooser-card" key={workspace.id} onClick={() => openWorkspace(workspace)}>
              <div className="card-color-strip" style={{ background: workspace.color }} />
              <div className="chooser-card-head">
                <div className="chooser-card-icon" style={{ color: workspace.color, background: `${workspace.color}15` }}><Boxes size={21} /></div>
                <Badge variant={workspace.status === 'active' ? 'success' : 'draft'}>{workspace.status}</Badge>
              </div>
              <h2>{workspace.name}</h2>
              <p>{workspace.description}</p>
              <div className="chooser-stats">
                <span><strong>{workspace.projectCount}</strong>Projects</span>
                <span><strong>{workspace.pipelineCount}</strong>Pipelines</span>
                <span><strong>{workspace.envCount}</strong>Environments</span>
              </div>
              <div className="chooser-card-foot">
                <span>Updated {timeAgo(workspace.lastUpdated)}</span>
                <strong>Choose workspace <ArrowRight size={13} /></strong>
              </div>
            </button>
          ))}

          <button className="chooser-card add-card" onClick={() => setCreateOpen(true)}>
            <div className="chooser-card-icon"><Plus size={21} /></div>
            <strong>New Workspace</strong>
          </button>
        </div>
      </div>

      <Modal
        open={createOpen}
        onClose={() => setCreateOpen(false)}
        title="New Workspace"
        actions={(
          <>
            <Button variant="secondary" onClick={() => setCreateOpen(false)}>Cancel</Button>
            <Button onClick={handleCreate}>Create Workspace</Button>
          </>
        )}
      >
        <Field label="Workspace Name">
          <input placeholder="e.g. Data Platform" value={form.name} onChange={event => setForm(prev => ({ ...prev, name: event.target.value }))} />
        </Field>
        <Field label="Description">
          <textarea placeholder="What teams and data products belong here?" value={form.description} onChange={event => setForm(prev => ({ ...prev, description: event.target.value }))} />
        </Field>
        <Field label="Color">
          <div className="color-picker">
            {COLORS.map(color => (
              <button key={color} aria-label={`Use ${color}`} className={form.color === color ? 'active' : ''} style={{ background: color }} onClick={() => setForm(prev => ({ ...prev, color }))} />
            ))}
          </div>
        </Field>
      </Modal>
    </div>
  )
}
