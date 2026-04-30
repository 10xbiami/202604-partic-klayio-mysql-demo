import { X } from 'lucide-react'

export default function Notice({ tone = 'info', onDismiss, children }) {
  return (
    <div className={`notice ${tone}`}>
      <span>{children}</span>
      {onDismiss ? <button onClick={onDismiss} type="button"><X size={14} /></button> : null}
    </div>
  )
}
