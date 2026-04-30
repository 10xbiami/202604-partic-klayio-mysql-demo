/* eslint-disable react-refresh/only-export-components */
import { createContext, useCallback, useContext, useMemo, useState, useEffect } from 'react'
import { useParams } from 'react-router-dom'
import { ApiClient } from '../utils/api'
import { useHierarchy } from './HierarchyContext'

const AppSessionContext = createContext(null)

const TOKEN_KEY = 'partic_token'
const TOKEN_EXPIRY_KEY = 'partic_token_expires_at'
const SCOPE_KEYS = {
  workspace: 'partic_selected_workspace_id',
  project: 'partic_selected_project_id',
  pipeline: 'partic_selected_pipeline_id',
  environment: 'partic_selected_environment_id',
}

function readStored(key) {
  return localStorage.getItem(key) || ''
}

function writeStored(key, value) {
  if (value) localStorage.setItem(key, value)
  else localStorage.removeItem(key)
}

export function AppSessionProvider({ children }) {
  const [token, setToken] = useState(() => readStored(TOKEN_KEY))
  const [expiresAt, setExpiresAt] = useState(() => readStored(TOKEN_EXPIRY_KEY))
  const [selectedWorkspaceId, setSelectedWorkspaceId] = useState(() => readStored(SCOPE_KEYS.workspace))
  const [selectedProjectId, setSelectedProjectId] = useState(() => readStored(SCOPE_KEYS.project))
  const [selectedPipelineId, setSelectedPipelineId] = useState(() => readStored(SCOPE_KEYS.pipeline))
  const [selectedEnvironmentId, setSelectedEnvironmentId] = useState(() => readStored(SCOPE_KEYS.environment))
  const api = useMemo(() => new ApiClient(() => readStored(TOKEN_KEY) || token), [token])

  useEffect(() => writeStored(SCOPE_KEYS.workspace, selectedWorkspaceId), [selectedWorkspaceId])
  useEffect(() => writeStored(SCOPE_KEYS.project, selectedProjectId), [selectedProjectId])
  useEffect(() => writeStored(SCOPE_KEYS.pipeline, selectedPipelineId), [selectedPipelineId])
  useEffect(() => writeStored(SCOPE_KEYS.environment, selectedEnvironmentId), [selectedEnvironmentId])

  const storeToken = (payload) => {
    const nextToken = payload?.token || ''
    setToken(nextToken)
    writeStored(TOKEN_KEY, nextToken)
    if (payload?.expires_at) {
      setExpiresAt(payload.expires_at)
      writeStored(TOKEN_EXPIRY_KEY, payload.expires_at)
    }
  }

  const clearScope = useCallback(() => {
    setSelectedWorkspaceId('')
    setSelectedProjectId('')
    setSelectedPipelineId('')
    setSelectedEnvironmentId('')
  }, [])

  const clearToken = () => {
    setToken('')
    setExpiresAt('')
    writeStored(TOKEN_KEY, '')
    writeStored(TOKEN_EXPIRY_KEY, '')
  }

  const logout = async () => {
    try {
      if (token) await api.logout()
    } finally {
      clearToken()
      clearScope()
    }
  }

  const selectWorkspace = useCallback((workspaceId) => {
    setSelectedWorkspaceId(workspaceId || '')
    setSelectedProjectId('')
    setSelectedPipelineId('')
    setSelectedEnvironmentId('')
  }, [])

  const selectProject = useCallback((projectId) => {
    setSelectedProjectId(projectId || '')
    setSelectedPipelineId('')
    setSelectedEnvironmentId('')
  }, [])

  const selectPipeline = useCallback((pipelineId) => {
    setSelectedPipelineId(pipelineId || '')
    setSelectedEnvironmentId('')
  }, [])

  const selectEnvironment = useCallback((environmentId) => {
    setSelectedEnvironmentId(environmentId || '')
  }, [])

  const syncSelection = useCallback(({ workspaceId, projectId, pipelineId, environmentId }) => {
    if (!workspaceId && !projectId && !pipelineId && !environmentId) return
    setSelectedWorkspaceId(prev => workspaceId || prev)
    setSelectedProjectId(prev => projectId || prev)
    setSelectedPipelineId(prev => pipelineId || prev)
    setSelectedEnvironmentId(prev => environmentId || prev)
  }, [])

  return (
    <AppSessionContext.Provider value={{
      api,
      token,
      expiresAt,
      isAuthenticated: Boolean(token),
      selectedWorkspaceId,
      selectedProjectId,
      selectedPipelineId,
      selectedEnvironmentId,
      storeToken,
      clearToken,
      clearScope,
      logout,
      selectWorkspace,
      selectProject,
      selectPipeline,
      selectEnvironment,
      syncSelection,
    }}>
      {children}
    </AppSessionContext.Provider>
  )
}

export function useAppSession() {
  const value = useContext(AppSessionContext)
  if (!value) throw new Error('useAppSession must be used inside AppSessionProvider')
  return value
}

export function useSelectedScope() {
  const session = useAppSession()
  const hierarchy = useHierarchy()
  const workspace = session.selectedWorkspaceId ? hierarchy.getWorkspace(session.selectedWorkspaceId) : null
  const project = session.selectedProjectId ? hierarchy.getProject(session.selectedProjectId) : null
  const pipeline = session.selectedPipelineId ? hierarchy.getPipeline(session.selectedPipelineId) : (project ? hierarchy.pipelinesForProject(project.id)[0] : null)
  const environment = session.selectedEnvironmentId ? hierarchy.getEnvironment(session.selectedEnvironmentId) : null

  return {
    workspace,
    project,
    pipeline,
    environment,
    workspaceId: workspace?.id || session.selectedWorkspaceId || '',
    projectId: project?.id || session.selectedProjectId || '',
    pipelineId: pipeline?.id || session.selectedPipelineId || '',
    environmentId: environment?.id || session.selectedEnvironmentId || '',
    isWorkspaceSelected: Boolean(workspace),
    isProjectSelected: Boolean(workspace && project),
    isPipelineSelected: Boolean(workspace && project && pipeline),
    isEnvironmentSelected: Boolean(workspace && project && pipeline && environment),
  }
}

export function useRouteSelectionSync() {
  const params = useParams()
  const { syncSelection } = useAppSession()

  useEffect(() => {
    syncSelection({
      workspaceId: params.workspaceId,
      projectId: params.projectId,
      pipelineId: params.pipelineId,
      environmentId: params.environmentId,
    })
  }, [params.workspaceId, params.projectId, params.pipelineId, params.environmentId, syncSelection])
}
