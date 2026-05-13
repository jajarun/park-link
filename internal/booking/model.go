package booking

import "time"

// Booking.Source
const (
	SourceRenter      = "renter"
	SourceVisitorLink = "visitor_link"
)

// Booking.Status
const (
	StatusPendingApproval = "pending_approval"
	StatusConfirmed       = "confirmed"
	StatusInProgress      = "in_progress"
	StatusCompleted       = "completed"
	StatusCancelled       = "cancelled"
	StatusRejected        = "rejected"
	StatusOverdue         = "overdue"
)

// AccessPass.Status
const (
	PassValid   = "valid"
	PassUsed    = "used"
	PassExpired = "expired"
	PassRevoked = "revoked"
)

// VisitorLink.Status
const (
	LinkActive   = "active"
	LinkDisabled = "disabled"
)

type Booking struct {
	ID               uint   `gorm:"primaryKey"`
	SpotID           uint   `gorm:"column:spot_id"`
	RenterUserID     uint   `gorm:"column:renter_user_id"`
	VehicleID        uint   `gorm:"column:vehicle_id"`
	VisitorName      string `gorm:"column:visitor_name"`
	VisitorPhone     string `gorm:"column:visitor_phone"`
	VisitorPlate     string `gorm:"column:visitor_plate"`
	Source           string
	StartAt          time.Time `gorm:"column:start_at"`
	EndAt            time.Time `gorm:"column:end_at"`
	Status           string
	RuleID           uint `gorm:"column:rule_id"`
	Unit             string
	UnitPriceCents   int64      `gorm:"column:unit_price_cents"`
	DurationMinutes  int        `gorm:"column:duration_minutes"`
	AmountCents      int64      `gorm:"column:amount_cents"`
	OverdueRateCents int64      `gorm:"column:overdue_rate_cents"`
	DealMode         string     `gorm:"column:deal_mode"`
	EnteredAt        *time.Time `gorm:"column:entered_at"`
	ExitedAt         *time.Time `gorm:"column:exited_at"`
	ReminderSent     bool       `gorm:"column:reminder_sent"`
	CancelNote       string     `gorm:"column:cancel_note"`
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

func (Booking) TableName() string { return "bookings" }

type AccessPass struct {
	ID        uint      `gorm:"primaryKey"`
	BookingID uint      `gorm:"column:booking_id"`
	SpotCode  string    `gorm:"column:spot_code"`
	PlateNo   string    `gorm:"column:plate_no"`
	ValidFrom time.Time `gorm:"column:valid_from"`
	ValidTo   time.Time `gorm:"column:valid_to"`
	PassCode  string    `gorm:"column:pass_code"`
	Status    string
	CreatedAt time.Time
}

func (AccessPass) TableName() string { return "access_passes" }

type VisitorLink struct {
	ID            uint `gorm:"primaryKey"`
	Token         string
	SpotID        uint      `gorm:"column:spot_id"`
	CreatorUserID uint      `gorm:"column:creator_user_id"`
	MaxUses       int       `gorm:"column:max_uses"`
	UsedCount     int       `gorm:"column:used_count"`
	ExpiresAt     time.Time `gorm:"column:expires_at"`
	Status        string
	CreatedAt     time.Time
}

func (VisitorLink) TableName() string { return "visitor_links" }
