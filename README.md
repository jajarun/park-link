# park-link

小区车位租借系统。设计文档见 `docs/superpowers/specs/2026-05-13-park-link-design.md`，
实现路线图见 `docs/superpowers/plans/2026-05-13-park-link-roadmap.md`。

## 本地开发

```bash
cp .env.example .env          # 按需修改
make db-up                    # 起 MySQL（docker compose）
set -a; source .env; set +a   # 加载环境变量
make run                      # 启动后端，监听 :8080
```

## 测试

```bash
make db-up
export TEST_DATABASE_DSN='parklink:parklink@tcp(127.0.0.1:3306)/parklink?parseTime=true&loc=UTC&charset=utf8mb4'
export TEST_MIGRATE_DSN='mysql://parklink:parklink@tcp(127.0.0.1:3306)/parklink?multiStatements=true'
make test
```

未设置 `TEST_DATABASE_DSN` / `TEST_MIGRATE_DSN` 时，依赖数据库的测试会被跳过。

## 微信登录（开发）

`.env` 里 `WECHAT_STUB=true` 时，`POST /api/auth/wechat/login` 的 `code` 会被映射成
`stub-openid-<code>`，方便本地调试。`BOOTSTRAP_ADMIN_OPENID=stub-openid-admin` 时，
用 `code=admin` 登录即得到管理员账号。
