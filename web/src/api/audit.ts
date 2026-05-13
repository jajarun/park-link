import { apiFetch } from './client'
import type { AuditLogView } from './types'

export const adminSearch = (params: Record<string, string | undefined>) =>
  apiFetch<AuditLogView[]>('/api/admin/audit-logs', { query: params })
