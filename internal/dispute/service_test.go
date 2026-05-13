package dispute_test

import (
	"context"
	"testing"
	"time"

	"github.com/majh/park-link/internal/audit"
	"github.com/majh/park-link/internal/booking"
	"github.com/majh/park-link/internal/dispute"
	"github.com/majh/park-link/internal/platform/httpx"
	"github.com/majh/park-link/internal/spot"
	"github.com/majh/park-link/internal/testsupport"
	"github.com/majh/park-link/internal/user"
)

func newServiceWithDBLogger(t *testing.T) (*dispute.Service, *dispute.DisputeRepository, *booking.BookingRepository, *spot.SpotRepository, *user.UserRepository, *audit.AuditRepository) { //nolint
	t.Helper()
	db := testsupport.NewDB(t)
	disputeRepo := dispute.NewDisputeRepository(db)
	bookingRepo := booking.NewBookingRepository(db)
	spotRepo := spot.NewSpotRepository(db)
	auditLog := audit.NewDBLogger(db)
	svc := dispute.NewService(disputeRepo, bookingRepo, spotRepo, auditLog, db)
	auditRepo := audit.NewAuditRepository(db)
	return svc, disputeRepo, bookingRepo, spotRepo, user.NewUserRepository(db), auditRepo
}

// mkUser creates a simple user for testing.
func mkUser(t *testing.T, userRepo *user.UserRepository, openID string) *user.User {
	t.Helper()
	u := &user.User{
		WechatOpenID: openID,
		Nickname:     openID,
		Status:       user.StatusActive,
		CreditScore:  100,
	}
	if err := userRepo.Create(u); err != nil {
		t.Fatalf("mkUser %q: %v", openID, err)
	}
	return u
}

// mkSpot creates a parking spot owned by ownerID.
func mkSpot(t *testing.T, spotRepo *spot.SpotRepository, ownerID uint, code string) *spot.ParkingSpot {
	t.Helper()
	sp := &spot.ParkingSpot{
		Code:            code,
		OwnerUserID:     ownerID,
		OwnershipStatus: spot.OwnershipConfirmed,
		Status:          spot.SpotActive,
	}
	if err := spotRepo.Create(sp); err != nil {
		t.Fatalf("mkSpot %q: %v", code, err)
	}
	return sp
}

// mkBooking creates a booking in the DB and returns it.
func mkBooking(t *testing.T, bookingRepo *booking.BookingRepository, spotID, renterUserID uint) *booking.Booking {
	t.Helper()
	now := time.Now().UTC()
	b := &booking.Booking{
		SpotID:       spotID,
		RenterUserID: renterUserID,
		Status:       booking.StatusConfirmed,
		StartAt:      now,
		EndAt:        now.Add(time.Hour),
		AmountCents:  1000,
		Source:       booking.SourceRenter,
	}
	if err := bookingRepo.Create(b); err != nil {
		t.Fatalf("mkBooking: %v", err)
	}
	return b
}

// --- tests ---

func TestDispute_CreatePermission(t *testing.T) {
	db := testsupport.NewDB(t)
	disputeRepo := dispute.NewDisputeRepository(db)
	bookingRepo := booking.NewBookingRepository(db)
	spotRepo := spot.NewSpotRepository(db)
	userRepo := user.NewUserRepository(db)
	svc := dispute.NewService(disputeRepo, bookingRepo, spotRepo, audit.NewNoopLogger(), db)

	ctx := context.Background()

	renter := mkUser(t, userRepo, "renter-1")
	owner := mkUser(t, userRepo, "owner-1")
	third := mkUser(t, userRepo, "third-1")
	sp := mkSpot(t, spotRepo, owner.ID, "S001")
	b := mkBooking(t, bookingRepo, sp.ID, renter.ID)

	// Renter can create a dispute.
	d1, err := svc.Create(ctx, renter.ID, b.ID, "renter complaint")
	if err != nil {
		t.Fatalf("renter Create: %v", err)
	}
	if d1.Status != dispute.StatusOpen {
		t.Errorf("status = %q, want open", d1.Status)
	}
	if d1.InitiatorUserID != renter.ID {
		t.Errorf("InitiatorUserID = %d, want %d", d1.InitiatorUserID, renter.ID)
	}

	// Owner can create a dispute (on same booking).
	d2, err := svc.Create(ctx, owner.ID, b.ID, "owner complaint")
	if err != nil {
		t.Fatalf("owner Create: %v", err)
	}
	if d2.InitiatorUserID != owner.ID {
		t.Errorf("owner InitiatorUserID = %d, want %d", d2.InitiatorUserID, owner.ID)
	}

	// Third party is forbidden.
	_, err = svc.Create(ctx, third.ID, b.ID, "third complaint")
	if err == nil {
		t.Fatal("expected error for third party, got nil")
	}
	apiErr, ok := err.(*httpx.APIError)
	if !ok {
		t.Fatalf("expected *httpx.APIError, got %T: %v", err, err)
	}
	if apiErr.Code != "not_party_to_booking" {
		t.Errorf("code = %q, want not_party_to_booking", apiErr.Code)
	}

	// Empty description returns BadRequest.
	_, err = svc.Create(ctx, renter.ID, b.ID, "")
	if err == nil {
		t.Fatal("expected error for empty description, got nil")
	}
	apiErr2, ok2 := err.(*httpx.APIError)
	if !ok2 {
		t.Fatalf("expected *httpx.APIError for empty description, got %T: %v", err, err)
	}
	if apiErr2.Code != "invalid_description" {
		t.Errorf("code = %q, want invalid_description", apiErr2.Code)
	}

	// Non-existent booking returns NotFound.
	_, err = svc.Create(ctx, renter.ID, 999999, "some desc")
	if err == nil {
		t.Fatal("expected error for nonexistent booking, got nil")
	}
	apiErr3, ok3 := err.(*httpx.APIError)
	if !ok3 {
		t.Fatalf("expected *httpx.APIError for missing booking, got %T: %v", err, err)
	}
	if apiErr3.Code != "booking_not_found" {
		t.Errorf("code = %q, want booking_not_found", apiErr3.Code)
	}
}

func TestDispute_ListMine(t *testing.T) {
	db := testsupport.NewDB(t)
	disputeRepo := dispute.NewDisputeRepository(db)
	bookingRepo := booking.NewBookingRepository(db)
	spotRepo := spot.NewSpotRepository(db)
	userRepo := user.NewUserRepository(db)
	svc := dispute.NewService(disputeRepo, bookingRepo, spotRepo, audit.NewNoopLogger(), db)

	ctx := context.Background()

	renter := mkUser(t, userRepo, "renter-2")
	owner := mkUser(t, userRepo, "owner-2")
	other := mkUser(t, userRepo, "other-2")
	sp := mkSpot(t, spotRepo, owner.ID, "S002")

	// Booking 1 by renter
	b1 := mkBooking(t, bookingRepo, sp.ID, renter.ID)
	// Booking 2 by other user on same spot
	b2 := mkBooking(t, bookingRepo, sp.ID, other.ID)

	// Renter opens a dispute on b1 — appears in renter's list.
	_, err := svc.Create(ctx, renter.ID, b1.ID, "renter complaint on b1")
	if err != nil {
		t.Fatalf("Create dispute for renter: %v", err)
	}

	// Other user opens a dispute on b2 — owner should see it in their ListMine.
	_, err = svc.Create(ctx, other.ID, b2.ID, "other complaint on b2")
	if err != nil {
		t.Fatalf("Create dispute for other on b2: %v", err)
	}

	// Renter's list: only b1-related dispute (they are initiator).
	renterList, err := svc.ListMine(ctx, renter.ID)
	if err != nil {
		t.Fatalf("ListMine renter: %v", err)
	}
	if len(renterList) != 1 {
		t.Errorf("renter ListMine len = %d, want 1", len(renterList))
	}

	// Owner's list: both disputes — one on b1 (owner's spot), one on b2 (owner's spot).
	ownerList, err := svc.ListMine(ctx, owner.ID)
	if err != nil {
		t.Fatalf("ListMine owner: %v", err)
	}
	// Owner is owner of the spot for both bookings, so both disputes should appear.
	if len(ownerList) != 2 {
		t.Errorf("owner ListMine len = %d, want 2", len(ownerList))
	}

	// Owner also created a dispute themselves, that would be deduplicated if counted twice.
	// Let's create a dispute where owner IS the initiator on b1.
	_, err = svc.Create(ctx, owner.ID, b1.ID, "owner complaint on b1")
	if err != nil {
		t.Fatalf("owner Create: %v", err)
	}

	// Owner list now has 3 unique disputes (b2-other, b1-renter, b1-owner).
	ownerList2, err := svc.ListMine(ctx, owner.ID)
	if err != nil {
		t.Fatalf("ListMine owner after own dispute: %v", err)
	}
	if len(ownerList2) != 3 {
		t.Errorf("owner ListMine len = %d, want 3", len(ownerList2))
	}

	// Verify sorted by ID desc (first element has highest ID).
	for i := 1; i < len(ownerList2); i++ {
		if ownerList2[i-1].ID < ownerList2[i].ID {
			t.Errorf("disputes not sorted by ID desc: [%d].ID=%d < [%d].ID=%d", i-1, ownerList2[i-1].ID, i, ownerList2[i].ID)
		}
	}
}

func TestDispute_ProcessAndResolve(t *testing.T) {
	svc, _, bookingRepo, spotRepo, userRepo, auditRepo := newServiceWithDBLogger(t)

	ctx := context.Background()

	renter := mkUser(t, userRepo, "renter-3")
	owner := mkUser(t, userRepo, "owner-3")
	admin := mkUser(t, userRepo, "admin-3")
	sp := mkSpot(t, spotRepo, owner.ID, "S003")
	b := mkBooking(t, bookingRepo, sp.ID, renter.ID)

	// Create a dispute.
	d, err := svc.Create(ctx, renter.ID, b.ID, "renter complaint")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if d.Status != dispute.StatusOpen {
		t.Errorf("status after create = %q, want open", d.Status)
	}

	// Process the dispute.
	d2, err := svc.Process(ctx, admin.ID, d.ID)
	if err != nil {
		t.Fatalf("Process: %v", err)
	}
	if d2.Status != dispute.StatusProcessing {
		t.Errorf("status after process = %q, want processing", d2.Status)
	}
	if d2.HandlerUserID != admin.ID {
		t.Errorf("HandlerUserID = %d, want %d", d2.HandlerUserID, admin.ID)
	}

	// Re-process an already-processing dispute → Conflict.
	_, err = svc.Process(ctx, admin.ID, d.ID)
	if err == nil {
		t.Fatal("expected error re-processing, got nil")
	}
	apiErr, ok := err.(*httpx.APIError)
	if !ok || apiErr.Code != "not_open" {
		t.Errorf("expected not_open conflict, got %v", err)
	}

	// Resolve the dispute.
	d3, err := svc.Resolve(ctx, admin.ID, d.ID, "resolved in favour of renter")
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if d3.Status != dispute.StatusResolved {
		t.Errorf("status after resolve = %q, want resolved", d3.Status)
	}
	if d3.Resolution != "resolved in favour of renter" {
		t.Errorf("Resolution = %q, want %q", d3.Resolution, "resolved in favour of renter")
	}
	if d3.ResolvedAt == nil {
		t.Error("ResolvedAt should not be nil after resolve")
	}
	if d3.HandlerUserID != admin.ID {
		t.Errorf("HandlerUserID = %d, want %d", d3.HandlerUserID, admin.ID)
	}

	// Resolve again → Conflict.
	_, err = svc.Resolve(ctx, admin.ID, d.ID, "again")
	if err == nil {
		t.Fatal("expected error re-resolving, got nil")
	}
	apiErr2, ok2 := err.(*httpx.APIError)
	if !ok2 || apiErr2.Code != "not_resolvable" {
		t.Errorf("expected not_resolvable conflict, got %v", err)
	}

	// Verify audit records exist for dispute.process and dispute.resolve.
	processLogs, err := auditRepo.Search("dispute.process", "dispute", 0, d.ID, 10)
	if err != nil {
		t.Fatalf("Search audit for dispute.process: %v", err)
	}
	if len(processLogs) != 1 {
		t.Errorf("expected 1 audit log for dispute.process, got %d", len(processLogs))
	}

	resolveLogs, err := auditRepo.Search("dispute.resolve", "dispute", 0, d.ID, 10)
	if err != nil {
		t.Fatalf("Search audit for dispute.resolve: %v", err)
	}
	if len(resolveLogs) != 1 {
		t.Errorf("expected 1 audit log for dispute.resolve, got %d", len(resolveLogs))
	}
	if resolveLogs[0].Detail != "resolved in favour of renter" {
		t.Errorf("audit detail = %q, want %q", resolveLogs[0].Detail, "resolved in favour of renter")
	}
}

func TestDispute_ProcessOpenThenResolve(t *testing.T) {
	// Test: resolve from "open" (skip processing) → should succeed.
	db := testsupport.NewDB(t)
	disputeRepo := dispute.NewDisputeRepository(db)
	bookingRepo := booking.NewBookingRepository(db)
	spotRepo := spot.NewSpotRepository(db)
	userRepo := user.NewUserRepository(db)
	svc := dispute.NewService(disputeRepo, bookingRepo, spotRepo, audit.NewNoopLogger(), db)

	ctx := context.Background()

	renter := mkUser(t, userRepo, "renter-4")
	owner := mkUser(t, userRepo, "owner-4")
	admin := mkUser(t, userRepo, "admin-4")
	sp := mkSpot(t, spotRepo, owner.ID, "S004")
	b := mkBooking(t, bookingRepo, sp.ID, renter.ID)

	d, _ := svc.Create(ctx, renter.ID, b.ID, "desc")

	// Resolve directly from open (without processing first).
	d2, err := svc.Resolve(ctx, admin.ID, d.ID, "direct resolution")
	if err != nil {
		t.Fatalf("Resolve from open: %v", err)
	}
	if d2.Status != dispute.StatusResolved {
		t.Errorf("status = %q, want resolved", d2.Status)
	}
}
