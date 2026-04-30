export function statusTone(status = '') {
  const normalized = String(status).toLowerCase()
  if (['completed', 'success', 'active', 'connected', 'healthy'].includes(normalized)) return 'success'
  if (['running', 'pending', 'queued'].includes(normalized)) return 'info'
  if (['failed', 'error'].includes(normalized)) return 'danger'
  if (['disconnected', 'inactive', 'deleted'].includes(normalized)) return 'muted'
  return 'info'
}

export function formatDate(value) {
  if (!value) return '-'
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return value
  return new Intl.DateTimeFormat(undefined, { dateStyle: 'medium', timeStyle: 'short' }).format(date)
}

export function duration(start, end) {
  if (!start || !end) return '-'
  const ms = new Date(end).getTime() - new Date(start).getTime()
  if (!Number.isFinite(ms) || ms < 0) return '-'
  const seconds = Math.round(ms / 1000)
  if (seconds < 60) return `${seconds}s`
  return `${Math.floor(seconds / 60)}m ${seconds % 60}s`
}

export function deploymentLabel(deployment) {
  return `${deployment.name || deployment.id} ${deployment.version ? `(v${deployment.version})` : ''}`
}

export function timeAgo(value) {
  if (!value) return 'just now'
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return value
  const diff = Date.now() - date.getTime()
  if (diff < 60000) return 'just now'
  if (diff < 3600000) return `${Math.round(diff / 60000)}m ago`
  if (diff < 86400000) return `${Math.round(diff / 3600000)}h ago`
  return `${Math.round(diff / 86400000)}d ago`
}

export function runStatusGroup(status = '') {
  const normalized = String(status).toLowerCase()
  if (['completed', 'complete', 'done', 'success', 'succeeded'].includes(normalized)) return 'done'
  if (['running', 'pending', 'queued'].includes(normalized)) return 'running'
  if (['failed', 'error'].includes(normalized)) return 'failed'
  return normalized || 'unknown'
}

export function isRunActive(status = '') {
  return ['running', 'pending', 'queued'].includes(String(status).toLowerCase())
}

export function isRunComplete(status = '') {
  return ['completed', 'complete', 'done', 'success', 'succeeded'].includes(String(status).toLowerCase())
}

// Returns 0-100, or null when the run is active but no total is known (indeterminate).
export function runProgress(run = {}) {
  if (isRunComplete(run.status)) return 100

  const raw = run.progress_pct ?? run.progress_percent
  if (raw == null || raw === '') {
    return isRunActive(run.status) ? null : 0
  }

  const value = Number(raw)
  if (!Number.isFinite(value)) return isRunActive(run.status) ? null : 0
  return Math.max(0, Math.min(100, Math.round(value)))
}

export function runRowsSynced(run = {}) {
  return Number(run.total_upserted ?? run.rowsOut ?? run.rows_out ?? run.total_profiles ?? run.rowsIn ?? 0) || 0
}
