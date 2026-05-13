package spot

import "time"

// Spot ownership_status
const (
	OwnershipUnclaimed = "unclaimed"
	OwnershipPending   = "pending"
	OwnershipConfirmed = "confirmed"
	OwnershipFrozen    = "frozen"
)

// Spot status
const (
	SpotActive   = "active"
	SpotDisabled = "disabled"
)

// Claim status
const (
	ClaimPending  = "pending"
	ClaimApproved = "approved"
	ClaimRejected = "rejected"
)

// AvailabilityRule kind / deal_mode / unit
const (
	RuleWeekly = "weekly"
	RuleOneOff = "one_off"

	DealAuto     = "auto"
	DealApproval = "approval"

	UnitHour  = "hour"
	UnitDay   = "day"
	UnitMonth = "month"
)

type ParkingSpot struct {
	ID              uint   `gorm:"primaryKey"`
	Code            string
	Area            string
	RefOwnerName    string `gorm:"column:ref_owner_name"`
	OwnerUserID     uint   `gorm:"column:owner_user_id"` // 0 = unbound
	OwnershipStatus string `gorm:"column:ownership_status"`
	Status          string
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

func (ParkingSpot) TableName() string { return "parking_spots" }

type SpotOwnershipClaim struct {
	ID             uint   `gorm:"primaryKey"`
	SpotID         uint   `gorm:"column:spot_id"`
	UserID         uint   `gorm:"column:user_id"`
	Proof          string
	Status         string
	ReviewerUserID uint       `gorm:"column:reviewer_user_id"`
	ReviewNote     string     `gorm:"column:review_note"`
	ReviewedAt     *time.Time `gorm:"column:reviewed_at"`
	CreatedAt      time.Time
}

func (SpotOwnershipClaim) TableName() string { return "spot_ownership_claims" }

type AvailabilityRule struct {
	ID            uint   `gorm:"primaryKey"`
	SpotID        uint   `gorm:"column:spot_id"`
	Kind          string
	Weekday       int
	StartMinute   int        `gorm:"column:start_minute"`
	EndMinute     int        `gorm:"column:end_minute"`
	StartAt       *time.Time `gorm:"column:start_at"`
	EndAt         *time.Time `gorm:"column:end_at"`
	DealMode      string     `gorm:"column:deal_mode"`
	Unit          string
	PriceCents    int64      `gorm:"column:price_cents"`
	EffectiveFrom *time.Time `gorm:"column:effective_from"`
	EffectiveTo   *time.Time `gorm:"column:effective_to"`
	Status        string
	CreatedAt     time.Time
}

func (AvailabilityRule) TableName() string { return "availability_rules" }

func ValidDealMode(m string) bool { return m == DealAuto || m == DealApproval }
func ValidUnit(u string) bool     { return u == UnitHour || u == UnitDay || u == UnitMonth }
