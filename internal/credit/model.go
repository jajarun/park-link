package credit

import "time"

// Event type constants.
const (
	EventRenterOverdue = "renter_overdue"
	EventRenterNoShow  = "renter_no_show"
	EventOwnerDefault  = "owner_default"
	EventManualAdjust  = "manual_adjust"
	EventRecovery      = "recovery"
)

// CreditEvent records a single credit score change for a user.
type CreditEvent struct {
	ID          uint      `gorm:"primaryKey"`
	UserID      uint      `gorm:"column:user_id"`
	Type        string    `gorm:"column:type"`
	Delta       int       `gorm:"column:delta"`
	BookingID   uint      `gorm:"column:booking_id"`
	ActorUserID uint      `gorm:"column:actor_user_id"`
	Note        string    `gorm:"column:note"`
	CreatedAt   time.Time `gorm:"column:created_at"`
}

func (CreditEvent) TableName() string { return "credit_events" }
