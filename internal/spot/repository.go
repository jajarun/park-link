package spot

import (
	"errors"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func clampLimit(limit int) int {
	if limit <= 0 || limit > 200 {
		return 100
	}
	return limit
}

// --- SpotRepository ---

type SpotRepository struct{ db *gorm.DB }

func NewSpotRepository(db *gorm.DB) *SpotRepository { return &SpotRepository{db: db} }

func (r *SpotRepository) Create(s *ParkingSpot) error { return r.db.Create(s).Error }
func (r *SpotRepository) Update(s *ParkingSpot) error { return r.db.Save(s).Error }
func (r *SpotRepository) Delete(id uint) error        { return r.db.Delete(&ParkingSpot{}, id).Error }

func (r *SpotRepository) FindByID(id uint) (*ParkingSpot, error) {
	var s ParkingSpot
	err := r.db.First(&s, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &s, nil
}

func (r *SpotRepository) FindByCode(code string) (*ParkingSpot, error) {
	var s ParkingSpot
	err := r.db.Where("code = ?", code).First(&s).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &s, nil
}

func (r *SpotRepository) ListOwnedBy(userID uint) ([]ParkingSpot, error) {
	var out []ParkingSpot
	return out, r.db.Where("owner_user_id = ?", userID).Order("id ASC").Find(&out).Error
}

func (r *SpotRepository) ListConfirmedActive() ([]ParkingSpot, error) {
	var out []ParkingSpot
	return out, r.db.Where("ownership_status = ? AND status = ?", OwnershipConfirmed, SpotActive).Order("id ASC").Find(&out).Error
}

func (r *SpotRepository) Search(code, area, ownershipStatus string, limit int) ([]ParkingSpot, error) {
	var out []ParkingSpot
	tx := r.db.Order("id DESC").Limit(clampLimit(limit))
	if code != "" {
		tx = tx.Where("code LIKE ?", "%"+code+"%")
	}
	if area != "" {
		tx = tx.Where("area LIKE ?", "%"+area+"%")
	}
	if ownershipStatus != "" {
		tx = tx.Where("ownership_status = ?", ownershipStatus)
	}
	return out, tx.Find(&out).Error
}

func (r *SpotRepository) UpsertByCode(s *ParkingSpot) error {
	return r.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "code"}},
		DoUpdates: clause.AssignmentColumns([]string{"area", "ref_owner_name"}),
	}).Create(s).Error
}

// --- ClaimRepository ---

type ClaimRepository struct{ db *gorm.DB }

func NewClaimRepository(db *gorm.DB) *ClaimRepository { return &ClaimRepository{db: db} }

func (r *ClaimRepository) Create(c *SpotOwnershipClaim) error { return r.db.Create(c).Error }
func (r *ClaimRepository) Update(c *SpotOwnershipClaim) error { return r.db.Save(c).Error }

func (r *ClaimRepository) FindByID(id uint) (*SpotOwnershipClaim, error) {
	var c SpotOwnershipClaim
	err := r.db.First(&c, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}

func (r *ClaimRepository) ListByUser(userID uint) ([]SpotOwnershipClaim, error) {
	var out []SpotOwnershipClaim
	return out, r.db.Where("user_id = ?", userID).Order("id DESC").Find(&out).Error
}

func (r *ClaimRepository) ListByStatus(status string, limit int) ([]SpotOwnershipClaim, error) {
	var out []SpotOwnershipClaim
	tx := r.db.Order("id DESC").Limit(clampLimit(limit))
	if status != "" {
		tx = tx.Where("status = ?", status)
	}
	return out, tx.Find(&out).Error
}

func (r *ClaimRepository) ListPendingForSpot(spotID uint) ([]SpotOwnershipClaim, error) {
	var out []SpotOwnershipClaim
	return out, r.db.Where("spot_id = ? AND status = ?", spotID, ClaimPending).Find(&out).Error
}

func (r *ClaimRepository) HasPendingForSpotByUser(spotID, userID uint) (bool, error) {
	var n int64
	err := r.db.Model(&SpotOwnershipClaim{}).
		Where("spot_id = ? AND user_id = ? AND status = ?", spotID, userID, ClaimPending).Count(&n).Error
	return n > 0, err
}

// --- RuleRepository ---

type RuleRepository struct{ db *gorm.DB }

func NewRuleRepository(db *gorm.DB) *RuleRepository { return &RuleRepository{db: db} }

func (r *RuleRepository) Create(rule *AvailabilityRule) error { return r.db.Create(rule).Error }
func (r *RuleRepository) Delete(id uint) error                { return r.db.Delete(&AvailabilityRule{}, id).Error }
func (r *RuleRepository) DeleteBySpot(spotID uint) error {
	return r.db.Where("spot_id = ?", spotID).Delete(&AvailabilityRule{}).Error
}

func (r *RuleRepository) FindByID(id uint) (*AvailabilityRule, error) {
	var rule AvailabilityRule
	err := r.db.First(&rule, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &rule, nil
}

func (r *RuleRepository) ListBySpot(spotID uint) ([]AvailabilityRule, error) {
	var out []AvailabilityRule
	return out, r.db.Where("spot_id = ?", spotID).Order("id DESC").Find(&out).Error
}

func (r *RuleRepository) ListActiveBySpot(spotID uint) ([]AvailabilityRule, error) {
	var out []AvailabilityRule
	return out, r.db.Where("spot_id = ? AND status = ?", spotID, SpotActive).Order("id ASC").Find(&out).Error
}
