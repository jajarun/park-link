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
	tables := []string{
		"audit_logs", "disputes", "notifications", "credit_events", "billing_records",
		"visitor_links", "access_passes", "bookings",
		"availability_rules", "spot_ownership_claims", "parking_spots",
		"vehicles", "user_roles", "users",
	}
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
