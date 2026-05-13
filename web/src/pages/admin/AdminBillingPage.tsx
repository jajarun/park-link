import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import * as billing from '../../api/billing'
import { formatCents } from '../../utils/money'
import { formatDateTime } from '../../utils/time'

function currentPeriod(): string {
  const d = new Date()
  const m = String(d.getMonth() + 1).padStart(2, '0')
  return `${d.getFullYear()}-${m}`
}

export default function AdminBillingPage() {
  const [period, setPeriod] = useState(currentPeriod)
  const [exporting, setExporting] = useState(false)
  const [exportMsg, setExportMsg] = useState<string | null>(null)

  const summaryQ = useQuery({
    queryKey: ['admin-billing-summary', period],
    queryFn: () => billing.adminSummary(period),
  })

  const listQ = useQuery({
    queryKey: ['admin-billing-list', period],
    queryFn: () => billing.adminList(period),
  })

  async function handleExport() {
    setExporting(true)
    setExportMsg(null)
    try {
      const blob = await billing.adminExportCSV(period)
      const url = URL.createObjectURL(blob)
      const a = document.createElement('a')
      a.href = url
      a.download = `billing_${period}.csv`
      document.body.appendChild(a)
      a.click()
      a.remove()
      URL.revokeObjectURL(url)
      setExportMsg('导出成功')
    } catch (e) {
      setExportMsg('导出失败：' + (e instanceof Error ? e.message : String(e)))
    } finally {
      setExporting(false)
    }
  }

  const list = listQ.data ?? []

  return (
    <div className="space-y-6">
      <div className="flex items-center gap-4">
        <h2 className="text-xl font-bold text-gray-800">账单管理</h2>
        <input
          type="month"
          value={period}
          onChange={e => setPeriod(e.target.value)}
          className="border rounded px-3 py-1.5 text-sm focus:outline-none focus:ring-2 focus:ring-blue-300"
        />
      </div>

      {/* Summary card */}
      <div className="bg-white rounded-xl shadow p-5">
        <h3 className="text-sm font-semibold text-gray-600 mb-3">汇总</h3>
        {summaryQ.isLoading && <p className="text-gray-400 text-sm">加载中...</p>}
        {summaryQ.isError && (
          <p className="text-red-500 text-sm">加载失败: {(summaryQ.error as Error).message}</p>
        )}
        {summaryQ.data && (
          <div className="grid grid-cols-1 sm:grid-cols-3 gap-4">
            <div className="bg-gray-50 rounded-lg p-4 text-center">
              <p className="text-xs text-gray-500 mb-1">账单条数</p>
              <p className="text-2xl font-bold text-gray-800">{summaryQ.data.total_records}</p>
            </div>
            <div className="bg-blue-50 rounded-lg p-4 text-center">
              <p className="text-xs text-gray-500 mb-1">租客应付合计</p>
              <p className="text-lg font-bold text-blue-700">
                {formatCents(summaryQ.data.total_renter_payable_cents)}
              </p>
            </div>
            <div className="bg-green-50 rounded-lg p-4 text-center">
              <p className="text-xs text-gray-500 mb-1">业主应收合计</p>
              <p className="text-lg font-bold text-green-700">
                {formatCents(summaryQ.data.total_owner_receivable_cents)}
              </p>
            </div>
          </div>
        )}
      </div>

      {/* Export CSV */}
      <div className="flex items-center gap-3">
        <button
          onClick={handleExport}
          disabled={exporting}
          className="px-4 py-2 bg-gray-700 text-white text-sm rounded hover:bg-gray-800 disabled:opacity-50"
        >
          {exporting ? '导出中…' : '导出本月 CSV'}
        </button>
        {exportMsg && (
          <span
            className={`text-sm ${exportMsg.startsWith('导出失败') ? 'text-red-600' : 'text-green-600'}`}
          >
            {exportMsg}
          </span>
        )}
      </div>

      {/* Detail table */}
      <div className="bg-white rounded-xl shadow overflow-hidden">
        <h3 className="text-sm font-semibold text-gray-600 px-5 py-3 border-b">明细</h3>
        {listQ.isLoading && <p className="text-gray-400 text-sm p-4">加载中...</p>}
        {listQ.isError && (
          <p className="text-red-500 text-sm p-4">加载失败: {(listQ.error as Error).message}</p>
        )}
        {!listQ.isLoading && list.length === 0 && (
          <p className="text-gray-400 text-sm text-center py-8">本月暂无账单</p>
        )}
        {list.length > 0 && (
          <div className="overflow-x-auto">
            <table className="w-full text-sm text-left border-collapse">
              <thead>
                <tr className="border-b text-xs text-gray-500 uppercase bg-gray-50">
                  <th className="py-2 px-4">订单 ID</th>
                  <th className="py-2 px-4">租客</th>
                  <th className="py-2 px-4">业主</th>
                  <th className="py-2 px-4">金额</th>
                  <th className="py-2 px-4">周期</th>
                  <th className="py-2 px-4">创建时间</th>
                </tr>
              </thead>
              <tbody>
                {list.map(rec => (
                  <tr key={rec.id} className="border-b hover:bg-gray-50">
                    <td className="py-2 px-4 font-mono text-gray-700">#{rec.booking_id}</td>
                    <td className="py-2 px-4">#{rec.renter_user_id}</td>
                    <td className="py-2 px-4">#{rec.owner_user_id}</td>
                    <td className="py-2 px-4 font-medium">{formatCents(rec.amount_cents)}</td>
                    <td className="py-2 px-4 text-gray-500">{rec.period}</td>
                    <td className="py-2 px-4 text-gray-500">{formatDateTime(rec.created_at)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </div>
    </div>
  )
}
