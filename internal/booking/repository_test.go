package booking_test

import (
	"testing"
	"time"

	"github.com/majh/park-link/internal/booking"
	"github.com/majh/park-link/internal/spot"
	"github.com/majh/park-link/internal/testsupport"
)

func TestBookingRepository_OverlapAndQueries(t *testing.T) {
	db := testsupport.NewDB(t)
	sr := spot.NewSpotRepository(db)
	s1 := &spot.ParkingSpot{Code: "S-1", OwnerUserID: 10, OwnershipStatus: spot.OwnershipConfirmed, Status: spot.SpotActive}
	s2 := &spot.ParkingSpot{Code: "S-2", OwnerUserID: 20, OwnershipStatus: spot.OwnershipConfirmed, Status: spot.SpotActive}
	_ = sr.Create(s1)
	_ = sr.Create(s2)

	br := booking.NewBookingRepository(db)
	at := func(h int) time.Time { return time.Date(2026, 6, 1, h, 0, 0, 0, time.UTC) }
	b1 := &booking.Booking{SpotID: s1.ID, RenterUserID: 5, Source: booking.SourceRenter, StartAt: at(10), EndAt: at(12), Status: booking.StatusConfirmed}
	if err := br.Create(b1); err != nil {
		t.Fatalf("create: %v", err)
	}

	// overlap
	if ok, _ := br.HasActiveOverlap(s1.ID, at(11), at(13), 0); !ok {
		t.Fatal("expected overlap")
	}
	// adjacent => no overlap
	if ok, _ := br.HasActiveOverlap(s1.ID, at(12), at(14), 0); ok {
		t.Fatal("adjacent should not overlap")
	}
	// other spot => no overlap
	if ok, _ := br.HasActiveOverlap(s2.ID, at(11), at(13), 0); ok {
		t.Fatal("other spot should not overlap")
	}
	// exclude self => no overlap
	if ok, _ := br.HasActiveOverlap(s1.ID, at(10), at(12), b1.ID); ok {
		t.Fatal("excluding self should not overlap")
	}

	// renter / owner / search lists
	b2 := &booking.Booking{SpotID: s2.ID, RenterUserID: 5, Source: booking.SourceRenter, StartAt: at(14), EndAt: at(16), Status: booking.StatusPendingApproval}
	_ = br.Create(b2)
	if l, _ := br.ListByRenter(5, ""); len(l) != 2 {
		t.Fatalf("by renter: %d", len(l))
	}
	if l, _ := br.ListByRenter(5, booking.StatusConfirmed); len(l) != 1 {
		t.Fatalf("by renter+status: %d", len(l))
	}
	if l, _ := br.ListBySpotOwner(20, ""); len(l) != 1 || l[0].ID != b2.ID {
		t.Fatalf("by owner: %+v", l)
	}
	if l, _ := br.Search("", s1.ID, 0); len(l) != 1 || l[0].ID != b1.ID {
		t.Fatalf("search spot: %+v", l)
	}

	// sweep candidates
	if l, _ := br.ListOverdueCandidates(at(20)); len(l) != 0 {
		t.Fatalf("overdue (none in_progress): %d", len(l))
	}
	b1.Status = booking.StatusInProgress
	_ = br.Update(b1)
	if l, _ := br.ListOverdueCandidates(at(20)); len(l) != 1 {
		t.Fatalf("overdue: %d", len(l))
	}
	if l, _ := br.ListNoShowCandidates(at(20)); len(l) != 1 || l[0].ID != b2.ID {
		t.Fatalf("noshow: %+v", l)
	}
	if l, _ := br.ListReminderCandidates(at(11), at(13)); len(l) != 1 || l[0].ID != b1.ID {
		t.Fatalf("reminders: %+v", l)
	}
}

func TestPassAndVisitorLinkRepository(t *testing.T) {
	db := testsupport.NewDB(t)
	pr := booking.NewPassRepository(db)
	at := func(h int) time.Time { return time.Date(2026, 6, 1, h, 0, 0, 0, time.UTC) }
	p := &booking.AccessPass{BookingID: 1, SpotCode: "S-1", PlateNo: "京A1", ValidFrom: at(10), ValidTo: at(12), PassCode: "code-abc", Status: booking.PassValid}
	if err := pr.Create(p); err != nil {
		t.Fatalf("create pass: %v", err)
	}
	if got, _ := pr.FindByCode("code-abc"); got == nil || got.ID != p.ID {
		t.Fatalf("find pass: %+v", got)
	}
	if got, _ := pr.FindByBooking(1); got == nil {
		t.Fatal("find by booking")
	}
	if l, _ := pr.ListExpireCandidates(at(13)); len(l) != 1 {
		t.Fatalf("expire candidates: %d", len(l))
	}

	vr := booking.NewVisitorLinkRepository(db)
	l := &booking.VisitorLink{Token: "tok-1", SpotID: 7, CreatorUserID: 3, MaxUses: 2, ExpiresAt: at(20), Status: booking.LinkActive}
	if err := vr.Create(l); err != nil {
		t.Fatalf("create link: %v", err)
	}
	if got, _ := vr.FindByToken("tok-1"); got == nil || got.SpotID != 7 {
		t.Fatalf("find link: %+v", got)
	}
	if ls, _ := vr.ListBySpot(7); len(ls) != 1 {
		t.Fatalf("list links: %d", len(ls))
	}
}
