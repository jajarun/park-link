import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { render, screen, waitFor, act } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { AuthProvider, useAuth } from '../src/auth/AuthContext'
import { clearToken, getToken } from '../src/api/client'
import type { User } from '../src/api/types'

// Mock the auth API module
vi.mock('../src/api/auth', () => ({
  wechatLogin: vi.fn(),
  getMe: vi.fn(),
  updateMe: vi.fn(),
}))

import * as authApi from '../src/api/auth'

const mockUser: User = {
  id: 1,
  nickname: 'Alice',
  avatar_url: '',
  status: 'active',
  credit_score: 100,
  roles: ['user'],
}

// Probe component that reads auth state
function AuthProbe() {
  const { user, loading, login, logout } = useAuth()
  return (
    <div>
      <div data-testid="loading">{String(loading)}</div>
      <div data-testid="user">{user ? user.nickname : 'null'}</div>
      <button onClick={() => login('alice')}>Login</button>
      <button onClick={() => logout()}>Logout</button>
    </div>
  )
}

function renderWithAuth() {
  return render(
    <AuthProvider>
      <AuthProbe />
    </AuthProvider>
  )
}

describe('AuthContext', () => {
  beforeEach(() => {
    clearToken()
    vi.clearAllMocks()
  })

  afterEach(() => {
    clearToken()
  })

  it('starts with loading=false and user=null when no token', async () => {
    vi.mocked(authApi.getMe).mockResolvedValue(mockUser)

    renderWithAuth()

    await waitFor(() => {
      expect(screen.getByTestId('loading').textContent).toBe('false')
      expect(screen.getByTestId('user').textContent).toBe('null')
    })
  })

  it('calls getMe on mount when token exists and sets user', async () => {
    // Pre-set a token so loading starts true
    localStorage.setItem('parklink_token', 'existing-token')
    vi.mocked(authApi.getMe).mockResolvedValue(mockUser)

    renderWithAuth()

    await waitFor(() => {
      expect(screen.getByTestId('loading').textContent).toBe('false')
      expect(screen.getByTestId('user').textContent).toBe('Alice')
    })

    expect(authApi.getMe).toHaveBeenCalledOnce()
  })

  it('after login user is set and token is stored in localStorage', async () => {
    vi.mocked(authApi.wechatLogin).mockResolvedValue({ token: 'new-jwt', user: mockUser })
    vi.mocked(authApi.getMe).mockResolvedValue(mockUser)

    renderWithAuth()

    await waitFor(() => {
      expect(screen.getByTestId('loading').textContent).toBe('false')
    })

    await act(async () => {
      await userEvent.click(screen.getByText('Login'))
    })

    await waitFor(() => {
      expect(screen.getByTestId('user').textContent).toBe('Alice')
    })

    expect(getToken()).toBe('new-jwt')
    expect(authApi.wechatLogin).toHaveBeenCalledWith('alice')
  })

  it('after logout user=null and token is cleared', async () => {
    vi.mocked(authApi.wechatLogin).mockResolvedValue({ token: 'new-jwt', user: mockUser })
    vi.mocked(authApi.getMe).mockResolvedValue(mockUser)

    renderWithAuth()

    await waitFor(() => {
      expect(screen.getByTestId('loading').textContent).toBe('false')
    })

    // First login
    await act(async () => {
      await userEvent.click(screen.getByText('Login'))
    })

    await waitFor(() => {
      expect(screen.getByTestId('user').textContent).toBe('Alice')
    })

    // Then logout
    await act(async () => {
      await userEvent.click(screen.getByText('Logout'))
    })

    await waitFor(() => {
      expect(screen.getByTestId('user').textContent).toBe('null')
    })

    expect(getToken()).toBe('')
  })
})
