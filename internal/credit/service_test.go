package credit_test

import (
	"context"
	"testing"

	"github.com/majh/park-link/internal/credit"
	"github.com/majh/park-link/internal/testsupport"
	"github.com/majh/park-link/internal/user"
)

const baseScore = 100

func newService(t *testing.T) (*credit.Service, *user.UserRepository) {
	t.Helper()
	db := testsupport.NewDB(t)
	userRepo := user.NewUserRepository(db)
	eventRepo := credit.NewEventRepository(db)
	deltas := credit.Deltas{
		RenterOverdue: -10,
		RenterNoShow:  -5,
		OwnerDefault:  -10,
	}
	svc := credit.NewService(eventRepo, userRepo, db, deltas, baseScore)
	return svc, userRepo
}

// mkUser creates a user with a fixed credit score and returns the user.
func mkUser(t *testing.T, repo *user.UserRepository, openID string) *user.User {
	t.Helper()
	u := &user.User{
		WechatOpenID: openID,
		Nickname:     openID,
		Status:       user.StatusActive,
		CreditScore:  baseScore,
	}
	if err := repo.Create(u); err != nil {
		t.Fatalf("mkUser: %v", err)
	}
	return u
}

func TestAddRenterOverdue_DecrementsScore(t *testing.T) {
	svc, userRepo := newService(t)
	u := mkUser(t, userRepo, "stub-openid-renter1")

	if err := svc.AddRenterOverdue(context.Background(), u.ID, 1); err != nil {
		t.Fatalf("AddRenterOverdue: %v", err)
	}

	// Verify DB updated credit_score
	updated, err := userRepo.FindByID(u.ID)
	if err != nil {
		t.Fatalf("FindByID: %v", err)
	}
	want := baseScore - 10
	if updated.CreditScore != want {
		t.Errorf("credit_score = %d, want %d", updated.CreditScore, want)
	}
}

func TestMultipleEvents_Accumulate(t *testing.T) {
	svc, userRepo := newService(t)
	u := mkUser(t, userRepo, "stub-openid-renter2")
	ctx := context.Background()

	_ = svc.AddRenterOverdue(ctx, u.ID, 1)  // -10
	_ = svc.AddRenterNoShow(ctx, u.ID, 2)   // -5

	score, err := svc.GetCurrentScore(u.ID)
	if err != nil {
		t.Fatalf("GetCurrentScore: %v", err)
	}
	want := baseScore - 10 - 5
	if score != want {
		t.Errorf("score = %d, want %d", score, want)
	}

	// Also check DB column is updated
	updated, _ := userRepo.FindByID(u.ID)
	if updated.CreditScore != want {
		t.Errorf("db credit_score = %d, want %d", updated.CreditScore, want)
	}
}

func TestAddEvent_ZeroUserID_Noop(t *testing.T) {
	svc, _ := newService(t)
	ctx := context.Background()

	e, err := svc.AddEvent(ctx, 0, credit.EventRenterOverdue, -10, 0, 0, "")
	if err != nil {
		t.Fatalf("AddEvent(userID=0): %v", err)
	}
	if e != nil {
		t.Errorf("expected nil event for userID=0, got %+v", e)
	}
}

func TestGetCurrentScore_EqualsBasePlusSum(t *testing.T) {
	svc, userRepo := newService(t)
	u := mkUser(t, userRepo, "stub-openid-renter3")
	ctx := context.Background()

	// No events yet; score should equal baseScore
	score, err := svc.GetCurrentScore(u.ID)
	if err != nil {
		t.Fatalf("GetCurrentScore: %v", err)
	}
	if score != baseScore {
		t.Errorf("score = %d, want %d", score, baseScore)
	}

	// Add two events
	_ = svc.AddRenterOverdue(ctx, u.ID, 10)  // -10
	_ = svc.AddRenterNoShow(ctx, u.ID, 11)   // -5

	score, err = svc.GetCurrentScore(u.ID)
	if err != nil {
		t.Fatalf("GetCurrentScore: %v", err)
	}
	want := baseScore - 10 - 5
	if score != want {
		t.Errorf("score = %d, want %d", score, want)
	}
}

func TestAdminAdjust_RecordsActorUserID(t *testing.T) {
	svc, userRepo := newService(t)
	u := mkUser(t, userRepo, "stub-openid-renter4")
	const adminID uint = 999

	e, err := svc.AdminAdjust(context.Background(), u.ID, 20, adminID, "manual recovery")
	if err != nil {
		t.Fatalf("AdminAdjust: %v", err)
	}
	if e == nil {
		t.Fatal("expected non-nil event")
	}
	if e.ActorUserID != adminID {
		t.Errorf("ActorUserID = %d, want %d", e.ActorUserID, adminID)
	}
	if e.Type != credit.EventManualAdjust {
		t.Errorf("Type = %q, want %q", e.Type, credit.EventManualAdjust)
	}
	if e.Delta != 20 {
		t.Errorf("Delta = %d, want 20", e.Delta)
	}
	if e.Note != "manual recovery" {
		t.Errorf("Note = %q, want %q", e.Note, "manual recovery")
	}

	// Also verify score updated
	score, _ := svc.GetCurrentScore(u.ID)
	want := baseScore + 20
	if score != want {
		t.Errorf("score after adjust = %d, want %d", score, want)
	}
}
