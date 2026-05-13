import { useState } from 'react'
import * as bookings from '../../api/bookings'
import StatusBadge from '../../components/StatusBadge'
import { formatDateTime } from '../../utils/time'
import { formatCents } from '../../utils/money'
import type { PassView, BookingWithPass } from '../../api/types'

interface ScanResult {
  pass: PassView
  bookingWithPass?: BookingWithPass
}

export default function AdminPassScannerPage() {
  const [passCode, setPassCode] = useState('')
  const [result, setResult] = useState<ScanResult | null>(null)
  const [loading, setLoading] = useState(false)
  const [msg, setMsg] = useState<{ text: string; kind: 'ok' | 'err' } | null>(null)

  async function doQuery(code: string) {
    if (!code.trim()) return
    setLoading(true)
    setMsg(null)
    try {
      const pass = await bookings.adminGetPass(code.trim())
      setResult({ pass })
      setMsg({ text: '查询成功', kind: 'ok' })
    } catch (e) {
      setResult(null)
      setMsg({ text: (e as Error).message, kind: 'err' })
    } finally {
      setLoading(false)
    }
  }

  async function doEnter(code: string) {
    if (!code.trim()) return
    setLoading(true)
    setMsg(null)
    try {
      const bwp = await bookings.adminEnter(code.trim())
      // Refresh pass info
      const pass = await bookings.adminGetPass(code.trim())
      setResult({ pass, bookingWithPass: bwp })
      setMsg({ text: '入场标记成功', kind: 'ok' })
    } catch (e) {
      setMsg({ text: (e as Error).message, kind: 'err' })
    } finally {
      setLoading(false)
    }
  }

  async function doExit(code: string) {
    if (!code.trim()) return
    setLoading(true)
    setMsg(null)
    try {
      const bwp = await bookings.adminExit(code.trim())
      // Refresh pass info
      const pass = await bookings.adminGetPass(code.trim())
      setResult({ pass, bookingWithPass: bwp })
      setMsg({ text: '离场标记成功', kind: 'ok' })
    } catch (e) {
      setMsg({ text: (e as Error).message, kind: 'err' })
    } finally {
      setLoading(false)
    }
  }

  const bwp = result?.bookingWithPass
  const pass = result?.pass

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
            onKeyDown={e => { if (e.key === 'Enter') doQuery(passCode) }}
            className="flex-1 border rounded px-3 py-2 text-sm font-mono focus:outline-none focus:ring-2 focus:ring-blue-300"
          />
        </div>
        <div className="flex flex-wrap gap-2">
          <button
            onClick={() => doQuery(passCode)}
            disabled={!passCode.trim() || loading}
            className="px-4 py-2 bg-gray-700 text-white text-sm rounded hover:bg-gray-800 disabled:opacity-50"
          >
            查询
          </button>
          <button
            onClick={() => doEnter(passCode)}
            disabled={!passCode.trim() || loading}
            className="px-4 py-2 bg-green-600 text-white text-sm rounded hover:bg-green-700 disabled:opacity-50"
          >
            标记入场
          </button>
          <button
            onClick={() => doExit(passCode)}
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

          {/* Pass details */}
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

          {/* Booking details if available */}
          {bwp && (
            <div className="border-t pt-3 space-y-2">
              <h4 className="font-medium text-gray-700 text-sm">订单信息</h4>
              <div className="grid grid-cols-2 gap-2 text-sm">
                <div>
                  <p className="text-xs text-gray-500">订单 ID</p>
                  <p className="font-medium text-gray-800">#{bwp.booking.id}</p>
                </div>
                <div>
                  <p className="text-xs text-gray-500">状态</p>
                  <StatusBadge status={bwp.booking.status} />
                </div>
                <div>
                  <p className="text-xs text-gray-500">车位</p>
                  <p className="font-medium text-gray-800">#{bwp.booking.spot_id}</p>
                </div>
                <div>
                  <p className="text-xs text-gray-500">租客</p>
                  <p className="font-medium text-gray-800">#{bwp.booking.renter_user_id}</p>
                </div>
                <div>
                  <p className="text-xs text-gray-500">开始时间</p>
                  <p className="font-medium text-gray-800">{formatDateTime(bwp.booking.start_at)}</p>
                </div>
                <div>
                  <p className="text-xs text-gray-500">结束时间</p>
                  <p className="font-medium text-gray-800">{formatDateTime(bwp.booking.end_at)}</p>
                </div>
                <div>
                  <p className="text-xs text-gray-500">金额</p>
                  <p className="font-medium text-gray-800">{formatCents(bwp.booking.amount_cents)}</p>
                </div>
                {bwp.booking.entered_at && (
                  <div>
                    <p className="text-xs text-gray-500">入场时间</p>
                    <p className="font-medium text-gray-800">{formatDateTime(bwp.booking.entered_at)}</p>
                  </div>
                )}
                {bwp.booking.exited_at && (
                  <div>
                    <p className="text-xs text-gray-500">离场时间</p>
                    <p className="font-medium text-gray-800">{formatDateTime(bwp.booking.exited_at)}</p>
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
