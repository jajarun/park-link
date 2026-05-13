import { apiFetch } from './client'
import type { NotificationView } from './types'

export const listMine = () =>
  apiFetch<NotificationView[]>('/api/me/notifications')
