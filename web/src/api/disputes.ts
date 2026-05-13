import { apiFetch } from './client'
import type { DisputeView } from './types'

export const createDispute = (bookingId: number, description: string) =>
  apiFetch<DisputeView>(`/api/bookings/${bookingId}/disputes`, { method: 'POST', body: { description } })

export const listMine = () =>
  apiFetch<DisputeView[]>('/api/me/disputes')

export const adminList = (status?: string) =>
  apiFetch<DisputeView[]>('/api/admin/disputes', { query: { status } })

export const adminProcess = (id: number) =>
  apiFetch<DisputeView>(`/api/admin/disputes/${id}/process`, { method: 'POST' })

export const adminResolve = (id: number, resolution: string) =>
  apiFetch<DisputeView>(`/api/admin/disputes/${id}/resolve`, { method: 'POST', body: { resolution } })
