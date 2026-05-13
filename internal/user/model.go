package user

import "time"

const (
	StatusActive = "active"
	StatusFrozen = "frozen"

	RoleOwner = "owner"
	RoleAdmin = "admin"
)

type User struct {
	ID            uint      `gorm:"primaryKey"`
	WechatOpenID  string    `gorm:"column:wechat_openid"`
	WechatUnionID string    `gorm:"column:wechat_unionid"`
	Nickname      string
	AvatarURL     string    `gorm:"column:avatar_url"`
	Status        string
	CreditScore   int       `gorm:"column:credit_score"`
	CreatedAt     time.Time
	UpdatedAt     time.Time
	Roles         []UserRole `gorm:"foreignKey:UserID"`
}

func (User) TableName() string { return "users" }

type UserRole struct {
	ID        uint `gorm:"primaryKey"`
	UserID    uint `gorm:"column:user_id"`
	Role      string
	CreatedAt time.Time
}

func (UserRole) TableName() string { return "user_roles" }

type Vehicle struct {
	ID        uint   `gorm:"primaryKey"`
	UserID    uint   `gorm:"column:user_id"`
	PlateNo   string `gorm:"column:plate_no"`
	Note      string
	CreatedAt time.Time
}

func (Vehicle) TableName() string { return "vehicles" }

// GetID returns the user's primary key (implements middleware.AuthUser).
func (u *User) GetID() uint { return u.ID }

// GetStatus returns the user's status string (implements middleware.AuthUser).
func (u *User) GetStatus() string { return u.Status }

// RoleNames returns the user's role strings.
func (u *User) RoleNames() []string {
	out := make([]string, 0, len(u.Roles))
	for _, r := range u.Roles {
		out = append(out, r.Role)
	}
	return out
}

// HasRole reports whether the user has the given role.
func (u *User) HasRole(role string) bool {
	for _, r := range u.Roles {
		if r.Role == role {
			return true
		}
	}
	return false
}
