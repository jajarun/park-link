import { useNavigate } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import * as billing from '../../api/billing'
import * as spots from '../../api/spots'
import * as disputes from '../../api/disputes'
import * as bookings from '../../api/bookings'
import { currentPeriod } from '../../utils/period'
import { formatCents } from '../../utils/money'

export default function AdminDashboardPage() {
  const navigate = useNavigate()
  const period = currentPeriod()

  const billingQ = useQuery({
    queryKey: ['admin-billing-summary', period],
    queryFn: () => billing.adminSummary(period),
  })

  const claimsQ = useQuery({
    queryKey: ['admin-claims-pending'],
    queryFn: () => spots.adminListClaims('pending'),
  })

  const disputesQ = useQuery({
    queryKey: ['admin-disputes-open'],
    queryFn: () => disputes.adminList('open'),
  })

  const overdueQ = useQuery({
    queryKey: ['admin-bookings-overdue'],
    queryFn: () => bookings.adminSearchBookings('overdue', 0),
  })

  function stat(loading: boolean, error: boolean, value: string) {
    if (loading) return '—'
    if (error) return '?'
    return value
  }

  const cards = [
    {
      title: '本月账单',
      main: stat(billingQ.isLoading, billingQ.isError,
        `${billingQ.data?.total_records ?? 0} 笔`),
      sub: stat(billingQ.isLoading, billingQ.isError,
        `营收 ${formatCents(billingQ.data?.total_renter_payable_cents ?? 0)}`),
      onClick: () => navigate('/admin/billing'),
    },
    {
      title: '待审核车位',
      main: stat(claimsQ.isLoading, claimsQ.isError,
        String(claimsQ.data?.length ?? 0)),
      sub: '归属申请',
      onClick: () => navigate('/admin/claims'),
    },
    {
      title: '待处理纠纷',
      main: stat(disputesQ.isLoading, disputesQ.isError,
        String(disputesQ.data?.length ?? 0)),
      sub: '待处理',
      onClick: () => navigate('/admin/disputes'),
    },
    {
      title: '超时订单',
      main: stat(overdueQ.isLoading, overdueQ.isError,
        String(overdueQ.data?.length ?? 0)),
      sub: '逾期订单',
      onClick: () => navigate('/admin/bookings'),
    },
  ]

  return (
    <div className="space-y-4">
      <div>
        <h2 className="text-xl font-bold text-gray-800">看板</h2>
        <p className="text-sm text-gray-500">周期：{period}</p>
      </div>

      <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-4">
        {cards.map(card => (
          <button
            key={card.title}
            onClick={card.onClick}
            className="bg-white rounded-xl shadow p-5 text-left hover:shadow-md transition-shadow focus:outline-none focus:ring-2 focus:ring-gray-400 w-full"
          >
            <p className="text-xs font-medium text-gray-500 uppercase tracking-wider mb-2">
              {card.title}
            </p>
            <p className="text-3xl font-bold text-gray-800 mb-1">{card.main}</p>
            <p className="text-sm text-gray-500">{card.sub}</p>
          </button>
        ))}
      </div>
    </div>
  )
}
