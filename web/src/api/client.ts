import type { ApiResponse, ApiError } from './types'

const TOKEN_KEY = 'parklink_token'
export const getToken = () => localStorage.getItem(TOKEN_KEY) ?? ''
export const setToken = (t: string) => localStorage.setItem(TOKEN_KEY, t)
export const clearToken = () => localStorage.removeItem(TOKEN_KEY)

type Method = 'GET' | 'POST' | 'PATCH' | 'DELETE'
interface ReqOpts { method?: Method; query?: Record<string, string | number | undefined>; body?: unknown }

export async function apiFetch<T>(path: string, opts: ReqOpts = {}): Promise<T> {
  const origin = (typeof window !== 'undefined' && window.location.origin && window.location.origin !== 'null')
    ? window.location.origin
    : 'http://localhost'
  const url = new URL(path, origin)
  for (const [k, v] of Object.entries(opts.query ?? {})) {
    if (v !== undefined && v !== '') url.searchParams.set(k, String(v))
  }
  const headers: Record<string, string> = {}
  const t = getToken()
  if (t) headers['Authorization'] = `Bearer ${t}`
  if (opts.body !== undefined) headers['Content-Type'] = 'application/json'
  const res = await fetch(url.toString().replace(origin, ''), {
    method: opts.method ?? 'GET',
    headers,
    body: opts.body !== undefined ? JSON.stringify(opts.body) : undefined,
  })
  if (res.status === 204) return undefined as T
  const text = await res.text()
  const json = text ? JSON.parse(text) : {}
  if (!res.ok) {
    if (res.status === 401) {
      clearToken()
      // best-effort redirect; non-react-friendly fallback:
      if (!location.pathname.startsWith('/login') && !location.pathname.startsWith('/visitor')) {
        location.href = '/login'
      }
    }
    const err = json?.error as ApiError | undefined
    throw new ApiHttpError(res.status, err?.code ?? 'http_error', err?.message ?? res.statusText)
  }
  return (json as ApiResponse<T>).data
}

export class ApiHttpError extends Error {
  status: number; code: string
  constructor(status: number, code: string, message: string) { super(message); this.status = status; this.code = code }
}

// CSV blob (for billing export)
export async function apiFetchBlob(path: string, query?: Record<string, string>): Promise<Blob> {
  const origin = (typeof window !== 'undefined' && window.location.origin && window.location.origin !== 'null')
    ? window.location.origin
    : 'http://localhost'
  const url = new URL(path, origin)
  for (const [k, v] of Object.entries(query ?? {})) if (v) url.searchParams.set(k, v)
  const res = await fetch(url.toString().replace(origin, ''), {
    headers: { Authorization: `Bearer ${getToken()}` },
  })
  if (!res.ok) throw new ApiHttpError(res.status, 'http_error', res.statusText)
  return res.blob()
}
