import { NavLink, Outlet, useNavigate, Link } from 'react-router-dom'
import { useAuth } from '../auth/AuthContext'

const navItems = [
  { label: '看板', path: '/admin', end: true },
  { label: '用户', path: '/admin/users', end: false },
  { label: '车位', path: '/admin/spots', end: false },
  { label: '归属审核', path: '/admin/claims', end: false },
  { label: '订单', path: '/admin/bookings', end: false },
  { label: '凭证扫描', path: '/admin/passes', end: false },
  { label: '账单', path: '/admin/billing', end: false },
  { label: '纠纷', path: '/admin/disputes', end: false },
  { label: '审计', path: '/admin/audit', end: false },
]

export default function AdminShell() {
  const { user, logout } = useAuth()
  const navigate = useNavigate()

  function handleLogout() {
    logout()
    navigate('/login')
  }

  return (
    <div className="min-h-screen bg-gray-100">
      {/* Top AppBar */}
      <header className="sticky top-0 z-50 bg-gray-900 text-white flex items-center justify-between px-4 py-3 shadow">
        <span className="text-base font-bold tracking-wide">park-link 后台</span>
        <div className="flex items-center gap-3 text-sm">
          {user && (
            <span className="bg-gray-700 text-gray-200 px-2 py-0.5 rounded-full text-xs">
              {user.nickname}
            </span>
          )}
          <Link
            to="/"
            className="text-gray-300 hover:text-white text-xs underline"
          >
            返回应用
          </Link>
          <button
            onClick={handleLogout}
            className="text-gray-300 hover:text-white text-xs border border-gray-600 rounded px-2 py-0.5"
          >
            退出登录
          </button>
        </div>
      </header>

      {/* Mobile: horizontal scroll pill nav */}
      <nav className="md:hidden bg-white border-b border-gray-200 px-2 py-2 overflow-x-auto flex gap-2 whitespace-nowrap">
        {navItems.map(item => (
          <NavLink
            key={item.path}
            to={item.path}
            end={item.end}
            className={({ isActive }) =>
              `inline-block px-3 py-1.5 rounded-full text-sm font-medium transition-colors ${
                isActive
                  ? 'bg-gray-900 text-white'
                  : 'bg-gray-100 text-gray-600 hover:bg-gray-200'
              }`
            }
          >
            {item.label}
          </NavLink>
        ))}
      </nav>

      <div className="flex">
        {/* Desktop: left sidebar */}
        <aside className="hidden md:flex flex-col fixed top-[52px] left-0 bottom-0 w-56 bg-white border-r border-gray-200 py-4 overflow-y-auto z-40">
          {navItems.map(item => (
            <NavLink
              key={item.path}
              to={item.path}
              end={item.end}
              className={({ isActive }) =>
                `flex items-center px-4 py-2.5 text-sm font-medium transition-colors ${
                  isActive
                    ? 'bg-gray-900 text-white'
                    : 'text-gray-600 hover:bg-gray-100'
                }`
              }
            >
              {item.label}
            </NavLink>
          ))}
        </aside>

        {/* Main content */}
        <main className="flex-1 md:ml-56 p-4 min-h-[calc(100vh-52px)]">
          <Outlet />
        </main>
      </div>
    </div>
  )
}
