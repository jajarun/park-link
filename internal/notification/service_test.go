package notification_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/majh/park-link/internal/notification"
	"github.com/majh/park-link/internal/platform/notify"
	"github.com/majh/park-link/internal/testsupport"
)

// fakeForwarder is a Notifier that tracks calls and optionally returns an error.
type fakeForwarder struct {
	called bool
	fail   bool
}

func (f *fakeForwarder) Send(_ context.Context, _ notify.Message) error {
	f.called = true
	if f.fail {
		return errors.New("forward failed")
	}
	return nil
}

func TestSend_WritesToDB(t *testing.T) {
	db := testsupport.NewDB(t)
	repo := notification.NewNotificationRepository(db)
	svc := notification.NewService(repo, nil)

	m := notify.Message{
		UserID:   1,
		Template: "booking_confirmed",
		Data:     map[string]string{"key": "value"},
		Link:     "https://example.com",
	}
	if err := svc.Send(context.Background(), m); err != nil {
		t.Fatalf("Send: %v", err)
	}

	list, err := svc.ListByUser(1, 10)
	if err != nil {
		t.Fatalf("ListByUser: %v", err)
	}
	if len(list) != 1 {
		t.Fatalf("expected 1 notification, got %d", len(list))
	}
	n := list[0]
	if n.Template != "booking_confirmed" {
		t.Errorf("Template = %q, want %q", n.Template, "booking_confirmed")
	}
	if n.Channel != "wechat_template" {
		t.Errorf("Channel = %q, want %q", n.Channel, "wechat_template")
	}
	if n.Status != "sent" {
		t.Errorf("Status = %q, want %q", n.Status, "sent")
	}
	// Verify content is valid JSON containing data and link.
	var content struct {
		Data map[string]string `json:"data"`
		Link string            `json:"link"`
	}
	if err := json.Unmarshal([]byte(n.Content), &content); err != nil {
		t.Fatalf("Content is not valid JSON: %v", err)
	}
	if content.Link != "https://example.com" {
		t.Errorf("Content.Link = %q, want %q", content.Link, "https://example.com")
	}
	if content.Data["key"] != "value" {
		t.Errorf("Content.Data[key] = %q, want %q", content.Data["key"], "value")
	}
}

func TestSend_UserIDZero_DoesNotWrite(t *testing.T) {
	db := testsupport.NewDB(t)
	repo := notification.NewNotificationRepository(db)
	svc := notification.NewService(repo, nil)

	m := notify.Message{UserID: 0, Template: "test", Data: nil, Link: ""}
	if err := svc.Send(context.Background(), m); err != nil {
		t.Fatalf("Send: %v", err)
	}

	list, err := svc.ListByUser(0, 10)
	if err != nil {
		t.Fatalf("ListByUser: %v", err)
	}
	if len(list) != 0 {
		t.Errorf("expected 0 notifications, got %d", len(list))
	}
}

func TestSend_ForwardSuccess_StatusSent(t *testing.T) {
	db := testsupport.NewDB(t)
	repo := notification.NewNotificationRepository(db)
	fwd := &fakeForwarder{fail: false}
	svc := notification.NewService(repo, fwd)

	m := notify.Message{UserID: 2, Template: "test_fwd", Data: nil, Link: ""}
	if err := svc.Send(context.Background(), m); err != nil {
		t.Fatalf("Send: %v", err)
	}

	list, err := svc.ListByUser(2, 10)
	if err != nil {
		t.Fatalf("ListByUser: %v", err)
	}
	if len(list) != 1 {
		t.Fatalf("expected 1 notification, got %d", len(list))
	}
	if list[0].Status != "sent" {
		t.Errorf("Status = %q, want sent", list[0].Status)
	}
	if !fwd.called {
		t.Error("expected forward to be called")
	}
}

func TestSend_ForwardError_StatusFailed(t *testing.T) {
	db := testsupport.NewDB(t)
	repo := notification.NewNotificationRepository(db)
	fwd := &fakeForwarder{fail: true}
	svc := notification.NewService(repo, fwd)

	m := notify.Message{UserID: 3, Template: "test_fail", Data: nil, Link: ""}
	if err := svc.Send(context.Background(), m); err != nil {
		t.Fatalf("Send: %v", err)
	}

	list, err := svc.ListByUser(3, 10)
	if err != nil {
		t.Fatalf("ListByUser: %v", err)
	}
	if len(list) != 1 {
		t.Fatalf("expected 1 notification, got %d", len(list))
	}
	if list[0].Status != "failed" {
		t.Errorf("Status = %q, want failed", list[0].Status)
	}
}

func TestListByUser_ReturnsDescOrder(t *testing.T) {
	db := testsupport.NewDB(t)
	repo := notification.NewNotificationRepository(db)
	svc := notification.NewService(repo, nil)

	m := notify.Message{UserID: 10, Template: "first", Data: nil, Link: ""}
	if err := svc.Send(context.Background(), m); err != nil {
		t.Fatalf("Send first: %v", err)
	}
	m.Template = "second"
	if err := svc.Send(context.Background(), m); err != nil {
		t.Fatalf("Send second: %v", err)
	}
	m.Template = "third"
	if err := svc.Send(context.Background(), m); err != nil {
		t.Fatalf("Send third: %v", err)
	}

	list, err := svc.ListByUser(10, 10)
	if err != nil {
		t.Fatalf("ListByUser: %v", err)
	}
	if len(list) != 3 {
		t.Fatalf("expected 3 notifications, got %d", len(list))
	}
	// Should be in descending order (most recent first).
	if list[0].Template != "third" {
		t.Errorf("first result Template = %q, want third", list[0].Template)
	}
	if list[1].Template != "second" {
		t.Errorf("second result Template = %q, want second", list[1].Template)
	}
	if list[2].Template != "first" {
		t.Errorf("third result Template = %q, want first", list[2].Template)
	}
}
