package user_test

import (
	"context"
	"testing"
	"time"

	"github.com/majh/park-link/internal/audit"
	pjwt "github.com/majh/park-link/internal/platform/jwt"
	"github.com/majh/park-link/internal/platform/wechat"
	"github.com/majh/park-link/internal/testsupport"
	"github.com/majh/park-link/internal/user"
)

func newService(t *testing.T) *user.Service {
	t.Helper()
	db := testsupport.NewDB(t)
	return user.NewService(
		user.NewUserRepository(db),
		user.NewVehicleRepository(db),
		wechat.NewStubClient(),
		pjwt.NewManager("test-secret", time.Hour),
		100, // base credit score
		audit.NewNoopLogger(),
	)
}

func TestWechatLogin_CreatesThenReuses(t *testing.T) {
	svc := newService(t)
	u1, tok1, err := svc.WechatLogin(context.Background(), "alice")
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	if tok1 == "" || u1.ID == 0 || u1.WechatOpenID != "stub-openid-alice" {
		t.Fatalf("unexpected: %+v tok=%q", u1, tok1)
	}
	if u1.CreditScore != 100 {
		t.Fatalf("credit = %d, want 100", u1.CreditScore)
	}
	u2, _, err := svc.WechatLogin(context.Background(), "alice")
	if err != nil {
		t.Fatalf("login again: %v", err)
	}
	if u2.ID != u1.ID {
		t.Fatalf("expected same user, got %d vs %d", u2.ID, u1.ID)
	}
}

func TestWechatLogin_RejectsFrozen(t *testing.T) {
	svc := newService(t)
	u, _, _ := svc.WechatLogin(context.Background(), "bob")
	if err := svc.SetStatus(u.ID, user.StatusFrozen, 0); err != nil {
		t.Fatalf("freeze: %v", err)
	}
	if _, _, err := svc.WechatLogin(context.Background(), "bob"); err == nil {
		t.Fatal("expected login to fail for frozen user")
	}
}

func TestWechatLogin_RejectsEmptyCode(t *testing.T) {
	svc := newService(t)
	if _, _, err := svc.WechatLogin(context.Background(), ""); err == nil {
		t.Fatal("expected error for empty code")
	}
}

func TestVehicleLifecycle(t *testing.T) {
	svc := newService(t)
	u, _, _ := svc.WechatLogin(context.Background(), "carl")
	v, err := svc.AddVehicle(u.ID, "京A88888", "")
	if err != nil {
		t.Fatalf("add vehicle: %v", err)
	}
	if _, err := svc.AddVehicle(u.ID, "京A88888", ""); err == nil {
		t.Fatal("expected duplicate plate to fail")
	}
	if _, err := svc.AddVehicle(u.ID, "", ""); err == nil {
		t.Fatal("expected empty plate to fail")
	}
	list, _ := svc.ListVehicles(u.ID)
	if len(list) != 1 {
		t.Fatalf("expected 1 vehicle, got %d", len(list))
	}
	if err := svc.DeleteVehicle(v.ID, u.ID+999); err == nil {
		t.Fatal("expected delete to fail for non-owner")
	}
	if err := svc.DeleteVehicle(v.ID, u.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
}

func TestRoleAndStatusAdmin(t *testing.T) {
	svc := newService(t)
	u, _, _ := svc.WechatLogin(context.Background(), "dora")
	if err := svc.GrantRole(u.ID, user.RoleOwner, 0); err != nil {
		t.Fatalf("grant: %v", err)
	}
	if err := svc.GrantRole(u.ID, "superuser", 0); err == nil {
		t.Fatal("expected invalid role to be rejected")
	}
	if err := svc.GrantRole(u.ID+999, user.RoleOwner, 0); err == nil {
		t.Fatal("expected grant on missing user to fail")
	}
	got, _ := svc.GetByID(u.ID)
	if !got.HasRole(user.RoleOwner) {
		t.Fatal("expected owner role")
	}
	if err := svc.RevokeRole(u.ID, user.RoleOwner, 0); err != nil {
		t.Fatalf("revoke: %v", err)
	}
	if err := svc.SetStatus(u.ID, "weird", 0); err == nil {
		t.Fatal("expected invalid status to be rejected")
	}
}
