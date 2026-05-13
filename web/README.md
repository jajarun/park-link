# park-link web

## 开发
1. 启动后端：在仓库根 `make db-up && make run`（默认 :8080）。
2. `cd web && npm install`.
3. `npm run dev`，打开 http://localhost:5173。

`/api/*` 自动代理到后端。开发用 WeChat stub：登录页输入 code，stub openid = `stub-openid-<code>`，`admin` 即获得 admin 角色。

## 管理员登录

在登录页输入 `admin` 即可获得管理员账号（前置条件：后端启动时设置环境变量 `BOOTSTRAP_ADMIN_OPENID=stub-openid-admin`，`.env.example` 已默认包含此值）。管理员可访问 `/admin` 路径下的物业管理后台，包括用户管理、车位声明审核、订单管理、账单导出、纠纷处理和审计日志。

## 构建与部署
`npm run build` 产物在 `web/dist`，用 Nginx 托管。前端站点把 `/api/*` 反代到后端进程。SPA 路由 fallback 到 `index.html`。

## 生产部署

`npm run build` → 产物输出到 `web/dist`。使用 Nginx 托管静态资源并反代 API：

```nginx
location / {
    root /var/www/park-link;
    try_files $uri /index.html;
}
location /api/ {
    proxy_pass http://127.0.0.1:8080;
    proxy_set_header Host $host;
    proxy_set_header Authorization $http_authorization;
}
```

访客页 `/visitor/:token` 是纯公开页，无需登录；管理后台 `/admin/*` 需要 admin 角色，前端路由自动 guard 并重定向到 `/login`。

## 测试
`npm run test`（Vitest）。
