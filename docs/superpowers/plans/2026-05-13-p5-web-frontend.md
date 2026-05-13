# P5 — 响应式 Web 前端 + 物业管理后台 实现计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 在 P1–P4 后端基础上交付一个响应式 Web 前端（业主 / 租客 / 访客的 H5，物业管理后台 `/admin`），覆盖所有已实现 API：微信网页授权登录、车辆与个人资料、车位归属声明、空闲规则、下单（auto/approval）、租客取消、业主审批、保安进/出场、访客链接、通知与信用分、物业看板与账单导出、纠纷与审计。

**Architecture:** 单页应用（SPA）放在仓库新目录 `web/`，独立的 npm/Vite 项目；不修改 Go 后端的部署。React + Vite + TypeScript + Tailwind；`react-router-dom` 做路由；`@tanstack/react-query` 做请求缓存与失效；用统一的 `apiClient`（fetch 封装，自动加 `Authorization: Bearer <jwt>`，处理 401 → 跳登录）。Tailwind 设计移动优先：底部 Tab 导航（Home / Find / My / Me）+ 顶部 AppBar；`/admin` 是同一个 SPA 内的独立区域，受 `RequireRole("admin")` 路由 guard 保护，自带顶部+侧栏布局。访客页 `/visitor/:token` 完全独立、不需要登录。

**Tech Stack:**
- Vite 6, React 19, TypeScript 5
- Tailwind CSS 4
- `react-router-dom` 7（路由）
- `@tanstack/react-query` 5（数据获取/缓存）
- 测试：Vitest + `@testing-library/react` + `@testing-library/user-event`
- 不引入大型 UI 库；用 Tailwind utility 自己拼组件。日期/时间输入用原生 `<input type="datetime-local">`，转换辅助函数 RFC3339 ↔ local。

**前置（后端已经合入 main）：** 所有 P1–P4 API。WeChat 网页授权（开发用 stub：`POST /api/auth/wechat/login { code }` 返回 token，stub openid = `stub-openid-<code>`，code=`admin` → admin 用户）。后端默认监听 `:8080`。开发时前端 `vite.config.ts` 把 `/api` 代理到 `http://localhost:8080`。

**约定：**
- 所有时间在 API 上是 RFC3339（UTC）；UI 显示用本地时区；提交前把 `datetime-local` 当作本地时间转 RFC3339 UTC。
- 金额一律 `int64` 分；UI 显示用 `(cents/100).toFixed(2) + " 元"`。
- 测试用例覆盖关键逻辑与一条端到端 happy-path 渲染（无需真后端，所有数据走 `apiClient` 的 mock）。

---

## 目录结构（新增 `web/` 项目）

```
web/
  package.json
  tsconfig.json
  tsconfig.node.json
  vite.config.ts
  postcss.config.js
  tailwind.config.ts
  index.html
  README.md
  src/
    main.tsx                          ReactDOM + QueryClientProvider + Router
    App.tsx                           顶层路由 + AuthProvider
    api/
      client.ts                       fetch 封装、JWT 注入、401 处理
      types.ts                        所有 API DTO 类型（按后端 view 结构）
      auth.ts                         wechatLogin / me
      users.ts                        vehicles + admin users
      spots.ts                        my-spots / claims / rules / available / detail / admin
      bookings.ts                     bookings / passes / disputes
      visitor.ts                      visitor-links (owner side) + visitor public
      billing.ts                      billing endpoints
      credit.ts                       credit endpoints
      notifications.ts                notifications endpoint
      audit.ts                        audit logs
    auth/
      AuthContext.tsx                 user + token state + login/logout
      ProtectedRoute.tsx              RequireAuth / RequireAdmin
    layout/
      AppShell.tsx                    主用户区域：top bar + bottom nav + outlet
      AdminShell.tsx                  /admin 区域：top bar + side nav + outlet
    pages/
      LoginPage.tsx                   WeChat 授权 redirect 入口 + dev stub 登录
      home/HomePage.tsx
      find/FindSpotsPage.tsx          可租车位查询（区域 + 时间窗口）
      find/SpotDetailPage.tsx         车位详情 + 下单
      bookings/MyBookingsPage.tsx     我的订单列表（含 as=owner 切换）
      bookings/BookingDetailPage.tsx  详情 + 凭证 + 取消 / 审批 / 拒绝
      me/MePage.tsx                   入口（资料/车辆/通知/信用 4 个二级页）
      me/VehiclesPage.tsx
      me/NotificationsPage.tsx
      me/CreditPage.tsx
      me/ProfilePage.tsx
      owner/MySpotsPage.tsx           我的车位 + 加规则
      owner/SubmitClaimPage.tsx
      owner/MyClaimsPage.tsx
      owner/VisitorLinksPage.tsx
      visitor/VisitorPublicPage.tsx   /visitor/:token（公开）
      visitor/VisitorPassPage.tsx     展示凭证
      admin/AdminDashboardPage.tsx
      admin/AdminUsersPage.tsx
      admin/AdminSpotsPage.tsx
      admin/AdminClaimsPage.tsx
      admin/AdminBookingsPage.tsx
      admin/AdminPassScannerPage.tsx  扫码框（输入 pass code → 进/出场）
      admin/AdminBillingPage.tsx
      admin/AdminDisputesPage.tsx
      admin/AdminAuditPage.tsx
    components/
      Button.tsx, Input.tsx, Select.tsx, Card.tsx, EmptyState.tsx,
      Toast.tsx (provider + hook), Spinner.tsx, AmountText.tsx, DateTimeText.tsx,
      StatusBadge.tsx, NavLinkPill.tsx, FormField.tsx
    hooks/
      useAuth.ts
      useToast.ts
    utils/
      time.ts                         RFC3339 <-> local datetime-local 转换
      money.ts                        cents 格式化
      period.ts                       YYYY-MM 工具
    styles.css                        Tailwind 入口（@tailwind base/components/utilities）
  test/
    setup.ts
    api.client.test.ts
    auth.context.test.tsx
    booking.form.test.tsx
    visitor.flow.test.tsx
    admin.guard.test.tsx
```

> 全部新代码进 `web/`；后端目录不动。

---

## 全局约定

### API 客户端（`src/api/client.ts`）

```ts
import type { ApiResponse, ApiError } from './types'

const TOKEN_KEY = 'parklink_token'
export const getToken = () => localStorage.getItem(TOKEN_KEY) ?? ''
export const setToken = (t: string) => localStorage.setItem(TOKEN_KEY, t)
export const clearToken = () => localStorage.removeItem(TOKEN_KEY)

type Method = 'GET' | 'POST' | 'PATCH' | 'DELETE'
interface ReqOpts { method?: Method; query?: Record<string, string | number | undefined>; body?: unknown }

export async function apiFetch<T>(path: string, opts: ReqOpts = {}): Promise<T> {
  const url = new URL(path, window.location.origin)
  for (const [k, v] of Object.entries(opts.query ?? {})) {
    if (v !== undefined && v !== '') url.searchParams.set(k, String(v))
  }
  const headers: Record<string, string> = {}
  const t = getToken()
  if (t) headers['Authorization'] = `Bearer ${t}`
  if (opts.body !== undefined) headers['Content-Type'] = 'application/json'
  const res = await fetch(url.toString().replace(window.location.origin, ''), {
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
  const url = new URL(path, window.location.origin)
  for (const [k, v] of Object.entries(query ?? {})) if (v) url.searchParams.set(k, v)
  const res = await fetch(url.toString().replace(window.location.origin, ''), {
    headers: { Authorization: `Bearer ${getToken()}` },
  })
  if (!res.ok) throw new ApiHttpError(res.status, 'http_error', res.statusText)
  return res.blob()
}
```

### 类型（`src/api/types.ts`）

```ts
export interface ApiResponse<T> { data: T }
export interface ApiError { code: string; message: string }

export interface User { id: number; nickname: string; avatar_url: string; status: 'active'|'frozen'; credit_score: number; roles: string[] }
export interface Vehicle { id: number; plate_no: string; note: string }
export interface ParkingSpotView { id: number; code: string; area: string; ref_owner_name: string; owner_user_id: number; ownership_status: 'unclaimed'|'pending'|'confirmed'|'frozen'; status: 'active'|'disabled' }
export interface ClaimView { id: number; spot_id: number; user_id: number; proof: string; status: 'pending'|'approved'|'rejected'; reviewer_user_id: number; review_note: string; reviewed_at: string|null; created_at: string }
export interface RuleView {
  id: number; spot_id: number; kind: 'weekly'|'one_off'; weekday: number; start_minute: number; end_minute: number;
  start_at: string|null; end_at: string|null;
  deal_mode: 'auto'|'approval'; unit: 'hour'|'day'|'month'; price_cents: number;
  effective_from: string|null; effective_to: string|null; status: 'active'|'disabled'
}
export interface AvailableSpotView { spot: ParkingSpotView; owner_nickname: string; matched_rules: RuleView[] }
export interface SpotDetailView { spot: ParkingSpotView; owner_nickname: string; active_rules: RuleView[] }

export type BookingStatus = 'pending_approval'|'confirmed'|'in_progress'|'completed'|'cancelled'|'rejected'|'overdue'
export interface BookingView { id: number; spot_id: number; renter_user_id: number; vehicle_id: number; visitor_name: string; visitor_phone: string; visitor_plate: string; source: 'renter'|'visitor_link'; start_at: string; end_at: string; status: BookingStatus; unit: string; unit_price_cents: number; duration_minutes: number; amount_cents: number; overdue_rate_cents: number; deal_mode: string; entered_at: string|null; exited_at: string|null; cancel_note: string; created_at: string }
export interface PassView { id: number; booking_id: number; spot_code: string; plate_no: string; valid_from: string; valid_to: string; pass_code: string; status: 'valid'|'used'|'expired'|'revoked' }
export interface BookingWithPass { booking: BookingView; pass: PassView | null }

export interface VisitorLinkView { id: number; token: string; spot_id: number; max_uses: number; used_count: number; expires_at: string; status: 'active'|'disabled' }

export interface NotificationView { id: number; template: string; content: string; status: 'sent'|'failed'; created_at: string }

export interface CreditEventView { id: number; type: string; delta: number; booking_id: number; note: string; created_at: string }
export interface MyCreditView { score: number; events: CreditEventView[] }

export interface BillingRecordView { id: number; booking_id: number; renter_user_id: number; owner_user_id: number; amount_cents: number; period: string; created_at: string }
export interface BillingStatsView { period: string; total_records: number; total_renter_payable_cents: number; total_owner_receivable_cents: number }

export interface DisputeView { id: number; initiator_user_id: number; booking_id: number; handler_user_id: number; description: string; status: 'open'|'processing'|'resolved'; resolution: string; created_at: string; resolved_at: string|null }

export interface AuditLogView { id: number; actor_user_id: number; target_id: number; action: string; target_type: string; detail: string; created_at: string }
```

### 时间辅助（`src/utils/time.ts`）

```ts
// HTML datetime-local 输出/输入格式："YYYY-MM-DDTHH:mm"，无时区，按本地时间。
export function localInputToRFC3339(local: string): string {
  // local: "2026-06-01T09:00"
  return new Date(local).toISOString() // returns RFC3339 UTC with milliseconds
}
export function rfc3339ToLocalInput(s: string): string {
  const d = new Date(s)
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${pad(d.getMonth()+1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`
}
export function formatDateTime(s: string | null): string {
  if (!s) return '—'
  const d = new Date(s)
  const pad = (n: number) => String(n).padStart(2, '0')
  return `${d.getFullYear()}-${pad(d.getMonth()+1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())}`
}
```

### 路由层级（在 `App.tsx`）

```
/login                        LoginPage
/visitor/:token               VisitorPublicPage      (公开)
/visitor/passes/:passCode     VisitorPassPage        (公开)

(AppShell — 需登录)
/                             HomePage
/find                         FindSpotsPage
/spots/:id                    SpotDetailPage
/bookings                     MyBookingsPage
/bookings/:id                 BookingDetailPage
/me                           MePage
/me/vehicles                  VehiclesPage
/me/profile                   ProfilePage
/me/notifications             NotificationsPage
/me/credit                    CreditPage
/owner/spots                  MySpotsPage
/owner/claims/new             SubmitClaimPage
/owner/claims                 MyClaimsPage
/owner/spots/:id/visitor-links VisitorLinksPage

(AdminShell — 需登录 + admin 角色)
/admin                        AdminDashboardPage
/admin/users                  AdminUsersPage
/admin/spots                  AdminSpotsPage
/admin/claims                 AdminClaimsPage
/admin/bookings               AdminBookingsPage
/admin/passes                 AdminPassScannerPage
/admin/billing                AdminBillingPage
/admin/disputes               AdminDisputesPage
/admin/audit                  AdminAuditPage
```

---

## Task 1: 项目脚手架 + 工具链

**Files:** `web/package.json`, `web/tsconfig*.json`, `web/vite.config.ts`, `web/postcss.config.js`, `web/tailwind.config.ts`, `web/index.html`, `web/src/main.tsx`, `web/src/App.tsx`, `web/src/styles.css`, `web/test/setup.ts`, `web/README.md`.

- [ ] **Step 1: 初始化 npm 项目**

```bash
cd /Users/majh/Cursor/park-link
mkdir -p web
cd web
cat > package.json <<'EOF'
{
  "name": "park-link-web",
  "private": true,
  "type": "module",
  "scripts": {
    "dev": "vite",
    "build": "tsc -b && vite build",
    "preview": "vite preview",
    "test": "vitest run",
    "test:watch": "vitest"
  }
}
EOF
npm install --save react@latest react-dom@latest react-router-dom@latest @tanstack/react-query@latest
npm install --save-dev typescript@latest vite@latest @vitejs/plugin-react@latest @types/react@latest @types/react-dom@latest \
  tailwindcss@latest postcss@latest autoprefixer@latest \
  vitest@latest jsdom@latest @testing-library/react@latest @testing-library/user-event@latest @testing-library/jest-dom@latest
```

- [ ] **Step 2: tsconfig**

`web/tsconfig.json`:
```json
{
  "compilerOptions": {
    "target": "ES2022", "useDefineForClassFields": true, "lib": ["ES2022", "DOM", "DOM.Iterable"],
    "module": "ESNext", "skipLibCheck": true,
    "moduleResolution": "bundler", "allowImportingTsExtensions": true, "resolveJsonModule": true,
    "isolatedModules": true, "noEmit": true, "jsx": "react-jsx",
    "strict": true, "noUnusedLocals": true, "noUnusedParameters": true, "noFallthroughCasesInSwitch": true,
    "types": ["vitest/globals", "@testing-library/jest-dom"]
  },
  "include": ["src", "test"],
  "references": [{ "path": "./tsconfig.node.json" }]
}
```
`web/tsconfig.node.json`:
```json
{ "compilerOptions": { "composite": true, "skipLibCheck": true, "module": "ESNext", "moduleResolution": "bundler", "strict": true }, "include": ["vite.config.ts"] }
```

- [ ] **Step 3: Vite + Tailwind 配置**

`web/vite.config.ts`:
```ts
import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'

export default defineConfig({
  plugins: [react()],
  server: {
    port: 5173,
    proxy: {
      '/api': { target: 'http://localhost:8080', changeOrigin: false },
    },
  },
  test: {
    environment: 'jsdom',
    globals: true,
    setupFiles: ['./test/setup.ts'],
    css: false,
  },
})
```
`web/postcss.config.js`:
```js
export default { plugins: { tailwindcss: {}, autoprefixer: {} } }
```
`web/tailwind.config.ts`:
```ts
import type { Config } from 'tailwindcss'
export default {
  content: ['./index.html', './src/**/*.{ts,tsx}'],
  theme: { extend: {} },
  plugins: [],
} satisfies Config
```
`web/index.html`:
```html
<!doctype html>
<html lang="zh-CN">
  <head>
    <meta charset="UTF-8" />
    <meta name="viewport" content="width=device-width, initial-scale=1.0, viewport-fit=cover" />
    <title>park-link</title>
  </head>
  <body class="bg-gray-50 text-gray-900">
    <div id="root"></div>
    <script type="module" src="/src/main.tsx"></script>
  </body>
</html>
```
`web/src/styles.css`:
```css
@tailwind base;
@tailwind components;
@tailwind utilities;
```

- [ ] **Step 4: 最小可运行壳**

`web/src/main.tsx`:
```tsx
import React from 'react'
import ReactDOM from 'react-dom/client'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { BrowserRouter } from 'react-router-dom'
import App from './App'
import './styles.css'

const qc = new QueryClient({ defaultOptions: { queries: { staleTime: 30_000, retry: 0 } } })

ReactDOM.createRoot(document.getElementById('root')!).render(
  <React.StrictMode>
    <QueryClientProvider client={qc}>
      <BrowserRouter>
        <App />
      </BrowserRouter>
    </QueryClientProvider>
  </React.StrictMode>,
)
```
`web/src/App.tsx`:
```tsx
import { Routes, Route } from 'react-router-dom'

export default function App() {
  return (
    <Routes>
      <Route path="/" element={<div className="p-6 text-xl">park-link web 占位（Task 1）</div>} />
    </Routes>
  )
}
```

- [ ] **Step 5: 测试基线**

`web/test/setup.ts`:
```ts
import '@testing-library/jest-dom/vitest'
```

- [ ] **Step 6: README**

`web/README.md`:
```markdown
# park-link web

## 开发
1. 启动后端：在仓库根 `make db-up && make run`（默认 :8080）。
2. `cd web && npm install`.
3. `npm run dev`，打开 http://localhost:5173。

`/api/*` 自动代理到后端。开发用 WeChat stub：登录页输入 code，stub openid = `stub-openid-<code>`，`admin` 即获得 admin 角色。

## 构建与部署
`npm run build` 产物在 `web/dist`，用 Nginx 托管。前端站点把 `/api/*` 反代到后端进程。SPA 路由 fallback 到 `index.html`。

## 测试
`npm run test`（Vitest）。
```

- [ ] **Step 7: 验证并提交**

```bash
cd web
npm run build     # tsc + vite build 成功
npm run test      # 无测试时 vitest 应通过 0 个
```
回仓库根：
```bash
git add web/package.json web/package-lock.json web/tsconfig.json web/tsconfig.node.json web/vite.config.ts web/postcss.config.js web/tailwind.config.ts web/index.html web/src web/test web/README.md
echo 'web/node_modules/' >> .gitignore
echo 'web/dist/' >> .gitignore
git add .gitignore
git commit -m "feat(web): scaffold Vite + React + TS + Tailwind + Vitest"
```

---

## Task 2: API 客户端 + Auth Context + 登录页（TDD：客户端）

**Files:** `web/src/api/{client.ts,types.ts,auth.ts,users.ts,spots.ts,bookings.ts,visitor.ts,billing.ts,credit.ts,notifications.ts,audit.ts}`, `web/src/auth/{AuthContext.tsx,ProtectedRoute.tsx}`, `web/src/pages/LoginPage.tsx`, `web/src/utils/time.ts`, `web/src/utils/money.ts`, `web/test/api.client.test.ts`, `web/test/auth.context.test.tsx`.

- [ ] **Step 1: 写 `types.ts`、`utils/time.ts`、`utils/money.ts`** — 内容见上面"全局约定"。

- [ ] **Step 2: 写 `client.ts`** — 见上面"全局约定"代码块。

- [ ] **Step 3: API 模块（薄包装）**

`auth.ts`:
```ts
import { apiFetch } from './client'
import type { User } from './types'

export async function wechatLogin(code: string): Promise<{ token: string; user: User }> {
  return apiFetch('/api/auth/wechat/login', { method: 'POST', body: { code } })
}
export async function getMe(): Promise<User> { return apiFetch('/api/me') }
export async function updateMe(p: { nickname?: string; avatar_url?: string }): Promise<User> {
  return apiFetch('/api/me', { method: 'PATCH', body: p })
}
```
`users.ts`、`spots.ts`、`bookings.ts`、`visitor.ts`、`billing.ts`、`credit.ts`、`notifications.ts`、`audit.ts` 按下面汇总表逐一封装（每个函数：1–3 行调用 `apiFetch` 拼路径与 method/body/query；返回类型为前面 `types.ts` 中的对应 View 或 view 数组）：

| 模块 | 函数 | 后端端点 |
|---|---|---|
| users | listMyVehicles | GET /api/me/vehicles |
| users | addMyVehicle({plate_no, note}) | POST /api/me/vehicles |
| users | deleteMyVehicle(id) | DELETE /api/me/vehicles/:id |
| users | adminSearchUsers(q) | GET /api/admin/users |
| users | adminGrantRole(id, role) | POST /api/admin/users/:id/roles |
| users | adminRevokeRole(id, role) | DELETE /api/admin/users/:id/roles/:role |
| users | adminSetStatus(id, status) | POST /api/admin/users/:id/status |
| spots | listMySpots | GET /api/me/spots |
| spots | listMyClaims | GET /api/me/claims |
| spots | submitClaim({spot_code, proof}) | POST /api/me/claims |
| spots | listRules(spotId) | GET /api/me/spots/:id/availability |
| spots | addRule(spotId, body) | POST /api/me/spots/:id/availability |
| spots | deleteRule(spotId, ruleId) | DELETE /api/me/spots/:id/availability/:ruleId |
| spots | setSpotStatus(spotId, status) | PATCH /api/me/spots/:id |
| spots | listAvailable(area, from, to) | GET /api/spots/available |
| spots | getSpotDetail(id) | GET /api/spots/:id |
| spots | adminSearchSpots(q) | GET /api/admin/spots |
| spots | adminCreateSpot(body) | POST /api/admin/spots |
| spots | adminImportSpots(items) | POST /api/admin/spots/import |
| spots | adminUpdateSpot(id, body) | PATCH /api/admin/spots/:id |
| spots | adminDeleteSpot(id) | DELETE /api/admin/spots/:id |
| spots | adminListClaims(status) | GET /api/admin/claims |
| spots | adminApproveClaim(id) | POST /api/admin/claims/:id/approve |
| spots | adminRejectClaim(id, note) | POST /api/admin/claims/:id/reject |
| bookings | createBooking({spot_id,vehicle_id,start,end}) | POST /api/bookings |
| bookings | listMyBookings(as, status) | GET /api/me/bookings |
| bookings | getBooking(id) | GET /api/bookings/:id |
| bookings | cancelBooking(id, note) | POST /api/bookings/:id/cancel |
| bookings | approveBooking(id) | POST /api/bookings/:id/approve |
| bookings | rejectBooking(id, note) | POST /api/bookings/:id/reject |
| bookings | adminSearchBookings(status, spot_id) | GET /api/admin/bookings |
| bookings | adminGetPass(passCode) | GET /api/admin/passes/:passCode |
| bookings | adminEnter(passCode) | POST /api/admin/passes/:passCode/enter |
| bookings | adminExit(passCode) | POST /api/admin/passes/:passCode/exit |
| visitor | createVisitorLink(spotId, body) | POST /api/me/spots/:id/visitor-links |
| visitor | listVisitorLinks(spotId) | GET /api/me/spots/:id/visitor-links |
| visitor | disableVisitorLink(id) | POST /api/me/visitor-links/:id/disable |
| visitor | publicGetLink(token) | GET /api/visitor/links/:token |
| visitor | publicCreateBooking(token, body) | POST /api/visitor/links/:token/bookings |
| visitor | publicGetPass(passCode) | GET /api/visitor/passes/:passCode |
| billing | listMine(as, period) | GET /api/me/billing |
| billing | adminList(period) | GET /api/admin/billing |
| billing | adminSummary(period) | GET /api/admin/billing/summary |
| billing | adminExportCSV(period) | GET /api/admin/billing/export → Blob (用 apiFetchBlob) |
| credit | getMyCredit | GET /api/me/credit |
| credit | adminAdjust(id, {delta, note}) | POST /api/admin/users/:id/credit |
| notifications | listMine | GET /api/me/notifications |
| audit | adminSearch(params) | GET /api/admin/audit-logs |
| disputes (放 bookings.ts 里也行；建议单独 src/api/disputes.ts) | createDispute(bookingId, description) | POST /api/bookings/:id/disputes |
| disputes | listMine | GET /api/me/disputes |
| disputes | adminList(status) | GET /api/admin/disputes |
| disputes | adminProcess(id) | POST /api/admin/disputes/:id/process |
| disputes | adminResolve(id, resolution) | POST /api/admin/disputes/:id/resolve |

把 disputes 放 `src/api/disputes.ts` 与上述模块并列。

- [ ] **Step 4: `AuthContext.tsx` + `ProtectedRoute.tsx`**

`AuthContext.tsx`:
```tsx
import { createContext, useCallback, useEffect, useState, useContext, type ReactNode } from 'react'
import { getMe, wechatLogin } from '../api/auth'
import { clearToken, getToken, setToken } from '../api/client'
import type { User } from '../api/types'

interface AuthState { user: User | null; loading: boolean; login: (code: string) => Promise<User>; logout: () => void }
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

  return <AuthCtx.Provider value={{ user, loading, login, logout }}>{children}</AuthCtx.Provider>
}
export function useAuth() {
  const v = useContext(AuthCtx); if (!v) throw new Error('useAuth must be used within AuthProvider'); return v
}
```

`ProtectedRoute.tsx`:
```tsx
import { Navigate, Outlet, useLocation } from 'react-router-dom'
import { useAuth } from './AuthContext'

export function RequireAuth() {
  const { user, loading } = useAuth()
  const loc = useLocation()
  if (loading) return <div className="p-6">…</div>
  if (!user) return <Navigate to="/login" state={{ from: loc }} replace />
  return <Outlet />
}
export function RequireAdmin() {
  const { user } = useAuth()
  if (!user) return <Navigate to="/login" replace />
  if (!user.roles.includes('admin')) return <Navigate to="/" replace />
  return <Outlet />
}
```

- [ ] **Step 5: `LoginPage.tsx`** — 简单表单：一个 `<input>` 接收 stub code（开发常用：`alice`/`admin`/etc.），按钮调用 `useAuth().login(code)` 然后 `navigate(from || '/')`。后续上线时把"输入 code 登录"改为读取 URL `?code=`（微信公众号网页授权回调），UI 这里都用同一个 `login(code)`。先实现 dev 表单 + 读 URL `?code=` 自动登录（若有则直接尝试）。

```tsx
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
    if (user) { nav((loc.state as any)?.from?.pathname ?? '/', { replace: true }); return }
    const url = new URL(window.location.href)
    const urlCode = url.searchParams.get('code')
    if (urlCode) { login(urlCode).then(() => nav('/', { replace: true })).catch(e => setErr(String(e?.message))) }
  }, [user, login, nav, loc])

  const submit = async (e: React.FormEvent) => {
    e.preventDefault()
    setErr('')
    try { await login(code); nav('/', { replace: true }) } catch (e: any) { setErr(e?.message ?? '登录失败') }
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
```

App.tsx 里挂上：
```tsx
import { AuthProvider } from './auth/AuthContext'
import { RequireAuth, RequireAdmin } from './auth/ProtectedRoute'
import LoginPage from './pages/LoginPage'

export default function App() {
  return (
    <AuthProvider>
      <Routes>
        <Route path="/login" element={<LoginPage />} />
        <Route element={<RequireAuth />}>
          <Route path="/" element={<div className="p-6">已登录占位</div>} />
        </Route>
      </Routes>
    </AuthProvider>
  )
}
```

- [ ] **Step 6: 测试**

`web/test/api.client.test.ts`（TDD：先写）：用 `global.fetch = vi.fn()` mock `fetch`。验证：
- 注入 Authorization；
- 401 时清 token；
- 4xx body `{error:{code,message}}` 抛 `ApiHttpError` 带 `code`；
- 204 返回 undefined；
- query 字符串拼接：跳过 `undefined`/`''`。

`web/test/auth.context.test.tsx`（TDD）：用 `<AuthProvider>` 包裹一个 `useAuth()` 探针；mock `wechatLogin` 返回 `{token, user}`、`getMe` 返回 user。验证：
- 初始无 token → `loading=false, user=null`；
- 调 `login('alice')` 后 `user` 非空、localStorage 有 token；
- 调 `logout()` 后 user=null、token 被清。

`npm run test` 全绿后：
```bash
git add web
git commit -m "feat(web): api client, auth context, login page with tests"
```

---

## Task 3: 主壳与底部导航（AppShell）

**Files:** `web/src/layout/AppShell.tsx`, `web/src/pages/home/HomePage.tsx`, App.tsx 路由扩展。

- [ ] `AppShell` 渲染顶部 AppBar（左：标题；右：用户昵称 + 信用分 + 登出菜单——简单做个下拉），中间 `<Outlet />`，底部 4 个 Tab：Home / 找位 / 订单 / 我的（用 `NavLink` 高亮当前）。Tab 项 hard-code 4 个路由。Tailwind `fixed bottom-0` `safe-area-inset-bottom` 适配。
- [ ] `HomePage`：仅展示欢迎与"找位"CTA。后续 Task 5 再补"进行中的订单"概览。
- [ ] App.tsx 在 `RequireAuth` 下嵌套：
  ```tsx
  <Route element={<RequireAuth />}>
    <Route element={<AppShell />}>
      <Route path="/" element={<HomePage />} />
      <Route path="/find" element={<div>占位</div>} />
      <Route path="/bookings" element={<div>占位</div>} />
      <Route path="/me" element={<div>占位</div>} />
    </Route>
  </Route>
  ```
- [ ] `npm run build` + `npm run test`，提交：`git commit -am "feat(web): app shell with bottom tab navigation"`

---

## Task 4: "我的" — 资料 / 车辆 / 通知 / 信用

**Files:** `web/src/pages/me/{MePage,VehiclesPage,ProfilePage,NotificationsPage,CreditPage}.tsx`, App.tsx 路由。

- [ ] `MePage` 是 4 个二级入口的列表（Card 风格点击进对应子页）。展示当前用户头像、昵称、信用分。提供"退出登录"按钮。
- [ ] `VehiclesPage`：`useQuery(['vehicles'], listMyVehicles)` → 列表（车牌 + note + 删除）。底部表单：plate_no + note，`useMutation(addMyVehicle)` 成功后 invalidate 列表。
- [ ] `ProfilePage`：编辑 nickname / avatar_url（PATCH /api/me）。表单 + 保存按钮。
- [ ] `NotificationsPage`：`useQuery(['notifications'], notifications.listMine)` → 列表显示 template + content（content 是 JSON 字符串：用 `<pre>` 或 parse 后渲染 Data/Link）+ 时间。
- [ ] `CreditPage`：`useQuery(['credit'], credit.getMyCredit)` → 大字号显示 score + 事件流水（type、delta、note、时间）。
- [ ] App.tsx 加 5 条路由（`/me`、`/me/vehicles`、`/me/profile`、`/me/notifications`、`/me/credit`）。
- [ ] 提交 `feat(web): me section (profile/vehicles/notifications/credit)`。

---

## Task 5: 租客 — 找位 / 车位详情 / 下单 / 我的订单 / 取消

**Files:** `web/src/pages/find/{FindSpotsPage,SpotDetailPage}.tsx`, `web/src/pages/bookings/{MyBookingsPage,BookingDetailPage}.tsx`, App.tsx 路由。

- [ ] **FindSpotsPage**：表单 area（可选）+ from + to（`datetime-local`）→ `useQuery({queryKey:['avail', area, from, to], queryFn: () => spots.listAvailable(area, localInputToRFC3339(from), localInputToRFC3339(to)), enabled: !!from && !!to})`。结果列表展示 spot.code/area、owner_nickname、matched_rules（第一条规则的 deal_mode + unit + price_cents 摘要）；卡片可点击进 `/spots/:id?from=&to=`。
- [ ] **SpotDetailPage**：URL params 取 from/to；`useQuery getSpotDetail(id)` 拿 active_rules；本地状态 `selectedRuleId`/`selectedVehicleId`；`useQuery listMyVehicles` 渲染车辆选择；"立即下单"按钮 → `bookings.createBooking({spot_id, vehicle_id, start, end})`；成功后：根据返回的 `data.booking.status` 跳转到 `BookingDetailPage`。错误（409 slot_taken / no_matching_rule / …）显示 toast。
- [ ] **MyBookingsPage**：顶部分段切换 `as=renter|owner`；`useQuery listMyBookings(as, status)`；状态筛选 chips；列表每行：spot_id + 起止时间 + 状态 Badge + 金额，点击进详情。
- [ ] **BookingDetailPage**：`useQuery getBooking(id)` 拿 `{booking, pass}`；展示完整信息（spot、时间、状态、费用、超时费率、凭证码）。
  - 若 status ∈ {pending_approval, confirmed} 且 `booking.renter_user_id === user.id`：显示"取消"按钮（弹 prompt 输入 note）→ `cancelBooking(id, note)` → invalidate `['booking', id]` & `['bookings']`。
  - 若是 owner（即 `current_user is spot owner`，需要看 `booking.spot_id` 的 owner——可以读 `spot.getSpotDetail(spot_id).spot.owner_user_id` 或新增字段在 booking view 里。当前 bookingView 没有 spot_owner_user_id；最简：调用 spot detail 查 owner_user_id 与当前 user.id 比较。若 owner 且 status==pending_approval：显示"同意 / 拒绝"按钮调用 approve/reject。
  - 若 pass 存在且 status=valid：大字号展示 pass_code + valid_from..valid_to + 车牌（凭证页）。
- [ ] 提交 `feat(web): renter flows (find, spot detail, create booking, my bookings, cancel)`。

---

## Task 6: 业主 — 我的车位 + 规则 + 声明 + 审批

**Files:** `web/src/pages/owner/{MySpotsPage,SubmitClaimPage,MyClaimsPage,VisitorLinksPage}.tsx`, 在 `MyBookingsPage` 的 `as=owner` 视图里增加 pending_approval 单的快速审批入口（或单独一个 `OwnerApprovalsPage`，建议作为 MyBookings 的 owner 筛选 +"待审批" chip 即可，无需新增页面）。

- [ ] **MySpotsPage**：列出我名下 confirmed spots（`spots.listMySpots`）。每张卡：spot 信息、active rules 摘要、状态 toggle（active/disabled）。点击进入"编辑空闲规则"模态/抽屉：
  - 添加规则表单：kind（weekly/one_off）+ 对应字段（weekday/start_minute/end_minute 或 start_at/end_at）+ deal_mode（auto/approval）+ unit + price_cents + 可选 effective_from/effective_to。表单提交调 `spots.addRule(spotId, body)`。
  - 已有规则列表（`spots.listRules(spotId)`）含删除按钮。
- [ ] **SubmitClaimPage**：表单 spot_code + proof → `spots.submitClaim(...)` → 成功跳 `/owner/claims`。
- [ ] **MyClaimsPage**：`spots.listMyClaims()` 列表；按状态着色。
- [ ] **MyBookingsPage owner 视图**：当 booking.status===pending_approval 行显示"同意 / 拒绝"按钮直接调用 `approveBooking(id)` / `rejectBooking(id, note)`。
- [ ] 提交 `feat(web): owner flows (spots, rules, claims, approvals)`。

---

## Task 7: 访客链接（业主侧）

**Files:** `web/src/pages/owner/VisitorLinksPage.tsx`.

- [ ] 从 MySpotsPage 每张卡片上加"邀请访客"按钮 → 跳 `/owner/spots/:id/visitor-links`。页面：
  - 表单 max_uses（默认 1）+ valid_hours（默认 24）→ `visitor.createVisitorLink(spotId, ...)`。成功后展示完整链接 URL（`${origin}/visitor/${token}`）+ 复制按钮（`navigator.clipboard.writeText`）。
  - `visitor.listVisitorLinks(spotId)`：表格列 token（截断）、max/used、expires_at、status；每行可"禁用"。
- [ ] 提交 `feat(web): owner visitor links page`。

---

## Task 8: 访客公开页 + 凭证页

**Files:** `web/src/pages/visitor/{VisitorPublicPage,VisitorPassPage}.tsx`, App.tsx 路由（注意：这两条路由**不**包在 `RequireAuth` 下）。

- [ ] `VisitorPublicPage` (`/visitor/:token`):
  - `useQuery(['visitor', token], () => visitor.publicGetLink(token))`：成功则展示 spot 信息（code/area）+ 表单（visitor_name 必填、visitor_phone 可空、visitor_plate 必填、start、end）。
  - 提交 `visitor.publicCreateBooking(token, {...start: localInputToRFC3339(start), end: ...})`。响应里有 `{booking, pass}`：导航到 `/visitor/passes/${pass.pass_code}`。
  - 错误处理：404 link_not_found 显示"链接无效"；409 link_unusable 显示"链接已失效"。
- [ ] `VisitorPassPage` (`/visitor/passes/:passCode`):
  - `useQuery(['visitorPass', passCode], () => visitor.publicGetPass(passCode))`。
  - 大字号展示 spot_code、plate_no、valid_from..valid_to、pass_code（粗体）、状态 Badge。
- [ ] 提交 `feat(web): visitor public booking & pass pages`。

---

## Task 9: 管理员壳 + 看板（AdminShell + AdminDashboardPage）

**Files:** `web/src/layout/AdminShell.tsx`, `web/src/pages/admin/AdminDashboardPage.tsx`, App.tsx 路由。

- [ ] `AdminShell`：顶部 AppBar（标题 + 当前管理员），左侧栏导航（桌面）：Dashboard / Users / Spots / Claims / Bookings / Passes / Billing / Disputes / Audit；移动端折叠为顶部下拉。中间 Outlet。
- [ ] `AdminDashboardPage`：拼几个看板卡：本月账单合计（`billing.adminSummary(YYYY-MM)`：total_records / total_renter_payable_cents）、待审车位声明数（`spots.adminListClaims('pending').length`）、open 状态的 dispute 数（`disputes.adminList('open').length`）、bookings 中 overdue 数（`bookings.adminSearchBookings('overdue', 0).length`）。每卡片 click 可进对应页面。`useQuery` 并行取。
- [ ] App.tsx 路由：
  ```tsx
  <Route element={<RequireAdmin />}>
    <Route element={<AdminShell />}>
      <Route path="/admin" element={<AdminDashboardPage />} />
      ...
    </Route>
  </Route>
  ```
- [ ] 提交 `feat(web): admin shell and dashboard`。

---

## Task 10: 管理员 — 用户 / 车位 / 声明

**Files:** `web/src/pages/admin/{AdminUsersPage,AdminSpotsPage,AdminClaimsPage}.tsx`.

- [ ] **AdminUsersPage**：搜索框（按昵称）+ 列表；每行操作：授予/撤销 owner、授予/撤销 admin、冻结/解冻、修改信用分（弹框输入 delta 与 note → `credit.adminAdjust(id, body)`）。
- [ ] **AdminSpotsPage**：搜索 / 列表（code/area/owner/ownership_status/status）。新建表单：code/area/ref_owner_name。批量导入：textarea 粘贴 CSV / TSV，本地 parse 成 `[{code, area, ref_owner_name}]` 调 `spots.adminImportSpots(items)`。编辑按钮支持改 area/ref_owner_name/status；删除（仅 unclaimed 允许）。
- [ ] **AdminClaimsPage**：状态筛选 pending/approved/rejected；每行 approve/reject（reject 弹框输入 note）。
- [ ] 提交 `feat(web): admin users/spots/claims pages`。

---

## Task 11: 管理员 — 订单 / 凭证扫描

**Files:** `web/src/pages/admin/{AdminBookingsPage,AdminPassScannerPage}.tsx`.

- [ ] **AdminBookingsPage**：按状态 / spot_id 过滤列表；行点击进 `BookingDetailPage`（复用，但 admin 看到更多——admin 直接路径加 `?admin=1`，让 detail 页根据 user.roles 显示更多操作；或简单点：仅展示，不在 admin 路径操作）。
- [ ] **AdminPassScannerPage**：单输入框 pass code + 两个按钮 "标记入场"（POST `/api/admin/passes/:code/enter`）/"标记离场"（POST `.../exit`）。响应卡片显示 booking + pass 详情。配合 `bookings.adminGetPass(code)` 提供"先查后确认"的工作流。
- [ ] 提交 `feat(web): admin bookings + pass scanner`。

---

## Task 12: 管理员 — 账单 / 纠纷 / 审计日志（含导出 CSV 下载）

**Files:** `web/src/pages/admin/{AdminBillingPage,AdminDisputesPage,AdminAuditPage}.tsx`.

- [ ] **AdminBillingPage**：月份 picker（`<input type="month">`）→ period 字符串 `YYYY-MM`。三块：
  - 汇总卡片：`billing.adminSummary(period)` 渲染 total_records / total_renter_payable_cents（用 `formatCents` 显示元）。
  - 明细表：`billing.adminList(period)` 列出 BillingRecordView。
  - "导出 CSV"按钮：`billing.adminExportCSV(period)` 返回 Blob → 用 `URL.createObjectURL` + 隐藏 `<a download="billing_YYYY-MM.csv">` 触发下载。
- [ ] **AdminDisputesPage**：按状态过滤列表；行操作 process/resolve（resolve 弹框输入 resolution）。
- [ ] **AdminAuditPage**：过滤 action（下拉，预置已知 actions：user.grant_role / spot.approve_claim / dispute.resolve / billing.export / credit.admin_adjust …）+ target_type；列表展示。
- [ ] 提交 `feat(web): admin billing/disputes/audit pages`。

---

## Task 13: 集成测试 + 文档收尾

**Files:** `web/test/booking.form.test.tsx`, `web/test/visitor.flow.test.tsx`, `web/test/admin.guard.test.tsx`, README 更新, 端到端冒烟脚本。

- [ ] **booking.form.test.tsx**：渲染 `SpotDetailPage`（mock `getSpotDetail` 返回一条 auto 规则、mock `listMyVehicles` 返回一辆车、mock `createBooking` 返回 confirmed+pass）→ 点击下单 → 断言 `createBooking` 被调用且参数包含正确的 RFC3339 字符串（`localInputToRFC3339` 转化）→ 跳转到 BookingDetail。
- [ ] **visitor.flow.test.tsx**：mock `publicGetLink`、`publicCreateBooking` → 渲染 `VisitorPublicPage` → 填写表单提交 → 断言导航到 `/visitor/passes/<code>`。
- [ ] **admin.guard.test.tsx**：非 admin 用户访问 `/admin/*` 被重定向到 `/`；admin 用户能进。
- [ ] **冒烟**：启动后端（`make db-up && make run`）+ 前端（`cd web && npm run dev`）；浏览器：
  1. 用 code=`admin` 登录 → 进入 / → 切到 /admin → Dashboard。
  2. 退出，用 code=`alice` 登录 → 提交一个车位归属声明 → 切 admin → 批准。
  3. alice 给该 spot 加一个 auto 规则；切租客 code=`bob` 添加车辆、找位、下单、查看凭证。
  4. admin 用 PassScanner 标记进场/离场。
  5. admin 看 Billing 月报、Disputes、Audit Logs。
- [ ] 更新 `web/README.md` 收尾（提到 `/admin` 路径、构建产物部署、生产模式访客页路径）。
- [ ] 提交 `test(web): booking form, visitor flow, admin guard tests; docs`。

---

## 完成标准
- `cd web && npm run build` 通过；`npm run test` 全绿。
- 后端测试 `go test ./... -p 1 -count=1` 仍全绿（未改动后端）。
- 冒烟跑通上述端到端流程：登录 → 业主声明被批准 → 业主加规则 → 租客下单（auto/approval）→ 保安进/出场 → 账单出现并能导出 CSV → 信用分变化能看到 → 纠纷流转 → 审计日志可查 → 访客链接可用。
- 所有改动分多次提交。

---

## 自检备注（写计划时已核对）
- 路由层级：访客公开页 `/visitor/*` 和 `/login` 不进 `RequireAuth`；其它一律包在 `RequireAuth` 下；`/admin/*` 再加 `RequireAdmin`。
- **时区**：`<input type="datetime-local">` 的值是"本地时间"字符串；`new Date(s).toISOString()` 会按本地时间解释再输出 UTC，正合"用户填本地时间、后端按 UTC 存"的语义。
- **金额**：UI 统一展示 `元`，传输/存储用 `cents`。
- **类型一致**：`api/types.ts` 字段名严格对应后端 JSON view（snake_case）；handler 已在 P1–P4 落地。
- **测试无 DB**：mock `apiFetch` / API 函数；不需要真 backend，也不需要 MSW。
- **构建**：`tsc -b` 跑类型检查；strict + noUnusedLocals 会抓到死代码。
- **dev 代理**：`vite.config.ts` 把 `/api` 代理到 `:8080`；生产部署假定前端站点也把 `/api/*` 反代到后端（README 注明）。
- **登录 token 存储**：`localStorage`；微信内置浏览器和普通浏览器都可用。退出登录或 401 时清除并跳 `/login`。
- **范围外**：PWA、推送、复杂 UI 组件库、扫码摄像头识别（凭证码用手动输入）、多语言、暗色模式、复杂状态管理（仅 Auth Context + React Query 即可）。
