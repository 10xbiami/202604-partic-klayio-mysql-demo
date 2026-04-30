const API_BASE = import.meta.env.VITE_API_BASE || ''

function normalizeError(status, body) {
  if (!body) return `Request failed with ${status}`
  if (typeof body === 'string') return body
  return body.error || body.message || body.detail || `Request failed with ${status}`
}

export function unwrapList(payload, key) {
  if (Array.isArray(payload)) return payload
  if (!payload || typeof payload !== 'object') return []
  if (Array.isArray(payload[key])) return payload[key]
  if (Array.isArray(payload.items)) return payload.items
  if (Array.isArray(payload.data)) return payload.data
  return []
}

export function unwrapOne(payload, key) {
  if (!payload || typeof payload !== 'object') return payload
  return payload[key] || payload
}

export class ApiClient {
  constructor(getToken) {
    this.getToken = getToken
  }

  async request(path, { method = 'GET', body, token = true, headers = {} } = {}) {
    const requestHeaders = { ...headers }
    if (body !== undefined) requestHeaders['Content-Type'] = 'application/json'
    const bearer = this.getToken?.()
    if (token && bearer) requestHeaders.Authorization = `Bearer ${bearer}`

    const response = await fetch(`${API_BASE}${path}`, {
      method,
      headers: requestHeaders,
      body: body === undefined ? undefined : JSON.stringify(body),
    })

    const contentType = response.headers.get('content-type') || ''
    const payload = contentType.includes('application/json')
      ? await response.json().catch(() => null)
      : await response.text().catch(() => '')

    if (!response.ok) throw new Error(normalizeError(response.status, payload))
    return payload || null
  }

  createUser(input) {
    return this.request('/api/users', { method: 'POST', body: input, token: false })
  }

  login(input) {
    return this.request('/api/login', { method: 'POST', body: input, token: false })
  }

  logout() {
    return this.request('/api/logout', { method: 'POST' })
  }

  workspaces() {
    return this.request('/api/workspaces').then(payload => unwrapList(payload, 'workspaces'))
  }

  createWorkspace(name) {
    return this.request('/api/workspaces', { method: 'POST', body: { name } }).then(payload => unwrapOne(payload, 'workspace'))
  }

  projects(workspaceId) {
    return this.request(`/api/workspaces/${workspaceId}/projects`).then(payload => unwrapList(payload, 'projects'))
  }

  createProject(workspaceId, name) {
    return this.request(`/api/workspaces/${workspaceId}/projects`, { method: 'POST', body: { name } })
  }

  pipelines(projectId) {
    return this.request(`/api/projects/${projectId}/pipelines`).then(payload => unwrapList(payload, 'pipelines'))
  }

  environments(projectId) {
    return this.request(`/api/projects/${projectId}/environments`).then(payload => unwrapList(payload, 'environments'))
  }

  createEnvironment(projectId, name) {
    return this.request(`/api/projects/${projectId}/environments`, { method: 'POST', body: { name } }).then(payload => unwrapOne(payload, 'environment'))
  }

  connections(projectId, environmentId) {
    return this.request(`/api/projects/${projectId}/environments/${environmentId}/connections`).then(payload => unwrapList(payload, 'connections'))
  }

  connectPrivateKey(projectId, environmentId, input) {
    return this.request(`/api/projects/${projectId}/environments/${environmentId}/klaviyo/connect`, { method: 'POST', body: input })
  }

  startOAuth(projectId, environmentId, input) {
    return this.request(`/api/projects/${projectId}/environments/${environmentId}/klaviyo/oauth/start`, { method: 'POST', body: input })
  }

  updateConnection(projectId, environmentId, connectionId, input) {
    return this.request(`/api/projects/${projectId}/environments/${environmentId}/connections/${connectionId}`, { method: 'PATCH', body: input })
  }

  disconnect(projectId, environmentId, connectionId) {
    return this.request(`/api/projects/${projectId}/environments/${environmentId}/connections/${connectionId}`, { method: 'DELETE' })
  }

  deployments(projectId, environmentId) {
    const path = environmentId ? `/api/projects/${projectId}/environments/${environmentId}/deployments` : `/api/projects/${projectId}/deployments`
    return this.request(path).then(payload => unwrapList(payload, 'deployments'))
  }

  createDeployment(projectId, pipelineId, input) {
    return this.request(`/api/projects/${projectId}/pipelines/${pipelineId}/deployments`, { method: 'POST', body: input }).then(payload => unwrapOne(payload, 'deployment'))
  }

  runs(projectId, environmentId) {
    const path = environmentId ? `/api/projects/${projectId}/environments/${environmentId}/runs` : `/api/projects/${projectId}/runs`
    return this.request(path).then(payload => unwrapList(payload, 'runs'))
  }

  run(projectId, runId) {
    return this.request(`/api/projects/${projectId}/runs/${runId}`).then(payload => unwrapOne(payload, 'run'))
  }

  execute(projectId, pipelineId, input) {
    return this.request(`/api/projects/${projectId}/pipelines/${pipelineId}/execute`, { method: 'POST', body: input })
  }
}

export { API_BASE }
