package user

import (
	"errors"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type UserRepository struct{ db *gorm.DB }

func NewUserRepository(db *gorm.DB) *UserRepository { return &UserRepository{db: db} }

func (r *UserRepository) Create(u *User) error { return r.db.Create(u).Error }

// FindByID returns the user with roles preloaded, or nil if not found.
func (r *UserRepository) FindByID(id uint) (*User, error) {
	var u User
	err := r.db.Preload("Roles").First(&u, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

// FindByOpenID returns the user with roles preloaded, or nil if not found.
func (r *UserRepository) FindByOpenID(openID string) (*User, error) {
	var u User
	err := r.db.Preload("Roles").Where("wechat_openid = ?", openID).First(&u).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

// UpdateProfile updates the mutable profile fields.
func (r *UserRepository) UpdateProfile(id uint, nickname, avatarURL string) error {
	return r.db.Model(&User{}).Where("id = ?", id).
		Updates(map[string]any{"nickname": nickname, "avatar_url": avatarURL}).Error
}

func (r *UserRepository) SetStatus(id uint, status string) error {
	return r.db.Model(&User{}).Where("id = ?", id).Update("status", status).Error
}

// AddRole grants a role; it is idempotent thanks to the unique key.
func (r *UserRepository) AddRole(userID uint, role string) error {
	return r.db.Clauses(clause.OnConflict{DoNothing: true}).
		Create(&UserRole{UserID: userID, Role: role}).Error
}

func (r *UserRepository) RemoveRole(userID uint, role string) error {
	return r.db.Where("user_id = ? AND role = ?", userID, role).Delete(&UserRole{}).Error
}

// Search returns up to `limit` users whose nickname contains `q` (q="" => all).
func (r *UserRepository) Search(q string, limit int) ([]User, error) {
	var out []User
	tx := r.db.Preload("Roles").Order("id DESC").Limit(limit)
	if q != "" {
		tx = tx.Where("nickname LIKE ?", "%"+q+"%")
	}
	return out, tx.Find(&out).Error
}

type VehicleRepository struct{ db *gorm.DB }

func NewVehicleRepository(db *gorm.DB) *VehicleRepository { return &VehicleRepository{db: db} }

func (r *VehicleRepository) Create(v *Vehicle) error { return r.db.Create(v).Error }

func (r *VehicleRepository) ListByUser(userID uint) ([]Vehicle, error) {
	var out []Vehicle
	return out, r.db.Where("user_id = ?", userID).Order("id DESC").Find(&out).Error
}

// GetOwned returns the vehicle if it belongs to userID, else nil.
func (r *VehicleRepository) GetOwned(id, userID uint) (*Vehicle, error) {
	var v Vehicle
	err := r.db.Where("id = ? AND user_id = ?", id, userID).First(&v).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &v, nil
}

func (r *VehicleRepository) Delete(id, userID uint) error {
	return r.db.Where("id = ? AND user_id = ?", id, userID).Delete(&Vehicle{}).Error
}
