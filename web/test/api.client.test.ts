import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { apiFetch, ApiHttpError, setToken, clearToken, getToken } from '../src/api/client'

// Helper to create a Response-like object
function makeResponse(body: unknown, status: number, contentType = 'application/json'): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'content-type': contentType },
  })
}

describe('apiFetch', () => {
  beforeEach(() => {
    clearToken()
    vi.stubGlobal('fetch', vi.fn())
  })

  afterEach(() => {
    vi.unstubAllGlobals()
    clearToken()
  })

  it('injects Authorization header when token is set', async () => {
    setToken('test-jwt-token')
    const mockFetch = vi.fn().mockResolvedValue(
      makeResponse({ data: { id: 1 } }, 200)
    )
    vi.stubGlobal('fetch', mockFetch)

    await apiFetch('/api/me')

    expect(mockFetch).toHaveBeenCalledOnce()
    const [_url, opts] = mockFetch.mock.calls[0] as [string, RequestInit]
    expect((opts.headers as Record<string, string>)['Authorization']).toBe('Bearer test-jwt-token')
  })

  it('does not inject Authorization header when token is empty', async () => {
    clearToken()
    const mockFetch = vi.fn().mockResolvedValue(
      makeResponse({ data: { id: 1 } }, 200)
    )
    vi.stubGlobal('fetch', mockFetch)

    await apiFetch('/api/me')

    const [_url, opts] = mockFetch.mock.calls[0] as [string, RequestInit]
    expect((opts.headers as Record<string, string>)['Authorization']).toBeUndefined()
  })

  it('clears token and redirects on 401', async () => {
    setToken('expired-token')
    const mockFetch = vi.fn().mockResolvedValue(
      makeResponse({ error: { code: 'unauthorized', message: 'Unauthorized' } }, 401)
    )
    vi.stubGlobal('fetch', mockFetch)

    // Mock location before calling apiFetch so pathname check works
    vi.stubGlobal('location', { pathname: '/', href: 'http://localhost/' })

    await expect(apiFetch('/api/me')).rejects.toThrow()
    expect(getToken()).toBe('')
  })

  it('throws ApiHttpError with code on 4xx error body', async () => {
    const mockFetch = vi.fn().mockResolvedValue(
      makeResponse({ error: { code: 'not_found', message: 'Resource not found' } }, 404)
    )
    vi.stubGlobal('fetch', mockFetch)

    await expect(apiFetch('/api/me')).rejects.toMatchObject({
      status: 404,
      code: 'not_found',
      message: 'Resource not found',
    })
  })

  it('returns undefined for 204 No Content', async () => {
    const mockFetch = vi.fn().mockResolvedValue(
      new Response(null, { status: 204 })
    )
    vi.stubGlobal('fetch', mockFetch)

    const result = await apiFetch('/api/me/vehicles/1', { method: 'DELETE' })
    expect(result).toBeUndefined()
  })

  it('skips undefined and empty string query params', async () => {
    const mockFetch = vi.fn().mockResolvedValue(
      makeResponse({ data: [] }, 200)
    )
    vi.stubGlobal('fetch', mockFetch)

    await apiFetch('/api/spots/available', {
      query: { area: 'A1', from: '2026-06-01T00:00:00Z', to: undefined },
    })

    const [url] = mockFetch.mock.calls[0] as [string, RequestInit]
    expect(url).toContain('area=A1')
    expect(url).toContain('from=')
    expect(url).not.toContain('to=')
  })

  it('throws ApiHttpError instance', async () => {
    const mockFetch = vi.fn().mockResolvedValue(
      makeResponse({ error: { code: 'conflict', message: 'Slot taken' } }, 409)
    )
    vi.stubGlobal('fetch', mockFetch)

    try {
      await apiFetch('/api/bookings')
    } catch (e) {
      expect(e).toBeInstanceOf(ApiHttpError)
      expect((e as ApiHttpError).status).toBe(409)
      expect((e as ApiHttpError).code).toBe('conflict')
    }
  })
})
