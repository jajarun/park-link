import { useState } from 'react'
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import * as disputes from '../../api/disputes'
import StatusBadge from '../../components/StatusBadge'
import { formatDateTime } from '../../utils/time'
import type { DisputeView } from '../../api/types'

const STATUS_FILTERS: Array<{ value: string; label: string }> = [
  { value: 'all', label: '全部' },
  { value: 'open', label: '待处理' },
  { value: 'processing', label: '处理中' },
  { value: 'resolved', label: '已解决' },
]

function DisputeRow({ d, queryKey }: { d: DisputeView; queryKey: readonly unknown[] }) {
  const qc = useQueryClient()
  const [expanded, setExpanded] = useState(false)

  const processMut = useMutation({
    mutationFn: () => disputes.adminProcess(d.id),
    onSuccess: () => qc.invalidateQueries({ queryKey: queryKey as unknown[] }),
  })

  const resolveMut = useMutation({
    mutationFn: (resolution: string) => disputes.adminResolve(d.id, resolution),
    onSuccess: () => qc.invalidateQueries({ queryKey: queryKey as unknown[] }),
  })

  function handleResolve() {
    const resolution = window.prompt('处理结果')
    if (resolution === null) return
    resolveMut.mutate(resolution)
  }

  return (
    <div className="bg-white border rounded-lg p-4 space-y-2">
      <div className="flex flex-wrap items-start gap-2 justify-between">
        <div className="flex-1 min-w-0">
          <p className="font-medium text-sm text-gray-800">
            纠纷 #{d.id} · 订单 #{d.booking_id}
          </p>
          <p className="text-xs text-gray-500 mt-0.5">
            发起人 #{d.initiator_user_id}
            {d.handler_user_id > 0 ? ` · 处理人 #${d.handler_user_id}` : ''}
          </p>
        </div>
        <StatusBadge status={d.status} />
      </div>

      {/* Description */}
      <div
        className="text-sm text-gray-700 cursor-pointer"
        onClick={() => setExpanded(v => !v)}
      >
        {expanded ? d.description : (d.description.length > 80 ? d.description.slice(0, 80) + '…' : d.description)}
        {d.description.length > 80 && (
          <span className="text-blue-500 ml-1 text-xs">{expanded ? '收起' : '展开'}</span>
        )}
      </div>

      {d.resolution && (
        <p className="text-sm text-gray-500">
          <span className="font-medium text-gray-600">处理结果：</span>{d.resolution}
        </p>
      )}

      <p className="text-xs text-gray-400">{formatDateTime(d.created_at)}</p>

      {/* Actions */}
      <div className="flex flex-wrap gap-2 pt-1">
        {d.status === 'open' && (
          <button
            onClick={() => processMut.mutate()}
            disabled={processMut.isPending}
            className="px-3 py-1 text-xs bg-yellow-50 text-yellow-700 border border-yellow-300 rounded hover:bg-yellow-100 disabled:opacity-50"
          >
            标记处理
          </button>
        )}
        {(d.status === 'open' || d.status === 'processing') && (
          <button
            onClick={handleResolve}
            disabled={resolveMut.isPending}
            className="px-3 py-1 text-xs bg-green-50 text-green-700 border border-green-300 rounded hover:bg-green-100 disabled:opacity-50"
          >
            解决
          </button>
        )}
      </div>

      {(processMut.isError || resolveMut.isError) && (
        <p className="text-red-500 text-xs">
          操作失败: {((processMut.error ?? resolveMut.error) as Error).message}
        </p>
      )}
    </div>
  )
}

export default function AdminDisputesPage() {
  const [statusFilter, setStatusFilter] = useState('all')
  const queryKey = ['admin-disputes', statusFilter] as const

  const { data, isLoading, isError, error } = useQuery({
    queryKey,
    queryFn: () => disputes.adminList(statusFilter === 'all' ? '' : statusFilter),
  })

  const list = data ?? []

  return (
    <div className="space-y-4">
      <h2 className="text-xl font-bold text-gray-800">纠纷管理</h2>

      {/* Status filter chips */}
      <div className="flex flex-wrap gap-2">
        {STATUS_FILTERS.map(s => (
          <button
            key={s.value}
            onClick={() => setStatusFilter(s.value)}
            className={`px-3 py-1 text-xs rounded-full border transition-colors ${
              statusFilter === s.value
                ? 'bg-blue-600 text-white border-blue-600'
                : 'bg-white text-gray-600 border-gray-300 hover:bg-gray-50'
            }`}
          >
            {s.label}
          </button>
        ))}
      </div>

      {isLoading && <p className="text-gray-500 text-sm">加载中...</p>}
      {isError && (
        <p className="text-red-500 text-sm">加载失败: {(error as Error).message}</p>
      )}
      {!isLoading && list.length === 0 && (
        <p className="text-gray-400 text-sm text-center py-8">暂无纠纷记录</p>
      )}

      <div className="space-y-3">
        {list.map(d => (
          <DisputeRow key={d.id} d={d} queryKey={queryKey} />
        ))}
      </div>
    </div>
  )
}
