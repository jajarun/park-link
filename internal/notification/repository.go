package notification

import "gorm.io/gorm"

func clampLimit(limit int) int {
	if limit <= 0 || limit > 200 {
		return 100
	}
	return limit
}

// NotificationRepository provides persistence for Notification records.
type NotificationRepository struct{ db *gorm.DB }

// NewNotificationRepository creates a new NotificationRepository.
func NewNotificationRepository(db *gorm.DB) *NotificationRepository {
	return &NotificationRepository{db: db}
}

// Create inserts a new Notification record.
func (r *NotificationRepository) Create(n *Notification) error {
	return r.db.Create(n).Error
}

// ListByUser returns the most recent notifications for a user, ordered by id desc.
func (r *NotificationRepository) ListByUser(userID uint, limit int) ([]Notification, error) {
	var out []Notification
	return out, r.db.
		Where("user_id = ?", userID).
		Order("id DESC").
		Limit(clampLimit(limit)).
		Find(&out).Error
}
