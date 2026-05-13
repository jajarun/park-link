package notification

import "time"

// Notification represents a persisted notification delivered to a user.
type Notification struct {
	ID          uint      `gorm:"primaryKey"`
	UserID      uint      `gorm:"column:user_id"`
	Channel     string    `gorm:"column:channel"`
	Template    string    `gorm:"column:template"`
	Content     string    `gorm:"column:content"`
	Status      string    `gorm:"column:status"`
	RelatedType string    `gorm:"column:related_type"`
	RelatedID   uint      `gorm:"column:related_id"`
	CreatedAt   time.Time `gorm:"column:created_at"`
}

func (Notification) TableName() string { return "notifications" }
