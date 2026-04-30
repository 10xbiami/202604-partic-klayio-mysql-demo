import {
  AlertTriangle,
  Bell,
  Boxes,
  Box,
  CheckCircle,
  ChevronsUpDown,
  GitBranch,
  Info,
  LogOut,
  RefreshCcw,
  Settings,
  User,
} from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { Link, useLocation, useNavigate } from 'react-router-dom'
import { useAppSession, useSelectedScope } from '../../context/AppSessionContext'
import { useHierarchy } from '../../context/HierarchyContext'

function ParticMark() {
  return (
    <div className="top-mark">
      <div className="top-mark-left" />
      <div className="top-mark-right" />
    </div>
  )
}

function Slash() {
  return <span className="top-slash">/</span>
}

function HeaderButton({ icon: Icon, children, onClick, disabled = false, minWidth }) {
  return (
    <button className="header-button" style={{ minWidth }} onClick={onClick} disabled={disabled}>
      {Icon ? <Icon size={14} /> : null}
      {children}
      <ChevronsUpDown size={13} className="muted-icon" />
    </button>
  )
}

function Dropdown({ title, children, onClose, width = 260 }) {
  const ref = useRef(null)

  useEffect(() => {
    const handler = event => {
      if (ref.current && !ref.current.contains(event.target)) onClose()
    }
    document.addEventListener('mousedown', handler)
    return () => document.removeEventListener('mousedown', handler)
  }, [onClose])

  return (
    <div className="top-dropdown" style={{ width }} ref={ref}>
      <div className="top-dropdown-title">{title}</div>
      {children}
    </div>
  )
}

function DropdownItem({ active, color, icon: Icon, label, helper, onClick }) {
  return (
    <button className={`dropdown-item ${active ? 'active' : ''}`} onClick={onClick}>
      {color ? <span className="dropdown-color" style={{ background: color }} /> : null}
      {Icon ? <Icon size={14} /> : null}
      <span className="dropdown-copy">
        <span>{label}</span>
        {helper ? <small>{helper}</small> : null}
      </span>
      {active ? <CheckCircle size={13} className="success-icon" /> : null}
    </button>
  )
}

function DropdownDivider() {
  return <div className="dropdown-divider" />
}

const notifications = [
  { id: 1, icon: AlertTriangle, color: '#ff3b30', title: 'Run Failed', body: 'A recent Klaviyo sync needs attention', time: '2m ago', unread: true },
  { id: 2, icon: Info, color: '#0071e3', title: 'Deployment Ready', body: 'Published versions can now be triggered by API key', time: '18m ago', unread: true },
  { id: 3, icon: CheckCircle, color: '#34c759', title: 'Connection Healthy', body: 'MySQL target checks completed', time: '1h ago', unread: false },
]

function NotificationsPanel({ onClose }) {
  const [items, setItems] = useState(notifications)
  const ref = useRef(null)

  useEffect(() => {
    const handler = event => {
      if (ref.current && !ref.current.contains(event.target)) onClose()
    }
    document.addEventListener('mousedown', handler)
    return () => document.removeEventListener('mousedown', handler)
  }, [onClose])

  return (
    <div className="notifications-panel" ref={ref}>
      <div className="notifications-head">
        <span>Notifications</span>
        <button onClick={() => setItems(prev => prev.map(item => ({ ...item, unread: false })))}>Mark all read</button>
      </div>
      {items.map(item => {
        const Icon = item.icon
        return (
          <button key={item.id} className={`notification-item ${item.unread ? 'unread' : ''}`} onClick={() => setItems(prev => prev.map(row => row.id === item.id ? { ...row, unread: false } : row))}>
            <Icon size={15} style={{ color: item.color }} />
            <span>
              <strong>{item.title}</strong>
              <small>{item.body}</small>
            </span>
            <em>{item.time}</em>
          </button>
        )
      })}
    </div>
  )
}

function IconButton({ children, onClick, title, active = false }) {
  return (
    <button className={`top-icon-button ${active ? 'active' : ''}`} onClick={onClick} title={title}>
      {children}
    </button>
  )
}

export default function TopNav({ onRefresh }) {
  const [workspaceOpen, setWorkspaceOpen] = useState(false)
  const [projectOpen, setProjectOpen] = useState(false)
  const [pipelineOpen, setPipelineOpen] = useState(false)
  const [notificationsOpen, setNotificationsOpen] = useState(false)
  const [userMenuOpen, setUserMenuOpen] = useState(false)
  const hierarchy = useHierarchy()
  const session = useAppSession()
  const scope = useSelectedScope()
  const navigate = useNavigate()
  const location = useLocation()

  const selectAllWorkspaces = () => {
    session.clearScope()
    navigate('/workspaces')
  }

  const selectWorkspace = (workspace) => {
    session.selectWorkspace(workspace.id)
    navigate(hierarchy.workspacePath(workspace.id))
  }

  const selectAllProjects = () => {
    session.selectProject(null)
    navigate(hierarchy.workspacePath(scope.workspaceId))
  }

  const selectProject = (project) => {
    session.selectWorkspace(project.workspaceId)
    session.selectProject(project.id)
    navigate(hierarchy.projectPath(project.workspaceId, project.id))
  }

  const selectPipeline = (pipeline) => {
    session.selectPipeline(pipeline.id)
    navigate(hierarchy.projectPath(scope.workspaceId, scope.projectId))
  }

  return (
    <nav className="mock-topnav">
      <Link to="/workspaces" className="top-brand" title="Partic">
        <ParticMark />
      </Link>
      <Slash />

      <div className="top-selector">
        <HeaderButton icon={Boxes} onClick={() => setWorkspaceOpen(open => !open)} minWidth={scope.workspace ? 0 : 150}>
          <span className="selector-label">{scope.workspace?.name || 'All workspaces'}</span>
        </HeaderButton>
        {workspaceOpen ? (
          <Dropdown title="Workspaces" onClose={() => setWorkspaceOpen(false)}>
            <DropdownItem active={!scope.workspaceId} icon={Boxes} label="All workspaces" helper="Global overview" onClick={() => { selectAllWorkspaces(); setWorkspaceOpen(false) }} />
            <DropdownDivider />
            {hierarchy.workspaces.map(workspace => (
              <DropdownItem key={workspace.id} active={scope.workspaceId === workspace.id} color={workspace.color} label={workspace.name} helper={`${workspace.projectCount} projects`} onClick={() => { selectWorkspace(workspace); setWorkspaceOpen(false) }} />
            ))}
          </Dropdown>
        ) : null}
      </div>

      <Slash />

      <div className="top-selector">
        <HeaderButton icon={Box} onClick={() => scope.workspace && setProjectOpen(open => !open)} disabled={!scope.workspace} minWidth={scope.workspace ? 0 : 140}>
          <span className="selector-label wide">{scope.project?.name || 'All projects'}</span>
        </HeaderButton>
        {projectOpen ? (
          <Dropdown title="Projects" onClose={() => setProjectOpen(false)} width={280}>
            <DropdownItem active={!scope.projectId} icon={Box} label="All projects" helper="Workspace overview" onClick={() => { selectAllProjects(); setProjectOpen(false) }} />
            <DropdownDivider />
            {hierarchy.projectsForWorkspace(scope.workspaceId).map(project => (
              <DropdownItem key={project.id} active={scope.projectId === project.id} color={project.color} label={project.name} helper={`${project.pipelineCount} pipelines`} onClick={() => { selectProject(project); setProjectOpen(false) }} />
            ))}
          </Dropdown>
        ) : null}
      </div>

      {scope.project ? (
        <>
          <Slash />
          <div className="top-selector">
            <HeaderButton icon={GitBranch} onClick={() => setPipelineOpen(open => !open)}>
              <span className="selector-label wider">{scope.pipeline?.name || 'Default pipeline'}</span>
            </HeaderButton>
            {pipelineOpen ? (
              <Dropdown title="Pipelines" onClose={() => setPipelineOpen(false)} width={320}>
                {hierarchy.pipelinesForProject(scope.projectId).map(pipeline => (
                  <DropdownItem key={pipeline.id} active={scope.pipelineId === pipeline.id} icon={GitBranch} label={pipeline.name} helper="Backend default pipeline" onClick={() => { selectPipeline(pipeline); setPipelineOpen(false) }} />
                ))}
                {!hierarchy.pipelinesForProject(scope.projectId).length ? <div className="dropdown-empty">No backend pipeline returned yet.</div> : null}
              </Dropdown>
            ) : null}
          </div>
        </>
      ) : null}

      <div className="top-spacer" />

      <IconButton title="Refresh" onClick={onRefresh}>
        <RefreshCcw size={15} />
      </IconButton>

      <div className="top-menu-anchor">
        <IconButton title="Notifications" active={notificationsOpen} onClick={() => setNotificationsOpen(open => !open)}>
          <Bell size={16} />
        </IconButton>
        <span className="top-unread-dot" />
        {notificationsOpen ? <NotificationsPanel onClose={() => setNotificationsOpen(false)} /> : null}
      </div>

      <div className="top-menu-anchor">
        <button className="avatar-button" onClick={() => setUserMenuOpen(open => !open)} title="Account">
          <span>PA</span>
        </button>
        {userMenuOpen ? (
          <div className="user-menu">
            <div className="user-menu-head">
              <strong>Partic Admin</strong>
              <span>{location.hostname}</span>
            </div>
            <button><User size={14} /> Profile</button>
            <button><Settings size={14} /> Settings</button>
            <button className="danger" onClick={() => { setUserMenuOpen(false); session.logout(); navigate('/login') }}><LogOut size={14} /> Sign out</button>
          </div>
        ) : null}
      </div>
    </nav>
  )
}
