import { useState } from 'react'
import { useQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import { useNavigate } from 'react-router-dom'
import * as spotsApi from '../../api/spots'
import { localInputToRFC3339 } from '../../utils/time'
import { formatCents } from '../../utils/money'
import StatusBadge from '../../components/StatusBadge'
import type { RuleView } from '../../api/types'

function hhmmToMinutes(hhmm: string): number {
  const [h, m] = hhmm.split(':').map(Number)
  return h * 60 + m
}

function minutesToHHMM(minutes: number): string {
  const h = Math.floor(minutes / 60).toString().padStart(2, '0')
  const m = (minutes % 60).toString().padStart(2, '0')
  return `${h}:${m}`
}

const WEEKDAY_LABELS = ['周日', '周一', '周二', '周三', '周四', '周五', '周六']

interface AddRuleFormState {
  kind: 'weekly' | 'one_off'
  weekday: string
  start_time: string
  end_time: string
  start_at: string
  end_at: string
  deal_mode: 'auto' | 'approval'
  unit: 'hour' | 'day' | 'month'
  price_cents: string
  effective_from: string
  effective_to: string
}

const defaultForm = (): AddRuleFormState => ({
  kind: 'weekly',
  weekday: '1',
  start_time: '09:00',
  end_time: '18:00',
  start_at: '',
  end_at: '',
  deal_mode: 'auto',
  unit: 'hour',
  price_cents: '100',
  effective_from: '',
  effective_to: '',
})

function SpotCard({ spotId }: { spotId: number }) {
  const qc = useQueryClient()
  const navigate = useNavigate()
  const [expanded, setExpanded] = useState(false)
  const [form, setForm] = useState<AddRuleFormState>(defaultForm())
  const [formError, setFormError] = useState('')

  const { data: mySpots } = useQuery({
    queryKey: ['my-spots'],
    queryFn: spotsApi.listMySpots,
  })

  const spot = mySpots?.find(s => s.id === spotId)

  const { data: rules, isLoading: rulesLoading } = useQuery({
    queryKey: ['rules', spotId],
    queryFn: () => spotsApi.listRules(spotId),
    enabled: expanded,
  })

  const toggleMutation = useMutation({
    mutationFn: () =>
      spotsApi.setSpotStatus(spotId, spot?.status === 'active' ? 'disabled' : 'active'),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['my-spots'] }),
  })

  const deleteRuleMutation = useMutation({
    mutationFn: (ruleId: number) => spotsApi.deleteRule(spotId, ruleId),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['rules', spotId] }),
  })

  const addRuleMutation = useMutation({
    mutationFn: (body: unknown) => spotsApi.addRule(spotId, body),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['rules', spotId] })
      setForm(defaultForm())
      setFormError('')
    },
    onError: (err: Error) => setFormError(err.message),
  })

  function handleAddRule(e: React.FormEvent) {
    e.preventDefault()
    setFormError('')
    const body: Record<string, unknown> = {
      kind: form.kind,
      deal_mode: form.deal_mode,
      unit: form.unit,
      price_cents: Number(form.price_cents),
    }
    if (form.kind === 'weekly') {
      body.weekday = Number(form.weekday)
      body.start_minute = hhmmToMinutes(form.start_time)
      body.end_minute = hhmmToMinutes(form.end_time)
    } else {
      if (!form.start_at || !form.end_at) { setFormError('请填写开始和结束时间'); return }
      body.start_at = localInputToRFC3339(form.start_at)
      body.end_at = localInputToRFC3339(form.end_at)
    }
    if (form.effective_from) body.effective_from = form.effective_from
    if (form.effective_to) body.effective_to = form.effective_to
    addRuleMutation.mutate(body)
  }

  function renderRule(rule: RuleView) {
    return (
      <div key={rule.id} className="flex items-start justify-between p-2 bg-gray-50 rounded-lg text-sm">
        <div className="flex-1">
          <div className="font-medium text-gray-700">
            {rule.kind === 'weekly'
              ? `每${WEEKDAY_LABELS[rule.weekday]} ${minutesToHHMM(rule.start_minute)}~${minutesToHHMM(rule.end_minute)}`
              : `一次性`}
            <span className="ml-2 text-gray-500">
              {rule.deal_mode === 'auto' ? '自动' : '需审批'} · 按{rule.unit === 'hour' ? '时' : rule.unit === 'day' ? '天' : '月'}
            </span>
          </div>
          <div className="text-blue-600">{formatCents(rule.price_cents)}</div>
          {rule.effective_from && (
            <div className="text-xs text-gray-400">
              有效期 {rule.effective_from} ~ {rule.effective_to ?? ''}
            </div>
          )}
        </div>
        <button
          onClick={() => deleteRuleMutation.mutate(rule.id)}
          className="ml-2 text-red-500 hover:text-red-700 text-xs"
          disabled={deleteRuleMutation.isPending}
        >
          删除
        </button>
      </div>
    )
  }

  if (!spot) return null

  return (
    <div className="bg-white rounded-xl shadow p-4 space-y-3">
      <div className="flex items-start justify-between">
        <div>
          <div className="font-semibold text-gray-800">{spot.code}</div>
          <div className="text-sm text-gray-500">{spot.area}</div>
          <div className="mt-1">
            <StatusBadge status={spot.status} />
          </div>
        </div>
        <div className="flex flex-col gap-2 items-end">
          <button
            onClick={() => toggleMutation.mutate()}
            disabled={toggleMutation.isPending}
            className={`text-xs px-3 py-1 rounded-lg border transition-colors ${
              spot.status === 'active'
                ? 'border-gray-300 text-gray-600 hover:bg-gray-50'
                : 'border-blue-300 text-blue-600 hover:bg-blue-50'
            }`}
          >
            {spot.status === 'active' ? '停用' : '启用'}
          </button>
          <button
            onClick={() => navigate(`/owner/spots/${spotId}/visitor-links`)}
            className="text-xs px-3 py-1 rounded-lg border border-purple-300 text-purple-600 hover:bg-purple-50"
          >
            邀请访客
          </button>
        </div>
      </div>

      <button
        onClick={() => setExpanded(v => !v)}
        className="w-full text-left text-sm text-blue-600 hover:text-blue-800 py-1"
      >
        {expanded ? '▲ 收起规则' : '▼ 管理规则'}
      </button>

      {expanded && (
        <div className="space-y-3 border-t border-gray-100 pt-3">
          {rulesLoading && <div className="text-sm text-gray-500">加载规则…</div>}
          {rules && rules.length === 0 && <div className="text-sm text-gray-400">暂无规则</div>}
          {rules && rules.map(renderRule)}

          {/* Add rule form */}
          <form onSubmit={handleAddRule} className="bg-gray-50 rounded-lg p-3 space-y-2 border border-dashed border-gray-300">
            <div className="text-xs font-semibold text-gray-600 mb-1">添加规则</div>

            <div className="flex gap-2">
              <label className="text-xs text-gray-500 flex items-center gap-1">
                <span>类型</span>
                <select
                  value={form.kind}
                  onChange={e => setForm(f => ({ ...f, kind: e.target.value as 'weekly' | 'one_off' }))}
                  className="border border-gray-300 rounded px-1.5 py-1 text-xs focus:outline-none"
                >
                  <option value="weekly">每周</option>
                  <option value="one_off">一次性</option>
                </select>
              </label>
            </div>

            {form.kind === 'weekly' ? (
              <>
                <div className="flex gap-2 flex-wrap">
                  <label className="text-xs text-gray-500 flex items-center gap-1">
                    <span>星期</span>
                    <select
                      value={form.weekday}
                      onChange={e => setForm(f => ({ ...f, weekday: e.target.value }))}
                      className="border border-gray-300 rounded px-1.5 py-1 text-xs focus:outline-none"
                    >
                      {WEEKDAY_LABELS.map((l, i) => <option key={i} value={i}>{l}</option>)}
                    </select>
                  </label>
                  <label className="text-xs text-gray-500 flex items-center gap-1">
                    <span>开始</span>
                    <input
                      type="time"
                      value={form.start_time}
                      onChange={e => setForm(f => ({ ...f, start_time: e.target.value }))}
                      className="border border-gray-300 rounded px-1.5 py-1 text-xs focus:outline-none"
                    />
                  </label>
                  <label className="text-xs text-gray-500 flex items-center gap-1">
                    <span>结束</span>
                    <input
                      type="time"
                      value={form.end_time}
                      onChange={e => setForm(f => ({ ...f, end_time: e.target.value }))}
                      className="border border-gray-300 rounded px-1.5 py-1 text-xs focus:outline-none"
                    />
                  </label>
                </div>
              </>
            ) : (
              <>
                <label className="text-xs text-gray-500 flex items-center gap-1 flex-wrap">
                  <span>开始时间</span>
                  <input
                    type="datetime-local"
                    value={form.start_at}
                    onChange={e => setForm(f => ({ ...f, start_at: e.target.value }))}
                    className="border border-gray-300 rounded px-1.5 py-1 text-xs focus:outline-none"
                  />
                </label>
                <label className="text-xs text-gray-500 flex items-center gap-1 flex-wrap">
                  <span>结束时间</span>
                  <input
                    type="datetime-local"
                    value={form.end_at}
                    onChange={e => setForm(f => ({ ...f, end_at: e.target.value }))}
                    className="border border-gray-300 rounded px-1.5 py-1 text-xs focus:outline-none"
                  />
                </label>
              </>
            )}

            <div className="flex gap-2 flex-wrap">
              <label className="text-xs text-gray-500 flex items-center gap-1">
                <span>确认</span>
                <select
                  value={form.deal_mode}
                  onChange={e => setForm(f => ({ ...f, deal_mode: e.target.value as 'auto' | 'approval' }))}
                  className="border border-gray-300 rounded px-1.5 py-1 text-xs focus:outline-none"
                >
                  <option value="auto">自动</option>
                  <option value="approval">需审批</option>
                </select>
              </label>
              <label className="text-xs text-gray-500 flex items-center gap-1">
                <span>单位</span>
                <select
                  value={form.unit}
                  onChange={e => setForm(f => ({ ...f, unit: e.target.value as 'hour' | 'day' | 'month' }))}
                  className="border border-gray-300 rounded px-1.5 py-1 text-xs focus:outline-none"
                >
                  <option value="hour">小时</option>
                  <option value="day">天</option>
                  <option value="month">月</option>
                </select>
              </label>
              <label className="text-xs text-gray-500 flex items-center gap-1">
                <span>单价（分）</span>
                <input
                  type="number"
                  min={0}
                  value={form.price_cents}
                  onChange={e => setForm(f => ({ ...f, price_cents: e.target.value }))}
                  className="border border-gray-300 rounded px-1.5 py-1 text-xs w-20 focus:outline-none"
                />
              </label>
            </div>

            <div className="flex gap-2 flex-wrap">
              <label className="text-xs text-gray-500 flex items-center gap-1">
                <span>有效期起</span>
                <input
                  type="date"
                  value={form.effective_from}
                  onChange={e => setForm(f => ({ ...f, effective_from: e.target.value }))}
                  className="border border-gray-300 rounded px-1.5 py-1 text-xs focus:outline-none"
                />
              </label>
              <label className="text-xs text-gray-500 flex items-center gap-1">
                <span>有效期止</span>
                <input
                  type="date"
                  value={form.effective_to}
                  onChange={e => setForm(f => ({ ...f, effective_to: e.target.value }))}
                  className="border border-gray-300 rounded px-1.5 py-1 text-xs focus:outline-none"
                />
              </label>
            </div>

            {formError && (
              <div className="text-xs text-red-600">{formError}</div>
            )}

            <button
              type="submit"
              disabled={addRuleMutation.isPending}
              className="w-full bg-blue-600 text-white rounded py-1.5 text-xs font-medium hover:bg-blue-700 disabled:opacity-50"
            >
              {addRuleMutation.isPending ? '提交中…' : '添加规则'}
            </button>
          </form>
        </div>
      )}
    </div>
  )
}

export default function MySpotsPage() {
  const { data: mySpots, isLoading, error } = useQuery({
    queryKey: ['my-spots'],
    queryFn: spotsApi.listMySpots,
  })

  return (
    <div className="max-w-md mx-auto p-4 space-y-4">
      <h1 className="text-xl font-bold text-gray-800">我的车位</h1>

      {isLoading && <div className="text-center text-gray-500 py-8">加载中…</div>}

      {error && (
        <div className="bg-red-50 border border-red-200 text-red-700 rounded-lg px-4 py-3 text-sm">
          {(error as Error).message}
        </div>
      )}

      {mySpots && mySpots.length === 0 && (
        <div className="text-center text-gray-500 py-8">暂无认领的车位</div>
      )}

      {mySpots && mySpots.map(spot => (
        <SpotCard key={spot.id} spotId={spot.id} />
      ))}
    </div>
  )
}
