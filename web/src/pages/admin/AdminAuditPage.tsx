import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import * as audit from '../../api/audit'
import { formatDateTime } from '../../utils/time'

const KNOWN_ACTIONS = [
  'user.grant_role',
  'user.revoke_role',
  'user.set_status',
  'spot.approve_claim',
  'spot.reject_claim',
  'spot.delete',
  'dispute.process',
  'dispute.resolve',
  'billing.export',
  'credit.admin_adjust',
]

export default function AdminAuditPage() {
  const [action, setAction] = useState('')
  const [customAction, setCustomAction] = useState('')
  const [targetType, setTargetType] = useState('')
  const [actorUserIdInput, setActorUserIdInput] = useState('')
  const [targetIdInput, setTargetIdInput] = useState('')

  // Applied filters (updated on form submit)
  const [appliedAction, setAppliedAction] = useState('')
  const [appliedTargetType, setAppliedTargetType] = useState('')
  const [appliedActorUserId, setAppliedActorUserId] = useState<number>(0)
  const [appliedTargetId, setAppliedTargetId] = useState<number>(0)

  const effectiveAction = action === '__custom' ? customAction : action

  const queryKey = [
    'admin-audit',
    appliedAction,
    appliedTargetType,
    appliedActorUserId,
    appliedTargetId,
  ] as const

  const { data, isLoading, isError, error } = useQuery({
    queryKey,
    queryFn: () =>
      audit.adminSearch({
        action: appliedAction || undefined,
        target_type: appliedTargetType || undefined,
        actor_user_id: appliedActorUserId > 0 ? String(appliedActorUserId) : undefined,
        target_id: appliedTargetId > 0 ? String(appliedTargetId) : undefined,
      }),
  })

  function handleSearch(e: React.FormEvent) {
    e.preventDefault()
    setAppliedAction(effectiveAction)
    setAppliedTargetType(targetType.trim())
    setAppliedActorUserId(actorUserIdInput ? Number(actorUserIdInput) : 0)
    setAppliedTargetId(targetIdInput ? Number(targetIdInput) : 0)
  }

  function handleReset() {
    setAction('')
    setCustomAction('')
    setTargetType('')
    setActorUserIdInput('')
    setTargetIdInput('')
    setAppliedAction('')
    setAppliedTargetType('')
    setAppliedActorUserId(0)
    setAppliedTargetId(0)
  }

  const list = data ?? []

  return (
    <div className="space-y-4">
      <h2 className="text-xl font-bold text-gray-800">审计日志</h2>

      {/* Filter form */}
      <form onSubmit={handleSearch} className="bg-white rounded-xl shadow p-4 space-y-3">
        <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
          {/* Action select */}
          <div className="space-y-1">
            <label className="text-xs font-medium text-gray-600">操作类型</label>
            <select
              value={action}
              onChange={e => setAction(e.target.value)}
              className="w-full border rounded px-3 py-1.5 text-sm focus:outline-none focus:ring-2 focus:ring-blue-300"
            >
              <option value="">全部</option>
              {KNOWN_ACTIONS.map(a => (
                <option key={a} value={a}>{a}</option>
              ))}
              <option value="__custom">自定义…</option>
            </select>
            {action === '__custom' && (
              <input
                type="text"
                placeholder="输入自定义 action"
                value={customAction}
                onChange={e => setCustomAction(e.target.value)}
                className="w-full border rounded px-3 py-1.5 text-sm focus:outline-none focus:ring-2 focus:ring-blue-300 mt-1"
              />
            )}
          </div>

          {/* Target type */}
          <div className="space-y-1">
            <label className="text-xs font-medium text-gray-600">目标类型（可选）</label>
            <input
              type="text"
              placeholder="例：user, spot, booking"
              value={targetType}
              onChange={e => setTargetType(e.target.value)}
              className="w-full border rounded px-3 py-1.5 text-sm focus:outline-none focus:ring-2 focus:ring-blue-300"
            />
          </div>

          {/* Actor user ID */}
          <div className="space-y-1">
            <label className="text-xs font-medium text-gray-600">操作人 ID（0=全部）</label>
            <input
              type="number"
              placeholder="用户 ID"
              value={actorUserIdInput}
              onChange={e => setActorUserIdInput(e.target.value)}
              min="0"
              className="w-full border rounded px-3 py-1.5 text-sm focus:outline-none focus:ring-2 focus:ring-blue-300"
            />
          </div>

          {/* Target ID */}
          <div className="space-y-1">
            <label className="text-xs font-medium text-gray-600">目标 ID（0=全部）</label>
            <input
              type="number"
              placeholder="目标对象 ID"
              value={targetIdInput}
              onChange={e => setTargetIdInput(e.target.value)}
              min="0"
              className="w-full border rounded px-3 py-1.5 text-sm focus:outline-none focus:ring-2 focus:ring-blue-300"
            />
          </div>
        </div>

        <div className="flex gap-2 pt-1">
          <button
            type="submit"
            className="px-4 py-1.5 bg-blue-600 text-white text-sm rounded hover:bg-blue-700"
          >
            查询
          </button>
          <button
            type="button"
            onClick={handleReset}
            className="px-4 py-1.5 bg-gray-100 text-gray-600 text-sm rounded hover:bg-gray-200"
          >
            重置
          </button>
        </div>
      </form>

      {/* Results */}
      {isLoading && <p className="text-gray-500 text-sm">加载中...</p>}
      {isError && (
        <p className="text-red-500 text-sm">加载失败: {(error as Error).message}</p>
      )}
      {!isLoading && list.length === 0 && (
        <p className="text-gray-400 text-sm text-center py-8">暂无审计记录</p>
      )}

      {list.length > 0 && (
        <div className="bg-white rounded-xl shadow overflow-hidden">
          <div className="overflow-x-auto">
            <table className="w-full text-sm text-left border-collapse">
              <thead>
                <tr className="border-b text-xs text-gray-500 uppercase bg-gray-50">
                  <th className="py-2 px-4">ID</th>
                  <th className="py-2 px-4">操作人</th>
                  <th className="py-2 px-4">操作</th>
                  <th className="py-2 px-4">目标类型</th>
                  <th className="py-2 px-4">目标 ID</th>
                  <th className="py-2 px-4">详情</th>
                  <th className="py-2 px-4">时间</th>
                </tr>
              </thead>
              <tbody>
                {list.map(log => (
                  <tr key={log.id} className="border-b hover:bg-gray-50">
                    <td className="py-2 px-4 font-mono text-gray-700">#{log.id}</td>
                    <td className="py-2 px-4">#{log.actor_user_id}</td>
                    <td className="py-2 px-4">
                      <span className="font-mono text-xs bg-gray-100 px-1.5 py-0.5 rounded">
                        {log.action}
                      </span>
                    </td>
                    <td className="py-2 px-4 text-gray-500">{log.target_type}</td>
                    <td className="py-2 px-4 text-gray-500">{log.target_id}</td>
                    <td className="py-2 px-4 text-gray-600 max-w-xs truncate" title={log.detail}>
                      {log.detail}
                    </td>
                    <td className="py-2 px-4 text-gray-400">{formatDateTime(log.created_at)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      )}
    </div>
  )
}
