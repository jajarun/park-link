import { apiFetch } from './client'
import type { BookingWithPass, PassView } from './types'

export const createBooking = (body: { spot_id: number; vehicle_id: number; start: string; end: string }) =>
  apiFetch<BookingWithPass>('/api/bookings', { method: 'POST', body })

export const listMyBookings = (as: string, status?: string) =>
  apiFetch<BookingWithPass[]>('/api/me/bookings', { query: { as, status } })

export const getBooking = (id: number) =>
  apiFetch<BookingWithPass>(`/api/bookings/${id}`)

export const cancelBooking = (id: number, note: string) =>
  apiFetch<BookingWithPass>(`/api/bookings/${id}/cancel`, { method: 'POST', body: { note } })

export const approveBooking = (id: number) =>
  apiFetch<BookingWithPass>(`/api/bookings/${id}/approve`, { method: 'POST' })

export const rejectBooking = (id: number, note: string) =>
  apiFetch<BookingWithPass>(`/api/bookings/${id}/reject`, { method: 'POST', body: { note } })

export const adminSearchBookings = (status?: string, spot_id?: number) =>
  apiFetch<BookingWithPass[]>('/api/admin/bookings', { query: { status, spot_id } })

export const adminGetPass = (passCode: string) =>
  apiFetch<PassView>(`/api/admin/passes/${passCode}`)

export const adminEnter = (passCode: string) =>
  apiFetch<BookingWithPass>(`/api/admin/passes/${passCode}/enter`, { method: 'POST' })

export const adminExit = (passCode: string) =>
  apiFetch<BookingWithPass>(`/api/admin/passes/${passCode}/exit`, { method: 'POST' })
