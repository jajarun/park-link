package spot_test

import (
	"testing"

	"github.com/majh/park-link/internal/audit"
	"github.com/majh/park-link/internal/spot"
	"github.com/majh/park-link/internal/testsupport"
	"github.com/majh/park-link/internal/user"
)

func newSpotService(t *testing.T) (*spot.Service, *user.UserRepository) {
	t.Helper()
	db := testsupport.NewDB(t)
	urepo := user.NewUserRepository(db)
	svc := spot.NewService(
		spot.NewSpotRepository(db), spot.NewClaimRepository(db), spot.NewRuleRepository(db),
		urepo, db, audit.NewNoopLogger(),
	)
	return svc, urepo
}

func mkUser(t *testing.T, urepo *user.UserRepository, openid string) *user.User {
	t.Helper()
	u := &user.User{WechatOpenID: openid, Status: user.StatusActive, CreditScore: 100}
	if err := urepo.Create(u); err != nil {
		t.Fatalf("create user: %v", err)
	}
	return u
}

func TestClaimFlow_SubmitApprove(t *testing.T) {
	svc, urepo := newSpotService(t)
	admin := mkUser(t, urepo, "admin")
	owner := mkUser(t, urepo, "owner")

	c, err := svc.SubmitClaim(owner.ID, "A-101", "房本照片")
	if err != nil {
		t.Fatalf("submit: %v", err)
	}
	if c.Status != spot.ClaimPending {
		t.Fatalf("claim status: %s", c.Status)
	}
	// duplicate submit by same user => conflict
	if _, err := svc.SubmitClaim(owner.ID, "A-101", "again"); err == nil {
		t.Fatal("expected duplicate claim to fail")
	}

	approved, err := svc.ApproveClaim(admin.ID, c.ID)
	if err != nil {
		t.Fatalf("approve: %v", err)
	}
	if approved.Status != spot.ClaimApproved || approved.ReviewerUserID != admin.ID || approved.ReviewedAt == nil {
		t.Fatalf("approved claim: %+v", approved)
	}
	// spot now confirmed-owned by owner
	mine, _ := svc.ListMySpots(owner.ID)
	if len(mine) != 1 || mine[0].Code != "A-101" || mine[0].OwnershipStatus != spot.OwnershipConfirmed {
		t.Fatalf("my spots: %+v", mine)
	}
	// owner role granted
	gu, _ := urepo.FindByID(owner.ID)
	if !gu.HasRole(user.RoleOwner) {
		t.Fatal("expected owner role granted")
	}
	// approving again => conflict
	if _, err := svc.ApproveClaim(admin.ID, c.ID); err == nil {
		t.Fatal("expected re-approve to fail")
	}
}

func TestClaimFlow_RejectResetsSpot(t *testing.T) {
	svc, urepo := newSpotService(t)
	admin := mkUser(t, urepo, "admin")
	owner := mkUser(t, urepo, "owner")
	c, _ := svc.SubmitClaim(owner.ID, "B-1", "")
	rj, err := svc.RejectClaim(admin.ID, c.ID, "材料不清")
	if err != nil {
		t.Fatalf("reject: %v", err)
	}
	if rj.Status != spot.ClaimRejected || rj.ReviewNote != "材料不清" {
		t.Fatalf("rejected: %+v", rj)
	}
	spots, _ := svc.SearchSpots("B-1", "", "", 0)
	if len(spots) != 1 || spots[0].OwnershipStatus != spot.OwnershipUnclaimed {
		t.Fatalf("spot after reject: %+v", spots)
	}
}

func TestClaim_AlreadyOwned(t *testing.T) {
	svc, urepo := newSpotService(t)
	admin := mkUser(t, urepo, "admin")
	a := mkUser(t, urepo, "a")
	b := mkUser(t, urepo, "b")
	c, _ := svc.SubmitClaim(a.ID, "X-1", "")
	if _, err := svc.ApproveClaim(admin.ID, c.ID); err != nil {
		t.Fatalf("approve: %v", err)
	}
	if _, err := svc.SubmitClaim(b.ID, "X-1", ""); err == nil {
		t.Fatal("expected claim on confirmed spot to fail")
	}
}

func TestRulesCRUDAndAvailability(t *testing.T) {
	svc, urepo := newSpotService(t)
	admin := mkUser(t, urepo, "admin")
	owner := mkUser(t, urepo, "owner")
	c, _ := svc.SubmitClaim(owner.ID, "R-1", "")
	if _, err := svc.ApproveClaim(admin.ID, c.ID); err != nil {
		t.Fatalf("approve: %v", err)
	}
	mine, _ := svc.ListMySpots(owner.ID)
	spotID := mine[0].ID

	// add a one_off rule covering 2026-06-01 08:00..20:00
	r, err := svc.AddRule(owner.ID, spotID, spot.RuleInput{
		Kind: spot.RuleOneOff, StartAt: tp("2026-06-01 08:00"), EndAt: tp("2026-06-01 20:00"),
		DealMode: spot.DealAuto, Unit: spot.UnitHour, PriceCents: 500,
	})
	if err != nil {
		t.Fatalf("add rule: %v", err)
	}
	// invalid rule
	if _, err := svc.AddRule(owner.ID, spotID, spot.RuleInput{Kind: spot.RuleOneOff, DealMode: "x", Unit: spot.UnitHour, PriceCents: 1}); err == nil {
		t.Fatal("expected invalid rule rejected")
	}
	// non-owner can't add
	other := mkUser(t, urepo, "other")
	if _, err := svc.AddRule(other.ID, spotID, spot.RuleInput{Kind: spot.RuleOneOff, StartAt: tp("2026-06-02 08:00"), EndAt: tp("2026-06-02 09:00"), DealMode: spot.DealAuto, Unit: spot.UnitHour, PriceCents: 1}); err == nil {
		t.Fatal("expected non-owner add to fail")
	}

	// availability query: within window => found
	avail, err := svc.ListAvailable("", ts("2026-06-01 09:00"), ts("2026-06-01 12:00"))
	if err != nil {
		t.Fatalf("list available: %v", err)
	}
	if len(avail) != 1 || avail[0].Spot.ID != spotID || len(avail[0].MatchedRules) != 1 {
		t.Fatalf("avail: %+v", avail)
	}
	// outside window => empty
	avail, _ = svc.ListAvailable("", ts("2026-06-05 09:00"), ts("2026-06-05 12:00"))
	if len(avail) != 0 {
		t.Fatalf("expected none: %+v", avail)
	}
	// disabling the spot hides it
	if err := svc.SetSpotStatus(owner.ID, spotID, spot.SpotDisabled); err != nil {
		t.Fatalf("disable: %v", err)
	}
	avail, _ = svc.ListAvailable("", ts("2026-06-01 09:00"), ts("2026-06-01 12:00"))
	if len(avail) != 0 {
		t.Fatalf("expected hidden when disabled: %+v", avail)
	}
	// re-enable, delete rule, query again => empty
	_ = svc.SetSpotStatus(owner.ID, spotID, spot.SpotActive)
	if err := svc.DeleteRule(owner.ID, spotID, r.ID); err != nil {
		t.Fatalf("delete rule: %v", err)
	}
	avail, _ = svc.ListAvailable("", ts("2026-06-01 09:00"), ts("2026-06-01 12:00"))
	if len(avail) != 0 {
		t.Fatalf("expected none after delete: %+v", avail)
	}
}

func TestAdminSpotCreateImportDelete(t *testing.T) {
	svc, urepo := newSpotService(t)
	_ = urepo
	s, err := svc.CreateSpot("M-1", "1栋", "王五")
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if s.OwnershipStatus != spot.OwnershipUnclaimed {
		t.Fatalf("status: %s", s.OwnershipStatus)
	}
	if _, err := svc.CreateSpot("M-1", "", ""); err == nil {
		t.Fatal("expected dup create to fail")
	}
	created, updated, err := svc.ImportSpots([]spot.ImportItem{
		{Code: "M-1", Area: "1栋A", RefOwnerName: "王五五"}, // update
		{Code: "M-2", Area: "2栋", RefOwnerName: "赵六"},   // create
		{Code: "", Area: "x"}, // skipped
	})
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	if created != 1 || updated != 1 {
		t.Fatalf("import counts: created=%d updated=%d", created, updated)
	}
	got, _ := svc.SearchSpots("M-1", "", "", 0)
	if got[0].Area != "1栋A" {
		t.Fatalf("after import: %+v", got[0])
	}
	// delete unclaimed ok
	if err := svc.DeleteSpot(s.ID, 0); err != nil {
		t.Fatalf("delete: %v", err)
	}
	// delete claimed/confirmed blocked
	admin := mkUser(t, urepo, "admin")
	owner := mkUser(t, urepo, "owner")
	c, _ := svc.SubmitClaim(owner.ID, "M-2", "")
	if _, err := svc.ApproveClaim(admin.ID, c.ID); err != nil {
		t.Fatalf("approve: %v", err)
	}
	m2, _ := svc.SearchSpots("M-2", "", "", 0)
	if err := svc.DeleteSpot(m2[0].ID, 0); err == nil {
		t.Fatal("expected delete of confirmed spot to fail")
	}
}

func TestGetSpotDetail(t *testing.T) {
	svc, urepo := newSpotService(t)
	admin := mkUser(t, urepo, "admin")
	owner := mkUser(t, urepo, "owner")
	c, _ := svc.SubmitClaim(owner.ID, "DET-1", "")
	if _, err := svc.ApproveClaim(admin.ID, c.ID); err != nil {
		t.Fatalf("approve: %v", err)
	}
	mine, _ := svc.ListMySpots(owner.ID)
	_, _ = svc.AddRule(owner.ID, mine[0].ID, spot.RuleInput{Kind: spot.RuleWeekly, Weekday: 1, StartMinute: 480, EndMinute: 1080, DealMode: spot.DealAuto, Unit: spot.UnitHour, PriceCents: 300})
	d, err := svc.GetSpotDetail(mine[0].ID)
	if err != nil {
		t.Fatalf("detail: %v", err)
	}
	if d.Spot.Code != "DET-1" || len(d.ActiveRules) != 1 {
		t.Fatalf("detail: %+v", d)
	}
	if _, err := svc.GetSpotDetail(999999); err == nil {
		t.Fatal("expected not found")
	}
}
