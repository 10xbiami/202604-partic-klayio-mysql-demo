import { Navigate, Outlet, useLocation } from 'react-router-dom'
import { useAppSession } from '../../context/AppSessionContext'

export default function ProtectedRoute() {
  const location = useLocation()
  const session = useAppSession()

  if (!session.isAuthenticated) {
    return <Navigate to="/login" replace state={{ from: location.pathname }} />
  }

  return <Outlet />
}
