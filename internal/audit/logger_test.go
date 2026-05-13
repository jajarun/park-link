package audit_test

import (
	"context"
	"testing"

	"github.com/majh/park-link/internal/audit"
	"github.com/majh/park-link/internal/testsupport"
)

func TestDBLogger_Log_ThenSearch(t *testing.T) {
	db := testsupport.NewDB(t)
	logger := audit.NewDBLogger(db)
	repo := audit.NewAuditRepository(db)

	ctx := context.Background()
	if err := logger.Log(ctx, 1, "user.grant_role", "user", 42, "admin"); err != nil {
		t.Fatalf("Log: %v", err)
	}

	logs, err := repo.Search("user.grant_role", "user", 0, 0, 10)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(logs) != 1 {
		t.Fatalf("expected 1 log, got %d", len(logs))
	}
	l := logs[0]
	if l.ActorUserID != 1 {
		t.Errorf("ActorUserID: got %d, want 1", l.ActorUserID)
	}
	if l.Action != "user.grant_role" {
		t.Errorf("Action: got %q, want %q", l.Action, "user.grant_role")
	}
	if l.TargetType != "user" {
		t.Errorf("TargetType: got %q, want %q", l.TargetType, "user")
	}
	if l.TargetID != 42 {
		t.Errorf("TargetID: got %d, want 42", l.TargetID)
	}
	if l.Detail != "admin" {
		t.Errorf("Detail: got %q, want %q", l.Detail, "admin")
	}
}

func TestNoopLogger_Log_NoError(t *testing.T) {
	logger := audit.NewNoopLogger()
	if err := logger.Log(context.Background(), 1, "some.action", "type", 1, "detail"); err != nil {
		t.Fatalf("NoopLogger.Log: %v", err)
	}
}

func TestSearch_FiltersByAction(t *testing.T) {
	db := testsupport.NewDB(t)
	logger := audit.NewDBLogger(db)
	repo := audit.NewAuditRepository(db)
	ctx := context.Background()

	// Write two different actions
	_ = logger.Log(ctx, 1, "spot.approve_claim", "claim", 10, "")
	_ = logger.Log(ctx, 2, "spot.reject_claim", "claim", 11, "reason")
	_ = logger.Log(ctx, 1, "spot.approve_claim", "claim", 12, "")

	// Filter by action only
	logs, err := repo.Search("spot.approve_claim", "", 0, 0, 10)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(logs) != 2 {
		t.Errorf("expected 2 logs, got %d", len(logs))
	}
	for _, l := range logs {
		if l.Action != "spot.approve_claim" {
			t.Errorf("unexpected action: %q", l.Action)
		}
	}
}

func TestSearch_FiltersByTargetType(t *testing.T) {
	db := testsupport.NewDB(t)
	logger := audit.NewDBLogger(db)
	repo := audit.NewAuditRepository(db)
	ctx := context.Background()

	_ = logger.Log(ctx, 1, "spot.approve_claim", "claim", 10, "")
	_ = logger.Log(ctx, 1, "user.grant_role", "user", 20, "")

	// Filter by targetType only
	logs, err := repo.Search("", "claim", 0, 0, 10)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	if len(logs) != 1 {
		t.Errorf("expected 1 log, got %d", len(logs))
	}
	if logs[0].TargetType != "claim" {
		t.Errorf("unexpected target_type: %q", logs[0].TargetType)
	}
}
