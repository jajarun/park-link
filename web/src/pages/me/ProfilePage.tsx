import { useState } from 'react'
import { useMutation } from '@tanstack/react-query'
import { updateMe } from '../../api/auth'
import { useAuth } from '../../auth/AuthContext'
import { ApiHttpError } from '../../api/client'

export default function ProfilePage() {
  const { user, refresh } = useAuth()
  const [nickname, setNickname] = useState(user?.nickname ?? '')
  const [avatarUrl, setAvatarUrl] = useState(user?.avatar_url ?? '')
  const [successMsg, setSuccessMsg] = useState('')
  const [errorMsg, setErrorMsg] = useState('')

  const mutation = useMutation({
    mutationFn: () => updateMe({ nickname, avatar_url: avatarUrl }),
    onSuccess: () => {
      setSuccessMsg('保存成功')
      setErrorMsg('')
      refresh()
      // Clear success message after 3s
      setTimeout(() => setSuccessMsg(''), 3000)
    },
    onError: (err: unknown) => {
      setSuccessMsg('')
      if (err instanceof ApiHttpError) {
        setErrorMsg(err.message)
      } else {
        setErrorMsg('保存失败')
      }
    },
  })

  return (
    <div className="max-w-md mx-auto p-4 space-y-4">
      <h2 className="text-lg font-semibold text-gray-800">个人资料</h2>

      <div className="bg-white rounded-xl shadow p-4 space-y-4">
        <div className="space-y-1">
          <label className="text-sm font-medium text-gray-700">昵称</label>
          <input
            type="text"
            value={nickname}
            onChange={e => setNickname(e.target.value)}
            placeholder="请输入昵称"
            className="w-full border rounded-lg px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-blue-300"
          />
        </div>

        <div className="space-y-1">
          <label className="text-sm font-medium text-gray-700">头像 URL</label>
          <input
            type="text"
            value={avatarUrl}
            onChange={e => setAvatarUrl(e.target.value)}
            placeholder="https://..."
            className="w-full border rounded-lg px-3 py-2 text-sm focus:outline-none focus:ring-2 focus:ring-blue-300"
          />
          {avatarUrl && (
            <img
              src={avatarUrl}
              alt="avatar preview"
              className="mt-2 w-16 h-16 rounded-full object-cover bg-gray-100"
            />
          )}
        </div>

        {successMsg && (
          <div className="text-green-600 text-sm bg-green-50 border border-green-200 rounded-lg px-3 py-2">
            {successMsg}
          </div>
        )}
        {errorMsg && (
          <div className="text-red-600 text-sm bg-red-50 border border-red-200 rounded-lg px-3 py-2">
            {errorMsg}
          </div>
        )}

        <button
          onClick={() => mutation.mutate()}
          disabled={mutation.isPending}
          className="w-full bg-blue-600 text-white rounded-lg py-2 text-sm font-medium hover:bg-blue-700 disabled:opacity-50 transition-colors"
        >
          {mutation.isPending ? '保存中…' : '保存'}
        </button>
      </div>
    </div>
  )
}
