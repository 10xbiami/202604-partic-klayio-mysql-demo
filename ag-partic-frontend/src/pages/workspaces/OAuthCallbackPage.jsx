import { Link, useSearchParams } from 'react-router-dom'
import { Check, X } from 'lucide-react'

export default function OAuthCallbackPage() {
  const [params] = useSearchParams()
  const status = params.get('status')
  const projectId = params.get('project_id')
  const environmentId = params.get('environment_id')
  const workspaceId = params.get('workspace_id')
  const returnPath = workspaceId && projectId ? `/workspaces/${workspaceId}/projects/${projectId}/connections` : '/workspaces'

  return (
    <div className="callback-screen">
      <div className="panel callback-card">
        <div className={`callback-icon ${status === 'failed' ? 'danger' : ''}`}>{status === 'failed' ? <X size={26} /> : <Check size={26} />}</div>
        <h1>{status === 'failed' ? 'Klaviyo connection failed' : 'Klaviyo connected'}</h1>
        <p>{status === 'failed' ? params.get('error') || 'The backend returned a failed OAuth status.' : `Connection ${params.get('connection_id') || ''} is ready.`}</p>
        <Link className="button primary" to={returnPath}>Back to Partic</Link>
        {environmentId ? <div className="api-pill">environment: {environmentId}</div> : null}
      </div>
    </div>
  )
}
