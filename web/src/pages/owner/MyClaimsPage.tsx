import { useQuery } from '@tanstack/react-query'
import { Link } from 'react-router-dom'
import * as spotsApi from '../../api/spots'
import { formatDateTime } from '../../utils/time'
import StatusBadge from '../../components/StatusBadge'

export default function MyClaimsPage() {
  const { data, isLoading, error } = useQuery({
    queryKey: ['my-claims'],
    queryFn: spotsApi.listMyClaims,
  })

  return (
    <div className="max-w-md mx-auto p-4 space-y-4">
      <div className="flex items-center justify-between">
        <h1 className="text-xl font-bold text-gray-800">认领申请</h1>
        <Link
          to="/owner/claims/new"
          className="text-sm bg-blue-600 text-white px-3 py-1.5 rounded-lg hover:bg-blue-700 transition-colors"
        >
          + 新申请
        </Link>
      </div>

      {isLoading && <div className="text-center text-gray-500 py-8">加载中…</div>}

      {error && (
        <div className="bg-red-50 border border-red-200 text-red-700 rounded-lg px-4 py-3 text-sm">
          {(error as Error).message}
        </div>
      )}

      {data && data.length === 0 && (
        <div className="text-center text-gray-500 py-8">
          <p>暂无认领申请</p>
          <Link to="/owner/claims/new" className="text-blue-600 text-sm mt-2 inline-block">
            提交首个申请
          </Link>
        </div>
      )}

      {data && data.length > 0 && (
        <div className="space-y-3">
          {data.map(claim => (
            <div key={claim.id} className="bg-white rounded-xl shadow p-4">
              <div className="flex items-start justify-between mb-2">
                <div>
                  <div className="font-semibold text-gray-800">车位 #{claim.spot_id}</div>
                  <div className="text-xs text-gray-500 mt-0.5">{formatDateTime(claim.created_at)}</div>
                </div>
                <StatusBadge status={claim.status} />
              </div>
              {claim.proof && (
                <div className="text-sm text-gray-600 bg-gray-50 rounded-lg px-3 py-2 mt-2">
                  {claim.proof}
                </div>
              )}
              {claim.review_note && (
                <div className="text-sm mt-2">
                  <span className="text-gray-500">审核意见：</span>
                  <span className={claim.status === 'rejected' ? 'text-red-600' : 'text-gray-700'}>
                    {claim.review_note}
                  </span>
                </div>
              )}
            </div>
          ))}
        </div>
      )}
    </div>
  )
}
