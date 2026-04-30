import { useEffect } from 'react'
import { Outlet, useOutletContext, useParams } from 'react-router-dom'
import { useAppSession } from '../../context/AppSessionContext'
import { useHierarchy } from '../../context/HierarchyContext'

export default function ProjectLayout() {
  const { selectWorkspace, selectProject } = useAppSession()
  const hierarchy = useHierarchy()
  const { workspaceId, projectId } = useParams()
  const { refreshHierarchy } = useOutletContext()

  useEffect(() => {
    if (workspaceId) selectWorkspace(workspaceId)
    if (projectId) selectProject(projectId)
  }, [workspaceId, projectId, selectWorkspace, selectProject])

  const workspace = hierarchy.getWorkspace(workspaceId)
  const project = hierarchy.getProject(projectId)
  const pipelines = hierarchy.pipelinesForProject(projectId)
  const environments = hierarchy.environmentsForProject(projectId)
  const context = { workspaceId, projectId, workspace, project, pipelines, environments, refreshProject: refreshHierarchy, refreshHierarchy }

  return <Outlet context={context} />
}
