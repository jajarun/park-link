# P4 — 账单 + 信用分 + 通知持久化 + 纠纷 + 审计日志 实现计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 在 P1+P2+P3 基础上补齐后端剩余的横切与业务能力：
1. **账单**：订单完成（成功 / 超时退场）时生成 `billing_records`；物业可按月查看汇总并导出 CSV；`PaymentProvider` 接口预留真实微信支付（MVP 用 `AccountingPayment` 实现，只记账）。
2. **信用分**：`credit_events` 流水 + 同步更新 `users.credit_score`；自动扣分（租客超时、租客未到、业主审批超时）；物业可手工调整；用户可看自己分数与流水。
3. **通知持久化**：把 P3 的 `Notifier` 在生产环境换成 `DBNotifier`（写入 `notifications` 表 + 可选转发给微信公众号模板消息客户端），用户能列出自己的通知。
4. **纠纷**：任一方对订单发起 dispute，物业处理；闭环留痕。
5. **审计日志**：物业的关键操作（审核车位归属、冻结用户、授/撤角色、纠纷处理、账单导出、信用分手工调整）一律写 `audit_logs`，可后台查询。

**Architecture:** 沿用模块化单体 + 三层。新增 5 个领域包：`internal/billing`、`internal/credit`、`internal/notification`、`internal/dispute`、`internal/audit`。横切方向：
- 现有 `internal/booking` **加** `Hooks{OnCompleted, OnOverdue, OnNoShow func(b Booking) error}` 字段 + `SetHooks(h)` 方法，**不改构造函数签名**（避免大规模修改 P3 测试）。在 `MarkExit` / `RunOverdueSweep` / `RunNoShowSweep` 成功更新 DB 后异步调用对应 hook（失败仅记日志，不回滚业务）。
- 现有 `internal/user` 和 `internal/spot` 的 `Service` 构造函数**追加** `audit.Logger` 参数（非可选）；调用点更新；测试用 `audit.NewNoopLogger()` 占位。
- 新通知器替换：`cmd/server/main.go` 把 `notify.NewLogNotifier(...)` 换成 `notification.NewDBNotifier(...)`（`notification.Service` 实现 `notify.Notifier` 接口）。测试里继续用 `notify.NewLogNotifier(...)` 即可（不验证通知持久化的测试不需要切换）。

包依赖（不形成环）：
- `internal/audit`：无业务依赖。
- `internal/credit` → `internal/user`（更新 `users.credit_score`）。
- `internal/notification` → `internal/platform/notify`（实现其接口）。
- `internal/billing` → `internal/booking`（取 `Booking` 类型）、`internal/spot`（取 spot owner）；导出 / 查询不依赖 user。
- `internal/dispute` → `internal/booking`、`internal/spot`、`internal/audit`。
- `internal/booking` 不 import 上述新包（hooks 是函数指针，由 main 装配）。
- `internal/user`、`internal/spot` → `internal/audit`。

**Tech Stack:** 同前（Go + Gin + GORM + MySQL + golang-migrate）。CSV 用标准库 `encoding/csv`。无第三方新依赖。

前置（P1+P2+P3 已合入 main）：`internal/booking.Service` 含 `MarkExit/RunOverdueSweep/RunNoShowSweep`；`booking.Booking{ID,SpotID,RenterUserID,VehicleID,VisitorName/Phone/Plate,Source,StartAt,EndAt,Status,RuleID,Unit,UnitPriceCents,DurationMinutes,AmountCents,OverdueRateCents,DealMode,EnteredAt,ExitedAt,...}`；`spot.SpotRepository.FindByID`；`user.UserRepository.FindByID`/`Search`；`middleware`、`httpx`、`notify.Notifier/Message`、`config.Load()`、`server.Deps{Auth,UserHandler,SpotHandler,BookingHandler}` + `New`。

约定（同前）：本地 MySQL `127.0.0.1:3306`，db/user/pass = `parklink`；DB 测试前 export `TEST_DATABASE_DSN`/`TEST_MIGRATE_DSN`（见前面计划）；测试串行（`go test ./... -p 1 -count=1`）；TDD（先写失败测试 → 跑确认失败 → 实现 → 跑确认通过 → 提交）；时间一律 UTC；金额一律 `int64` 分；API 时刻 RFC3339，日期 `YYYY-MM-DD`。

---

## File Structure

```
migrations/0004_billing_credit_notify_dispute_audit.up.sql
migrations/0004_billing_credit_notify_dispute_audit.down.sql
internal/testsupport/db.go                       [MODIFY] 新表加进 TruncateAll
internal/platform/config/config.go               [MODIFY] 新增信用扣分配置项

internal/audit/model.go                          AuditLog 模型
internal/audit/repository.go                     AuditRepository
internal/audit/logger.go                         Logger 接口 + DBLogger + NoopLogger
internal/audit/logger_test.go                    DBLogger 单测（DB）
internal/audit/handler.go                        GET /api/admin/audit-logs

internal/credit/model.go                         CreditEvent 模型
internal/credit/repository.go                    EventRepository
internal/credit/service.go                       Service: AddEvent / ListByUser / GetCurrentScore
internal/credit/service_test.go                  服务测试（DB）
internal/credit/handler.go                       GET /api/me/credit, POST /api/admin/users/:id/credit

internal/notification/model.go                   Notification 模型
internal/notification/repository.go              NotificationRepository
internal/notification/service.go                 Service 实现 notify.Notifier + ListByUser
internal/notification/service_test.go            DB 测试（含 fake 转发器）
internal/notification/handler.go                 GET /api/me/notifications

internal/billing/model.go                        BillingRecord 模型
internal/billing/repository.go                   BillingRepository
internal/billing/payment.go                      PaymentProvider 接口 + AccountingPayment 实现
internal/billing/service.go                     Service: RecordCompletion / MonthlySummary / Export / 个人查询
internal/billing/service_test.go                 DB 测试
internal/billing/handler.go                      Owner 收益看板 + Admin 月度看板/导出

internal/dispute/model.go                        Dispute 模型 + 常量
internal/dispute/repository.go                   DisputeRepository
internal/dispute/service.go                      Service
internal/dispute/service_test.go                 DB 测试
internal/dispute/handler.go                      用户 + 物业端

internal/booking/service.go                      [MODIFY] 增加 Hooks + SetHooks + 三处调用点
internal/user/service.go                         [MODIFY] 构造函数追加 audit.Logger; GrantRole/RevokeRole/SetStatus 写审计
internal/spot/service.go                         [MODIFY] 构造函数追加 audit.Logger; ApproveClaim/RejectClaim/DeleteSpot 写审计
internal/server/router.go                        [MODIFY] Deps 增加 5 个新 Handler
cmd/server/main.go                               [MODIFY] 装配新模块、组合 booking hooks、替换 Notifier
internal/server/router_test.go                   [MODIFY] newTestServer 暴露新 service、新增集成测试
```

---

## 数据模型说明

- **billing_records**：`id`、`booking_id`、`renter_user_id`、`owner_user_id`、`renter_payable_cents`、`owner_receivable_cents`、`platform_retained_cents`（默认 0）、`period`（`YYYY-MM`，索引）、`amount_cents`（= renter_payable，冗余便于查询）、`created_at`。`KEY idx_billing_period(period)`、`KEY idx_billing_owner(owner_user_id, period)`、`KEY idx_billing_renter(renter_user_id, period)`、`KEY idx_billing_booking(booking_id)`。
- **credit_events**：`id`、`user_id`、`type`（VARCHAR(32)：`renter_overdue` / `renter_no_show` / `owner_default` / `manual_adjust` / `recovery`）、`delta`（INT）、`booking_id`（默认 0）、`note`（VARCHAR(255) 默认 ''）、`actor_user_id`（默认 0，管理员手动调整时填）、`created_at`。`KEY idx_credit_user(user_id)`。
- **notifications**：`id`、`user_id`、`channel`（VARCHAR(16) 默认 `wechat_template`）、`template`（VARCHAR(64)）、`content`（JSON 串，把 Notify Data + Link 序列化）、`status`（`sent` / `failed`）、`related_type`（VARCHAR(32) 默认 ''）、`related_id`（默认 0）、`created_at`。`KEY idx_notifications_user(user_id, id DESC)`。
- **disputes**：`id`、`initiator_user_id`、`booking_id`、`description`（VARCHAR(1024)）、`status`（`open` / `processing` / `resolved`）、`handler_user_id`（默认 0）、`resolution`（VARCHAR(1024) 默认 ''）、`created_at`、`resolved_at`（NULL）。`KEY idx_disputes_status(status)`、`KEY idx_disputes_booking(booking_id)`、`KEY idx_disputes_initiator(initiator_user_id)`。
- **audit_logs**：`id`、`actor_user_id`、`action`（VARCHAR(64)）、`target_type`（VARCHAR(32)）、`target_id`、`detail`（VARCHAR(1024) 默认 ''）、`created_at`。`KEY idx_audit_actor(actor_user_id, id DESC)`、`KEY idx_audit_action(action, id DESC)`、`KEY idx_audit_target(target_type, target_id)`。

---

## Task 1: 迁移 0004 + 测试清表 + 配置项

**Files:** Create `migrations/0004_billing_credit_notify_dispute_audit.up.sql` / `.down.sql`; Modify `internal/testsupport/db.go`, `internal/platform/config/config.go`, `.env.example`.

- [ ] **Step 1: up 迁移** — `migrations/0004_billing_credit_notify_dispute_audit.up.sql`:
```sql
CREATE TABLE billing_records (
  id                      BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  booking_id              BIGINT UNSIGNED NOT NULL,
  renter_user_id          BIGINT UNSIGNED NOT NULL,
  owner_user_id           BIGINT UNSIGNED NOT NULL,
  renter_payable_cents    BIGINT NOT NULL DEFAULT 0,
  owner_receivable_cents  BIGINT NOT NULL DEFAULT 0,
  platform_retained_cents BIGINT NOT NULL DEFAULT 0,
  amount_cents            BIGINT NOT NULL DEFAULT 0,
  period                  VARCHAR(7) NOT NULL,
  created_at              DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  KEY idx_billing_period (period),
  KEY idx_billing_owner (owner_user_id, period),
  KEY idx_billing_renter (renter_user_id, period),
  KEY idx_billing_booking (booking_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE credit_events (
  id            BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  user_id       BIGINT UNSIGNED NOT NULL,
  type          VARCHAR(32) NOT NULL,
  delta         INT         NOT NULL,
  booking_id    BIGINT UNSIGNED NOT NULL DEFAULT 0,
  actor_user_id BIGINT UNSIGNED NOT NULL DEFAULT 0,
  note          VARCHAR(255) NOT NULL DEFAULT '',
  created_at    DATETIME    NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  KEY idx_credit_user (user_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE notifications (
  id           BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  user_id      BIGINT UNSIGNED NOT NULL,
  channel      VARCHAR(16)  NOT NULL DEFAULT 'wechat_template',
  template     VARCHAR(64)  NOT NULL,
  content      TEXT         NOT NULL,
  status       VARCHAR(16)  NOT NULL DEFAULT 'sent',
  related_type VARCHAR(32)  NOT NULL DEFAULT '',
  related_id   BIGINT UNSIGNED NOT NULL DEFAULT 0,
  created_at   DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  KEY idx_notifications_user (user_id, id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE disputes (
  id                BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  initiator_user_id BIGINT UNSIGNED NOT NULL,
  booking_id        BIGINT UNSIGNED NOT NULL,
  description       VARCHAR(1024) NOT NULL DEFAULT '',
  status            VARCHAR(16)   NOT NULL DEFAULT 'open',
  handler_user_id   BIGINT UNSIGNED NOT NULL DEFAULT 0,
  resolution        VARCHAR(1024) NOT NULL DEFAULT '',
  created_at        DATETIME      NOT NULL DEFAULT CURRENT_TIMESTAMP,
  resolved_at       DATETIME      NULL,
  PRIMARY KEY (id),
  KEY idx_disputes_status (status),
  KEY idx_disputes_booking (booking_id),
  KEY idx_disputes_initiator (initiator_user_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE audit_logs (
  id            BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  actor_user_id BIGINT UNSIGNED NOT NULL,
  action        VARCHAR(64) NOT NULL,
  target_type   VARCHAR(32) NOT NULL,
  target_id     BIGINT UNSIGNED NOT NULL,
  detail        VARCHAR(1024) NOT NULL DEFAULT '',
  created_at    DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (id),
  KEY idx_audit_actor (actor_user_id, id),
  KEY idx_audit_action (action, id),
  KEY idx_audit_target (target_type, target_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
```

- [ ] **Step 2: down 迁移** — `migrations/0004_billing_credit_notify_dispute_audit.down.sql`:
```sql
DROP TABLE IF EXISTS audit_logs;
DROP TABLE IF EXISTS disputes;
DROP TABLE IF EXISTS notifications;
DROP TABLE IF EXISTS credit_events;
DROP TABLE IF EXISTS billing_records;
```

- [ ] **Step 3: TruncateAll** — 在 `internal/testsupport/db.go` 的 `tables` 切片最前面追加 `"audit_logs", "disputes", "notifications", "credit_events", "billing_records",`。

- [ ] **Step 4: 配置项** — 在 `internal/platform/config/config.go` 的 `Config` 加：
```go
	// 信用分扣减档（负数；可由 admin 在 manual_adjust 里另行调整）
	CreditDeltaRenterOverdue  int
	CreditDeltaRenterNoShow   int
	CreditDeltaOwnerDefault   int
	CreditBaseScore           int // 与 P1 的 base score 一致；默认 100
```
`Load()` 里读取（沿用 `getenv` 与已有 `err`）：
```go
	if c.CreditDeltaRenterOverdue, err = strconv.Atoi(getenv("CREDIT_DELTA_RENTER_OVERDUE", "-10")); err != nil {
		return Config{}, fmt.Errorf("invalid CREDIT_DELTA_RENTER_OVERDUE: %w", err)
	}
	if c.CreditDeltaRenterNoShow, err = strconv.Atoi(getenv("CREDIT_DELTA_RENTER_NO_SHOW", "-5")); err != nil {
		return Config{}, fmt.Errorf("invalid CREDIT_DELTA_RENTER_NO_SHOW: %w", err)
	}
	if c.CreditDeltaOwnerDefault, err = strconv.Atoi(getenv("CREDIT_DELTA_OWNER_DEFAULT", "-10")); err != nil {
		return Config{}, fmt.Errorf("invalid CREDIT_DELTA_OWNER_DEFAULT: %w", err)
	}
	if c.CreditBaseScore, err = strconv.Atoi(getenv("CREDIT_BASE_SCORE", "100")); err != nil {
		return Config{}, fmt.Errorf("invalid CREDIT_BASE_SCORE: %w", err)
	}
```
`.env.example` 末尾追加：
```
CREDIT_DELTA_RENTER_OVERDUE=-10
CREDIT_DELTA_RENTER_NO_SHOW=-5
CREDIT_DELTA_OWNER_DEFAULT=-10
CREDIT_BASE_SCORE=100
```

- [ ] **Step 5: 验证并提交** — `go build ./...`；`go test ./internal/user/... -p 1 -count=1`（exported TEST_*；会跑迁移 0004）。
```bash
git add migrations/0004_*.sql internal/testsupport/db.go internal/platform/config/config.go .env.example
git commit -m "feat: migration 0004 (billing, credit, notifications, disputes, audit) + config"
```

---

## Task 2: 审计日志包（Logger 接口 + DBLogger + NoopLogger）

**Files:** Create `internal/audit/{model.go,repository.go,logger.go,logger_test.go}`.

`AuditLog` 模型（gorm tags 同前；表 `audit_logs`）：`ID, ActorUserID, Action, TargetType, TargetID uint, Detail string, CreatedAt time.Time`。

`AuditRepository`（注入 `*gorm.DB`）：
- `Create(l *AuditLog) error`
- `Search(action, targetType string, actorID, targetID uint, limit int) ([]AuditLog, error)`（"" 与 0 不加条件；按 id desc；`clampLimit` 同前规则）

`Logger` 接口：
```go
type Logger interface {
	Log(ctx context.Context, actorUserID uint, action, targetType string, targetID uint, detail string) error
}
```
`DBLogger` 实现：`db *gorm.DB`；`Log` → `repo.Create(&AuditLog{...})`。`NoopLogger` 实现：`Log` 返回 nil。提供 `NewDBLogger(db *gorm.DB) *DBLogger` 和 `NewNoopLogger() *NoopLogger`。

- [ ] **TDD**：`logger_test.go` 先用 `testsupport.NewDB(t)` 建一个 DBLogger，调 `Log(...)`，然后用 repo `Search` 读回断言字段；再测 NoopLogger 不报错；再测 Search 过滤（多写几条、按 action / targetType 过滤）。失败 → 实现 → PASS。
- [ ] `go build ./...` && `git add internal/audit/ && git commit -m "feat: audit log package with tests"`

---

## Task 3: 信用分包（model + repo + service）

**Files:** Create `internal/credit/{model.go,repository.go,service.go,service_test.go}`.

`CreditEvent` 模型：表 `credit_events`；字段 `ID, UserID, Type, Delta int, BookingID uint, ActorUserID uint, Note string, CreatedAt`。

事件类型常量：
```go
const (
	EventRenterOverdue = "renter_overdue"
	EventRenterNoShow  = "renter_no_show"
	EventOwnerDefault  = "owner_default"
	EventManualAdjust  = "manual_adjust"
	EventRecovery      = "recovery"
)
```

`EventRepository`：
- `Create(e *CreditEvent) error`、`ListByUser(userID uint, limit int) ([]CreditEvent, error)`（按 id desc）、`SumDeltaByUser(userID uint) (int, error)`（`SELECT COALESCE(SUM(delta),0) FROM credit_events WHERE user_id = ?`）。

`Service` 依赖：`*EventRepository`、`*user.UserRepository`、`*gorm.DB`、各事件 `delta` map（构造时传入）和 `BaseScore int`。
```go
type Deltas struct {
	RenterOverdue int
	RenterNoShow  int
	OwnerDefault  int
}
func NewService(events *EventRepository, users *user.UserRepository, db *gorm.DB, deltas Deltas, baseScore int) *Service
```

方法：
- `AddEvent(ctx context.Context, userID uint, eventType string, delta int, bookingID uint, actorUserID uint, note string) (*CreditEvent, error)`：
  - 在事务里：`Create(&CreditEvent{...})`；用 `user.NewUserRepository(tx).FindByID(userID)`，若非 nil 计算新分 `score = baseScore + sum(deltas)` —— 用 `EventRepository(tx).SumDeltaByUser(userID)` 拿和，赋给 user.CreditScore，然后 `tx.Model(&user.User{}).Where("id=?", userID).Update("credit_score", newScore)`。提交。返回 event。
  - 若 `userID == 0` → 直接返回 `(nil, nil)`（访客等不计分）。
- 便利方法（包内一行包装 AddEvent）：
  - `AddRenterOverdue(ctx, userID, bookingID uint) error`：`delta = deltas.RenterOverdue`、`type=EventRenterOverdue`、`note="booking overdue"`。
  - `AddRenterNoShow(ctx, userID, bookingID uint) error`
  - `AddOwnerDefault(ctx, userID, bookingID uint) error`
  - `AdminAdjust(ctx, targetUserID uint, delta int, adminID uint, note string) (*CreditEvent, error)`（`actor=adminID`、type=`EventManualAdjust`）。
- 查询：
  - `GetCurrentScore(userID uint) (int, error)`：`SumDeltaByUser` 后返回 `baseScore + sum`。
  - `ListByUser(userID uint, limit int) ([]CreditEvent, error)` → repo 直传。

- [ ] **TDD**：service_test.go 覆盖：`AddRenterOverdue` 后 user.credit_score 减少了对应 delta；多个事件累加；`AddEvent(0, ...)` 返回 (nil,nil) 且无副作用；`GetCurrentScore` 等于 base + 流水和；`AdminAdjust` 写入 actor_user_id。`mkUser` helper 仿 P2。提交：`git add internal/credit/ && git commit -m "feat: credit events service with tests"`

---

## Task 4: 信用分 HTTP

**Files:** Create `internal/credit/handler.go`.

视图：
```go
type creditEventView struct {
	ID         uint   `json:"id"`
	Type       string `json:"type"`
	Delta      int    `json:"delta"`
	BookingID  uint   `json:"booking_id"`
	Note       string `json:"note"`
	CreatedAt  string `json:"created_at"` // RFC3339
}
type myCreditView struct {
	Score  int               `json:"score"`
	Events []creditEventView `json:"events"`
}
```

路由（在 `RegisterRoutes(api *gin.RouterGroup)`）：
- `GET /api/me/credit` (`RequireAuth`) → 200 `{data: myCreditView}`（取 currentUser.ID；`svc.GetCurrentScore` + `svc.ListByUser(uid, 50)`）。
- `POST /api/admin/users/:id/credit` (`RequireAuth + RequireRole(admin)`) body `{delta int, note string}` → 200 `{data: creditEventView}`（调 `AdminAdjust`；`delta == 0` 时 BadRequest `invalid_delta`）。

handler 写法仿 P3：本地 `currentUserID(c)`、`parseID(c,"id")`、`httpx.Error/Respond/NoContent`。无需 TDD（薄）；写好后 `go build ./...` && `git commit -m "feat: credit http endpoints"`（与 wiring 一起或单独都行；建议单独）。

---

## Task 5: 通知持久化包（service 实现 notify.Notifier + 列表）

**Files:** Create `internal/notification/{model.go,repository.go,service.go,service_test.go}`.

`Notification` 模型：表 `notifications`；字段 `ID, UserID, Channel, Template, Content string, Status, RelatedType string, RelatedID uint, CreatedAt`。

`NotificationRepository`：`Create(n *Notification) error`、`ListByUser(userID uint, limit int) ([]Notification, error)`（按 id desc，`clampLimit`）。

`Service`（实现 `notify.Notifier`）：
```go
type Service struct {
	repo    *NotificationRepository
	forward notify.Notifier // optional; if non-nil, also forward Send (e.g. real WeChat client later)
}
func NewService(repo *NotificationRepository, forward notify.Notifier) *Service
func (s *Service) Send(ctx context.Context, m notify.Message) error
func (s *Service) ListByUser(userID uint, limit int) ([]Notification, error)
```
`Send`:
- 若 `m.UserID == 0` → 返回 nil（不存）。
- 用 `encoding/json` 把 `struct{Data map[string]string; Link string}{m.Data, m.Link}` 序列化为字符串作为 `Content`。
- `n := Notification{UserID:m.UserID, Channel:"wechat_template", Template:m.Template, Content:contentJSON, Status:"sent"}`；`repo.Create(&n)`。
- 若 `s.forward != nil`：`if err := s.forward.Send(ctx, m); err != nil { mark status="failed"; repo.Update? }` —— 简化：先 forward 再 create，把 forward 的结果作为 status：
  ```go
  status := "sent"
  if s.forward != nil {
      if err := s.forward.Send(ctx, m); err != nil { status = "failed" }
  }
  // create with status
  ```
- 返回 nil（持久化失败也仅返回 error 让上层日志即可，但通常不阻塞业务）。

- [ ] **TDD**：service_test.go 覆盖：`Send` 写入 DB（断言 Content 含 JSON 串、Template/Channel/Status 正确）；`Send(userID=0)` 不写；带 fake forward 成功 → status="sent"，fake forward 报错 → status="failed"；`ListByUser` 返回最近 N 条 desc。提交。

---

## Task 6: 通知 HTTP + 主流程切换

**Files:** Create `internal/notification/handler.go`；**[MODIFY] `cmd/server/main.go`**（先不动 booking 注入；只是把 `notifier` 改为 `notification.NewService(repo, nil)` 实例并继续传给 booking）。

`handler.go`：
- 视图 `notificationView{ID uint, Template string, Content string, Status string, CreatedAt string}`。
- 路由 `GET /api/me/notifications` (`RequireAuth`) → 200 `{data:[notificationView]}`（`svc.ListByUser(currentUserID, 50)`）。

`main.go` 修改：
```go
	notifRepo := notification.NewNotificationRepository(db)
	notifSvc := notification.NewService(notifRepo, nil) // forward=nil for now
	bookingSvc := booking.NewService(
		// ... 其它依赖不变 ...
		notifSvc,  // 之前是 notify.NewLogNotifier(logger)
		db,
		cfg.OverdueRatePerHourCents, cfg.ReminderLeadMinutes, cfg.VisitorLinkDefaultHours,
	)
```
（在 P3 测试里仍然用 `notify.NewLogNotifier(...)` 即可——不强制全部切到 DB notifier。）

提交：`git add internal/notification/ cmd/server/main.go && git commit -m "feat: notification persistence + replace LogNotifier in main"`

---

## Task 7: 账单包（model + repo + payment + service）

**Files:** Create `internal/billing/{model.go,repository.go,payment.go,service.go,service_test.go}`.

`BillingRecord` 模型：表 `billing_records`；字段 `ID, BookingID, RenterUserID, OwnerUserID uint, RenterPayableCents, OwnerReceivableCents, PlatformRetainedCents, AmountCents int64, Period string, CreatedAt time.Time`。

`BillingRepository`：
- `Create(r *BillingRecord) error`
- `FindByBookingID(bookingID uint) (*BillingRecord, error)`
- `ListByOwner(ownerUserID uint, period string, limit int) ([]BillingRecord, error)`（period="" 不加条件）
- `ListByRenter(renterUserID uint, period string, limit int) ([]BillingRecord, error)`
- `ListByPeriod(period string, limit int) ([]BillingRecord, error)`
- `MonthlySummary(period string) (totalRecords int64, totalRenterPayable, totalOwnerReceivable int64, err error)`（一次 SQL：`SELECT COUNT(*), COALESCE(SUM(renter_payable_cents),0), COALESCE(SUM(owner_receivable_cents),0) FROM billing_records WHERE period = ?`，用 `db.Raw(...).Row().Scan(...)`）

`PaymentProvider` 接口（`payment.go`）：
```go
type ChargeRequest struct {
	BookingID     uint
	RenterUserID  uint
	OwnerUserID   uint
	AmountCents   int64
	Period        string
}
type ChargeResult struct {
	BillingRecord *BillingRecord // for accounting impl; future: ExternalID, Status, etc.
}
type PaymentProvider interface {
	Charge(ctx context.Context, req ChargeRequest) (*ChargeResult, error)
}
```
`AccountingPayment` 实现：拿到 `repo *BillingRepository`；`Charge` → idempotent：先 `FindByBookingID(BookingID)`，若已存在则直接返回该 record；否则 `Create(&BillingRecord{BookingID, RenterUserID, OwnerUserID, RenterPayableCents:AmountCents, OwnerReceivableCents:AmountCents, PlatformRetainedCents:0, AmountCents, Period})`。`NewAccountingPayment(repo) *AccountingPayment`。

`Service`：
```go
type Service struct {
	repo    *BillingRepository
	payment PaymentProvider
	spots   *spot.SpotRepository // for owner lookup
	audit   audit.Logger
}
func NewService(repo *BillingRepository, payment PaymentProvider, spots *spot.SpotRepository, auditLog audit.Logger) *Service
```
方法：
- `RecordCompletion(ctx context.Context, b booking.Booking) error`：
  - `if b.RenterUserID == 0 || b.AmountCents <= 0` → 返回 nil（访客 / 0 元单不记）。
  - 查 spot：`spot.FindByID(b.SpotID)`；若 nil 或 `OwnerUserID == 0` → 返回 nil。
  - `period := b.EndAt.UTC().Format("2006-01")`（若 `b.ExitedAt != nil` 用 `b.ExitedAt`）—— 用 `exitedAt` 优先。
  - 调 `payment.Charge(ctx, ChargeRequest{...})`；返回 nil（错误向上传）。
- `ListByOwner(ownerUserID uint, period string) ([]BillingRecord, error)` / `ListByRenter` / `ListByPeriod`：直传 repo（limit 用 200）。
- `MonthlySummary(period string) (Stats, error)`：调 repo 同名方法，返回 `Stats{TotalRecords int64, TotalRenterPayableCents, TotalOwnerReceivableCents int64, Period string}`。
- `Export(ctx context.Context, adminID uint, period string) ([]byte, string, error)`：列 `ListByPeriod(period, 10000)`，用 `encoding/csv` 写出表头 `booking_id,renter_user_id,owner_user_id,amount_cents,period,created_at`，每条一行；写完 `audit.Log(ctx, adminID, "billing.export", "period", 0, period)`；返回 `(bytes, "billing_"+period+".csv", nil)`。

- [ ] **TDD**：service_test.go 覆盖：`RecordCompletion` 写入预期 record（renter_payable==owner_receivable==AmountCents、period=YYYY-MM、idempotent 重复调用不重复写）；访客单（RenterUserID==0）/0 元单 不写；`MonthlySummary` 三个聚合正确；`Export` 字节非空、首行表头正确、行数 = 记录数。`mkUser`/spot helper 仿 P2。提交：`git add internal/billing/ && git commit -m "feat: billing records, payment provider, monthly summary, csv export"`

---

## Task 8: 账单 HTTP

**Files:** Create `internal/billing/handler.go`.

视图 `billingRecordView{ID, BookingID, RenterUserID, OwnerUserID uint, AmountCents int64, Period string, CreatedAt string}`。`statsView{Period string, TotalRecords int64, TotalRenterPayableCents, TotalOwnerReceivableCents int64}`。

路由：
- `GET /api/me/billing?period=YYYY-MM&as=owner|renter`（默认 owner）(`RequireAuth`) → 200 `{data: [billingRecordView]}`。owner 调 `ListByOwner(uid, period)`；renter 调 `ListByRenter`。
- `GET /api/admin/billing?period=` (`RequireAuth + admin`) → 200 `{data: [billingRecordView]}`。
- `GET /api/admin/billing/summary?period=` (`admin`) → 200 `{data: statsView}`。
- `GET /api/admin/billing/export?period=` (`admin`) → 200 `text/csv`，`Content-Disposition: attachment; filename="billing_YYYY-MM.csv"`，body 为 CSV 字节。

注意 export 不走 `httpx.Respond`，直接写 header + `c.Data(200, "text/csv; charset=utf-8", bytes)`。

提交：`git add internal/billing/handler.go && git commit -m "feat: billing http endpoints"`

---

## Task 9: 订单服务加 Hooks（不改构造函数签名）

**Files:** Modify `internal/booking/service.go`.

- [ ] 加类型：
```go
type Hooks struct {
	OnCompleted func(b Booking) error // booking transitioned to completed (success / overdue exit)
	OnOverdue   func(b Booking) error // booking marked overdue by sweep
	OnNoShow    func(b Booking) error // booking marked completed (confirmed no-show) or rejected (pending_approval timeout) by no-show sweep
}
```
在 `Service` struct 加 `hooks Hooks` 字段，加方法：
```go
// SetHooks installs lifecycle callbacks. Optional; nil hook funcs are skipped.
func (s *Service) SetHooks(h Hooks) { s.hooks = h }

func (s *Service) runHook(name string, fn func(Booking) error, b Booking) {
	if fn == nil { return }
	if err := fn(b); err != nil { /* log via s.logger if available; for now println-equivalent via fmt */
		// Use slog package-level default to avoid plumbing more deps.
		// (acceptable for MVP best-effort lifecycle hooks)
	}
}
```
（实现里也可用 `log/slog.Default().Error("booking hook", "name", name, "err", err)`。）

- [ ] 调用点：
  - `MarkExit` 成功（事务提交后、return 前）→ `s.runHook("OnCompleted", s.hooks.OnCompleted, *b)`。
  - `RunOverdueSweep` 每条成功更新后 → `s.runHook("OnOverdue", s.hooks.OnOverdue, b)`。
  - `RunNoShowSweep` 每条成功更新后 → `s.runHook("OnNoShow", s.hooks.OnNoShow, b)`。

- [ ] **测试**：在 `internal/booking/service_test.go` 新增一条测试 `TestHooksFireOnLifecycle`：构造 service、设置 hooks 记录调用、走 confirmed→entry→exit、走 in_progress→sweep overdue、走 confirmed→sweep no-show，断言三种 hook 各被调用一次且收到的 booking 字段正确。其余既有测试**不需要改**（默认 hooks 全 nil）。

- [ ] `go test ./internal/booking/... -p 1 -count=1` 全绿；提交 `git add internal/booking/service.go internal/booking/service_test.go && git commit -m "feat: booking lifecycle hooks (OnCompleted/OnOverdue/OnNoShow)"`

---

## Task 10: 在 main 装配 hooks（billing + credit + spot 查询）

**Files:** Modify `cmd/server/main.go`.

- [ ] 装配（在 booking 之后、调 `engine.Run` 之前）：
```go
	auditLog := audit.NewDBLogger(db)
	creditSvc := credit.NewService(
		credit.NewEventRepository(db), userRepo, db,
		credit.Deltas{
			RenterOverdue: cfg.CreditDeltaRenterOverdue,
			RenterNoShow:  cfg.CreditDeltaRenterNoShow,
			OwnerDefault:  cfg.CreditDeltaOwnerDefault,
		},
		cfg.CreditBaseScore,
	)
	billingRepo := billing.NewBillingRepository(db)
	billingSvc := billing.NewService(billingRepo, billing.NewAccountingPayment(billingRepo), spot.NewSpotRepository(db), auditLog)

	bookingSvc.SetHooks(booking.Hooks{
		OnCompleted: func(b booking.Booking) error { return billingSvc.RecordCompletion(context.Background(), b) },
		OnOverdue:   func(b booking.Booking) error { return creditSvc.AddRenterOverdue(context.Background(), b.RenterUserID, b.ID) },
		OnNoShow: func(b booking.Booking) error {
			switch b.Status {
			case booking.StatusCompleted:
				return creditSvc.AddRenterNoShow(context.Background(), b.RenterUserID, b.ID)
			case booking.StatusRejected:
				sp, _ := spot.NewSpotRepository(db).FindByID(b.SpotID)
				if sp == nil { return nil }
				return creditSvc.AddOwnerDefault(context.Background(), sp.OwnerUserID, b.ID)
			}
			return nil
		},
	})
```
（imports 增加 `internal/audit`、`internal/credit`、`internal/billing`、`context`。）

- [ ] `go build ./...` && `go vet ./...`，提交 `git add cmd/server/main.go && git commit -m "feat: wire booking hooks (billing + credit + audit)"`

---

## Task 11: 纠纷包

**Files:** Create `internal/dispute/{model.go,repository.go,service.go,service_test.go,handler.go}`.

`Dispute` 模型：表 `disputes`；字段 `ID, InitiatorUserID, BookingID uint, Description string, Status string, HandlerUserID uint, Resolution string, CreatedAt time.Time, ResolvedAt *time.Time`。

常量：
```go
const (
	StatusOpen       = "open"
	StatusProcessing = "processing"
	StatusResolved   = "resolved"
)
```

`DisputeRepository`：`Create`、`FindByID`、`Update`、`ListByInitiator(userID, status, limit)`、`ListByOwner(ownerUserID, status, limit)`（子查询：disputes 关联 bookings → spots，owner_user_id = ?）、`Search(status, limit)`。`ListByOwner` 实现：
```go
func (r *DisputeRepository) ListByOwner(ownerUserID uint, status string, limit int) ([]Dispute, error) {
	var out []Dispute
	q := r.db.
		Where("booking_id IN (?)",
			r.db.Model(&booking.Booking{}).Select("id").
				Where("spot_id IN (?)", r.db.Model(&spot.ParkingSpot{}).Select("id").Where("owner_user_id = ?", ownerUserID)),
		).Order("id DESC").Limit(clampLimit(limit))
	if status != "" { q = q.Where("status = ?", status) }
	return out, q.Find(&out).Error
}
```

`Service` 依赖：`*DisputeRepository`、`*booking.BookingRepository`、`*spot.SpotRepository`、`audit.Logger`、`*gorm.DB`。构造 `NewService(disputes, bookings, spots, auditLog, db)`。

方法：
- `Create(ctx, actorUserID, bookingID uint, description string) (*Dispute, error)`：
  - description="" → BadRequest `invalid_description`。
  - 查 booking；nil → NotFound `booking_not_found`；查 spot；权限：`booking.RenterUserID == actorUserID || (spot != nil && spot.OwnerUserID == actorUserID)` 否则 Forbidden `not_party_to_booking`。
  - 建 dispute `Status=StatusOpen`、`InitiatorUserID=actorUserID`、`BookingID`、`Description`。
- `ListMine(ctx, userID uint) ([]Dispute, error)`：合并 `ListByInitiator` 与 `ListByOwner`（去重）—— 简化：分别查、合并按 id desc 截断。
- `SearchAdmin(ctx, status string, limit int) ([]Dispute, error)` → repo.Search。
- `Process(ctx, adminID, disputeID uint) (*Dispute, error)`：查；nil NotFound；`Status != StatusOpen` → Conflict `not_open`；`Status=StatusProcessing`、`HandlerUserID=adminID`、Update；`audit.Log(adminID, "dispute.process", "dispute", disputeID, "")`。
- `Resolve(ctx, adminID, disputeID uint, resolution string) (*Dispute, error)`：查；nil NotFound；`Status not in (open, processing)` → Conflict `not_resolvable`；`Status=StatusResolved`、`HandlerUserID=adminID`、`Resolution=resolution`、`now := time.Now().UTC(); ResolvedAt=&now`、Update；audit log `dispute.resolve` detail=resolution。

`handler.go` 路由：
- `POST /api/bookings/:id/disputes` (`RequireAuth`) body `{description}` → 201 `{data:disputeView}`。
- `GET /api/me/disputes` (`RequireAuth`) → 200 `{data:[disputeView]}`。
- `GET /api/admin/disputes?status=` (`admin`) → 200 `{data:[disputeView]}`。
- `POST /api/admin/disputes/:id/process` (`admin`) → 200。
- `POST /api/admin/disputes/:id/resolve` (`admin`) body `{resolution}` → 200。

视图 `disputeView{ID, InitiatorUserID, BookingID, HandlerUserID uint, Description, Status, Resolution string, CreatedAt string, ResolvedAt *string}`。

- [ ] **TDD**：service_test.go 覆盖：renter / owner 都能 Create；第三方 → Forbidden；ListMine 返回 renter 与 owner 各自相关的；Process / Resolve 状态机校验；audit logger 收到了对应记录（用 testLogger 或 DBLogger + 验证）。提交。

---

## Task 12: user/spot 现有服务接入 audit

**Files:** Modify `internal/user/service.go`、`internal/spot/service.go`、相关测试与 `cmd/server/main.go`、`internal/server/router_test.go`。

- [ ] **user.Service**：构造函数追加 `auditLog audit.Logger` 参数（放在最后）；service 加字段；调用 `s.audit.Log(...)`：
  - `GrantRole(targetID, role)` 成功后 `Log(ctx, ?, "user.grant_role", "user", targetID, role)`。问题：调用方提供 actor 吗？目前 service 方法签名没有 actor。简单做法：方法签名追加 `actorUserID uint` 给写审计的方法。新签名：`GrantRole(targetID uint, role string, actorUserID uint) error`、`RevokeRole(targetID uint, role string, actorUserID uint) error`、`SetStatus(targetID uint, status string, actorUserID uint) error`。
  - handler 调用处用 `middleware.CurrentUser(c).ID`（已经在请求里）。
- [ ] **spot.Service**：构造函数追加 `auditLog audit.Logger`。
  - 已经有 `adminID` 参数的方法（`ApproveClaim(adminID,claimID)`、`RejectClaim(adminID,claimID,note)`）成功后 `Log(ctx, adminID, "spot.approve_claim"/"spot.reject_claim", "claim", claimID, note)`。
  - 新加 actor 参数的方法：`DeleteSpot(spotID uint, actorAdminID uint) error`（追加参数）→ 成功后 `Log(ctx, actorAdminID, "spot.delete", "parking_spot", spotID, "")`。`UpdateSpot`/`CreateSpot`/`ImportSpots` 可暂不写审计（不在 must-have 清单）。
- [ ] 更新 handler 调用、tests、main。注意 user.handler 里 admin 路由调用 `svc.GrantRole(id, req.Role)` → 改成 `svc.GrantRole(id, req.Role, currentUserID(c))`，等等。
- [ ] **测试更新**：现有 `internal/user/service_test.go`、`internal/spot/service_test.go`、`internal/server/router_test.go`：
  - 构造 service 时多传一个 audit.Logger 参数 → 用 `audit.NewNoopLogger()`。
  - `GrantRole/RevokeRole/SetStatus/DeleteSpot` 测试调用追加 actor 参数（任意值如 0 或 admin 用户 id）。
  - 测试整体行为不变。
- [ ] `go test ./... -p 1 -count=1` 全绿。提交 `git add internal/user internal/spot cmd/server/main.go internal/server/router_test.go && git commit -m "feat: wire audit logger into user and spot services"`

---

## Task 13: 后台审计日志查询

**Files:** Create `internal/audit/handler.go`.

`Handler{repo *AuditRepository, auth *middleware.Auth}`：
- `GET /api/admin/audit-logs?action=&target_type=&actor_user_id=&target_id=` (`admin`) → 200 `{data:[auditLogView]}`。`limit` 内部 100。
- 视图 `auditLogView{ID, ActorUserID, TargetID uint, Action, TargetType, Detail string, CreatedAt string}`。

`NewHandler(repo *AuditRepository, auth *middleware.Auth)`。`RegisterRoutes(api *gin.RouterGroup)` 注册以上。

提交：`git add internal/audit/handler.go && git commit -m "feat: admin audit log query endpoint"`

---

## Task 14: 接入 router 与 main，HTTP 集成测试

**Files:** Modify `internal/server/router.go`, `cmd/server/main.go`, `internal/server/router_test.go`.

- [ ] **router.go** `Deps` 追加 5 字段：`CreditHandler *credit.Handler`、`NotificationHandler *notification.Handler`、`BillingHandler *billing.Handler`、`DisputeHandler *dispute.Handler`、`AuditHandler *audit.Handler`。`New` 里依次 `RegisterRoutes(api)`。
- [ ] **main.go** 构造对应 handler 并塞进 `server.Deps`：
```go
	server.Deps{
		Auth: auth,
		UserHandler:         user.NewHandler(userSvc, auth),
		SpotHandler:         spot.NewHandler(spotSvc, auth),
		BookingHandler:      booking.NewHandler(bookingSvc, auth),
		CreditHandler:       credit.NewHandler(creditSvc, auth),
		NotificationHandler: notification.NewHandler(notifSvc, auth),
		BillingHandler:      billing.NewHandler(billingSvc, auth),
		DisputeHandler:      dispute.NewHandler(disputeSvc, auth),
		AuditHandler:        audit.NewHandler(audit.NewAuditRepository(db), auth),
	}
```
（其中 `disputeSvc := dispute.NewService(dispute.NewDisputeRepository(db), booking.NewBookingRepository(db), spot.NewSpotRepository(db), auditLog, db)`。）

- [ ] **router_test.go** `newTestServer` 暴露新 service（至少返回 billingSvc/creditSvc/disputeSvc，以便测试断言），构造完整 Deps；构造 booking service 之后设置 hooks（同 main）；audit logger 用 `audit.NewDBLogger(db)`（这样能验证 audit 记录）。其它现有测试调用 newTestServer 处加 `_, _, _` 占位。

- [ ] 新增集成测试：
  - `TestBillingOnExit`：跑通 auto 下单 → enter → exit；查 `GET /api/me/billing?as=renter&period=YYYY-MM` 应返回 1 条；`GET /api/me/billing?as=owner` 在 owner 视角也应返回 1 条。
  - `TestOverdueAddsCreditEvent`：构造一个 in_progress 且 end_at 在过去的 booking、`bookingSvc.RunOverdueSweep(now)` → 1 条；`GET /api/me/credit`（用 renter 的 token）应看到分数降低与流水。
  - `TestAdminCreditAdjust`：admin 调 `POST /api/admin/users/:id/credit` 加/减分；user 端能看到。
  - `TestDisputeFlow`：renter 或 owner `POST /api/bookings/:id/disputes`、admin `process`、admin `resolve`、audit logs 中能搜到 `dispute.resolve`。
  - `TestNotificationsPersist`：用 DBNotifier 替换 booking 的 notifier（在 test setup 里把 newTestServer 改成构造时用 `notification.NewService(notification.NewNotificationRepository(db), nil)` 作为 notifier 传给 booking）；走一次 booking auto → `GET /api/me/notifications` 能看到至少一条。
  - `TestAuditLogQuery`：admin 操作（grant role / freeze user / approve claim 任选）后 `GET /api/admin/audit-logs?action=...` 能查到。
  - `TestBillingExportCSV`：跑通一笔 billing 后调 `GET /api/admin/billing/export?period=YYYY-MM` → `Content-Type: text/csv`、body 至少含表头与一行。

- [ ] `go test ./... -p 1 -count=1` 全绿、无 skip。提交 `git add internal/server cmd/server/main.go && git commit -m "test: wire and integration-test billing/credit/notification/dispute/audit"`

---

## 完成标准
- `go build ./...`、`go vet ./...` 通过。
- `go test ./... -p 1 -count=1`（已 export TEST_*）全绿、无 skip：含 `internal/audit`、`internal/credit`、`internal/notification`、`internal/billing`、`internal/dispute`、新版 `internal/booking`（含 hooks 测试）、`internal/server` 新增的多个集成测试。
- 冒烟：完成一单 auto 流后查看持有者 `/api/me/billing?as=owner&period=YYYY-MM` 有 1 条；admin 调 `/api/admin/billing/summary` 看到总额；adjust 信用分；发起+处理+解决一笔纠纷；查 audit-logs；查 `/api/me/notifications` 有该订单的若干通知。
- 所有改动分多次提交。

---

## 自检备注（写计划时已核对）
- **import 方向**：`internal/credit` → `internal/user`；`internal/billing` → `internal/booking, internal/spot, internal/audit`；`internal/dispute` → `internal/booking, internal/spot, internal/audit`；`internal/notification` → `internal/platform/notify`；`internal/audit` 无业务依赖；`internal/user` → `internal/audit`；`internal/spot` → `internal/audit`；`internal/booking` **不** import 新包（hooks 是函数指针）。无环。
- **booking.Service 兼容性**：用 `SetHooks` 而非追加构造参数，P3 已有的测试不需要改。Task 9 仅新增一条测试，其余测试维持原样。
- **签名一致性**：`user.NewService(..., auditLog audit.Logger)`、`spot.NewService(..., auditLog audit.Logger)`、`credit.NewService(events, users, db, deltas, baseScore)`、`billing.NewService(repo, payment, spots, auditLog)`、`dispute.NewService(disputes, bookings, spots, auditLog, db)`、`notification.NewService(repo, forward)`、`audit.NewDBLogger(db)`/`NewNoopLogger()`。`user.Service.GrantRole/RevokeRole/SetStatus` 与 `spot.Service.DeleteSpot` 新增 `actorAdminID uint` 末位参数；`spot.Service.ApproveClaim/RejectClaim` 已有 adminID 参数。
- **金额、时间、JSON**：全部统一 `int64` 分 / UTC / RFC3339。CSV export 用 `text/csv; charset=utf-8` + `Content-Disposition: attachment`。
- **测试清表**：Task 1 已把 5 张新表加进 `TruncateAll`。
- **审计落点**（必填）：`user.grant_role` / `user.revoke_role` / `user.set_status`；`spot.approve_claim` / `spot.reject_claim` / `spot.delete`；`dispute.process` / `dispute.resolve`；`billing.export`；`credit.admin_adjust`（在 credit handler 里调 `audit.Log(currentUserID, "credit.admin_adjust", "user", targetID, "delta="+strconv.Itoa(delta))`——记得在 credit.Handler 里注入 audit.Logger）。
- **CSV 性能**：MonthlyExport 直接 ListByPeriod(limit=10000) 拿全月数据，单小区量级足够；后期可流式。
