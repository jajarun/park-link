import { useState } from 'react'
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import { useNavigate } from 'react-router-dom'
import * as bookingsApi from '../../api/bookings'
import { formatDateTime } from '../../utils/time'
import { formatCents } from '../../utils/money'
import StatusBadge from '../../components/StatusBadge'
import type { BookingStatus } from '../../api/types'

const STATUS_OPTIONS: { value: BookingStatus | ''; label: string }[] = [
  { value: '', label: '全部' },
  { value: 'pending_approval', label: '待审批' },
  { value: 'confirmed', label: '已确认' },
  { value: 'in_progress', label: '进行中' },
  { value: 'completed', label: '已完成' },
  { value: 'cancelled', label: '已取消' },
  { value: 'rejected', label: '已拒绝' },
]

export default function MyBookingsPage() {
  const navigate = useNavigate()
  const qc = useQueryClient()
  const [as_, setAs] = useState<'renter' | 'owner'>('renter')
  const [status, setStatus] = useState<BookingStatus | ''>('')

  const { data, isLoading, error } = useQuery({
    queryKey: ['bookings', as_, status],
    queryFn: () => bookingsApi.listMyBookings(as_, status || undefined),
  })

  const approveMutation = useMutation({
    mutationFn: (id: number) => bookingsApi.approveBooking(id),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['bookings'] }),
  })

  const rejectMutation = useMutation({
    mutationFn: ({ id, note }: { id: number; note: string }) => bookingsApi.rejectBooking(id, note),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['bookings'] }),
  })

  function handleApprove(e: React.MouseEvent, id: number) {
    e.stopPropagation()
    approveMutation.mutate(id)
  }

  function handleReject(e: React.MouseEvent, id: number) {
    e.stopPropagation()
    const note = window.prompt('拒绝原因（可选）') ?? ''
    rejectMutation.mutate({ id, note })
  }

  return (
    <div className="max-w-md mx-auto p-4 space-y-4">
      <h1 className="text-xl font-bold text-gray-800">我的订单</h1>

      {/* Segment control */}
      <div className="flex bg-gray-100 rounded-xl p-1">
        <button
          onClick={() => setAs('renter')}
          className={`flex-1 py-2 text-sm font-medium rounded-lg transition-colors ${
            as_ === 'renter' ? 'bg-white text-blue-600 shadow' : 'text-gray-500'
          }`}
        >
          我预订的
        </button>
        <button
          onClick={() => setAs('owner')}
          className={`flex-1 py-2 text-sm font-medium rounded-lg transition-colors ${
            as_ === 'owner' ? 'bg-white text-blue-600 shadow' : 'text-gray-500'
          }`}
        >
          我车位的
        </button>
      </div>

      {/* Status filter chips */}
      <div className="flex gap-2 overflow-x-auto pb-1">
        {STATUS_OPTIONS.map(opt => (
          <button
            key={opt.value}
            onClick={() => setStatus(opt.value as BookingStatus | '')}
            className={`flex-none text-xs px-3 py-1.5 rounded-full border transition-colors ${
              status === opt.value
                ? 'bg-blue-600 text-white border-blue-600'
                : 'bg-white text-gray-600 border-gray-300 hover:border-blue-400'
            }`}
          >
            {opt.label}
          </button>
        ))}
      </div>

      {isLoading && <div className="text-center text-gray-500 py-8">加载中…</div>}

      {error && (
        <div className="bg-red-50 border border-red-200 text-red-700 rounded-lg px-4 py-3 text-sm">
          {(error as Error).message}
        </div>
      )}

      {data && data.length === 0 && (
        <div className="text-center text-gray-500 py-8">暂无订单</div>
      )}

      {data && data.length > 0 && (
        <div className="space-y-3">
          {data.map(({ booking }) => (
            <button
              key={booking.id}
              onClick={() => navigate(`/bookings/${booking.id}`)}
              className="w-full text-left bg-white rounded-xl shadow p-4 hover:shadow-md transition-shadow"
            >
              <div className="flex items-start justify-between mb-2">
                <div>
                  <span className="font-semibold text-gray-800">车位 #{booking.spot_id}</span>
                </div>
                <StatusBadge status={booking.status} />
              </div>
              <div className="text-xs text-gray-500">
                {formatDateTime(booking.start_at)} ~ {formatDateTime(booking.end_at)}
              </div>
              <div className="flex items-center justify-between mt-2">
                <span className="text-sm text-blue-600 font-medium">
                  {formatCents(booking.amount_cents)}
                </span>
                {as_ === 'owner' && booking.status === 'pending_approval' && (
                  <div className="flex gap-2" onClick={e => e.stopPropagation()}>
                    <button
                      onClick={e => handleApprove(e, booking.id)}
                      disabled={approveMutation.isPending || rejectMutation.isPending}
                      className="text-xs bg-green-600 text-white px-3 py-1 rounded-lg hover:bg-green-700 disabled:opacity-50"
                    >
                      同意
                    </button>
                    <button
                      onClick={e => handleReject(e, booking.id)}
                      disabled={approveMutation.isPending || rejectMutation.isPending}
                      className="text-xs bg-red-600 text-white px-3 py-1 rounded-lg hover:bg-red-700 disabled:opacity-50"
                    >
                      拒绝
                    </button>
                  </div>
                )}
              </div>
            </button>
          ))}
        </div>
      )}
    </div>
  )
}
