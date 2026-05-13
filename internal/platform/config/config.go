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

	OverdueRatePerHourCents int64 // 超时每小时附加费（分）
	ReminderLeadMinutes     int   // 结束前多少分钟发提醒
	VisitorLinkDefaultHours int   // 访客链接默认有效小时数
	CronIntervalSeconds     int   // 定时任务扫描间隔（秒）

	// 信用分扣减档（负数；可由 admin 在 manual_adjust 里另行调整）
	CreditDeltaRenterOverdue int
	CreditDeltaRenterNoShow  int
	CreditDeltaOwnerDefault  int
	CreditBaseScore          int // 与 P1 的 base score 一致；默认 100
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

	overdueRate, err := strconv.Atoi(getenv("OVERDUE_RATE_PER_HOUR_CENTS", "1000"))
	if err != nil {
		return Config{}, fmt.Errorf("invalid OVERDUE_RATE_PER_HOUR_CENTS: %w", err)
	}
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
