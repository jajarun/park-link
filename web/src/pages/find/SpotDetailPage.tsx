import { useState } from 'react'
import { useParams, useSearchParams, useNavigate, Link } from 'react-router-dom'
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import * as spotsApi from '../../api/spots'
import * as bookingsApi from '../../api/bookings'
import * as usersApi from '../../api/users'
import { localInputToRFC3339, formatDateTime } from '../../utils/time'
import { formatCents } from '../../utils/money'
import StatusBadge from '../../components/StatusBadge'

export default function SpotDetailPage() {
  const { id } = useParams<{ id: string }>()
  const [searchParams] = useSearchParams()
  const navigate = useNavigate()
  const qc = useQueryClient()

  const from = searchParams.get('from') ?? ''
  const to = searchParams.get('to') ?? ''

  const [vehicleId, setVehicleId] = useState<number | ''>('')
  const [selectedRuleIdx, setSelectedRuleIdx] = useState(0)
  const [serverError, setServerError] = useState('')

  const spotId = Number(id)

  const { data: detail, isLoading: loadingSpot } = useQuery({
    queryKey: ['spot', spotId],
    queryFn: () => spotsApi.getSpotDetail(spotId),
    enabled: !!spotId,
  })

  const { data: vehicles, isLoading: loadingVehicles } = useQuery({
    queryKey: ['vehicles'],
    queryFn: usersApi.listMyVehicles,
  })

  const mutation = useMutation({
    mutationFn: () =>
      bookingsApi.createBooking({
        spot_id: spotId,
        vehicle_id: vehicleId as number,
        start: localInputToRFC3339(from),
        end: localInputToRFC3339(to),
      }),
    onSuccess: data => {
      qc.invalidateQueries({ queryKey: ['bookings'] })
      navigate(`/bookings/${data.booking.id}`, { replace: true })
    },
    onError: (err: Error) => setServerError(err.message),
  })

  const spot = detail?.spot
  const rules = detail?.active_rules ?? []
  const hasTimeWindow = !!from && !!to
  const hasVehicles = vehicles && vehicles.length > 0
  const canSubmit = hasTimeWindow && hasVehicles && vehicleId !== ''

  if (loadingSpot || loadingVehicles) {
    return <div className="p-6 text-center text-gray-500">加载中…</div>
  }

  if (!spot) {
    return <div className="p-6 text-center text-gray-500">车位不存在</div>
  }

  return (
    <div className="max-w-md mx-auto p-4 space-y-4">
      <div className="bg-white rounded-xl shadow p-4">
        <h1 className="text-xl font-bold text-gray-800">{spot.code}</h1>
        <p className="text-sm text-gray-500 mt-1">{spot.area}</p>
        <p className="text-sm text-gray-600 mt-1">业主：{detail?.owner_nickname}</p>
        <div className="mt-2">
          <StatusBadge status={spot.status} />
        </div>
        {hasTimeWindow && (
          <div className="mt-3 text-sm text-gray-600 bg-blue-50 rounded-lg px-3 py-2">
            <span className="font-medium">时间段：</span>
            {formatDateTime(new Date(from).toISOString())} ~ {formatDateTime(new Date(to).toISOString())}
          </div>
        )}
      </div>

      {rules.length > 0 && (
        <div className="bg-white rounded-xl shadow p-4">
          <h2 className="text-sm font-semibold text-gray-700 mb-3">选择规则</h2>
          <div className="space-y-2">
            {rules.map((rule, idx) => (
              <label
                key={rule.id}
                className={`flex items-start gap-3 p-3 rounded-lg border cursor-pointer ${
                  selectedRuleIdx === idx
                    ? 'border-blue-400 bg-blue-50'
                    : 'border-gray-200 hover:bg-gray-50'
                }`}
              >
                <input
                  type="radio"
                  name="rule"
                  checked={selectedRuleIdx === idx}
                  onChange={() => setSelectedRuleIdx(idx)}
                  className="mt-0.5"
                />
                <div className="flex-1">
                  <div className="text-sm font-medium text-gray-800">
                    {formatCents(rule.price_cents)} / {rule.unit === 'hour' ? '小时' : rule.unit === 'day' ? '天' : '月'}
                  </div>
                  <div className="text-xs text-gray-500 mt-0.5">
                    {rule.deal_mode === 'auto' ? '自动确认' : '需业主审批'}
                    {rule.kind === 'weekly' ? ` · 每周${['日', '一', '二', '三', '四', '五', '六'][rule.weekday]}` : ' · 一次性'}
                  </div>
                </div>
              </label>
            ))}
          </div>
        </div>
      )}

      <div className="bg-white rounded-xl shadow p-4">
        <h2 className="text-sm font-semibold text-gray-700 mb-3">选择车辆</h2>
        {!hasVehicles ? (
          <div className="text-sm text-amber-700 bg-amber-50 rounded-lg p-3">
            您还没有绑定车辆，请先{' '}
            <Link to="/me/vehicles" className="text-blue-600 underline">
              添加车辆
            </Link>
          </div>
        ) : (
          <select
            value={vehicleId}
            onChange={e => setVehicleId(e.target.value ? Number(e.target.value) : '')}
            className="w-full border border-gray-300 rounded-lg px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-blue-400"
          >
            <option value="">请选择车辆</option>
            {vehicles.map(v => (
              <option key={v.id} value={v.id}>
                {v.plate_no}{v.note ? ` (${v.note})` : ''}
              </option>
            ))}
          </select>
        )}
      </div>

      {!hasTimeWindow && (
        <div className="text-sm text-amber-700 bg-amber-50 rounded-lg p-3">
          缺少时间段信息，请从
          <Link to="/find" className="text-blue-600 underline ml-1">查找页面</Link>
          重新搜索并选择车位。
        </div>
      )}

      {serverError && (
        <div className="bg-red-50 border border-red-200 text-red-700 rounded-lg px-4 py-3 text-sm">
          {serverError}
        </div>
      )}

      <button
        disabled={!canSubmit || mutation.isPending}
        onClick={() => { setServerError(''); mutation.mutate() }}
        className={`w-full rounded-lg py-3 text-sm font-semibold transition-colors ${
          canSubmit && !mutation.isPending
            ? 'bg-blue-600 text-white hover:bg-blue-700'
            : 'bg-gray-200 text-gray-400 cursor-not-allowed'
        }`}
      >
        {mutation.isPending ? '提交中…' : '立即下单'}
      </button>
    </div>
  )
}
