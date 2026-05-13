import { Link } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import * as disputes from '../../api/disputes'
import { formatDateTime } from '../../utils/time'

function StatusBadge({ status }: { status: string }) {
  const styles: Record<string, string> = {
    open: 'bg-yellow-100 text-yellow-700',
    processing: 'bg-blue-100 text-blue-700',
    resolved: 'bg-green-100 text-green-700',
  }
  const labels: Record<string, string> = {
    open: '待处理',
    processing: '处理中',
    resolved: '已解决',
  }
  return (
    <span className={`text-xs px-2 py-0.5 rounded-full font-medium ${styles[status] ?? 'bg-gray-100 text-gray-600'}`}>
      {labels[status] ?? status}
    </span>
  )
}

export default function MyDisputesPage() {
  const { data, isLoading, error } = useQuery({
    queryKey: ['my-disputes'],
    queryFn: disputes.listMine,
  })

  return (
    <div className="max-w-md mx-auto p-4 space-y-4">
      <h2 className="text-lg font-semibold text-gray-800">我的纠纷</h2>

      {isLoading && <p className="text-gray-400 text-sm text-center py-8">加载中…</p>}
      {error && (
        <p className="text-red-500 text-sm text-center py-8">
          加载失败：{(error as Error).message}
        </p>
      )}
      {data && data.length === 0 && (
        <p className="text-gray-400 text-sm text-center py-8">暂无纠纷记录</p>
      )}
      {data && data.length > 0 && (
        <div className="bg-white rounded-xl shadow divide-y divide-gray-100">
          {data.map(d => (
            <div key={d.id} className="p-4 space-y-2">
              <div className="flex items-center justify-between">
                <span className="text-xs text-gray-500 font-mono">纠纷 #{d.id}</span>
                <StatusBadge status={d.status} />
              </div>
              <div className="flex items-center justify-between text-sm">
                <span className="text-gray-500">关联订单</span>
                <Link
                  to={`/bookings/${d.booking_id}`}
                  className="text-blue-600 hover:underline font-mono"
                >
                  #{d.booking_id}
                </Link>
              </div>
              <div className="text-sm text-gray-700">
                <span className="text-gray-500">描述：</span>
                <span className="line-clamp-2">{d.description}</span>
              </div>
              {d.handler_user_id ? (
                <div className="flex items-center justify-between text-sm">
                  <span className="text-gray-500">处理人</span>
                  <span>#{d.handler_user_id}</span>
                </div>
              ) : null}
              {d.resolution ? (
                <div className="text-sm text-gray-700">
                  <span className="text-gray-500">解决方案：</span>
                  {d.resolution}
                </div>
              ) : null}
              <div className="text-xs text-gray-400">{formatDateTime(d.created_at)}</div>
            </div>
          ))}
        </div>
      )}
    </div>
  )
}
