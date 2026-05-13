package notify

import (
	"context"
	"log/slog"
)

// Message is a notification to be delivered to a registered user (by user ID).
// Template identifies the 微信公众号 template message; Data fills its fields;
// Link is the page the message points to.
type Message struct {
	UserID   uint
	Template string
	Data     map[string]string
	Link     string
}

// Notifier delivers notifications to users.
type Notifier interface {
	Send(ctx context.Context, m Message) error
}

// LogNotifier just logs the message; used in dev/test.
type LogNotifier struct{ Logger *slog.Logger }

func NewLogNotifier(l *slog.Logger) *LogNotifier { return &LogNotifier{Logger: l} }

func (n *LogNotifier) Send(_ context.Context, m Message) error {
	n.Logger.Info("notify", "user_id", m.UserID, "template", m.Template, "data", m.Data, "link", m.Link)
	return nil
}
