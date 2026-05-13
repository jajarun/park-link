package dispute

import "time"

// Status constants for Dispute.
const (
	StatusOpen       = "open"
	StatusProcessing = "processing"
	StatusResolved   = "resolved"
)

// Dispute represents a dispute raised by a booking party.
type Dispute struct {
	ID               uint       `gorm:"primaryKey"`
	InitiatorUserID  uint       `gorm:"column:initiator_user_id"`
	BookingID        uint       `gorm:"column:booking_id"`
	Description      string     `gorm:"column:description"`
	Status           string     `gorm:"column:status"`
	HandlerUserID    uint       `gorm:"column:handler_user_id"`
	Resolution       string     `gorm:"column:resolution"`
	CreatedAt        time.Time  `gorm:"column:created_at"`
	ResolvedAt       *time.Time `gorm:"column:resolved_at"`
}

func (Dispute) TableName() string { return "disputes" }
