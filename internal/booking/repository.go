package booking

import (
	"errors"
	"time"

	"gorm.io/gorm"

	"github.com/majh/park-link/internal/spot"
)

func clampLimit(limit int) int {
	if limit <= 0 || limit > 200 {
		return 100
	}
	return limit
}

// --- BookingRepository ---

type BookingRepository struct{ db *gorm.DB }

func NewBookingRepository(db *gorm.DB) *BookingRepository { return &BookingRepository{db: db} }

func (r *BookingRepository) Create(b *Booking) error { return r.db.Create(b).Error }
func (r *BookingRepository) Update(b *Booking) error { return r.db.Save(b).Error }

func (r *BookingRepository) FindByID(id uint) (*Booking, error) {
	var b Booking
	err := r.db.First(&b, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &b, nil
}

func (r *BookingRepository) ListByRenter(userID uint, status string) ([]Booking, error) {
	var out []Booking
	tx := r.db.Where("renter_user_id = ?", userID).Order("id DESC")
	if status != "" {
		tx = tx.Where("status = ?", status)
	}
	return out, tx.Find(&out).Error
}

func (r *BookingRepository) ListBySpotOwner(ownerUserID uint, status string) ([]Booking, error) {
	var out []Booking
	tx := r.db.Where("spot_id IN (?)", r.db.Model(&spot.ParkingSpot{}).Select("id").Where("owner_user_id = ?", ownerUserID)).Order("id DESC")
	if status != "" {
		tx = tx.Where("status = ?", status)
	}
	return out, tx.Find(&out).Error
}

func (r *BookingRepository) Search(status string, spotID uint, limit int) ([]Booking, error) {
	var out []Booking
	tx := r.db.Order("id DESC").Limit(clampLimit(limit))
	if status != "" {
		tx = tx.Where("status = ?", status)
	}
	if spotID != 0 {
		tx = tx.Where("spot_id = ?", spotID)
	}
	return out, tx.Find(&out).Error
}

func (r *BookingRepository) HasActiveOverlap(spotID uint, start, end time.Time, excludeBookingID uint) (bool, error) {
	q := r.db.Model(&Booking{}).
		Where("spot_id = ? AND status IN ?", spotID, []string{StatusConfirmed, StatusInProgress}).
		Where("start_at < ? AND end_at > ?", end, start)
	if excludeBookingID != 0 {
		q = q.Where("id <> ?", excludeBookingID)
	}
	var n int64
	err := q.Count(&n).Error
	return n > 0, err
}

func (r *BookingRepository) ListOverdueCandidates(now time.Time) ([]Booking, error) {
	var out []Booking
	return out, r.db.Where("status = ? AND end_at < ?", StatusInProgress, now).Find(&out).Error
}

func (r *BookingRepository) ListNoShowCandidates(now time.Time) ([]Booking, error) {
	var out []Booking
	return out, r.db.Where("status IN ? AND end_at < ?", []string{StatusConfirmed, StatusPendingApproval}, now).Find(&out).Error
}

func (r *BookingRepository) ListReminderCandidates(now, until time.Time) ([]Booking, error) {
	var out []Booking
	return out, r.db.Where("status = ? AND reminder_sent = 0 AND end_at > ? AND end_at <= ?", StatusInProgress, now, until).Find(&out).Error
}

// --- PassRepository ---

type PassRepository struct{ db *gorm.DB }

func NewPassRepository(db *gorm.DB) *PassRepository { return &PassRepository{db: db} }

func (r *PassRepository) Create(p *AccessPass) error { return r.db.Create(p).Error }
func (r *PassRepository) Update(p *AccessPass) error { return r.db.Save(p).Error }

func (r *PassRepository) FindByID(id uint) (*AccessPass, error) {
	var p AccessPass
	err := r.db.First(&p, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func (r *PassRepository) FindByCode(code string) (*AccessPass, error) {
	var p AccessPass
	err := r.db.Where("pass_code = ?", code).First(&p).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func (r *PassRepository) FindByBooking(bookingID uint) (*AccessPass, error) {
	var p AccessPass
	err := r.db.Where("booking_id = ?", bookingID).First(&p).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func (r *PassRepository) ListExpireCandidates(now time.Time) ([]AccessPass, error) {
	var out []AccessPass
	return out, r.db.Where("status = ? AND valid_to < ?", PassValid, now).Find(&out).Error
}

// --- VisitorLinkRepository ---

type VisitorLinkRepository struct{ db *gorm.DB }

func NewVisitorLinkRepository(db *gorm.DB) *VisitorLinkRepository {
	return &VisitorLinkRepository{db: db}
}

func (r *VisitorLinkRepository) Create(l *VisitorLink) error { return r.db.Create(l).Error }
func (r *VisitorLinkRepository) Update(l *VisitorLink) error { return r.db.Save(l).Error }

func (r *VisitorLinkRepository) FindByID(id uint) (*VisitorLink, error) {
	var l VisitorLink
	err := r.db.First(&l, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &l, nil
}

func (r *VisitorLinkRepository) FindByToken(token string) (*VisitorLink, error) {
	var l VisitorLink
	err := r.db.Where("token = ?", token).First(&l).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &l, nil
}

func (r *VisitorLinkRepository) ListBySpot(spotID uint) ([]VisitorLink, error) {
	var out []VisitorLink
	return out, r.db.Where("spot_id = ?", spotID).Order("id DESC").Find(&out).Error
}
