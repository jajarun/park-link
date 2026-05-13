import { useQuery } from '@tanstack/react-query'
import { listMine } from '../../api/notifications'
import { ApiHttpError } from '../../api/client'
import { formatDateTime } from '../../utils/time'
import type { NotificationView } from '../../api/types'

function NotificationContent({ content }: { content: string }) {
  try {
    const parsed = JSON.parse(content) as Record<string, unknown>
    return (
      <div className="space-y-1">
        {parsed.data !== undefined && (
          <div className="text-xs text-gray-600">
            {Object.entries(parsed.data as Record<string, unknown>).map(([k, v]) => (
              <div key={k}>
                <span className="font-medium">{k}：</span>
                <span>{String(v)}</span>
              </div>
            ))}
          </div>
        )}
        {parsed.link !== undefined && (
          <a
            href={String(parsed.link)}
            className="text-xs text-blue-600 underline hover:text-blue-800"
          >
            {String(parsed.link)}
          </a>
        )}
        {parsed.data === undefined && parsed.link === undefined && (
          <pre className="text-xs text-gray-600 whitespace-pre-wrap">{content}</pre>
        )}
      </div>
    )
  } catch {
    return <pre className="text-xs text-gray-600 whitespace-pre-wrap">{content}</pre>
  }
}

function StatusBadge({ status }: { status: NotificationView['status'] }) {
  const styles = status === 'sent'
    ? 'bg-green-100 text-green-700'
    : 'bg-red-100 text-red-700'
  return (
    <span className={`text-xs px-2 py-0.5 rounded-full font-medium ${styles}`}>
      {status === 'sent' ? '已发送' : '失败'}
    </span>
  )
}

export default function NotificationsPage() {
  const { data: notifications, isLoading, isError, error } = useQuery({
    queryKey: ['notifications'],
    queryFn: listMine,
  })

  if (isLoading) {
    return <div className="p-6 text-gray-500">加载中…</div>
  }
  if (isError) {
    const msg = error instanceof ApiHttpError ? error.message : '加载失败'
    return <div className="p-6 text-red-600">{msg}</div>
  }

  return (
    <div className="max-w-md mx-auto p-4 space-y-4">
      <h2 className="text-lg font-semibold text-gray-800">消息通知</h2>

      {notifications && notifications.length > 0 ? (
        <div className="space-y-3">
          {notifications.map(n => (
            <div key={n.id} className="bg-white rounded-xl shadow p-4 space-y-2">
              <div className="flex items-center justify-between gap-2">
                <span className="font-semibold text-gray-800 text-sm">{n.template}</span>
                <StatusBadge status={n.status} />
              </div>
              <NotificationContent content={n.content} />
              <div className="text-xs text-gray-400">{formatDateTime(n.created_at)}</div>
            </div>
          ))}
        </div>
      ) : (
        <div className="text-center text-gray-400 py-8 bg-white rounded-xl shadow">
          暂无通知
        </div>
      )}
    </div>
  )
}
