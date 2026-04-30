import { LoaderCircle } from 'lucide-react'

export default function Loader({ label }) {
  return <div className="loader"><LoaderCircle size={18} className="spin" /> {label}</div>
}
