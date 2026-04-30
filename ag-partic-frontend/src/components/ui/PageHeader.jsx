export default function PageHeader({ title, subtitle, eyebrow = 'Overview', actions }) {
  return (
    <div className="page-header-v2">
      <div>
        {eyebrow ? <div className="eyebrow">{eyebrow}</div> : null}
        <h1 className="text-page-title">{title}</h1>
        {subtitle ? <p>{subtitle}</p> : null}
      </div>
      {actions ? <div className="page-header-actions">{actions}</div> : null}
    </div>
  )
}
