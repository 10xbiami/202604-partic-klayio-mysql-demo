import { useCallback, useEffect, useState } from 'react'
import { Navigate, Outlet, useLocation } from 'react-router-dom'
import TopNav from '../components/nav/TopNav'
import Sidebar from '../components/sidebar/Sidebar'
import Loader from '../components/ui/Loader'
import Notice from '../components/ui/Notice'
import { useAppSession, useRouteSelectionSync } from '../context/AppSessionContext'
import { useHierarchy } from '../context/HierarchyContext'

export default function RootLayout() {
  const { api, selectedWorkspaceId, selectedProjectId } = useAppSession()
  const hierarchy = useHierarchy()
  const { loadHierarchy } = hierarchy
  const location = useLocation()
  const [sidebarOpen, setSidebarOpen] = useState(false)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const sidebarWidth = sidebarOpen ? 320 : 64
  useRouteSelectionSync()

  const refreshHierarchy = useCallback(async () => {
    setError('')
    const rows = await loadHierarchy(api)
    return rows
  }, [api, loadHierarchy])

  useEffect(() => {
    setLoading(true)
    refreshHierarchy().catch(err => setError(err.message)).finally(() => setLoading(false))
  }, [refreshHierarchy])

  const routeHasWorkspace = /^\/workspaces\/[^/]+\/projects/.test(location.pathname)
  const routeHasProject = /^\/workspaces\/[^/]+\/projects\/[^/]+/.test(location.pathname)
  const isWorkspaceProjectsRoute = /^\/workspaces\/[^/]+\/projects$/.test(location.pathname)
  const isPreSelectionRoute = location.pathname === '/workspaces' || /^\/overview\/(dashboard|activity|health|runs)$/.test(location.pathname)

  if (!selectedWorkspaceId && !isPreSelectionRoute && !routeHasWorkspace) {
    return <Navigate to="/workspaces" replace />
  }

  if (selectedWorkspaceId && !selectedProjectId && !isPreSelectionRoute && !isWorkspaceProjectsRoute && !routeHasProject) {
    return <Navigate to={`/workspaces/${selectedWorkspaceId}/projects`} replace />
  }

  return (
    <div className="shell-v2">
      <TopNav onRefresh={() => refreshHierarchy().catch(err => setError(err.message))} />
      <Sidebar
        open={sidebarOpen}
        onToggle={() => setSidebarOpen(open => !open)}
        onHoverStart={() => setSidebarOpen(true)}
        onHoverEnd={() => setSidebarOpen(false)}
      />
      <main className="shell-main" style={{ marginLeft: sidebarWidth }}>
        {loading ? <div className="shell-loader"><Loader label="Loading hierarchy" /></div> : null}
        {error ? <div className="shell-notice"><Notice tone="danger" onDismiss={() => setError('')}>{error}</Notice></div> : null}
        {!loading ? <Outlet context={{ refreshHierarchy }} /> : null}
      </main>
    </div>
  )
}
