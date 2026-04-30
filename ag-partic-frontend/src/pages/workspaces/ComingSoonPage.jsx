import { ArrowLeft, Clock3 } from 'lucide-react'
import { useNavigate, useOutletContext } from 'react-router-dom'
import Button from '../../components/ui/Button'
import PageHeader from '../../components/ui/PageHeader'

export default function ComingSoonPage({ title, section = 'Coming Soon' }) {
  const navigate = useNavigate()
  const { workspaceId, projectId, workspace, project } = useOutletContext()
  const dashboardPath = workspaceId && projectId ? `/workspaces/${workspaceId}/projects/${projectId}` : '/workspaces'

  return (
    <div className="project-page">
      <PageHeader
        eyebrow={section}
        title={title}
        subtitle="This POC navigation surface is reserved in the MVP and will be connected to backend workflows later."
        actions={<Button size="small" variant="secondary" onClick={() => navigate(dashboardPath)}><ArrowLeft size={14} /> Project Dashboard</Button>}
      />
      <div className="project-content">
        <section className="project-card coming-soon-card">
          <div className="coming-soon-icon"><Clock3 size={22} /></div>
          <div>
            <h2>{title} is coming soon</h2>
            <p>The route is live so the full POC sidebar flow is clickable, but this page has no backend-backed MVP feature yet.</p>
          </div>
          <div className="coming-soon-context">
            <div><span>Workspace</span><strong>{workspace?.name || workspaceId || '-'}</strong></div>
            <div><span>Project</span><strong>{project?.name || projectId || '-'}</strong></div>
          </div>
        </section>
      </div>
    </div>
  )
}
