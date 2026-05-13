# P2 — 车位 + 归属审核 + 空闲规则 + 可租查询 实现计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 在 P1 基础上加入车位领域：物业创建/导入车位，业主自助声明归属、物业审核绑定，业主为名下车位设置空闲规则（每周重复 / 单次时段、自动成交 / 需审批、单价），以及租客按区域+时间窗口查询可租车位。

**Architecture:** 沿用 P1 的模块化单体与三层（handler → service → repository）。新增 `internal/spot` 领域包；`internal/spot` 可以 import `internal/user`（无环）。空闲规则对某时间窗口的"覆盖判断"抽成纯函数 `RuleCovers`，便于无 DB 单测。金额一律用 `int64` 表示分（cents），时间窗口里"每周规则"用 0–1440 的分钟数表示一天内的起止。

**Tech Stack:** 同 P1（Go + Gin + GORM + MySQL + golang-migrate）。无新依赖。

前置：P1 已合入 `main`，包含 `internal/platform/{config,database,jwt,wechat,notify,httpx,middleware}`、`internal/testsupport`、`internal/user`（`User`/`UserRole`/`Vehicle` 模型，`UserRepository`（`Create`/`FindByID`/`FindByOpenID`/`AddRole`/`RemoveRole`/`SetStatus`/`UpdateProfile`/`Search`），`Service`，常量 `RoleOwner`/`RoleAdmin`/`StatusActive`/`StatusFrozen`）、`internal/server`（`server.Deps{Auth *middleware.Auth; UserHandler *user.Handler}` + `server.New(Deps)`）、`cmd/server/main.go`。`middleware`：`NewAuth(jm *pjwt.Manager, finder UserFinder)` 其中 `UserFinder = func(uint)(AuthUser,error)`、`AuthUser` 接口（`GetID()/GetStatus()/HasRole(string)`）、`RequireAuth()`、`RequireRole(string)`、`CurrentUser(c) AuthUser`（其动态类型是 `*user.User`）、导出常量 `CurrentUserKey`。`httpx`：`APIError` + `BadRequest/Unauthorized/Forbidden/NotFound/Conflict(code,msg)` + `Respond/Created/NoContent/Error`。

约定（与 P1 一致）：
- 本地 MySQL `127.0.0.1:3306`，db/user/pass = `parklink`。DB 测试前 export `TEST_DATABASE_DSN='parklink:parklink@tcp(127.0.0.1:3306)/parklink?parseTime=true&loc=UTC&charset=utf8mb4'`、`TEST_MIGRATE_DSN='mysql://parklink:parklink@tcp(127.0.0.1:3306)/parklink?multiStatements=true'`。
- 每个任务遵循 TDD（先写失败测试 → 跑确认失败 → 实现 → 跑确认通过 → 提交）。每个任务后 `go build ./...` + `go vet ./...`。
- 时间统一 UTC（DSN 已带 `loc=UTC&parseTime=true`）。

---

## File Structure

```
migrations/0002_spots.up.sql            parking_spots / spot_ownership_claims / availability_rules
migrations/0002_spots.down.sql
internal/testsupport/db.go              [MODIFY] TruncateAll 增加新表
internal/spot/model.go                  ParkingSpot / SpotOwnershipClaim / AvailabilityRule 模型 + 常量 + 校验辅助
internal/spot/availability.go           RuleCovers(rule, from, to) 纯函数 + 分钟换算辅助
internal/spot/availability_test.go      RuleCovers 单测（无 DB）
internal/spot/repository.go             SpotRepository / ClaimRepository / RuleRepository
internal/spot/repository_test.go        仓储测试（DB）
internal/spot/service.go                SpotService（车位、声明、审核、规则、可租查询）
internal/spot/service_test.go           服务测试（DB）
internal/spot/handler.go                Gin handlers + RegisterRoutes
internal/server/router.go               [MODIFY] Deps 增加 SpotHandler
cmd/server/main.go                      [MODIFY] 装配 spot 模块
internal/server/router_test.go          [MODIFY] 增加 spot 相关集成测试 + newTestServer 暴露 spot service
```

---

## 数据模型说明（落进迁移与 model.go）

- **parking_spots**：`id`、`code`（车位编号，唯一）、`area`（区域/楼栋，可空字符串默认 ''）、`ref_owner_name`（导入名单里的业主姓名/房号，仅作审核参照，默认 ''）、`owner_user_id`（BIGINT UNSIGNED，可空 = 0 表示未绑定）、`ownership_status`（`unclaimed` / `pending` / `confirmed` / `frozen`，默认 `unclaimed`）、`status`（`active` / `disabled`，默认 `active`）、`created_at`、`updated_at`。
- **spot_ownership_claims**：`id`、`spot_id`、`user_id`、`proof`（VARCHAR(512)，业主填的材料说明，默认 ''）、`status`（`pending` / `approved` / `rejected`，默认 `pending`）、`reviewer_user_id`（可空 = 0）、`review_note`（VARCHAR(255)，默认 ''）、`reviewed_at`（DATETIME NULL）、`created_at`。
- **availability_rules**：`id`、`spot_id`、`kind`（`weekly` / `one_off`）、`weekday`（INT，0=周日..6=周六，仅 weekly 用，one_off 时 0）、`start_minute`/`end_minute`（INT，0..1440，一天内的起止分钟，仅 weekly 用）、`start_at`/`end_at`（DATETIME，仅 one_off 用，weekly 时取零值）、`deal_mode`（`auto` / `approval`）、`unit`（`hour` / `day` / `month`）、`price_cents`（BIGINT，单价，单位分，>0）、`effective_from`/`effective_to`（DATE NULL，生效起止日期；null 表示不限）、`status`（`active` / `disabled`，默认 `active`）、`created_at`。

注：设计文档里 parking_spots 提到的 `default_pricing` 不单独建——单价放在 availability_rules 上即可（YAGNI）。

约束：parking_spots.code 唯一；availability_rules、spot_ownership_claims 各加 `KEY idx_*_spot (spot_id)`，claims 再加 `KEY idx_claims_user (user_id)`、`KEY idx_claims_status (status)`。

---

## Task 1: 迁移 0002 + 测试清表

**Files:**
- Create: `migrations/0002_spots.up.sql`, `migrations/0002_spots.down.sql`
- Modify: `internal/testsupport/db.go`

- [ ] **Step 1: 写 up 迁移**

`migrations/0002_spots.up.sql`:
```sql
CREATE TABLE parking_spots (
  id               BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  code             VARCHAR(32)  NOT NULL,
  area             VARCHAR(64)  NOT NULL DEFAULT '',
  ref_owner_name   VARCHAR(64)  NOT NULL DEFAULT '',
  owner_user_id    BIGINT UNSIGNED NOT NULL DEFAULT 0,
  ownership_status VARCHAR(16)  NOT NULL DEFAULT 'unclaimed',
  status           VARCHAR(16)  NOT NULL DEFAULT 'active',
  created_at       DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
  updated_at       DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  UNIQUE KEY uk_parking_spots_code (code),
  KEY idx_parking_spots_owner (owner_user_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE spot_ownership_claims (
  id               BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  spot_id          BIGINT UNSIGNED NOT NULL,
  user_id          BIGINT UNSIGNED NOT NULL,
  proof            VARCHAR(512) NOT NULL DEFAULT '',
  status           VARCHAR(16)  NOT NULL DEFAULT 'pending',
  reviewer_user_id BIGINT UNSIGNED NOT NULL DEFAULT 0,
  review_note      VARCHAR(255) NOT NULL DEFAULT '',
  reviewed_at      DATETIME     NULL,
  created_at       DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  KEY idx_claims_spot (spot_id),
  KEY idx_claims_user (user_id),
  KEY idx_claims_status (status)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE availability_rules (
  id             BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  spot_id        BIGINT UNSIGNED NOT NULL,
  kind           VARCHAR(16) NOT NULL,
  weekday        INT         NOT NULL DEFAULT 0,
  start_minute   INT         NOT NULL DEFAULT 0,
  end_minute     INT         NOT NULL DEFAULT 0,
  start_at       DATETIME    NULL,
  end_at         DATETIME    NULL,
  deal_mode      VARCHAR(16) NOT NULL,
  unit           VARCHAR(16) NOT NULL,
  price_cents    BIGINT      NOT NULL,
  effective_from DATE        NULL,
  effective_to   DATE        NULL,
  status         VARCHAR(16) NOT NULL DEFAULT 'active',
  created_at     DATETIME    NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  KEY idx_rules_spot (spot_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
```

- [ ] **Step 2: 写 down 迁移**

`migrations/0002_spots.down.sql`:
```sql
DROP TABLE IF EXISTS availability_rules;
DROP TABLE IF EXISTS spot_ownership_claims;
DROP TABLE IF EXISTS parking_spots;
```

- [ ] **Step 3: 改 TruncateAll**

在 `internal/testsupport/db.go` 的 `TruncateAll` 里，把 `tables` 切片改成（新表放前面，整体仍然先子后父无所谓——这里都做了 `SET FOREIGN_KEY_CHECKS=0`）：
```go
	tables := []string{
		"availability_rules", "spot_ownership_claims", "parking_spots",
		"vehicles", "user_roles", "users",
	}
```

- [ ] **Step 4: 验证并提交**

Run: `go build ./...`（迁移文件不参与编译，但确认没破坏 embed）。然后用 DB 跑一下迁移生效（任何已有的 DB 测试即可，比如 `go test ./internal/user/... -count=1` 在 export 了 TEST_* 之后——它会调用 `database.Migrate` 把 0002 也跑上）。
```bash
git add migrations/0002_spots.up.sql migrations/0002_spots.down.sql internal/testsupport/db.go
git commit -m "feat: migration 0002 (parking_spots, ownership_claims, availability_rules)"
```

---

## Task 2: 车位领域模型

**Files:**
- Create: `internal/spot/model.go`

- [ ] **Step 1: 写 model.go**

`internal/spot/model.go`:
```go
package spot

import "time"

// Spot ownership_status
const (
	OwnershipUnclaimed = "unclaimed"
	OwnershipPending   = "pending"
	OwnershipConfirmed = "confirmed"
	OwnershipFrozen    = "frozen"
)

// Spot status
const (
	SpotActive   = "active"
	SpotDisabled = "disabled"
)

// Claim status
const (
	ClaimPending  = "pending"
	ClaimApproved = "approved"
	ClaimRejected = "rejected"
)

// AvailabilityRule kind / deal_mode / unit
const (
	RuleWeekly = "weekly"
	RuleOneOff = "one_off"

	DealAuto     = "auto"
	DealApproval = "approval"

	UnitHour  = "hour"
	UnitDay   = "day"
	UnitMonth = "month"
)

type ParkingSpot struct {
	ID              uint   `gorm:"primaryKey"`
	Code            string
	Area            string
	RefOwnerName    string `gorm:"column:ref_owner_name"`
	OwnerUserID     uint   `gorm:"column:owner_user_id"` // 0 = unbound
	OwnershipStatus string `gorm:"column:ownership_status"`
	Status          string
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

func (ParkingSpot) TableName() string { return "parking_spots" }

type SpotOwnershipClaim struct {
	ID             uint   `gorm:"primaryKey"`
	SpotID         uint   `gorm:"column:spot_id"`
	UserID         uint   `gorm:"column:user_id"`
	Proof          string
	Status         string
	ReviewerUserID uint       `gorm:"column:reviewer_user_id"`
	ReviewNote     string     `gorm:"column:review_note"`
	ReviewedAt     *time.Time `gorm:"column:reviewed_at"`
	CreatedAt      time.Time
}

func (SpotOwnershipClaim) TableName() string { return "spot_ownership_claims" }

type AvailabilityRule struct {
	ID            uint   `gorm:"primaryKey"`
	SpotID        uint   `gorm:"column:spot_id"`
	Kind          string
	Weekday       int
	StartMinute   int        `gorm:"column:start_minute"`
	EndMinute     int        `gorm:"column:end_minute"`
	StartAt       *time.Time `gorm:"column:start_at"`
	EndAt         *time.Time `gorm:"column:end_at"`
	DealMode      string     `gorm:"column:deal_mode"`
	Unit          string
	PriceCents    int64      `gorm:"column:price_cents"`
	EffectiveFrom *time.Time `gorm:"column:effective_from"`
	EffectiveTo   *time.Time `gorm:"column:effective_to"`
	Status        string
	CreatedAt     time.Time
}

func (AvailabilityRule) TableName() string { return "availability_rules" }

func ValidDealMode(m string) bool { return m == DealAuto || m == DealApproval }
func ValidUnit(u string) bool     { return u == UnitHour || u == UnitDay || u == UnitMonth }
```

- [ ] **Step 2: 构建并提交**

Run: `go build ./...`
```bash
git add internal/spot/model.go
git commit -m "feat: spot domain models"
```

---

## Task 3: 空闲规则覆盖判断（TDD，纯函数）

**Files:**
- Create: `internal/spot/availability.go`, `internal/spot/availability_test.go`

语义：`RuleCovers(rule, from, to)` 判断 `[from, to)` 这个时间窗口是否完全落在该规则允许的可租范围内。规则必须 `status == active`。生效日期：若 `EffectiveFrom != nil` 且 `from` 的日期早于它 → false；若 `EffectiveTo != nil` 且 `to` 的日期晚于它 → false（按 UTC 日期比较）。
- `kind == one_off`：要求 `rule.StartAt != nil && rule.EndAt != nil`，且 `!from.Before(*rule.StartAt) && !to.After(*rule.EndAt)`。
- `kind == weekly`：要求 `from` 与 `to` 在**同一 UTC 日历日**（`to` 等于次日 00:00 也算同一天的窗口结束——见实现里的处理），且 `from` 的 UTC 星期等于 `rule.Weekday`，且 `minutesOf(from) >= rule.StartMinute` 且 `endMinutesOf(from,to) <= rule.EndMinute`。其中 `minutesOf(t)` = `t.Hour()*60 + t.Minute()`（按 UTC）；`endMinutesOf(from,to)`：若 `to` 与 `from` 同一天则等于 `minutesOf(to)`，若 `to` 恰为 `from` 次日 00:00 则等于 1440，否则该窗口跨多日 → 返回一个一定大于任何 EndMinute 的值（如 99999）使其判 false。`from` 必须严格早于 `to`。
- 其它非法 `kind` → false。

- [ ] **Step 1: 写失败测试**

`internal/spot/availability_test.go`:
```go
package spot_test

import (
	"testing"
	"time"

	"github.com/majh/park-link/internal/spot"
)

func ts(s string) time.Time {
	t, err := time.Parse("2006-01-02 15:04", s)
	if err != nil {
		panic(err)
	}
	return t.UTC()
}
func tp(s string) *time.Time { v := ts(s); return &v }
func dp(s string) *time.Time {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		panic(err)
	}
	v := t.UTC()
	return &v
}

func TestRuleCovers_OneOff(t *testing.T) {
	r := spot.AvailabilityRule{
		Kind: spot.RuleOneOff, Status: spot.SpotActive,
		StartAt: tp("2026-06-01 08:00"), EndAt: tp("2026-06-01 20:00"),
		DealMode: spot.DealAuto, Unit: spot.UnitHour, PriceCents: 500,
	}
	if !spot.RuleCovers(r, ts("2026-06-01 09:00"), ts("2026-06-01 12:00")) {
		t.Fatal("expected covered")
	}
	if spot.RuleCovers(r, ts("2026-06-01 07:00"), ts("2026-06-01 09:00")) {
		t.Fatal("expected not covered (starts too early)")
	}
	if spot.RuleCovers(r, ts("2026-06-01 18:00"), ts("2026-06-01 21:00")) {
		t.Fatal("expected not covered (ends too late)")
	}
	if spot.RuleCovers(r, ts("2026-06-02 09:00"), ts("2026-06-02 12:00")) {
		t.Fatal("expected not covered (wrong day)")
	}
}

func TestRuleCovers_Weekly(t *testing.T) {
	// 2026-06-01 is a Monday => weekday 1
	r := spot.AvailabilityRule{
		Kind: spot.RuleWeekly, Status: spot.SpotActive,
		Weekday: 1, StartMinute: 8 * 60, EndMinute: 18 * 60,
		DealMode: spot.DealApproval, Unit: spot.UnitHour, PriceCents: 600,
	}
	if !spot.RuleCovers(r, ts("2026-06-01 09:00"), ts("2026-06-01 17:00")) {
		t.Fatal("expected covered")
	}
	if !spot.RuleCovers(r, ts("2026-06-08 08:00"), ts("2026-06-08 18:00")) { // next Monday, exact bounds
		t.Fatal("expected covered (boundaries inclusive)")
	}
	if spot.RuleCovers(r, ts("2026-06-02 09:00"), ts("2026-06-02 17:00")) { // Tuesday
		t.Fatal("expected not covered (wrong weekday)")
	}
	if spot.RuleCovers(r, ts("2026-06-01 07:30"), ts("2026-06-01 09:00")) {
		t.Fatal("expected not covered (too early)")
	}
	if spot.RuleCovers(r, ts("2026-06-01 09:00"), ts("2026-06-02 09:00")) { // spans 2 days
		t.Fatal("expected not covered (multi-day)")
	}
}

func TestRuleCovers_EffectiveWindow(t *testing.T) {
	r := spot.AvailabilityRule{
		Kind: spot.RuleWeekly, Status: spot.SpotActive,
		Weekday: 1, StartMinute: 0, EndMinute: 1440,
		DealMode: spot.DealAuto, Unit: spot.UnitDay, PriceCents: 1000,
		EffectiveFrom: dp("2026-06-08"), EffectiveTo: dp("2026-06-30"),
	}
	if spot.RuleCovers(r, ts("2026-06-01 09:00"), ts("2026-06-01 10:00")) {
		t.Fatal("expected not covered (before effective_from)")
	}
	if !spot.RuleCovers(r, ts("2026-06-08 09:00"), ts("2026-06-08 10:00")) {
		t.Fatal("expected covered (in window)")
	}
}

func TestRuleCovers_InactiveOrBadInput(t *testing.T) {
	r := spot.AvailabilityRule{Kind: spot.RuleOneOff, Status: spot.SpotDisabled, StartAt: tp("2026-06-01 00:00"), EndAt: tp("2026-06-02 00:00")}
	if spot.RuleCovers(r, ts("2026-06-01 09:00"), ts("2026-06-01 10:00")) {
		t.Fatal("expected not covered (rule disabled)")
	}
	r2 := spot.AvailabilityRule{Kind: spot.RuleOneOff, Status: spot.SpotActive, StartAt: tp("2026-06-01 08:00"), EndAt: tp("2026-06-01 20:00")}
	if spot.RuleCovers(r2, ts("2026-06-01 12:00"), ts("2026-06-01 12:00")) {
		t.Fatal("expected not covered (zero-length window)")
	}
}
```
Run `go test ./internal/spot/...` — confirm compile failure (`spot.RuleCovers` undefined).

- [ ] **Step 2: 写实现**

`internal/spot/availability.go`:
```go
package spot

import "time"

// RuleCovers reports whether the window [from, to) lies entirely within what the
// rule permits. The rule must be active; effective_from/effective_to (date,
// inclusive, UTC) are honored. Weekly rules only cover windows that stay within a
// single UTC calendar day.
func RuleCovers(r AvailabilityRule, from, to time.Time) bool {
	if r.Status != SpotActive {
		return false
	}
	if !from.Before(to) {
		return false
	}
	from, to = from.UTC(), to.UTC()
	if r.EffectiveFrom != nil && from.Truncate(24*time.Hour).Before(r.EffectiveFrom.UTC().Truncate(24*time.Hour)) {
		return false
	}
	if r.EffectiveTo != nil {
		// to is exclusive; the last covered instant is just before `to`.
		lastDay := to.Add(-time.Nanosecond).UTC().Truncate(24 * time.Hour)
		if lastDay.After(r.EffectiveTo.UTC().Truncate(24 * time.Hour)) {
			return false
		}
	}
	switch r.Kind {
	case RuleOneOff:
		if r.StartAt == nil || r.EndAt == nil {
			return false
		}
		return !from.Before(r.StartAt.UTC()) && !to.After(r.EndAt.UTC())
	case RuleWeekly:
		if int(from.Weekday()) != r.Weekday {
			return false
		}
		start := minutesOf(from)
		end, ok := endMinutes(from, to)
		if !ok {
			return false
		}
		return start >= r.StartMinute && end <= r.EndMinute
	default:
		return false
	}
}

func minutesOf(t time.Time) int { return t.Hour()*60 + t.Minute() }

// endMinutes returns the window's end expressed as minutes-from-from's-midnight,
// and false if the window leaves from's calendar day (other than ending exactly
// at the next midnight).
func endMinutes(from, to time.Time) (int, bool) {
	fromDay := from.Truncate(24 * time.Hour)
	toDay := to.Truncate(24 * time.Hour)
	switch {
	case toDay.Equal(fromDay):
		return minutesOf(to), true
	case toDay.Equal(fromDay.Add(24*time.Hour)) && to.Equal(toDay):
		return 1440, true
	default:
		return 0, false
	}
}
```

- [ ] **Step 3: 跑测试确认通过**

Run: `go test ./internal/spot/...`
Expected: PASS。

- [ ] **Step 4: 提交**

```bash
git add internal/spot/availability.go internal/spot/availability_test.go
git commit -m "feat: availability rule coverage check with tests"
```

---

## Task 4: 车位仓储（TDD，DB）

**Files:**
- Create: `internal/spot/repository.go`, `internal/spot/repository_test.go`

仓储方法（全部 `(*gorm.DB)` 注入；查不到返回 `nil, nil`）：

`SpotRepository`:
- `Create(s *ParkingSpot) error`
- `FindByID(id uint) (*ParkingSpot, error)`
- `FindByCode(code string) (*ParkingSpot, error)`
- `Update(s *ParkingSpot) error`（`db.Save`）
- `Delete(id uint) error`
- `ListOwnedBy(userID uint) ([]ParkingSpot, error)`（`owner_user_id = ?`，按 id 升序）
- `Search(code, area, ownershipStatus string, limit int) ([]ParkingSpot, error)`（各参数为 "" 时不加该条件；`code`/`area` 用 `LIKE %x%`；按 id desc；limit<=0 或 >200 时取 100）
- `ListConfirmedActive() ([]ParkingSpot, error)`（`ownership_status = 'confirmed' AND status = 'active'`，按 id 升序）—— 给"可租查询"用
- `UpsertByCode(s *ParkingSpot) error`（按 code 冲突时更新 `area`、`ref_owner_name`，不改归属/状态；用 `clause.OnConflict{Columns: []clause.Column{{Name:"code"}}, DoUpdates: clause.AssignmentColumns([]string{"area","ref_owner_name"})}` + `Create`）—— 给批量导入用

`ClaimRepository`:
- `Create(c *SpotOwnershipClaim) error`
- `FindByID(id uint) (*SpotOwnershipClaim, error)`
- `ListByUser(userID uint) ([]SpotOwnershipClaim, error)`（按 id desc）
- `ListByStatus(status string, limit int) ([]SpotOwnershipClaim, error)`（status="" 不加条件；按 id desc；limit 同上规则）
- `ListPendingForSpot(spotID uint) ([]SpotOwnershipClaim, error)`（`spot_id = ? AND status = 'pending'`）
- `Update(c *SpotOwnershipClaim) error`（`db.Save`）
- `HasPendingForSpotByUser(spotID, userID uint) (bool, error)`（用于防重复声明）

`RuleRepository`:
- `Create(r *AvailabilityRule) error`
- `FindByID(id uint) (*AvailabilityRule, error)`
- `ListBySpot(spotID uint) ([]AvailabilityRule, error)`（按 id desc）
- `ListActiveBySpot(spotID uint) ([]AvailabilityRule, error)`（`spot_id = ? AND status = 'active'`）
- `Delete(id uint) error`
- `DeleteBySpot(spotID uint) error`（删车位时清规则）

- [ ] **Step 1: 写失败测试**

`internal/spot/repository_test.go`:
```go
package spot_test

import (
	"testing"

	"github.com/majh/park-link/internal/spot"
	"github.com/majh/park-link/internal/testsupport"
)

func TestSpotRepository_CRUDAndQueries(t *testing.T) {
	db := testsupport.NewDB(t)
	repo := spot.NewSpotRepository(db)

	s := &spot.ParkingSpot{Code: "A-101", Area: "1栋", OwnershipStatus: spot.OwnershipUnclaimed, Status: spot.SpotActive}
	if err := repo.Create(s); err != nil {
		t.Fatalf("create: %v", err)
	}
	if s.ID == 0 {
		t.Fatal("expected id")
	}
	got, err := repo.FindByCode("A-101")
	if err != nil || got == nil || got.ID != s.ID {
		t.Fatalf("find by code: %v %+v", err, got)
	}
	if miss, err := repo.FindByCode("nope"); err != nil || miss != nil {
		t.Fatalf("find missing: %v %+v", err, miss)
	}

	// upsert by code: existing => updates area/ref name only
	if err := repo.UpsertByCode(&spot.ParkingSpot{Code: "A-101", Area: "1栋A", RefOwnerName: "张三"}); err != nil {
		t.Fatalf("upsert existing: %v", err)
	}
	got, _ = repo.FindByCode("A-101")
	if got.Area != "1栋A" || got.RefOwnerName != "张三" || got.OwnershipStatus != spot.OwnershipUnclaimed {
		t.Fatalf("after upsert: %+v", got)
	}
	// upsert by code: new
	if err := repo.UpsertByCode(&spot.ParkingSpot{Code: "B-202", Area: "2栋", RefOwnerName: "李四"}); err != nil {
		t.Fatalf("upsert new: %v", err)
	}
	if b, _ := repo.FindByCode("B-202"); b == nil {
		t.Fatal("expected B-202 created")
	}

	// owned + confirmed-active
	got, _ = repo.FindByCode("A-101")
	got.OwnerUserID = 7
	got.OwnershipStatus = spot.OwnershipConfirmed
	if err := repo.Update(got); err != nil {
		t.Fatalf("update: %v", err)
	}
	owned, _ := repo.ListOwnedBy(7)
	if len(owned) != 1 || owned[0].Code != "A-101" {
		t.Fatalf("owned: %+v", owned)
	}
	ca, _ := repo.ListConfirmedActive()
	if len(ca) != 1 {
		t.Fatalf("confirmed-active: %+v", ca)
	}

	res, _ := repo.Search("", "2栋", "", 0)
	if len(res) != 1 || res[0].Code != "B-202" {
		t.Fatalf("search by area: %+v", res)
	}

	if err := repo.Delete(got.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if x, _ := repo.FindByID(got.ID); x != nil {
		t.Fatal("expected deleted")
	}
}

func TestClaimRepository(t *testing.T) {
	db := testsupport.NewDB(t)
	srepo := spot.NewSpotRepository(db)
	crepo := spot.NewClaimRepository(db)
	s := &spot.ParkingSpot{Code: "C-1", OwnershipStatus: spot.OwnershipUnclaimed, Status: spot.SpotActive}
	_ = srepo.Create(s)

	c := &spot.SpotOwnershipClaim{SpotID: s.ID, UserID: 3, Proof: "房本", Status: spot.ClaimPending}
	if err := crepo.Create(c); err != nil {
		t.Fatalf("create claim: %v", err)
	}
	if ok, _ := crepo.HasPendingForSpotByUser(s.ID, 3); !ok {
		t.Fatal("expected pending claim")
	}
	if ok, _ := crepo.HasPendingForSpotByUser(s.ID, 999); ok {
		t.Fatal("did not expect pending claim for other user")
	}
	byUser, _ := crepo.ListByUser(3)
	if len(byUser) != 1 {
		t.Fatalf("by user: %+v", byUser)
	}
	pend, _ := crepo.ListByStatus(spot.ClaimPending, 0)
	if len(pend) != 1 {
		t.Fatalf("by status: %+v", pend)
	}
	forSpot, _ := crepo.ListPendingForSpot(s.ID)
	if len(forSpot) != 1 {
		t.Fatalf("pending for spot: %+v", forSpot)
	}
	c.Status = spot.ClaimApproved
	if err := crepo.Update(c); err != nil {
		t.Fatalf("update claim: %v", err)
	}
	if got, _ := crepo.FindByID(c.ID); got == nil || got.Status != spot.ClaimApproved {
		t.Fatalf("after update: %+v", got)
	}
}

func TestRuleRepository(t *testing.T) {
	db := testsupport.NewDB(t)
	srepo := spot.NewSpotRepository(db)
	rrepo := spot.NewRuleRepository(db)
	s := &spot.ParkingSpot{Code: "D-1", OwnershipStatus: spot.OwnershipConfirmed, Status: spot.SpotActive, OwnerUserID: 1}
	_ = srepo.Create(s)

	r := &spot.AvailabilityRule{SpotID: s.ID, Kind: spot.RuleWeekly, Weekday: 1, StartMinute: 480, EndMinute: 1080, DealMode: spot.DealAuto, Unit: spot.UnitHour, PriceCents: 500, Status: spot.SpotActive}
	if err := rrepo.Create(r); err != nil {
		t.Fatalf("create rule: %v", err)
	}
	r2 := &spot.AvailabilityRule{SpotID: s.ID, Kind: spot.RuleOneOff, DealMode: spot.DealApproval, Unit: spot.UnitDay, PriceCents: 8000, Status: spot.SpotDisabled}
	_ = rrepo.Create(r2)

	all, _ := rrepo.ListBySpot(s.ID)
	if len(all) != 2 {
		t.Fatalf("all rules: %+v", all)
	}
	act, _ := rrepo.ListActiveBySpot(s.ID)
	if len(act) != 1 || act[0].ID != r.ID {
		t.Fatalf("active rules: %+v", act)
	}
	if err := rrepo.Delete(r.ID); err != nil {
		t.Fatalf("delete rule: %v", err)
	}
	if err := rrepo.DeleteBySpot(s.ID); err != nil {
		t.Fatalf("delete by spot: %v", err)
	}
	left, _ := rrepo.ListBySpot(s.ID)
	if len(left) != 0 {
		t.Fatalf("expected no rules left: %+v", left)
	}
}
```
Run `go test ./internal/spot/... -count=1` (TEST_* exported) — confirm compile failure.

- [ ] **Step 2: 写实现**

`internal/spot/repository.go`:
```go
package spot

import (
	"errors"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func clampLimit(limit int) int {
	if limit <= 0 || limit > 200 {
		return 100
	}
	return limit
}

// --- SpotRepository ---

type SpotRepository struct{ db *gorm.DB }

func NewSpotRepository(db *gorm.DB) *SpotRepository { return &SpotRepository{db: db} }

func (r *SpotRepository) Create(s *ParkingSpot) error { return r.db.Create(s).Error }
func (r *SpotRepository) Update(s *ParkingSpot) error { return r.db.Save(s).Error }
func (r *SpotRepository) Delete(id uint) error        { return r.db.Delete(&ParkingSpot{}, id).Error }

func (r *SpotRepository) FindByID(id uint) (*ParkingSpot, error) {
	var s ParkingSpot
	err := r.db.First(&s, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &s, nil
}

func (r *SpotRepository) FindByCode(code string) (*ParkingSpot, error) {
	var s ParkingSpot
	err := r.db.Where("code = ?", code).First(&s).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &s, nil
}

func (r *SpotRepository) ListOwnedBy(userID uint) ([]ParkingSpot, error) {
	var out []ParkingSpot
	return out, r.db.Where("owner_user_id = ?", userID).Order("id ASC").Find(&out).Error
}

func (r *SpotRepository) ListConfirmedActive() ([]ParkingSpot, error) {
	var out []ParkingSpot
	return out, r.db.Where("ownership_status = ? AND status = ?", OwnershipConfirmed, SpotActive).Order("id ASC").Find(&out).Error
}

func (r *SpotRepository) Search(code, area, ownershipStatus string, limit int) ([]ParkingSpot, error) {
	var out []ParkingSpot
	tx := r.db.Order("id DESC").Limit(clampLimit(limit))
	if code != "" {
		tx = tx.Where("code LIKE ?", "%"+code+"%")
	}
	if area != "" {
		tx = tx.Where("area LIKE ?", "%"+area+"%")
	}
	if ownershipStatus != "" {
		tx = tx.Where("ownership_status = ?", ownershipStatus)
	}
	return out, tx.Find(&out).Error
}

func (r *SpotRepository) UpsertByCode(s *ParkingSpot) error {
	return r.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "code"}},
		DoUpdates: clause.AssignmentColumns([]string{"area", "ref_owner_name"}),
	}).Create(s).Error
}

// --- ClaimRepository ---

type ClaimRepository struct{ db *gorm.DB }

func NewClaimRepository(db *gorm.DB) *ClaimRepository { return &ClaimRepository{db: db} }

func (r *ClaimRepository) Create(c *SpotOwnershipClaim) error { return r.db.Create(c).Error }
func (r *ClaimRepository) Update(c *SpotOwnershipClaim) error { return r.db.Save(c).Error }

func (r *ClaimRepository) FindByID(id uint) (*SpotOwnershipClaim, error) {
	var c SpotOwnershipClaim
	err := r.db.First(&c, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}

func (r *ClaimRepository) ListByUser(userID uint) ([]SpotOwnershipClaim, error) {
	var out []SpotOwnershipClaim
	return out, r.db.Where("user_id = ?", userID).Order("id DESC").Find(&out).Error
}

func (r *ClaimRepository) ListByStatus(status string, limit int) ([]SpotOwnershipClaim, error) {
	var out []SpotOwnershipClaim
	tx := r.db.Order("id DESC").Limit(clampLimit(limit))
	if status != "" {
		tx = tx.Where("status = ?", status)
	}
	return out, tx.Find(&out).Error
}

func (r *ClaimRepository) ListPendingForSpot(spotID uint) ([]SpotOwnershipClaim, error) {
	var out []SpotOwnershipClaim
	return out, r.db.Where("spot_id = ? AND status = ?", spotID, ClaimPending).Find(&out).Error
}

func (r *ClaimRepository) HasPendingForSpotByUser(spotID, userID uint) (bool, error) {
	var n int64
	err := r.db.Model(&SpotOwnershipClaim{}).
		Where("spot_id = ? AND user_id = ? AND status = ?", spotID, userID, ClaimPending).Count(&n).Error
	return n > 0, err
}

// --- RuleRepository ---

type RuleRepository struct{ db *gorm.DB }

func NewRuleRepository(db *gorm.DB) *RuleRepository { return &RuleRepository{db: db} }

func (r *RuleRepository) Create(rule *AvailabilityRule) error { return r.db.Create(rule).Error }
func (r *RuleRepository) Delete(id uint) error                { return r.db.Delete(&AvailabilityRule{}, id).Error }
func (r *RuleRepository) DeleteBySpot(spotID uint) error {
	return r.db.Where("spot_id = ?", spotID).Delete(&AvailabilityRule{}).Error
}

func (r *RuleRepository) FindByID(id uint) (*AvailabilityRule, error) {
	var rule AvailabilityRule
	err := r.db.First(&rule, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &rule, nil
}

func (r *RuleRepository) ListBySpot(spotID uint) ([]AvailabilityRule, error) {
	var out []AvailabilityRule
	return out, r.db.Where("spot_id = ?", spotID).Order("id DESC").Find(&out).Error
}

func (r *RuleRepository) ListActiveBySpot(spotID uint) ([]AvailabilityRule, error) {
	var out []AvailabilityRule
	return out, r.db.Where("spot_id = ? AND status = ?", spotID, SpotActive).Find(&out).Error
}
```

- [ ] **Step 3: 跑测试确认通过**

Run: `go test ./internal/spot/... -count=1`
Expected: PASS。

- [ ] **Step 4: 提交**

```bash
git add internal/spot/repository.go internal/spot/repository_test.go
git commit -m "feat: spot repositories with tests"
```

---

## Task 5: 车位服务层（TDD，DB）

**Files:**
- Create: `internal/spot/service.go`, `internal/spot/service_test.go`

`Service` 依赖：`*SpotRepository`、`*ClaimRepository`、`*RuleRepository`、`*user.UserRepository`（用于审核通过时给业主加 `owner` 角色，以及读用户昵称给车位详情用）、`*gorm.DB`（用于审核里的事务）。构造：
```go
func NewService(spots *SpotRepository, claims *ClaimRepository, rules *RuleRepository, users *user.UserRepository, db *gorm.DB) *Service
```

错误一律返回 `*httpx.APIError`（业务错误）或原始 error（系统错误）。

方法：

**业主侧**
- `ListMySpots(userID uint) ([]ParkingSpot, error)` → `spots.ListOwnedBy(userID)`。
- `ListMyClaims(userID uint) ([]SpotOwnershipClaim, error)` → `claims.ListByUser(userID)`。
- `SubmitClaim(userID uint, spotCode, proof string) (*SpotOwnershipClaim, error)`：
  - `spotCode == ""` → BadRequest `invalid_code`。
  - 查 `spots.FindByCode(spotCode)`；不存在则**创建一个**新 spot（`Code: spotCode`, `OwnershipStatus: OwnershipPending`, `Status: SpotActive`），存在则：若 `OwnershipStatus == OwnershipConfirmed` → Conflict `already_owned`；若 `OwnershipStatus == OwnershipFrozen` → Conflict `spot_frozen`；若该用户对该 spot 已有 pending claim（`claims.HasPendingForSpotByUser`）→ Conflict `claim_exists`；否则把 spot 的 `OwnershipStatus` 改为 `OwnershipPending`（若当前是 `unclaimed`）。
  - 建 claim（`Status: ClaimPending`）。返回 claim。
- `AddRule(userID, spotID uint, in RuleInput) (*AvailabilityRule, error)`：
  - 校验该 spot 存在、`OwnerUserID == userID` 且 `OwnershipStatus == OwnershipConfirmed`，否则 Forbidden `not_your_spot`（spot 不存在则 NotFound `spot_not_found`）。
  - 校验 `RuleInput`（见下），不合法 → BadRequest `invalid_rule`（message 里说明哪个字段）。
  - 建 `AvailabilityRule{Status: SpotActive, ...}` 返回。
- `ListRules(userID, spotID uint) ([]AvailabilityRule, error)`：同样的归属校验后 `rules.ListBySpot`。
- `DeleteRule(userID, spotID, ruleID uint) error`：归属校验；查 rule，`rule.SpotID != spotID` → NotFound `rule_not_found`；`rules.Delete`。
- `SetSpotStatus(userID, spotID uint, status string) error`：归属校验；`status` 必须是 `active`/`disabled` 否则 BadRequest；更新。

**物业侧**
- `CreateSpot(code, area, refOwnerName string) (*ParkingSpot, error)`：`code==""` → BadRequest；若已存在同 code → Conflict `spot_exists`；建 `OwnershipStatus: OwnershipUnclaimed, Status: SpotActive`。
- `ImportSpots(items []ImportItem) (created, updated int, err error)`：逐条 `UpsertByCode`（跳过 `Code==""` 的条目，计入 skipped 不在返回里也行——简单起见就忽略空 code 条目）。判断 created/updated：导入前先 `FindByCode`，nil 则 created++ 否则 updated++，再 Upsert。返回计数。
- `UpdateSpot(spotID uint, area, refOwnerName, status string) (*ParkingSpot, error)`：查 spot，不存在 NotFound；非空字段才更新；`status` 若给了必须合法；保存返回。
- `DeleteSpot(spotID uint) error`：查 spot，不存在 NotFound；若 `OwnershipStatus != OwnershipUnclaimed` → Conflict `spot_in_use`；在事务里 `rules.DeleteBySpot` + `spots.Delete`（claims 留着作历史，无所谓）。
- `SearchSpots(code, area, ownershipStatus string, limit int) ([]ParkingSpot, error)` → `spots.Search`。
- `ListClaims(status string, limit int) ([]SpotOwnershipClaim, error)` → `claims.ListByStatus`。
- `ApproveClaim(adminID, claimID uint) (*SpotOwnershipClaim, error)`：
  - 查 claim，不存在 NotFound `claim_not_found`；`claim.Status != ClaimPending` → Conflict `claim_not_pending`。
  - 查 spot；不存在 NotFound（理论上不会）。`spot.OwnershipStatus == OwnershipConfirmed` → Conflict `already_owned`。
  - 事务：claim → `ClaimApproved`，`ReviewerUserID=adminID`，`ReviewedAt=now`；spot → `OwnerUserID=claim.UserID`、`OwnershipStatus=OwnershipConfirmed`；同 spot 其它 pending claims → `ClaimRejected`（`ReviewerUserID=adminID`、`ReviewedAt=now`、`ReviewNote="该车位已绑定其他用户"`）；给 `users.AddRole(claim.UserID, user.RoleOwner)`。提交。
  - 返回更新后的 claim。
- `RejectClaim(adminID, claimID uint, note string) (*SpotOwnershipClaim, error)`：
  - 查 claim，NotFound / Conflict 同上。claim → `ClaimRejected`、`ReviewerUserID=adminID`、`ReviewNote=note`、`ReviewedAt=now`。
  - 若该 spot 在拒绝后没有其它 pending claim 且 `spot.OwnershipStatus == OwnershipPending` → 改回 `OwnershipUnclaimed`。
  - 返回更新后的 claim。

**租客/公开侧**
- `ListAvailable(area string, from, to time.Time) ([]AvailableSpot, error)`：
  - `from`/`to` 必须 `from.Before(to)` 否则 BadRequest `invalid_window`。
  - `spots.ListConfirmedActive()`；若 `area != ""` 在 Go 里过滤 `strings.Contains(s.Area, area)`。
  - 对每个 spot：`rules.ListActiveBySpot(spot.ID)`，筛出 `RuleCovers(rule, from, to)` 的；若 ≥1 个 → 收进结果，附带匹配到的规则列表（转成 `RuleView`）。
  - 返回 `[]AvailableSpot{ Spot ParkingSpot; OwnerNickname string; MatchedRules []AvailabilityRule }`（OwnerNickname 由 `users.FindByID(spot.OwnerUserID)` 取，取不到就 ""）。
- `GetSpotDetail(spotID uint) (*SpotDetail, error)`：查 spot，不存在 NotFound；`SpotDetail{ Spot ParkingSpot; OwnerNickname string; ActiveRules []AvailabilityRule }`（ActiveRules = `rules.ListActiveBySpot`）。

辅助类型（放在 service.go）：
```go
type RuleInput struct {
	Kind          string
	Weekday       int
	StartMinute   int
	EndMinute     int
	StartAt       *time.Time
	EndAt         *time.Time
	DealMode      string
	Unit          string
	PriceCents    int64
	EffectiveFrom *time.Time
	EffectiveTo   *time.Time
}

type ImportItem struct {
	Code         string
	Area         string
	RefOwnerName string
}

type AvailableSpot struct {
	Spot          ParkingSpot
	OwnerNickname string
	MatchedRules  []AvailabilityRule
}

type SpotDetail struct {
	Spot          ParkingSpot
	OwnerNickname string
	ActiveRules   []AvailabilityRule
}
```

`RuleInput` 校验（在 service 里实现一个 `validateRuleInput(in RuleInput) error`，返回 `*httpx.APIError`）：
- `!ValidDealMode(in.DealMode)` → `invalid_rule`/"deal_mode must be auto or approval"
- `!ValidUnit(in.Unit)` → `invalid_rule`/"unit must be hour, day or month"
- `in.PriceCents <= 0` → `invalid_rule`/"price_cents must be positive"
- `in.EffectiveFrom != nil && in.EffectiveTo != nil && in.EffectiveTo.Before(*in.EffectiveFrom)` → `invalid_rule`/"effective_to before effective_from"
- `in.Kind == RuleWeekly`：`in.Weekday < 0 || in.Weekday > 6` → 报错；`in.StartMinute < 0 || in.EndMinute > 1440 || in.StartMinute >= in.EndMinute` → 报错。
- `in.Kind == RuleOneOff`：`in.StartAt == nil || in.EndAt == nil || !in.StartAt.Before(*in.EndAt)` → 报错。
- 其它 `in.Kind` → 报错 "kind must be weekly or one_off"。

归属校验辅助 `ownedConfirmedSpot(userID, spotID uint) (*ParkingSpot, error)`：`spots.FindByID`，nil → NotFound `spot_not_found`；`s.OwnerUserID != userID || s.OwnershipStatus != OwnershipConfirmed` → Forbidden `not_your_spot`；否则返回 s。

- [ ] **Step 1: 写失败测试**

`internal/spot/service_test.go`:
```go
package spot_test

import (
	"testing"
	"time"

	"github.com/majh/park-link/internal/spot"
	"github.com/majh/park-link/internal/testsupport"
	"github.com/majh/park-link/internal/user"
)

func newSpotService(t *testing.T) (*spot.Service, *user.UserRepository) {
	t.Helper()
	db := testsupport.NewDB(t)
	urepo := user.NewUserRepository(db)
	svc := spot.NewService(
		spot.NewSpotRepository(db), spot.NewClaimRepository(db), spot.NewRuleRepository(db),
		urepo, db,
	)
	return svc, urepo
}

func mkUser(t *testing.T, urepo *user.UserRepository, openid string) *user.User {
	t.Helper()
	u := &user.User{WechatOpenID: openid, Status: user.StatusActive, CreditScore: 100}
	if err := urepo.Create(u); err != nil {
		t.Fatalf("create user: %v", err)
	}
	return u
}

func TestClaimFlow_SubmitApprove(t *testing.T) {
	svc, urepo := newSpotService(t)
	admin := mkUser(t, urepo, "admin")
	owner := mkUser(t, urepo, "owner")

	c, err := svc.SubmitClaim(owner.ID, "A-101", "房本照片")
	if err != nil {
		t.Fatalf("submit: %v", err)
	}
	if c.Status != spot.ClaimPending {
		t.Fatalf("claim status: %s", c.Status)
	}
	// duplicate submit by same user => conflict
	if _, err := svc.SubmitClaim(owner.ID, "A-101", "again"); err == nil {
		t.Fatal("expected duplicate claim to fail")
	}

	approved, err := svc.ApproveClaim(admin.ID, c.ID)
	if err != nil {
		t.Fatalf("approve: %v", err)
	}
	if approved.Status != spot.ClaimApproved || approved.ReviewerUserID != admin.ID || approved.ReviewedAt == nil {
		t.Fatalf("approved claim: %+v", approved)
	}
	// spot now confirmed-owned by owner
	mine, _ := svc.ListMySpots(owner.ID)
	if len(mine) != 1 || mine[0].Code != "A-101" || mine[0].OwnershipStatus != spot.OwnershipConfirmed {
		t.Fatalf("my spots: %+v", mine)
	}
	// owner role granted
	gu, _ := urepo.FindByID(owner.ID)
	if !gu.HasRole(user.RoleOwner) {
		t.Fatal("expected owner role granted")
	}
	// approving again => conflict
	if _, err := svc.ApproveClaim(admin.ID, c.ID); err == nil {
		t.Fatal("expected re-approve to fail")
	}
}

func TestClaimFlow_RejectResetsSpot(t *testing.T) {
	svc, urepo := newSpotService(t)
	admin := mkUser(t, urepo, "admin")
	owner := mkUser(t, urepo, "owner")
	c, _ := svc.SubmitClaim(owner.ID, "B-1", "")
	rj, err := svc.RejectClaim(admin.ID, c.ID, "材料不清")
	if err != nil {
		t.Fatalf("reject: %v", err)
	}
	if rj.Status != spot.ClaimRejected || rj.ReviewNote != "材料不清" {
		t.Fatalf("rejected: %+v", rj)
	}
	spots, _ := svc.SearchSpots("B-1", "", "", 0)
	if len(spots) != 1 || spots[0].OwnershipStatus != spot.OwnershipUnclaimed {
		t.Fatalf("spot after reject: %+v", spots)
	}
}

func TestClaim_AlreadyOwned(t *testing.T) {
	svc, urepo := newSpotService(t)
	admin := mkUser(t, urepo, "admin")
	a := mkUser(t, urepo, "a")
	b := mkUser(t, urepo, "b")
	c, _ := svc.SubmitClaim(a.ID, "X-1", "")
	if _, err := svc.ApproveClaim(admin.ID, c.ID); err != nil {
		t.Fatalf("approve: %v", err)
	}
	if _, err := svc.SubmitClaim(b.ID, "X-1", ""); err == nil {
		t.Fatal("expected claim on confirmed spot to fail")
	}
}

func TestRulesCRUDAndAvailability(t *testing.T) {
	svc, urepo := newSpotService(t)
	admin := mkUser(t, urepo, "admin")
	owner := mkUser(t, urepo, "owner")
	c, _ := svc.SubmitClaim(owner.ID, "R-1", "")
	if _, err := svc.ApproveClaim(admin.ID, c.ID); err != nil {
		t.Fatalf("approve: %v", err)
	}
	mine, _ := svc.ListMySpots(owner.ID)
	spotID := mine[0].ID

	// add a one_off rule covering 2026-06-01 08:00..20:00
	r, err := svc.AddRule(owner.ID, spotID, spot.RuleInput{
		Kind: spot.RuleOneOff, StartAt: tp("2026-06-01 08:00"), EndAt: tp("2026-06-01 20:00"),
		DealMode: spot.DealAuto, Unit: spot.UnitHour, PriceCents: 500,
	})
	if err != nil {
		t.Fatalf("add rule: %v", err)
	}
	// invalid rule
	if _, err := svc.AddRule(owner.ID, spotID, spot.RuleInput{Kind: spot.RuleOneOff, DealMode: "x", Unit: spot.UnitHour, PriceCents: 1}); err == nil {
		t.Fatal("expected invalid rule rejected")
	}
	// non-owner can't add
	other := mkUser(t, urepo, "other")
	if _, err := svc.AddRule(other.ID, spotID, spot.RuleInput{Kind: spot.RuleOneOff, StartAt: tp("2026-06-02 08:00"), EndAt: tp("2026-06-02 09:00"), DealMode: spot.DealAuto, Unit: spot.UnitHour, PriceCents: 1}); err == nil {
		t.Fatal("expected non-owner add to fail")
	}

	// availability query: within window => found
	avail, err := svc.ListAvailable("", ts("2026-06-01 09:00"), ts("2026-06-01 12:00"))
	if err != nil {
		t.Fatalf("list available: %v", err)
	}
	if len(avail) != 1 || avail[0].Spot.ID != spotID || len(avail[0].MatchedRules) != 1 {
		t.Fatalf("avail: %+v", avail)
	}
	// outside window => empty
	avail, _ = svc.ListAvailable("", ts("2026-06-05 09:00"), ts("2026-06-05 12:00"))
	if len(avail) != 0 {
		t.Fatalf("expected none: %+v", avail)
	}
	// disabling the spot hides it
	if err := svc.SetSpotStatus(owner.ID, spotID, spot.SpotDisabled); err != nil {
		t.Fatalf("disable: %v", err)
	}
	avail, _ = svc.ListAvailable("", ts("2026-06-01 09:00"), ts("2026-06-01 12:00"))
	if len(avail) != 0 {
		t.Fatalf("expected hidden when disabled: %+v", avail)
	}
	// re-enable, delete rule, query again => empty
	_ = svc.SetSpotStatus(owner.ID, spotID, spot.SpotActive)
	if err := svc.DeleteRule(owner.ID, spotID, r.ID); err != nil {
		t.Fatalf("delete rule: %v", err)
	}
	avail, _ = svc.ListAvailable("", ts("2026-06-01 09:00"), ts("2026-06-01 12:00"))
	if len(avail) != 0 {
		t.Fatalf("expected none after delete: %+v", avail)
	}
}

func TestAdminSpotCreateImportDelete(t *testing.T) {
	svc, urepo := newSpotService(t)
	_ = urepo
	s, err := svc.CreateSpot("M-1", "1栋", "王五")
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if s.OwnershipStatus != spot.OwnershipUnclaimed {
		t.Fatalf("status: %s", s.OwnershipStatus)
	}
	if _, err := svc.CreateSpot("M-1", "", ""); err == nil {
		t.Fatal("expected dup create to fail")
	}
	created, updated, err := svc.ImportSpots([]spot.ImportItem{
		{Code: "M-1", Area: "1栋A", RefOwnerName: "王五五"}, // update
		{Code: "M-2", Area: "2栋", RefOwnerName: "赵六"},   // create
		{Code: "", Area: "x"},                             // skipped
	})
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	if created != 1 || updated != 1 {
		t.Fatalf("import counts: created=%d updated=%d", created, updated)
	}
	got, _ := svc.SearchSpots("M-1", "", "", 0)
	if got[0].Area != "1栋A" {
		t.Fatalf("after import: %+v", got[0])
	}
	// delete unclaimed ok
	if err := svc.DeleteSpot(s.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	// delete claimed/confirmed blocked
	admin := mkUser(t, urepo, "admin")
	owner := mkUser(t, urepo, "owner")
	c, _ := svc.SubmitClaim(owner.ID, "M-2", "")
	if _, err := svc.ApproveClaim(admin.ID, c.ID); err != nil {
		t.Fatalf("approve: %v", err)
	}
	m2, _ := svc.SearchSpots("M-2", "", "", 0)
	if err := svc.DeleteSpot(m2[0].ID); err == nil {
		t.Fatal("expected delete of confirmed spot to fail")
	}
}

func TestGetSpotDetail(t *testing.T) {
	svc, urepo := newSpotService(t)
	admin := mkUser(t, urepo, "admin")
	owner := mkUser(t, urepo, "owner")
	c, _ := svc.SubmitClaim(owner.ID, "DET-1", "")
	if _, err := svc.ApproveClaim(admin.ID, c.ID); err != nil {
		t.Fatalf("approve: %v", err)
	}
	mine, _ := svc.ListMySpots(owner.ID)
	_, _ = svc.AddRule(owner.ID, mine[0].ID, spot.RuleInput{Kind: spot.RuleWeekly, Weekday: 1, StartMinute: 480, EndMinute: 1080, DealMode: spot.DealAuto, Unit: spot.UnitHour, PriceCents: 300})
	d, err := svc.GetSpotDetail(mine[0].ID)
	if err != nil {
		t.Fatalf("detail: %v", err)
	}
	if d.Spot.Code != "DET-1" || len(d.ActiveRules) != 1 {
		t.Fatalf("detail: %+v", d)
	}
	if _, err := svc.GetSpotDetail(999999); err == nil {
		t.Fatal("expected not found")
	}
}
```
(注：`ts`/`tp`/`dp` 辅助函数在 Task 3 的 `availability_test.go` 里已经定义，且同属 `spot_test` 包，可直接复用。)

Run `go test ./internal/spot/... -count=1` (TEST_* exported) — confirm compile failure (`spot.NewService` undefined).

- [ ] **Step 2: 写实现**

`internal/spot/service.go`（按上面"方法"小节逐一实现；下面给出完整代码骨架，实现时照此填全）：
```go
package spot

import (
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/majh/park-link/internal/platform/httpx"
	"github.com/majh/park-link/internal/user"
)

type Service struct {
	spots  *SpotRepository
	claims *ClaimRepository
	rules  *RuleRepository
	users  *user.UserRepository
	db     *gorm.DB
}

func NewService(spots *SpotRepository, claims *ClaimRepository, rules *RuleRepository, users *user.UserRepository, db *gorm.DB) *Service {
	return &Service{spots: spots, claims: claims, rules: rules, users: users, db: db}
}

type RuleInput struct {
	Kind          string
	Weekday       int
	StartMinute   int
	EndMinute     int
	StartAt       *time.Time
	EndAt         *time.Time
	DealMode      string
	Unit          string
	PriceCents    int64
	EffectiveFrom *time.Time
	EffectiveTo   *time.Time
}

type ImportItem struct {
	Code         string
	Area         string
	RefOwnerName string
}

type AvailableSpot struct {
	Spot          ParkingSpot
	OwnerNickname string
	MatchedRules  []AvailabilityRule
}

type SpotDetail struct {
	Spot          ParkingSpot
	OwnerNickname string
	ActiveRules   []AvailabilityRule
}

func validStatus(s string) bool { return s == SpotActive || s == SpotDisabled }

func (s *Service) ownedConfirmedSpot(userID, spotID uint) (*ParkingSpot, error) {
	sp, err := s.spots.FindByID(spotID)
	if err != nil {
		return nil, err
	}
	if sp == nil {
		return nil, httpx.NotFound("spot_not_found", "parking spot not found")
	}
	if sp.OwnerUserID != userID || sp.OwnershipStatus != OwnershipConfirmed {
		return nil, httpx.Forbidden("not_your_spot", "this spot is not yours")
	}
	return sp, nil
}

func (s *Service) nicknameOf(userID uint) string {
	if userID == 0 {
		return ""
	}
	u, err := s.users.FindByID(userID)
	if err != nil || u == nil {
		return ""
	}
	return u.Nickname
}

// --- owner side ---

func (s *Service) ListMySpots(userID uint) ([]ParkingSpot, error)          { return s.spots.ListOwnedBy(userID) }
func (s *Service) ListMyClaims(userID uint) ([]SpotOwnershipClaim, error)  { return s.claims.ListByUser(userID) }

func (s *Service) SubmitClaim(userID uint, spotCode, proof string) (*SpotOwnershipClaim, error) {
	if spotCode == "" {
		return nil, httpx.BadRequest("invalid_code", "spot_code is required")
	}
	sp, err := s.spots.FindByCode(spotCode)
	if err != nil {
		return nil, err
	}
	if sp == nil {
		sp = &ParkingSpot{Code: spotCode, OwnershipStatus: OwnershipPending, Status: SpotActive}
		if err := s.spots.Create(sp); err != nil {
			return nil, err
		}
	} else {
		switch sp.OwnershipStatus {
		case OwnershipConfirmed:
			return nil, httpx.Conflict("already_owned", "spot already has a confirmed owner")
		case OwnershipFrozen:
			return nil, httpx.Conflict("spot_frozen", "spot is frozen")
		}
		dup, err := s.claims.HasPendingForSpotByUser(sp.ID, userID)
		if err != nil {
			return nil, err
		}
		if dup {
			return nil, httpx.Conflict("claim_exists", "you already have a pending claim for this spot")
		}
		if sp.OwnershipStatus == OwnershipUnclaimed {
			sp.OwnershipStatus = OwnershipPending
			if err := s.spots.Update(sp); err != nil {
				return nil, err
			}
		}
	}
	c := &SpotOwnershipClaim{SpotID: sp.ID, UserID: userID, Proof: proof, Status: ClaimPending}
	if err := s.claims.Create(c); err != nil {
		return nil, err
	}
	return c, nil
}

func validateRuleInput(in RuleInput) error {
	if !ValidDealMode(in.DealMode) {
		return httpx.BadRequest("invalid_rule", "deal_mode must be auto or approval")
	}
	if !ValidUnit(in.Unit) {
		return httpx.BadRequest("invalid_rule", "unit must be hour, day or month")
	}
	if in.PriceCents <= 0 {
		return httpx.BadRequest("invalid_rule", "price_cents must be positive")
	}
	if in.EffectiveFrom != nil && in.EffectiveTo != nil && in.EffectiveTo.Before(*in.EffectiveFrom) {
		return httpx.BadRequest("invalid_rule", "effective_to is before effective_from")
	}
	switch in.Kind {
	case RuleWeekly:
		if in.Weekday < 0 || in.Weekday > 6 {
			return httpx.BadRequest("invalid_rule", "weekday must be 0..6")
		}
		if in.StartMinute < 0 || in.EndMinute > 1440 || in.StartMinute >= in.EndMinute {
			return httpx.BadRequest("invalid_rule", "start_minute/end_minute out of range")
		}
	case RuleOneOff:
		if in.StartAt == nil || in.EndAt == nil || !in.StartAt.Before(*in.EndAt) {
			return httpx.BadRequest("invalid_rule", "start_at must be before end_at")
		}
	default:
		return httpx.BadRequest("invalid_rule", "kind must be weekly or one_off")
	}
	return nil
}

func (s *Service) AddRule(userID, spotID uint, in RuleInput) (*AvailabilityRule, error) {
	if _, err := s.ownedConfirmedSpot(userID, spotID); err != nil {
		return nil, err
	}
	if err := validateRuleInput(in); err != nil {
		return nil, err
	}
	r := &AvailabilityRule{
		SpotID: spotID, Kind: in.Kind, Weekday: in.Weekday,
		StartMinute: in.StartMinute, EndMinute: in.EndMinute,
		StartAt: in.StartAt, EndAt: in.EndAt,
		DealMode: in.DealMode, Unit: in.Unit, PriceCents: in.PriceCents,
		EffectiveFrom: in.EffectiveFrom, EffectiveTo: in.EffectiveTo,
		Status: SpotActive,
	}
	if err := s.rules.Create(r); err != nil {
		return nil, err
	}
	return r, nil
}

func (s *Service) ListRules(userID, spotID uint) ([]AvailabilityRule, error) {
	if _, err := s.ownedConfirmedSpot(userID, spotID); err != nil {
		return nil, err
	}
	return s.rules.ListBySpot(spotID)
}

func (s *Service) DeleteRule(userID, spotID, ruleID uint) error {
	if _, err := s.ownedConfirmedSpot(userID, spotID); err != nil {
		return err
	}
	r, err := s.rules.FindByID(ruleID)
	if err != nil {
		return err
	}
	if r == nil || r.SpotID != spotID {
		return httpx.NotFound("rule_not_found", "availability rule not found")
	}
	return s.rules.Delete(ruleID)
}

func (s *Service) SetSpotStatus(userID, spotID uint, status string) error {
	sp, err := s.ownedConfirmedSpot(userID, spotID)
	if err != nil {
		return err
	}
	if !validStatus(status) {
		return httpx.BadRequest("invalid_status", "status must be active or disabled")
	}
	sp.Status = status
	return s.spots.Update(sp)
}

// --- admin side ---

func (s *Service) CreateSpot(code, area, refOwnerName string) (*ParkingSpot, error) {
	if code == "" {
		return nil, httpx.BadRequest("invalid_code", "code is required")
	}
	existing, err := s.spots.FindByCode(code)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return nil, httpx.Conflict("spot_exists", "a spot with this code already exists")
	}
	sp := &ParkingSpot{Code: code, Area: area, RefOwnerName: refOwnerName, OwnershipStatus: OwnershipUnclaimed, Status: SpotActive}
	if err := s.spots.Create(sp); err != nil {
		return nil, err
	}
	return sp, nil
}

func (s *Service) ImportSpots(items []ImportItem) (created, updated int, err error) {
	for _, it := range items {
		if it.Code == "" {
			continue
		}
		existing, e := s.spots.FindByCode(it.Code)
		if e != nil {
			return created, updated, e
		}
		if existing == nil {
			created++
		} else {
			updated++
		}
		if e := s.spots.UpsertByCode(&ParkingSpot{Code: it.Code, Area: it.Area, RefOwnerName: it.RefOwnerName, OwnershipStatus: OwnershipUnclaimed, Status: SpotActive}); e != nil {
			return created, updated, e
		}
	}
	return created, updated, nil
}

func (s *Service) UpdateSpot(spotID uint, area, refOwnerName, status string) (*ParkingSpot, error) {
	sp, err := s.spots.FindByID(spotID)
	if err != nil {
		return nil, err
	}
	if sp == nil {
		return nil, httpx.NotFound("spot_not_found", "parking spot not found")
	}
	if area != "" {
		sp.Area = area
	}
	if refOwnerName != "" {
		sp.RefOwnerName = refOwnerName
	}
	if status != "" {
		if !validStatus(status) {
			return nil, httpx.BadRequest("invalid_status", "status must be active or disabled")
		}
		sp.Status = status
	}
	if err := s.spots.Update(sp); err != nil {
		return nil, err
	}
	return sp, nil
}

func (s *Service) DeleteSpot(spotID uint) error {
	sp, err := s.spots.FindByID(spotID)
	if err != nil {
		return err
	}
	if sp == nil {
		return httpx.NotFound("spot_not_found", "parking spot not found")
	}
	if sp.OwnershipStatus != OwnershipUnclaimed {
		return httpx.Conflict("spot_in_use", "only unclaimed spots can be deleted")
	}
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := NewRuleRepository(tx).DeleteBySpot(spotID); err != nil {
			return err
		}
		return NewSpotRepository(tx).Delete(spotID)
	})
}

func (s *Service) SearchSpots(code, area, ownershipStatus string, limit int) ([]ParkingSpot, error) {
	return s.spots.Search(code, area, ownershipStatus, limit)
}

func (s *Service) ListClaims(status string, limit int) ([]SpotOwnershipClaim, error) {
	return s.claims.ListByStatus(status, limit)
}

func (s *Service) ApproveClaim(adminID, claimID uint) (*SpotOwnershipClaim, error) {
	c, err := s.claims.FindByID(claimID)
	if err != nil {
		return nil, err
	}
	if c == nil {
		return nil, httpx.NotFound("claim_not_found", "claim not found")
	}
	if c.Status != ClaimPending {
		return nil, httpx.Conflict("claim_not_pending", "claim is not pending")
	}
	sp, err := s.spots.FindByID(c.SpotID)
	if err != nil {
		return nil, err
	}
	if sp == nil {
		return nil, httpx.NotFound("spot_not_found", "parking spot not found")
	}
	if sp.OwnershipStatus == OwnershipConfirmed {
		return nil, httpx.Conflict("already_owned", "spot already has a confirmed owner")
	}
	now := time.Now().UTC()
	err = s.db.Transaction(func(tx *gorm.DB) error {
		cr := NewClaimRepository(tx)
		sr := NewSpotRepository(tx)
		c.Status = ClaimApproved
		c.ReviewerUserID = adminID
		c.ReviewedAt = &now
		if err := cr.Update(c); err != nil {
			return err
		}
		sp.OwnerUserID = c.UserID
		sp.OwnershipStatus = OwnershipConfirmed
		if err := sr.Update(sp); err != nil {
			return err
		}
		others, err := cr.ListPendingForSpot(sp.ID)
		if err != nil {
			return err
		}
		for i := range others {
			if others[i].ID == c.ID {
				continue
			}
			others[i].Status = ClaimRejected
			others[i].ReviewerUserID = adminID
			others[i].ReviewedAt = &now
			others[i].ReviewNote = "该车位已绑定其他用户"
			if err := cr.Update(&others[i]); err != nil {
				return err
			}
		}
		return user.NewUserRepository(tx).AddRole(c.UserID, user.RoleOwner)
	})
	if err != nil {
		return nil, err
	}
	return c, nil
}

func (s *Service) RejectClaim(adminID, claimID uint, note string) (*SpotOwnershipClaim, error) {
	c, err := s.claims.FindByID(claimID)
	if err != nil {
		return nil, err
	}
	if c == nil {
		return nil, httpx.NotFound("claim_not_found", "claim not found")
	}
	if c.Status != ClaimPending {
		return nil, httpx.Conflict("claim_not_pending", "claim is not pending")
	}
	now := time.Now().UTC()
	c.Status = ClaimRejected
	c.ReviewerUserID = adminID
	c.ReviewNote = note
	c.ReviewedAt = &now
	if err := s.claims.Update(c); err != nil {
		return nil, err
	}
	sp, err := s.spots.FindByID(c.SpotID)
	if err != nil {
		return nil, err
	}
	if sp != nil && sp.OwnershipStatus == OwnershipPending {
		pend, err := s.claims.ListPendingForSpot(sp.ID)
		if err != nil {
			return nil, err
		}
		if len(pend) == 0 {
			sp.OwnershipStatus = OwnershipUnclaimed
			if err := s.spots.Update(sp); err != nil {
				return nil, err
			}
		}
	}
	return c, nil
}

// --- renter / public side ---

func (s *Service) ListAvailable(area string, from, to time.Time) ([]AvailableSpot, error) {
	if !from.Before(to) {
		return nil, httpx.BadRequest("invalid_window", "from must be before to")
	}
	cands, err := s.spots.ListConfirmedActive()
	if err != nil {
		return nil, err
	}
	out := make([]AvailableSpot, 0)
	for i := range cands {
		sp := cands[i]
		if area != "" && !strings.Contains(sp.Area, area) {
			continue
		}
		rules, err := s.rules.ListActiveBySpot(sp.ID)
		if err != nil {
			return nil, err
		}
		var matched []AvailabilityRule
		for _, r := range rules {
			if RuleCovers(r, from, to) {
				matched = append(matched, r)
			}
		}
		if len(matched) > 0 {
			out = append(out, AvailableSpot{Spot: sp, OwnerNickname: s.nicknameOf(sp.OwnerUserID), MatchedRules: matched})
		}
	}
	return out, nil
}

func (s *Service) GetSpotDetail(spotID uint) (*SpotDetail, error) {
	sp, err := s.spots.FindByID(spotID)
	if err != nil {
		return nil, err
	}
	if sp == nil {
		return nil, httpx.NotFound("spot_not_found", "parking spot not found")
	}
	rules, err := s.rules.ListActiveBySpot(spotID)
	if err != nil {
		return nil, err
	}
	return &SpotDetail{Spot: *sp, OwnerNickname: s.nicknameOf(sp.OwnerUserID), ActiveRules: rules}, nil
}
```

- [ ] **Step 3: 跑测试确认通过**

Run: `go test ./internal/spot/... -count=1`
Expected: PASS（所有 spot 包测试，含 availability/repository/service）。

- [ ] **Step 4: 提交**

```bash
git add internal/spot/service.go internal/spot/service_test.go
git commit -m "feat: spot service (claims, review, rules, availability) with tests"
```

---

## Task 6: 车位 HTTP handlers 与路由

**Files:**
- Create: `internal/spot/handler.go`

复用 P1 的取当前用户方式：`internal/spot/handler.go` 里写一个本地 `currentUserID(c *gin.Context) uint`，做 `v, _ := c.Get(middleware.CurrentUserKey)` 然后类型断言为 `*user.User` 取 `.ID`（中间件保证存在，因为路由都挂了 `RequireAuth`）。

端点（DTO 字段名见下面 JSON tag）：

业主侧（`RequireAuth`）：
- `GET /api/me/spots` → 200 `{data:[spotView]}`
- `GET /api/me/claims` → 200 `{data:[claimView]}`
- `POST /api/me/claims` body `{spot_code, proof}` → 201 `{data:claimView}`
- `GET /api/me/spots/:id/availability` → 200 `{data:[ruleView]}`
- `POST /api/me/spots/:id/availability` body `{kind, weekday, start_minute, end_minute, start_at, end_at, deal_mode, unit, price_cents, effective_from, effective_to}` → 201 `{data:ruleView}`（`start_at`/`end_at` 是 RFC3339 字符串或 null；`effective_from`/`effective_to` 是 `"2006-01-02"` 字符串或 null——见解析说明）
- `DELETE /api/me/spots/:id/availability/:ruleId` → 204
- `PATCH /api/me/spots/:id` body `{status}` → 204

物业侧（`RequireAuth` + `RequireRole(user.RoleAdmin)`）：
- `GET /api/admin/spots?code=&area=&ownership_status=` → 200 `{data:[spotView]}`
- `POST /api/admin/spots` body `{code, area, ref_owner_name}` → 201 `{data:spotView}`
- `POST /api/admin/spots/import` body `{items:[{code, area, ref_owner_name}]}` → 200 `{data:{created, updated}}`
- `PATCH /api/admin/spots/:id` body `{area, ref_owner_name, status}` → 200 `{data:spotView}`
- `DELETE /api/admin/spots/:id` → 204
- `GET /api/admin/claims?status=` → 200 `{data:[claimView]}`
- `POST /api/admin/claims/:id/approve` → 200 `{data:claimView}`
- `POST /api/admin/claims/:id/reject` body `{note}` → 200 `{data:claimView}`

租客/公开侧（`RequireAuth`）：
- `GET /api/spots/available?area=&from=&to=` → 200 `{data:[availableSpotView]}`（`from`/`to` 是 RFC3339；缺失或非法 → 400）
- `GET /api/spots/:id` → 200 `{data:spotDetailView}`

视图结构（在 handler.go 里定义；时间字段统一输出 RFC3339 字符串，日期字段输出 `"2006-01-02"`，可空时间用 `*string`）：
```go
type spotView struct {
	ID              uint   `json:"id"`
	Code            string `json:"code"`
	Area            string `json:"area"`
	RefOwnerName    string `json:"ref_owner_name"`
	OwnerUserID     uint   `json:"owner_user_id"`
	OwnershipStatus string `json:"ownership_status"`
	Status          string `json:"status"`
}
type claimView struct {
	ID             uint    `json:"id"`
	SpotID         uint    `json:"spot_id"`
	UserID         uint    `json:"user_id"`
	Proof          string  `json:"proof"`
	Status         string  `json:"status"`
	ReviewerUserID uint    `json:"reviewer_user_id"`
	ReviewNote     string  `json:"review_note"`
	ReviewedAt     *string `json:"reviewed_at"`
	CreatedAt      string  `json:"created_at"`
}
type ruleView struct {
	ID            uint    `json:"id"`
	SpotID        uint    `json:"spot_id"`
	Kind          string  `json:"kind"`
	Weekday       int     `json:"weekday"`
	StartMinute   int     `json:"start_minute"`
	EndMinute     int     `json:"end_minute"`
	StartAt       *string `json:"start_at"`
	EndAt         *string `json:"end_at"`
	DealMode      string  `json:"deal_mode"`
	Unit          string  `json:"unit"`
	PriceCents    int64   `json:"price_cents"`
	EffectiveFrom *string `json:"effective_from"`
	EffectiveTo   *string `json:"effective_to"`
	Status        string  `json:"status"`
}
type availableSpotView struct {
	Spot          spotView   `json:"spot"`
	OwnerNickname string     `json:"owner_nickname"`
	MatchedRules  []ruleView `json:"matched_rules"`
}
type spotDetailView struct {
	Spot          spotView   `json:"spot"`
	OwnerNickname string     `json:"owner_nickname"`
	ActiveRules   []ruleView `json:"active_rules"`
}
```
转换辅助：`toSpotView`、`toClaimView`、`toRuleView`，以及把 `*time.Time` 转 `*string`（RFC3339）和把 `*time.Time`（日期）转 `*string`（`"2006-01-02"`）的小函数；`time.Time` 字段（如 `CreatedAt`）用 `.UTC().Format(time.RFC3339)`。

请求体里日期/时间的解析（在 handler 里）：
- `start_at`/`end_at`/`from`/`to`：用 `time.Parse(time.RFC3339, str)`；解析失败 → `httpx.BadRequest("invalid_time", "...")`。
- `effective_from`/`effective_to`：用 `time.Parse("2006-01-02", str)`；解析失败 → BadRequest。
- 空字符串或字段缺省（指针为 nil）→ 当作未提供。

完整 `internal/spot/handler.go`（按上面规格实现）：
```go
package spot

import (
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/majh/park-link/internal/platform/httpx"
	"github.com/majh/park-link/internal/platform/middleware"
	"github.com/majh/park-link/internal/user"
)

type Handler struct {
	svc  *Service
	auth *middleware.Auth
}

func NewHandler(svc *Service, auth *middleware.Auth) *Handler { return &Handler{svc: svc, auth: auth} }

func currentUserID(c *gin.Context) uint {
	v, _ := c.Get(middleware.CurrentUserKey)
	if u, ok := v.(*user.User); ok {
		return u.ID
	}
	return 0
}

func rfc3339Ptr(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.UTC().Format(time.RFC3339)
	return &s
}
func datePtr(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.UTC().Format("2006-01-02")
	return &s
}

func toSpotView(s ParkingSpot) spotView {
	return spotView{ID: s.ID, Code: s.Code, Area: s.Area, RefOwnerName: s.RefOwnerName, OwnerUserID: s.OwnerUserID, OwnershipStatus: s.OwnershipStatus, Status: s.Status}
}
func toClaimView(c SpotOwnershipClaim) claimView {
	return claimView{ID: c.ID, SpotID: c.SpotID, UserID: c.UserID, Proof: c.Proof, Status: c.Status, ReviewerUserID: c.ReviewerUserID, ReviewNote: c.ReviewNote, ReviewedAt: rfc3339Ptr(c.ReviewedAt), CreatedAt: c.CreatedAt.UTC().Format(time.RFC3339)}
}
func toRuleView(r AvailabilityRule) ruleView {
	return ruleView{ID: r.ID, SpotID: r.SpotID, Kind: r.Kind, Weekday: r.Weekday, StartMinute: r.StartMinute, EndMinute: r.EndMinute, StartAt: rfc3339Ptr(r.StartAt), EndAt: rfc3339Ptr(r.EndAt), DealMode: r.DealMode, Unit: r.Unit, PriceCents: r.PriceCents, EffectiveFrom: datePtr(r.EffectiveFrom), EffectiveTo: datePtr(r.EffectiveTo), Status: r.Status}
}

func (h *Handler) RegisterRoutes(api *gin.RouterGroup) {
	me := api.Group("/me", h.auth.RequireAuth())
	me.GET("/spots", h.listMySpots)
	me.GET("/claims", h.listMyClaims)
	me.POST("/claims", h.submitClaim)
	me.GET("/spots/:id/availability", h.listRules)
	me.POST("/spots/:id/availability", h.addRule)
	me.DELETE("/spots/:id/availability/:ruleId", h.deleteRule)
	me.PATCH("/spots/:id", h.setSpotStatus)

	admin := api.Group("/admin", h.auth.RequireAuth(), h.auth.RequireRole(user.RoleAdmin))
	admin.GET("/spots", h.adminSearchSpots)
	admin.POST("/spots", h.adminCreateSpot)
	admin.POST("/spots/import", h.adminImportSpots)
	admin.PATCH("/spots/:id", h.adminUpdateSpot)
	admin.DELETE("/spots/:id", h.adminDeleteSpot)
	admin.GET("/claims", h.adminListClaims)
	admin.POST("/claims/:id/approve", h.adminApproveClaim)
	admin.POST("/claims/:id/reject", h.adminRejectClaim)

	pub := api.Group("/spots", h.auth.RequireAuth())
	pub.GET("/available", h.listAvailable)
	pub.GET("/:id", h.getSpotDetail)
}

func parseID(c *gin.Context, name string) (uint, bool) {
	v, err := strconv.ParseUint(c.Param(name), 10, 64)
	if err != nil {
		httpx.Error(c, httpx.BadRequest("invalid_id", "invalid "+name))
		return 0, false
	}
	return uint(v), true
}

func parseRFC3339Ptr(s *string) (*time.Time, *httpx.APIError) {
	if s == nil || *s == "" {
		return nil, nil
	}
	t, err := time.Parse(time.RFC3339, *s)
	if err != nil {
		return nil, httpx.BadRequest("invalid_time", "expected RFC3339 timestamp")
	}
	u := t.UTC()
	return &u, nil
}
func parseDatePtr(s *string) (*time.Time, *httpx.APIError) {
	if s == nil || *s == "" {
		return nil, nil
	}
	t, err := time.Parse("2006-01-02", *s)
	if err != nil {
		return nil, httpx.BadRequest("invalid_date", "expected YYYY-MM-DD date")
	}
	u := t.UTC()
	return &u, nil
}

// --- owner handlers ---

func (h *Handler) listMySpots(c *gin.Context) {
	list, err := h.svc.ListMySpots(currentUserID(c))
	if err != nil {
		httpx.Error(c, err)
		return
	}
	out := make([]spotView, 0, len(list))
	for _, s := range list {
		out = append(out, toSpotView(s))
	}
	httpx.Respond(c, out)
}

func (h *Handler) listMyClaims(c *gin.Context) {
	list, err := h.svc.ListMyClaims(currentUserID(c))
	if err != nil {
		httpx.Error(c, err)
		return
	}
	out := make([]claimView, 0, len(list))
	for _, x := range list {
		out = append(out, toClaimView(x))
	}
	httpx.Respond(c, out)
}

func (h *Handler) submitClaim(c *gin.Context) {
	var req struct {
		SpotCode string `json:"spot_code"`
		Proof    string `json:"proof"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Error(c, httpx.BadRequest("invalid_body", "invalid request body"))
		return
	}
	cl, err := h.svc.SubmitClaim(currentUserID(c), req.SpotCode, req.Proof)
	if err != nil {
		httpx.Error(c, err)
		return
	}
	httpx.Created(c, toClaimView(*cl))
}

func (h *Handler) listRules(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	list, err := h.svc.ListRules(currentUserID(c), id)
	if err != nil {
		httpx.Error(c, err)
		return
	}
	out := make([]ruleView, 0, len(list))
	for _, r := range list {
		out = append(out, toRuleView(r))
	}
	httpx.Respond(c, out)
}

func (h *Handler) addRule(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	var req struct {
		Kind          string  `json:"kind"`
		Weekday       int     `json:"weekday"`
		StartMinute   int     `json:"start_minute"`
		EndMinute     int     `json:"end_minute"`
		StartAt       *string `json:"start_at"`
		EndAt         *string `json:"end_at"`
		DealMode      string  `json:"deal_mode"`
		Unit          string  `json:"unit"`
		PriceCents    int64   `json:"price_cents"`
		EffectiveFrom *string `json:"effective_from"`
		EffectiveTo   *string `json:"effective_to"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Error(c, httpx.BadRequest("invalid_body", "invalid request body"))
		return
	}
	startAt, aerr := parseRFC3339Ptr(req.StartAt)
	if aerr != nil {
		httpx.Error(c, aerr)
		return
	}
	endAt, aerr := parseRFC3339Ptr(req.EndAt)
	if aerr != nil {
		httpx.Error(c, aerr)
		return
	}
	effFrom, aerr := parseDatePtr(req.EffectiveFrom)
	if aerr != nil {
		httpx.Error(c, aerr)
		return
	}
	effTo, aerr := parseDatePtr(req.EffectiveTo)
	if aerr != nil {
		httpx.Error(c, aerr)
		return
	}
	r, err := h.svc.AddRule(currentUserID(c), id, RuleInput{
		Kind: req.Kind, Weekday: req.Weekday, StartMinute: req.StartMinute, EndMinute: req.EndMinute,
		StartAt: startAt, EndAt: endAt, DealMode: req.DealMode, Unit: req.Unit, PriceCents: req.PriceCents,
		EffectiveFrom: effFrom, EffectiveTo: effTo,
	})
	if err != nil {
		httpx.Error(c, err)
		return
	}
	httpx.Created(c, toRuleView(*r))
}

func (h *Handler) deleteRule(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	ruleID, ok := parseID(c, "ruleId")
	if !ok {
		return
	}
	if err := h.svc.DeleteRule(currentUserID(c), id, ruleID); err != nil {
		httpx.Error(c, err)
		return
	}
	httpx.NoContent(c)
}

func (h *Handler) setSpotStatus(c *gin.Context) {
	id, ok := parseID(c, "id")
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
	if err := h.svc.SetSpotStatus(currentUserID(c), id, req.Status); err != nil {
		httpx.Error(c, err)
		return
	}
	httpx.NoContent(c)
}

// --- admin handlers ---

func (h *Handler) adminSearchSpots(c *gin.Context) {
	list, err := h.svc.SearchSpots(c.Query("code"), c.Query("area"), c.Query("ownership_status"), 100)
	if err != nil {
		httpx.Error(c, err)
		return
	}
	out := make([]spotView, 0, len(list))
	for _, s := range list {
		out = append(out, toSpotView(s))
	}
	httpx.Respond(c, out)
}

func (h *Handler) adminCreateSpot(c *gin.Context) {
	var req struct {
		Code         string `json:"code"`
		Area         string `json:"area"`
		RefOwnerName string `json:"ref_owner_name"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Error(c, httpx.BadRequest("invalid_body", "invalid request body"))
		return
	}
	s, err := h.svc.CreateSpot(req.Code, req.Area, req.RefOwnerName)
	if err != nil {
		httpx.Error(c, err)
		return
	}
	httpx.Created(c, toSpotView(*s))
}

func (h *Handler) adminImportSpots(c *gin.Context) {
	var req struct {
		Items []struct {
			Code         string `json:"code"`
			Area         string `json:"area"`
			RefOwnerName string `json:"ref_owner_name"`
		} `json:"items"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Error(c, httpx.BadRequest("invalid_body", "invalid request body"))
		return
	}
	items := make([]ImportItem, 0, len(req.Items))
	for _, it := range req.Items {
		items = append(items, ImportItem{Code: it.Code, Area: it.Area, RefOwnerName: it.RefOwnerName})
	}
	created, updated, err := h.svc.ImportSpots(items)
	if err != nil {
		httpx.Error(c, err)
		return
	}
	httpx.Respond(c, gin.H{"created": created, "updated": updated})
}

func (h *Handler) adminUpdateSpot(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	var req struct {
		Area         string `json:"area"`
		RefOwnerName string `json:"ref_owner_name"`
		Status       string `json:"status"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Error(c, httpx.BadRequest("invalid_body", "invalid request body"))
		return
	}
	s, err := h.svc.UpdateSpot(id, req.Area, req.RefOwnerName, req.Status)
	if err != nil {
		httpx.Error(c, err)
		return
	}
	httpx.Respond(c, toSpotView(*s))
}

func (h *Handler) adminDeleteSpot(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	if err := h.svc.DeleteSpot(id); err != nil {
		httpx.Error(c, err)
		return
	}
	httpx.NoContent(c)
}

func (h *Handler) adminListClaims(c *gin.Context) {
	list, err := h.svc.ListClaims(c.Query("status"), 100)
	if err != nil {
		httpx.Error(c, err)
		return
	}
	out := make([]claimView, 0, len(list))
	for _, x := range list {
		out = append(out, toClaimView(x))
	}
	httpx.Respond(c, out)
}

func (h *Handler) adminApproveClaim(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	cl, err := h.svc.ApproveClaim(currentUserID(c), id)
	if err != nil {
		httpx.Error(c, err)
		return
	}
	httpx.Respond(c, toClaimView(*cl))
}

func (h *Handler) adminRejectClaim(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	var req struct {
		Note string `json:"note"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Error(c, httpx.BadRequest("invalid_body", "invalid request body"))
		return
	}
	cl, err := h.svc.RejectClaim(currentUserID(c), id, req.Note)
	if err != nil {
		httpx.Error(c, err)
		return
	}
	httpx.Respond(c, toClaimView(*cl))
}

// --- renter / public handlers ---

func (h *Handler) listAvailable(c *gin.Context) {
	fromS, toS := c.Query("from"), c.Query("to")
	if fromS == "" || toS == "" {
		httpx.Error(c, httpx.BadRequest("invalid_window", "from and to are required (RFC3339)"))
		return
	}
	from, err := time.Parse(time.RFC3339, fromS)
	if err != nil {
		httpx.Error(c, httpx.BadRequest("invalid_time", "from must be RFC3339"))
		return
	}
	to, err := time.Parse(time.RFC3339, toS)
	if err != nil {
		httpx.Error(c, httpx.BadRequest("invalid_time", "to must be RFC3339"))
		return
	}
	list, aerr := h.svc.ListAvailable(c.Query("area"), from.UTC(), to.UTC())
	if aerr != nil {
		httpx.Error(c, aerr)
		return
	}
	out := make([]availableSpotView, 0, len(list))
	for _, a := range list {
		rv := make([]ruleView, 0, len(a.MatchedRules))
		for _, r := range a.MatchedRules {
			rv = append(rv, toRuleView(r))
		}
		out = append(out, availableSpotView{Spot: toSpotView(a.Spot), OwnerNickname: a.OwnerNickname, MatchedRules: rv})
	}
	httpx.Respond(c, out)
}

func (h *Handler) getSpotDetail(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	d, err := h.svc.GetSpotDetail(id)
	if err != nil {
		httpx.Error(c, err)
		return
	}
	rv := make([]ruleView, 0, len(d.ActiveRules))
	for _, r := range d.ActiveRules {
		rv = append(rv, toRuleView(r))
	}
	httpx.Respond(c, spotDetailView{Spot: toSpotView(d.Spot), OwnerNickname: d.OwnerNickname, ActiveRules: rv})
}
```

⚠️ 路由冲突注意：`api.Group("/spots", ...)` 下有 `GET /available` 和 `GET /:id` 两条。gin（httprouter）允许静态段 `available` 与参数段 `:id` 共存于同一层，静态优先匹配——这是支持的，不会 panic。若实现时 gin 版本对此报冲突，则把可租查询挪到 `GET /api/spots-available`（仍 `RequireAuth`），并在本文件注释说明。先按 `/spots/available` 实现，跑测试验证。

- [ ] **Step 2: 构建并提交**

Run: `go build ./...` && `go vet ./...`
```bash
git add internal/spot/handler.go
git commit -m "feat: spot http handlers and routes"
```

---

## Task 7: 接入 router 与 main

**Files:**
- Modify: `internal/server/router.go`, `cmd/server/main.go`

- [ ] **Step 1: 改 router.go**

在 `server.Deps` 里加一个字段 `SpotHandler *spot.Handler`（import `github.com/majh/park-link/internal/spot`），并在 `New` 里 `d.SpotHandler.RegisterRoutes(api)`（放在 `d.UserHandler.RegisterRoutes(api)` 之后）：
```go
package server

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/majh/park-link/internal/platform/middleware"
	"github.com/majh/park-link/internal/spot"
	"github.com/majh/park-link/internal/user"
)

type Deps struct {
	Auth        *middleware.Auth
	UserHandler *user.Handler
	SpotHandler *spot.Handler
}

func New(d Deps) *gin.Engine {
	r := gin.New()
	r.Use(gin.Recovery())
	r.GET("/healthz", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"status": "ok"}) })
	api := r.Group("/api")
	d.UserHandler.RegisterRoutes(api)
	d.SpotHandler.RegisterRoutes(api)
	return r
}
```

- [ ] **Step 2: 改 main.go**

在 `cmd/server/main.go` 里，`userRepo` 之后增加 spot 模块装配，并把 `SpotHandler` 传进 `server.Deps`：
```go
	// ... after userSvc and before auth/engine:
	spotSvc := spot.NewService(
		spot.NewSpotRepository(db), spot.NewClaimRepository(db), spot.NewRuleRepository(db),
		userRepo, db,
	)
	auth := middleware.NewAuth(jm, func(id uint) (middleware.AuthUser, error) {
		u, err := userRepo.FindByID(id)
		if u == nil {
			return nil, err
		}
		return u, err
	})
	engine := server.New(server.Deps{
		Auth:        auth,
		UserHandler: user.NewHandler(userSvc, auth),
		SpotHandler: spot.NewHandler(spotSvc, auth),
	})
```
（保留原有 `EnsureAdmin` 调用等；记得 import `github.com/majh/park-link/internal/spot`。如果原 main.go 里 `auth`/`engine` 已是上述形态，只需把 `spotSvc` 加进去并补 `SpotHandler` 字段。）

- [ ] **Step 3: 构建、冒烟、提交**

Run:
```bash
go build ./...
go vet ./...
export DATABASE_DSN='parklink:parklink@tcp(127.0.0.1:3306)/parklink?parseTime=true&loc=UTC&charset=utf8mb4'
export MIGRATE_DSN='mysql://parklink:parklink@tcp(127.0.0.1:3306)/parklink?multiStatements=true'
export JWT_SECRET=dev-secret WECHAT_STUB=true BOOTSTRAP_ADMIN_OPENID=stub-openid-admin
go run ./cmd/server &
PID=$!; sleep 2
ADMIN_TOKEN=$(curl -s -X POST localhost:8080/api/auth/wechat/login -H 'Content-Type: application/json' -d '{"code":"admin"}' | python3 -c 'import sys,json;print(json.load(sys.stdin)["data"]["token"])')
curl -s -X POST localhost:8080/api/admin/spots -H "Authorization: Bearer $ADMIN_TOKEN" -H 'Content-Type: application/json' -d '{"code":"A-101","area":"1栋","ref_owner_name":"张三"}'
echo
curl -s localhost:8080/api/admin/spots -H "Authorization: Bearer $ADMIN_TOKEN"
echo
kill $PID 2>/dev/null
```
Expected: 创建车位返回 `{"data":{"id":...,"code":"A-101",...}}`，列表返回含该车位。
```bash
git add internal/server/router.go cmd/server/main.go
git commit -m "feat: wire spot module into router and main"
```

---

## Task 8: HTTP 集成测试

**Files:**
- Modify: `internal/server/router_test.go`

- [ ] **Step 1: 扩展测试**

在 `internal/server/router_test.go` 里：
1. 把 `newTestServer` 的返回再加一个 `*spot.Service`（即 `func newTestServer(t *testing.T) (*gin.Engine, *user.Service, *gorm.DB, *spot.Service)`），并在内部构造 spot 模块、把 `SpotHandler` 传给 `server.Deps`。更新所有现有调用点（多数用 `_` 忽略新返回值）。import 增加 `github.com/majh/park-link/internal/spot`。
   ```go
   func newTestServer(t *testing.T) (*gin.Engine, *user.Service, *gorm.DB, *spot.Service) {
   	t.Helper()
   	gin.SetMode(gin.TestMode)
   	db := testsupport.NewDB(t)
   	userRepo := user.NewUserRepository(db)
   	jm := pjwt.NewManager("test-secret", time.Hour)
   	usvc := user.NewService(userRepo, user.NewVehicleRepository(db), wechat.NewStubClient(), jm, 100)
   	ssvc := spot.NewService(spot.NewSpotRepository(db), spot.NewClaimRepository(db), spot.NewRuleRepository(db), userRepo, db)
   	auth := middleware.NewAuth(jm, func(id uint) (middleware.AuthUser, error) {
   		u, err := userRepo.FindByID(id)
   		if u == nil {
   			return nil, err
   		}
   		return u, err
   	})
   	eng := server.New(server.Deps{Auth: auth, UserHandler: user.NewHandler(usvc, auth), SpotHandler: spot.NewHandler(ssvc, auth)})
   	return eng, usvc, db, ssvc
   }
   ```
2. 新增测试 `TestSpotClaimAndAvailabilityFlow`:
   ```go
   func TestSpotClaimAndAvailabilityFlow(t *testing.T) {
   	r, svc, _, _ := newTestServer(t)
   	if err := svc.EnsureAdmin("stub-openid-admin"); err != nil {
   		t.Fatalf("ensure admin: %v", err)
   	}
   	adminToken, _ := loginAs(t, r, "admin")
   	ownerToken, _ := loginAs(t, r, "owner")
   	renterToken, _ := loginAs(t, r, "renter")

   	// admin creates a spot
   	w := doJSON(t, r, http.MethodPost, "/api/admin/spots", adminToken, map[string]string{"code": "A-101", "area": "1栋", "ref_owner_name": "张三"})
   	if w.Code != http.StatusCreated {
   		t.Fatalf("create spot: %d %s", w.Code, w.Body.String())
   	}

   	// owner submits claim
   	w = doJSON(t, r, http.MethodPost, "/api/me/claims", ownerToken, map[string]string{"spot_code": "A-101", "proof": "房本"})
   	if w.Code != http.StatusCreated {
   		t.Fatalf("submit claim: %d %s", w.Code, w.Body.String())
   	}
   	var claimResp struct{ Data struct{ ID uint `json:"id"` } `json:"data"` }
   	_ = json.Unmarshal(w.Body.Bytes(), &claimResp)

   	// non-admin cannot approve
   	w = doJSON(t, r, http.MethodPost, "/api/admin/claims/"+strconv.FormatUint(uint64(claimResp.Data.ID), 10)+"/approve", ownerToken, nil)
   	if w.Code != http.StatusForbidden {
   		t.Fatalf("non-admin approve: %d", w.Code)
   	}
   	// admin approves
   	w = doJSON(t, r, http.MethodPost, "/api/admin/claims/"+strconv.FormatUint(uint64(claimResp.Data.ID), 10)+"/approve", adminToken, nil)
   	if w.Code != http.StatusOK {
   		t.Fatalf("approve: %d %s", w.Code, w.Body.String())
   	}

   	// owner lists own spots
   	w = doJSON(t, r, http.MethodGet, "/api/me/spots", ownerToken, nil)
   	if w.Code != http.StatusOK {
   		t.Fatalf("my spots: %d", w.Code)
   	}
   	var spotsResp struct{ Data []struct{ ID uint `json:"id"`; OwnershipStatus string `json:"ownership_status"` } `json:"data"` }
   	_ = json.Unmarshal(w.Body.Bytes(), &spotsResp)
   	if len(spotsResp.Data) != 1 || spotsResp.Data[0].OwnershipStatus != "confirmed" {
   		t.Fatalf("my spots: %+v", spotsResp.Data)
   	}
   	spotID := spotsResp.Data[0].ID

   	// owner adds a one_off availability rule
   	w = doJSON(t, r, http.MethodPost, "/api/me/spots/"+strconv.FormatUint(uint64(spotID), 10)+"/availability", ownerToken, map[string]any{
   		"kind": "one_off", "start_at": "2026-06-01T08:00:00Z", "end_at": "2026-06-01T20:00:00Z",
   		"deal_mode": "auto", "unit": "hour", "price_cents": 500,
   	})
   	if w.Code != http.StatusCreated {
   		t.Fatalf("add rule: %d %s", w.Code, w.Body.String())
   	}

   	// renter queries available spots in-window
   	w = doJSON(t, r, http.MethodGet, "/api/spots/available?from=2026-06-01T09:00:00Z&to=2026-06-01T12:00:00Z", renterToken, nil)
   	if w.Code != http.StatusOK {
   		t.Fatalf("available: %d %s", w.Code, w.Body.String())
   	}
   	var availResp struct{ Data []struct{ Spot struct{ ID uint `json:"id"` } `json:"spot"`; MatchedRules []any `json:"matched_rules"` } `json:"data"` }
   	_ = json.Unmarshal(w.Body.Bytes(), &availResp)
   	if len(availResp.Data) != 1 || availResp.Data[0].Spot.ID != spotID || len(availResp.Data[0].MatchedRules) != 1 {
   		t.Fatalf("available: %+v", availResp.Data)
   	}
   	// out-of-window => empty
   	w = doJSON(t, r, http.MethodGet, "/api/spots/available?from=2026-06-05T09:00:00Z&to=2026-06-05T12:00:00Z", renterToken, nil)
   	var emptyResp struct{ Data []any `json:"data"` }
   	_ = json.Unmarshal(w.Body.Bytes(), &emptyResp)
   	if len(emptyResp.Data) != 0 {
   		t.Fatalf("expected empty: %+v", emptyResp.Data)
   	}
   	// missing from/to => 400
   	w = doJSON(t, r, http.MethodGet, "/api/spots/available", renterToken, nil)
   	if w.Code != http.StatusBadRequest {
   		t.Fatalf("missing window: %d", w.Code)
   	}
   	// spot detail
   	w = doJSON(t, r, http.MethodGet, "/api/spots/"+strconv.FormatUint(uint64(spotID), 10), renterToken, nil)
   	if w.Code != http.StatusOK {
   		t.Fatalf("detail: %d %s", w.Code, w.Body.String())
   	}
   }

   func TestAdminImportSpots(t *testing.T) {
   	r, svc, _, _ := newTestServer(t)
   	if err := svc.EnsureAdmin("stub-openid-admin"); err != nil {
   		t.Fatalf("ensure admin: %v", err)
   	}
   	adminToken, _ := loginAs(t, r, "admin")
   	w := doJSON(t, r, http.MethodPost, "/api/admin/spots/import", adminToken, map[string]any{
   		"items": []map[string]string{
   			{"code": "C-1", "area": "3栋", "ref_owner_name": "甲"},
   			{"code": "C-2", "area": "3栋", "ref_owner_name": "乙"},
   		},
   	})
   	if w.Code != http.StatusOK {
   		t.Fatalf("import: %d %s", w.Code, w.Body.String())
   	}
   	var resp struct{ Data struct{ Created, Updated int } `json:"data"` }
   	_ = json.Unmarshal(w.Body.Bytes(), &resp)
   	if resp.Data.Created != 2 {
   		t.Fatalf("import counts: %+v", resp.Data)
   	}
   }
   ```
   （`strconv` 已在 router_test.go 的 import 里；`gorm` 也已在；只需新增 `spot` 的 import。`loginAs`/`doJSON` 复用 P1 的。）

- [ ] **Step 2: 跑全部测试**

Run（TEST_* exported）: `go test ./... -count=1`
Expected: 全绿，无 skip。

- [ ] **Step 3: 提交**

```bash
git add internal/server/router_test.go
git commit -m "test: spot module http integration tests"
```

---

## 完成标准

- `go build ./...`、`go vet ./...` 通过。
- `go test ./... -count=1`（已 export `TEST_*`）全绿、无 skip：含 `internal/spot`（availability + repository + service）与 `internal/server` 新增的 spot 集成测试。
- 冒烟：管理员能创建/导入车位；业主能提交归属声明、被审核通过后出现在"我的车位"、能加/删空闲规则、能停用车位；租客能按 `from`/`to` 查到/查不到可租车位、能看车位详情。
- 所有改动分多次提交。

---

## 自检备注（写计划时已核对）

- **import 方向**：`internal/spot` import `internal/user`、`internal/platform/{httpx,middleware}`；`internal/user` 不 import `internal/spot`；`internal/server` import `spot` 和 `user`。无环。
- **类型一致性**：`spot.NewService(spots,*claims,*rules,*user.UserRepository,*gorm.DB)`、`spot.NewHandler(*Service,*middleware.Auth)`、`server.Deps{Auth,UserHandler,SpotHandler}` 在 service/handler/router/main/router_test 各处一致。仓储方法名（`FindByID`/`FindByCode`/`Update`/`ListOwnedBy`/`ListConfirmedActive`/`UpsertByCode`/`ListPendingForSpot`/`HasPendingForSpotByUser`/`ListActiveBySpot`/`DeleteBySpot` 等）在仓储与服务间一致。`middleware.CurrentUserKey` 是 P1 导出的常量。
- **金额**：统一 `int64` 分（`price_cents`）。**时间**：DB 存 UTC；weekly 规则用 0–1440 分钟数；API 里时刻用 RFC3339、日期用 `YYYY-MM-DD`。
- **路由**：`/api/spots/available`（静态）与 `/api/spots/:id`（参数）同层共存——gin httprouter 支持静态优先匹配；若实际报冲突，按 Task 6 末尾的注释改用 `/api/spots-available`。
- **事务**：`ApproveClaim` 与 `DeleteSpot` 用 `db.Transaction`，内部用 `NewXxxRepository(tx)` 重建仓储以复用同一事务连接。
- **测试清表**：Task 1 已把 `availability_rules`/`spot_ownership_claims`/`parking_spots` 加进 `TruncateAll`。
