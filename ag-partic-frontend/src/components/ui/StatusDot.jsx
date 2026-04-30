export default function StatusDot({ status = 'healthy', size = 8 }) {
  const normalized = String(status).toLowerCase()
  const color = normalized.includes('fail') || normalized.includes('error') || normalized.includes('disconnect')
    ? '#ff3b30'
    : normalized.includes('degrad') || normalized.includes('warn')
      ? '#ff9500'
      : normalized.includes('running') || normalized.includes('pending')
        ? '#0071e3'
        : '#34c759'

  return <span className="status-dot" style={{ width: size, height: size, background: color }} />
}
