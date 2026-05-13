package audit

import (
	"context"

	"gorm.io/gorm"
)

// Logger is implemented by anything that can record an audit event.
type Logger interface {
	Log(ctx context.Context, actorUserID uint, action, targetType string, targetID uint, detail string) error
}

// DBLogger writes audit events to the database.
type DBLogger struct {
	db *gorm.DB
}

// NewDBLogger returns a DBLogger backed by the given *gorm.DB.
func NewDBLogger(db *gorm.DB) *DBLogger {
	return &DBLogger{db: db}
}

// Log implements Logger by persisting the event to the database.
func (l *DBLogger) Log(_ context.Context, actorUserID uint, action, targetType string, targetID uint, detail string) error {
	repo := NewAuditRepository(l.db)
	return repo.Create(&AuditLog{
		ActorUserID: actorUserID,
		Action:      action,
		TargetType:  targetType,
		TargetID:    targetID,
		Detail:      detail,
	})
}

// NoopLogger silently discards all audit events (useful in tests).
type NoopLogger struct{}

// NewNoopLogger returns a Logger that does nothing.
func NewNoopLogger() *NoopLogger { return &NoopLogger{} }

// Log implements Logger (no-op).
func (l *NoopLogger) Log(_ context.Context, _ uint, _, _ string, _ uint, _ string) error {
	return nil
}
