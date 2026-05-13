import { useSearchParams, useNavigate } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import * as bookings from '../../api/bookings'
import StatusBadge from '../../components/StatusBadge'
import { formatDateTime } from '../../utils/time'
import { formatCents } from '../../utils/money'

const ALL_STATUSES: Array<{ value: string; label: string }> = [
  { value: 'all', label: '全部' },
  { value: 'pending_approval', label: '待审批' },
  { value: 'confirmed', label: '已确认' },
  { value: 'in_progress', label: '进行中' },
  { value: 'completed', label: '已完成' },
  { value: 'cancelled', label: '已取消' },
  { value: 'rejected', label: '已拒绝' },
  { value: 'overdue', label: '逾期' },
]

export default function AdminBookingsPage() {
  const [searchParams, setSearchParams] = useSearchParams()
  const navigate = useNavigate()

  // Read initial status from ?status= query param
  const initialStatus = searchParams.get('status') || 'all'
  const [status, setStatus] = useState(initialStatus)
  const [spotIdInput, setSpotIdInput] = useState('')
  const [spotId, setSpotId] = useState(0)

  const { data, isLoading, isError, error } = useQuery({
    queryKey: ['admin-bookings', status, spotId],
    queryFn: () =>
      bookings.adminSearchBookings(
        status === 'all' ? '' : status,
        spotId,
      ),
  })

  function handleStatusChange(s: string) {
    setStatus(s)
    if (s === 'all') {
      searchParams.delete('status')
    } else {
      searchParams.set('status', s)
    }
    setSearchParams(searchParams)
  }

  function handleFilter(e: React.FormEvent) {
    e.preventDefault()
    setSpotId(spotIdInput ? Number(spotIdInput) : 0)
  }

  const list = data ?? []

  return (
    <div className="space-y-4">
      <h2 className="text-xl font-bold text-gray-800">订单管理</h2>

      {/* Status filter chips */}
      <div className="flex flex-wrap gap-2">
        {ALL_STATUSES.map(s => (
          <button
            key={s.value}
            onClick={() => handleStatusChange(s.value)}
            className={`px-3 py-1 text-xs rounded-full border transition-colors ${
              status === s.value
                ? 'bg-blue-600 text-white border-blue-600'
                : 'bg-white text-gray-600 border-gray-300 hover:bg-gray-50'
            }`}
          >
            {s.label}
          </button>
        ))}
      </div>

      {/* Spot ID filter */}
      <form onSubmit={handleFilter} className="flex gap-2 items-center">
        <input
          type="number"
          placeholder="车位 ID（0=全部）"
          value={spotIdInput}
          onChange={e => setSpotIdInput(e.target.value)}
          className="w-40 border rounded px-3 py-1.5 text-sm"
          min="0"
        />
        <button
          type="submit"
          className="px-4 py-1.5 bg-gray-700 text-white text-sm rounded hover:bg-gray-800"
        >
          过滤
        </button>
        {spotId > 0 && (
          <button
            type="button"
            onClick={() => { setSpotId(0); setSpotIdInput('') }}
            className="px-3 py-1.5 text-sm text-gray-500 hover:text-gray-700"
          >
            清除
          </button>
        )}
      </form>

      {/* Results */}
      {isLoading && <p className="text-gray-500 text-sm">加载中...</p>}
      {isError && (
        <p className="text-red-500 text-sm">加载失败: {(error as Error).message}</p>
      )}
      {!isLoading && list.length === 0 && (
        <p className="text-gray-400 text-sm text-center py-8">暂无订单</p>
      )}

      {/* Desktop table */}
      {list.length > 0 && (
        <>
          {/* Mobile cards */}
          <div className="space-y-3 md:hidden">
            {list.map(({ booking }) => (
              <button
                key={booking.id}
                onClick={() => navigate(`/bookings/${booking.id}`)}
                className="w-full bg-white border rounded-lg p-4 text-left space-y-1 hover:shadow-sm"
              >
                <div className="flex justify-between items-start">
                  <p className="font-medium text-sm text-gray-800">订单 #{booking.id}</p>
                  <StatusBadge status={booking.status} />
                </div>
                <p className="text-xs text-gray-500">
                  车位 #{booking.spot_id} · 租客 #{booking.renter_user_id}
                </p>
                <p className="text-xs text-gray-500">
                  {formatDateTime(booking.start_at)} → {formatDateTime(booking.end_at)}
                </p>
                <p className="text-xs text-gray-700 font-medium">{formatCents(booking.amount_cents)}</p>
              </button>
            ))}
          </div>

          {/* Desktop table */}
          <div className="hidden md:block overflow-x-auto">
            <table className="w-full text-sm text-left border-collapse">
              <thead>
                <tr className="border-b text-xs text-gray-500 uppercase">
                  <th className="py-2 px-3">ID</th>
                  <th className="py-2 px-3">车位</th>
                  <th className="py-2 px-3">租客</th>
                  <th className="py-2 px-3">来源</th>
                  <th className="py-2 px-3">状态</th>
                  <th className="py-2 px-3">开始</th>
                  <th className="py-2 px-3">结束</th>
                  <th className="py-2 px-3">金额</th>
                </tr>
              </thead>
              <tbody>
                {list.map(({ booking }) => (
                  <tr
                    key={booking.id}
                    onClick={() => navigate(`/bookings/${booking.id}`)}
                    className="border-b hover:bg-gray-50 cursor-pointer"
                  >
                    <td className="py-2 px-3 font-mono text-gray-700">#{booking.id}</td>
                    <td className="py-2 px-3">#{booking.spot_id}</td>
                    <td className="py-2 px-3">#{booking.renter_user_id}</td>
                    <td className="py-2 px-3 text-gray-500">{booking.source}</td>
                    <td className="py-2 px-3">
                      <StatusBadge status={booking.status} />
                    </td>
                    <td className="py-2 px-3 text-gray-500">{formatDateTime(booking.start_at)}</td>
                    <td className="py-2 px-3 text-gray-500">{formatDateTime(booking.end_at)}</td>
                    <td className="py-2 px-3 font-medium">{formatCents(booking.amount_cents)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </>
      )}
    </div>
  )
}
