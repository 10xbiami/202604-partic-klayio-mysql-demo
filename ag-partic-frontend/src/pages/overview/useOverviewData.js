import { useEffect, useMemo, useState } from 'react'
import { useAppSession, useSelectedScope } from '../../context/AppSessionContext'
import { useHierarchy } from '../../context/HierarchyContext'
import { runRowsSynced, runStatusGroup } from '../../utils/format'

function readDate(row = {}) {
  return row.started_at || row.created_at || row.completed_at || row.updated_at || new Date().toISOString()
}

function normalizeRun(run, project, hierarchy) {
  const id = String(run.id || run.run_id || `${project.id}-${readDate(run)}`)
  const pipelineId = String(run.pipeline_id || run.pipelineId || '')
  const pipeline = pipelineId ? hierarchy.getPipeline(pipelineId) : hierarchy.pipelinesForProject(project.id)[0]
  const status = run.status || 'unknown'
  return {
    ...run,
    id,
    projectId: String(run.project_id || run.projectId || project.id),
    projectName: project.name,
    pipelineId: pipeline?.id || pipelineId,
    pipelineName: run.pipeline_name || pipeline?.name || 'Klaviyo Profile Sync',
    environmentId: String(run.environment_id || run.environmentId || ''),
    environmentName: run.environment_name || run.environmentName || '',
    status,
    statusGroup: runStatusGroup(status),
    createdAt: readDate(run),
    rowsSynced: runRowsSynced(run),
  }
}

function normalizeDeployment(deployment, project) {
  return {
    ...deployment,
    id: String(deployment.id || deployment.deployment_id || `${project.id}-${deployment.version || deployment.name}`),
    projectId: project.id,
    projectName: project.name,
    createdAt: deployment.created_at || deployment.createdAt || new Date().toISOString(),
  }
}

function normalizeConnection(connection, environment, project) {
  const disconnected = Boolean(connection.disconnected_at)
  const rawStatus = connection.status || (disconnected ? 'disconnected' : 'healthy')
  const status = disconnected
    ? 'failed'
    : ['failed', 'error', 'disconnected'].includes(String(rawStatus).toLowerCase())
      ? 'failed'
      : ['degraded', 'warning'].includes(String(rawStatus).toLowerCase())
        ? 'degraded'
        : 'healthy'

  return {
    ...connection,
    id: String(connection.id || connection.connection_id || `${environment.id}-${connection.name || 'connection'}`),
    projectId: project.id,
    projectName: project.name,
    environmentId: environment.id,
    environmentName: environment.name,
    name: connection.name || connection.id || connection.connection_id || 'Klaviyo credential',
    authType: connection.auth_type || 'private_key',
    mysqlDatabase: connection.mysql_database || connection.mysql?.database || '-',
    status,
    createdAt: connection.created_at || connection.updated_at || new Date().toISOString(),
  }
}

function buildEvents({ workspaces, projects, runs, deployments, connections }) {
  const workspaceEvents = workspaces.map(workspace => ({
    id: `workspace-${workspace.id}`,
    type: 'workspace',
    actor: 'System',
    message: `workspace ${workspace.name} is available`,
    ts: workspace.lastUpdated,
    severity: 'info',
  }))
  const projectEvents = projects.map(project => ({
    id: `project-${project.id}`,
    type: 'project',
    actor: 'System',
    message: `project ${project.name} is ready with its default pipeline`,
    ts: project.lastUpdated,
    severity: 'info',
  }))
  const runEvents = runs.map(run => ({
    id: `run-${run.id}`,
    type: run.statusGroup === 'failed' ? 'alert' : 'run',
    actor: 'Temporal',
    message: `${run.pipelineName} ${run.statusGroup === 'failed' ? 'failed' : run.statusGroup === 'running' ? 'started' : 'completed'} in ${run.projectName}`,
    ts: run.createdAt,
    severity: run.statusGroup === 'failed' ? 'danger' : 'info',
  }))
  const deploymentEvents = deployments.map(deployment => ({
    id: `deployment-${deployment.id}`,
    type: 'deployment',
    actor: 'Backend',
    message: `published ${deployment.name || 'deployment'} ${deployment.version ? `v${deployment.version}` : ''} in ${deployment.projectName}`,
    ts: deployment.createdAt,
    severity: 'success',
  }))
  const connectionEvents = connections.map(connection => ({
    id: `connection-${connection.id}`,
    type: connection.status === 'failed' ? 'alert' : 'connection',
    actor: 'Vault',
    message: `${connection.name} credential is ${connection.status} for ${connection.environmentName}`,
    ts: connection.createdAt,
    severity: connection.status === 'failed' ? 'danger' : connection.status === 'degraded' ? 'warning' : 'success',
  }))

  return [...workspaceEvents, ...projectEvents, ...runEvents, ...deploymentEvents, ...connectionEvents]
    .sort((a, b) => new Date(b.ts) - new Date(a.ts))
}

export function useOverviewData() {
  const { api } = useAppSession()
  const hierarchy = useHierarchy()
  const scope = useSelectedScope()
  const [state, setState] = useState({ loading: true, error: '', runs: [], deployments: [], connections: [] })

  const scopedProjects = useMemo(() => {
    if (scope.projectId) return [scope.project].filter(Boolean)
    if (scope.workspaceId) return hierarchy.projectsForWorkspace(scope.workspaceId)
    return hierarchy.projects
  }, [hierarchy, scope.project, scope.projectId, scope.workspaceId])

  const projectKey = scopedProjects.map(project => project.id).join(',')

  useEffect(() => {
    let active = true
    async function load() {
      if (!hierarchy.loaded) return
      setState(prev => ({ ...prev, loading: true, error: '' }))
      try {
        const runGroups = await Promise.all(scopedProjects.map(project => api.runs(project.id).catch(() => []).then(rows => rows.map(run => normalizeRun(run, project, hierarchy)))))
        const deploymentGroups = await Promise.all(scopedProjects.map(project => api.deployments(project.id).catch(() => []).then(rows => rows.map(deployment => normalizeDeployment(deployment, project)))))
        const environmentRows = scopedProjects.flatMap(project => hierarchy.environmentsForProject(project.id).map(environment => ({ environment, project })))
        const connectionGroups = await Promise.all(environmentRows.map(({ environment, project }) => (
          api.connections(project.id, environment.id).catch(() => []).then(rows => rows.map(connection => normalizeConnection(connection, environment, project)))
        )))
        if (active) {
          setState({
            loading: false,
            error: '',
            runs: runGroups.flat().sort((a, b) => new Date(b.createdAt) - new Date(a.createdAt)),
            deployments: deploymentGroups.flat().sort((a, b) => new Date(b.createdAt) - new Date(a.createdAt)),
            connections: connectionGroups.flat(),
          })
        }
      } catch (err) {
        if (active) setState(prev => ({ ...prev, loading: false, error: err.message }))
      }
    }
    load()
    return () => {
      active = false
    }
  }, [api, hierarchy, hierarchy.loaded, projectKey, scopedProjects])

  const pipelines = scopedProjects.flatMap(project => hierarchy.pipelinesForProject(project.id))
  const environments = scopedProjects.flatMap(project => hierarchy.environmentsForProject(project.id))
  const healthSummary = {
    total: state.connections.length,
    healthy: state.connections.filter(connection => connection.status === 'healthy').length,
    degraded: state.connections.filter(connection => connection.status === 'degraded').length,
    failed: state.connections.filter(connection => connection.status === 'failed').length,
  }
  const events = buildEvents({
    workspaces: scope.workspaceId ? [scope.workspace].filter(Boolean) : hierarchy.workspaces,
    projects: scopedProjects,
    runs: state.runs,
    deployments: state.deployments,
    connections: state.connections,
  })
  const contextLabel = scope.projectId
    ? `${scope.workspace?.name || 'Workspace'} - ${scope.project?.name || 'Project'}`
    : scope.workspaceId
      ? `${scope.workspace?.name || 'Workspace'} - All projects`
      : 'All workspaces - All projects'

  return {
    ...state,
    events,
    healthSummary,
    scopedProjects,
    pipelines,
    environments,
    contextLabel,
    scope,
  }
}
