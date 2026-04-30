import { useEffect, useState } from 'react'
import { useNavigate, useOutletContext, useParams } from 'react-router-dom'
import { ArrowLeft, ArrowRight, FolderOpen, Plus } from 'lucide-react'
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

export default function ProjectsPage() {
  const { api, selectWorkspace, selectProject } = useAppSession()
  const hierarchy = useHierarchy()
  const navigate = useNavigate()
  const { workspaceId } = useParams()
  const { refreshHierarchy } = useOutletContext()
  const workspace = hierarchy.getWorkspace(workspaceId)
  const projects = hierarchy.projectsForWorkspace(workspaceId)
  const [createOpen, setCreateOpen] = useState(false)
  const [form, setForm] = useState({ name: '', description: '', color: COLORS[0] })
  const [error, setError] = useState('')

  useEffect(() => {
    if (workspaceId) selectWorkspace(workspaceId)
  }, [workspaceId, selectWorkspace])

  const handleCreate = async () => {
    if (!form.name.trim()) return
    setError('')
    try {
      const payload = await api.createProject(workspaceId, form.name.trim())
      const project = payload?.project || payload
      const rows = await refreshHierarchy()
      const projectId = project?.id || rows.projects.find(item => item.workspace_id === workspaceId && item.name === form.name.trim())?.id
      if (projectId) {
        hierarchy.setEntityMeta('projects', projectId, { description: form.description, color: form.color })
        selectProject(projectId)
        navigate(hierarchy.projectPath(workspaceId, projectId))
      }
      setCreateOpen(false)
      setForm({ name: '', description: '', color: COLORS[0] })
    } catch (err) {
      setError(err.message)
    }
  }

  const openProject = (project) => {
    selectProject(project.id)
    navigate(hierarchy.projectPath(workspaceId, project.id))
  }

  return (
    <div className="chooser-page">
      <div className="chooser-shell">
        <div className="chooser-top">
          <div className="chooser-brand">
            <div className="brand-mark">P</div>
            <div>
              <strong>Patric</strong>
              <span>Step 2 of 2</span>
            </div>
          </div>
          <div className="chooser-actions">
            <Button variant="secondary" size="small" icon={<ArrowLeft size={13} />} onClick={() => navigate('/workspaces')}>Change Workspace</Button>
            <Button size="small" icon={<Plus size={13} />} onClick={() => setCreateOpen(true)}>New Project</Button>
          </div>
        </div>

        <div className="chooser-intro">
          <div className="eyebrow">{workspace?.name || 'Workspace'}</div>
          <h1 className="text-page-title">Choose a project</h1>
          <p>Pick the project you want to work in. The backend creates the default Klaviyo Profile Sync pipeline for each new project.</p>
        </div>

        {error ? <Notice tone="danger">{error}</Notice> : null}

        <div className="chooser-grid project-grid">
          {projects.map(project => (
            <button className="chooser-card" key={project.id} onClick={() => openProject(project)}>
              <div className="card-color-strip" style={{ background: project.color }} />
              <div className="chooser-card-head">
                <div className="chooser-card-icon" style={{ color: project.color, background: `${project.color}15` }}><FolderOpen size={20} /></div>
                <Badge variant={project.status === 'active' ? 'success' : 'draft'}>{project.status}</Badge>
              </div>
              <h2>{project.name}</h2>
              <p>{project.description}</p>
              <div className="chooser-stats two">
                <span><strong>{project.pipelineCount}</strong>Pipelines</span>
                <span><strong>{project.envCount}</strong>Environments</span>
                <span className="updated">Updated {timeAgo(project.lastUpdated)}</span>
              </div>
              <div className="chooser-card-foot">
                <strong>Open project <ArrowRight size={13} /></strong>
              </div>
            </button>
          ))}

          <button className="chooser-card add-card" onClick={() => setCreateOpen(true)}>
            <div className="chooser-card-icon"><Plus size={20} /></div>
            <strong>New Project</strong>
          </button>
        </div>
      </div>

      <Modal
        open={createOpen}
        onClose={() => setCreateOpen(false)}
        title="New Project"
        actions={(
          <>
            <Button variant="secondary" onClick={() => setCreateOpen(false)}>Cancel</Button>
            <Button onClick={handleCreate}>Create Project</Button>
          </>
        )}
      >
        <Field label="Project Name">
          <input placeholder="e.g. Revenue Analytics" value={form.name} onChange={event => setForm(prev => ({ ...prev, name: event.target.value }))} />
        </Field>
        <Field label="Description">
          <textarea placeholder="What pipelines belong in this project?" value={form.description} onChange={event => setForm(prev => ({ ...prev, description: event.target.value }))} />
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
