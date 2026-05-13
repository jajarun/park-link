import { apiFetch, apiFetchBlob } from './client'
import type { BillingRecordView, BillingStatsView } from './types'

export const listMine = (as: string, period: string) =>
  apiFetch<BillingRecordView[]>('/api/me/billing', { query: { period, as } })

export const adminList = (period: string) =>
  apiFetch<BillingRecordView[]>('/api/admin/billing', { query: { period } })

export const adminSummary = (period: string) =>
  apiFetch<BillingStatsView>('/api/admin/billing/summary', { query: { period } })

export const adminExportCSV = (period: string) =>
  apiFetchBlob('/api/admin/billing/export', { period })
