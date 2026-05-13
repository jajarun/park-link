import { useParams, useNavigate } from 'react-router-dom'
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import * as bookingsApi from '../../api/bookings'
import * as spotsApi from '../../api/spots'
import * as disputesApi from '../../api/disputes'
import { useAuth } from '../../auth/AuthContext'
import { formatDateTime } from '../../utils/time'
import { formatCents } from '../../utils/money'
import StatusBadge from '../../components/StatusBadge'

export default function BookingDetailPage() {
  const { id } = useParams<{ id: string }>()
  const navigate = useNavigate()
  const qc = useQueryClient()
  const { user } = useAuth()
  const [actionError, setActionError] = useState('')

  const bookingId = Number(id)

  const { data, isLoading, error } = useQuery({
    queryKey: ['booking', bookingId],
    queryFn: () => bookingsApi.getBooking(bookingId),
    enabled: !!bookingId,
  })

  const { data: spotDetail } = useQuery({
    queryKey: ['spot', data?.booking.spot_id],
    queryFn: () => spotsApi.getSpotDetail(data!.booking.spot_id),
    enabled: !!data?.booking.spot_id,
  })

  const disputeMutation = useMutation({
    mutationFn: ({ description }: { description: string }) =>
      disputesApi.createDispute(bookingId, description),
    onSuccess: () => navigate('/me/disputes'),
    onError: (err: Error) => setActionError(err.message),
  })

  const cancelMutation = useMutation({
    mutationFn: ({ note }: { note: string }) => bookingsApi.cancelBooking(bookingId, note),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['booking', bookingId] })
      qc.invalidateQueries({ queryKey: ['bookings'] })
      setActionError('')
    },
    onError: (err: Error) => setActionError(err.message),
  })

  const approveMutation = useMutation({
    mutationFn: () => bookingsApi.approveBooking(bookingId),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['booking', bookingId] })
      qc.invalidateQueries({ queryKey: ['bookings'] })
      setActionError('')
    },
    onError: (err: Error) => setActionError(err.message),
  })

  const rejectMutation = useMutation({
    mutationFn: ({ note }: { note: string }) => bookingsApi.rejectBooking(bookingId, note),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['booking', bookingId] })
      qc.invalidateQueries({ queryKey: ['bookings'] })
      setActionError('')
    },
    onError: (err: Error) => setActionError(err.message),
  })

  function handleDispute() {
    const description = window.prompt('请描述问题')
    if (description === null) return
    disputeMutation.mutate({ description })
  }

  function handleCancel() {
    const note = window.prompt('取消原因（可选）') ?? ''
    cancelMutation.mutate({ note })
  }

  function handleApprove() {
    approveMutation.mutate()
  }

  function handleReject() {
    const note = window.prompt('拒绝原因（可选）') ?? ''
    rejectMutation.mutate({ note })
  }

  if (isLoading) return <div className="p-6 text-center text-gray-500">加载中…</div>

  if (error || !data) {
    return (
      <div className="p-6 text-center text-gray-500">
        {error ? (error as Error).message : '订单不存在'}
      </div>
    )
  }

  const { booking, pass } = data
  const isRenter = user?.id === booking.renter_user_id
  const isOwner = spotDetail?.spot.owner_user_id === user?.id
  const canCancel = isRenter && (booking.status === 'pending_approval' || booking.status === 'confirmed')
  const canApproveReject = isOwner && booking.status === 'pending_approval'
  const canDispute = (isRenter || isOwner) && booking.status !== 'pending_approval'
  const isPending = cancelMutation.isPending || approveMutation.isPending || rejectMutation.isPending || disputeMutation.isPending

  return (
    <div className="max-w-md mx-auto p-4 space-y-4">
      <div className="flex items-center gap-3">
        <button onClick={() => navigate(-1)} className="text-gray-500 hover:text-gray-700">
          ← 返回
        </button>
        <h1 className="text-xl font-bold text-gray-800">订单详情</h1>
      </div>

      <div className="bg-white rounded-xl shadow p-4 space-y-3">
        <div className="flex items-center justify-between">
          <span className="text-sm text-gray-500">订单号</span>
          <span className="font-mono text-sm">#{booking.id}</span>
        </div>
        <div className="flex items-center justify-between">
          <span className="text-sm text-gray-500">状态</span>
          <StatusBadge status={booking.status} />
        </div>
        <div className="flex items-center justify-between">
          <span className="text-sm text-gray-500">车位</span>
          <span className="text-sm font-medium">#{booking.spot_id}</span>
        </div>
        <div className="flex items-center justify-between">
          <span className="text-sm text-gray-500">开始</span>
          <span className="text-sm">{formatDateTime(booking.start_at)}</span>
        </div>
        <div className="flex items-center justify-between">
          <span className="text-sm text-gray-500">结束</span>
          <span className="text-sm">{formatDateTime(booking.end_at)}</span>
        </div>
        <div className="flex items-center justify-between">
          <span className="text-sm text-gray-500">计费单位</span>
          <span className="text-sm">
            {booking.unit === 'hour' ? '按小时' : booking.unit === 'day' ? '按天' : '按月'} ·{' '}
            {formatCents(booking.unit_price_cents)}
          </span>
        </div>
        <div className="flex items-center justify-between">
          <span className="text-sm text-gray-500">金额</span>
          <span className="text-sm font-semibold text-blue-600">{formatCents(booking.amount_cents)}</span>
        </div>
        {booking.source === 'visitor_link' && (
          <>
            <div className="flex items-center justify-between">
              <span className="text-sm text-gray-500">访客姓名</span>
              <span className="text-sm">{booking.visitor_name || '—'}</span>
            </div>
            <div className="flex items-center justify-between">
              <span className="text-sm text-gray-500">访客车牌</span>
              <span className="text-sm">{booking.visitor_plate || '—'}</span>
            </div>
          </>
        )}
        {booking.cancel_note && (
          <div className="flex items-center justify-between">
            <span className="text-sm text-gray-500">取消原因</span>
            <span className="text-sm text-gray-700">{booking.cancel_note}</span>
          </div>
        )}
        <div className="flex items-center justify-between">
          <span className="text-sm text-gray-500">创建时间</span>
          <span className="text-sm">{formatDateTime(booking.created_at)}</span>
        </div>
      </div>

      {/* Pass section */}
      {pass && pass.status === 'valid' && (
        <div className="bg-green-50 border border-green-200 rounded-xl p-4 space-y-3">
          <h2 className="font-semibold text-green-800">停车凭证</h2>
          <div className="text-center">
            <div className="text-3xl font-mono font-bold text-green-700 tracking-widest bg-white rounded-lg py-4 px-2 border border-green-200">
              {pass.pass_code}
            </div>
          </div>
          <div className="space-y-1.5 text-sm">
            <div className="flex items-center justify-between">
              <span className="text-green-700">有效期</span>
              <span>{formatDateTime(pass.valid_from)} ~ {formatDateTime(pass.valid_to)}</span>
            </div>
            <div className="flex items-center justify-between">
              <span className="text-green-700">车牌</span>
              <span>{pass.plate_no}</span>
            </div>
            <div className="flex items-center justify-between">
              <span className="text-green-700">凭证状态</span>
              <StatusBadge status={pass.status} />
            </div>
          </div>
        </div>
      )}

      {actionError && (
        <div className="bg-red-50 border border-red-200 text-red-700 rounded-lg px-4 py-3 text-sm">
          {actionError}
        </div>
      )}

      {/* Action buttons */}
      <div className="flex gap-3">
        {canCancel && (
          <button
            onClick={handleCancel}
            disabled={isPending}
            className="flex-1 border border-red-300 text-red-600 rounded-lg py-2.5 text-sm font-medium hover:bg-red-50 disabled:opacity-50 transition-colors"
          >
            {cancelMutation.isPending ? '取消中…' : '取消订单'}
          </button>
        )}
        {canApproveReject && (
          <>
            <button
              onClick={handleApprove}
              disabled={isPending}
              className="flex-1 bg-green-600 text-white rounded-lg py-2.5 text-sm font-medium hover:bg-green-700 disabled:opacity-50 transition-colors"
            >
              {approveMutation.isPending ? '处理中…' : '审批通过'}
            </button>
            <button
              onClick={handleReject}
              disabled={isPending}
              className="flex-1 bg-red-600 text-white rounded-lg py-2.5 text-sm font-medium hover:bg-red-700 disabled:opacity-50 transition-colors"
            >
              {rejectMutation.isPending ? '处理中…' : '拒绝'}
            </button>
          </>
        )}
        {canDispute && (
          <button
            onClick={handleDispute}
            disabled={isPending}
            className="flex-1 border border-orange-300 text-orange-600 rounded-lg py-2.5 text-sm font-medium hover:bg-orange-50 disabled:opacity-50 transition-colors"
          >
            {disputeMutation.isPending ? '提交中…' : '发起纠纷'}
          </button>
        )}
      </div>
    </div>
  )
}
