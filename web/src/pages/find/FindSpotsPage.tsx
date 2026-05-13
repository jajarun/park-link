import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { useNavigate } from 'react-router-dom'
import * as spotsApi from '../../api/spots'
import { localInputToRFC3339 } from '../../utils/time'
import { formatCents } from '../../utils/money'

export default function FindSpotsPage() {
  const navigate = useNavigate()

  const [area, setArea] = useState('')
  const [from, setFrom] = useState('')
  const [to, setTo] = useState('')
  const [submitted, setSubmitted] = useState<{ area: string; from: string; to: string } | null>(null)

  const { data, isLoading, error } = useQuery({
    queryKey: ['avail', submitted?.area, submitted?.from, submitted?.to],
    queryFn: () =>
      spotsApi.listAvailable(
        submitted!.area,
        localInputToRFC3339(submitted!.from),
        localInputToRFC3339(submitted!.to),
      ),
    enabled: !!submitted?.from && !!submitted?.to,
  })

  function handleSubmit(e: React.FormEvent) {
    e.preventDefault()
    if (!from || !to) return
    setSubmitted({ area, from, to })
  }

  function handleCardClick(spotId: number) {
    if (!submitted) return
    const params = new URLSearchParams({
      from: submitted.from,
      to: submitted.to,
    })
    navigate(`/spots/${spotId}?${params.toString()}`)
  }

  return (
    <div className="max-w-md mx-auto p-4 space-y-4">
      <h1 className="text-xl font-bold text-gray-800">查找车位</h1>

      <form onSubmit={handleSubmit} className="bg-white rounded-xl shadow p-4 space-y-3">
        <div>
          <label className="block text-sm text-gray-600 mb-1">区域（可选）</label>
          <input
            type="text"
            value={area}
            onChange={e => setArea(e.target.value)}
            placeholder="如：A区、B栋"
            className="w-full border border-gray-300 rounded-lg px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-blue-400"
          />
        </div>
        <div>
          <label className="block text-sm text-gray-600 mb-1">开始时间 *</label>
          <input
            type="datetime-local"
            required
            value={from}
            onChange={e => setFrom(e.target.value)}
            className="w-full border border-gray-300 rounded-lg px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-blue-400"
          />
        </div>
        <div>
          <label className="block text-sm text-gray-600 mb-1">结束时间 *</label>
          <input
            type="datetime-local"
            required
            value={to}
            onChange={e => setTo(e.target.value)}
            className="w-full border border-gray-300 rounded-lg px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-blue-400"
          />
        </div>
        <button
          type="submit"
          className="w-full bg-blue-600 text-white rounded-lg py-2.5 text-sm font-semibold hover:bg-blue-700 transition-colors"
        >
          查找
        </button>
      </form>

      {isLoading && (
        <div className="text-center text-gray-500 py-8">搜索中…</div>
      )}

      {error && (
        <div className="bg-red-50 border border-red-200 text-red-700 rounded-lg px-4 py-3 text-sm">
          {(error as Error).message}
        </div>
      )}

      {data && data.length === 0 && (
        <div className="text-center text-gray-500 py-8">该时段暂无可用车位</div>
      )}

      {data && data.length > 0 && (
        <div className="space-y-3">
          <p className="text-sm text-gray-500">找到 {data.length} 个车位</p>
          {data.map(item => {
            const rule = item.matched_rules[0]
            return (
              <button
                key={item.spot.id}
                onClick={() => handleCardClick(item.spot.id)}
                className="w-full text-left bg-white rounded-xl shadow p-4 hover:shadow-md transition-shadow"
              >
                <div className="flex items-start justify-between">
                  <div>
                    <div className="font-semibold text-gray-800">{item.spot.code}</div>
                    <div className="text-sm text-gray-500 mt-0.5">{item.spot.area}</div>
                    <div className="text-sm text-gray-600 mt-1">业主：{item.owner_nickname}</div>
                  </div>
                  {rule && (
                    <div className="text-right">
                      <div className="text-blue-600 font-semibold">{formatCents(rule.price_cents)}</div>
                      <div className="text-xs text-gray-500 mt-0.5">
                        {rule.deal_mode === 'auto' ? '自动确认' : '需审批'} · 按{rule.unit === 'hour' ? '小时' : rule.unit === 'day' ? '天' : '月'}
                      </div>
                    </div>
                  )}
                </div>
              </button>
            )
          })}
        </div>
      )}
    </div>
  )
}
