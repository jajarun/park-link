# P1 — 项目骨架 + 微信登录 + 用户/车辆 实现计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 搭起 park-link 后端骨架（Go + Gin + GORM + MySQL + golang-migrate + docker-compose），实现微信网页授权登录、JWT 鉴权与角色中间件、用户资料与车辆管理 API，以及物业管理员的用户/角色管理 API。

**Architecture:** 模块化单体。`cmd/server` 装配并启动；`internal/platform/*` 提供配置、数据库、迁移、JWT、微信客户端、通知器、HTTP 辅助、鉴权中间件等横切能力；`internal/user` 是第一个领域包，按 handler → service → repository 三层组织；`internal/server` 组装 Gin 路由。外部依赖（微信、通知）都走接口，dev 用 stub/log 实现，无需真连微信。

**Tech Stack:** Go 1.22+，Gin，GORM（MySQL 驱动），golang-migrate（iofs 源 + embed.FS），golang-jwt v5，MySQL 8，Docker Compose。测试用标准 `testing` + `httptest` + 本地/容器 MySQL。

模块路径统一用 `github.com/majh/park-link`。

---

## File Structure

```
go.mod
.env.example                                  环境变量样例
docker-compose.yml                            MySQL 服务
Makefile                                      run/test/migrate 便捷命令
migrations/0001_init.up.sql                   users / user_roles / vehicles
migrations/0001_init.down.sql
migrations/embed.go                            //go:embed migrations/*.sql
cmd/server/main.go                            装配 + 启动
internal/platform/config/config.go            读环境变量 → Config
internal/platform/database/database.go        GORM 连接
internal/platform/database/migrate.go         运行迁移
internal/platform/jwt/jwt.go                  签发/解析 JWT
internal/platform/wechat/wechat.go            Client 接口 + StubClient + HTTPClient
internal/platform/notify/notify.go            Notifier 接口 + LogNotifier
internal/platform/httpx/httpx.go              JSON 响应辅助 + APIError
internal/platform/middleware/auth.go          RequireAuth / RequireRole
internal/user/model.go                        User / UserRole / Vehicle GORM 模型
internal/user/repository.go                   UserRepository / VehicleRepository
internal/user/service.go                      UserService（登录、资料、车辆、管理员操作）
internal/user/handler.go                      Gin handlers + RegisterRoutes
internal/server/router.go                     组装 Gin engine
internal/testsupport/db.go                    测试用 MySQL 连接 + 迁移 + 清表
```

测试文件：`internal/platform/jwt/jwt_test.go`、`internal/user/repository_test.go`、`internal/user/service_test.go`、`internal/server/router_test.go`。

---

## Task 1: 初始化 Go 模块与依赖

**Files:**
- Create: `go.mod`

- [ ] **Step 1: 初始化模块并加依赖**

Run（在仓库根 `/Users/majh/Cursor/park-link`）：
```bash
go mod init github.com/majh/park-link
go get github.com/gin-gonic/gin@latest
go get gorm.io/gorm@latest gorm.io/driver/mysql@latest
go get github.com/golang-jwt/jwt/v5@latest
go get github.com/golang-migrate/migrate/v4@latest
go get github.com/golang-migrate/migrate/v4/database/mysql@latest
go get github.com/golang-migrate/migrate/v4/source/iofs@latest
go mod tidy
```
Expected: `go.mod` 存在并列出上述依赖，无报错。

- [ ] **Step 2: 提交**

```bash
git add go.mod go.sum
git commit -m "chore: init go module and dependencies"
```

---

## Task 2: 配置加载（Config）

**Files:**
- Create: `internal/platform/config/config.go`
- Create: `.env.example`

- [ ] **Step 1: 写 Config**

`internal/platform/config/config.go`:
```go
package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

// Config holds all runtime configuration, sourced from environment variables.
type Config struct {
	HTTPAddr string // e.g. ":8080"

	// MySQL DSN for GORM, e.g. "user:pass@tcp(127.0.0.1:3306)/parklink?parseTime=true&loc=UTC&charset=utf8mb4"
	DatabaseDSN string
	// MySQL DSN for golang-migrate, must include multiStatements=true,
	// e.g. "mysql://user:pass@tcp(127.0.0.1:3306)/parklink?multiStatements=true"
	MigrateDSN string

	JWTSecret string
	JWTTTL    time.Duration

	// WeChat 公众号网页授权
	WechatAppID     string
	WechatAppSecret string
	WechatStub      bool // true: 用 StubClient，不连真实微信（dev/test）

	// 启动时确保该 openid 的用户拥有 admin 角色（留空则跳过）
	BootstrapAdminOpenID string
}

func Load() (Config, error) {
	c := Config{
		HTTPAddr:             getenv("HTTP_ADDR", ":8080"),
		DatabaseDSN:          os.Getenv("DATABASE_DSN"),
		MigrateDSN:           os.Getenv("MIGRATE_DSN"),
		JWTSecret:            os.Getenv("JWT_SECRET"),
		WechatAppID:          os.Getenv("WECHAT_APP_ID"),
		WechatAppSecret:      os.Getenv("WECHAT_APP_SECRET"),
		WechatStub:           getenv("WECHAT_STUB", "false") == "true",
		BootstrapAdminOpenID: os.Getenv("BOOTSTRAP_ADMIN_OPENID"),
	}
	ttlMin, err := strconv.Atoi(getenv("JWT_TTL_MINUTES", "10080")) // 默认 7 天
	if err != nil {
		return Config{}, fmt.Errorf("invalid JWT_TTL_MINUTES: %w", err)
	}
	c.JWTTTL = time.Duration(ttlMin) * time.Minute

	if c.DatabaseDSN == "" {
		return Config{}, fmt.Errorf("DATABASE_DSN is required")
	}
	if c.MigrateDSN == "" {
		return Config{}, fmt.Errorf("MIGRATE_DSN is required")
	}
	if c.JWTSecret == "" {
		return Config{}, fmt.Errorf("JWT_SECRET is required")
	}
	if !c.WechatStub && (c.WechatAppID == "" || c.WechatAppSecret == "") {
		return Config{}, fmt.Errorf("WECHAT_APP_ID and WECHAT_APP_SECRET are required unless WECHAT_STUB=true")
	}
	return c, nil
}

func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
```

- [ ] **Step 2: 写 `.env.example`**

`.env.example`:
```
HTTP_ADDR=:8080
DATABASE_DSN=parklink:parklink@tcp(127.0.0.1:3306)/parklink?parseTime=true&loc=UTC&charset=utf8mb4
MIGRATE_DSN=mysql://parklink:parklink@tcp(127.0.0.1:3306)/parklink?multiStatements=true
JWT_SECRET=change-me-dev-secret
JWT_TTL_MINUTES=10080
# 开发环境用 stub 微信客户端（不连真实微信）
WECHAT_STUB=true
WECHAT_APP_ID=
WECHAT_APP_SECRET=
# 启动时把这个 openid 的用户设为管理员；配合 WECHAT_STUB，登录时传 code=admin 则 openid=stub-openid-admin
BOOTSTRAP_ADMIN_OPENID=stub-openid-admin
```

- [ ] **Step 3: 构建并提交**

Run: `go build ./...`
Expected: 成功（注意此时 main 还没写，`go build ./...` 只编译已有包，应通过）。
```bash
git add internal/platform/config/config.go .env.example
git commit -m "feat: config loading from environment"
```

---

## Task 3: 数据库迁移脚本

**Files:**
- Create: `migrations/0001_init.up.sql`
- Create: `migrations/0001_init.down.sql`
- Create: `migrations/embed.go`

- [ ] **Step 1: 写 up 迁移**

`migrations/0001_init.up.sql`:
```sql
CREATE TABLE users (
  id             BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  wechat_openid  VARCHAR(64)  NOT NULL,
  wechat_unionid VARCHAR(64)  NOT NULL DEFAULT '',
  nickname       VARCHAR(64)  NOT NULL DEFAULT '',
  avatar_url     VARCHAR(512) NOT NULL DEFAULT '',
  status         VARCHAR(16)  NOT NULL DEFAULT 'active',
  credit_score   INT          NOT NULL DEFAULT 100,
  created_at     DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at     DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  UNIQUE KEY uk_users_openid (wechat_openid)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE user_roles (
  id         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  user_id    BIGINT UNSIGNED NOT NULL,
  role       VARCHAR(16) NOT NULL,
  created_at DATETIME    NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  UNIQUE KEY uk_user_role (user_id, role),
  KEY idx_user_roles_user (user_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE vehicles (
  id         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  user_id    BIGINT UNSIGNED NOT NULL,
  plate_no   VARCHAR(16) NOT NULL,
  note       VARCHAR(64) NOT NULL DEFAULT '',
  created_at DATETIME    NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  UNIQUE KEY uk_vehicle_user_plate (user_id, plate_no),
  KEY idx_vehicles_user (user_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
```

- [ ] **Step 2: 写 down 迁移**

`migrations/0001_init.down.sql`:
```sql
DROP TABLE IF EXISTS vehicles;
DROP TABLE IF EXISTS user_roles;
DROP TABLE IF EXISTS users;
```

- [ ] **Step 3: 写 embed.go**

`migrations/embed.go`:
```go
package migrations

import "embed"

// FS holds all SQL migration files, consumed by golang-migrate's iofs source.
//
//go:embed *.sql
var FS embed.FS
```

- [ ] **Step 4: 提交**

```bash
git add migrations/
git commit -m "feat: initial migration (users, user_roles, vehicles)"
```

---

## Task 4: docker-compose + Makefile

**Files:**
- Create: `docker-compose.yml`
- Create: `Makefile`

- [ ] **Step 1: 写 docker-compose.yml**

`docker-compose.yml`:
```yaml
services:
  mysql:
    image: mysql:8.0
    environment:
      MYSQL_ROOT_PASSWORD: root
      MYSQL_DATABASE: parklink
      MYSQL_USER: parklink
      MYSQL_PASSWORD: parklink
    ports:
      - "3306:3306"
    command: ["--default-authentication-plugin=mysql_native_password"]
    healthcheck:
      test: ["CMD", "mysqladmin", "ping", "-h", "localhost", "-uparklink", "-pparklink"]
      interval: 5s
      timeout: 5s
      retries: 20
```

- [ ] **Step 2: 写 Makefile**

`Makefile`:
```makefile
.PHONY: db-up db-down run test build

db-up:
	docker compose up -d mysql

db-down:
	docker compose down

run:
	go run ./cmd/server

build:
	go build -o bin/server ./cmd/server

test:
	go test ./...
```

- [ ] **Step 3: 启动 MySQL 并提交**

Run:
```bash
docker compose up -d mysql
docker compose ps
```
Expected: `mysql` 服务 `running`（healthcheck 最终 healthy）。
```bash
git add docker-compose.yml Makefile
git commit -m "chore: docker-compose for mysql and Makefile"
```

---

## Task 5: 数据库连接与迁移运行器

**Files:**
- Create: `internal/platform/database/database.go`
- Create: `internal/platform/database/migrate.go`

- [ ] **Step 1: 写 GORM 连接**

`internal/platform/database/database.go`:
```go
package database

import (
	"fmt"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// Open connects to MySQL via GORM using the given DSN.
func Open(dsn string) (*gorm.DB, error) {
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{
		Logger: logger.Default.LogMode(logger.Warn),
	})
	if err != nil {
		return nil, fmt.Errorf("open mysql: %w", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		return nil, fmt.Errorf("get sql.DB: %w", err)
	}
	sqlDB.SetMaxOpenConns(25)
	sqlDB.SetMaxIdleConns(5)
	return db, nil
}
```

- [ ] **Step 2: 写迁移运行器**

`internal/platform/database/migrate.go`:
```go
package database

import (
	"errors"
	"fmt"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/mysql"
	"github.com/golang-migrate/migrate/v4/source/iofs"

	"github.com/majh/park-link/migrations"
)

// Migrate runs all up migrations against the database identified by migrateDSN
// (a "mysql://..." URL with multiStatements=true).
func Migrate(migrateDSN string) error {
	src, err := iofs.New(migrations.FS, ".")
	if err != nil {
		return fmt.Errorf("open migration source: %w", err)
	}
	m, err := migrate.NewWithSourceInstance("iofs", src, migrateDSN)
	if err != nil {
		return fmt.Errorf("init migrate: %w", err)
	}
	defer m.Close()
	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		return fmt.Errorf("run migrations: %w", err)
	}
	return nil
}
```

- [ ] **Step 3: 构建并提交**

Run: `go build ./...`
Expected: 成功。
```bash
git add internal/platform/database/
git commit -m "feat: gorm connection and migration runner"
```

---

## Task 6: 测试支撑（testsupport）

**Files:**
- Create: `internal/testsupport/db.go`

测试需要一个真实 MySQL。约定：测试读环境变量 `TEST_DATABASE_DSN` / `TEST_MIGRATE_DSN`；未设置时跳过依赖 DB 的测试（`t.Skip`）。本地跑测试前先 `make db-up` 并 export 这两个变量（见 README 注释）。

- [ ] **Step 1: 写 testsupport**

`internal/testsupport/db.go`:
```go
package testsupport

import (
	"os"
	"testing"

	"gorm.io/gorm"

	"github.com/majh/park-link/internal/platform/database"
)

// NewDB returns a migrated *gorm.DB for tests, or skips the test if
// TEST_DATABASE_DSN / TEST_MIGRATE_DSN are not set. It truncates all
// application tables so each test starts clean.
func NewDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_DSN")
	migrateDSN := os.Getenv("TEST_MIGRATE_DSN")
	if dsn == "" || migrateDSN == "" {
		t.Skip("set TEST_DATABASE_DSN and TEST_MIGRATE_DSN to run DB tests")
	}
	if err := database.Migrate(migrateDSN); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	db, err := database.Open(dsn)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	TruncateAll(t, db)
	t.Cleanup(func() { TruncateAll(t, db) })
	return db
}

// TruncateAll empties every application table. Add new tables here as the
// schema grows in later plans.
func TruncateAll(t *testing.T, db *gorm.DB) {
	t.Helper()
	tables := []string{"vehicles", "user_roles", "users"}
	if err := db.Exec("SET FOREIGN_KEY_CHECKS = 0").Error; err != nil {
		t.Fatalf("disable fk checks: %v", err)
	}
	for _, tbl := range tables {
		if err := db.Exec("TRUNCATE TABLE " + tbl).Error; err != nil {
			t.Fatalf("truncate %s: %v", tbl, err)
		}
	}
	if err := db.Exec("SET FOREIGN_KEY_CHECKS = 1").Error; err != nil {
		t.Fatalf("enable fk checks: %v", err)
	}
}
```

- [ ] **Step 2: 构建并提交**

Run: `go build ./...`
Expected: 成功。
```bash
git add internal/testsupport/
git commit -m "test: db test support helper"
```

---

## Task 7: JWT 工具（TDD）

**Files:**
- Create: `internal/platform/jwt/jwt.go`
- Test: `internal/platform/jwt/jwt_test.go`

- [ ] **Step 1: 写失败测试**

`internal/platform/jwt/jwt_test.go`:
```go
package jwt_test

import (
	"testing"
	"time"

	pjwt "github.com/majh/park-link/internal/platform/jwt"
)

func TestIssueAndParse(t *testing.T) {
	m := pjwt.NewManager("secret", time.Hour)
	tok, err := m.Issue(42)
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	uid, err := m.Parse(tok)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if uid != 42 {
		t.Fatalf("uid = %d, want 42", uid)
	}
}

func TestParseRejectsExpired(t *testing.T) {
	m := pjwt.NewManager("secret", -time.Hour) // already expired
	tok, err := m.Issue(1)
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	if _, err := m.Parse(tok); err == nil {
		t.Fatal("expected error for expired token")
	}
}

func TestParseRejectsWrongSecret(t *testing.T) {
	tok, err := pjwt.NewManager("secret-a", time.Hour).Issue(1)
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	if _, err := pjwt.NewManager("secret-b", time.Hour).Parse(tok); err == nil {
		t.Fatal("expected error for wrong secret")
	}
}
```

- [ ] **Step 2: 运行测试确认失败**

Run: `go test ./internal/platform/jwt/...`
Expected: 编译失败（`pjwt.NewManager` 未定义）。

- [ ] **Step 3: 写实现**

`internal/platform/jwt/jwt.go`:
```go
package jwt

import (
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// Manager issues and verifies HS256 JWTs carrying a user ID in the subject claim.
type Manager struct {
	secret []byte
	ttl    time.Duration
}

func NewManager(secret string, ttl time.Duration) *Manager {
	return &Manager{secret: []byte(secret), ttl: ttl}
}

func (m *Manager) Issue(userID uint) (string, error) {
	now := time.Now()
	claims := jwt.RegisteredClaims{
		Subject:   fmt.Sprintf("%d", userID),
		IssuedAt:  jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(now.Add(m.ttl)),
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(m.secret)
}

// Parse validates the token and returns the user ID from its subject claim.
func (m *Manager) Parse(token string) (uint, error) {
	claims := &jwt.RegisteredClaims{}
	_, err := jwt.ParseWithClaims(token, claims, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
		}
		return m.secret, nil
	})
	if err != nil {
		return 0, err
	}
	var id uint
	if _, err := fmt.Sscanf(claims.Subject, "%d", &id); err != nil || id == 0 {
		return 0, fmt.Errorf("invalid subject %q", claims.Subject)
	}
	return id, nil
}
```

- [ ] **Step 4: 运行测试确认通过**

Run: `go test ./internal/platform/jwt/...`
Expected: PASS。

- [ ] **Step 5: 提交**

```bash
git add internal/platform/jwt/
git commit -m "feat: jwt manager with tests"
```

---

## Task 8: 微信客户端接口 + Stub（TDD）

**Files:**
- Create: `internal/platform/wechat/wechat.go`
- Test: `internal/platform/wechat/wechat_test.go`

- [ ] **Step 1: 写失败测试**

`internal/platform/wechat/wechat_test.go`:
```go
package wechat_test

import (
	"context"
	"testing"

	"github.com/majh/park-link/internal/platform/wechat"
)

func TestStubClientIsDeterministic(t *testing.T) {
	c := wechat.NewStubClient()
	a, err := c.ExchangeCode(context.Background(), "abc")
	if err != nil {
		t.Fatalf("exchange: %v", err)
	}
	if a.OpenID != "stub-openid-abc" {
		t.Fatalf("openid = %q, want stub-openid-abc", a.OpenID)
	}
	b, _ := c.ExchangeCode(context.Background(), "abc")
	if *a != *b {
		t.Fatalf("stub not deterministic: %+v vs %+v", a, b)
	}
}

func TestStubClientRejectsEmptyCode(t *testing.T) {
	if _, err := wechat.NewStubClient().ExchangeCode(context.Background(), ""); err == nil {
		t.Fatal("expected error for empty code")
	}
}
```

- [ ] **Step 2: 运行测试确认失败**

Run: `go test ./internal/platform/wechat/...`
Expected: 编译失败（`wechat.NewStubClient` 未定义）。

- [ ] **Step 3: 写实现**

`internal/platform/wechat/wechat.go`:
```go
package wechat

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

// UserInfo is the subset of a WeChat user's profile we need.
type UserInfo struct {
	OpenID    string
	UnionID   string
	Nickname  string
	AvatarURL string
}

// Client exchanges a 公众号网页授权 OAuth code for the user's profile.
type Client interface {
	ExchangeCode(ctx context.Context, code string) (*UserInfo, error)
}

// --- Stub (dev / test) ---

type StubClient struct{}

func NewStubClient() *StubClient { return &StubClient{} }

func (StubClient) ExchangeCode(_ context.Context, code string) (*UserInfo, error) {
	if code == "" {
		return nil, fmt.Errorf("empty code")
	}
	return &UserInfo{
		OpenID:    "stub-openid-" + code,
		UnionID:   "",
		Nickname:  "测试用户" + code,
		AvatarURL: "",
	}, nil
}

// --- HTTP (prod) ---

type HTTPClient struct {
	appID, appSecret string
	http             *http.Client
}

func NewHTTPClient(appID, appSecret string) *HTTPClient {
	return &HTTPClient{appID: appID, appSecret: appSecret, http: &http.Client{Timeout: 8 * time.Second}}
}

func (c *HTTPClient) ExchangeCode(ctx context.Context, code string) (*UserInfo, error) {
	if code == "" {
		return nil, fmt.Errorf("empty code")
	}
	// 1. code -> access_token + openid
	tokURL := "https://api.weixin.qq.com/sns/oauth2/access_token?appid=" + url.QueryEscape(c.appID) +
		"&secret=" + url.QueryEscape(c.appSecret) + "&code=" + url.QueryEscape(code) + "&grant_type=authorization_code"
	var tok struct {
		AccessToken string `json:"access_token"`
		OpenID      string `json:"openid"`
		UnionID     string `json:"unionid"`
		ErrCode     int    `json:"errcode"`
		ErrMsg      string `json:"errmsg"`
	}
	if err := c.getJSON(ctx, tokURL, &tok); err != nil {
		return nil, err
	}
	if tok.ErrCode != 0 {
		return nil, fmt.Errorf("wechat oauth2 token error %d: %s", tok.ErrCode, tok.ErrMsg)
	}
	// 2. access_token + openid -> userinfo
	infoURL := "https://api.weixin.qq.com/sns/userinfo?access_token=" + url.QueryEscape(tok.AccessToken) +
		"&openid=" + url.QueryEscape(tok.OpenID) + "&lang=zh_CN"
	var info struct {
		Nickname   string `json:"nickname"`
		HeadImgURL string `json:"headimgurl"`
		UnionID    string `json:"unionid"`
		ErrCode    int    `json:"errcode"`
		ErrMsg     string `json:"errmsg"`
	}
	if err := c.getJSON(ctx, infoURL, &info); err != nil {
		return nil, err
	}
	if info.ErrCode != 0 {
		return nil, fmt.Errorf("wechat userinfo error %d: %s", info.ErrCode, info.ErrMsg)
	}
	unionID := tok.UnionID
	if unionID == "" {
		unionID = info.UnionID
	}
	return &UserInfo{OpenID: tok.OpenID, UnionID: unionID, Nickname: info.Nickname, AvatarURL: info.HeadImgURL}, nil
}

func (c *HTTPClient) getJSON(ctx context.Context, u string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	return json.NewDecoder(resp.Body).Decode(out)
}
```

- [ ] **Step 4: 运行测试确认通过**

Run: `go test ./internal/platform/wechat/...`
Expected: PASS。

- [ ] **Step 5: 提交**

```bash
git add internal/platform/wechat/
git commit -m "feat: wechat client interface, stub and http impl"
```

---

## Task 9: 通知器接口 + LogNotifier

**Files:**
- Create: `internal/platform/notify/notify.go`

P1 不触发通知，但后续计划要用，先把接口和 dev 实现放好。

- [ ] **Step 1: 写实现**

`internal/platform/notify/notify.go`:
```go
package notify

import (
	"context"
	"log/slog"
)

// Message is a notification to be delivered to a registered user (by user ID).
// Template identifies the 微信公众号 template message; Data fills its fields;
// Link is the page the message points to.
type Message struct {
	UserID   uint
	Template string
	Data     map[string]string
	Link     string
}

// Notifier delivers notifications to users.
type Notifier interface {
	Send(ctx context.Context, m Message) error
}

// LogNotifier just logs the message; used in dev/test.
type LogNotifier struct{ Logger *slog.Logger }

func NewLogNotifier(l *slog.Logger) *LogNotifier { return &LogNotifier{Logger: l} }

func (n *LogNotifier) Send(_ context.Context, m Message) error {
	n.Logger.Info("notify", "user_id", m.UserID, "template", m.Template, "data", m.Data, "link", m.Link)
	return nil
}
```

- [ ] **Step 2: 构建并提交**

Run: `go build ./...`
Expected: 成功。
```bash
git add internal/platform/notify/
git commit -m "feat: notifier interface and log implementation"
```

---

## Task 10: HTTP 响应辅助 + APIError

**Files:**
- Create: `internal/platform/httpx/httpx.go`

- [ ] **Step 1: 写实现**

`internal/platform/httpx/httpx.go`:
```go
package httpx

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
)

// APIError is a service-layer error carrying an HTTP status and a stable code.
type APIError struct {
	Status  int
	Code    string
	Message string
}

func (e *APIError) Error() string { return e.Code + ": " + e.Message }

func NewAPIError(status int, code, msg string) *APIError {
	return &APIError{Status: status, Code: code, Message: msg}
}

// Common constructors.
func BadRequest(code, msg string) *APIError   { return NewAPIError(http.StatusBadRequest, code, msg) }
func Unauthorized(code, msg string) *APIError { return NewAPIError(http.StatusUnauthorized, code, msg) }
func Forbidden(code, msg string) *APIError    { return NewAPIError(http.StatusForbidden, code, msg) }
func NotFound(code, msg string) *APIError     { return NewAPIError(http.StatusNotFound, code, msg) }
func Conflict(code, msg string) *APIError     { return NewAPIError(http.StatusConflict, code, msg) }

// Respond writes data as {"data": ...} with status 200.
func Respond(c *gin.Context, data any) { c.JSON(http.StatusOK, gin.H{"data": data}) }

// Created writes data with status 201.
func Created(c *gin.Context, data any) { c.JSON(http.StatusCreated, gin.H{"data": data}) }

// NoContent writes status 204.
func NoContent(c *gin.Context) { c.Status(http.StatusNoContent) }

// Error maps err to a JSON error response. *APIError is honored; anything else
// becomes a 500.
func Error(c *gin.Context, err error) {
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		c.JSON(apiErr.Status, gin.H{"error": gin.H{"code": apiErr.Code, "message": apiErr.Message}})
		return
	}
	c.JSON(http.StatusInternalServerError, gin.H{"error": gin.H{"code": "internal", "message": "internal server error"}})
}
```

- [ ] **Step 2: 构建并提交**

Run: `go build ./...`
Expected: 成功。
```bash
git add internal/platform/httpx/
git commit -m "feat: http response helpers and APIError"
```

---

## Task 11: 用户领域 — 模型与仓储（TDD）

**Files:**
- Create: `internal/user/model.go`
- Create: `internal/user/repository.go`
- Test: `internal/user/repository_test.go`

- [ ] **Step 1: 写模型**

`internal/user/model.go`:
```go
package user

import "time"

const (
	StatusActive = "active"
	StatusFrozen = "frozen"

	RoleOwner = "owner"
	RoleAdmin = "admin"
)

type User struct {
	ID            uint      `gorm:"primaryKey"`
	WechatOpenID  string    `gorm:"column:wechat_openid"`
	WechatUnionID string    `gorm:"column:wechat_unionid"`
	Nickname      string
	AvatarURL     string    `gorm:"column:avatar_url"`
	Status        string
	CreditScore   int       `gorm:"column:credit_score"`
	CreatedAt     time.Time
	UpdatedAt     time.Time
	Roles         []UserRole `gorm:"foreignKey:UserID"`
}

func (User) TableName() string { return "users" }

type UserRole struct {
	ID        uint `gorm:"primaryKey"`
	UserID    uint `gorm:"column:user_id"`
	Role      string
	CreatedAt time.Time
}

func (UserRole) TableName() string { return "user_roles" }

type Vehicle struct {
	ID        uint   `gorm:"primaryKey"`
	UserID    uint   `gorm:"column:user_id"`
	PlateNo   string `gorm:"column:plate_no"`
	Note      string
	CreatedAt time.Time
}

func (Vehicle) TableName() string { return "vehicles" }

// RoleNames returns the user's role strings.
func (u *User) RoleNames() []string {
	out := make([]string, 0, len(u.Roles))
	for _, r := range u.Roles {
		out = append(out, r.Role)
	}
	return out
}

// HasRole reports whether the user has the given role.
func (u *User) HasRole(role string) bool {
	for _, r := range u.Roles {
		if r.Role == role {
			return true
		}
	}
	return false
}
```

- [ ] **Step 2: 写失败测试**

`internal/user/repository_test.go`:
```go
package user_test

import (
	"testing"

	"github.com/majh/park-link/internal/testsupport"
	"github.com/majh/park-link/internal/user"
)

func TestUserRepository_CreateFindByOpenID(t *testing.T) {
	db := testsupport.NewDB(t)
	repo := user.NewUserRepository(db)

	u := &user.User{WechatOpenID: "openid-1", Nickname: "Alice", Status: user.StatusActive, CreditScore: 100}
	if err := repo.Create(u); err != nil {
		t.Fatalf("create: %v", err)
	}
	if u.ID == 0 {
		t.Fatal("expected ID to be set")
	}

	got, err := repo.FindByOpenID("openid-1")
	if err != nil {
		t.Fatalf("find by openid: %v", err)
	}
	if got == nil || got.ID != u.ID || got.Nickname != "Alice" {
		t.Fatalf("unexpected user: %+v", got)
	}

	missing, err := repo.FindByOpenID("nope")
	if err != nil {
		t.Fatalf("find missing: %v", err)
	}
	if missing != nil {
		t.Fatalf("expected nil for missing openid, got %+v", missing)
	}
}

func TestUserRepository_RolesAndStatus(t *testing.T) {
	db := testsupport.NewDB(t)
	repo := user.NewUserRepository(db)
	u := &user.User{WechatOpenID: "o", Status: user.StatusActive, CreditScore: 100}
	if err := repo.Create(u); err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := repo.AddRole(u.ID, user.RoleAdmin); err != nil {
		t.Fatalf("add role: %v", err)
	}
	if err := repo.AddRole(u.ID, user.RoleAdmin); err != nil { // idempotent
		t.Fatalf("add role again: %v", err)
	}
	got, err := repo.FindByID(u.ID)
	if err != nil {
		t.Fatalf("find by id: %v", err)
	}
	if !got.HasRole(user.RoleAdmin) {
		t.Fatalf("expected admin role, got %v", got.RoleNames())
	}
	if err := repo.RemoveRole(u.ID, user.RoleAdmin); err != nil {
		t.Fatalf("remove role: %v", err)
	}
	got, _ = repo.FindByID(u.ID)
	if got.HasRole(user.RoleAdmin) {
		t.Fatal("expected admin role removed")
	}
	if err := repo.SetStatus(u.ID, user.StatusFrozen); err != nil {
		t.Fatalf("set status: %v", err)
	}
	got, _ = repo.FindByID(u.ID)
	if got.Status != user.StatusFrozen {
		t.Fatalf("status = %q, want frozen", got.Status)
	}
}

func TestVehicleRepository(t *testing.T) {
	db := testsupport.NewDB(t)
	urepo := user.NewUserRepository(db)
	vrepo := user.NewVehicleRepository(db)
	u := &user.User{WechatOpenID: "o", Status: user.StatusActive, CreditScore: 100}
	if err := urepo.Create(u); err != nil {
		t.Fatalf("create user: %v", err)
	}
	v := &user.Vehicle{UserID: u.ID, PlateNo: "京A12345", Note: "SUV"}
	if err := vrepo.Create(v); err != nil {
		t.Fatalf("create vehicle: %v", err)
	}
	list, err := vrepo.ListByUser(u.ID)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(list) != 1 || list[0].PlateNo != "京A12345" {
		t.Fatalf("unexpected list: %+v", list)
	}
	owned, err := vrepo.GetOwned(v.ID, u.ID)
	if err != nil {
		t.Fatalf("get owned: %v", err)
	}
	if owned == nil {
		t.Fatal("expected to find owned vehicle")
	}
	notOwned, err := vrepo.GetOwned(v.ID, u.ID+999)
	if err != nil {
		t.Fatalf("get owned (other user): %v", err)
	}
	if notOwned != nil {
		t.Fatal("expected nil when vehicle not owned by user")
	}
	if err := vrepo.Delete(v.ID, u.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	list, _ = vrepo.ListByUser(u.ID)
	if len(list) != 0 {
		t.Fatalf("expected empty after delete, got %+v", list)
	}
}
```

- [ ] **Step 3: 运行测试确认失败**

Run: `make db-up && export TEST_DATABASE_DSN='parklink:parklink@tcp(127.0.0.1:3306)/parklink?parseTime=true&loc=UTC&charset=utf8mb4' TEST_MIGRATE_DSN='mysql://parklink:parklink@tcp(127.0.0.1:3306)/parklink?multiStatements=true' && go test ./internal/user/...`
Expected: 编译失败（`user.NewUserRepository` 等未定义）。

- [ ] **Step 4: 写仓储实现**

`internal/user/repository.go`:
```go
package user

import (
	"errors"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type UserRepository struct{ db *gorm.DB }

func NewUserRepository(db *gorm.DB) *UserRepository { return &UserRepository{db: db} }

func (r *UserRepository) Create(u *User) error { return r.db.Create(u).Error }

// FindByID returns the user with roles preloaded, or nil if not found.
func (r *UserRepository) FindByID(id uint) (*User, error) {
	var u User
	err := r.db.Preload("Roles").First(&u, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

// FindByOpenID returns the user with roles preloaded, or nil if not found.
func (r *UserRepository) FindByOpenID(openID string) (*User, error) {
	var u User
	err := r.db.Preload("Roles").Where("wechat_openid = ?", openID).First(&u).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

// UpdateProfile updates the mutable profile fields.
func (r *UserRepository) UpdateProfile(id uint, nickname, avatarURL string) error {
	return r.db.Model(&User{}).Where("id = ?", id).
		Updates(map[string]any{"nickname": nickname, "avatar_url": avatarURL}).Error
}

func (r *UserRepository) SetStatus(id uint, status string) error {
	return r.db.Model(&User{}).Where("id = ?", id).Update("status", status).Error
}

// AddRole grants a role; it is idempotent thanks to the unique key.
func (r *UserRepository) AddRole(userID uint, role string) error {
	return r.db.Clauses(clause.OnConflict{DoNothing: true}).
		Create(&UserRole{UserID: userID, Role: role}).Error
}

func (r *UserRepository) RemoveRole(userID uint, role string) error {
	return r.db.Where("user_id = ? AND role = ?", userID, role).Delete(&UserRole{}).Error
}

// Search returns up to `limit` users whose nickname contains `q` (q="" => all).
func (r *UserRepository) Search(q string, limit int) ([]User, error) {
	var out []User
	tx := r.db.Preload("Roles").Order("id DESC").Limit(limit)
	if q != "" {
		tx = tx.Where("nickname LIKE ?", "%"+q+"%")
	}
	return out, tx.Find(&out).Error
}

type VehicleRepository struct{ db *gorm.DB }

func NewVehicleRepository(db *gorm.DB) *VehicleRepository { return &VehicleRepository{db: db} }

func (r *VehicleRepository) Create(v *Vehicle) error { return r.db.Create(v).Error }

func (r *VehicleRepository) ListByUser(userID uint) ([]Vehicle, error) {
	var out []Vehicle
	return out, r.db.Where("user_id = ?", userID).Order("id DESC").Find(&out).Error
}

// GetOwned returns the vehicle if it belongs to userID, else nil.
func (r *VehicleRepository) GetOwned(id, userID uint) (*Vehicle, error) {
	var v Vehicle
	err := r.db.Where("id = ? AND user_id = ?", id, userID).First(&v).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &v, nil
}

func (r *VehicleRepository) Delete(id, userID uint) error {
	return r.db.Where("id = ? AND user_id = ?", id, userID).Delete(&Vehicle{}).Error
}
```

- [ ] **Step 5: 运行测试确认通过**

Run: `go test ./internal/user/...`
Expected: PASS（DB 测试已设置环境变量）。

- [ ] **Step 6: 提交**

```bash
git add internal/user/model.go internal/user/repository.go internal/user/repository_test.go
git commit -m "feat: user domain models and repositories with tests"
```

---

## Task 12: 用户领域 — 服务层（TDD）

**Files:**
- Create: `internal/user/service.go`
- Test: `internal/user/service_test.go`

服务方法：
- `WechatLogin(ctx, code) (*User, string token, error)` — 用 WechatClient 换 openid；存在则更新昵称/头像，不存在则建账号（CreditScore 来自配置 base score，这里参数传入）；frozen 用户拒登（返回 403 APIError）；签发 JWT。
- `GetByID(id) (*User, error)`
- `UpdateProfile(id, nickname, avatarURL) (*User, error)` — 空字符串表示不改该字段。
- `AddVehicle(userID, plateNo, note) (*Vehicle, error)` — plateNo 必填，重复返回 409。
- `ListVehicles(userID) ([]Vehicle, error)`
- `DeleteVehicle(id, userID) error` — 不属于该用户返回 404。
- `GrantRole(targetID, role) error` / `RevokeRole(targetID, role) error` — role 仅允许 `owner`/`admin`，目标不存在返回 404。
- `SetStatus(targetID, status) error` — status 仅允许 `active`/`frozen`。
- `Search(q, limit) ([]User, error)`

- [ ] **Step 1: 写失败测试**

`internal/user/service_test.go`:
```go
package user_test

import (
	"context"
	"testing"
	"time"

	pjwt "github.com/majh/park-link/internal/platform/jwt"
	"github.com/majh/park-link/internal/platform/wechat"
	"github.com/majh/park-link/internal/testsupport"
	"github.com/majh/park-link/internal/user"
)

func newService(t *testing.T) *user.Service {
	t.Helper()
	db := testsupport.NewDB(t)
	return user.NewService(
		user.NewUserRepository(db),
		user.NewVehicleRepository(db),
		wechat.NewStubClient(),
		pjwt.NewManager("test-secret", time.Hour),
		100, // base credit score
	)
}

func TestWechatLogin_CreatesThenReuses(t *testing.T) {
	svc := newService(t)
	u1, tok1, err := svc.WechatLogin(context.Background(), "alice")
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	if tok1 == "" || u1.ID == 0 || u1.WechatOpenID != "stub-openid-alice" {
		t.Fatalf("unexpected: %+v tok=%q", u1, tok1)
	}
	if u1.CreditScore != 100 {
		t.Fatalf("credit = %d, want 100", u1.CreditScore)
	}
	u2, _, err := svc.WechatLogin(context.Background(), "alice")
	if err != nil {
		t.Fatalf("login again: %v", err)
	}
	if u2.ID != u1.ID {
		t.Fatalf("expected same user, got %d vs %d", u2.ID, u1.ID)
	}
}

func TestWechatLogin_RejectsFrozen(t *testing.T) {
	svc := newService(t)
	u, _, _ := svc.WechatLogin(context.Background(), "bob")
	if err := svc.SetStatus(u.ID, user.StatusFrozen); err != nil {
		t.Fatalf("freeze: %v", err)
	}
	if _, _, err := svc.WechatLogin(context.Background(), "bob"); err == nil {
		t.Fatal("expected login to fail for frozen user")
	}
}

func TestWechatLogin_RejectsEmptyCode(t *testing.T) {
	svc := newService(t)
	if _, _, err := svc.WechatLogin(context.Background(), ""); err == nil {
		t.Fatal("expected error for empty code")
	}
}

func TestVehicleLifecycle(t *testing.T) {
	svc := newService(t)
	u, _, _ := svc.WechatLogin(context.Background(), "carl")
	v, err := svc.AddVehicle(u.ID, "京A88888", "")
	if err != nil {
		t.Fatalf("add vehicle: %v", err)
	}
	if _, err := svc.AddVehicle(u.ID, "京A88888", ""); err == nil {
		t.Fatal("expected duplicate plate to fail")
	}
	if _, err := svc.AddVehicle(u.ID, "", ""); err == nil {
		t.Fatal("expected empty plate to fail")
	}
	list, _ := svc.ListVehicles(u.ID)
	if len(list) != 1 {
		t.Fatalf("expected 1 vehicle, got %d", len(list))
	}
	// deleting someone else's vehicle id -> 404
	if err := svc.DeleteVehicle(v.ID, u.ID+999); err == nil {
		t.Fatal("expected delete to fail for non-owner")
	}
	if err := svc.DeleteVehicle(v.ID, u.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
}

func TestRoleAndStatusAdmin(t *testing.T) {
	svc := newService(t)
	u, _, _ := svc.WechatLogin(context.Background(), "dora")
	if err := svc.GrantRole(u.ID, user.RoleOwner); err != nil {
		t.Fatalf("grant: %v", err)
	}
	if err := svc.GrantRole(u.ID, "superuser"); err == nil {
		t.Fatal("expected invalid role to be rejected")
	}
	if err := svc.GrantRole(u.ID+999, user.RoleOwner); err == nil {
		t.Fatal("expected grant on missing user to fail")
	}
	got, _ := svc.GetByID(u.ID)
	if !got.HasRole(user.RoleOwner) {
		t.Fatal("expected owner role")
	}
	if err := svc.RevokeRole(u.ID, user.RoleOwner); err != nil {
		t.Fatalf("revoke: %v", err)
	}
	if err := svc.SetStatus(u.ID, "weird"); err == nil {
		t.Fatal("expected invalid status to be rejected")
	}
}
```

- [ ] **Step 2: 运行测试确认失败**

Run: `go test ./internal/user/...`
Expected: 编译失败（`user.NewService` 未定义）。

- [ ] **Step 3: 写服务实现**

`internal/user/service.go`:
```go
package user

import (
	"context"

	"github.com/majh/park-link/internal/platform/httpx"
	pjwt "github.com/majh/park-link/internal/platform/jwt"
	"github.com/majh/park-link/internal/platform/wechat"
)

type Service struct {
	users     *UserRepository
	vehicles  *VehicleRepository
	wechat    wechat.Client
	jwt       *pjwt.Manager
	baseScore int
}

func NewService(users *UserRepository, vehicles *VehicleRepository, wc wechat.Client, jm *pjwt.Manager, baseScore int) *Service {
	return &Service{users: users, vehicles: vehicles, wechat: wc, jwt: jm, baseScore: baseScore}
}

// WechatLogin exchanges an OAuth code for a WeChat profile, finds or creates the
// matching user, refreshes the profile, rejects frozen accounts, and returns the
// user plus a signed JWT.
func (s *Service) WechatLogin(ctx context.Context, code string) (*User, string, error) {
	if code == "" {
		return nil, "", httpx.BadRequest("invalid_code", "code is required")
	}
	info, err := s.wechat.ExchangeCode(ctx, code)
	if err != nil {
		return nil, "", httpx.Unauthorized("wechat_auth_failed", "WeChat authorization failed")
	}
	u, err := s.users.FindByOpenID(info.OpenID)
	if err != nil {
		return nil, "", err
	}
	if u == nil {
		u = &User{
			WechatOpenID:  info.OpenID,
			WechatUnionID: info.UnionID,
			Nickname:      info.Nickname,
			AvatarURL:     info.AvatarURL,
			Status:        StatusActive,
			CreditScore:   s.baseScore,
		}
		if err := s.users.Create(u); err != nil {
			return nil, "", err
		}
	} else {
		if u.Status == StatusFrozen {
			return nil, "", httpx.Forbidden("account_frozen", "account is frozen")
		}
		if err := s.users.UpdateProfile(u.ID, info.Nickname, info.AvatarURL); err != nil {
			return nil, "", err
		}
		u.Nickname, u.AvatarURL = info.Nickname, info.AvatarURL
	}
	token, err := s.jwt.Issue(u.ID)
	if err != nil {
		return nil, "", err
	}
	return u, token, nil
}

func (s *Service) GetByID(id uint) (*User, error) {
	u, err := s.users.FindByID(id)
	if err != nil {
		return nil, err
	}
	if u == nil {
		return nil, httpx.NotFound("user_not_found", "user not found")
	}
	return u, nil
}

func (s *Service) UpdateProfile(id uint, nickname, avatarURL string) (*User, error) {
	cur, err := s.GetByID(id)
	if err != nil {
		return nil, err
	}
	if nickname == "" {
		nickname = cur.Nickname
	}
	if avatarURL == "" {
		avatarURL = cur.AvatarURL
	}
	if err := s.users.UpdateProfile(id, nickname, avatarURL); err != nil {
		return nil, err
	}
	return s.GetByID(id)
}

func (s *Service) AddVehicle(userID uint, plateNo, note string) (*Vehicle, error) {
	if plateNo == "" {
		return nil, httpx.BadRequest("invalid_plate", "plate_no is required")
	}
	existing, err := s.vehicles.ListByUser(userID)
	if err != nil {
		return nil, err
	}
	for _, v := range existing {
		if v.PlateNo == plateNo {
			return nil, httpx.Conflict("duplicate_plate", "vehicle already registered")
		}
	}
	v := &Vehicle{UserID: userID, PlateNo: plateNo, Note: note}
	if err := s.vehicles.Create(v); err != nil {
		return nil, err
	}
	return v, nil
}

func (s *Service) ListVehicles(userID uint) ([]Vehicle, error) { return s.vehicles.ListByUser(userID) }

func (s *Service) DeleteVehicle(id, userID uint) error {
	owned, err := s.vehicles.GetOwned(id, userID)
	if err != nil {
		return err
	}
	if owned == nil {
		return httpx.NotFound("vehicle_not_found", "vehicle not found")
	}
	return s.vehicles.Delete(id, userID)
}

func validRole(role string) bool   { return role == RoleOwner || role == RoleAdmin }
func validStatus(s string) bool    { return s == StatusActive || s == StatusFrozen }

func (s *Service) GrantRole(targetID uint, role string) error {
	if !validRole(role) {
		return httpx.BadRequest("invalid_role", "role must be owner or admin")
	}
	if _, err := s.GetByID(targetID); err != nil {
		return err
	}
	return s.users.AddRole(targetID, role)
}

func (s *Service) RevokeRole(targetID uint, role string) error {
	if !validRole(role) {
		return httpx.BadRequest("invalid_role", "role must be owner or admin")
	}
	if _, err := s.GetByID(targetID); err != nil {
		return err
	}
	return s.users.RemoveRole(targetID, role)
}

func (s *Service) SetStatus(targetID uint, status string) error {
	if !validStatus(status) {
		return httpx.BadRequest("invalid_status", "status must be active or frozen")
	}
	if _, err := s.GetByID(targetID); err != nil {
		return err
	}
	return s.users.SetStatus(targetID, status)
}

func (s *Service) Search(q string, limit int) ([]User, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	return s.users.Search(q, limit)
}

// EnsureAdmin creates the user for openID if needed and grants the admin role.
// Used for bootstrapping the first administrator at startup.
func (s *Service) EnsureAdmin(openID string) error {
	if openID == "" {
		return nil
	}
	u, err := s.users.FindByOpenID(openID)
	if err != nil {
		return err
	}
	if u == nil {
		u = &User{WechatOpenID: openID, Status: StatusActive, CreditScore: s.baseScore, Nickname: "管理员"}
		if err := s.users.Create(u); err != nil {
			return err
		}
	}
	return s.users.AddRole(u.ID, RoleAdmin)
}
```

- [ ] **Step 4: 运行测试确认通过**

Run: `go test ./internal/user/...`
Expected: PASS。

- [ ] **Step 5: 提交**

```bash
git add internal/user/service.go internal/user/service_test.go
git commit -m "feat: user service with tests"
```

---

## Task 13: 鉴权中间件

**Files:**
- Create: `internal/platform/middleware/auth.go`

约定：`RequireAuth` 解析 `Authorization: Bearer <jwt>` → 用 jwt.Manager 拿 userID → 加载用户（带 roles）→ 若 frozen 则 403 → 把 `*user.User` 存进 `c.Set("currentUser", u)`。`RequireRole(role)` 取 `currentUser` 并校验角色。提供 `CurrentUser(c)` 辅助取出。

- [ ] **Step 1: 写实现**

`internal/platform/middleware/auth.go`:
```go
package middleware

import (
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/majh/park-link/internal/platform/httpx"
	pjwt "github.com/majh/park-link/internal/platform/jwt"
	"github.com/majh/park-link/internal/user"
)

const currentUserKey = "currentUser"

// Auth bundles the dependencies needed to authenticate requests.
type Auth struct {
	jwt   *pjwt.Manager
	users *user.UserRepository
}

func NewAuth(jm *pjwt.Manager, users *user.UserRepository) *Auth {
	return &Auth{jwt: jm, users: users}
}

// RequireAuth rejects requests without a valid bearer token or for frozen users,
// and stores the loaded *user.User in the context.
func (a *Auth) RequireAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		h := c.GetHeader("Authorization")
		const prefix = "Bearer "
		if !strings.HasPrefix(h, prefix) {
			httpx.Error(c, httpx.Unauthorized("missing_token", "missing bearer token"))
			c.Abort()
			return
		}
		uid, err := a.jwt.Parse(strings.TrimPrefix(h, prefix))
		if err != nil {
			httpx.Error(c, httpx.Unauthorized("invalid_token", "invalid or expired token"))
			c.Abort()
			return
		}
		u, err := a.users.FindByID(uid)
		if err != nil {
			httpx.Error(c, err)
			c.Abort()
			return
		}
		if u == nil {
			httpx.Error(c, httpx.Unauthorized("invalid_token", "user not found"))
			c.Abort()
			return
		}
		if u.Status == user.StatusFrozen {
			httpx.Error(c, httpx.Forbidden("account_frozen", "account is frozen"))
			c.Abort()
			return
		}
		c.Set(currentUserKey, u)
		c.Next()
	}
}

// RequireRole must be chained after RequireAuth.
func (a *Auth) RequireRole(role string) gin.HandlerFunc {
	return func(c *gin.Context) {
		u := CurrentUser(c)
		if u == nil || !u.HasRole(role) {
			httpx.Error(c, httpx.Forbidden("forbidden", "insufficient permissions"))
			c.Abort()
			return
		}
		c.Next()
	}
}

// CurrentUser returns the authenticated user, or nil if RequireAuth did not run.
func CurrentUser(c *gin.Context) *user.User {
	v, ok := c.Get(currentUserKey)
	if !ok {
		return nil
	}
	u, _ := v.(*user.User)
	return u
}
```

- [ ] **Step 2: 构建并提交**

Run: `go build ./...`
Expected: 成功。
```bash
git add internal/platform/middleware/
git commit -m "feat: auth and role middleware"
```

---

## Task 14: 用户领域 — HTTP handlers 与路由

**Files:**
- Create: `internal/user/handler.go`

DTO 与端点：
- `POST /api/auth/wechat/login`  body `{"code":"..."}` → 200 `{data:{token, user}}`
- `GET  /api/me`                 → 200 `{data: userView}`
- `PATCH /api/me`                body `{"nickname":"...","avatar_url":"..."}` → 200 `{data: userView}`
- `GET  /api/me/vehicles`        → 200 `{data: [vehicleView]}`
- `POST /api/me/vehicles`        body `{"plate_no":"...","note":"..."}` → 201 `{data: vehicleView}`
- `DELETE /api/me/vehicles/:id`  → 204
- `GET  /api/admin/users`        query `?q=` → 200 `{data: [userView]}`  (admin)
- `POST /api/admin/users/:id/roles`        body `{"role":"owner"}` → 204  (admin)
- `DELETE /api/admin/users/:id/roles/:role` → 204  (admin)
- `POST /api/admin/users/:id/status`        body `{"status":"frozen"}` → 204  (admin)

`userView`: `{id, nickname, avatar_url, status, credit_score, roles:[...]}`. `vehicleView`: `{id, plate_no, note}`.

- [ ] **Step 1: 写 handler**

`internal/user/handler.go`:
```go
package user

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/majh/park-link/internal/platform/httpx"
	"github.com/majh/park-link/internal/platform/middleware"
)

type Handler struct {
	svc  *Service
	auth *middleware.Auth
}

func NewHandler(svc *Service, auth *middleware.Auth) *Handler { return &Handler{svc: svc, auth: auth} }

type userView struct {
	ID          uint     `json:"id"`
	Nickname    string   `json:"nickname"`
	AvatarURL   string   `json:"avatar_url"`
	Status      string   `json:"status"`
	CreditScore int      `json:"credit_score"`
	Roles       []string `json:"roles"`
}

func toUserView(u *User) userView {
	return userView{ID: u.ID, Nickname: u.Nickname, AvatarURL: u.AvatarURL, Status: u.Status, CreditScore: u.CreditScore, Roles: u.RoleNames()}
}

type vehicleView struct {
	ID      uint   `json:"id"`
	PlateNo string `json:"plate_no"`
	Note    string `json:"note"`
}

func toVehicleView(v *Vehicle) vehicleView { return vehicleView{ID: v.ID, PlateNo: v.PlateNo, Note: v.Note} }

// RegisterRoutes wires all user-related endpoints under the given router group.
func (h *Handler) RegisterRoutes(r *gin.RouterGroup) {
	r.POST("/auth/wechat/login", h.wechatLogin)

	me := r.Group("/me", h.auth.RequireAuth())
	me.GET("", h.getMe)
	me.PATCH("", h.updateMe)
	me.GET("/vehicles", h.listVehicles)
	me.POST("/vehicles", h.addVehicle)
	me.DELETE("/vehicles/:id", h.deleteVehicle)

	admin := r.Group("/admin", h.auth.RequireAuth(), h.auth.RequireRole(RoleAdmin))
	admin.GET("/users", h.searchUsers)
	admin.POST("/users/:id/roles", h.grantRole)
	admin.DELETE("/users/:id/roles/:role", h.revokeRole)
	admin.POST("/users/:id/status", h.setStatus)
}

func (h *Handler) wechatLogin(c *gin.Context) {
	var req struct {
		Code string `json:"code"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Error(c, httpx.BadRequest("invalid_body", "invalid request body"))
		return
	}
	u, token, err := h.svc.WechatLogin(c.Request.Context(), req.Code)
	if err != nil {
		httpx.Error(c, err)
		return
	}
	httpx.Respond(c, gin.H{"token": token, "user": toUserView(u)})
}

func (h *Handler) getMe(c *gin.Context) {
	u := middleware.CurrentUser(c)
	httpx.Respond(c, toUserView(u))
}

func (h *Handler) updateMe(c *gin.Context) {
	var req struct {
		Nickname  string `json:"nickname"`
		AvatarURL string `json:"avatar_url"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Error(c, httpx.BadRequest("invalid_body", "invalid request body"))
		return
	}
	u, err := h.svc.UpdateProfile(middleware.CurrentUser(c).ID, req.Nickname, req.AvatarURL)
	if err != nil {
		httpx.Error(c, err)
		return
	}
	httpx.Respond(c, toUserView(u))
}

func (h *Handler) listVehicles(c *gin.Context) {
	list, err := h.svc.ListVehicles(middleware.CurrentUser(c).ID)
	if err != nil {
		httpx.Error(c, err)
		return
	}
	views := make([]vehicleView, 0, len(list))
	for i := range list {
		views = append(views, toVehicleView(&list[i]))
	}
	httpx.Respond(c, views)
}

func (h *Handler) addVehicle(c *gin.Context) {
	var req struct {
		PlateNo string `json:"plate_no"`
		Note    string `json:"note"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Error(c, httpx.BadRequest("invalid_body", "invalid request body"))
		return
	}
	v, err := h.svc.AddVehicle(middleware.CurrentUser(c).ID, req.PlateNo, req.Note)
	if err != nil {
		httpx.Error(c, err)
		return
	}
	httpx.Created(c, toVehicleView(v))
}

func (h *Handler) deleteVehicle(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		httpx.Error(c, httpx.BadRequest("invalid_id", "invalid vehicle id"))
		return
	}
	if err := h.svc.DeleteVehicle(uint(id), middleware.CurrentUser(c).ID); err != nil {
		httpx.Error(c, err)
		return
	}
	httpx.NoContent(c)
}

func (h *Handler) searchUsers(c *gin.Context) {
	list, err := h.svc.Search(c.Query("q"), 50)
	if err != nil {
		httpx.Error(c, err)
		return
	}
	views := make([]userView, 0, len(list))
	for i := range list {
		views = append(views, toUserView(&list[i]))
	}
	httpx.Respond(c, views)
}

func parsePathID(c *gin.Context) (uint, bool) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		httpx.Error(c, httpx.BadRequest("invalid_id", "invalid user id"))
		return 0, false
	}
	return uint(id), true
}

func (h *Handler) grantRole(c *gin.Context) {
	id, ok := parsePathID(c)
	if !ok {
		return
	}
	var req struct {
		Role string `json:"role"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Error(c, httpx.BadRequest("invalid_body", "invalid request body"))
		return
	}
	if err := h.svc.GrantRole(id, req.Role); err != nil {
		httpx.Error(c, err)
		return
	}
	httpx.NoContent(c)
}

func (h *Handler) revokeRole(c *gin.Context) {
	id, ok := parsePathID(c)
	if !ok {
		return
	}
	if err := h.svc.RevokeRole(id, c.Param("role")); err != nil {
		httpx.Error(c, err)
		return
	}
	httpx.NoContent(c)
}

func (h *Handler) setStatus(c *gin.Context) {
	id, ok := parsePathID(c)
	if !ok {
		return
	}
	var req struct {
		Status string `json:"status"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Error(c, httpx.BadRequest("invalid_body", "invalid request body"))
		return
	}
	if err := h.svc.SetStatus(id, req.Status); err != nil {
		httpx.Error(c, err)
		return
	}
	httpx.NoContent(c)
}
```

- [ ] **Step 2: 构建并提交**

Run: `go build ./...`
Expected: 成功。
```bash
git add internal/user/handler.go
git commit -m "feat: user http handlers and routes"
```

---

## Task 15: 路由器组装（internal/server）

**Files:**
- Create: `internal/server/router.go`

- [ ] **Step 1: 写 router**

`internal/server/router.go`:
```go
package server

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/majh/park-link/internal/platform/middleware"
	"github.com/majh/park-link/internal/user"
)

// Deps holds everything the router needs. Future plans add more handlers here.
type Deps struct {
	Auth        *middleware.Auth
	UserHandler *user.Handler
}

// New builds the Gin engine with all routes registered.
func New(d Deps) *gin.Engine {
	r := gin.New()
	r.Use(gin.Recovery())

	r.GET("/healthz", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"status": "ok"}) })

	api := r.Group("/api")
	d.UserHandler.RegisterRoutes(api)
	return r
}
```

- [ ] **Step 2: 构建并提交**

Run: `go build ./...`
Expected: 成功。
```bash
git add internal/server/router.go
git commit -m "feat: router assembly"
```

---

## Task 16: HTTP 集成测试

**Files:**
- Test: `internal/server/router_test.go`

- [ ] **Step 1: 写测试**

`internal/server/router_test.go`:
```go
package server_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/majh/park-link/internal/platform/middleware"
	pjwt "github.com/majh/park-link/internal/platform/jwt"
	"github.com/majh/park-link/internal/platform/wechat"
	"github.com/majh/park-link/internal/server"
	"github.com/majh/park-link/internal/testsupport"
	"github.com/majh/park-link/internal/user"
)

func newTestServer(t *testing.T) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	db := testsupport.NewDB(t)
	userRepo := user.NewUserRepository(db)
	jm := pjwt.NewManager("test-secret", time.Hour)
	svc := user.NewService(userRepo, user.NewVehicleRepository(db), wechat.NewStubClient(), jm, 100)
	auth := middleware.NewAuth(jm, userRepo)
	return server.New(server.Deps{Auth: auth, UserHandler: user.NewHandler(svc, auth)})
}

func doJSON(t *testing.T, r http.Handler, method, path, token string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func loginAs(t *testing.T, r http.Handler, code string) (token string, userID uint) {
	t.Helper()
	w := doJSON(t, r, http.MethodPost, "/api/auth/wechat/login", "", map[string]string{"code": code})
	if w.Code != http.StatusOK {
		t.Fatalf("login %s: status %d body %s", code, w.Code, w.Body.String())
	}
	var resp struct {
		Data struct {
			Token string `json:"token"`
			User  struct {
				ID uint `json:"id"`
			} `json:"user"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode login: %v", err)
	}
	return resp.Data.Token, resp.Data.User.ID
}

func TestHealthz(t *testing.T) {
	r := newTestServer(t)
	w := doJSON(t, r, http.MethodGet, "/healthz", "", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("status %d", w.Code)
	}
}

func TestLoginThenGetMe(t *testing.T) {
	r := newTestServer(t)
	token, _ := loginAs(t, r, "alice")
	w := doJSON(t, r, http.MethodGet, "/api/me", token, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("me: status %d body %s", w.Code, w.Body.String())
	}
	// no token -> 401
	w = doJSON(t, r, http.MethodGet, "/api/me", "", nil)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("me without token: status %d", w.Code)
	}
}

func TestVehicleEndpoints(t *testing.T) {
	r := newTestServer(t)
	token, _ := loginAs(t, r, "bob")
	w := doJSON(t, r, http.MethodPost, "/api/me/vehicles", token, map[string]string{"plate_no": "京A11111"})
	if w.Code != http.StatusCreated {
		t.Fatalf("add vehicle: status %d body %s", w.Code, w.Body.String())
	}
	var created struct {
		Data struct {
			ID uint `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &created)

	w = doJSON(t, r, http.MethodGet, "/api/me/vehicles", token, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("list vehicles: status %d", w.Code)
	}

	// duplicate plate -> 409
	w = doJSON(t, r, http.MethodPost, "/api/me/vehicles", token, map[string]string{"plate_no": "京A11111"})
	if w.Code != http.StatusConflict {
		t.Fatalf("duplicate: status %d", w.Code)
	}

	w = doJSON(t, r, http.MethodDelete, "/api/me/vehicles/"+strconv.FormatUint(uint64(created.Data.ID), 10), token, nil)
	if w.Code != http.StatusNoContent {
		t.Fatalf("delete: status %d", w.Code)
	}
}

func TestAdminGuardNonAdmin(t *testing.T) {
	r := newTestServer(t)
	token, _ := loginAs(t, r, "carl")
	w := doJSON(t, r, http.MethodGet, "/api/admin/users", token, nil)
	if w.Code != http.StatusForbidden {
		t.Fatalf("non-admin admin route: status %d", w.Code)
	}
}

func TestAdminUserManagement(t *testing.T) {
	gin.SetMode(gin.TestMode)
	db := testsupport.NewDB(t)
	userRepo := user.NewUserRepository(db)
	jm := pjwt.NewManager("test-secret", time.Hour)
	svc := user.NewService(userRepo, user.NewVehicleRepository(db), wechat.NewStubClient(), jm, 100)
	auth := middleware.NewAuth(jm, userRepo)
	r := server.New(server.Deps{Auth: auth, UserHandler: user.NewHandler(svc, auth)})

	// bootstrap an admin
	if err := svc.EnsureAdmin("stub-openid-admin"); err != nil {
		t.Fatalf("ensure admin: %v", err)
	}
	adminToken, _ := loginAs(t, r, "admin") // openid stub-openid-admin
	// a target user
	_, targetID := loginAs(t, r, "target")

	w := doJSON(t, r, http.MethodPost, "/api/admin/users/"+strconv.FormatUint(uint64(targetID), 10)+"/roles", adminToken, map[string]string{"role": "owner"})
	if w.Code != http.StatusNoContent {
		t.Fatalf("grant role: status %d body %s", w.Code, w.Body.String())
	}
	w = doJSON(t, r, http.MethodPost, "/api/admin/users/"+strconv.FormatUint(uint64(targetID), 10)+"/status", adminToken, map[string]string{"status": "frozen"})
	if w.Code != http.StatusNoContent {
		t.Fatalf("freeze: status %d", w.Code)
	}
	// frozen user can no longer log in
	w = doJSON(t, r, http.MethodPost, "/api/auth/wechat/login", "", map[string]string{"code": "target"})
	if w.Code != http.StatusForbidden {
		t.Fatalf("frozen login: status %d", w.Code)
	}
	w = doJSON(t, r, http.MethodGet, "/api/admin/users?q=", adminToken, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("search users: status %d", w.Code)
	}
}

```

- [ ] **Step 2: 运行全部测试**

Run: `go test ./...`
Expected: PASS（DB 测试需 `TEST_DATABASE_DSN`/`TEST_MIGRATE_DSN` 已 export；否则相关用例 Skip）。

- [ ] **Step 3: 提交**

```bash
git add internal/server/router_test.go
git commit -m "test: http integration tests for auth, vehicles, admin"
```

---

## Task 17: main 装配与启动

**Files:**
- Create: `cmd/server/main.go`

- [ ] **Step 1: 写 main**

`cmd/server/main.go`:
```go
package main

import (
	"log/slog"
	"os"

	"github.com/majh/park-link/internal/platform/config"
	"github.com/majh/park-link/internal/platform/database"
	pjwt "github.com/majh/park-link/internal/platform/jwt"
	"github.com/majh/park-link/internal/platform/middleware"
	"github.com/majh/park-link/internal/platform/notify"
	"github.com/majh/park-link/internal/platform/wechat"
	"github.com/majh/park-link/internal/server"
	"github.com/majh/park-link/internal/user"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	cfg, err := config.Load()
	if err != nil {
		logger.Error("config", "err", err)
		os.Exit(1)
	}

	if err := database.Migrate(cfg.MigrateDSN); err != nil {
		logger.Error("migrate", "err", err)
		os.Exit(1)
	}
	db, err := database.Open(cfg.DatabaseDSN)
	if err != nil {
		logger.Error("db open", "err", err)
		os.Exit(1)
	}

	var wc wechat.Client
	if cfg.WechatStub {
		wc = wechat.NewStubClient()
	} else {
		wc = wechat.NewHTTPClient(cfg.WechatAppID, cfg.WechatAppSecret)
	}
	_ = notify.NewLogNotifier(logger) // wired into services in later plans

	jm := pjwt.NewManager(cfg.JWTSecret, cfg.JWTTTL)
	userRepo := user.NewUserRepository(db)
	userSvc := user.NewService(userRepo, user.NewVehicleRepository(db), wc, jm, 100)

	if err := userSvc.EnsureAdmin(cfg.BootstrapAdminOpenID); err != nil {
		logger.Error("bootstrap admin", "err", err)
		os.Exit(1)
	}

	auth := middleware.NewAuth(jm, userRepo)
	engine := server.New(server.Deps{Auth: auth, UserHandler: user.NewHandler(userSvc, auth)})

	logger.Info("listening", "addr", cfg.HTTPAddr)
	if err := engine.Run(cfg.HTTPAddr); err != nil {
		logger.Error("server exited", "err", err)
		os.Exit(1)
	}
}
```

- [ ] **Step 2: 构建、冒烟运行、提交**

Run:
```bash
go build ./...
make db-up
set -a; source .env.example; set +a
go run ./cmd/server &
SERVER_PID=$!
sleep 2
curl -s localhost:8080/healthz
curl -s -X POST localhost:8080/api/auth/wechat/login -H 'Content-Type: application/json' -d '{"code":"alice"}'
kill $SERVER_PID
```
Expected: `/healthz` 返回 `{"status":"ok"}`；登录返回 `{"data":{"token":"...","user":{...}}}`。
```bash
git add cmd/server/main.go
git commit -m "feat: wire up and start the server"
```

---

## Task 18: README 与本地开发说明

**Files:**
- Create: `README.md`

- [ ] **Step 1: 写 README**

`README.md`:
```markdown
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
```

- [ ] **Step 2: 提交**

```bash
git add README.md
git commit -m "docs: README with local dev and test instructions"
```

---

## 完成标准

- `go build ./...` 通过。
- `make test`（已 export `TEST_*` DSN）全绿；未 export 时非 DB 测试通过、DB 测试 Skip。
- 本地起服务后：`/healthz` OK；`code=admin` 登录拿到带 `admin` 角色的用户；普通用户可增删车辆、改昵称；普通用户访问 `/api/admin/*` 得 403；管理员可授予角色 / 冻结用户；被冻结用户无法再登录。
- 所有改动已分多次提交。

---

## 自检备注（写计划时已核对）

- 类型一致性：`user.Service`/`user.Handler`/`middleware.Auth`/`server.Deps` 的构造函数签名在 Task 12/13/14/15 与 Task 16/17 的调用处一致；`UserRepository` 方法名（`FindByID`/`FindByOpenID`/`AddRole`/`RemoveRole`/`SetStatus`/`UpdateProfile`/`Search`）在仓储、服务、中间件间一致；测试里统一用 `strconv.FormatUint(uint64(id), 10)` 拼路径，无占位 helper。
- golang-migrate 的 MySQL 驱动需要 `multiStatements=true`（迁移文件含多条语句），已在 `MIGRATE_DSN` 与 `.env.example` 中体现。
- 时间统一 UTC：DSN 带 `loc=UTC&parseTime=true`。
```
