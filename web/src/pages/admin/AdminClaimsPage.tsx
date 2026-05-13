import { useState } from 'react'
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import * as spots from '../../api/spots'
import StatusBadge from '../../components/StatusBadge'
import { formatDateTime } from '../../utils/time'
import type { ClaimView } from '../../api/types'

function ClaimRow({
  claim,
  queryKey,
}: {
  claim: ClaimView
  queryKey: readonly unknown[]
}) {
  const qc = useQueryClient()
  const [msg, setMsg] = useState('')

  const approveMut = useMutation({
    mutationFn: () => spots.adminApproveClaim(claim.id),
    onSuccess: () => qc.invalidateQueries({ queryKey: queryKey as unknown[] }),
    onError: (e: Error) => setMsg(e.message),
  })

  const rejectMut = useMutation({
    mutationFn: (note: string) => spots.adminRejectClaim(claim.id, note),
    onSuccess: () => qc.invalidateQueries({ queryKey: queryKey as unknown[] }),
    onError: (e: Error) => setMsg(e.message),
  })

  function handleReject() {
    const note = window.prompt('请输入驳回原因（必填）', '')
    if (note === null) return // cancelled
    if (!note.trim()) {
      alert('驳回原因不能为空')
      return
    }
    rejectMut.mutate(note.trim())
  }

  const isPending = claim.status === 'pending'

  return (
    <div className="bg-white border rounded-lg p-4 space-y-2">
      <div className="flex flex-wrap items-start gap-2">
        <div className="flex-1 min-w-0 space-y-0.5">
          <p className="font-medium text-gray-800 text-sm">
            声明 #{claim.id} · 车位 #{claim.spot_id} · 用户 #{claim.user_id}
          </p>
          <p className="text-xs text-gray-500 break-all">
            凭证: {claim.proof.length > 80 ? claim.proof.slice(0, 80) + '…' : claim.proof}
          </p>
          {claim.review_note && (
            <p className="text-xs text-gray-500">审核备注: {claim.review_note}</p>
          )}
          <p className="text-xs text-gray-400">提交于 {formatDateTime(claim.created_at)}</p>
        </div>
        <StatusBadge status={claim.status} />
      </div>

      {isPending && (
        <div className="flex gap-2 flex-wrap">
          <button
            onClick={() => approveMut.mutate()}
            disabled={approveMut.isPending || rejectMut.isPending}
            className="px-3 py-1 text-xs bg-green-600 text-white rounded hover:bg-green-700 disabled:opacity-50"
          >
            通过
          </button>
          <button
            onClick={handleReject}
            disabled={approveMut.isPending || rejectMut.isPending}
            className="px-3 py-1 text-xs bg-red-500 text-white rounded hover:bg-red-600 disabled:opacity-50"
          >
            驳回
          </button>
          {msg && <p className="text-xs text-red-500 self-center">{msg}</p>}
        </div>
      )}
    </div>
  )
}

export default function AdminClaimsPage() {
  const [status, setStatus] = useState('pending')
  const queryKey = ['admin-claims', status] as const

  const { data, isLoading, isError, error } = useQuery({
    queryKey,
    queryFn: () => spots.adminListClaims(status === 'all' ? '' : status),
  })

  return (
    <div className="space-y-4">
      <h2 className="text-xl font-bold text-gray-800">车位声明审核</h2>

      {/* Status filter */}
      <div className="flex flex-wrap gap-2">
        {(['all', 'pending', 'approved', 'rejected'] as const).map(s => (
          <button
            key={s}
            onClick={() => setStatus(s)}
            className={`px-3 py-1 text-sm rounded-full border transition-colors ${
              status === s
                ? 'bg-blue-600 text-white border-blue-600'
                : 'bg-white text-gray-600 border-gray-300 hover:bg-gray-50'
            }`}
          >
            {s === 'all' ? '全部' : s === 'pending' ? '待审核' : s === 'approved' ? '已通过' : '已驳回'}
          </button>
        ))}
      </div>

      {/* Results */}
      {isLoading && <p className="text-gray-500 text-sm">加载中...</p>}
      {isError && (
        <p className="text-red-500 text-sm">加载失败: {(error as Error).message}</p>
      )}
      {data && data.length === 0 && (
        <p className="text-gray-400 text-sm text-center py-8">暂无声明记录</p>
      )}
      <div className="space-y-3">
        {data?.map(claim => (
          <ClaimRow key={claim.id} claim={claim} queryKey={queryKey} />
        ))}
      </div>
    </div>
  )
}
