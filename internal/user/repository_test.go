package user_test

import (
	"testing"

	"github.com/majh/park-link/internal/testsupport"
	"github.com/majh/park-link/internal/user"
)

func TestUserRepository_CreateFindByOpenID(t *testing.T) {
	db := testsupport.NewDB(t)
	repo := user.NewUserRepository(db)

	u := &user.User{WechatOpenID: "openid-1", Nickname: "Alice", Status: user.StatusActive, CreditScore: 100}
	if err := repo.Create(u); err != nil {
		t.Fatalf("create: %v", err)
	}
	if u.ID == 0 {
		t.Fatal("expected ID to be set")
	}

	got, err := repo.FindByOpenID("openid-1")
	if err != nil {
		t.Fatalf("find by openid: %v", err)
	}
	if got == nil || got.ID != u.ID || got.Nickname != "Alice" {
		t.Fatalf("unexpected user: %+v", got)
	}

	missing, err := repo.FindByOpenID("nope")
	if err != nil {
		t.Fatalf("find missing: %v", err)
	}
	if missing != nil {
		t.Fatalf("expected nil for missing openid, got %+v", missing)
	}
}

func TestUserRepository_RolesAndStatus(t *testing.T) {
	db := testsupport.NewDB(t)
	repo := user.NewUserRepository(db)
	u := &user.User{WechatOpenID: "o", Status: user.StatusActive, CreditScore: 100}
	if err := repo.Create(u); err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := repo.AddRole(u.ID, user.RoleAdmin); err != nil {
		t.Fatalf("add role: %v", err)
	}
	if err := repo.AddRole(u.ID, user.RoleAdmin); err != nil { // idempotent
		t.Fatalf("add role again: %v", err)
	}
	got, err := repo.FindByID(u.ID)
	if err != nil {
		t.Fatalf("find by id: %v", err)
	}
	if !got.HasRole(user.RoleAdmin) {
		t.Fatalf("expected admin role, got %v", got.RoleNames())
	}
	if err := repo.RemoveRole(u.ID, user.RoleAdmin); err != nil {
		t.Fatalf("remove role: %v", err)
	}
	got, _ = repo.FindByID(u.ID)
	if got.HasRole(user.RoleAdmin) {
		t.Fatal("expected admin role removed")
	}
	if err := repo.SetStatus(u.ID, user.StatusFrozen); err != nil {
		t.Fatalf("set status: %v", err)
	}
	got, _ = repo.FindByID(u.ID)
	if got.Status != user.StatusFrozen {
		t.Fatalf("status = %q, want frozen", got.Status)
	}
}

func TestVehicleRepository(t *testing.T) {
	db := testsupport.NewDB(t)
	urepo := user.NewUserRepository(db)
	vrepo := user.NewVehicleRepository(db)
	u := &user.User{WechatOpenID: "o", Status: user.StatusActive, CreditScore: 100}
	if err := urepo.Create(u); err != nil {
		t.Fatalf("create user: %v", err)
	}
	v := &user.Vehicle{UserID: u.ID, PlateNo: "京A12345", Note: "SUV"}
	if err := vrepo.Create(v); err != nil {
		t.Fatalf("create vehicle: %v", err)
	}
	list, err := vrepo.ListByUser(u.ID)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(list) != 1 || list[0].PlateNo != "京A12345" {
		t.Fatalf("unexpected list: %+v", list)
	}
	owned, err := vrepo.GetOwned(v.ID, u.ID)
	if err != nil {
		t.Fatalf("get owned: %v", err)
	}
	if owned == nil {
		t.Fatal("expected to find owned vehicle")
	}
	notOwned, err := vrepo.GetOwned(v.ID, u.ID+999)
	if err != nil {
		t.Fatalf("get owned (other user): %v", err)
	}
	if notOwned != nil {
		t.Fatal("expected nil when vehicle not owned by user")
	}
	if err := vrepo.Delete(v.ID, u.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	list, _ = vrepo.ListByUser(u.ID)
	if len(list) != 0 {
		t.Fatalf("expected empty after delete, got %+v", list)
	}
}
