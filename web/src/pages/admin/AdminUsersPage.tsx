import { useState } from 'react'
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import * as users from '../../api/users'
import * as credit from '../../api/credit'
import StatusBadge from '../../components/StatusBadge'
import type { User } from '../../api/types'

function CreditPanel({
  user,
  onClose,
  queryKey,
}: {
  user: User
  onClose: () => void
  queryKey: readonly unknown[]
}) {
  const qc = useQueryClient()
  const [delta, setDelta] = useState('')
  const [note, setNote] = useState('')
  const [msg, setMsg] = useState('')

  const mut = useMutation({
    mutationFn: () => credit.adminAdjust(user.id, { delta: Number(delta), note }),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: queryKey as unknown as unknown[] })
      setMsg('已提交')
      setDelta('')
      setNote('')
    },
    onError: (e: Error) => setMsg(e.message),
  })

  return (
    <div className="mt-2 p-3 bg-gray-50 border rounded-lg space-y-2">
      <p className="text-sm font-medium text-gray-700">调整信用分（当前 {user.credit_score}）</p>
      <input
        type="number"
        placeholder="调整量（非零）"
        value={delta}
        onChange={e => setDelta(e.target.value)}
        className="block w-full border rounded px-2 py-1 text-sm"
      />
      <textarea
        placeholder="备注说明"
        value={note}
        onChange={e => setNote(e.target.value)}
        className="block w-full border rounded px-2 py-1 text-sm"
        rows={2}
      />
      {msg && <p className="text-xs text-blue-600">{msg}</p>}
      <div className="flex gap-2">
        <button
          onClick={() => mut.mutate()}
          disabled={!delta || Number(delta) === 0 || mut.isPending}
          className="px-3 py-1 text-sm bg-blue-600 text-white rounded disabled:opacity-50"
        >
          确认
        </button>
        <button onClick={onClose} className="px-3 py-1 text-sm bg-gray-200 rounded">
          取消
        </button>
      </div>
    </div>
  )
}

function UserRow({ user, queryKey }: { user: User; queryKey: readonly unknown[] }) {
  const qc = useQueryClient()
  const [showCredit, setShowCredit] = useState(false)

  const isOwner = user.roles.includes('owner')
  const isAdmin = user.roles.includes('admin')

  const ownerMut = useMutation({
    mutationFn: () =>
      isOwner ? users.adminRevokeRole(user.id, 'owner') : users.adminGrantRole(user.id, 'owner'),
    onSuccess: () => qc.invalidateQueries({ queryKey: queryKey as unknown[] }),
  })

  const adminMut = useMutation({
    mutationFn: () =>
      isAdmin ? users.adminRevokeRole(user.id, 'admin') : users.adminGrantRole(user.id, 'admin'),
    onSuccess: () => qc.invalidateQueries({ queryKey: queryKey as unknown[] }),
  })

  const statusMut = useMutation({
    mutationFn: () =>
      users.adminSetStatus(user.id, user.status === 'active' ? 'frozen' : 'active'),
    onSuccess: () => qc.invalidateQueries({ queryKey: queryKey as unknown[] }),
  })

  return (
    <div className="bg-white border rounded-lg p-4 space-y-3">
      {/* Header */}
      <div className="flex flex-wrap items-start gap-2">
        <div className="flex-1 min-w-0">
          <p className="font-medium text-gray-800 truncate">
            #{user.id}&nbsp;{user.nickname}
          </p>
          <p className="text-xs text-gray-500">信用分: {user.credit_score}</p>
        </div>
        <StatusBadge status={user.status} />
      </div>

      {/* Roles */}
      <div className="flex flex-wrap gap-1">
        {user.roles.length > 0
          ? user.roles.map(r => (
              <span
                key={r}
                className="text-xs bg-indigo-100 text-indigo-700 px-2 py-0.5 rounded-full"
              >
                {r}
              </span>
            ))
          : <span className="text-xs text-gray-400">无角色</span>}
      </div>

      {/* Actions */}
      <div className="flex flex-wrap gap-2">
        <button
          onClick={() => ownerMut.mutate()}
          disabled={ownerMut.isPending}
          className="px-3 py-1 text-xs border rounded hover:bg-gray-50 disabled:opacity-50"
        >
          {isOwner ? '撤销 owner' : '授予 owner'}
        </button>
        <button
          onClick={() => adminMut.mutate()}
          disabled={adminMut.isPending}
          className="px-3 py-1 text-xs border rounded hover:bg-gray-50 disabled:opacity-50"
        >
          {isAdmin ? '撤销 admin' : '授予 admin'}
        </button>
        <button
          onClick={() => statusMut.mutate()}
          disabled={statusMut.isPending}
          className={`px-3 py-1 text-xs border rounded disabled:opacity-50 ${
            user.status === 'active'
              ? 'text-red-600 border-red-300 hover:bg-red-50'
              : 'text-green-600 border-green-300 hover:bg-green-50'
          }`}
        >
          {user.status === 'active' ? '冻结' : '解冻'}
        </button>
        <button
          onClick={() => setShowCredit(v => !v)}
          className="px-3 py-1 text-xs border rounded hover:bg-gray-50"
        >
          调整信用分
        </button>
      </div>

      {showCredit && (
        <CreditPanel
          user={user}
          onClose={() => setShowCredit(false)}
          queryKey={queryKey}
        />
      )}
    </div>
  )
}

export default function AdminUsersPage() {
  const [input, setInput] = useState('')
  const [q, setQ] = useState('')
  const queryKey = ['admin-users', q] as const

  const { data, isLoading, isError, error } = useQuery({
    queryKey,
    queryFn: () => users.adminSearchUsers(q),
  })

  function handleSearch(e: React.FormEvent) {
    e.preventDefault()
    setQ(input.trim())
  }

  return (
    <div className="space-y-4">
      <h2 className="text-xl font-bold text-gray-800">用户管理</h2>

      {/* Search */}
      <form onSubmit={handleSearch} className="flex gap-2">
        <input
          type="text"
          placeholder="搜索昵称..."
          value={input}
          onChange={e => setInput(e.target.value)}
          className="flex-1 border rounded px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-blue-300"
        />
        <button
          type="submit"
          className="px-4 py-2 bg-blue-600 text-white text-sm rounded hover:bg-blue-700"
        >
          搜索
        </button>
      </form>

      {/* Results */}
      {isLoading && <p className="text-gray-500 text-sm">加载中...</p>}
      {isError && (
        <p className="text-red-500 text-sm">加载失败: {(error as Error).message}</p>
      )}
      {data && data.length === 0 && (
        <p className="text-gray-400 text-sm text-center py-8">暂无用户</p>
      )}
      <div className="space-y-3">
        {data?.map(user => (
          <UserRow key={user.id} user={user} queryKey={queryKey} />
        ))}
      </div>
    </div>
  )
}
