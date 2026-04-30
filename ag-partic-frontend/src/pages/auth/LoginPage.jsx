import { useState } from 'react'
import { Navigate, useNavigate } from 'react-router-dom'
import { Activity, GitBranch, LoaderCircle, ShieldCheck } from 'lucide-react'
import Button from '../../components/ui/Button'
import Notice from '../../components/ui/Notice'
import { useAppSession } from '../../context/AppSessionContext'

export default function LoginPage() {
  const session = useAppSession()
  const navigate = useNavigate()
  const [mode, setMode] = useState('login')
  const [form, setForm] = useState({ username: '', password: '' })
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')

  if (session.isAuthenticated) return <Navigate to="/workspaces" replace />

  const submit = async (event) => {
    event.preventDefault()
    setError('')
    setLoading(true)
    try {
      if (mode === 'register') await session.api.createUser(form)
      const payload = await session.api.login(form)
      session.storeToken(payload)
      navigate('/workspaces', { replace: true })
    } catch (err) {
      setError(err.message)
    } finally {
      setLoading(false)
    }
  }

  return (
    <div className="login-screen">
      <section className="login-brand">
        <div className="brand large"><span className="brand-mark">P</span><span>Partic</span></div>
        <h1>Operational ETL for Klaviyo to MySQL.</h1>
        <p>Workspace, project, environment, deployment, and run flows are wired to the Temporal prototype backend.</p>
        <div className="feature-list">
          <span><ShieldCheck size={15} /> Vault-backed credentials</span>
          <span><GitBranch size={15} /> Versioned deployments</span>
          <span><Activity size={15} /> Polling run monitor</span>
        </div>
      </section>
      <section className="login-panel">
        <form className="auth-card" onSubmit={submit}>
          <div>
            <div className="eyebrow">{mode === 'login' ? 'Sign in' : 'Create account'}</div>
            <h2>{mode === 'login' ? 'Welcome back' : 'Start a workspace'}</h2>
          </div>
          <label>
            <span>Username</span>
            <input value={form.username} onChange={event => setForm({ ...form, username: event.target.value })} autoComplete="username" required />
          </label>
          <label>
            <span>Password</span>
            <input type="password" value={form.password} onChange={event => setForm({ ...form, password: event.target.value })} autoComplete={mode === 'login' ? 'current-password' : 'new-password'} required minLength={8} />
          </label>
          {error ? <Notice tone="danger">{error}</Notice> : null}
          <Button className="wide" type="submit" disabled={loading}>
            {loading ? <LoaderCircle size={15} className="spin" /> : null}
            {mode === 'login' ? 'Sign in' : 'Create and sign in'}
          </Button>
          <Button variant="text" className="wide" onClick={() => setMode(mode === 'login' ? 'register' : 'login')}>
            {mode === 'login' ? 'Create an account' : 'Use an existing account'}
          </Button>
        </form>
      </section>
    </div>
  )
}
