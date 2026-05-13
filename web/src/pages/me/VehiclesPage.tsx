import { useState } from 'react'
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import { listMyVehicles, addMyVehicle, deleteMyVehicle } from '../../api/users'
import { ApiHttpError } from '../../api/client'

export default function VehiclesPage() {
  const qc = useQueryClient()
  const [plateNo, setPlateNo] = useState('')
  const [note, setNote] = useState('')
  const [addError, setAddError] = useState<string>('')

  const { data: vehicles, isLoading, isError, error } = useQuery({
    queryKey: ['vehicles'],
    queryFn: listMyVehicles,
  })

  const deleteMutation = useMutation({
    mutationFn: (id: number) => deleteMyVehicle(id),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['vehicles'] }),
  })

  const addMutation = useMutation({
    mutationFn: () => addMyVehicle({ plate_no: plateNo, note }),
    onSuccess: () => {
      setPlateNo('')
      setNote('')
      setAddError('')
      qc.invalidateQueries({ queryKey: ['vehicles'] })
    },
    onError: (err: unknown) => {
      if (err instanceof ApiHttpError) {
        setAddError(err.message)
      } else {
        setAddError('添加失败')
      }
    },
  })

  if (isLoading) {
    return <div className="p-6 text-gray-500">加载中…</div>
  }
  if (isError) {
    const msg = error instanceof ApiHttpError ? error.message : '加载失败'
    return <div className="p-6 text-red-600">{msg}</div>
  }

  return (
    <div className="max-w-md mx-auto p-4 space-y-4">
      <h2 className="text-lg font-semibold text-gray-800">我的车辆</h2>

      {/* Vehicle list */}
      {vehicles && vehicles.length > 0 ? (
        <div className="bg-white rounded-xl shadow divide-y divide-gray-100">
          {vehicles.map(v => (
            <div key={v.id} className="flex items-center px-4 py-3 gap-3">
              <span className="text-base">🚗</span>
              <div className="flex-1">
                <div className="font-medium text-gray-800">{v.plate_no}</div>
                {v.note && <div className="text-xs text-gray-500">{v.note}</div>}
              </div>
              <button
                onClick={() => deleteMutation.mutate(v.id)}
                disabled={deleteMutation.isPending}
                className="text-xs text-red-500 hover:text-red-700 border border-red-200 rounded px-2 py-1 hover:bg-red-50 transition-colors"
              >
                删除
              </button>
            </div>
          ))}
        </div>
      ) : (
        <div className="text-center text-gray-400 py-8 bg-white rounded-xl shadow">
          暂无车辆，请添加
        </div>
      )}

      {/* Add vehicle form */}
      <div className="bg-white rounded-xl shadow p-4 space-y-3">
        <h3 className="text-sm font-medium text-gray-700">添加车辆</h3>
        <div>
          <input
            type="text"
            value={plateNo}
            onChange={e => setPlateNo(e.target.value)}
            placeholder="车牌号（必填）"
            className="w-full border rounded-lg px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-blue-300"
          />
        </div>
        <div>
          <input
            type="text"
            value={note}
            onChange={e => setNote(e.target.value)}
            placeholder="备注（可选）"
            className="w-full border rounded-lg px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-blue-300"
          />
        </div>
        {addError && <div className="text-red-600 text-sm">{addError}</div>}
        <button
          onClick={() => addMutation.mutate()}
          disabled={!plateNo || addMutation.isPending}
          className="w-full bg-blue-600 text-white rounded-lg py-2 text-sm font-medium hover:bg-blue-700 disabled:opacity-50 transition-colors"
        >
          {addMutation.isPending ? '添加中…' : '添加'}
        </button>
      </div>
    </div>
  )
}
