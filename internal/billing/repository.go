package billing

import (
	"errors"

	"gorm.io/gorm"
)

func clampLimit(limit int) int {
	if limit <= 0 || limit > 200 {
		return 100
	}
	return limit
}

// BillingRepository provides persistence operations for BillingRecord.
type BillingRepository struct{ db *gorm.DB }

// NewBillingRepository constructs a BillingRepository backed by the given DB.
func NewBillingRepository(db *gorm.DB) *BillingRepository { return &BillingRepository{db: db} }

// Create inserts a new BillingRecord.
func (r *BillingRepository) Create(rec *BillingRecord) error {
	return r.db.Create(rec).Error
}

// FindByBookingID returns the record for the given booking, or nil if not found.
func (r *BillingRepository) FindByBookingID(bookingID uint) (*BillingRecord, error) {
	var rec BillingRecord
	err := r.db.Where("booking_id = ?", bookingID).First(&rec).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &rec, nil
}

// ListByOwner returns billing records for the given owner, optionally filtered
// by period (YYYY-MM). An empty period matches all.
func (r *BillingRepository) ListByOwner(ownerUserID uint, period string, limit int) ([]BillingRecord, error) {
	var out []BillingRecord
	q := r.db.Where("owner_user_id = ?", ownerUserID).Order("id DESC").Limit(clampLimit(limit))
	if period != "" {
		q = q.Where("period = ?", period)
	}
	return out, q.Find(&out).Error
}

// ListByRenter returns billing records for the given renter, optionally filtered
// by period (YYYY-MM). An empty period matches all.
func (r *BillingRepository) ListByRenter(renterUserID uint, period string, limit int) ([]BillingRecord, error) {
	var out []BillingRecord
	q := r.db.Where("renter_user_id = ?", renterUserID).Order("id DESC").Limit(clampLimit(limit))
	if period != "" {
		q = q.Where("period = ?", period)
	}
	return out, q.Find(&out).Error
}

// ListByPeriod returns all billing records for the given period (required).
// No upper cap is applied; limit <= 0 means unbounded (suitable for admin/export).
func (r *BillingRepository) ListByPeriod(period string, limit int) ([]BillingRecord, error) {
	var out []BillingRecord
	tx := r.db.Order("id DESC")
	if limit > 0 {
		tx = tx.Limit(limit)
	}
	if period != "" {
		tx = tx.Where("period = ?", period)
	}
	return out, tx.Find(&out).Error
}

// MonthlySummary aggregates counts and totals for the given period.
func (r *BillingRepository) MonthlySummary(period string) (totalRecords int64, totalRenterPayable, totalOwnerReceivable int64, err error) {
	row := r.db.Raw(
		"SELECT COUNT(*), COALESCE(SUM(renter_payable_cents),0), COALESCE(SUM(owner_receivable_cents),0) FROM billing_records WHERE period = ?",
		period,
	).Row()
	err = row.Scan(&totalRecords, &totalRenterPayable, &totalOwnerReceivable)
	return
}
