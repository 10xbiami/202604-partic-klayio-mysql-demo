import { Search } from 'lucide-react'

export default function SearchInput({ value, onChange, placeholder = 'Search...', style }) {
  return (
    <label className="search-input" style={style}>
      <Search size={14} />
      <input value={value} onChange={event => onChange(event.target.value)} placeholder={placeholder} />
    </label>
  )
}
