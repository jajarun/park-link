import { useState } from 'react'
import { useParams, useNavigate } from 'react-router-dom'
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import * as spotsApi from '../../api/spots'
import * as visitorApi from '../../api/visitor'
import { formatDateTime } from '../../utils/time'
import StatusBadge from '../../components/StatusBadge'

export default function VisitorLinksPage() {
  const { id } = useParams<{ id: string }>()
  const navigate = useNavigate()
  const qc = useQueryClient()
  const spotId = Number(id)

  const [maxUses, setMaxUses] = useState(1)
  const [validHours, setValidHours] = useState(24)
  const [newToken, setNewToken] = useState('')
  const [copied, setCopied] = useState(false)
  const [createError, setCreateError] = useState('')

  const { data: spotDetail } = useQuery({
    queryKey: ['spot', spotId],
    queryFn: () => spotsApi.getSpotDetail(spotId),
    enabled: !!spotId,
  })

  const { data: links, isLoading } = useQuery({
    queryKey: ['visitor-links', spotId],
    queryFn: () => visitorApi.listVisitorLinks(spotId),
    enabled: !!spotId,
  })

  const createMutation = useMutation({
    mutationFn: () => visitorApi.createVisitorLink(spotId, { max_uses: maxUses, valid_hours: validHours }),
    onSuccess: data => {
      qc.invalidateQueries({ queryKey: ['visitor-links', spotId] })
      setNewToken(data.token)
      setCreateError('')
    },
    onError: (err: Error) => setCreateError(err.message),
  })

  const disableMutation = useMutation({
    mutationFn: (linkId: number) => visitorApi.disableVisitorLink(linkId),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['visitor-links', spotId] }),
  })

  const newLinkUrl = newToken ? `${window.location.origin}/visitor/${newToken}` : ''

  function handleCopy() {
    navigator.clipboard.writeText(newLinkUrl).then(() => {
      setCopied(true)
      setTimeout(() => setCopied(false), 2000)
    })
  }

  return (
    <div className="max-w-md mx-auto p-4 space-y-4">
      <div className="flex items-center gap-3">
        <button onClick={() => navigate(-1)} className="text-gray-500 hover:text-gray-700">
          ← 返回
        </button>
        <div>
          <h1 className="text-xl font-bold text-gray-800">访客链接</h1>
          {spotDetail && (
            <p className="text-sm text-gray-500">{spotDetail.spot.code} · {spotDetail.spot.area}</p>
          )}
        </div>
      </div>

      {/* Create form */}
      <div className="bg-white rounded-xl shadow p-4 space-y-3">
        <h2 className="text-sm font-semibold text-gray-700">生成新链接</h2>
        <div className="flex gap-4">
          <label className="flex-1 text-sm text-gray-600">
            最大使用次数
            <input
              type="number"
              min={1}
              value={maxUses}
              onChange={e => setMaxUses(Number(e.target.value))}
              className="mt-1 w-full border border-gray-300 rounded-lg px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-blue-400"
            />
          </label>
          <label className="flex-1 text-sm text-gray-600">
            有效时长（小时）
            <input
              type="number"
              min={1}
              value={validHours}
              onChange={e => setValidHours(Number(e.target.value))}
              className="mt-1 w-full border border-gray-300 rounded-lg px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-blue-400"
            />
          </label>
        </div>

        {createError && (
          <div className="bg-red-50 border border-red-200 text-red-700 rounded-lg px-3 py-2 text-sm">
            {createError}
          </div>
        )}

        <button
          onClick={() => createMutation.mutate()}
          disabled={createMutation.isPending}
          className="w-full bg-blue-600 text-white rounded-lg py-2.5 text-sm font-semibold hover:bg-blue-700 disabled:opacity-50 transition-colors"
        >
          {createMutation.isPending ? '生成中…' : '生成链接'}
        </button>
      </div>

      {/* Newly created link */}
      {newLinkUrl && (
        <div className="bg-green-50 border border-green-200 rounded-xl p-4 space-y-3">
          <div className="text-sm font-semibold text-green-800">链接已生成！分享给访客：</div>
          <div className="bg-white rounded-lg border border-green-200 px-3 py-2 text-xs font-mono break-all text-gray-700">
            {newLinkUrl}
          </div>
          <div className="flex items-center gap-3">
            <button
              onClick={handleCopy}
              className="bg-green-600 text-white text-sm px-4 py-2 rounded-lg hover:bg-green-700 transition-colors"
            >
              复制
            </button>
            {copied && (
              <span className="text-green-600 text-sm font-medium">已复制</span>
            )}
          </div>
        </div>
      )}

      {/* Links list */}
      <div>
        <h2 className="text-sm font-semibold text-gray-700 mb-2">历史链接</h2>

        {isLoading && <div className="text-center text-gray-500 py-4">加载中…</div>}

        {links && links.length === 0 && (
          <div className="text-center text-gray-400 py-4 text-sm">暂无链接</div>
        )}

        {links && links.length > 0 && (
          <div className="space-y-2">
            {links.map(link => (
              <div key={link.id} className="bg-white rounded-xl shadow p-3 flex items-start gap-3">
                <div className="flex-1 min-w-0">
                  <div className="font-mono text-xs text-gray-600 truncate">
                    {link.token.slice(0, 12)}…
                  </div>
                  <div className="text-xs text-gray-500 mt-1">
                    已用 {link.used_count}/{link.max_uses} 次 · 到期 {formatDateTime(link.expires_at)}
                  </div>
                </div>
                <div className="flex items-center gap-2 flex-none">
                  <StatusBadge status={link.status} />
                  {link.status === 'active' && (
                    <button
                      onClick={() => disableMutation.mutate(link.id)}
                      disabled={disableMutation.isPending}
                      className="text-xs text-red-500 hover:text-red-700 border border-red-200 px-2 py-0.5 rounded"
                    >
                      禁用
                    </button>
                  )}
                </div>
              </div>
            ))}
          </div>
        )}
      </div>
    </div>
  )
}
