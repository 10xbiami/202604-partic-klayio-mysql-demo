export default function Metric({ icon, label, value }) {
  return (
    <div className="metric">
      {icon ? <div className="metric-icon">{icon}</div> : null}
      <span>{label}</span>
      <strong>{value}</strong>
    </div>
  )
}
