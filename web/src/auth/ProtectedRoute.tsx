import { Navigate, Outlet, useLocation } from 'react-router-dom'
import { useAuth } from './AuthContext'

export function RequireAuth() {
  const { user, loading } = useAuth()
  const loc = useLocation()
  if (loading) return <div className="p-6">…</div>
  if (!user) return <Navigate to="/login" state={{ from: loc }} replace />
  return <Outlet />
}
export function RequireAdmin() {
  const { user, loading } = useAuth()
  if (loading) return <div className="p-6">…</div>
  if (!user) return <Navigate to="/login" replace />
  if (!user.roles.includes('admin')) return <Navigate to="/" replace />
  return <Outlet />
}
