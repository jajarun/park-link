package spot_test

import (
	"testing"

	"github.com/majh/park-link/internal/spot"
	"github.com/majh/park-link/internal/testsupport"
)

func TestSpotRepository_CRUDAndQueries(t *testing.T) {
	db := testsupport.NewDB(t)
	repo := spot.NewSpotRepository(db)

	s := &spot.ParkingSpot{Code: "A-101", Area: "1栋", OwnershipStatus: spot.OwnershipUnclaimed, Status: spot.SpotActive}
	if err := repo.Create(s); err != nil {
		t.Fatalf("create: %v", err)
	}
	if s.ID == 0 {
		t.Fatal("expected id")
	}
	got, err := repo.FindByCode("A-101")
	if err != nil || got == nil || got.ID != s.ID {
		t.Fatalf("find by code: %v %+v", err, got)
	}
	if miss, err := repo.FindByCode("nope"); err != nil || miss != nil {
		t.Fatalf("find missing: %v %+v", err, miss)
	}

	// upsert by code: existing => updates area/ref name only
	if err := repo.UpsertByCode(&spot.ParkingSpot{Code: "A-101", Area: "1栋A", RefOwnerName: "张三"}); err != nil {
		t.Fatalf("upsert existing: %v", err)
	}
	got, _ = repo.FindByCode("A-101")
	if got.Area != "1栋A" || got.RefOwnerName != "张三" || got.OwnershipStatus != spot.OwnershipUnclaimed {
		t.Fatalf("after upsert: %+v", got)
	}
	// upsert by code: new
	if err := repo.UpsertByCode(&spot.ParkingSpot{Code: "B-202", Area: "2栋", RefOwnerName: "李四"}); err != nil {
		t.Fatalf("upsert new: %v", err)
	}
	if b, _ := repo.FindByCode("B-202"); b == nil {
		t.Fatal("expected B-202 created")
	}

	// owned + confirmed-active
	got, _ = repo.FindByCode("A-101")
	got.OwnerUserID = 7
	got.OwnershipStatus = spot.OwnershipConfirmed
	if err := repo.Update(got); err != nil {
		t.Fatalf("update: %v", err)
	}
	owned, _ := repo.ListOwnedBy(7)
	if len(owned) != 1 || owned[0].Code != "A-101" {
		t.Fatalf("owned: %+v", owned)
	}
	ca, _ := repo.ListConfirmedActive()
	if len(ca) != 1 {
		t.Fatalf("confirmed-active: %+v", ca)
	}

	res, _ := repo.Search("", "2栋", "", 0)
	if len(res) != 1 || res[0].Code != "B-202" {
		t.Fatalf("search by area: %+v", res)
	}

	if err := repo.Delete(got.ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if x, _ := repo.FindByID(got.ID); x != nil {
		t.Fatal("expected deleted")
	}
}

func TestClaimRepository(t *testing.T) {
	db := testsupport.NewDB(t)
	srepo := spot.NewSpotRepository(db)
	crepo := spot.NewClaimRepository(db)
	s := &spot.ParkingSpot{Code: "C-1", OwnershipStatus: spot.OwnershipUnclaimed, Status: spot.SpotActive}
	_ = srepo.Create(s)

	c := &spot.SpotOwnershipClaim{SpotID: s.ID, UserID: 3, Proof: "房本", Status: spot.ClaimPending}
	if err := crepo.Create(c); err != nil {
		t.Fatalf("create claim: %v", err)
	}
	if ok, _ := crepo.HasPendingForSpotByUser(s.ID, 3); !ok {
		t.Fatal("expected pending claim")
	}
	if ok, _ := crepo.HasPendingForSpotByUser(s.ID, 999); ok {
		t.Fatal("did not expect pending claim for other user")
	}
	byUser, _ := crepo.ListByUser(3)
	if len(byUser) != 1 {
		t.Fatalf("by user: %+v", byUser)
	}
	pend, _ := crepo.ListByStatus(spot.ClaimPending, 0)
	if len(pend) != 1 {
		t.Fatalf("by status: %+v", pend)
	}
	forSpot, _ := crepo.ListPendingForSpot(s.ID)
	if len(forSpot) != 1 {
		t.Fatalf("pending for spot: %+v", forSpot)
	}
	c.Status = spot.ClaimApproved
	if err := crepo.Update(c); err != nil {
		t.Fatalf("update claim: %v", err)
	}
	if got, _ := crepo.FindByID(c.ID); got == nil || got.Status != spot.ClaimApproved {
		t.Fatalf("after update: %+v", got)
	}
}

func TestRuleRepository(t *testing.T) {
	db := testsupport.NewDB(t)
	srepo := spot.NewSpotRepository(db)
	rrepo := spot.NewRuleRepository(db)
	s := &spot.ParkingSpot{Code: "D-1", OwnershipStatus: spot.OwnershipConfirmed, Status: spot.SpotActive, OwnerUserID: 1}
	_ = srepo.Create(s)

	r := &spot.AvailabilityRule{SpotID: s.ID, Kind: spot.RuleWeekly, Weekday: 1, StartMinute: 480, EndMinute: 1080, DealMode: spot.DealAuto, Unit: spot.UnitHour, PriceCents: 500, Status: spot.SpotActive}
	if err := rrepo.Create(r); err != nil {
		t.Fatalf("create rule: %v", err)
	}
	r2 := &spot.AvailabilityRule{SpotID: s.ID, Kind: spot.RuleOneOff, DealMode: spot.DealApproval, Unit: spot.UnitDay, PriceCents: 8000, Status: spot.SpotDisabled}
	_ = rrepo.Create(r2)

	all, _ := rrepo.ListBySpot(s.ID)
	if len(all) != 2 {
		t.Fatalf("all rules: %+v", all)
	}
	act, _ := rrepo.ListActiveBySpot(s.ID)
	if len(act) != 1 || act[0].ID != r.ID {
		t.Fatalf("active rules: %+v", act)
	}
	if err := rrepo.Delete(r.ID); err != nil {
		t.Fatalf("delete rule: %v", err)
	}
	if err := rrepo.DeleteBySpot(s.ID); err != nil {
		t.Fatalf("delete by spot: %v", err)
	}
	left, _ := rrepo.ListBySpot(s.ID)
	if len(left) != 0 {
		t.Fatalf("expected no rules left: %+v", left)
	}
}
