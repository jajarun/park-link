import { useQuery } from '@tanstack/react-query'
import { getMyCredit } from '../../api/credit'
import { ApiHttpError } from '../../api/client'
import { formatDateTime } from '../../utils/time'
import type { CreditEventView } from '../../api/types'

function DeltaBadge({ delta }: { delta: number }) {
  if (delta > 0) {
    return <span className="text-green-600 font-bold">+{delta}</span>
  }
  if (delta < 0) {
    return <span className="text-red-600 font-bold">{delta}</span>
  }
  return <span className="text-gray-500">0</span>
}

function EventRow({ event }: { event: CreditEventView }) {
  return (
    <div className="flex items-start gap-3 px-4 py-3">
      <div className="flex-1">
        <div className="flex items-center gap-2">
          <span className="text-sm font-medium text-gray-700">{event.type}</span>
          {event.booking_id > 0 && (
            <span className="text-xs text-gray-400">订单#{event.booking_id}</span>
          )}
        </div>
        {event.note && <div className="text-xs text-gray-500 mt-0.5">{event.note}</div>}
        <div className="text-xs text-gray-400 mt-0.5">{formatDateTime(event.created_at)}</div>
      </div>
      <DeltaBadge delta={event.delta} />
    </div>
  )
}

export default function CreditPage() {
  const { data, isLoading, isError, error } = useQuery({
    queryKey: ['credit'],
    queryFn: getMyCredit,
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
      <h2 className="text-lg font-semibold text-gray-800">信用分</h2>

      {/* Big score display */}
      <div className="bg-gradient-to-br from-blue-500 to-blue-700 rounded-xl shadow p-8 text-center text-white">
        <div className="text-6xl font-bold">{data?.score ?? 0}</div>
        <div className="text-blue-200 text-sm mt-2">当前信用分</div>
      </div>

      {/* Events list */}
      <div className="bg-white rounded-xl shadow">
        <div className="px-4 py-3 border-b border-gray-100">
          <span className="text-sm font-medium text-gray-700">信用历史</span>
        </div>
        {data && data.events.length > 0 ? (
          <div className="divide-y divide-gray-100">
            {data.events.map(event => (
              <EventRow key={event.id} event={event} />
            ))}
          </div>
        ) : (
          <div className="text-center text-gray-400 py-8">
            暂无信用记录
          </div>
        )}
      </div>
    </div>
  )
}
