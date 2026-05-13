const colorMap: Record<string, string> = {
  // booking statuses
  pending_approval: 'bg-amber-100 text-amber-800',
  confirmed: 'bg-blue-100 text-blue-800',
  in_progress: 'bg-indigo-100 text-indigo-800',
  completed: 'bg-green-100 text-green-800',
  cancelled: 'bg-gray-100 text-gray-600',
  rejected: 'bg-red-100 text-red-700',
  overdue: 'bg-orange-100 text-orange-800',
  // pass statuses
  valid: 'bg-green-100 text-green-800',
  used: 'bg-gray-100 text-gray-600',
  expired: 'bg-gray-100 text-gray-500',
  revoked: 'bg-red-100 text-red-700',
  // claim statuses
  pending: 'bg-amber-100 text-amber-800',
  approved: 'bg-green-100 text-green-800',
  // visitor link statuses
  active: 'bg-green-100 text-green-800',
  disabled: 'bg-gray-100 text-gray-500',
  // spot statuses
  unclaimed: 'bg-gray-100 text-gray-500',
  confirmed_spot: 'bg-green-100 text-green-800',
  frozen: 'bg-red-100 text-red-700',
}

const labelMap: Record<string, string> = {
  pending_approval: '待审批',
  confirmed: '已确认',
  in_progress: '进行中',
  completed: '已完成',
  cancelled: '已取消',
  rejected: '已拒绝',
  overdue: '逾期',
  valid: '有效',
  used: '已使用',
  expired: '已过期',
  revoked: '已撤销',
  pending: '待审核',
  approved: '已通过',
  active: '启用',
  disabled: '已禁用',
  unclaimed: '未认领',
  frozen: '冻结',
}

export default function StatusBadge({ status }: { status: string }) {
  const color = colorMap[status] ?? 'bg-gray-100 text-gray-600'
  const label = labelMap[status] ?? status
  return (
    <span className={`inline-flex items-center text-xs font-medium px-2 py-0.5 rounded-full ${color}`}>
      {label}
    </span>
  )
}
