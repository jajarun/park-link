package billing

import "time"

// BillingRecord holds a single settled payment record for a completed booking.
type BillingRecord struct {
	ID                    uint      `gorm:"primaryKey"`
	BookingID             uint      `gorm:"column:booking_id"`
	RenterUserID          uint      `gorm:"column:renter_user_id"`
	OwnerUserID           uint      `gorm:"column:owner_user_id"`
	RenterPayableCents    int64     `gorm:"column:renter_payable_cents"`
	OwnerReceivableCents  int64     `gorm:"column:owner_receivable_cents"`
	PlatformRetainedCents int64     `gorm:"column:platform_retained_cents"`
	AmountCents           int64     `gorm:"column:amount_cents"`
	Period                string    `gorm:"column:period"` // YYYY-MM
	CreatedAt             time.Time `gorm:"column:created_at"`
}

func (BillingRecord) TableName() string { return "billing_records" }
