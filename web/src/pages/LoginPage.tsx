import { useEffect, useState } from 'react'
import { useLocation, useNavigate } from 'react-router-dom'
import { useAuth } from '../auth/AuthContext'

export default function LoginPage() {
  const { login, user } = useAuth()
  const nav = useNavigate()
  const loc = useLocation()
  const [code, setCode] = useState('')
  const [err, setErr] = useState<string>('')

  useEffect(() => {
    if (user) { nav((loc.state as { from?: { pathname?: string } } | null)?.from?.pathname ?? '/', { replace: true }); return }
    const url = new URL(window.location.href)
    const urlCode = url.searchParams.get('code')
    if (urlCode) { login(urlCode).then(() => nav('/', { replace: true })).catch(e => setErr(String((e as Error)?.message))) }
  }, [user, login, nav, loc])

  const submit = async (e: React.FormEvent) => {
    e.preventDefault()
    setErr('')
    try { await login(code); nav('/', { replace: true }) } catch (e: unknown) { setErr((e as Error)?.message ?? '登录失败') }
  }
  return (
    <div className="min-h-screen flex flex-col items-center justify-center p-6 gap-4">
      <h1 className="text-2xl font-semibold">park-link 登录</h1>
      <p className="text-sm text-gray-500">开发环境：输入任意 code（"admin" 获得管理员账号）</p>
      <form onSubmit={submit} className="w-full max-w-xs flex flex-col gap-3">
        <input className="border rounded px-3 py-2" placeholder="code" value={code} onChange={e => setCode(e.target.value)} />
        <button className="bg-blue-600 text-white rounded py-2" type="submit" disabled={!code}>登录</button>
        {err && <div className="text-red-600 text-sm">{err}</div>}
      </form>
    </div>
  )
}
