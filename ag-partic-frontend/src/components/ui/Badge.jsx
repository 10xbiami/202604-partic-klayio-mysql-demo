const variantToTone = {
  success: 'success',
  warning: 'warning',
  failed: 'danger',
  danger: 'danger',
  running: 'info',
  draft: 'muted',
  muted: 'muted',
  info: 'info',
}

export default function Badge({ tone, variant, children }) {
  const resolved = tone || variantToTone[variant] || 'info'
  return <span className={`badge ${resolved}`}>{children}</span>
}
