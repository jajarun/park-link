import { createContext, useCallback, useEffect, useState, useContext, type ReactNode } from 'react'
import { getMe, wechatLogin } from '../api/auth'
import { clearToken, getToken, setToken } from '../api/client'
import type { User } from '../api/types'

interface AuthState { user: User | null; loading: boolean; login: (code: string) => Promise<User>; logout: () => void; refresh: () => Promise<void> }
const AuthCtx = createContext<AuthState | null>(null)

export function AuthProvider({ children }: { children: ReactNode }) {
  const [user, setUser] = useState<User | null>(null)
  const [loading, setLoading] = useState<boolean>(!!getToken())

  useEffect(() => {
    if (!getToken()) { setLoading(false); return }
    getMe().then(setUser).catch(() => { clearToken() }).finally(() => setLoading(false))
  }, [])

  const login = useCallback(async (code: string) => {
    const { token, user } = await wechatLogin(code)
    setToken(token); setUser(user); return user
  }, [])
  const logout = useCallback(() => { clearToken(); setUser(null) }, [])
  const refresh = useCallback(async () => {
    if (!getToken()) return
    try { setUser(await getMe()) } catch { /* ignore */ }
  }, [])

  return <AuthCtx.Provider value={{ user, loading, login, logout, refresh }}>{children}</AuthCtx.Provider>
}
export function useAuth() {
  const v = useContext(AuthCtx); if (!v) throw new Error('useAuth must be used within AuthProvider'); return v
}
