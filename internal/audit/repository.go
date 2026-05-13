package audit

import "gorm.io/gorm"

func clampLimit(limit int) int {
	if limit <= 0 || limit > 200 {
		return 100
	}
	return limit
}

// AuditRepository provides persistence for AuditLog records.
type AuditRepository struct{ db *gorm.DB }

func NewAuditRepository(db *gorm.DB) *AuditRepository { return &AuditRepository{db: db} }

// Create inserts an audit log entry.
func (r *AuditRepository) Create(l *AuditLog) error {
	return r.db.Create(l).Error
}

// Search returns audit logs filtered by optional action, targetType, actorID, and targetID.
// Empty string / zero value means "no filter on that field". Results are ordered by id desc.
func (r *AuditRepository) Search(action, targetType string, actorID, targetID uint, limit int) ([]AuditLog, error) {
	var out []AuditLog
	q := r.db.Order("id DESC").Limit(clampLimit(limit))
	if action != "" {
		q = q.Where("action = ?", action)
	}
	if targetType != "" {
		q = q.Where("target_type = ?", targetType)
	}
	if actorID != 0 {
		q = q.Where("actor_user_id = ?", actorID)
	}
	if targetID != 0 {
		q = q.Where("target_id = ?", targetID)
	}
	return out, q.Find(&out).Error
}
