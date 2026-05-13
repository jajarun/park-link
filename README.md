# park-link

小区车位租借系统。设计文档见 `docs/superpowers/specs/2026-05-13-park-link-design.md`，
实现路线图见 `docs/superpowers/plans/2026-05-13-park-link-roadmap.md`。

## 本地开发

```bash
make db-up                    # 起 MySQL（docker compose；本机已有 MySQL 时可跳过）
make run-env                  # 自动加载 .env（不存在则从 .env.example 复制）并启动后端
# 或：手动加载后启动
# cp .env.example .env
# set -a; source .env; set +a
# make run
```

后端监听 `:8080`。`.env.example` 里的 DSN 等值都已加引号，可直接 `source`。

## 测试

```bash
make db-up
export TEST_DATABASE_DSN='parklink:parklink@tcp(127.0.0.1:3306)/parklink?parseTime=true&loc=UTC&charset=utf8mb4'
export TEST_MIGRATE_DSN='mysql://parklink:parklink@tcp(127.0.0.1:3306)/parklink?multiStatements=true'
make test
```

未设置 `TEST_DATABASE_DSN` / `TEST_MIGRATE_DSN` 时，依赖数据库的测试会被跳过。

测试套件必须串行运行（`-p 1`），因为所有测试包共用同一个 MySQL 数据库，并行执行会在 `TruncateAll` 上互相干扰；`make test` 已带上该参数。

## 微信登录（开发）

`.env` 里 `WECHAT_STUB=true` 时，`POST /api/auth/wechat/login` 的 `code` 会被映射成
`stub-openid-<code>`，方便本地调试。`BOOTSTRAP_ADMIN_OPENID=stub-openid-admin` 时，
用 `code=admin` 登录即得到管理员账号。
