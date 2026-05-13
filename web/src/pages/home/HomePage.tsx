import { useNavigate, Link } from 'react-router-dom'
import { useAuth } from '../../auth/AuthContext'

export default function HomePage() {
  const { user } = useAuth()
  const navigate = useNavigate()

  return (
    <div className="max-w-md mx-auto p-4 space-y-4">
      {/* Welcome card */}
      <div className="bg-white rounded-xl shadow p-6 space-y-2">
        <h2 className="text-xl font-semibold text-gray-800">
          你好，{user?.nickname ?? '用户'} 👋
        </h2>
        <p className="text-gray-500 text-sm">欢迎使用 park-link 停车位租赁平台</p>
        <div className="text-sm text-gray-600">
          信用分：<span className="font-bold text-blue-600">{user?.credit_score ?? 0}</span>
        </div>
      </div>

      {/* CTA card */}
      <div className="bg-gradient-to-br from-blue-500 to-blue-700 rounded-xl shadow p-6 text-white space-y-3">
        <h3 className="text-lg font-bold">寻找附近车位</h3>
        <p className="text-blue-100 text-sm">快速查找可租用的停车位，灵活按时/天/月计费</p>
        <button
          onClick={() => navigate('/find')}
          className="bg-white text-blue-700 font-semibold rounded-lg px-5 py-2 text-sm hover:bg-blue-50 transition-colors"
        >
          立即找位 →
        </button>
      </div>

      {/* Admin link — only visible to admins */}
      {user?.roles.includes('admin') && (
        <div className="bg-yellow-50 border border-yellow-200 rounded-lg p-4 flex items-center justify-between">
          <span className="text-sm text-yellow-800 font-medium">管理员身份</span>
          <Link
            to="/admin"
            className="text-sm text-yellow-700 underline hover:text-yellow-900"
          >
            管理后台 →
          </Link>
        </div>
      )}
    </div>
  )
}
