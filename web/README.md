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
