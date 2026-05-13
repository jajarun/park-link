import { apiFetch } from './client'
import type { Vehicle, User } from './types'

export const listMyVehicles = () =>
  apiFetch<Vehicle[]>('/api/me/vehicles')

export const addMyVehicle = (body: { plate_no: string; note: string }) =>
  apiFetch<Vehicle>('/api/me/vehicles', { method: 'POST', body })

export const deleteMyVehicle = (id: number) =>
  apiFetch<void>(`/api/me/vehicles/${id}`, { method: 'DELETE' })

export const adminSearchUsers = (q: string) =>
  apiFetch<User[]>('/api/admin/users', { query: { q } })

export const adminGrantRole = (id: number, role: string) =>
  apiFetch<void>(`/api/admin/users/${id}/roles`, { method: 'POST', body: { role } })

export const adminRevokeRole = (id: number, role: string) =>
  apiFetch<void>(`/api/admin/users/${id}/roles/${role}`, { method: 'DELETE' })

export const adminSetStatus = (id: number, status: string) =>
  apiFetch<void>(`/api/admin/users/${id}/status`, { method: 'POST', body: { status } })
