package audit

import "time"

// AuditLog records administrative actions for accountability.
type AuditLog struct {
	ID           uint      `gorm:"primaryKey"`
	ActorUserID  uint      `gorm:"column:actor_user_id"`
	Action       string    `gorm:"column:action"`
	TargetType   string    `gorm:"column:target_type"`
	TargetID     uint      `gorm:"column:target_id"`
	Detail       string    `gorm:"column:detail"`
	CreatedAt    time.Time `gorm:"column:created_at"`
}

func (AuditLog) TableName() string { return "audit_logs" }
