import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import * as billing from '../../api/billing'
import { formatCents } from '../../utils/money'
import { formatDateTime } from '../../utils/time'
import { currentPeriod } from '../../utils/period'

export default function MyBillingPage() {
  const [as, setAs] = useState<'renter' | 'owner'>('renter')
  const [period, setPeriod] = useState(currentPeriod)

  const { data, isLoading, error } = useQuery({
    queryKey: ['my-billing', as, period],
    queryFn: () => billing.listMine(as, period),
  })

  const totalCents = data?.reduce((sum, r) => sum + r.amount_cents, 0) ?? 0

  return (
    <div className="max-w-md mx-auto p-4 space-y-4">
      <h2 className="text-lg font-semibold text-gray-800">我的账单</h2>

      <div className="bg-white rounded-xl shadow p-4 flex flex-wrap gap-3">
        <div className="flex items-center gap-2">
          <label className="text-sm text-gray-600">身份</label>
          <select
            value={as}
            onChange={e => setAs(e.target.value as 'renter' | 'owner')}
            className="border rounded px-2 py-1 text-sm focus:outline-none focus:ring-2 focus:ring-blue-300"
          >
            <option value="renter">租客</option>
            <option value="owner">业主</option>
          </select>
        </div>
        <div className="flex items-center gap-2">
          <label className="text-sm text-gray-600">月份</label>
          <input
            type="month"
            value={period}
            onChange={e => setPeriod(e.target.value)}
            className="border rounded px-2 py-1 text-sm focus:outline-none focus:ring-2 focus:ring-blue-300"
          />
        </div>
      </div>

      {isLoading && <p className="text-gray-400 text-sm text-center py-8">加载中…</p>}
      {error && (
        <p className="text-red-500 text-sm text-center py-8">
          加载失败：{(error as Error).message}
        </p>
      )}

      {data && (
        <>
          <div className="bg-blue-50 border border-blue-100 rounded-xl px-4 py-3 text-sm text-blue-800">
            本月共 <strong>{data.length}</strong> 条 / 合计 <strong>{formatCents(totalCents)}</strong>
          </div>

          {data.length === 0 ? (
            <p className="text-gray-400 text-sm text-center py-8">本月暂无账单</p>
          ) : (
            <div className="bg-white rounded-xl shadow overflow-hidden">
              <div className="overflow-x-auto">
                <table className="w-full text-sm text-left border-collapse">
                  <thead>
                    <tr className="border-b text-xs text-gray-500 uppercase bg-gray-50">
                      <th className="py-2 px-3">订单</th>
                      <th className="py-2 px-3">金额</th>
                      <th className="py-2 px-3">周期</th>
                      <th className="py-2 px-3">创建时间</th>
                    </tr>
                  </thead>
                  <tbody>
                    {data.map(rec => (
                      <tr key={rec.id} className="border-b hover:bg-gray-50">
                        <td className="py-2 px-3 font-mono text-gray-700">#{rec.booking_id}</td>
                        <td className="py-2 px-3 font-medium">{formatCents(rec.amount_cents)}</td>
                        <td className="py-2 px-3 text-gray-500">{rec.period}</td>
                        <td className="py-2 px-3 text-gray-500">{formatDateTime(rec.created_at)}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </div>
          )}
        </>
      )}
    </div>
  )
}
