import { apiFetch } from './client'
import type { User } from './types'

export async function wechatLogin(code: string): Promise<{ token: string; user: User }> {
  return apiFetch('/api/auth/wechat/login', { method: 'POST', body: { code } })
}
export async function getMe(): Promise<User> { return apiFetch('/api/me') }
export async function updateMe(p: { nickname?: string; avatar_url?: string }): Promise<User> {
  return apiFetch('/api/me', { method: 'PATCH', body: p })
}
