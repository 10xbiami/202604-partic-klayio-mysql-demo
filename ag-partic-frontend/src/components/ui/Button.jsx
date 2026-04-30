export default function Button({ children, icon, variant = 'primary', size = '', className = '', type = 'button', ...props }) {
  const mappedVariant = variant === 'outline' ? 'secondary' : variant
  return (
    <button type={type} className={`button ${mappedVariant} ${size} ${className}`.trim()} {...props}>
      {icon || null}
      {children}
    </button>
  )
}
