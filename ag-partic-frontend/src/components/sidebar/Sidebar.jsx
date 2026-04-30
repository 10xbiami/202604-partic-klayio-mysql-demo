import { useState } from 'react'
import { NavLink, useLocation } from 'react-router-dom'
import {
  ChevronDown,
  ChevronLeft,
  ChevronRight,
  HelpCircle,
  Settings,
} from 'lucide-react'
import { useSelectedScope } from '../../context/AppSessionContext'
import { useHierarchy } from '../../context/HierarchyContext'
import { buildSidebarNav } from './navigation'

function entriesFor(item) {
  return item.entries || item.items || []
}

function isPathActive(path, pathname, end = false) {
  if (!path) return false
  if (end) return pathname === path
  return pathname === path || pathname.startsWith(`${path}/`)
}

function isEntryActive(entry, pathname) {
  return isPathActive(entry.path, pathname, entry.end) || entriesFor(entry).some(child => isEntryActive(child, pathname))
}

function NavItem({ item, collapsed, depth = 0 }) {
  const location = useLocation()
  const Icon = item.icon
  const active = isPathActive(item.path, location.pathname, item.end)
  const iconSize = 15

  return (
    <NavLink
      to={item.path}
      end={item.end}
      className={`sidebar-v2-item ${active ? 'active' : ''}`}
      style={{ paddingLeft: collapsed ? undefined : 12 + (depth * 14) }}
      title={collapsed ? item.label : undefined}
    >
      <span className="sidebar-v2-icon" aria-hidden="true">
        <Icon size={iconSize} strokeWidth={2} />
      </span>
      {!collapsed ? (
        <>
          <span>{item.label}</span>
          {item.badge ? <em>{item.badge}</em> : null}
        </>
      ) : null}
    </NavLink>
  )
}

function NavGroup({ config, collapsed, depth = 0 }) {
  const location = useLocation()
  const entries = entriesFor(config)
  const active = isEntryActive(config, location.pathname)
  const [open, setOpen] = useState(true)
  const Icon = config.icon
  const label = config.group || config.label
  const isTopLevel = depth === 0

  if (collapsed) {
    return (
      <div className={`sidebar-v2-group compact ${isTopLevel ? '' : 'nested'}`}>
        {isTopLevel ? (
          <div className="sidebar-v2-title collapsed-spacer" aria-hidden="true">
            <span>{label}</span>
            <ChevronDown size={11} />
          </div>
        ) : null}
        {!isTopLevel && config.path && Icon ? <NavItem item={{ label, icon: Icon, path: config.path }} collapsed depth={depth} /> : null}
        {entries.map(entry => entriesFor(entry).length
          ? <NavGroup key={entry.group || entry.label} config={entry} collapsed depth={depth + 1} />
          : <NavItem key={`${entry.label}-${entry.path}`} item={entry} collapsed depth={depth} />)}
      </div>
    )
  }

  return (
    <div className={`sidebar-v2-group ${isTopLevel ? '' : 'nested'}`}>
      {isTopLevel ? (
        <button className={`sidebar-v2-title ${active ? 'active' : ''}`} onClick={() => setOpen(value => !value)}>
          <span>{label}</span>
          {open ? <ChevronDown size={11} /> : <ChevronRight size={11} />}
        </button>
      ) : (
        <div className="sidebar-v2-subgroup-head" style={{ paddingLeft: Math.max(0, depth - 1) * 14 }}>
          <button type="button" onClick={() => setOpen(value => !value)} aria-label={`${open ? 'Collapse' : 'Expand'} ${label}`}>
            {open ? <ChevronDown size={12} /> : <ChevronRight size={12} />}
          </button>
          {config.path ? (
            <NavLink to={config.path} className={isPathActive(config.path, location.pathname, true) ? 'active' : ''}>
              {Icon ? <Icon size={14} /> : null}
              <span>{label}</span>
            </NavLink>
          ) : (
            <button type="button" className={active ? 'active' : ''} onClick={() => setOpen(value => !value)}>
              {Icon ? <Icon size={14} /> : null}
              <span>{label}</span>
            </button>
          )}
        </div>
      )}

      {open ? entries.map(entry => entriesFor(entry).length
        ? <NavGroup key={entry.group || entry.label} config={entry} collapsed={collapsed} depth={depth + 1} />
        : <NavItem key={`${entry.label}-${entry.path}`} item={entry} collapsed={collapsed} depth={depth} />) : null}
    </div>
  )
}

export default function Sidebar({ open, onToggle, onHoverStart, onHoverEnd }) {
  const collapsed = !open
  const scope = useSelectedScope()
  const hierarchy = useHierarchy()
  const navConfig = buildSidebarNav({ hierarchy, scope })

  return (
    <aside className={`sidebar-v2 ${collapsed ? 'collapsed' : ''}`} onMouseEnter={onHoverStart} onMouseLeave={onHoverEnd}>
      <div className="sidebar-v2-scroll">
        {navConfig.map(config => <NavGroup key={config.group} config={config} collapsed={collapsed} />)}
        {!collapsed && scope.workspaceId && scope.projectId ? (
          <div className="sidebar-v2-note">
            <span>Backend map</span>
            <strong>Default pipeline only</strong>
          </div>
        ) : null}
      </div>
      <div className="sidebar-v2-footer">
        <button title="Settings">
          <span className="sidebar-v2-icon" aria-hidden="true"><Settings size={15} strokeWidth={2} /></span>
          {!collapsed ? 'Settings' : null}
        </button>
        <button title="Help">
          <span className="sidebar-v2-icon" aria-hidden="true"><HelpCircle size={15} strokeWidth={2} /></span>
          {!collapsed ? 'Help' : null}
        </button>
      </div>
      <button className="sidebar-v2-toggle" onClick={onToggle} title={collapsed ? 'Expand sidebar' : 'Collapse sidebar'}>
        {!collapsed ? <span>Collapse</span> : null}
        <span className="sidebar-v2-icon" aria-hidden="true">
          {collapsed ? <ChevronRight size={15} strokeWidth={2} /> : <ChevronLeft size={15} strokeWidth={2} />}
        </span>
      </button>
    </aside>
  )
}
