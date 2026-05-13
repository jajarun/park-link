package credit

import "gorm.io/gorm"

func clampLimit(limit int) int {
	if limit <= 0 || limit > 200 {
		return 100
	}
	return limit
}

// EventRepository provides persistence for CreditEvent records.
type EventRepository struct{ db *gorm.DB }

func NewEventRepository(db *gorm.DB) *EventRepository { return &EventRepository{db: db} }

// Create inserts a new credit event.
func (r *EventRepository) Create(e *CreditEvent) error {
	return r.db.Create(e).Error
}

// ListByUser returns the most recent credit events for a user, ordered by id desc.
func (r *EventRepository) ListByUser(userID uint, limit int) ([]CreditEvent, error) {
	var out []CreditEvent
	return out, r.db.Where("user_id = ?", userID).Order("id DESC").Limit(clampLimit(limit)).Find(&out).Error
}

// SumDeltaByUser returns the total delta sum for a user (0 if no events).
func (r *EventRepository) SumDeltaByUser(userID uint) (int, error) {
	var sum int
	row := r.db.Raw("SELECT COALESCE(SUM(delta),0) FROM credit_events WHERE user_id = ?", userID).Row()
	return sum, row.Scan(&sum)
}
