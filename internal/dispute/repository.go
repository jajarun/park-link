package dispute

import (
	"errors"

	"gorm.io/gorm"

	"github.com/majh/park-link/internal/booking"
	"github.com/majh/park-link/internal/spot"
)

func clampLimit(limit int) int {
	if limit <= 0 || limit > 200 {
		return 100
	}
	return limit
}

// DisputeRepository provides persistence for Dispute records.
type DisputeRepository struct{ db *gorm.DB }

// NewDisputeRepository returns a new DisputeRepository.
func NewDisputeRepository(db *gorm.DB) *DisputeRepository { return &DisputeRepository{db: db} }

// Create inserts a new Dispute.
func (r *DisputeRepository) Create(d *Dispute) error {
	return r.db.Create(d).Error
}

// FindByID returns the dispute with the given ID, or nil if not found.
func (r *DisputeRepository) FindByID(id uint) (*Dispute, error) {
	var d Dispute
	err := r.db.First(&d, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &d, nil
}

// Update saves all fields of the given dispute.
func (r *DisputeRepository) Update(d *Dispute) error {
	return r.db.Save(d).Error
}

// ListByInitiator returns disputes where initiator_user_id = userID.
// status="" means no status filter. Results ordered by id desc.
func (r *DisputeRepository) ListByInitiator(userID uint, status string, limit int) ([]Dispute, error) {
	var out []Dispute
	q := r.db.Where("initiator_user_id = ?", userID).Order("id DESC").Limit(clampLimit(limit))
	if status != "" {
		q = q.Where("status = ?", status)
	}
	return out, q.Find(&out).Error
}

// ListByOwner returns disputes for bookings belonging to spots owned by ownerUserID.
// It uses nested subqueries: disputes WHERE booking_id IN (SELECT id FROM bookings WHERE spot_id IN (SELECT id FROM parking_spots WHERE owner_user_id = ?)).
func (r *DisputeRepository) ListByOwner(ownerUserID uint, status string, limit int) ([]Dispute, error) {
	var out []Dispute
	q := r.db.Where(
		"booking_id IN (?)",
		r.db.Model(&booking.Booking{}).Select("id").
			Where("spot_id IN (?)", r.db.Model(&spot.ParkingSpot{}).Select("id").Where("owner_user_id = ?", ownerUserID)),
	).Order("id DESC").Limit(clampLimit(limit))
	if status != "" {
		q = q.Where("status = ?", status)
	}
	return out, q.Find(&out).Error
}

// Search returns disputes optionally filtered by status, ordered by id desc.
func (r *DisputeRepository) Search(status string, limit int) ([]Dispute, error) {
	var out []Dispute
	q := r.db.Order("id DESC").Limit(clampLimit(limit))
	if status != "" {
		q = q.Where("status = ?", status)
	}
	return out, q.Find(&out).Error
}
