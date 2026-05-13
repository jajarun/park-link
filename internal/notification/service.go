package notification

import (
	"context"
	"encoding/json"

	"github.com/majh/park-link/internal/platform/notify"
)

// Service implements notify.Notifier and persists notifications to the database.
type Service struct {
	repo    *NotificationRepository
	forward notify.Notifier // optional; if non-nil, forward Send calls (e.g. real WeChat client)
}

// NewService creates a new notification Service.
// forward may be nil; when set, Send calls forward.Send and uses its result to
// determine the persisted status.
func NewService(repo *NotificationRepository, forward notify.Notifier) *Service {
	return &Service{repo: repo, forward: forward}
}

// Send implements notify.Notifier. It persists the notification to the database.
// If m.UserID == 0, the notification is silently discarded.
func (s *Service) Send(ctx context.Context, m notify.Message) error {
	if m.UserID == 0 {
		return nil
	}

	// Serialize the message payload as JSON content.
	payload := struct {
		Data map[string]string `json:"data"`
		Link string            `json:"link"`
	}{m.Data, m.Link}
	contentBytes, _ := json.Marshal(payload)

	// Optionally forward; the outcome determines persisted status.
	status := "sent"
	if s.forward != nil {
		if err := s.forward.Send(ctx, m); err != nil {
			status = "failed"
		}
	}

	n := &Notification{
		UserID:      m.UserID,
		Channel:     "wechat_template",
		Template:    m.Template,
		Content:     string(contentBytes),
		Status:      status,
		RelatedType: "",
		RelatedID:   0,
	}
	return s.repo.Create(n)
}

// ListByUser returns the most recent notifications for a user.
func (s *Service) ListByUser(userID uint, limit int) ([]Notification, error) {
	return s.repo.ListByUser(userID, limit)
}
