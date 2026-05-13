import { apiFetch } from './client'
import type { VisitorLinkView, BookingWithPass, PassView } from './types'

export const createVisitorLink = (spotId: number, body: unknown) =>
  apiFetch<VisitorLinkView>(`/api/me/spots/${spotId}/visitor-links`, { method: 'POST', body })

export const listVisitorLinks = (spotId: number) =>
  apiFetch<VisitorLinkView[]>(`/api/me/spots/${spotId}/visitor-links`)

export const disableVisitorLink = (id: number) =>
  apiFetch<VisitorLinkView>(`/api/me/visitor-links/${id}/disable`, { method: 'POST' })

export const publicGetLink = (token: string) =>
  apiFetch<VisitorLinkView>(`/api/visitor/links/${token}`)

export const publicCreateBooking = (token: string, body: unknown) =>
  apiFetch<BookingWithPass>(`/api/visitor/links/${token}/bookings`, { method: 'POST', body })

export const publicGetPass = (passCode: string) =>
  apiFetch<PassView>(`/api/visitor/passes/${passCode}`)
