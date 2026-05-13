package booking_test

import (
	"context"
	"testing"
	"time"

	"github.com/majh/park-link/internal/booking"
	"github.com/majh/park-link/internal/platform/notify"
	"github.com/majh/park-link/internal/spot"
	"github.com/majh/park-link/internal/testsupport"
	"github.com/majh/park-link/internal/user"
)

// fakeNotifier records all sent messages for assertion.
type fakeNotifier struct{ msgs []notify.Message }

func (f *fakeNotifier) Send(_ context.Context, m notify.Message) error {
	f.msgs = append(f.msgs, m)
	return nil
}
func (f *fakeNotifier) has(tmpl string) bool {
	for _, m := range f.msgs {
		if m.Template == tmpl {
			return true
		}
	}
	return false
}
func (f *fakeNotifier) reset() { f.msgs = nil }

// testFixture holds the shared state for service tests.
type testFixture struct {
	svc         *booking.Service
	notifier    *fakeNotifier
	ownerID     uint
	renterID    uint
	adminID     uint
	vehicle     *user.Vehicle
	sp          *spot.ParkingSpot
	rule        *spot.AvailabilityRule // auto rule covering a specific window
	bookingRepo *booking.BookingRepository
}

// newFixture builds users, vehicle, spot, and a one-off auto rule covering
// [2030-06-01 08:00, 2030-06-01 20:00) UTC for the service tests.
func newFixture(t *testing.T) *testFixture {
	t.Helper()
	db := testsupport.NewDB(t)

	fn := &fakeNotifier{}

	svc := booking.NewService(
		booking.NewBookingRepository(db),
		booking.NewPassRepository(db),
		booking.NewVisitorLinkRepository(db),
		spot.NewSpotRepository(db),
		spot.NewRuleRepository(db),
		user.NewVehicleRepository(db),
		fn,
		db,
		1000, // overdue rate per hour cents
		30,   // reminder lead minutes
		24,   // visitor link default hours
	)

	ur := user.NewUserRepository(db)
	vr := user.NewVehicleRepository(db)
	sr := spot.NewSpotRepository(db)
	rr := spot.NewRuleRepository(db)

	admin := &user.User{Nickname: "admin", Status: user.StatusActive, WechatOpenID: "openid-admin-fixture"}
	_ = ur.Create(admin)

	owner := &user.User{Nickname: "owner1", Status: user.StatusActive, WechatOpenID: "openid-owner-fixture"}
	_ = ur.Create(owner)

	renter := &user.User{Nickname: "renter1", Status: user.StatusActive, WechatOpenID: "openid-renter-fixture"}
	_ = ur.Create(renter)

	vehicle := &user.Vehicle{UserID: renter.ID, PlateNo: "京A12345"}
	_ = vr.Create(vehicle)

	sp := &spot.ParkingSpot{
		Code:            "S-SVC-01",
		Area:            "B1",
		OwnerUserID:     owner.ID,
		OwnershipStatus: spot.OwnershipConfirmed,
		Status:          spot.SpotActive,
	}
	_ = sr.Create(sp)

	startAt := time.Date(2030, 6, 1, 8, 0, 0, 0, time.UTC)
	endAt := time.Date(2030, 6, 1, 20, 0, 0, 0, time.UTC)
	rule := &spot.AvailabilityRule{
		SpotID:     sp.ID,
		Kind:       spot.RuleOneOff,
		StartAt:    &startAt,
		EndAt:      &endAt,
		DealMode:   spot.DealAuto,
		Unit:       spot.UnitHour,
		PriceCents: 500,
		Status:     spot.SpotActive,
	}
	_ = rr.Create(rule)

	return &testFixture{
		svc:         svc,
		notifier:    fn,
		ownerID:     owner.ID,
		renterID:    renter.ID,
		adminID:     admin.ID,
		vehicle:     vehicle,
		sp:          sp,
		rule:        rule,
		bookingRepo: booking.NewBookingRepository(db),
	}
}

// --- CreateBooking ---

func TestCreateBooking_Auto(t *testing.T) {
	f := newFixture(t)
	start := time.Date(2030, 6, 1, 9, 0, 0, 0, time.UTC)
	end := time.Date(2030, 6, 1, 11, 0, 0, 0, time.UTC)

	b, pass, err := f.svc.CreateBooking(f.renterID, f.sp.ID, f.vehicle.ID, start, end)
	if err != nil {
		t.Fatalf("CreateBooking: %v", err)
	}
	if b.Status != booking.StatusConfirmed {
		t.Fatalf("status = %s, want confirmed", b.Status)
	}
	if pass == nil {
		t.Fatal("expected pass for auto booking")
	}
	if pass.PassCode == "" {
		t.Fatal("pass code is empty")
	}
	if pass.Status != booking.PassValid {
		t.Fatalf("pass status = %s, want valid", pass.Status)
	}
	if b.AmountCents != 1000 { // 2h * 500
		t.Fatalf("amount = %d, want 1000", b.AmountCents)
	}
	// notifications
	if !f.notifier.has("booking_confirmed") {
		t.Fatal("expected booking_confirmed notification")
	}
	if !f.notifier.has("spot_booked") {
		t.Fatal("expected spot_booked notification")
	}
}

func TestCreateBooking_Approval(t *testing.T) {
	db := testsupport.NewDB(t)
	fn := &fakeNotifier{}
	ur := user.NewUserRepository(db)
	vr := user.NewVehicleRepository(db)
	sr := spot.NewSpotRepository(db)
	rr := spot.NewRuleRepository(db)

	owner := &user.User{Nickname: "owner2", Status: user.StatusActive, WechatOpenID: "oid-owner2"}
	_ = ur.Create(owner)
	renter := &user.User{Nickname: "renter2", Status: user.StatusActive, WechatOpenID: "oid-renter2"}
	_ = ur.Create(renter)
	vehicle := &user.Vehicle{UserID: renter.ID, PlateNo: "京B99999"}
	_ = vr.Create(vehicle)
	sp := &spot.ParkingSpot{Code: "S-APP-01", OwnerUserID: owner.ID, OwnershipStatus: spot.OwnershipConfirmed, Status: spot.SpotActive}
	_ = sr.Create(sp)

	startAt := time.Date(2030, 7, 1, 8, 0, 0, 0, time.UTC)
	endAt := time.Date(2030, 7, 1, 20, 0, 0, 0, time.UTC)
	rule := &spot.AvailabilityRule{
		SpotID: sp.ID, Kind: spot.RuleOneOff,
		StartAt: &startAt, EndAt: &endAt,
		DealMode: spot.DealApproval, Unit: spot.UnitHour, PriceCents: 600,
		Status: spot.SpotActive,
	}
	_ = rr.Create(rule)

	svc := booking.NewService(
		booking.NewBookingRepository(db), booking.NewPassRepository(db),
		booking.NewVisitorLinkRepository(db), spot.NewSpotRepository(db),
		spot.NewRuleRepository(db), user.NewVehicleRepository(db),
		fn, db, 1000, 30, 24,
	)

	start := time.Date(2030, 7, 1, 9, 0, 0, 0, time.UTC)
	end := time.Date(2030, 7, 1, 11, 0, 0, 0, time.UTC)

	b, pass, err := svc.CreateBooking(renter.ID, sp.ID, vehicle.ID, start, end)
	if err != nil {
		t.Fatalf("CreateBooking approval: %v", err)
	}
	if b.Status != booking.StatusPendingApproval {
		t.Fatalf("status = %s, want pending_approval", b.Status)
	}
	if pass != nil {
		t.Fatal("expected no pass for approval booking")
	}
	if !fn.has("booking_approval_request") {
		t.Fatal("expected booking_approval_request notification")
	}
}

func TestCreateBooking_Overlap(t *testing.T) {
	f := newFixture(t)
	start := time.Date(2030, 6, 1, 9, 0, 0, 0, time.UTC)
	end := time.Date(2030, 6, 1, 11, 0, 0, 0, time.UTC)

	_, _, err := f.svc.CreateBooking(f.renterID, f.sp.ID, f.vehicle.ID, start, end)
	if err != nil {
		t.Fatalf("first booking: %v", err)
	}
	f.notifier.reset()

	_, _, err = f.svc.CreateBooking(f.renterID, f.sp.ID, f.vehicle.ID,
		time.Date(2030, 6, 1, 10, 0, 0, 0, time.UTC),
		time.Date(2030, 6, 1, 12, 0, 0, 0, time.UTC))
	if err == nil {
		t.Fatal("expected conflict error for overlapping booking")
	}
}

func TestCreateBooking_BadVehicle(t *testing.T) {
	f := newFixture(t)
	start := time.Date(2030, 6, 1, 9, 0, 0, 0, time.UTC)
	end := time.Date(2030, 6, 1, 11, 0, 0, 0, time.UTC)
	_, _, err := f.svc.CreateBooking(f.renterID, f.sp.ID, 9999, start, end)
	if err == nil {
		t.Fatal("expected error for bad vehicle")
	}
}

func TestCreateBooking_NoRule(t *testing.T) {
	f := newFixture(t)
	// Window outside rule coverage (rule covers 2030-06-01)
	start := time.Date(2030, 6, 2, 9, 0, 0, 0, time.UTC)
	end := time.Date(2030, 6, 2, 11, 0, 0, 0, time.UTC)
	_, _, err := f.svc.CreateBooking(f.renterID, f.sp.ID, f.vehicle.ID, start, end)
	if err == nil {
		t.Fatal("expected no_matching_rule error")
	}
}

func TestCreateBooking_SpotUnavailable(t *testing.T) {
	db := testsupport.NewDB(t)
	fn := &fakeNotifier{}
	ur := user.NewUserRepository(db)
	vr := user.NewVehicleRepository(db)
	sr := spot.NewSpotRepository(db)

	renter := &user.User{Nickname: "renterX", Status: user.StatusActive, WechatOpenID: "oid-renterX"}
	_ = ur.Create(renter)
	vehicle := &user.Vehicle{UserID: renter.ID, PlateNo: "京X11111"}
	_ = vr.Create(vehicle)
	sp := &spot.ParkingSpot{Code: "S-DISABLED", OwnershipStatus: spot.OwnershipConfirmed, Status: spot.SpotDisabled}
	_ = sr.Create(sp)

	svc := booking.NewService(
		booking.NewBookingRepository(db), booking.NewPassRepository(db),
		booking.NewVisitorLinkRepository(db), spot.NewSpotRepository(db),
		spot.NewRuleRepository(db), user.NewVehicleRepository(db),
		fn, db, 1000, 30, 24,
	)

	_, _, err := svc.CreateBooking(renter.ID, sp.ID, vehicle.ID,
		time.Date(2030, 6, 1, 9, 0, 0, 0, time.UTC),
		time.Date(2030, 6, 1, 11, 0, 0, 0, time.UTC))
	if err == nil {
		t.Fatal("expected spot_unavailable error")
	}
}

func TestCreateBooking_WindowInPast(t *testing.T) {
	f := newFixture(t)
	start := time.Date(2020, 1, 1, 9, 0, 0, 0, time.UTC)
	end := time.Date(2020, 1, 1, 11, 0, 0, 0, time.UTC)
	_, _, err := f.svc.CreateBooking(f.renterID, f.sp.ID, f.vehicle.ID, start, end)
	if err == nil {
		t.Fatal("expected window_in_past error")
	}
}

// --- ApproveBooking / RejectBooking ---

func TestApproveBooking(t *testing.T) {
	db := testsupport.NewDB(t)
	fn := &fakeNotifier{}
	ur := user.NewUserRepository(db)
	vr := user.NewVehicleRepository(db)
	sr := spot.NewSpotRepository(db)
	rr := spot.NewRuleRepository(db)

	owner := &user.User{Nickname: "owner3", Status: user.StatusActive, WechatOpenID: "oid-owner3"}
	_ = ur.Create(owner)
	renter := &user.User{Nickname: "renter3", Status: user.StatusActive, WechatOpenID: "oid-renter3"}
	_ = ur.Create(renter)
	vehicle := &user.Vehicle{UserID: renter.ID, PlateNo: "京C33333"}
	_ = vr.Create(vehicle)
	sp := &spot.ParkingSpot{Code: "S-APR-01", OwnerUserID: owner.ID, OwnershipStatus: spot.OwnershipConfirmed, Status: spot.SpotActive}
	_ = sr.Create(sp)

	startAt := time.Date(2030, 8, 1, 8, 0, 0, 0, time.UTC)
	endAt := time.Date(2030, 8, 1, 20, 0, 0, 0, time.UTC)
	rule := &spot.AvailabilityRule{
		SpotID: sp.ID, Kind: spot.RuleOneOff,
		StartAt: &startAt, EndAt: &endAt,
		DealMode: spot.DealApproval, Unit: spot.UnitHour, PriceCents: 700,
		Status: spot.SpotActive,
	}
	_ = rr.Create(rule)

	svc := booking.NewService(
		booking.NewBookingRepository(db), booking.NewPassRepository(db),
		booking.NewVisitorLinkRepository(db), spot.NewSpotRepository(db),
		spot.NewRuleRepository(db), user.NewVehicleRepository(db),
		fn, db, 1000, 30, 24,
	)

	start := time.Date(2030, 8, 1, 9, 0, 0, 0, time.UTC)
	end := time.Date(2030, 8, 1, 11, 0, 0, 0, time.UTC)
	b, _, err := svc.CreateBooking(renter.ID, sp.ID, vehicle.ID, start, end)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	fn.reset()

	approved, pass, err := svc.ApproveBooking(owner.ID, b.ID)
	if err != nil {
		t.Fatalf("approve: %v", err)
	}
	if approved.Status != booking.StatusConfirmed {
		t.Fatalf("approved status = %s", approved.Status)
	}
	if pass == nil || pass.PassCode == "" {
		t.Fatal("expected pass after approval")
	}
	if !fn.has("booking_approved") {
		t.Fatal("expected booking_approved notification")
	}

	// non-owner cannot approve
	other := &user.User{Nickname: "other", Status: user.StatusActive, WechatOpenID: "oid-other3"}
	_ = ur.Create(other)
	_, _, err = svc.ApproveBooking(other.ID, b.ID)
	if err == nil {
		t.Fatal("expected forbidden for non-owner")
	}

	// cannot approve again (already confirmed)
	_, _, err = svc.ApproveBooking(owner.ID, b.ID)
	if err == nil {
		t.Fatal("expected conflict for already confirmed")
	}
}

func TestApproveBooking_SlotTaken(t *testing.T) {
	db := testsupport.NewDB(t)
	fn := &fakeNotifier{}
	ur := user.NewUserRepository(db)
	vr := user.NewVehicleRepository(db)
	sr := spot.NewSpotRepository(db)
	rr := spot.NewRuleRepository(db)
	br := booking.NewBookingRepository(db)

	owner := &user.User{Nickname: "ownerX", Status: user.StatusActive, WechatOpenID: "oid-ownerX"}
	_ = ur.Create(owner)
	renter := &user.User{Nickname: "renterX", Status: user.StatusActive, WechatOpenID: "oid-renterX2"}
	_ = ur.Create(renter)
	renter2 := &user.User{Nickname: "renterY", Status: user.StatusActive, WechatOpenID: "oid-renterY"}
	_ = ur.Create(renter2)
	vehicle := &user.Vehicle{UserID: renter.ID, PlateNo: "京D11111"}
	_ = vr.Create(vehicle)
	vehicle2 := &user.Vehicle{UserID: renter2.ID, PlateNo: "京D22222"}
	_ = vr.Create(vehicle2)
	sp := &spot.ParkingSpot{Code: "S-SLOT-01", OwnerUserID: owner.ID, OwnershipStatus: spot.OwnershipConfirmed, Status: spot.SpotActive}
	_ = sr.Create(sp)

	startAt := time.Date(2030, 9, 1, 8, 0, 0, 0, time.UTC)
	endAt := time.Date(2030, 9, 1, 20, 0, 0, 0, time.UTC)
	rule := &spot.AvailabilityRule{
		SpotID: sp.ID, Kind: spot.RuleOneOff,
		StartAt: &startAt, EndAt: &endAt,
		DealMode: spot.DealApproval, Unit: spot.UnitHour, PriceCents: 700,
		Status: spot.SpotActive,
	}
	_ = rr.Create(rule)

	svc := booking.NewService(
		booking.NewBookingRepository(db), booking.NewPassRepository(db),
		booking.NewVisitorLinkRepository(db), spot.NewSpotRepository(db),
		spot.NewRuleRepository(db), user.NewVehicleRepository(db),
		fn, db, 1000, 30, 24,
	)

	start := time.Date(2030, 9, 1, 9, 0, 0, 0, time.UTC)
	end := time.Date(2030, 9, 1, 11, 0, 0, 0, time.UTC)

	b1, _, _ := svc.CreateBooking(renter.ID, sp.ID, vehicle.ID, start, end)
	b2, _, _ := svc.CreateBooking(renter2.ID, sp.ID, vehicle2.ID, start, end)

	// Manually make b2 pending (both are pending_approval)
	_ = b1
	_ = b2

	// Confirm b1 manually so b2 approval hits slot_taken
	b1.Status = booking.StatusConfirmed
	_ = br.Update(b1)

	fn.reset()
	_, _, err := svc.ApproveBooking(owner.ID, b2.ID)
	if err == nil {
		t.Fatal("expected slot_taken conflict")
	}
}

func TestRejectBooking(t *testing.T) {
	db := testsupport.NewDB(t)
	fn := &fakeNotifier{}
	ur := user.NewUserRepository(db)
	vr := user.NewVehicleRepository(db)
	sr := spot.NewSpotRepository(db)
	rr := spot.NewRuleRepository(db)

	owner := &user.User{Nickname: "owner4", Status: user.StatusActive, WechatOpenID: "oid-owner4"}
	_ = ur.Create(owner)
	renter := &user.User{Nickname: "renter4", Status: user.StatusActive, WechatOpenID: "oid-renter4"}
	_ = ur.Create(renter)
	vehicle := &user.Vehicle{UserID: renter.ID, PlateNo: "京E44444"}
	_ = vr.Create(vehicle)
	sp := &spot.ParkingSpot{Code: "S-REJ-01", OwnerUserID: owner.ID, OwnershipStatus: spot.OwnershipConfirmed, Status: spot.SpotActive}
	_ = sr.Create(sp)

	startAt := time.Date(2030, 10, 1, 8, 0, 0, 0, time.UTC)
	endAt := time.Date(2030, 10, 1, 20, 0, 0, 0, time.UTC)
	rule := &spot.AvailabilityRule{
		SpotID: sp.ID, Kind: spot.RuleOneOff,
		StartAt: &startAt, EndAt: &endAt,
		DealMode: spot.DealApproval, Unit: spot.UnitHour, PriceCents: 700,
		Status: spot.SpotActive,
	}
	_ = rr.Create(rule)

	svc := booking.NewService(
		booking.NewBookingRepository(db), booking.NewPassRepository(db),
		booking.NewVisitorLinkRepository(db), spot.NewSpotRepository(db),
		spot.NewRuleRepository(db), user.NewVehicleRepository(db),
		fn, db, 1000, 30, 24,
	)

	start := time.Date(2030, 10, 1, 9, 0, 0, 0, time.UTC)
	end := time.Date(2030, 10, 1, 11, 0, 0, 0, time.UTC)
	b, _, err := svc.CreateBooking(renter.ID, sp.ID, vehicle.ID, start, end)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	fn.reset()

	rejected, err := svc.RejectBooking(owner.ID, b.ID, "不合规")
	if err != nil {
		t.Fatalf("reject: %v", err)
	}
	if rejected.Status != booking.StatusRejected {
		t.Fatalf("status = %s", rejected.Status)
	}
	if rejected.CancelNote != "不合规" {
		t.Fatalf("cancel_note = %s", rejected.CancelNote)
	}
}

// --- CancelBooking ---

func TestCancelBooking(t *testing.T) {
	f := newFixture(t)
	start := time.Date(2030, 6, 1, 9, 0, 0, 0, time.UTC)
	end := time.Date(2030, 6, 1, 11, 0, 0, 0, time.UTC)

	b, pass, err := f.svc.CreateBooking(f.renterID, f.sp.ID, f.vehicle.ID, start, end)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if pass == nil {
		t.Fatal("expected pass")
	}
	f.notifier.reset()

	cancelled, err := f.svc.CancelBooking(f.renterID, false, b.ID, "changed mind")
	if err != nil {
		t.Fatalf("cancel: %v", err)
	}
	if cancelled.Status != booking.StatusCancelled {
		t.Fatalf("status = %s", cancelled.Status)
	}
	if !f.notifier.has("booking_cancelled") {
		t.Fatal("expected booking_cancelled notification")
	}

	// Verify pass is revoked by fetching the booking+pass via the service (same DB)
	gb, gp, err := f.svc.GetBooking(f.renterID, false, b.ID)
	if err != nil {
		t.Fatalf("get booking: %v", err)
	}
	_ = gb
	if gp != nil && gp.Status != booking.PassRevoked {
		t.Fatalf("pass status after cancel = %s, want revoked", gp.Status)
	}
}

func TestCancelBooking_NotOwner(t *testing.T) {
	f := newFixture(t)
	start := time.Date(2030, 6, 1, 9, 0, 0, 0, time.UTC)
	end := time.Date(2030, 6, 1, 11, 0, 0, 0, time.UTC)

	b, _, err := f.svc.CreateBooking(f.renterID, f.sp.ID, f.vehicle.ID, start, end)
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	_, err = f.svc.CancelBooking(9999, false, b.ID, "")
	if err == nil {
		t.Fatal("expected forbidden for non-owner")
	}
}

func TestCancelBooking_Completed(t *testing.T) {
	f := newFixture(t)
	start := time.Date(2030, 6, 1, 9, 0, 0, 0, time.UTC)
	end := time.Date(2030, 6, 1, 11, 0, 0, 0, time.UTC)

	b, _, err := f.svc.CreateBooking(f.renterID, f.sp.ID, f.vehicle.ID, start, end)
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	// Manually set to completed using the same DB as the service
	b.Status = booking.StatusCompleted
	_ = f.bookingRepo.Update(b)

	_, err = f.svc.CancelBooking(f.renterID, false, b.ID, "")
	if err == nil {
		t.Fatal("expected conflict for completed booking")
	}
}

// --- MarkEntry / MarkExit ---

func TestMarkEntryAndExit(t *testing.T) {
	f := newFixture(t)
	start := time.Date(2030, 6, 1, 9, 0, 0, 0, time.UTC)
	end := time.Date(2030, 6, 1, 11, 0, 0, 0, time.UTC)

	b, pass, err := f.svc.CreateBooking(f.renterID, f.sp.ID, f.vehicle.ID, start, end)
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	// MarkEntry
	inB, inP, err := f.svc.MarkEntry(pass.PassCode)
	if err != nil {
		t.Fatalf("entry: %v", err)
	}
	if inB.Status != booking.StatusInProgress {
		t.Fatalf("status after entry = %s", inB.Status)
	}
	if inB.EnteredAt == nil {
		t.Fatal("entered_at not set")
	}
	if inP.Status != booking.PassUsed {
		t.Fatalf("pass status after entry = %s", inP.Status)
	}

	// MarkEntry again → conflict
	_, _, err = f.svc.MarkEntry(pass.PassCode)
	if err == nil {
		t.Fatal("expected conflict for double entry")
	}

	// MarkExit (on time)
	outB, _, err := f.svc.MarkExit(pass.PassCode)
	if err != nil {
		t.Fatalf("exit: %v", err)
	}
	if outB.Status != booking.StatusCompleted {
		t.Fatalf("status after exit = %s", outB.Status)
	}
	if outB.ExitedAt == nil {
		t.Fatal("exited_at not set")
	}
	// No overdue surcharge since we're before end
	_ = b
}

func TestMarkExit_Overdue(t *testing.T) {
	db := testsupport.NewDB(t)
	fn := &fakeNotifier{}
	ur := user.NewUserRepository(db)
	vr := user.NewVehicleRepository(db)
	sr := spot.NewSpotRepository(db)
	br := booking.NewBookingRepository(db)
	pr := booking.NewPassRepository(db)

	owner := &user.User{Nickname: "ownerOD", Status: user.StatusActive, WechatOpenID: "oid-ownerOD"}
	_ = ur.Create(owner)
	renter := &user.User{Nickname: "renterOD", Status: user.StatusActive, WechatOpenID: "oid-renterOD"}
	_ = ur.Create(renter)
	vehicle := &user.Vehicle{UserID: renter.ID, PlateNo: "京F66666"}
	_ = vr.Create(vehicle)
	sp := &spot.ParkingSpot{Code: "S-OD-01", OwnerUserID: owner.ID, OwnershipStatus: spot.OwnershipConfirmed, Status: spot.SpotActive}
	_ = sr.Create(sp)

	// Create a booking already in_progress whose end_at is in the past
	endAt := time.Now().UTC().Add(-2 * time.Hour) // 2h ago
	startAt := endAt.Add(-1 * time.Hour)
	b := &booking.Booking{
		SpotID: sp.ID, RenterUserID: renter.ID, VehicleID: vehicle.ID,
		Source: booking.SourceRenter, StartAt: startAt, EndAt: endAt,
		Status: booking.StatusInProgress, OverdueRateCents: 1000,
		Unit: spot.UnitHour, UnitPriceCents: 500, AmountCents: 500,
	}
	_ = br.Create(b)

	now := time.Now().UTC()
	enteredAt := now.Add(-3 * time.Hour)
	b.EnteredAt = &enteredAt
	_ = br.Update(b)

	pass := &booking.AccessPass{
		BookingID: b.ID, SpotCode: "S-OD-01", PlateNo: "京F66666",
		ValidFrom: startAt, ValidTo: endAt,
		PassCode: "overdue-pass-code", Status: booking.PassUsed,
	}
	_ = pr.Create(pass)

	svc := booking.NewService(
		booking.NewBookingRepository(db), booking.NewPassRepository(db),
		booking.NewVisitorLinkRepository(db), spot.NewSpotRepository(db),
		spot.NewRuleRepository(db), user.NewVehicleRepository(db),
		fn, db, 1000, 30, 24,
	)

	outB, _, err := svc.MarkExit(pass.PassCode)
	if err != nil {
		t.Fatalf("exit overdue: %v", err)
	}
	if outB.Status != booking.StatusCompleted {
		t.Fatalf("status = %s, want completed", outB.Status)
	}
	// Should have overdue surcharge: exit is ~2h past end_at → ceil(2h) = 2 * 1000 = 2000
	if outB.AmountCents <= 500 {
		t.Fatalf("amount = %d, expected > 500 (with surcharge)", outB.AmountCents)
	}
}

func TestMarkExit_BadTransition(t *testing.T) {
	f := newFixture(t)
	start := time.Date(2030, 6, 1, 9, 0, 0, 0, time.UTC)
	end := time.Date(2030, 6, 1, 11, 0, 0, 0, time.UTC)

	_, pass, _ := f.svc.CreateBooking(f.renterID, f.sp.ID, f.vehicle.ID, start, end)

	// Exit without entry → conflict
	_, _, err := f.svc.MarkExit(pass.PassCode)
	if err == nil {
		t.Fatal("expected conflict for exit without entry")
	}
}

// --- Visitor Link ---

func TestCreateVisitorLink(t *testing.T) {
	f := newFixture(t)

	link, err := f.svc.CreateVisitorLink(f.ownerID, f.sp.ID, 3, 48)
	if err != nil {
		t.Fatalf("create link: %v", err)
	}
	if link.Token == "" {
		t.Fatal("token is empty")
	}
	if link.MaxUses != 3 {
		t.Fatalf("max_uses = %d, want 3", link.MaxUses)
	}
	if link.Status != booking.LinkActive {
		t.Fatalf("status = %s", link.Status)
	}
}

func TestGetVisitorLink_Usable(t *testing.T) {
	f := newFixture(t)

	link, err := f.svc.CreateVisitorLink(f.ownerID, f.sp.ID, 2, 24)
	if err != nil {
		t.Fatalf("create link: %v", err)
	}

	gotLink, gotSpot, err := f.svc.GetVisitorLink(link.Token)
	if err != nil {
		t.Fatalf("get link: %v", err)
	}
	if gotLink.ID != link.ID {
		t.Fatal("wrong link")
	}
	if gotSpot.ID != f.sp.ID {
		t.Fatal("wrong spot")
	}
}

func TestGetVisitorLink_Expired(t *testing.T) {
	db := testsupport.NewDB(t)
	fn := &fakeNotifier{}
	ur := user.NewUserRepository(db)
	sr := spot.NewSpotRepository(db)
	lr := booking.NewVisitorLinkRepository(db)

	owner := &user.User{Nickname: "ownerEX", Status: user.StatusActive, WechatOpenID: "oid-ownerEX"}
	_ = ur.Create(owner)
	sp := &spot.ParkingSpot{Code: "S-EX-01", OwnerUserID: owner.ID, OwnershipStatus: spot.OwnershipConfirmed, Status: spot.SpotActive}
	_ = sr.Create(sp)

	// expired link
	link := &booking.VisitorLink{
		Token: "tok-expired", SpotID: sp.ID, CreatorUserID: owner.ID,
		MaxUses: 5, UsedCount: 0,
		ExpiresAt: time.Now().UTC().Add(-1 * time.Hour),
		Status:    booking.LinkActive,
	}
	_ = lr.Create(link)

	svc := booking.NewService(
		booking.NewBookingRepository(db), booking.NewPassRepository(db),
		booking.NewVisitorLinkRepository(db), spot.NewSpotRepository(db),
		spot.NewRuleRepository(db), user.NewVehicleRepository(db),
		fn, db, 1000, 30, 24,
	)

	_, _, err := svc.GetVisitorLink("tok-expired")
	if err == nil {
		t.Fatal("expected unusable error for expired link")
	}
}

func TestGetVisitorLink_Overused(t *testing.T) {
	db := testsupport.NewDB(t)
	fn := &fakeNotifier{}
	ur := user.NewUserRepository(db)
	sr := spot.NewSpotRepository(db)
	lr := booking.NewVisitorLinkRepository(db)

	owner := &user.User{Nickname: "ownerOU", Status: user.StatusActive, WechatOpenID: "oid-ownerOU"}
	_ = ur.Create(owner)
	sp := &spot.ParkingSpot{Code: "S-OU-01", OwnerUserID: owner.ID, OwnershipStatus: spot.OwnershipConfirmed, Status: spot.SpotActive}
	_ = sr.Create(sp)

	link := &booking.VisitorLink{
		Token: "tok-overused", SpotID: sp.ID, CreatorUserID: owner.ID,
		MaxUses: 1, UsedCount: 1,
		ExpiresAt: time.Now().UTC().Add(24 * time.Hour),
		Status:    booking.LinkActive,
	}
	_ = lr.Create(link)

	svc := booking.NewService(
		booking.NewBookingRepository(db), booking.NewPassRepository(db),
		booking.NewVisitorLinkRepository(db), spot.NewSpotRepository(db),
		spot.NewRuleRepository(db), user.NewVehicleRepository(db),
		fn, db, 1000, 30, 24,
	)

	_, _, err := svc.GetVisitorLink("tok-overused")
	if err == nil {
		t.Fatal("expected unusable error for over-used link")
	}
}

func TestGetVisitorLink_Disabled(t *testing.T) {
	db := testsupport.NewDB(t)
	fn := &fakeNotifier{}
	ur := user.NewUserRepository(db)
	sr := spot.NewSpotRepository(db)
	lr := booking.NewVisitorLinkRepository(db)

	owner := &user.User{Nickname: "ownerDIS", Status: user.StatusActive, WechatOpenID: "oid-ownerDIS"}
	_ = ur.Create(owner)
	sp := &spot.ParkingSpot{Code: "S-DIS-01", OwnerUserID: owner.ID, OwnershipStatus: spot.OwnershipConfirmed, Status: spot.SpotActive}
	_ = sr.Create(sp)

	link := &booking.VisitorLink{
		Token: "tok-disabled", SpotID: sp.ID, CreatorUserID: owner.ID,
		MaxUses: 5, UsedCount: 0,
		ExpiresAt: time.Now().UTC().Add(24 * time.Hour),
		Status:    booking.LinkDisabled,
	}
	_ = lr.Create(link)

	svc := booking.NewService(
		booking.NewBookingRepository(db), booking.NewPassRepository(db),
		booking.NewVisitorLinkRepository(db), spot.NewSpotRepository(db),
		spot.NewRuleRepository(db), user.NewVehicleRepository(db),
		fn, db, 1000, 30, 24,
	)

	_, _, err := svc.GetVisitorLink("tok-disabled")
	if err == nil {
		t.Fatal("expected unusable error for disabled link")
	}
}

func TestDisableVisitorLink(t *testing.T) {
	f := newFixture(t)

	link, err := f.svc.CreateVisitorLink(f.ownerID, f.sp.ID, 2, 24)
	if err != nil {
		t.Fatalf("create link: %v", err)
	}

	err = f.svc.DisableVisitorLink(f.ownerID, link.ID)
	if err != nil {
		t.Fatalf("disable link: %v", err)
	}

	// Should now be unusable
	_, _, err = f.svc.GetVisitorLink(link.Token)
	if err == nil {
		t.Fatal("expected unusable after disable")
	}

	// Non-owner cannot disable
	err = f.svc.DisableVisitorLink(9999, link.ID)
	if err == nil {
		t.Fatal("expected forbidden for non-owner disable")
	}
}

// --- CreateVisitorBooking ---

func TestCreateVisitorBooking(t *testing.T) {
	f := newFixture(t)

	link, err := f.svc.CreateVisitorLink(f.ownerID, f.sp.ID, 2, 48)
	if err != nil {
		t.Fatalf("create link: %v", err)
	}

	start := time.Date(2030, 6, 1, 13, 0, 0, 0, time.UTC)
	end := time.Date(2030, 6, 1, 15, 0, 0, 0, time.UTC)

	b, pass, err := f.svc.CreateVisitorBooking(link.Token, "张三", "13900000000", "沪B12345", start, end)
	if err != nil {
		t.Fatalf("visitor booking: %v", err)
	}
	if b.Status != booking.StatusConfirmed {
		t.Fatalf("status = %s", b.Status)
	}
	if b.AmountCents != 0 {
		t.Fatalf("amount = %d, want 0", b.AmountCents)
	}
	if b.Source != booking.SourceVisitorLink {
		t.Fatalf("source = %s, want visitor_link", b.Source)
	}
	if pass == nil || pass.PassCode == "" {
		t.Fatal("expected pass")
	}
	if !f.notifier.has("visitor_booked") {
		t.Fatal("expected visitor_booked notification")
	}

	// Verify used_count incremented - fetch via the links repo (same DB as service)
	vl, _, err := f.svc.GetVisitorLink(link.Token)
	if err != nil {
		t.Fatalf("get link after booking: %v", err)
	}
	if vl.UsedCount != 1 {
		t.Fatalf("used_count = %d, want 1", vl.UsedCount)
	}
}

func TestCreateVisitorBooking_OverMax(t *testing.T) {
	f := newFixture(t)

	link, err := f.svc.CreateVisitorLink(f.ownerID, f.sp.ID, 1, 48)
	if err != nil {
		t.Fatalf("create link: %v", err)
	}

	start := time.Date(2030, 6, 1, 13, 0, 0, 0, time.UTC)
	end := time.Date(2030, 6, 1, 14, 0, 0, 0, time.UTC)
	start2 := time.Date(2030, 6, 1, 15, 0, 0, 0, time.UTC)
	end2 := time.Date(2030, 6, 1, 16, 0, 0, 0, time.UTC)

	_, _, err = f.svc.CreateVisitorBooking(link.Token, "张三", "139", "沪B11111", start, end)
	if err != nil {
		t.Fatalf("first visitor booking: %v", err)
	}

	_, _, err = f.svc.CreateVisitorBooking(link.Token, "李四", "138", "沪B22222", start2, end2)
	if err == nil {
		t.Fatal("expected conflict when over max_uses")
	}
}

func TestGetVisitorPass(t *testing.T) {
	f := newFixture(t)

	link, _ := f.svc.CreateVisitorLink(f.ownerID, f.sp.ID, 2, 48)
	start := time.Date(2030, 6, 1, 13, 0, 0, 0, time.UTC)
	end := time.Date(2030, 6, 1, 15, 0, 0, 0, time.UTC)
	_, pass, err := f.svc.CreateVisitorBooking(link.Token, "王五", "137", "粤A99999", start, end)
	if err != nil {
		t.Fatalf("visitor booking: %v", err)
	}

	gotPass, err := f.svc.GetVisitorPass(pass.PassCode)
	if err != nil {
		t.Fatalf("get visitor pass: %v", err)
	}
	if gotPass.ID != pass.ID {
		t.Fatal("wrong pass")
	}
}

// --- Sweep methods ---

func TestRunOverdueSweep(t *testing.T) {
	db := testsupport.NewDB(t)
	fn := &fakeNotifier{}
	ur := user.NewUserRepository(db)
	vr := user.NewVehicleRepository(db)
	sr := spot.NewSpotRepository(db)
	br := booking.NewBookingRepository(db)

	owner := &user.User{Nickname: "ownerSW", Status: user.StatusActive, WechatOpenID: "oid-ownerSW"}
	_ = ur.Create(owner)
	renter := &user.User{Nickname: "renterSW", Status: user.StatusActive, WechatOpenID: "oid-renterSW"}
	_ = ur.Create(renter)
	vehicle := &user.Vehicle{UserID: renter.ID, PlateNo: "京G77777"}
	_ = vr.Create(vehicle)
	sp := &spot.ParkingSpot{Code: "S-SW-01", OwnerUserID: owner.ID, OwnershipStatus: spot.OwnershipConfirmed, Status: spot.SpotActive}
	_ = sr.Create(sp)

	now := time.Now().UTC()
	endAt := now.Add(-30 * time.Minute)
	startAt := endAt.Add(-1 * time.Hour)
	b := &booking.Booking{
		SpotID: sp.ID, RenterUserID: renter.ID, VehicleID: vehicle.ID,
		Source: booking.SourceRenter, StartAt: startAt, EndAt: endAt,
		Status: booking.StatusInProgress,
	}
	_ = br.Create(b)

	svc := booking.NewService(
		booking.NewBookingRepository(db), booking.NewPassRepository(db),
		booking.NewVisitorLinkRepository(db), spot.NewSpotRepository(db),
		spot.NewRuleRepository(db), user.NewVehicleRepository(db),
		fn, db, 1000, 30, 24,
	)

	n, err := svc.RunOverdueSweep(now)
	if err != nil {
		t.Fatalf("overdue sweep: %v", err)
	}
	if n != 1 {
		t.Fatalf("handled = %d, want 1", n)
	}

	updated, _ := booking.NewBookingRepository(db).FindByID(b.ID)
	if updated.Status != booking.StatusOverdue {
		t.Fatalf("status = %s, want overdue", updated.Status)
	}
}

func TestRunNoShowSweep(t *testing.T) {
	db := testsupport.NewDB(t)
	fn := &fakeNotifier{}
	ur := user.NewUserRepository(db)
	vr := user.NewVehicleRepository(db)
	sr := spot.NewSpotRepository(db)
	br := booking.NewBookingRepository(db)
	pr := booking.NewPassRepository(db)

	owner := &user.User{Nickname: "ownerNS", Status: user.StatusActive, WechatOpenID: "oid-ownerNS"}
	_ = ur.Create(owner)
	renter := &user.User{Nickname: "renterNS", Status: user.StatusActive, WechatOpenID: "oid-renterNS"}
	_ = ur.Create(renter)
	vehicle := &user.Vehicle{UserID: renter.ID, PlateNo: "京H88888"}
	_ = vr.Create(vehicle)
	sp := &spot.ParkingSpot{Code: "S-NS-01", OwnerUserID: owner.ID, OwnershipStatus: spot.OwnershipConfirmed, Status: spot.SpotActive}
	_ = sr.Create(sp)

	now := time.Now().UTC()
	endAt := now.Add(-30 * time.Minute)
	startAt := endAt.Add(-1 * time.Hour)

	// confirmed booking with a valid pass (no-show)
	b := &booking.Booking{
		SpotID: sp.ID, RenterUserID: renter.ID, VehicleID: vehicle.ID,
		Source: booking.SourceRenter, StartAt: startAt, EndAt: endAt,
		Status: booking.StatusConfirmed, AmountCents: 500,
	}
	_ = br.Create(b)
	pass := &booking.AccessPass{
		BookingID: b.ID, SpotCode: "S-NS-01", PlateNo: "京H88888",
		ValidFrom: startAt, ValidTo: endAt,
		PassCode: "noshow-pass", Status: booking.PassValid,
	}
	_ = pr.Create(pass)

	// pending_approval booking (timed out)
	bPending := &booking.Booking{
		SpotID: sp.ID, RenterUserID: renter.ID, VehicleID: vehicle.ID,
		Source: booking.SourceRenter, StartAt: startAt, EndAt: endAt,
		Status: booking.StatusPendingApproval, AmountCents: 700,
	}
	_ = br.Create(bPending)

	svc := booking.NewService(
		booking.NewBookingRepository(db), booking.NewPassRepository(db),
		booking.NewVisitorLinkRepository(db), spot.NewSpotRepository(db),
		spot.NewRuleRepository(db), user.NewVehicleRepository(db),
		fn, db, 1000, 30, 24,
	)

	n, err := svc.RunNoShowSweep(now)
	if err != nil {
		t.Fatalf("noshow sweep: %v", err)
	}
	if n != 2 {
		t.Fatalf("handled = %d, want 2", n)
	}

	// confirmed → completed, amount 0, pass revoked
	updB, _ := br.FindByID(b.ID)
	if updB.Status != booking.StatusCompleted {
		t.Fatalf("confirmed noshow status = %s, want completed", updB.Status)
	}
	if updB.AmountCents != 0 {
		t.Fatalf("amount = %d, want 0", updB.AmountCents)
	}
	updP, _ := pr.FindByBooking(b.ID)
	if updP.Status != booking.PassRevoked {
		t.Fatalf("pass status = %s, want revoked", updP.Status)
	}

	// pending_approval → rejected
	updBP, _ := br.FindByID(bPending.ID)
	if updBP.Status != booking.StatusRejected {
		t.Fatalf("pending noshow status = %s, want rejected", updBP.Status)
	}
	if updBP.CancelNote != "审批超时未处理" {
		t.Fatalf("cancel_note = %s", updBP.CancelNote)
	}
}

func TestRunExpirePasses(t *testing.T) {
	db := testsupport.NewDB(t)
	fn := &fakeNotifier{}
	pr := booking.NewPassRepository(db)

	now := time.Now().UTC()
	past := now.Add(-1 * time.Hour)
	pass := &booking.AccessPass{
		BookingID: 99, SpotCode: "S-EXP-01", PlateNo: "京I99999",
		ValidFrom: past.Add(-1 * time.Hour), ValidTo: past,
		PassCode: "exp-pass-code", Status: booking.PassValid,
	}
	_ = pr.Create(pass)

	svc := booking.NewService(
		booking.NewBookingRepository(db), booking.NewPassRepository(db),
		booking.NewVisitorLinkRepository(db), spot.NewSpotRepository(db),
		spot.NewRuleRepository(db), user.NewVehicleRepository(db),
		fn, db, 1000, 30, 24,
	)

	n, err := svc.RunExpirePasses(now)
	if err != nil {
		t.Fatalf("expire passes: %v", err)
	}
	if n != 1 {
		t.Fatalf("handled = %d, want 1", n)
	}

	updP, _ := pr.FindByID(pass.ID)
	if updP.Status != booking.PassExpired {
		t.Fatalf("pass status = %s, want expired", updP.Status)
	}
}

func TestRunReminders(t *testing.T) {
	db := testsupport.NewDB(t)
	fn := &fakeNotifier{}
	ur := user.NewUserRepository(db)
	vr := user.NewVehicleRepository(db)
	sr := spot.NewSpotRepository(db)
	br := booking.NewBookingRepository(db)

	owner := &user.User{Nickname: "ownerRM", Status: user.StatusActive, WechatOpenID: "oid-ownerRM"}
	_ = ur.Create(owner)
	renter := &user.User{Nickname: "renterRM", Status: user.StatusActive, WechatOpenID: "oid-renterRM"}
	_ = ur.Create(renter)
	vehicle := &user.Vehicle{UserID: renter.ID, PlateNo: "京J00001"}
	_ = vr.Create(vehicle)
	sp := &spot.ParkingSpot{Code: "S-RM-01", OwnerUserID: owner.ID, OwnershipStatus: spot.OwnershipConfirmed, Status: spot.SpotActive}
	_ = sr.Create(sp)

	now := time.Now().UTC()
	// end_at is 20 minutes from now — within the 30-minute lead window
	endAt := now.Add(20 * time.Minute)
	startAt := endAt.Add(-2 * time.Hour)
	b := &booking.Booking{
		SpotID: sp.ID, RenterUserID: renter.ID, VehicleID: vehicle.ID,
		Source: booking.SourceRenter, StartAt: startAt, EndAt: endAt,
		Status: booking.StatusInProgress, ReminderSent: false,
	}
	_ = br.Create(b)

	svc := booking.NewService(
		booking.NewBookingRepository(db), booking.NewPassRepository(db),
		booking.NewVisitorLinkRepository(db), spot.NewSpotRepository(db),
		spot.NewRuleRepository(db), user.NewVehicleRepository(db),
		fn, db, 1000, 30, 24,
	)

	n, err := svc.RunReminders(now)
	if err != nil {
		t.Fatalf("reminders: %v", err)
	}
	if n != 1 {
		t.Fatalf("handled = %d, want 1", n)
	}

	updB, _ := br.FindByID(b.ID)
	if !updB.ReminderSent {
		t.Fatal("reminder_sent not set")
	}
	if !fn.has("booking_ending_soon") {
		t.Fatal("expected booking_ending_soon notification")
	}
}

// TestHooksFireOnLifecycle verifies that lifecycle hooks are invoked at the
// correct transitions: OnCompleted (MarkExit), OnOverdue (RunOverdueSweep),
// OnNoShow (RunNoShowSweep for both confirmed and pending_approval bookings).
func TestHooksFireOnLifecycle(t *testing.T) {
	db := testsupport.NewDB(t)
	fn := &fakeNotifier{}

	ur := user.NewUserRepository(db)
	vr := user.NewVehicleRepository(db)
	sr := spot.NewSpotRepository(db)
	rr := spot.NewRuleRepository(db)
	br := booking.NewBookingRepository(db)
	pr := booking.NewPassRepository(db)

	owner := &user.User{Nickname: "ownerHK", Status: user.StatusActive, WechatOpenID: "oid-ownerHK"}
	_ = ur.Create(owner)
	renter := &user.User{Nickname: "renterHK", Status: user.StatusActive, WechatOpenID: "oid-renterHK"}
	_ = ur.Create(renter)
	vehicle := &user.Vehicle{UserID: renter.ID, PlateNo: "京K11111"}
	_ = vr.Create(vehicle)
	sp := &spot.ParkingSpot{
		Code:            "S-HK-01",
		OwnerUserID:     owner.ID,
		OwnershipStatus: spot.OwnershipConfirmed,
		Status:          spot.SpotActive,
	}
	_ = sr.Create(sp)

	startAt := time.Date(2030, 11, 1, 8, 0, 0, 0, time.UTC)
	endAt := time.Date(2030, 11, 1, 20, 0, 0, 0, time.UTC)
	rule := &spot.AvailabilityRule{
		SpotID:     sp.ID,
		Kind:       spot.RuleOneOff,
		StartAt:    &startAt,
		EndAt:      &endAt,
		DealMode:   spot.DealAuto,
		Unit:       spot.UnitHour,
		PriceCents: 500,
		Status:     spot.SpotActive,
	}
	_ = rr.Create(rule)

	svc := booking.NewService(
		booking.NewBookingRepository(db), booking.NewPassRepository(db),
		booking.NewVisitorLinkRepository(db), spot.NewSpotRepository(db),
		spot.NewRuleRepository(db), user.NewVehicleRepository(db),
		fn, db, 1000, 30, 24,
	)

	// --- Hook recording ---
	var completedBookings []booking.Booking
	var overdueBookings []booking.Booking
	var noShowBookings []booking.Booking

	svc.SetHooks(booking.Hooks{
		OnCompleted: func(b booking.Booking) error {
			completedBookings = append(completedBookings, b)
			return nil
		},
		OnOverdue: func(b booking.Booking) error {
			overdueBookings = append(overdueBookings, b)
			return nil
		},
		OnNoShow: func(b booking.Booking) error {
			noShowBookings = append(noShowBookings, b)
			return nil
		},
	})

	// --- Part 1: OnCompleted fires after MarkExit ---
	bkStart := time.Date(2030, 11, 1, 9, 0, 0, 0, time.UTC)
	bkEnd := time.Date(2030, 11, 1, 11, 0, 0, 0, time.UTC)
	createdB, createdPass, err := svc.CreateBooking(renter.ID, sp.ID, vehicle.ID, bkStart, bkEnd)
	if err != nil {
		t.Fatalf("CreateBooking: %v", err)
	}

	_, _, err = svc.MarkEntry(createdPass.PassCode)
	if err != nil {
		t.Fatalf("MarkEntry: %v", err)
	}

	exitedB, _, err := svc.MarkExit(createdPass.PassCode)
	if err != nil {
		t.Fatalf("MarkExit: %v", err)
	}
	_ = exitedB

	if len(completedBookings) != 1 {
		t.Fatalf("OnCompleted fired %d times, want 1", len(completedBookings))
	}
	if completedBookings[0].Status != booking.StatusCompleted {
		t.Fatalf("OnCompleted booking status = %s, want completed", completedBookings[0].Status)
	}
	if completedBookings[0].ID != createdB.ID {
		t.Fatalf("OnCompleted booking ID = %d, want %d", completedBookings[0].ID, createdB.ID)
	}

	// --- Part 2: OnOverdue fires after RunOverdueSweep ---
	now := time.Now().UTC()
	overdueEndAt := now.Add(-30 * time.Minute)
	overdueStartAt := overdueEndAt.Add(-1 * time.Hour)
	overdueB := &booking.Booking{
		SpotID:       sp.ID,
		RenterUserID: renter.ID,
		VehicleID:    vehicle.ID,
		Source:       booking.SourceRenter,
		StartAt:      overdueStartAt,
		EndAt:        overdueEndAt,
		Status:       booking.StatusInProgress,
	}
	_ = br.Create(overdueB)

	n, err := svc.RunOverdueSweep(now)
	if err != nil {
		t.Fatalf("RunOverdueSweep: %v", err)
	}
	if n != 1 {
		t.Fatalf("RunOverdueSweep count = %d, want 1", n)
	}
	if len(overdueBookings) != 1 {
		t.Fatalf("OnOverdue fired %d times, want 1", len(overdueBookings))
	}
	if overdueBookings[0].Status != booking.StatusOverdue {
		t.Fatalf("OnOverdue booking status = %s, want overdue", overdueBookings[0].Status)
	}

	// --- Part 3a: OnNoShow fires for confirmed booking → StatusCompleted ---
	nsEndAt := now.Add(-30 * time.Minute)
	nsStartAt := nsEndAt.Add(-1 * time.Hour)
	confirmedB := &booking.Booking{
		SpotID:       sp.ID,
		RenterUserID: renter.ID,
		VehicleID:    vehicle.ID,
		Source:       booking.SourceRenter,
		StartAt:      nsStartAt,
		EndAt:        nsEndAt,
		Status:       booking.StatusConfirmed,
		AmountCents:  500,
	}
	_ = br.Create(confirmedB)
	// Create a valid pass so the sweep can revoke it
	nsPass := &booking.AccessPass{
		BookingID: confirmedB.ID,
		SpotCode:  "S-HK-01",
		PlateNo:   "京K11111",
		ValidFrom: nsStartAt,
		ValidTo:   nsEndAt,
		PassCode:  "ns-pass-confirmed",
		Status:    booking.PassValid,
	}
	_ = pr.Create(nsPass)

	n, err = svc.RunNoShowSweep(now)
	if err != nil {
		t.Fatalf("RunNoShowSweep (confirmed): %v", err)
	}
	if n != 1 {
		t.Fatalf("RunNoShowSweep count = %d, want 1", n)
	}
	if len(noShowBookings) != 1 {
		t.Fatalf("OnNoShow fired %d times after confirmed sweep, want 1", len(noShowBookings))
	}
	if noShowBookings[0].Status != booking.StatusCompleted {
		t.Fatalf("OnNoShow confirmed booking status = %s, want completed", noShowBookings[0].Status)
	}

	// --- Part 3b: OnNoShow fires for pending_approval booking → StatusRejected ---
	pendingB := &booking.Booking{
		SpotID:       sp.ID,
		RenterUserID: renter.ID,
		VehicleID:    vehicle.ID,
		Source:       booking.SourceRenter,
		StartAt:      nsStartAt,
		EndAt:        nsEndAt,
		Status:       booking.StatusPendingApproval,
		AmountCents:  700,
	}
	_ = br.Create(pendingB)

	n, err = svc.RunNoShowSweep(now)
	if err != nil {
		t.Fatalf("RunNoShowSweep (pending): %v", err)
	}
	if n != 1 {
		t.Fatalf("RunNoShowSweep count = %d, want 1", n)
	}
	if len(noShowBookings) != 2 {
		t.Fatalf("OnNoShow total fires = %d, want 2", len(noShowBookings))
	}
	if noShowBookings[1].Status != booking.StatusRejected {
		t.Fatalf("OnNoShow pending booking status = %s, want rejected", noShowBookings[1].Status)
	}
}
