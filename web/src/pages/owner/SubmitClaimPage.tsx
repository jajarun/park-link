import { useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { useMutation } from '@tanstack/react-query'
import * as spotsApi from '../../api/spots'

export default function SubmitClaimPage() {
  const navigate = useNavigate()
  const [spotCode, setSpotCode] = useState('')
  const [proof, setProof] = useState('')
  const [serverError, setServerError] = useState('')

  const mutation = useMutation({
    mutationFn: () => spotsApi.submitClaim({ spot_code: spotCode, proof }),
    onSuccess: () => navigate('/owner/claims'),
    onError: (err: Error) => setServerError(err.message),
  })

  function handleSubmit(e: React.FormEvent) {
    e.preventDefault()
    setServerError('')
    mutation.mutate()
  }

  return (
    <div className="max-w-md mx-auto p-4 space-y-4">
      <div className="flex items-center gap-3">
        <button onClick={() => navigate(-1)} className="text-gray-500 hover:text-gray-700">
          ← 返回
        </button>
        <h1 className="text-xl font-bold text-gray-800">申请认领车位</h1>
      </div>

      <div className="bg-blue-50 border border-blue-200 text-blue-700 rounded-lg px-4 py-3 text-sm">
        提交车位编号和产权证明，物业审核通过后您将成为该车位的业主。
      </div>

      <form onSubmit={handleSubmit} className="bg-white rounded-xl shadow p-4 space-y-4">
        <div>
          <label className="block text-sm font-medium text-gray-700 mb-1">车位编号 *</label>
          <input
            type="text"
            required
            value={spotCode}
            onChange={e => setSpotCode(e.target.value)}
            placeholder="如：A101、B-02"
            className="w-full border border-gray-300 rounded-lg px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-blue-400"
          />
        </div>
        <div>
          <label className="block text-sm font-medium text-gray-700 mb-1">证明材料</label>
          <textarea
            value={proof}
            onChange={e => setProof(e.target.value)}
            rows={5}
            placeholder="请描述产权凭证信息，如产权证号、合同编号等"
            className="w-full border border-gray-300 rounded-lg px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-blue-400 resize-none"
          />
        </div>

        {serverError && (
          <div className="bg-red-50 border border-red-200 text-red-700 rounded-lg px-4 py-3 text-sm">
            {serverError}
          </div>
        )}

        <button
          type="submit"
          disabled={!spotCode || mutation.isPending}
          className={`w-full rounded-lg py-3 text-sm font-semibold transition-colors ${
            spotCode && !mutation.isPending
              ? 'bg-blue-600 text-white hover:bg-blue-700'
              : 'bg-gray-200 text-gray-400 cursor-not-allowed'
          }`}
        >
          {mutation.isPending ? '提交中…' : '提交申请'}
        </button>
      </form>
    </div>
  )
}
