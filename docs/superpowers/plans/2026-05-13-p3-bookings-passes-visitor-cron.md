# P3 — 订单 + 通行凭证 + 访客链接 + 定时任务 实现计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 在 P1+P2 基础上加入下单全流程：租客对可租车位下单（命中规则后按 `auto` 直接成交 / 按 `approval` 走业主审批），业主审批/拒绝，租客（或物业）取消，保安凭通行凭证标记进/出场；业主为名下车位生成访客链接，访客免登录填车牌拿一次性凭证；以及一个进程内定时任务：标记超时、未到、过期凭证、即将到期提醒。

**Architecture:** 沿用模块化单体 + 三层。新增 `internal/booking` 领域包（import `internal/spot`、`internal/user`、`internal/platform/{httpx,notify}`；无包环——`spot`/`user` 不 import `booking`）。计费拆成纯函数（`internal/booking/pricing.go`，无 DB 单测）。定时任务：服务层暴露幂等的 sweep 方法（`RunOverdueSweep(now)` 等），新增 `internal/platform/cron` 一个极简调度器在 goroutine 里按固定间隔调它们；测试直接调 sweep 方法。金额一律 `int64` 分；时间存 UTC；API 时刻用 RFC3339。

**Tech Stack:** 同前（Go + Gin + GORM + MySQL + golang-migrate）。新增标准库 `crypto/rand`（生成凭证码/链接 token）。无第三方新依赖。

前置（P1+P2 已合入 main）：`internal/platform/{config,database,jwt,wechat,notify,httpx,middleware}`、`internal/testsupport`、`internal/user`（`UserRepository`：`FindByID` 等；`VehicleRepository`：`GetOwned(id,userID)(*Vehicle,error)`、`ListByUser`；`Vehicle{ID,UserID,PlateNo,Note}`；常量 `RoleAdmin`/`RoleOwner`/`StatusActive`）、`internal/spot`（`SpotRepository`：`FindByID(id)(*ParkingSpot,error)`、`ListConfirmedActive` 等；`RuleRepository`：`ListActiveBySpot(spotID)([]AvailabilityRule,error)`、`FindByID`；`ParkingSpot{ID,Code,Area,OwnerUserID,OwnershipStatus,Status,...}`；`AvailabilityRule{ID,SpotID,Kind,Weekday,StartMinute,EndMinute,StartAt,EndAt,DealMode,Unit,PriceCents,EffectiveFrom,EffectiveTo,Status}`；常量 `OwnershipConfirmed`/`SpotActive`/`DealAuto`/`DealApproval`/`UnitHour`/`UnitDay`/`UnitMonth`/`RuleWeekly`/`RuleOneOff`；纯函数 `spot.RuleCovers(rule, from, to) bool`）、`internal/server`（`Deps{Auth,UserHandler,SpotHandler}` + `New(Deps)`）、`cmd/server/main.go`、`middleware`（`NewAuth(jm, finder)`，`finder = func(uint)(AuthUser,error)`，`RequireAuth()`/`RequireRole(string)`，导出常量 `CurrentUserKey`，`AuthUser` 接口）、`httpx`（`BadRequest/Unauthorized/Forbidden/NotFound/Conflict(code,msg) *APIError` + `Respond/Created/NoContent/Error`）、`notify`（`Message{UserID uint; Template string; Data map[string]string; Link string}`、`Notifier` 接口 `Send(ctx,Message)error`、`LogNotifier`/`NewLogNotifier(*slog.Logger)`）。

约定（同前）：本地 MySQL `127.0.0.1:3306`，db/user/pass = `parklink`；DB 测试前 export `TEST_DATABASE_DSN='parklink:parklink@tcp(127.0.0.1:3306)/parklink?parseTime=true&loc=UTC&charset=utf8mb4'`、`TEST_MIGRATE_DSN='mysql://parklink:parklink@tcp(127.0.0.1:3306)/parklink?multiStatements=true'`；测试套件共用同一库，必须串行（`make test` 已是 `-p 1 -count=1`，本地 `go test ./... -p 1 -count=1`）。每个任务 TDD（先写失败测试 → 跑确认失败 → 实现 → 跑确认通过 → 提交）；每任务后 `go build ./...` + `go vet ./...`。时间一律 UTC。

---

## File Structure

```
migrations/0003_bookings.up.sql            bookings / access_passes / visitor_links
migrations/0003_bookings.down.sql
internal/testsupport/db.go                 [MODIFY] TruncateAll 增加新表
internal/platform/config/config.go         [MODIFY] 增加 OverdueRatePerHourCents / ReminderLeadMinutes / VisitorLinkDefaultHours / CronIntervalSeconds
internal/platform/cron/cron.go             极简 Scheduler（AddJob + Start(ctx)）
internal/platform/cron/cron_test.go        Scheduler 单测（无 DB）
internal/booking/model.go                  Booking / AccessPass / VisitorLink 模型 + 常量
internal/booking/pricing.go                ComputePricing / OverdueSurchargeCents 纯函数 + 随机码辅助
internal/booking/pricing_test.go           纯函数单测（无 DB）
internal/booking/repository.go             BookingRepository / PassRepository / VisitorLinkRepository
internal/booking/repository_test.go        仓储测试（DB）
internal/booking/service.go                Service（下单/审批/取消/进出场/访客/sweep）
internal/booking/service_test.go           服务测试（DB）
internal/booking/handler.go                Gin handlers + RegisterRoutes
internal/server/router.go                  [MODIFY] Deps 增加 BookingHandler
cmd/server/main.go                         [MODIFY] 装配 booking 模块 + 启动 cron
internal/server/router_test.go             [MODIFY] newTestServer 暴露 booking service + 新增集成测试
```

---

## 数据模型（落进迁移与 model.go）

- **bookings**：`id`、`spot_id`、`renter_user_id`（BIGINT UNSIGNED，访客单为 0）、`vehicle_id`（访客单为 0）、`visitor_name`/`visitor_phone`/`visitor_plate`（VARCHAR，默认 ''，仅访客单）、`source`（`renter` / `visitor_link`）、`start_at`/`end_at`（DATETIME）、`status`（`pending_approval` / `confirmed` / `in_progress` / `completed` / `cancelled` / `rejected` / `overdue`）、`rule_id`（命中的 availability rule id，访客单为 0）、`unit`（VARCHAR(16) 默认 ''）、`unit_price_cents`/`amount_cents`/`overdue_rate_cents`（BIGINT 默认 0）、`duration_minutes`（INT 默认 0）、`deal_mode`（VARCHAR(16) 默认 ''）、`entered_at`/`exited_at`（DATETIME NULL）、`reminder_sent`（TINYINT 默认 0）、`cancel_note`（VARCHAR(255) 默认 ''）、`created_at`、`updated_at`。索引：`idx_bookings_spot(spot_id)`、`idx_bookings_renter(renter_user_id)`、`idx_bookings_status(status)`。
- **access_passes**：`id`、`booking_id`、`spot_code`（VARCHAR(32)）、`plate_no`（VARCHAR(16)）、`valid_from`/`valid_to`（DATETIME）、`pass_code`（VARCHAR(32)）、`status`（`valid` / `used` / `expired` / `revoked`）、`created_at`。`UNIQUE KEY uk_access_passes_code(pass_code)`、`idx_access_passes_booking(booking_id)`。
- **visitor_links**：`id`、`token`（VARCHAR(40)）、`spot_id`、`creator_user_id`、`max_uses`（INT 默认 1）、`used_count`（INT 默认 0）、`expires_at`（DATETIME）、`status`（`active` / `disabled`，默认 `active`）、`created_at`。`UNIQUE KEY uk_visitor_links_token(token)`、`idx_visitor_links_spot(spot_id)`。

---

## Task 1: 迁移 0003 + 测试清表 + 配置项

**Files:** Create `migrations/0003_bookings.up.sql`, `migrations/0003_bookings.down.sql`; Modify `internal/testsupport/db.go`, `internal/platform/config/config.go`.

- [ ] **Step 1: up 迁移** — `migrations/0003_bookings.up.sql`:
```sql
CREATE TABLE bookings (
  id                 BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  spot_id            BIGINT UNSIGNED NOT NULL,
  renter_user_id     BIGINT UNSIGNED NOT NULL DEFAULT 0,
  vehicle_id         BIGINT UNSIGNED NOT NULL DEFAULT 0,
  visitor_name       VARCHAR(64)  NOT NULL DEFAULT '',
  visitor_phone      VARCHAR(32)  NOT NULL DEFAULT '',
  visitor_plate      VARCHAR(16)  NOT NULL DEFAULT '',
  source             VARCHAR(16)  NOT NULL,
  start_at           DATETIME     NOT NULL,
  end_at             DATETIME     NOT NULL,
  status             VARCHAR(16)  NOT NULL,
  rule_id            BIGINT UNSIGNED NOT NULL DEFAULT 0,
  unit               VARCHAR(16)  NOT NULL DEFAULT '',
  unit_price_cents   BIGINT       NOT NULL DEFAULT 0,
  duration_minutes   INT          NOT NULL DEFAULT 0,
  amount_cents       BIGINT       NOT NULL DEFAULT 0,
  overdue_rate_cents BIGINT       NOT NULL DEFAULT 0,
  deal_mode          VARCHAR(16)  NOT NULL DEFAULT '',
  entered_at         DATETIME     NULL,
  exited_at          DATETIME     NULL,
  reminder_sent      TINYINT      NOT NULL DEFAULT 0,
  cancel_note        VARCHAR(255) NOT NULL DEFAULT '',
  created_at         DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at         DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  KEY idx_bookings_spot (spot_id),
  KEY idx_bookings_renter (renter_user_id),
  KEY idx_bookings_status (status)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE access_passes (
  id          BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  booking_id  BIGINT UNSIGNED NOT NULL,
  spot_code   VARCHAR(32)  NOT NULL,
  plate_no    VARCHAR(16)  NOT NULL,
  valid_from  DATETIME     NOT NULL,
  valid_to    DATETIME     NOT NULL,
  pass_code   VARCHAR(32)  NOT NULL,
  status      VARCHAR(16)  NOT NULL,
  created_at  DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  UNIQUE KEY uk_access_passes_code (pass_code),
  KEY idx_access_passes_booking (booking_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE visitor_links (
  id              BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  token           VARCHAR(40)  NOT NULL,
  spot_id         BIGINT UNSIGNED NOT NULL,
  creator_user_id BIGINT UNSIGNED NOT NULL,
  max_uses        INT          NOT NULL DEFAULT 1,
  used_count      INT          NOT NULL DEFAULT 0,
  expires_at      DATETIME     NOT NULL,
  status          VARCHAR(16)  NOT NULL DEFAULT 'active',
  created_at      DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  UNIQUE KEY uk_visitor_links_token (token),
  KEY idx_visitor_links_spot (spot_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
```

- [ ] **Step 2: down 迁移** — `migrations/0003_bookings.down.sql`:
```sql
DROP TABLE IF EXISTS visitor_links;
DROP TABLE IF EXISTS access_passes;
DROP TABLE IF EXISTS bookings;
```

- [ ] **Step 3: TruncateAll** — 在 `internal/testsupport/db.go` 的 `tables` 切片最前面加 `"visitor_links", "access_passes", "bookings",` （整体仍 `SET FOREIGN_KEY_CHECKS=0`，顺序无所谓）。

- [ ] **Step 4: 配置项** — 在 `internal/platform/config/config.go` 的 `Config` 里增加：
```go
	OverdueRatePerHourCents int64 // 超时每小时附加费（分）
	ReminderLeadMinutes     int   // 结束前多少分钟发提醒
	VisitorLinkDefaultHours int   // 访客链接默认有效小时数
	CronIntervalSeconds     int   // 定时任务扫描间隔（秒）
```
在 `Load()` 里（用现有的 `getenv` 辅助）：
```go
	overdueRate, err := strconv.Atoi(getenv("OVERDUE_RATE_PER_HOUR_CENTS", "1000"))
	if err != nil { return Config{}, fmt.Errorf("invalid OVERDUE_RATE_PER_HOUR_CENTS: %w", err) }
	c.OverdueRatePerHourCents = int64(overdueRate)
	if c.ReminderLeadMinutes, err = strconv.Atoi(getenv("REMINDER_LEAD_MINUTES", "30")); err != nil {
		return Config{}, fmt.Errorf("invalid REMINDER_LEAD_MINUTES: %w", err)
	}
	if c.VisitorLinkDefaultHours, err = strconv.Atoi(getenv("VISITOR_LINK_DEFAULT_HOURS", "24")); err != nil {
		return Config{}, fmt.Errorf("invalid VISITOR_LINK_DEFAULT_HOURS: %w", err)
	}
	if c.CronIntervalSeconds, err = strconv.Atoi(getenv("CRON_INTERVAL_SECONDS", "60")); err != nil {
		return Config{}, fmt.Errorf("invalid CRON_INTERVAL_SECONDS: %w", err)
	}
```
（注意：把这些放在已有校验前后均可；`err` 复用已声明的变量——确保上面没有 `:=` 重复声明问题，必要时改成 `var err error` 提前声明或用不同变量名。）并在 `.env.example` 末尾追加：
```
OVERDUE_RATE_PER_HOUR_CENTS=1000
REMINDER_LEAD_MINUTES=30
VISITOR_LINK_DEFAULT_HOURS=24
CRON_INTERVAL_SECONDS=60
```

- [ ] **Step 5: 验证并提交** — `go build ./...`；`go test ./internal/user/... -p 1 -count=1`（exported TEST_*，会跑 0003 迁移）。
```bash
git add migrations/0003_bookings.up.sql migrations/0003_bookings.down.sql internal/testsupport/db.go internal/platform/config/config.go .env.example
git commit -m "feat: migration 0003 (bookings, access_passes, visitor_links) + config"
```

---

## Task 2: 订单领域模型

**Files:** Create `internal/booking/model.go`.

- [ ] **Step 1:** `internal/booking/model.go`:
```go
package booking

import "time"

// Booking.Source
const (
	SourceRenter      = "renter"
	SourceVisitorLink = "visitor_link"
)

// Booking.Status
const (
	StatusPendingApproval = "pending_approval"
	StatusConfirmed       = "confirmed"
	StatusInProgress      = "in_progress"
	StatusCompleted       = "completed"
	StatusCancelled       = "cancelled"
	StatusRejected        = "rejected"
	StatusOverdue         = "overdue"
)

// AccessPass.Status
const (
	PassValid   = "valid"
	PassUsed    = "used"
	PassExpired = "expired"
	PassRevoked = "revoked"
)

// VisitorLink.Status
const (
	LinkActive   = "active"
	LinkDisabled = "disabled"
)

type Booking struct {
	ID               uint   `gorm:"primaryKey"`
	SpotID           uint   `gorm:"column:spot_id"`
	RenterUserID     uint   `gorm:"column:renter_user_id"`
	VehicleID        uint   `gorm:"column:vehicle_id"`
	VisitorName      string `gorm:"column:visitor_name"`
	VisitorPhone     string `gorm:"column:visitor_phone"`
	VisitorPlate     string `gorm:"column:visitor_plate"`
	Source           string
	StartAt          time.Time `gorm:"column:start_at"`
	EndAt            time.Time `gorm:"column:end_at"`
	Status           string
	RuleID           uint       `gorm:"column:rule_id"`
	Unit             string
	UnitPriceCents   int64      `gorm:"column:unit_price_cents"`
	DurationMinutes  int        `gorm:"column:duration_minutes"`
	AmountCents      int64      `gorm:"column:amount_cents"`
	OverdueRateCents int64      `gorm:"column:overdue_rate_cents"`
	DealMode         string     `gorm:"column:deal_mode"`
	EnteredAt        *time.Time `gorm:"column:entered_at"`
	ExitedAt         *time.Time `gorm:"column:exited_at"`
	ReminderSent     bool       `gorm:"column:reminder_sent"`
	CancelNote       string     `gorm:"column:cancel_note"`
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

func (Booking) TableName() string { return "bookings" }

type AccessPass struct {
	ID        uint   `gorm:"primaryKey"`
	BookingID uint   `gorm:"column:booking_id"`
	SpotCode  string `gorm:"column:spot_code"`
	PlateNo   string `gorm:"column:plate_no"`
	ValidFrom time.Time `gorm:"column:valid_from"`
	ValidTo   time.Time `gorm:"column:valid_to"`
	PassCode  string    `gorm:"column:pass_code"`
	Status    string
	CreatedAt time.Time
}

func (AccessPass) TableName() string { return "access_passes" }

type VisitorLink struct {
	ID            uint   `gorm:"primaryKey"`
	Token         string
	SpotID        uint      `gorm:"column:spot_id"`
	CreatorUserID uint      `gorm:"column:creator_user_id"`
	MaxUses       int       `gorm:"column:max_uses"`
	UsedCount     int       `gorm:"column:used_count"`
	ExpiresAt     time.Time `gorm:"column:expires_at"`
	Status        string
	CreatedAt     time.Time
}

func (VisitorLink) TableName() string { return "visitor_links" }
```

- [ ] **Step 2:** `go build ./...` && `git add internal/booking/model.go && git commit -m "feat: booking domain models"`

---

## Task 3: 计费纯函数 + 随机码（TDD）

**Files:** Create `internal/booking/pricing.go`, `internal/booking/pricing_test.go`.

语义：
- `ComputePricing(rule spot.AvailabilityRule, start, end time.Time, overdueRateCents int64) Pricing`：要求 `start.Before(end)`；`dur := end.Sub(start)`；
  - `Unit = rule.Unit`，`UnitPriceCents = rule.PriceCents`，`OverdueRateCents = overdueRateCents`，`DurationMinutes = int(math.Ceil(dur.Minutes()))`（向上取整到分钟，至少 1）。
  - 计费数量 `qty`：`UnitHour` → `ceil(dur.Hours())`（至少 1）；`UnitDay` → `ceil(dur.Hours()/24)`（至少 1）；`UnitMonth` → `ceil(dur.Hours()/(24*30))`（至少 1）；其它 unit → `qty = 1`（保守）。
  - `AmountCents = int64(qty) * rule.PriceCents`。
  - 返回 `Pricing{Unit, UnitPriceCents, DurationMinutes, AmountCents, OverdueRateCents}`。
- `OverdueSurchargeCents(overdueRateCents int64, endAt, actualEnd time.Time) int64`：若 `!actualEnd.After(endAt)` → 0；否则 `hours := ceil((actualEnd - endAt).Hours())`（至少 1）→ `int64(hours) * overdueRateCents`。
- `RandomCode(nBytes int) (string, error)`：用 `crypto/rand` 读 `nBytes` 字节，返回其 hex 编码（长度 `2*nBytes`）。

`Pricing` 结构（放 pricing.go）：
```go
type Pricing struct {
	Unit             string
	UnitPriceCents   int64
	DurationMinutes  int
	AmountCents      int64
	OverdueRateCents int64
}
```

- [ ] **Step 1: 失败测试** — `internal/booking/pricing_test.go`:
```go
package booking_test

import (
	"testing"
	"time"

	"github.com/majh/park-link/internal/booking"
	"github.com/majh/park-link/internal/spot"
)

func mustTime(s string) time.Time {
	t, err := time.Parse("2006-01-02 15:04", s)
	if err != nil { panic(err) }
	return t.UTC()
}

func TestComputePricing_Hour(t *testing.T) {
	r := spot.AvailabilityRule{Unit: spot.UnitHour, PriceCents: 500}
	p := booking.ComputePricing(r, mustTime("2026-06-01 09:00"), mustTime("2026-06-01 11:30"), 1000)
	if p.AmountCents != 1500 { // ceil(2.5h)=3 * 500
		t.Fatalf("amount = %d, want 1500", p.AmountCents)
	}
	if p.DurationMinutes != 150 {
		t.Fatalf("duration = %d, want 150", p.DurationMinutes)
	}
	if p.Unit != spot.UnitHour || p.UnitPriceCents != 500 || p.OverdueRateCents != 1000 {
		t.Fatalf("snapshot wrong: %+v", p)
	}
}

func TestComputePricing_DayAndMonth(t *testing.T) {
	rd := spot.AvailabilityRule{Unit: spot.UnitDay, PriceCents: 3000}
	p := booking.ComputePricing(rd, mustTime("2026-06-01 09:00"), mustTime("2026-06-03 08:00"), 0)
	if p.AmountCents != 6000 { // ceil(47h/24)=2 * 3000
		t.Fatalf("day amount = %d, want 6000", p.AmountCents)
	}
	rm := spot.AvailabilityRule{Unit: spot.UnitMonth, PriceCents: 80000}
	p = booking.ComputePricing(rm, mustTime("2026-06-01 00:00"), mustTime("2026-08-01 00:00"), 0)
	if p.AmountCents != 240000 { // ceil(61d/30)=3 * 80000  (61 days = 1464h; 1464/720=2.033 -> ceil 3)
		t.Fatalf("month amount = %d, want 240000", p.AmountCents)
	}
}

func TestComputePricing_MinimumOne(t *testing.T) {
	r := spot.AvailabilityRule{Unit: spot.UnitHour, PriceCents: 500}
	p := booking.ComputePricing(r, mustTime("2026-06-01 09:00"), mustTime("2026-06-01 09:10"), 0)
	if p.AmountCents != 500 || p.DurationMinutes != 10 {
		t.Fatalf("min one: %+v", p)
	}
}

func TestOverdueSurcharge(t *testing.T) {
	if booking.OverdueSurchargeCents(1000, mustTime("2026-06-01 12:00"), mustTime("2026-06-01 11:00")) != 0 {
		t.Fatal("expected 0 when not overdue")
	}
	if got := booking.OverdueSurchargeCents(1000, mustTime("2026-06-01 12:00"), mustTime("2026-06-01 13:30")); got != 2000 {
		t.Fatalf("overdue surcharge = %d, want 2000", got) // ceil(1.5h)=2 * 1000
	}
}

func TestRandomCode(t *testing.T) {
	a, err := booking.RandomCode(16)
	if err != nil { t.Fatalf("err: %v", err) }
	if len(a) != 32 { t.Fatalf("len = %d, want 32", len(a)) }
	b, _ := booking.RandomCode(16)
	if a == b { t.Fatal("expected distinct codes") }
}
```
Run `go test ./internal/booking/...` — confirm compile failure.

- [ ] **Step 2: 实现** — `internal/booking/pricing.go`:
```go
package booking

import (
	"crypto/rand"
	"encoding/hex"
	"math"
	"time"

	"github.com/majh/park-link/internal/spot"
)

type Pricing struct {
	Unit             string
	UnitPriceCents   int64
	DurationMinutes  int
	AmountCents      int64
	OverdueRateCents int64
}

func ceilAtLeastOne(x float64) int {
	n := int(math.Ceil(x))
	if n < 1 {
		return 1
	}
	return n
}

// ComputePricing snapshots the pricing for a booking of [start, end) under rule.
func ComputePricing(rule spot.AvailabilityRule, start, end time.Time, overdueRateCents int64) Pricing {
	dur := end.Sub(start)
	if dur < time.Minute {
		dur = time.Minute
	}
	var qty int
	switch rule.Unit {
	case spot.UnitHour:
		qty = ceilAtLeastOne(dur.Hours())
	case spot.UnitDay:
		qty = ceilAtLeastOne(dur.Hours() / 24)
	case spot.UnitMonth:
		qty = ceilAtLeastOne(dur.Hours() / (24 * 30))
	default:
		qty = 1
	}
	return Pricing{
		Unit:             rule.Unit,
		UnitPriceCents:   rule.PriceCents,
		DurationMinutes:  ceilAtLeastOne(dur.Minutes()),
		AmountCents:      int64(qty) * rule.PriceCents,
		OverdueRateCents: overdueRateCents,
	}
}

// OverdueSurchargeCents is the extra charge when actualEnd is past endAt.
func OverdueSurchargeCents(overdueRateCents int64, endAt, actualEnd time.Time) int64 {
	if !actualEnd.After(endAt) {
		return 0
	}
	return int64(ceilAtLeastOne(actualEnd.Sub(endAt).Hours())) * overdueRateCents
}

// RandomCode returns a hex string from nBytes of crypto/rand entropy.
func RandomCode(nBytes int) (string, error) {
	b := make([]byte, nBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
```

- [ ] **Step 3:** `go test ./internal/booking/...` → PASS。`git add internal/booking/pricing.go internal/booking/pricing_test.go && git commit -m "feat: booking pricing functions with tests"`

---

## Task 4: 极简定时调度器（TDD）

**Files:** Create `internal/platform/cron/cron.go`, `internal/platform/cron/cron_test.go`.

语义：`Scheduler` 持有一组 `(name string, every time.Duration, fn func())`；`Start(ctx)` 起一个 goroutine，对每个 job 起独立 ticker，到点调 `fn()`；`ctx.Done()` 时全部停止。`fn` 内部 panic 应被 recover 不让 goroutine 崩（用 `log/slog` 记一行）。提供 `New(logger *slog.Logger) *Scheduler`、`AddJob(name string, every time.Duration, fn func())`、`Start(ctx context.Context)`。

- [ ] **Step 1: 失败测试** — `internal/platform/cron/cron_test.go`:
```go
package cron_test

import (
	"context"
	"io"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"

	"github.com/majh/park-link/internal/platform/cron"
)

func TestSchedulerRunsJobsAndStops(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	s := cron.New(logger)
	var n int64
	s.AddJob("inc", 10*time.Millisecond, func() { atomic.AddInt64(&n, 1) })
	s.AddJob("panicky", 10*time.Millisecond, func() { panic("boom") }) // must not crash

	ctx, cancel := context.WithCancel(context.Background())
	s.Start(ctx)
	time.Sleep(70 * time.Millisecond)
	cancel()
	time.Sleep(30 * time.Millisecond)
	got := atomic.LoadInt64(&n)
	if got < 3 {
		t.Fatalf("expected job to have run several times, got %d", got)
	}
	before := atomic.LoadInt64(&n)
	time.Sleep(40 * time.Millisecond)
	if atomic.LoadInt64(&n) != before {
		t.Fatal("expected jobs to stop after cancel")
	}
}
```
Run `go test ./internal/platform/cron/...` — confirm compile failure.

- [ ] **Step 2: 实现** — `internal/platform/cron/cron.go`:
```go
package cron

import (
	"context"
	"log/slog"
	"time"
)

type job struct {
	name  string
	every time.Duration
	fn    func()
}

type Scheduler struct {
	logger *slog.Logger
	jobs   []job
}

func New(logger *slog.Logger) *Scheduler { return &Scheduler{logger: logger} }

func (s *Scheduler) AddJob(name string, every time.Duration, fn func()) {
	s.jobs = append(s.jobs, job{name: name, every: every, fn: fn})
}

func (s *Scheduler) Start(ctx context.Context) {
	for _, j := range s.jobs {
		j := j
		go func() {
			t := time.NewTicker(j.every)
			defer t.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-t.C:
					s.runSafely(j)
				}
			}
		}()
	}
}

func (s *Scheduler) runSafely(j job) {
	defer func() {
		if r := recover(); r != nil {
			s.logger.Error("cron job panicked", "job", j.name, "panic", r)
		}
	}()
	j.fn()
}
```

- [ ] **Step 3:** `go test ./internal/platform/cron/...` → PASS。`git add internal/platform/cron/ && git commit -m "feat: minimal cron scheduler with tests"`

---

## Task 5: 订单仓储（TDD，DB）

**Files:** Create `internal/booking/repository.go`, `internal/booking/repository_test.go`.

`BookingRepository`（注入 `*gorm.DB`；查不到 `nil,nil`）：
- `Create(b *Booking) error`、`Update(b *Booking) error`（`db.Save`）、`FindByID(id uint) (*Booking, error)`
- `ListByRenter(userID uint, status string) ([]Booking, error)`（`renter_user_id = ?`；status="" 不加条件；按 id desc）
- `ListBySpotOwner(ownerUserID uint, status string) ([]Booking, error)`（`spot_id IN (SELECT id FROM parking_spots WHERE owner_user_id = ?)`；status 同上；按 id desc）—— 用子查询：`r.db.Where("spot_id IN (?)", r.db.Model(&spot.ParkingSpot{}).Select("id").Where("owner_user_id = ?", ownerUserID))`
- `Search(status string, spotID uint, limit int) ([]Booking, error)`（status="" 与 spotID==0 时分别不加；按 id desc；`clampLimit` 同 P2 规则——这里在本包内复制一个 `clampLimit`）
- `HasActiveOverlap(spotID uint, start, end time.Time, excludeBookingID uint) (bool, error)`：判断该车位是否已有 `status IN ('confirmed','in_progress')` 且时间区间与 `[start,end)` 重叠的订单（`start_at < ? AND end_at > ?` 即 `start_at < end AND end_at > start`），可排除某个 booking id（excludeBookingID==0 表示不排除）。
- `ListOverdueCandidates(now time.Time) ([]Booking, error)`：`status = 'in_progress' AND end_at < ?`
- `ListNoShowCandidates(now time.Time) ([]Booking, error)`：`status = 'confirmed' AND end_at < ?`
- `ListReminderCandidates(now, until time.Time) ([]Booking, error)`：`status = 'in_progress' AND reminder_sent = 0 AND end_at > ? AND end_at <= ?`（now, until）

`PassRepository`：
- `Create(p *AccessPass) error`、`Update(p *AccessPass) error`、`FindByID(id uint) (*AccessPass, error)`
- `FindByCode(code string) (*AccessPass, error)`
- `FindByBooking(bookingID uint) (*AccessPass, error)`
- `ListExpireCandidates(now time.Time) ([]AccessPass, error)`：`status = 'valid' AND valid_to < ?`

`VisitorLinkRepository`：
- `Create(l *VisitorLink) error`、`Update(l *VisitorLink) error`、`FindByID(id uint) (*VisitorLink, error)`
- `FindByToken(token string) (*VisitorLink, error)`
- `ListBySpot(spotID uint) ([]VisitorLink, error)`（按 id desc）

仓储测试（DB，`internal/booking/repository_test.go`）：建几个 spots（直接用 `spot.NewSpotRepository(db).Create`）+ bookings，覆盖 `HasActiveOverlap` 的命中/不命中（相邻不算重叠：`[10,12)` 与 `[12,14)` 不重叠）、`ListByRenter`/`ListBySpotOwner`/`Search` 过滤、各 sweep 候选查询、`PassRepository.FindByCode`、`VisitorLinkRepository.FindByToken`。给出完整测试代码：
```go
package booking_test

import (
	"testing"
	"time"

	"github.com/majh/park-link/internal/booking"
	"github.com/majh/park-link/internal/spot"
	"github.com/majh/park-link/internal/testsupport"
)

func TestBookingRepository_OverlapAndQueries(t *testing.T) {
	db := testsupport.NewDB(t)
	sr := spot.NewSpotRepository(db)
	s1 := &spot.ParkingSpot{Code: "S-1", OwnerUserID: 10, OwnershipStatus: spot.OwnershipConfirmed, Status: spot.SpotActive}
	s2 := &spot.ParkingSpot{Code: "S-2", OwnerUserID: 20, OwnershipStatus: spot.OwnershipConfirmed, Status: spot.SpotActive}
	_ = sr.Create(s1)
	_ = sr.Create(s2)

	br := booking.NewBookingRepository(db)
	at := func(h int) time.Time { return time.Date(2026, 6, 1, h, 0, 0, 0, time.UTC) }
	b1 := &booking.Booking{SpotID: s1.ID, RenterUserID: 5, Source: booking.SourceRenter, StartAt: at(10), EndAt: at(12), Status: booking.StatusConfirmed}
	if err := br.Create(b1); err != nil { t.Fatalf("create: %v", err) }

	// overlap
	if ok, _ := br.HasActiveOverlap(s1.ID, at(11), at(13), 0); !ok { t.Fatal("expected overlap") }
	// adjacent => no overlap
	if ok, _ := br.HasActiveOverlap(s1.ID, at(12), at(14), 0); ok { t.Fatal("adjacent should not overlap") }
	// other spot => no overlap
	if ok, _ := br.HasActiveOverlap(s2.ID, at(11), at(13), 0); ok { t.Fatal("other spot should not overlap") }
	// exclude self => no overlap
	if ok, _ := br.HasActiveOverlap(s1.ID, at(10), at(12), b1.ID); ok { t.Fatal("excluding self should not overlap") }

	// renter / owner / search lists
	b2 := &booking.Booking{SpotID: s2.ID, RenterUserID: 5, Source: booking.SourceRenter, StartAt: at(14), EndAt: at(16), Status: booking.StatusPendingApproval}
	_ = br.Create(b2)
	if l, _ := br.ListByRenter(5, ""); len(l) != 2 { t.Fatalf("by renter: %d", len(l)) }
	if l, _ := br.ListByRenter(5, booking.StatusConfirmed); len(l) != 1 { t.Fatalf("by renter+status: %d", len(l)) }
	if l, _ := br.ListBySpotOwner(20, ""); len(l) != 1 || l[0].ID != b2.ID { t.Fatalf("by owner: %+v", l) }
	if l, _ := br.Search("", s1.ID, 0); len(l) != 1 || l[0].ID != b1.ID { t.Fatalf("search spot: %+v", l) }

	// sweep candidates
	if l, _ := br.ListOverdueCandidates(at(20)); len(l) != 0 { t.Fatalf("overdue (none in_progress): %d", len(l)) }
	b1.Status = booking.StatusInProgress
	_ = br.Update(b1)
	if l, _ := br.ListOverdueCandidates(at(20)); len(l) != 1 { t.Fatalf("overdue: %d", len(l)) }
	if l, _ := br.ListNoShowCandidates(at(20)); len(l) != 1 || l[0].ID != b2.ID { t.Fatalf("noshow: %+v", l) }
	if l, _ := br.ListReminderCandidates(at(11), at(13)); len(l) != 1 || l[0].ID != b1.ID { t.Fatalf("reminders: %+v", l) }
}

func TestPassAndVisitorLinkRepository(t *testing.T) {
	db := testsupport.NewDB(t)
	pr := booking.NewPassRepository(db)
	at := func(h int) time.Time { return time.Date(2026, 6, 1, h, 0, 0, 0, time.UTC) }
	p := &booking.AccessPass{BookingID: 1, SpotCode: "S-1", PlateNo: "京A1", ValidFrom: at(10), ValidTo: at(12), PassCode: "code-abc", Status: booking.PassValid}
	if err := pr.Create(p); err != nil { t.Fatalf("create pass: %v", err) }
	if got, _ := pr.FindByCode("code-abc"); got == nil || got.ID != p.ID { t.Fatalf("find pass: %+v", got) }
	if got, _ := pr.FindByBooking(1); got == nil { t.Fatal("find by booking") }
	if l, _ := pr.ListExpireCandidates(at(13)); len(l) != 1 { t.Fatalf("expire candidates: %d", len(l)) }

	vr := booking.NewVisitorLinkRepository(db)
	l := &booking.VisitorLink{Token: "tok-1", SpotID: 7, CreatorUserID: 3, MaxUses: 2, ExpiresAt: at(20), Status: booking.LinkActive}
	if err := vr.Create(l); err != nil { t.Fatalf("create link: %v", err) }
	if got, _ := vr.FindByToken("tok-1"); got == nil || got.SpotID != 7 { t.Fatalf("find link: %+v", got) }
	if ls, _ := vr.ListBySpot(7); len(ls) != 1 { t.Fatalf("list links: %d", len(ls)) }
}
```
Run `go test ./internal/booking/... -p 1 -count=1` (exported TEST_*) — confirm compile failure, then implement.

实现 `internal/booking/repository.go` 按上述方法签名（仿 P2 `internal/spot/repository.go` 的写法：`errors.Is(err, gorm.ErrRecordNotFound)` → `nil,nil`；本包内定义 `clampLimit`；`ListBySpotOwner` 用 GORM 子查询如上）。`HasActiveOverlap`:
```go
func (r *BookingRepository) HasActiveOverlap(spotID uint, start, end time.Time, excludeBookingID uint) (bool, error) {
	q := r.db.Model(&Booking{}).
		Where("spot_id = ? AND status IN ?", spotID, []string{StatusConfirmed, StatusInProgress}).
		Where("start_at < ? AND end_at > ?", end, start)
	if excludeBookingID != 0 {
		q = q.Where("id <> ?", excludeBookingID)
	}
	var n int64
	err := q.Count(&n).Error
	return n > 0, err
}
```
Sweep 候选用对应 `Where(...).Find(&out)`。

- [ ] 提交：`git add internal/booking/repository.go internal/booking/repository_test.go && git commit -m "feat: booking repositories with tests"`

---

## Task 6: 订单服务层（TDD，DB）

**Files:** Create `internal/booking/service.go`, `internal/booking/service_test.go`.

`Service` 依赖 + 构造：
```go
func NewService(
	bookings *BookingRepository, passes *PassRepository, links *VisitorLinkRepository,
	spots *spot.SpotRepository, rules *spot.RuleRepository,
	vehicles *user.VehicleRepository, users *user.UserRepository,
	notifier notify.Notifier, db *gorm.DB,
	overdueRatePerHourCents int64, visitorLinkDefaultHours int,
) *Service
```

辅助：
- `clock`：服务里所有"现在"通过 `s.now()` 取（默认 `time.Now().UTC()`）；为可测试，提供 `SetNowFunc(func() time.Time)`（仅测试用）。或者更简单：sweep 方法直接接收 `now time.Time` 参数（见下），其它方法用 `time.Now().UTC()`。**采用后者**——sweep 方法签名带 `now`，其余方法内部取 `time.Now().UTC()`。
- `genPassCode()`/`genToken()`：循环 `RandomCode(16)`（pass，32 hex 字符）/`RandomCode(16)`（token，32 hex 字符——表字段 40 够）直到该码在库里不存在（最多重试几次），返回；冲突极少。
- `notify(userID uint, template string, data map[string]string, link string)`：若 `userID == 0` 直接返回；否则 `s.notifier.Send(context.Background(), notify.Message{...})`，错误只记日志不影响主流程（可以忽略 error 或用 `_ =`）。
- `bookingView` 转换不在 service（在 handler）。

方法（错误返回 `*httpx.APIError` 或原始 error）：

**租客下单**
`CreateBooking(renterUserID, spotID, vehicleID uint, start, end time.Time) (*Booking, *AccessPass, error)`：
1. `start.Before(end)` 否则 BadRequest `invalid_window`；`start` 不能早于"现在"太多——`end.After(s.now())` 否则 BadRequest `window_in_past`（允许 start 略早于 now，方便当下进场；但 end 必须在未来）。
2. 车辆归属：`vehicles.GetOwned(vehicleID, renterUserID)`；nil → BadRequest `invalid_vehicle`。
3. 车位：`spots.FindByID(spotID)`；nil → NotFound `spot_not_found`；`OwnershipStatus != OwnershipConfirmed || Status != SpotActive` → Conflict `spot_unavailable`。
4. 选规则：`rules.ListActiveBySpot(spotID)`（仓储里给它加 `Order("id ASC")`），找第一个 `spot.RuleCovers(rule, start, end)` 的；没有 → Conflict `no_matching_rule`。
5. 在事务里：`bookings.HasActiveOverlap(spotID, start, end, 0)`；true → Conflict `slot_taken`。计费 `p := ComputePricing(rule, start, end, s.overdueRate)`。建 `Booking{SpotID, RenterUserID:renterUserID, VehicleID:vehicleID, Source:SourceRenter, StartAt:start, EndAt:end, RuleID:rule.ID, DealMode:rule.DealMode, Unit:p.Unit, UnitPriceCents:p.UnitPriceCents, DurationMinutes:p.DurationMinutes, AmountCents:p.AmountCents, OverdueRateCents:p.OverdueRateCents}`。
   - 若 `rule.DealMode == spot.DealAuto`：`b.Status = StatusConfirmed`；建 pass（`spot_code=spot.Code, plate_no=vehicle.PlateNo, valid_from=start, valid_to=end, pass_code=genPassCode(tx), status=PassValid`）。
   - 否则（`DealApproval`）：`b.Status = StatusPendingApproval`；不建 pass。
   - 在事务里 `Create(b)`、（若有）`Create(pass)`。
6. 事务外：发通知——auto 时通知租客（`booking_confirmed`）和车位 owner（`spot_booked`）；approval 时通知 owner（`booking_approval_request`）。
7. 返回 `(b, pass)`（approval 时 pass 为 nil）。

**业主审批**
`ApproveBooking(ownerUserID, bookingID uint) (*Booking, *AccessPass, error)`：
- 查 booking；nil → NotFound `booking_not_found`。查 spot；`spot.OwnerUserID != ownerUserID` → Forbidden `not_your_spot`。`b.Status != StatusPendingApproval` → Conflict `not_pending`。
- 事务里：`HasActiveOverlap(b.SpotID, b.StartAt, b.EndAt, b.ID)`；true → Conflict `slot_taken`。`b.Status = StatusConfirmed`；建 pass（用车辆车牌：`vehicles.GetOwned(b.VehicleID, b.RenterUserID)` 取车牌，取不到就用空串 `""`——但正常应该有）；`Update(b)`、`Create(pass)`。
- 事务外通知租客（`booking_approved`）。返回 `(b, pass)`。

`RejectBooking(ownerUserID, bookingID uint, note string) (*Booking, error)`：归属校验同上；`b.Status != StatusPendingApproval` → Conflict `not_pending`；`b.Status = StatusRejected`、`b.CancelNote = note`；`Update`；通知租客（`booking_rejected`）。返回 b。

**取消**
`CancelBooking(actorUserID uint, isAdmin bool, bookingID uint, note string) (*Booking, error)`：
- 查 booking；nil → NotFound。权限：`isAdmin || b.RenterUserID == actorUserID` 否则 Forbidden `not_your_booking`。
- 状态必须 `StatusPendingApproval` 或 `StatusConfirmed`，否则 Conflict `not_cancellable`；且 `s.now().Before(b.EndAt)` 否则 Conflict `too_late`。
- 事务：`b.Status = StatusCancelled`、`b.CancelNote = note`；`Update`；若有 pass 且 `status == PassValid` → `pass.Status = PassRevoked`、`Update(pass)`。
- 事务外通知车位 owner（`booking_cancelled`）。返回 b。

**保安进出场（按 pass code）**
`MarkEntry(passCode string) (*Booking, *AccessPass, error)`：
- `passes.FindByCode(passCode)`；nil → NotFound `pass_not_found`。查 booking。
- `b.Status != StatusConfirmed` → Conflict `not_confirmed`（已进场或已取消等）。
- 事务：`now := s.now()`；`b.Status = StatusInProgress`、`b.EnteredAt = &now`；`Update(b)`；`pass.Status = PassUsed`、`Update(pass)`。返回 `(b, pass)`。
`MarkExit(passCode string) (*Booking, *AccessPass, error)`：
- `passes.FindByCode`；nil → NotFound。查 booking。`b.Status != StatusInProgress && b.Status != StatusOverdue` → Conflict `not_in_progress`。
- 事务：`now := s.now()`；`b.ExitedAt = &now`；若 `now.After(b.EndAt)` → `b.AmountCents += OverdueSurchargeCents(b.OverdueRateCents, b.EndAt, now)`；`b.Status = StatusCompleted`；`Update(b)`。（pass 状态保持 `used`。）返回 `(b, pass)`。

**查询**
- `GetBooking(actorUserID uint, isAdmin bool, bookingID uint) (*Booking, *AccessPass, error)`：查 booking；nil → NotFound；权限：`isAdmin || b.RenterUserID == actorUserID || (查 spot 的 owner == actorUserID)` 否则 Forbidden；附带 pass（`passes.FindByBooking`，可能 nil）。
- `ListMyBookingsAsRenter(userID uint, status string) ([]Booking, error)` → `bookings.ListByRenter`。
- `ListMyBookingsAsOwner(userID uint, status string) ([]Booking, error)` → `bookings.ListBySpotOwner`。
- `SearchBookings(status string, spotID uint, limit int) ([]Booking, error)` → `bookings.Search`。
- `GetPassByCode(passCode string) (*AccessPass, *Booking, error)`（给保安界面用）：nil → NotFound；附带 booking。

**访客链接（业主侧）**
- `CreateVisitorLink(ownerUserID, spotID uint, maxUses, validHours int) (*VisitorLink, error)`：查 spot；`OwnerUserID != ownerUserID || OwnershipStatus != OwnershipConfirmed` → Forbidden `not_your_spot`；`maxUses <= 0` → `maxUses = 1`；`validHours <= 0` → `validHours = s.visitorLinkDefaultHours`；`token := genToken(...)`；`ExpiresAt := s.now().Add(Duration(validHours)*Hour)`；建 `VisitorLink{Token, SpotID, CreatorUserID:ownerUserID, MaxUses:maxUses, ExpiresAt, Status:LinkActive}`。返回。
- `ListVisitorLinks(ownerUserID, spotID uint) ([]VisitorLink, error)`：归属校验同上；`links.ListBySpot`。
- `DisableVisitorLink(ownerUserID, linkID uint) error`：查 link；nil → NotFound；`CreatorUserID != ownerUserID` → Forbidden；`Status = LinkDisabled`；`Update`。

**访客（公开侧）**
- `GetVisitorLink(token string) (*VisitorLink, *spot.ParkingSpot, error)`：`links.FindByToken`；nil → NotFound `link_not_found`；`Status != LinkActive || used_count >= max_uses || expires_at <= now` → Conflict `link_unusable`；查 spot；`OwnershipStatus != OwnershipConfirmed || Status != SpotActive` → Conflict `spot_unavailable`。返回 `(link, spot)`。
- `CreateVisitorBooking(token, name, phone, plate string, start, end time.Time) (*Booking, *AccessPass, error)`：
  - `name==""||plate==""` → BadRequest `invalid_visitor`；`start.Before(end)` 否则 BadRequest；`end.After(now)` 否则 BadRequest。
  - `GetVisitorLink(token)` 复用上面的校验，拿到 link+spot（注意它返回的 link 是查询时刻的；下面要在事务里重读并 CAS used_count）。
  - 事务：重读 link（`links.FindByID(link.ID)`），再次确认 `Status == LinkActive && used_count < max_uses && expires_at > now`，否则 Conflict `link_unusable`；`HasActiveOverlap(spot.ID, start, end, 0)`；true → Conflict `slot_taken`；建 `Booking{SpotID:spot.ID, Source:SourceVisitorLink, VisitorName:name, VisitorPhone:phone, VisitorPlate:plate, StartAt:start, EndAt:end, Status:StatusConfirmed, Unit:spot.UnitHour, AmountCents:0}`（访客单不计费、立即确认）；建 pass（`spot_code=spot.Code, plate_no=plate, valid_from=start, valid_to=end, pass_code=genPassCode(tx), status=PassValid`）；`link.UsedCount++`；`Create(b)`、`Create(pass)`、`Update(link)`。
  - 事务外通知车位 owner（`visitor_booked`，data 里带 visitor_name/plate）。返回 `(b, pass)`。
- `GetVisitorPass(passCode string) (*AccessPass, error)`：`passes.FindByCode`；nil → NotFound。返回 pass。（不带 booking，避免泄露太多；前端只需展示凭证字段。）

**定时任务（幂等，接收 now）**
- `RunOverdueSweep(now time.Time) (int, error)`：`bookings.ListOverdueCandidates(now)`；对每个：`Status = StatusOverdue`、`Update`；通知租客 `booking_overdue` + owner `booking_overdue_owner`（owner = 查 spot）。返回处理数。
- `RunNoShowSweep(now time.Time) (int, error)`：`bookings.ListNoShowCandidates(now)`；对每个：`Status = StatusCompleted`、`AmountCents = 0`（按未到不收费）、`Update`；若有 pass 且 `valid` → `PassRevoked`、`Update`。返回处理数。
- `RunExpirePasses(now time.Time) (int, error)`：`passes.ListExpireCandidates(now)`；对每个：`Status = PassExpired`、`Update`。返回处理数。
- `RunReminders(now time.Time) (int, error)`：`until := now.Add(Duration(s.reminderLead??)...)` —— 等等，`reminderLead` 没在构造里。**修正**：把 `reminderLeadMinutes int` 也加进 `NewService` 的参数列表（放在 `visitorLinkDefaultHours` 后）。`until := now.Add(time.Duration(s.reminderLeadMinutes)*time.Minute)`；`bookings.ListReminderCandidates(now, until)`；对每个：通知租客 `booking_ending_soon`；`b.ReminderSent = true`、`Update`。返回处理数。

> 即：`NewService(bookings, passes, links, spots, rules, vehicles, users, notifier, db, overdueRatePerHourCents int64, reminderLeadMinutes int, visitorLinkDefaultHours int) *Service`。

事务统一用 `s.db.Transaction(func(tx *gorm.DB) error { ... })`，内部用 `NewBookingRepository(tx)` / `NewPassRepository(tx)` / `NewVisitorLinkRepository(tx)` 重建仓储。`genPassCode`/`genToken` 在事务外预生成也行（冲突概率极低），但若要在事务内查重就用 `tx`。简单起见：在事务**外**用主 `s.passes`/`s.links` 查重生成，传进去——可接受。

服务测试（`internal/booking/service_test.go`，DB）覆盖：
- 准备一个 helper：建 admin/owner/renter 用户（用 `user.NewUserRepository(db).Create`）、给 renter 建一辆车（`user.NewVehicleRepository(db).Create`）、建一个 confirmed-active spot owned by owner（`spot.NewSpotRepository(db).Create`）、给 spot 加一条 active availability rule（`spot.NewRuleRepository(db).Create`）。Notifier 用一个收集消息的 fake（实现 `notify.Notifier`，把 Message 存切片，便于断言通知发了）。
- `CreateBooking` auto 规则 → 返回 confirmed booking + pass，pass.PassCode 非空、status valid；通知里有给 renter 和 owner 的。
- `CreateBooking` approval 规则 → pending_approval，pass 为 nil；通知里有给 owner 的 `booking_approval_request`。
- `CreateBooking` 与已有 confirmed booking 时间重叠 → Conflict。
- `CreateBooking` 车不属于 renter / 规则不覆盖窗口 / spot 非 confirmed → 各对应错误。
- `ApproveBooking`：owner 审批 pending → confirmed + pass；非 owner → Forbidden；已 confirmed 的再审 → Conflict；审批时若该时段已被别的 confirmed booking 占了 → Conflict。
- `RejectBooking`：→ rejected + note。
- `CancelBooking`：renter 取消 confirmed（pass 被 revoke）；非本人非 admin → Forbidden；已 completed → Conflict。
- `MarkEntry`/`MarkExit`：confirmed → in_progress（entered_at set，pass used）→ completed（exited_at set）；若 exit 时已超过 end_at，amount 增加超时费；非法状态转移 → Conflict。
- 访客：`CreateVisitorLink` by owner；`GetVisitorLink` 可用/过期/超次/disabled 各分支；`CreateVisitorBooking` → confirmed visitor booking（amount 0）+ pass，link.used_count 增 1；超过 max_uses 后再建 → Conflict；`GetVisitorPass` 取到。`DisableVisitorLink`。
- sweep：造一个 in_progress 且 end_at 过去的 booking → `RunOverdueSweep(now)` 处理 1 个、状态变 overdue；`MarkExit` 后 amount 含超时费。造一个 confirmed 且 end_at 过去的 → `RunNoShowSweep` 处理 1 个、状态 completed、amount 0、pass revoked。造一个 valid 且 valid_to 过去的 pass → `RunExpirePasses` 处理 1 个。造一个 in_progress、end_at 在 now..now+lead 之间、reminder_sent=0 的 → `RunReminders(now)` 处理 1 个、reminder_sent 变 true、通知里有 `booking_ending_soon`。

（测试代码量较大；实现者按上述清单写齐。复用 `mustTime` helper —— 它定义在 Task 3 的 `pricing_test.go` 里，同属 `booking_test` 包。Fake notifier 例子：
```go
type fakeNotifier struct{ msgs []notify.Message }
func (f *fakeNotifier) Send(_ context.Context, m notify.Message) error { f.msgs = append(f.msgs, m); return nil }
func (f *fakeNotifier) has(tmpl string) bool { for _, m := range f.msgs { if m.Template == tmpl { return true } }; return false }
```
）

- [ ] 实现 `internal/booking/service.go` 按上述规格；TDD。提交：`git add internal/booking/service.go internal/booking/service_test.go && git commit -m "feat: booking service (create/approve/cancel/entry/exit/visitor/sweeps) with tests"`

---

## Task 7: 订单 HTTP handlers 与路由

**Files:** Create `internal/booking/handler.go`.

复用 P2 handler 的写法：本地 `currentUserID(c)`（从 `c.Get(middleware.CurrentUserKey)` 取 `*user.User`）、`currentUserIsAdmin(c)`（取 `*user.User` 后 `.HasRole(user.RoleAdmin)`）、`parseID(c,name)`、RFC3339 解析（`time.Parse(time.RFC3339, s)`）。

视图（在 handler.go 定义）：
```go
type bookingView struct {
	ID               uint    `json:"id"`
	SpotID           uint    `json:"spot_id"`
	RenterUserID     uint    `json:"renter_user_id"`
	VehicleID        uint    `json:"vehicle_id"`
	VisitorName      string  `json:"visitor_name"`
	VisitorPhone     string  `json:"visitor_phone"`
	VisitorPlate     string  `json:"visitor_plate"`
	Source           string  `json:"source"`
	StartAt          string  `json:"start_at"`
	EndAt            string  `json:"end_at"`
	Status           string  `json:"status"`
	Unit             string  `json:"unit"`
	UnitPriceCents   int64   `json:"unit_price_cents"`
	DurationMinutes  int     `json:"duration_minutes"`
	AmountCents      int64   `json:"amount_cents"`
	OverdueRateCents int64   `json:"overdue_rate_cents"`
	DealMode         string  `json:"deal_mode"`
	EnteredAt        *string `json:"entered_at"`
	ExitedAt         *string `json:"exited_at"`
	CancelNote       string  `json:"cancel_note"`
	CreatedAt        string  `json:"created_at"`
}
type passView struct {
	ID        uint   `json:"id"`
	BookingID uint   `json:"booking_id"`
	SpotCode  string `json:"spot_code"`
	PlateNo   string `json:"plate_no"`
	ValidFrom string `json:"valid_from"`
	ValidTo   string `json:"valid_to"`
	PassCode  string `json:"pass_code"`
	Status    string `json:"status"`
}
type bookingWithPassView struct {
	Booking bookingView `json:"booking"`
	Pass    *passView   `json:"pass"`
}
type visitorLinkView struct {
	ID        uint   `json:"id"`
	Token     string `json:"token"`
	SpotID    uint   `json:"spot_id"`
	MaxUses   int    `json:"max_uses"`
	UsedCount int    `json:"used_count"`
	ExpiresAt string `json:"expires_at"`
	Status    string `json:"status"`
}
```
转换辅助 `toBookingView`/`toPassView`（`*time.Time` → `*string` RFC3339；`time.Time` → RFC3339 字符串）/`toVisitorLinkView`，以及 `toBookingWithPass(b, p)`（p 可 nil）。

路由（`RegisterRoutes(api *gin.RouterGroup)`）：

认证用户（`RequireAuth`）：
- `POST /api/bookings` body `{spot_id, vehicle_id, start, end}`（start/end RFC3339）→ 201 `{data: bookingWithPassView}`
- `GET /api/me/bookings?as=renter|owner&status=` → 200 `{data:[bookingView]}`（默认 as=renter）
- `GET /api/bookings/:id` → 200 `{data: bookingWithPassView}`（必须是 renter / 该 spot 的 owner / admin）
- `POST /api/bookings/:id/cancel` body `{note}` → 200 `{data: bookingView}`
- `POST /api/bookings/:id/approve` → 200 `{data: bookingWithPassView}`（只有该 spot owner）
- `POST /api/bookings/:id/reject` body `{note}` → 200 `{data: bookingView}`（只有该 spot owner）
- `POST /api/me/spots/:id/visitor-links` body `{max_uses, valid_hours}` → 201 `{data: visitorLinkView}`
- `GET /api/me/spots/:id/visitor-links` → 200 `{data:[visitorLinkView]}`
- `POST /api/me/visitor-links/:id/disable` → 204

物业/保安（`RequireAuth` + `RequireRole(user.RoleAdmin)`）：
- `GET /api/admin/bookings?status=&spot_id=` → 200 `{data:[bookingView]}`
- `GET /api/admin/passes/:passCode` → 200 `{data: bookingWithPassView}`（pass + booking）
- `POST /api/admin/passes/:passCode/enter` → 200 `{data: bookingWithPassView}`
- `POST /api/admin/passes/:passCode/exit` → 200 `{data: bookingWithPassView}`

访客（公开，**不挂任何鉴权中间件**）：
- `GET /api/visitor/links/:token` → 200 `{data: {link: visitorLinkView, spot: {id, code, area, owner_nickname?}}}`（owner_nickname 可省，简单返回 `{id, code, area}` 即可）
- `POST /api/visitor/links/:token/bookings` body `{visitor_name, visitor_phone, visitor_plate, start, end}` → 201 `{data: bookingWithPassView}`
- `GET /api/visitor/passes/:passCode` → 200 `{data: passView}`

handler 函数照 P2 的模式写：解析 body → 调 service → `httpx.Error(c, err)` 或 `httpx.Respond/Created/NoContent`。`POST /api/bookings/:id/cancel` 里 `isAdmin := currentUserIsAdmin(c)`，调 `svc.CancelBooking(currentUserID(c), isAdmin, id, note)`。`approve`/`reject` 调对应方法用 `currentUserID(c)` 作 ownerUserID（service 内部校验是不是真 owner）。`GET /api/bookings/:id` 调 `svc.GetBooking(currentUserID(c), currentUserIsAdmin(c), id)`。

⚠️ 注意访客路由组：`api.Group("/visitor")` **不要**加 `RequireAuth`。它和已有的 `/api/me`、`/api/admin`、`/api/spots`、`/api/bookings` 不冲突（不同前缀段）。

- [ ] `go build ./...` && `go vet ./...`，提交：`git add internal/booking/handler.go && git commit -m "feat: booking http handlers and routes"`

---

## Task 8: 接入 router、main、cron

**Files:** Modify `internal/server/router.go`, `cmd/server/main.go`.

- [ ] **router.go**：`Deps` 增加 `BookingHandler *booking.Handler`（import `internal/booking`）；`New` 里在 spot 之后 `d.BookingHandler.RegisterRoutes(api)`。

- [ ] **main.go**：在 spot 模块装配之后，加 booking 模块与 cron：
```go
	notifier := notify.NewLogNotifier(logger) // 之前是 _ = ...，现在真用上
	bookingSvc := booking.NewService(
		booking.NewBookingRepository(db), booking.NewPassRepository(db), booking.NewVisitorLinkRepository(db),
		spot.NewSpotRepository(db), spot.NewRuleRepository(db),
		user.NewVehicleRepository(db), userRepo,
		notifier, db,
		cfg.OverdueRatePerHourCents, cfg.ReminderLeadMinutes, cfg.VisitorLinkDefaultHours,
	)
	// ... server.New(server.Deps{..., BookingHandler: booking.NewHandler(bookingSvc, auth)})

	// cron
	sched := cron.New(logger)
	interval := time.Duration(cfg.CronIntervalSeconds) * time.Second
	sched.AddJob("overdue_sweep", interval, func() { if _, err := bookingSvc.RunOverdueSweep(time.Now().UTC()); err != nil { logger.Error("overdue_sweep", "err", err) } })
	sched.AddJob("noshow_sweep", interval, func() { if _, err := bookingSvc.RunNoShowSweep(time.Now().UTC()); err != nil { logger.Error("noshow_sweep", "err", err) } })
	sched.AddJob("expire_passes", interval, func() { if _, err := bookingSvc.RunExpirePasses(time.Now().UTC()); err != nil { logger.Error("expire_passes", "err", err) } })
	sched.AddJob("reminders", interval, func() { if _, err := bookingSvc.RunReminders(time.Now().UTC()); err != nil { logger.Error("reminders", "err", err) } })
	sched.Start(context.Background())
```
（import `context`、`time`、`internal/platform/cron`、`internal/booking`。`logger` 已有。注意之前 main.go 里那行 `_ = notify.NewLogNotifier(logger)` 要改成真正赋值给 `notifier` 并传进 booking service。）

- [ ] **冒烟**（dev env，同 P2 加上不变的几个）：起服务 → admin 登录 → 用 P2 的接口建一个 spot、走声明+审批让某 owner 拥有它、给它加一条覆盖近期某窗口的 `auto` 规则（用 `start_at`/`end_at` 设成"明天 08:00–20:00"之类）→ 用 renter 登录 → 给 renter 加一辆车（`POST /api/me/vehicles`）→ `POST /api/bookings` 下单 → 应返回 confirmed + pass → `GET /api/bookings/:id` 能看到 → admin `POST /api/admin/passes/:passCode/enter` → 状态 in_progress → `.../exit` → completed。（这一串可以用 shell + python 解析 token/id 串起来；若太繁琐，至少验证下单返回 confirmed+pass、enter/exit 流转正确。）

- [ ] `go build ./...` && `go vet ./...`，提交：`git add internal/server/router.go cmd/server/main.go && git commit -m "feat: wire booking module and cron into server"`

---

## Task 9: HTTP 集成测试

**Files:** Modify `internal/server/router_test.go`.

- [ ] `newTestServer` 再加返回 `*booking.Service`（成 `(*gin.Engine, *user.Service, *gorm.DB, *spot.Service, *booking.Service)`），内部构造 booking 模块（notifier 用 `notify.NewLogNotifier(slog.New(slog.NewTextHandler(io.Discard, nil)))` 或直接复用一个；参数 overdueRate=1000、reminderLead=30、visitorHours=24），把 `BookingHandler` 传给 `server.Deps`。更新所有调用点（多数 `_`）。新增 import：`internal/booking`、`io`、`log/slog`（若 newTestServer 里要静默 logger）。
- [ ] 新增测试：
  - `TestBookingAutoFlow`：admin 登录并 EnsureAdmin；用 service 直接造数据更省事——可在测试里用返回的 `*spot.Service` 和 `*gorm.DB` 直接建 spot/规则/确认归属（或走 HTTP）。最简：用返回的 `*gorm.DB` + repo 直接插一个 owner 用户、一个 confirmed-active spot（owner_user_id=该 owner）、一条 auto 的 availability rule 覆盖 `2026-06-01 08:00..20:00`；renter 登录、`POST /api/me/vehicles` 加车、`POST /api/bookings {spot_id, vehicle_id, start:"2026-06-01T09:00:00Z", end:"2026-06-01T12:00:00Z"}` → 201，解析出 `data.booking.status == "confirmed"`、`data.pass.pass_code != ""`；`GET /api/bookings/:id` → 200；admin `POST /api/admin/passes/{passCode}/enter` → `status == "in_progress"`；`.../exit` → `status == "completed"`。再测一条 approval 规则的 spot：下单 → `status == "pending_approval"`、`pass == null`；非 owner `POST /api/bookings/:id/approve` → 403；（用对应 owner 的 token）approve → 200 `confirmed`+pass。
  - `TestBookingCancel`：下单（auto）→ confirmed；renter `POST /api/bookings/:id/cancel` → 200 `cancelled`；再 enter 该 pass → 应失败（pass revoked / booking not confirmed），断言非 200。
  - `TestVisitorFlow`：建一个 owner + confirmed-active spot；owner 登录 `POST /api/me/spots/{id}/visitor-links {max_uses:1, valid_hours:48}` → 201，拿 token；不带 token 头 `GET /api/visitor/links/{token}` → 200；`POST /api/visitor/links/{token}/bookings {visitor_name:"客", visitor_plate:"京A9", start, end}` → 201 `confirmed`+pass，`amount_cents == 0`；再 `POST` 一次（超 max_uses）→ 非 201（409）；`GET /api/visitor/passes/{passCode}` → 200。
  - `TestSweepsViaService`：用返回的 `*booking.Service` 直接造一个 in_progress 且 end_at 在过去的 booking（直接 repo 插），`svc.RunOverdueSweep(笃定的 now)` → 返回 1；重查该 booking 状态 `overdue`。（这条不走 HTTP，直接验证 sweep。）
- [ ] `go test ./... -p 1 -count=1`（exported TEST_*）全绿、无 skip。提交：`git add internal/server/router_test.go && git commit -m "test: booking & visitor http integration tests"`

---

## 完成标准
- `go build ./...`、`go vet ./...` 通过。
- `go test ./... -p 1 -count=1`（已 export TEST_*）全绿、无 skip：含 `internal/booking`（pricing + repository + service）、`internal/platform/cron`、`internal/server` 新增的 booking/visitor 集成测试。
- 冒烟：租客能对 auto 车位下单即得 confirmed+凭证、对 approval 车位下单待审、业主能审批/拒绝、租客能取消、保安能 enter/exit、业主能发访客链接、访客能免登录建单拿凭证、sweep 能标记超时/未到/过期凭证/发提醒。
- 所有改动分多次提交。

---

## 自检备注（写计划时已核对）
- **import 方向**：`internal/booking` import `internal/spot`、`internal/user`、`internal/platform/{httpx,notify}`、`internal/platform/middleware`（handler 里）；`spot`/`user` 不 import `booking`；`internal/server` import `booking`、`spot`、`user`；`internal/platform/cron` 不 import 业务包。无环。
- **类型一致性**：`booking.NewService(...)` 的完整参数顺序在 Task 6 定下（`bookings,passes,links,spots*,rules*,vehicles*,users*,notifier,db,overdueRatePerHourCents int64,reminderLeadMinutes int,visitorLinkDefaultHours int`），Task 8（main）与 Task 9（router_test）必须按这个顺序调；`booking.NewHandler(*Service,*middleware.Auth)`；`server.Deps{Auth,UserHandler,SpotHandler,BookingHandler}`；`cron.New(logger)`/`AddJob(name,every,fn)`/`Start(ctx)`。仓储方法名（`HasActiveOverlap`/`ListOverdueCandidates`/`ListNoShowCandidates`/`ListReminderCandidates`/`FindByCode`/`FindByBooking`/`FindByToken`/`ListBySpot`/`ListExpireCandidates` 等）在仓储与服务间一致。
- **依赖现有 API**：用到了 `spot.SpotRepository.FindByID`、`spot.RuleRepository.ListActiveBySpot`（Task 5 要给它补 `Order("id ASC")` —— 它在 P2 里没指定顺序，请在 P3 Task 5 里改 `internal/spot/repository.go` 的 `ListActiveBySpot` 加上 `Order("id ASC")` 并提交，commit message 里说明；如不想动 P2 代码，则在 booking service 选规则前自己按 `rule.ID` 排序）、`user.VehicleRepository.GetOwned`、`spot.RuleCovers`、`spot.AvailabilityRule` 字段、`spot.ParkingSpot{Code,OwnerUserID,OwnershipStatus,Status}`、`user.User.HasRole`。
- **金额**：`int64` 分；访客单 `amount_cents = 0`；未到 `amount_cents = 0`；超时附加费在 `MarkExit` 时叠加。**时间**：UTC；API 时刻 RFC3339；DSN 带 `loc=UTC&parseTime=true`。
- **并发**：下单/审批/访客建单/进出场/取消都在 `db.Transaction` 内，内部 `NewXxxRepository(tx)`；重叠检查 `HasActiveOverlap` 在事务内 + 唯一约束兜不住时间重叠（这是逻辑约束），可接受 MVP 级别的竞态窗口（极小）。
- **cron**：sweep 方法幂等、接收 `now` 参数便于测试；调度器对 panic recover。
- **测试清表**：Task 1 已把 `bookings`/`access_passes`/`visitor_links` 加进 `TruncateAll`。
- **`reminderLeadMinutes` 参数**：注意 Task 6 正文中途修正过——`NewService` 一定要带 `reminderLeadMinutes int`，否则 `RunReminders` 无从取 lead。
