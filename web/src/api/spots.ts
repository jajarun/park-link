import { apiFetch } from './client'
import type { ParkingSpotView, ClaimView, RuleView, AvailableSpotView, SpotDetailView } from './types'

export const listMySpots = () =>
  apiFetch<ParkingSpotView[]>('/api/me/spots')

export const listMyClaims = () =>
  apiFetch<ClaimView[]>('/api/me/claims')

export const submitClaim = (body: { spot_code: string; proof: string }) =>
  apiFetch<ClaimView>('/api/me/claims', { method: 'POST', body })

export const listRules = (spotId: number) =>
  apiFetch<RuleView[]>(`/api/me/spots/${spotId}/availability`)

export const addRule = (spotId: number, body: unknown) =>
  apiFetch<RuleView>(`/api/me/spots/${spotId}/availability`, { method: 'POST', body })

export const deleteRule = (spotId: number, ruleId: number) =>
  apiFetch<void>(`/api/me/spots/${spotId}/availability/${ruleId}`, { method: 'DELETE' })

export const setSpotStatus = (spotId: number, status: string) =>
  apiFetch<ParkingSpotView>(`/api/me/spots/${spotId}`, { method: 'PATCH', body: { status } })

export const listAvailable = (area: string, from: string, to: string) =>
  apiFetch<AvailableSpotView[]>('/api/spots/available', { query: { area, from, to } })

export const getSpotDetail = (id: number) =>
  apiFetch<SpotDetailView>(`/api/spots/${id}`)

export const adminSearchSpots = (q: string) =>
  apiFetch<ParkingSpotView[]>('/api/admin/spots', { query: { q } })

export const adminCreateSpot = (body: unknown) =>
  apiFetch<ParkingSpotView>('/api/admin/spots', { method: 'POST', body })

export const adminImportSpots = (items: unknown[]) =>
  apiFetch<ParkingSpotView[]>('/api/admin/spots/import', { method: 'POST', body: { items } })

export const adminUpdateSpot = (id: number, body: unknown) =>
  apiFetch<ParkingSpotView>(`/api/admin/spots/${id}`, { method: 'PATCH', body })

export const adminDeleteSpot = (id: number) =>
  apiFetch<void>(`/api/admin/spots/${id}`, { method: 'DELETE' })

export const adminListClaims = (status?: string) =>
  apiFetch<ClaimView[]>('/api/admin/claims', { query: { status } })

export const adminApproveClaim = (id: number) =>
  apiFetch<ClaimView>(`/api/admin/claims/${id}/approve`, { method: 'POST' })

export const adminRejectClaim = (id: number, note: string) =>
  apiFetch<ClaimView>(`/api/admin/claims/${id}/reject`, { method: 'POST', body: { note } })
