/* eslint-disable react-refresh/only-export-components */
import { createContext, useCallback, useContext, useMemo, useState } from 'react'

const HierarchyContext = createContext(null)

const META_KEY = 'partic_ui_meta_v1'
const COLORS = ['#0071e3', '#34c759', '#ff9500', '#5856d6', '#ff3b30', '#00c7be']

function readMeta() {
  try {
    return JSON.parse(localStorage.getItem(META_KEY) || '{}')
  } catch {
    return {}
  }
}

function persistMeta(meta) {
  localStorage.setItem(META_KEY, JSON.stringify(meta))
}

function entityId(row, fallback = '') {
  return String(row?.id || row?.workspace_id || row?.project_id || row?.pipeline_id || row?.environment_id || fallback || '')
}

function hashIndex(value) {
  const text = String(value || '')
  let hash = 0
  for (let index = 0; index < text.length; index += 1) hash = ((hash << 5) - hash) + text.charCodeAt(index)
  return Math.abs(hash) % COLORS.length
}

function colorFor(id) {
  return COLORS[hashIndex(id)]
}

function dateFor(row, meta) {
  return row?.updated_at || row?.updatedAt || row?.created_at || row?.createdAt || meta?.lastUpdated || new Date().toISOString()
}

function workspaceDescription(name) {
  return `${name || 'Workspace'} projects, pipelines, environments, credentials, deployments, and runs.`
}

function projectDescription(name) {
  return `${name || 'Project'} runs the backend Klaviyo Profile Sync pipeline across environments.`
}

function normalizeWorkspace(row, meta = {}) {
  const id = entityId(row)
  const name = row?.name || row?.workspace_name || id || 'Workspace'
  return {
    ...row,
    id,
    name,
    color: meta.color || row?.color || colorFor(id),
    description: meta.description || row?.description || workspaceDescription(name),
    status: row?.status || 'active',
    lastUpdated: dateFor(row, meta),
  }
}

function normalizeProject(row, meta = {}) {
  const id = entityId(row)
  const workspaceId = String(row?.workspace_id || row?.workspaceId || row?.workspace || '')
  const name = row?.name || row?.project_name || id || 'Project'
  return {
    ...row,
    id,
    workspaceId,
    name,
    color: meta.color || row?.color || colorFor(id),
    description: meta.description || row?.description || projectDescription(name),
    status: row?.status || 'active',
    lastUpdated: dateFor(row, meta),
  }
}

function normalizePipeline(row) {
  const id = entityId(row)
  return {
    ...row,
    id,
    projectId: String(row?.project_id || row?.projectId || ''),
    workspaceId: String(row?.workspace_id || row?.workspaceId || ''),
    name: row?.name || row?.pipeline_name || 'Klaviyo Profile Sync',
    status: row?.status || 'active',
    lastUpdated: dateFor(row),
  }
}

function normalizeEnvironment(row) {
  const id = entityId(row)
  return {
    ...row,
    id,
    projectId: String(row?.project_id || row?.projectId || ''),
    workspaceId: String(row?.workspace_id || row?.workspaceId || ''),
    name: row?.name || row?.environment_name || 'environment',
    status: row?.status || 'healthy',
    lastUpdated: dateFor(row),
  }
}

export function HierarchyProvider({ children }) {
  const [rawWorkspaces, setRawWorkspaces] = useState([])
  const [rawProjects, setRawProjects] = useState([])
  const [rawPipelines, setRawPipelines] = useState([])
  const [rawEnvironments, setRawEnvironments] = useState([])
  const [uiMeta, setUiMeta] = useState(readMeta)
  const [loaded, setLoaded] = useState(false)

  const setEntityMeta = useCallback((kind, id, patch) => {
    setUiMeta(prev => {
      const next = {
        ...prev,
        [kind]: {
          ...(prev[kind] || {}),
          [id]: {
            ...((prev[kind] || {})[id] || {}),
            ...patch,
            lastUpdated: new Date().toISOString(),
          },
        },
      }
      persistMeta(next)
      return next
    })
  }, [])

  const setHierarchy = useCallback(({ workspaces = [], projects = [], pipelines = [], environments = [] }) => {
    setRawWorkspaces(workspaces)
    setRawProjects(projects)
    setRawPipelines(pipelines)
    setRawEnvironments(environments)
    setLoaded(true)
  }, [])

  const loadHierarchy = useCallback(async (api) => {
    const workspaceRows = await api.workspaces()
    const projectGroups = await Promise.all(workspaceRows.map(async workspace => {
      const workspaceId = entityId(workspace)
      const rows = await api.projects(workspaceId).catch(() => [])
      return rows.map(project => ({ ...project, workspace_id: workspaceId }))
    }))
    const projectRows = projectGroups.flat()
    const detailGroups = await Promise.all(projectRows.map(async project => {
      const projectId = entityId(project)
      const workspaceId = String(project.workspace_id || project.workspaceId || '')
      const [pipelines, environments] = await Promise.all([
        api.pipelines(projectId).catch(() => []),
        api.environments(projectId).catch(() => []),
      ])
      return {
        pipelines: pipelines.map(pipeline => ({ ...pipeline, project_id: projectId, workspace_id: workspaceId })),
        environments: environments.map(environment => ({ ...environment, project_id: projectId, workspace_id: workspaceId })),
      }
    }))
    const pipelineRows = detailGroups.flatMap(group => group.pipelines)
    const environmentRows = detailGroups.flatMap(group => group.environments)
    setHierarchy({ workspaces: workspaceRows, projects: projectRows, pipelines: pipelineRows, environments: environmentRows })
    return { workspaces: workspaceRows, projects: projectRows, pipelines: pipelineRows, environments: environmentRows }
  }, [setHierarchy])

  const value = useMemo(() => {
    const projectsBase = rawProjects.map(project => normalizeProject(project, uiMeta.projects?.[entityId(project)]))
    const pipelinesBase = rawPipelines.map(normalizePipeline)
    const environmentsBase = rawEnvironments.map(normalizeEnvironment)

    const environmentsForProject = (projectId) => environmentsBase.filter(environment => environment.projectId === projectId)
    const pipelinesForProject = (projectId) => pipelinesBase.filter(pipeline => pipeline.projectId === projectId)

    const projects = projectsBase.map(project => {
      const projectPipelines = pipelinesForProject(project.id)
      const projectEnvironments = environmentsForProject(project.id)
      return {
        ...project,
        pipelineCount: projectPipelines.length,
        envCount: projectEnvironments.length,
      }
    })

    const workspaces = rawWorkspaces.map(workspace => {
      const id = entityId(workspace)
      const normalized = normalizeWorkspace(workspace, uiMeta.workspaces?.[id])
      const workspaceProjects = projects.filter(project => project.workspaceId === id)
      return {
        ...normalized,
        projectCount: workspaceProjects.length,
        pipelineCount: workspaceProjects.reduce((sum, project) => sum + project.pipelineCount, 0),
        envCount: workspaceProjects.reduce((sum, project) => sum + project.envCount, 0),
      }
    })

    const getWorkspace = workspaceId => workspaces.find(workspace => workspace.id === workspaceId)
    const getProject = projectId => projects.find(project => project.id === projectId)
    const getPipeline = pipelineId => pipelinesBase.find(pipeline => pipeline.id === pipelineId)
    const getEnvironment = environmentId => environmentsBase.find(environment => environment.id === environmentId)
    const projectsForWorkspace = workspaceId => projects.filter(project => project.workspaceId === workspaceId)

    return {
      loaded,
      workspaces,
      projects,
      pipelines: pipelinesBase,
      environments: environmentsBase,
      setHierarchy,
      loadHierarchy,
      setEntityMeta,
      getWorkspace,
      getProject,
      getPipeline,
      getEnvironment,
      projectsForWorkspace,
      pipelinesForProject,
      environmentsForProject,
      workspacePath: workspaceId => `/workspaces/${workspaceId}/projects`,
      projectPath: (workspaceId, projectId) => `/workspaces/${workspaceId}/projects/${projectId}`,
    }
  }, [rawWorkspaces, rawProjects, rawPipelines, rawEnvironments, uiMeta, loaded, setHierarchy, loadHierarchy, setEntityMeta])

  return <HierarchyContext.Provider value={value}>{children}</HierarchyContext.Provider>
}

export function useHierarchy() {
  const value = useContext(HierarchyContext)
  if (!value) throw new Error('useHierarchy must be used inside HierarchyProvider')
  return value
}
