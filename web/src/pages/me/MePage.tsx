import { Link, useNavigate } from 'react-router-dom'
import { useAuth } from '../../auth/AuthContext'

const menuItems = [
  { to: '/me/vehicles', label: '我的车辆', icon: '🚗', desc: '管理车牌信息' },
  { to: '/me/profile', label: '个人资料', icon: '✏️', desc: '修改昵称与头像' },
  { to: '/me/notifications', label: '消息通知', icon: '🔔', desc: '查看系统通知' },
  { to: '/me/credit', label: '信用分', icon: '⭐', desc: '查看信用历史' },
  { to: '/me/disputes', label: '我的纠纷', icon: '⚖️', desc: '查看纠纷记录' },
  { to: '/me/billing', label: '我的账单', icon: '💰', desc: '查看月度账单' },
]

const ownerMenuItems = [
  { to: '/owner/spots', label: '我的车位', icon: '🅿️', desc: '管理认领车位与规则' },
  { to: '/owner/claims', label: '认领申请', icon: '📄', desc: '提交或查看认领进度' },
]

export default function MePage() {
  const { user, logout } = useAuth()
  const navigate = useNavigate()

  function handleLogout() {
    logout()
    navigate('/login')
  }

  return (
    <div className="max-w-md mx-auto p-4 space-y-4">
      {/* User header */}
      <div className="bg-white rounded-xl shadow p-6 flex items-center gap-4">
        {user?.avatar_url ? (
          <img
            src={user.avatar_url}
            alt="avatar"
            className="w-16 h-16 rounded-full object-cover bg-gray-200"
          />
        ) : (
          <div className="w-16 h-16 rounded-full bg-blue-100 flex items-center justify-center text-2xl">
            👤
          </div>
        )}
        <div className="flex-1">
          <div className="font-semibold text-gray-800 text-lg">{user?.nickname ?? '用户'}</div>
          <div className="text-sm text-gray-500 mt-0.5">
            信用分：<span className="font-bold text-blue-600">{user?.credit_score ?? 0}</span>
          </div>
          {user?.roles && user.roles.length > 0 && (
            <div className="mt-1 flex gap-1 flex-wrap">
              {user.roles.map(role => (
                <span key={role} className="text-xs bg-blue-100 text-blue-700 px-2 py-0.5 rounded-full">
                  {role}
                </span>
              ))}
            </div>
          )}
        </div>
      </div>

      {/* Menu items */}
      <div className="bg-white rounded-xl shadow divide-y divide-gray-100">
        {menuItems.map(item => (
          <Link
            key={item.to}
            to={item.to}
            className="flex items-center gap-3 px-4 py-4 hover:bg-gray-50 transition-colors"
          >
            <span className="text-xl w-8 text-center">{item.icon}</span>
            <div className="flex-1">
              <div className="text-sm font-medium text-gray-800">{item.label}</div>
              <div className="text-xs text-gray-500">{item.desc}</div>
            </div>
            <span className="text-gray-400 text-sm">›</span>
          </Link>
        ))}
      </div>

      {/* Owner section */}
      <div>
        <div className="text-xs font-semibold text-gray-400 uppercase tracking-wide px-1 mb-2">车位业主</div>
        <div className="bg-white rounded-xl shadow divide-y divide-gray-100">
          {ownerMenuItems.map(item => (
            <Link
              key={item.to}
              to={item.to}
              className="flex items-center gap-3 px-4 py-4 hover:bg-gray-50 transition-colors"
            >
              <span className="text-xl w-8 text-center">{item.icon}</span>
              <div className="flex-1">
                <div className="text-sm font-medium text-gray-800">{item.label}</div>
                <div className="text-xs text-gray-500">{item.desc}</div>
              </div>
              <span className="text-gray-400 text-sm">›</span>
            </Link>
          ))}
        </div>
      </div>

      {/* Logout button */}
      <button
        onClick={handleLogout}
        className="w-full bg-white border border-red-200 text-red-600 rounded-xl py-3 text-sm font-medium hover:bg-red-50 transition-colors shadow"
      >
        退出登录
      </button>
    </div>
  )
}
