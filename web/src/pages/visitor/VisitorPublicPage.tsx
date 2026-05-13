import { useState } from 'react'
import { useParams, useNavigate } from 'react-router-dom'
import { useQuery, useMutation } from '@tanstack/react-query'
import * as visitor from '../../api/visitor'
import { ApiHttpError } from '../../api/client'
import { localInputToRFC3339 } from '../../utils/time'

export default function VisitorPublicPage() {
  const { token } = useParams<{ token: string }>()
  const navigate = useNavigate()

  const [visitorName, setVisitorName] = useState('')
  const [visitorPhone, setVisitorPhone] = useState('')
  const [visitorPlate, setVisitorPlate] = useState('')
  const [start, setStart] = useState('')
  const [end, setEnd] = useState('')
  const [formError, setFormError] = useState<string | null>(null)

  const { data: link, isLoading, isError, error } = useQuery({
    queryKey: ['visitor-link', token],
    queryFn: () => visitor.publicGetLink(token!),
    retry: false,
  })

  const mutation = useMutation({
    mutationFn: (body: {
      visitor_name: string
      visitor_phone: string
      visitor_plate: string
      start: string
      end: string
    }) => visitor.publicCreateBooking(token!, body),
    onSuccess: (data) => {
      if (data.pass) {
        navigate(`/visitor/passes/${data.pass.pass_code}`, { replace: true })
      }
    },
    onError: (err) => {
      if (err instanceof ApiHttpError) {
        setFormError(err.message)
      } else {
        setFormError('预约失败，请稍后重试')
      }
    },
  })

  function handleSubmit(e: React.FormEvent) {
    e.preventDefault()
    setFormError(null)
    mutation.mutate({
      visitor_name: visitorName,
      visitor_phone: visitorPhone,
      visitor_plate: visitorPlate,
      start: localInputToRFC3339(start),
      end: localInputToRFC3339(end),
    })
  }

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
      msg = '链接无效'
    }
    return (
      <div className="min-h-screen flex items-center justify-center bg-gray-50">
        <div className="bg-white rounded-xl shadow p-8 text-center space-y-2">
          <p className="text-2xl">🚫</p>
          <p className="text-gray-700 font-medium">{msg}</p>
          <p className="text-gray-400 text-sm">请联系车位所有者获取有效链接</p>
        </div>
      </div>
    )
  }

  return (
    <div className="min-h-screen bg-gray-50 py-8 px-4">
      <div className="max-w-md mx-auto space-y-4">
        {/* Spot info card */}
        {link && (
          <div className="bg-white rounded-xl shadow p-5 space-y-1">
            <h1 className="text-lg font-bold text-gray-800">访客预约</h1>
            <div className="text-sm text-gray-600 space-y-0.5 pt-1">
              <div>
                <span className="text-gray-400">车位编号：</span>
                <span className="font-mono font-medium">#{link.spot_id}</span>
              </div>
            </div>
            <p className="text-xs text-gray-400 pt-1">请填写下方信息完成预约</p>
          </div>
        )}

        {/* Booking form */}
        <form onSubmit={handleSubmit} className="bg-white rounded-xl shadow p-5 space-y-4">
          <div>
            <label className="block text-sm font-medium text-gray-700 mb-1">
              访客姓名 <span className="text-red-500">*</span>
            </label>
            <input
              type="text"
              required
              value={visitorName}
              onChange={e => setVisitorName(e.target.value)}
              placeholder="请输入真实姓名"
              className="w-full border border-gray-300 rounded-lg px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-blue-500"
            />
          </div>

          <div>
            <label className="block text-sm font-medium text-gray-700 mb-1">
              联系电话
            </label>
            <input
              type="tel"
              value={visitorPhone}
              onChange={e => setVisitorPhone(e.target.value)}
              placeholder="可选"
              className="w-full border border-gray-300 rounded-lg px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-blue-500"
            />
          </div>

          <div>
            <label className="block text-sm font-medium text-gray-700 mb-1">
              车牌号码 <span className="text-red-500">*</span>
            </label>
            <input
              type="text"
              required
              value={visitorPlate}
              onChange={e => setVisitorPlate(e.target.value)}
              placeholder="例：粤A12345"
              className="w-full border border-gray-300 rounded-lg px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-blue-500"
            />
          </div>

          <div>
            <label className="block text-sm font-medium text-gray-700 mb-1">
              开始时间 <span className="text-red-500">*</span>
            </label>
            <input
              type="datetime-local"
              required
              value={start}
              onChange={e => setStart(e.target.value)}
              className="w-full border border-gray-300 rounded-lg px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-blue-500"
            />
          </div>

          <div>
            <label className="block text-sm font-medium text-gray-700 mb-1">
              结束时间 <span className="text-red-500">*</span>
            </label>
            <input
              type="datetime-local"
              required
              value={end}
              onChange={e => setEnd(e.target.value)}
              className="w-full border border-gray-300 rounded-lg px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-blue-500"
            />
          </div>

          {formError && (
            <p className="text-red-600 text-sm">{formError}</p>
          )}

          <button
            type="submit"
            disabled={mutation.isPending}
            className="w-full bg-blue-600 text-white font-semibold py-2.5 rounded-lg hover:bg-blue-700 disabled:opacity-50 transition-colors"
          >
            {mutation.isPending ? '提交中…' : '确认预约'}
          </button>
        </form>
      </div>
    </div>
  )
}
