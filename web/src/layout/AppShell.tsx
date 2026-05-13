import { useState } from 'react'
import { NavLink, Outlet, useNavigate } from 'react-router-dom'
import { useAuth } from '../auth/AuthContext'

const tabs = [
  { to: '/', label: '首页', icon: '🏠', end: true },
  { to: '/find', label: '找位', icon: '🔍', end: false },
  { to: '/bookings', label: '订单', icon: '📋', end: false },
  { to: '/me', label: '我的', icon: '👤', end: false },
]

export default function AppShell() {
  const { user, logout } = useAuth()
  const navigate = useNavigate()
  const [menuOpen, setMenuOpen] = useState(false)

  function handleLogout() {
    setMenuOpen(false)
    logout()
    navigate('/login')
  }

  return (
    <div className="flex flex-col min-h-screen">
      {/* Top AppBar */}
      <header className="sticky top-0 z-50 bg-blue-600 text-white flex items-center justify-between px-4 py-3 shadow">
        <span className="text-lg font-bold tracking-wide">park-link</span>
        <div className="relative flex items-center gap-2">
          <span className="text-sm">
            {user?.nickname ?? ''}
            <span className="ml-2 text-blue-200 text-xs">信用 {user?.credit_score ?? 0}</span>
          </span>
          <button
            onClick={() => setMenuOpen(v => !v)}
            className="ml-1 bg-blue-500 hover:bg-blue-400 rounded-full px-2 py-1 text-xs focus:outline-none"
            aria-label="用户菜单"
          >
            ▼
          </button>
          {menuOpen && (
            <>
              {/* Backdrop */}
              <div className="fixed inset-0 z-40" onClick={() => setMenuOpen(false)} />
              <div className="absolute right-0 top-8 z-50 bg-white text-gray-800 rounded shadow-lg min-w-[120px]">
                <button
                  onClick={handleLogout}
                  className="w-full text-left px-4 py-2 text-sm hover:bg-gray-100"
                >
                  退出登录
                </button>
              </div>
            </>
          )}
        </div>
      </header>

      {/* Main content — pb-16 ensures content isn't hidden behind fixed bottom nav */}
      <main className="flex-1 pb-16">
        <Outlet />
      </main>

      {/* Bottom navigation */}
      <nav className="fixed bottom-0 left-0 right-0 z-50 bg-white border-t border-gray-200 flex"
           style={{ paddingBottom: 'env(safe-area-inset-bottom, 0px)' }}>
        {tabs.map(tab => (
          <NavLink
            key={tab.to}
            to={tab.to}
            end={tab.end}
            className={({ isActive }) =>
              `flex-1 flex flex-col items-center py-2 text-xs gap-0.5 transition-colors ${
                isActive ? 'text-blue-600 font-semibold' : 'text-gray-500 hover:text-gray-700'
              }`
            }
          >
            <span className="text-base leading-none">{tab.icon}</span>
            <span>{tab.label}</span>
          </NavLink>
        ))}
      </nav>
    </div>
  )
}
