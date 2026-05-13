import { describe, it, expect, vi, beforeEach } from 'vitest'
import { render, screen, waitFor } from '@testing-library/react'
import { MemoryRouter, Routes, Route, Outlet } from 'react-router-dom'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import type { User } from '../src/api/types'

// Mock the AuthContext so we can control what useAuth returns
vi.mock('../src/auth/AuthContext', () => {
  let mockUser: User | null = null
  return {
    AuthProvider: ({ children }: { children: React.ReactNode }) => <>{children}</>,
    useAuth: () => ({
      user: mockUser,
      loading: false,
      login: vi.fn(),
      logout: vi.fn(),
    }),
    __setMockUser: (u: User | null) => { mockUser = u },
  }
})

// Import AFTER mock is registered
import { RequireAdmin } from '../src/auth/ProtectedRoute'

// We access the internal setter through the module
const authMod = await import('../src/auth/AuthContext') as typeof import('../src/auth/AuthContext') & {
  __setMockUser: (u: User | null) => void
}

const nonAdminUser: User = {
  id: 1,
  nickname: 'alice',
  avatar_url: '',
  status: 'active',
  credit_score: 100,
  roles: ['owner'],
}

const adminUser: User = {
  id: 2,
  nickname: 'admin',
  avatar_url: '',
  status: 'active',
  credit_score: 100,
  roles: ['admin'],
}

function makeApp(userToSet: User | null) {
  authMod.__setMockUser(userToSet)
  const qc = new QueryClient({ defaultOptions: { queries: { retry: 0 } } })

  return function TestApp() {
    return (
      <MemoryRouter initialEntries={['/admin']}>
        <QueryClientProvider client={qc}>
          <Routes>
            {/* Home page — redirect target for non-admin */}
            <Route path="/" element={<div data-testid="home-page">Home</div>} />
            <Route path="/login" element={<div data-testid="login-page">Login</div>} />
            {/* Admin routes guarded by RequireAdmin */}
            <Route element={<RequireAdmin />}>
              <Route element={<Outlet />}>
                <Route
                  path="/admin"
                  element={<div data-testid="admin-dashboard">AdminDashboard</div>}
                />
              </Route>
            </Route>
          </Routes>
        </QueryClientProvider>
      </MemoryRouter>
    )
  }
}

describe('RequireAdmin guard', () => {
  beforeEach(() => {
    vi.clearAllMocks()
  })

  it('redirects non-admin user to / when visiting /admin', async () => {
    const App = makeApp(nonAdminUser)
    render(<App />)

    await waitFor(() => {
      expect(screen.getByTestId('home-page')).toBeInTheDocument()
    })
    expect(screen.queryByTestId('admin-dashboard')).not.toBeInTheDocument()
  })

  it('allows admin user to reach /admin', async () => {
    const App = makeApp(adminUser)
    render(<App />)

    await waitFor(() => {
      expect(screen.getByTestId('admin-dashboard')).toBeInTheDocument()
    })
    expect(screen.queryByTestId('home-page')).not.toBeInTheDocument()
  })
})
