import { apiFetch } from './client'
import type { MyCreditView } from './types'

export const getMyCredit = () =>
  apiFetch<MyCreditView>('/api/me/credit')

export const adminAdjust = (id: number, body: { delta: number; note: string }) =>
  apiFetch<void>(`/api/admin/users/${id}/credit`, { method: 'POST', body })
