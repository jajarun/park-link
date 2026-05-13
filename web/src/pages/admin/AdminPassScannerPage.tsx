import { useState } from 'react'
import * as bookings from '../../api/bookings'
import StatusBadge from '../../components/StatusBadge'
import { formatDateTime } from '../../utils/time'
import { formatCents } from '../../utils/money'
import type { BookingWithPass } from '../../api/types'

export default function AdminPassScannerPage() {
  const [passCode, setPassCode] = useState('')
  const [result, setResult] = useState<BookingWithPass | null>(null)
  const [loading, setLoading] = useState(false)
  const [msg, setMsg] = useState<{ text: string; kind: 'ok' | 'err' } | null>(null)

  async function run(fn: (code: string) => Promise<BookingWithPass>, okText: string) {
    const code = passCode.trim()
    if (!code) return
    setLoading(true)
    setMsg(null)
    try {
      const data = await fn(code)
      setResult(data)
      setMsg({ text: okText, kind: 'ok' })
    } catch (e) {
      setMsg({ text: (e as Error).message, kind: 'err' })
    } finally {
      setLoading(false)
    }
  }

  const doQuery = () => run(bookings.adminGetPass, '查询成功')
  const doEnter = () => run(bookings.adminEnter, '入场标记成功')
  const doExit = () => run(bookings.adminExit, '离场标记成功')

  const pass = result?.pass
  const booking = result?.booking

  return (
    <div className="space-y-6 max-w-2xl">
      <h2 className="text-xl font-bold text-gray-800">凭证扫描</h2>

      {/* Input area */}
      <div className="bg-white border rounded-lg p-4 space-y-4">
        <div className="flex gap-2">
          <input
            type="text"
            placeholder="输入通行凭证码..."
            value={passCode}
            onChange={e => setPassCode(e.target.value)}
            onKeyDown={e => { if (e.key === 'Enter') doQuery() }}
            className="flex-1 border rounded px-3 py-2 text-sm font-mono focus:outline-none focus:ring-2 focus:ring-blue-300"
          />
        </div>
        <div className="flex flex-wrap gap-2">
          <button
            onClick={doQuery}
            disabled={!passCode.trim() || loading}
            className="px-4 py-2 bg-gray-700 text-white text-sm rounded hover:bg-gray-800 disabled:opacity-50"
          >
            查询
          </button>
          <button
            onClick={doEnter}
            disabled={!passCode.trim() || loading}
            className="px-4 py-2 bg-green-600 text-white text-sm rounded hover:bg-green-700 disabled:opacity-50"
          >
            标记入场
          </button>
          <button
            onClick={doExit}
            disabled={!passCode.trim() || loading}
            className="px-4 py-2 bg-blue-600 text-white text-sm rounded hover:bg-blue-700 disabled:opacity-50"
          >
            标记离场
          </button>
        </div>
        {loading && <p className="text-sm text-gray-500">处理中...</p>}
        {msg && (
          <p className={`text-sm font-medium ${msg.kind === 'ok' ? 'text-green-600' : 'text-red-600'}`}>
            {msg.text}
          </p>
        )}
      </div>

      {/* Result card */}
      {pass && (
        <div className="bg-white border rounded-lg p-4 space-y-4">
          <h3 className="font-semibold text-gray-800">凭证信息</h3>

          <div className="space-y-2">
            <div className="flex flex-wrap items-center gap-3">
              <span className="text-2xl font-bold font-mono text-gray-800">{pass.pass_code}</span>
              <StatusBadge status={pass.status} />
            </div>
            <div className="grid grid-cols-2 gap-2 text-sm">
              <div>
                <p className="text-xs text-gray-500">车位编号</p>
                <p className="font-medium text-gray-800">{pass.spot_code}</p>
              </div>
              <div>
                <p className="text-xs text-gray-500">车牌号</p>
                <p className="font-medium text-gray-800">{pass.plate_no || '—'}</p>
              </div>
              <div>
                <p className="text-xs text-gray-500">有效开始</p>
                <p className="font-medium text-gray-800">{formatDateTime(pass.valid_from)}</p>
              </div>
              <div>
                <p className="text-xs text-gray-500">有效结束</p>
                <p className="font-medium text-gray-800">{formatDateTime(pass.valid_to)}</p>
              </div>
            </div>
          </div>

          {booking && (
            <div className="border-t pt-3 space-y-2">
              <h4 className="font-medium text-gray-700 text-sm">订单信息</h4>
              <div className="grid grid-cols-2 gap-2 text-sm">
                <div>
                  <p className="text-xs text-gray-500">订单 ID</p>
                  <p className="font-medium text-gray-800">#{booking.id}</p>
                </div>
                <div>
                  <p className="text-xs text-gray-500">状态</p>
                  <StatusBadge status={booking.status} />
                </div>
                <div>
                  <p className="text-xs text-gray-500">车位</p>
                  <p className="font-medium text-gray-800">#{booking.spot_id}</p>
                </div>
                <div>
                  <p className="text-xs text-gray-500">租客</p>
                  <p className="font-medium text-gray-800">#{booking.renter_user_id}</p>
                </div>
                <div>
                  <p className="text-xs text-gray-500">开始时间</p>
                  <p className="font-medium text-gray-800">{formatDateTime(booking.start_at)}</p>
                </div>
                <div>
                  <p className="text-xs text-gray-500">结束时间</p>
                  <p className="font-medium text-gray-800">{formatDateTime(booking.end_at)}</p>
                </div>
                <div>
                  <p className="text-xs text-gray-500">金额</p>
                  <p className="font-medium text-gray-800">{formatCents(booking.amount_cents)}</p>
                </div>
                {booking.entered_at && (
                  <div>
                    <p className="text-xs text-gray-500">入场时间</p>
                    <p className="font-medium text-gray-800">{formatDateTime(booking.entered_at)}</p>
                  </div>
                )}
                {booking.exited_at && (
                  <div>
                    <p className="text-xs text-gray-500">离场时间</p>
                    <p className="font-medium text-gray-800">{formatDateTime(booking.exited_at)}</p>
                  </div>
                )}
              </div>
            </div>
          )}
        </div>
      )}
    </div>
  )
}
