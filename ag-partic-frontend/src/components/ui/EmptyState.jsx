import { FileText } from 'lucide-react'

export default function EmptyState({ title, text }) {
  return (
    <div className="empty">
      <FileText size={22} />
      <h3>{title}</h3>
      <p>{text}</p>
    </div>
  )
}
