import { useParams } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import * as visitor from '../../api/visitor'
import { ApiHttpError } from '../../api/client'
import StatusBadge from '../../components/StatusBadge'
import { formatDateTime } from '../../utils/time'

export default function VisitorPassPage() {
  const { passCode } = useParams<{ passCode: string }>()

  const { data: pass, isLoading, isError, error } = useQuery({
    queryKey: ['visitor-pass', passCode],
    queryFn: () => visitor.publicGetPass(passCode!),
    retry: false,
  })

  if (isLoading) {
    return (
      <div className="min-h-screen flex items-center justify-center bg-gray-50">
        <p className="text-gray-500">加载中…</p>
      </div>
    )
  }

  if (isError) {
    let msg = '暂时无法访问'
    if (error instanceof ApiHttpError && error.status >= 400 && error.status < 500) {
      msg = '凭证无效或已过期'
    }
    return (
      <div className="min-h-screen flex items-center justify-center bg-gray-50">
        <div className="bg-white rounded-xl shadow p-8 text-center space-y-2">
          <p className="text-2xl">🚫</p>
          <p className="text-gray-700 font-medium">{msg}</p>
        </div>
      </div>
    )
  }

  if (!pass) return null

  return (
    <div className="min-h-screen bg-gray-50 py-8 px-4">
      <div className="max-w-sm mx-auto">
        <div className="bg-white rounded-2xl shadow-lg p-6 space-y-5">
          {/* Header */}
          <div className="text-center space-y-1">
            <h1 className="text-sm font-medium text-gray-500 uppercase tracking-wider">访客通行凭证</h1>
            <p className="text-blue-600 text-sm font-medium">凭此码进入小区</p>
          </div>

          {/* Pass code — big mono */}
          <div className="bg-blue-50 rounded-xl py-6 text-center">
            <p className="text-4xl font-mono font-bold text-blue-700 tracking-widest break-all">
              {pass.pass_code}
            </p>
          </div>

          {/* Status badge */}
          <div className="flex justify-center">
            <StatusBadge status={pass.status} />
          </div>

          {/* Details */}
          <div className="divide-y divide-gray-100 text-sm">
            <div className="flex justify-between py-2">
              <span className="text-gray-500">车位编号</span>
              <span className="font-mono font-medium text-gray-800">{pass.spot_code}</span>
            </div>
            <div className="flex justify-between py-2">
              <span className="text-gray-500">车牌号码</span>
              <span className="font-mono font-medium text-gray-800">{pass.plate_no}</span>
            </div>
            <div className="flex justify-between py-2">
              <span className="text-gray-500">有效开始</span>
              <span className="text-gray-800">{formatDateTime(pass.valid_from)}</span>
            </div>
            <div className="flex justify-between py-2">
              <span className="text-gray-500">有效结束</span>
              <span className="text-gray-800">{formatDateTime(pass.valid_to)}</span>
            </div>
          </div>
        </div>
      </div>
    </div>
  )
}
