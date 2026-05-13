import { useState } from 'react'
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import * as spots from '../../api/spots'
import StatusBadge from '../../components/StatusBadge'
import type { ParkingSpotView } from '../../api/types'

// ─── Filter state ────────────────────────────────────────────────────────────
interface Filters {
  q: string
  ownership_status: string
}

// ─── Edit row inline panel ────────────────────────────────────────────────────
function EditPanel({
  spot,
  onClose,
  queryKey,
}: {
  spot: ParkingSpotView
  onClose: () => void
  queryKey: readonly unknown[]
}) {
  const qc = useQueryClient()
  const [area, setArea] = useState(spot.area)
  const [refName, setRefName] = useState(spot.ref_owner_name)
  const [status, setStatus] = useState<'active' | 'disabled'>(spot.status)
  const [msg, setMsg] = useState('')

  const mut = useMutation({
    mutationFn: () => {
      const body: Record<string, string> = {}
      if (area.trim()) body.area = area.trim()
      if (refName.trim()) body.ref_owner_name = refName.trim()
      body.status = status
      return spots.adminUpdateSpot(spot.id, body)
    },
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: queryKey as unknown as unknown[] })
      onClose()
    },
    onError: (e: Error) => setMsg(e.message),
  })

  return (
    <div className="mt-3 p-3 bg-gray-50 border rounded-lg space-y-2">
      <p className="text-sm font-medium text-gray-700">编辑车位 #{spot.id}</p>
      <input
        type="text"
        placeholder="区域"
        value={area}
        onChange={e => setArea(e.target.value)}
        className="block w-full border rounded px-2 py-1 text-sm"
      />
      <input
        type="text"
        placeholder="参考业主姓名"
        value={refName}
        onChange={e => setRefName(e.target.value)}
        className="block w-full border rounded px-2 py-1 text-sm"
      />
      <select
        value={status}
        onChange={e => setStatus(e.target.value as 'active' | 'disabled')}
        className="block w-full border rounded px-2 py-1 text-sm"
      >
        <option value="active">启用</option>
        <option value="disabled">停用</option>
      </select>
      {msg && <p className="text-xs text-red-600">{msg}</p>}
      <div className="flex gap-2">
        <button
          onClick={() => mut.mutate()}
          disabled={mut.isPending}
          className="px-3 py-1 text-sm bg-blue-600 text-white rounded disabled:opacity-50"
        >
          保存
        </button>
        <button onClick={onClose} className="px-3 py-1 text-sm bg-gray-200 rounded">
          取消
        </button>
      </div>
    </div>
  )
}

// ─── Single spot row ──────────────────────────────────────────────────────────
function SpotRow({
  spot,
  queryKey,
}: {
  spot: ParkingSpotView
  queryKey: readonly unknown[]
}) {
  const qc = useQueryClient()
  const [showEdit, setShowEdit] = useState(false)

  const toggleStatus = useMutation({
    mutationFn: () =>
      spots.adminUpdateSpot(spot.id, {
        status: spot.status === 'active' ? 'disabled' : 'active',
      }),
    onSuccess: () => qc.invalidateQueries({ queryKey: queryKey as unknown[] }),
  })

  const deleteMut = useMutation({
    mutationFn: () => spots.adminDeleteSpot(spot.id),
    onSuccess: () => qc.invalidateQueries({ queryKey: queryKey as unknown[] }),
  })

  function handleDelete() {
    if (window.confirm(`确认删除车位 ${spot.code}？此操作不可撤销。`)) {
      deleteMut.mutate()
    }
  }

  return (
    <div className="bg-white border rounded-lg p-4 space-y-2">
      <div className="flex flex-wrap items-start gap-2">
        <div className="flex-1 min-w-0">
          <p className="font-medium text-gray-800">
            {spot.code}
            {spot.area && <span className="text-gray-500 ml-2 text-sm">({spot.area})</span>}
          </p>
          <p className="text-xs text-gray-500">
            业主ID: {spot.owner_user_id || '—'} · 参考业主: {spot.ref_owner_name || '—'}
          </p>
        </div>
        <div className="flex gap-1">
          <StatusBadge status={spot.ownership_status} />
          <StatusBadge status={spot.status} />
        </div>
      </div>
      <div className="flex flex-wrap gap-2">
        <button
          onClick={() => setShowEdit(v => !v)}
          className="px-3 py-1 text-xs border rounded hover:bg-gray-50"
        >
          {showEdit ? '取消编辑' : '编辑'}
        </button>
        <button
          onClick={() => toggleStatus.mutate()}
          disabled={toggleStatus.isPending}
          className="px-3 py-1 text-xs border rounded hover:bg-gray-50 disabled:opacity-50"
        >
          {spot.status === 'active' ? '停用' : '启用'}
        </button>
        <button
          onClick={handleDelete}
          disabled={spot.ownership_status !== 'unclaimed' || deleteMut.isPending}
          title={spot.ownership_status !== 'unclaimed' ? '仅 unclaimed 车位可删除' : ''}
          className="px-3 py-1 text-xs border border-red-200 text-red-600 rounded hover:bg-red-50 disabled:opacity-40 disabled:cursor-not-allowed"
        >
          删除
        </button>
      </div>
      {showEdit && (
        <EditPanel spot={spot} onClose={() => setShowEdit(false)} queryKey={queryKey} />
      )}
    </div>
  )
}

// ─── Main page ────────────────────────────────────────────────────────────────
export default function AdminSpotsPage() {
  const qc = useQueryClient()

  // Filters
  const [qInput, setQInput] = useState('')
  const [filters, setFilters] = useState<Filters>({ q: '', ownership_status: '' })
  const queryKey = ['admin-spots', filters] as const

  // Create form
  const [newCode, setNewCode] = useState('')
  const [newArea, setNewArea] = useState('')
  const [newRefName, setNewRefName] = useState('')
  const [createMsg, setCreateMsg] = useState('')

  // Import form
  const [csvText, setCsvText] = useState('')
  const [importMsg, setImportMsg] = useState('')

  const { data, isLoading, isError, error } = useQuery({
    queryKey,
    queryFn: () => spots.adminSearchSpots(filters.q),
  })

  // Filter data client-side for ownership_status (API only supports q)
  const displayed = filters.ownership_status
    ? (data ?? []).filter(s => s.ownership_status === filters.ownership_status)
    : data ?? []

  function handleSearch(e: React.FormEvent) {
    e.preventDefault()
    setFilters(f => ({ ...f, q: qInput.trim() }))
  }

  // Create spot
  const createMut = useMutation({
    mutationFn: () =>
      spots.adminCreateSpot({
        code: newCode.trim(),
        area: newArea.trim(),
        ref_owner_name: newRefName.trim(),
      }),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: queryKey as unknown as unknown[] })
      setNewCode('')
      setNewArea('')
      setNewRefName('')
      setCreateMsg('创建成功')
    },
    onError: (e: Error) => setCreateMsg(e.message),
  })

  // Import spots
  const importMut = useMutation({
    mutationFn: () => {
      const lines = csvText
        .split('\n')
        .map(l => l.trim())
        .filter(Boolean)
      // Skip header row if it contains 'code'
      const start = lines.length > 0 && lines[0].toLowerCase().includes('code') ? 1 : 0
      const items = lines.slice(start).map(line => {
        const sep = line.includes('\t') ? '\t' : ','
        const [code, area = '', ref_owner_name = ''] = line.split(sep).map(s => s.trim())
        return { code, area, ref_owner_name }
      }).filter(item => item.code)
      return spots.adminImportSpots(items)
    },
    onSuccess: (result) => {
      qc.invalidateQueries({ queryKey: queryKey as unknown as unknown[] })
      const arr = Array.isArray(result) ? result : []
      setImportMsg(`导入完成，处理 ${arr.length} 条`)
      setCsvText('')
    },
    onError: (e: Error) => setImportMsg(e.message),
  })

  return (
    <div className="space-y-6">
      <h2 className="text-xl font-bold text-gray-800">车位管理</h2>

      {/* ── Filters ── */}
      <section className="bg-white border rounded-lg p-4 space-y-3">
        <h3 className="font-semibold text-gray-700">筛选</h3>
        <form onSubmit={handleSearch} className="flex flex-wrap gap-2">
          <input
            type="text"
            placeholder="车位编号/区域..."
            value={qInput}
            onChange={e => setQInput(e.target.value)}
            className="flex-1 border rounded px-3 py-1.5 text-sm min-w-32"
          />
          <select
            value={filters.ownership_status}
            onChange={e => setFilters(f => ({ ...f, ownership_status: e.target.value }))}
            className="border rounded px-3 py-1.5 text-sm"
          >
            <option value="">归属状态(全部)</option>
            <option value="unclaimed">未认领</option>
            <option value="pending">待审核</option>
            <option value="confirmed">已确认</option>
            <option value="frozen">冻结</option>
          </select>
          <button
            type="submit"
            className="px-4 py-1.5 bg-blue-600 text-white text-sm rounded hover:bg-blue-700"
          >
            搜索
          </button>
        </form>
      </section>

      {/* ── Create new spot ── */}
      <section className="bg-white border rounded-lg p-4 space-y-3">
        <h3 className="font-semibold text-gray-700">新建车位</h3>
        <div className="flex flex-wrap gap-2">
          <input
            type="text"
            placeholder="编号 *"
            value={newCode}
            onChange={e => setNewCode(e.target.value)}
            className="border rounded px-3 py-1.5 text-sm flex-1 min-w-24"
            required
          />
          <input
            type="text"
            placeholder="区域"
            value={newArea}
            onChange={e => setNewArea(e.target.value)}
            className="border rounded px-3 py-1.5 text-sm flex-1 min-w-24"
          />
          <input
            type="text"
            placeholder="参考业主姓名"
            value={newRefName}
            onChange={e => setNewRefName(e.target.value)}
            className="border rounded px-3 py-1.5 text-sm flex-1 min-w-24"
          />
          <button
            onClick={() => { setCreateMsg(''); createMut.mutate() }}
            disabled={!newCode.trim() || createMut.isPending}
            className="px-4 py-1.5 bg-green-600 text-white text-sm rounded hover:bg-green-700 disabled:opacity-50"
          >
            创建
          </button>
        </div>
        {createMsg && (
          <p className={`text-xs ${createMsg === '创建成功' ? 'text-green-600' : 'text-red-600'}`}>
            {createMsg}
          </p>
        )}
      </section>

      {/* ── Bulk import ── */}
      <section className="bg-white border rounded-lg p-4 space-y-3">
        <h3 className="font-semibold text-gray-700">批量导入</h3>
        <p className="text-xs text-gray-500">粘贴 CSV 或 TSV（列：code, area, ref_owner_name；首行含 "code" 则跳过）</p>
        <textarea
          rows={5}
          placeholder={'A101,北区,张三\nA102,北区,李四'}
          value={csvText}
          onChange={e => setCsvText(e.target.value)}
          className="w-full border rounded px-3 py-2 text-sm font-mono"
        />
        <button
          onClick={() => { setImportMsg(''); importMut.mutate() }}
          disabled={!csvText.trim() || importMut.isPending}
          className="px-4 py-1.5 bg-indigo-600 text-white text-sm rounded hover:bg-indigo-700 disabled:opacity-50"
        >
          {importMut.isPending ? '导入中...' : '批量导入'}
        </button>
        {importMsg && (
          <p className="text-xs text-blue-600">{importMsg}</p>
        )}
      </section>

      {/* ── Spot list ── */}
      <section className="space-y-3">
        <h3 className="font-semibold text-gray-700">
          车位列表{data ? ` (${displayed.length})` : ''}
        </h3>
        {isLoading && <p className="text-gray-500 text-sm">加载中...</p>}
        {isError && (
          <p className="text-red-500 text-sm">加载失败: {(error as Error).message}</p>
        )}
        {!isLoading && displayed.length === 0 && (
          <p className="text-gray-400 text-sm text-center py-8">暂无车位</p>
        )}
        {displayed.map(spot => (
          <SpotRow key={spot.id} spot={spot} queryKey={queryKey} />
        ))}
      </section>
    </div>
  )
}
