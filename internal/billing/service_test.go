package billing_test

import (
	"bytes"
	"context"
	"encoding/csv"
	"strings"
	"testing"
	"time"

	"github.com/majh/park-link/internal/audit"
	"github.com/majh/park-link/internal/billing"
	"github.com/majh/park-link/internal/booking"
	"github.com/majh/park-link/internal/spot"
	"github.com/majh/park-link/internal/testsupport"
	"github.com/majh/park-link/internal/user"
)

// --- helpers ---

func newService(t *testing.T) (*billing.Service, *billing.BillingRepository, *spot.SpotRepository, *user.UserRepository) {
	t.Helper()
	db := testsupport.NewDB(t)
	repo := billing.NewBillingRepository(db)
	payment := billing.NewAccountingPayment(repo)
	spotRepo := spot.NewSpotRepository(db)
	svc := billing.NewService(repo, payment, spotRepo, audit.NewNoopLogger())
	return svc, repo, spotRepo, user.NewUserRepository(db)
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

// mkSpot creates a spot owned by the given user.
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

// mkBooking returns a minimal Booking struct (not persisted — only fields needed by billing).
func mkBooking(spotID, renterUserID uint, amountCents int64, exitedAt *time.Time) booking.Booking {
	endAt := time.Date(2025, 3, 15, 10, 0, 0, 0, time.UTC)
	return booking.Booking{
		ID:           0, // will be set by caller
		SpotID:       spotID,
		RenterUserID: renterUserID,
		AmountCents:  amountCents,
		EndAt:        endAt,
		ExitedAt:     exitedAt,
		Status:       booking.StatusCompleted,
	}
}

// --- tests ---

func TestRecordCompletion_WritesExpectedFields(t *testing.T) {
	svc, repo, spotRepo, userRepo := newService(t)
	ctx := context.Background()

	owner := mkUser(t, userRepo, "owner-1")
	renter := mkUser(t, userRepo, "renter-1")
	sp := mkSpot(t, spotRepo, owner.ID, "A001")

	b := mkBooking(sp.ID, renter.ID, 5000, nil)
	b.ID = 101

	if err := svc.RecordCompletion(ctx, b); err != nil {
		t.Fatalf("RecordCompletion: %v", err)
	}

	rec, err := repo.FindByBookingID(101)
	if err != nil {
		t.Fatalf("FindByBookingID: %v", err)
	}
	if rec == nil {
		t.Fatal("expected billing record, got nil")
	}
	if rec.RenterPayableCents != 5000 {
		t.Errorf("RenterPayableCents = %d, want 5000", rec.RenterPayableCents)
	}
	if rec.OwnerReceivableCents != 5000 {
		t.Errorf("OwnerReceivableCents = %d, want 5000", rec.OwnerReceivableCents)
	}
	if rec.AmountCents != 5000 {
		t.Errorf("AmountCents = %d, want 5000", rec.AmountCents)
	}
	// Period should be derived from EndAt (2025-03-15) because ExitedAt is nil.
	if rec.Period != "2025-03" {
		t.Errorf("Period = %q, want 2025-03", rec.Period)
	}
	if rec.RenterUserID != renter.ID {
		t.Errorf("RenterUserID = %d, want %d", rec.RenterUserID, renter.ID)
	}
	if rec.OwnerUserID != owner.ID {
		t.Errorf("OwnerUserID = %d, want %d", rec.OwnerUserID, owner.ID)
	}
}

func TestRecordCompletion_PeriodFromExitedAt(t *testing.T) {
	svc, repo, spotRepo, userRepo := newService(t)
	ctx := context.Background()

	owner := mkUser(t, userRepo, "owner-2")
	renter := mkUser(t, userRepo, "renter-2")
	sp := mkSpot(t, spotRepo, owner.ID, "A002")

	exitedAt := time.Date(2025, 4, 5, 8, 0, 0, 0, time.UTC)
	b := mkBooking(sp.ID, renter.ID, 3000, &exitedAt)
	b.ID = 202

	if err := svc.RecordCompletion(ctx, b); err != nil {
		t.Fatalf("RecordCompletion: %v", err)
	}

	rec, err := repo.FindByBookingID(202)
	if err != nil {
		t.Fatalf("FindByBookingID: %v", err)
	}
	if rec == nil {
		t.Fatal("expected billing record, got nil")
	}
	// ExitedAt is in April → period should be 2025-04.
	if rec.Period != "2025-04" {
		t.Errorf("Period = %q, want 2025-04", rec.Period)
	}
}

func TestRecordCompletion_Idempotent(t *testing.T) {
	svc, repo, spotRepo, userRepo := newService(t)
	ctx := context.Background()

	owner := mkUser(t, userRepo, "owner-3")
	renter := mkUser(t, userRepo, "renter-3")
	sp := mkSpot(t, spotRepo, owner.ID, "A003")

	b := mkBooking(sp.ID, renter.ID, 1000, nil)
	b.ID = 303

	// Call twice; only one record should exist.
	if err := svc.RecordCompletion(ctx, b); err != nil {
		t.Fatalf("first RecordCompletion: %v", err)
	}
	if err := svc.RecordCompletion(ctx, b); err != nil {
		t.Fatalf("second RecordCompletion: %v", err)
	}

	recs, err := repo.ListByRenter(renter.ID, "", 10)
	if err != nil {
		t.Fatalf("ListByRenter: %v", err)
	}
	if len(recs) != 1 {
		t.Errorf("expected 1 billing record after idempotent calls, got %d", len(recs))
	}
}

func TestRecordCompletion_VisitorBooking_NoRecord(t *testing.T) {
	svc, repo, spotRepo, userRepo := newService(t)
	ctx := context.Background()

	owner := mkUser(t, userRepo, "owner-4")
	sp := mkSpot(t, spotRepo, owner.ID, "A004")

	// Visitor booking: RenterUserID == 0.
	b := mkBooking(sp.ID, 0, 2000, nil)
	b.ID = 404

	if err := svc.RecordCompletion(ctx, b); err != nil {
		t.Fatalf("RecordCompletion: %v", err)
	}

	rec, err := repo.FindByBookingID(404)
	if err != nil {
		t.Fatalf("FindByBookingID: %v", err)
	}
	if rec != nil {
		t.Errorf("expected no billing record for visitor booking, got %+v", rec)
	}
}

func TestRecordCompletion_ZeroAmount_NoRecord(t *testing.T) {
	svc, repo, spotRepo, userRepo := newService(t)
	ctx := context.Background()

	owner := mkUser(t, userRepo, "owner-5")
	renter := mkUser(t, userRepo, "renter-5")
	sp := mkSpot(t, spotRepo, owner.ID, "A005")

	b := mkBooking(sp.ID, renter.ID, 0, nil)
	b.ID = 505

	if err := svc.RecordCompletion(ctx, b); err != nil {
		t.Fatalf("RecordCompletion: %v", err)
	}

	rec, err := repo.FindByBookingID(505)
	if err != nil {
		t.Fatalf("FindByBookingID: %v", err)
	}
	if rec != nil {
		t.Errorf("expected no billing record for zero-amount booking, got %+v", rec)
	}
}

func TestMonthlySummary_Aggregates(t *testing.T) {
	svc, repo, _, _ := newService(t)

	// Insert records directly via the repo.
	recs := []billing.BillingRecord{
		{BookingID: 1, RenterUserID: 10, OwnerUserID: 20, RenterPayableCents: 1000, OwnerReceivableCents: 1000, AmountCents: 1000, Period: "2025-05"},
		{BookingID: 2, RenterUserID: 10, OwnerUserID: 20, RenterPayableCents: 2000, OwnerReceivableCents: 2000, AmountCents: 2000, Period: "2025-05"},
		{BookingID: 3, RenterUserID: 11, OwnerUserID: 21, RenterPayableCents: 500, OwnerReceivableCents: 500, AmountCents: 500, Period: "2025-06"},
	}
	for i := range recs {
		if err := repo.Create(&recs[i]); err != nil {
			t.Fatalf("Create record %d: %v", i, err)
		}
	}

	stats, err := svc.MonthlySummary("2025-05")
	if err != nil {
		t.Fatalf("MonthlySummary: %v", err)
	}
	if stats.TotalRecords != 2 {
		t.Errorf("TotalRecords = %d, want 2", stats.TotalRecords)
	}
	if stats.TotalRenterPayableCents != 3000 {
		t.Errorf("TotalRenterPayableCents = %d, want 3000", stats.TotalRenterPayableCents)
	}
	if stats.TotalOwnerReceivableCents != 3000 {
		t.Errorf("TotalOwnerReceivableCents = %d, want 3000", stats.TotalOwnerReceivableCents)
	}
	if stats.Period != "2025-05" {
		t.Errorf("Period = %q, want 2025-05", stats.Period)
	}
}

func TestExport_ProducesCSV(t *testing.T) {
	svc, repo, _, _ := newService(t)
	ctx := context.Background()

	// Insert a few records.
	recs := []billing.BillingRecord{
		{BookingID: 10, RenterUserID: 1, OwnerUserID: 2, RenterPayableCents: 1500, OwnerReceivableCents: 1500, AmountCents: 1500, Period: "2025-07"},
		{BookingID: 11, RenterUserID: 1, OwnerUserID: 2, RenterPayableCents: 2500, OwnerReceivableCents: 2500, AmountCents: 2500, Period: "2025-07"},
	}
	for i := range recs {
		if err := repo.Create(&recs[i]); err != nil {
			t.Fatalf("Create record: %v", err)
		}
	}

	data, filename, err := svc.Export(ctx, 99, "2025-07")
	if err != nil {
		t.Fatalf("Export: %v", err)
	}
	if len(data) == 0 {
		t.Fatal("expected non-empty CSV bytes")
	}
	if filename != "billing_2025-07.csv" {
		t.Errorf("filename = %q, want billing_2025-07.csv", filename)
	}

	// Parse the CSV and verify header and row count.
	r := csv.NewReader(bytes.NewReader(data))
	rows, err := r.ReadAll()
	if err != nil {
		t.Fatalf("parse CSV: %v", err)
	}
	// 1 header + 2 data rows.
	if len(rows) != 3 {
		t.Errorf("CSV rows = %d, want 3", len(rows))
	}
	header := rows[0]
	wantHeader := []string{"booking_id", "renter_user_id", "owner_user_id", "amount_cents", "period", "created_at"}
	for i, col := range wantHeader {
		if i >= len(header) || header[i] != col {
			t.Errorf("header[%d] = %q, want %q", i, header[i], col)
		}
	}
	// Verify at least one data row has the expected booking_id.
	found := false
	for _, row := range rows[1:] {
		if len(row) > 0 && strings.Contains(row[0], "10") {
			found = true
		}
	}
	if !found {
		t.Error("expected a row with booking_id 10 in CSV output")
	}
}

func TestExportNotCappedAt100(t *testing.T) {
	svc, repo, _, _ := newService(t)
	ctx := context.Background()

	const n = 110
	for i := 1; i <= n; i++ {
		rec := billing.BillingRecord{
			BookingID:            uint(i),
			RenterUserID:         1,
			OwnerUserID:          2,
			RenterPayableCents:   100,
			OwnerReceivableCents: 100,
			AmountCents:          100,
			Period:               "2026-06",
		}
		if err := repo.Create(&rec); err != nil {
			t.Fatalf("Create record %d: %v", i, err)
		}
	}

	out, err := svc.ListByPeriod("2026-06")
	if err != nil {
		t.Fatalf("ListByPeriod: %v", err)
	}
	if len(out) <= 100 {
		t.Errorf("ListByPeriod returned %d records, want > 100 (cap was not lifted)", len(out))
	}

	data, _, err := svc.Export(ctx, 1, "2026-06")
	if err != nil {
		t.Fatalf("Export: %v", err)
	}
	// Count newline-terminated rows (header + data rows).
	rowCount := strings.Count(string(data), "\n")
	wantRows := len(out) + 1 // header + N data rows
	if rowCount != wantRows {
		t.Errorf("CSV has %d newline-terminated rows, want %d (header + %d data rows)", rowCount, wantRows, len(out))
	}
}

// --- audit log test ---

// fakeAuditLogger records calls to Log.
type fakeAuditLogger struct {
	calls []string // each entry is the "action" logged
}

func (f *fakeAuditLogger) Log(_ context.Context, _ uint, action, _ string, _ uint, _ string) error {
	f.calls = append(f.calls, action)
	return nil
}

func TestExport_WritesAuditLog(t *testing.T) {
	db := testsupport.NewDB(t)
	repo := billing.NewBillingRepository(db)
	payment := billing.NewAccountingPayment(repo)
	spotRepo := spot.NewSpotRepository(db)
	fakeLog := &fakeAuditLogger{}
	svc := billing.NewService(repo, payment, spotRepo, fakeLog)

	// Insert one record.
	rec := billing.BillingRecord{
		BookingID: 77, RenterUserID: 1, OwnerUserID: 2,
		RenterPayableCents: 100, OwnerReceivableCents: 100, AmountCents: 100, Period: "2025-08",
	}
	if err := repo.Create(&rec); err != nil {
		t.Fatalf("Create: %v", err)
	}

	_, _, err := svc.Export(context.Background(), 1, "2025-08")
	if err != nil {
		t.Fatalf("Export: %v", err)
	}

	if len(fakeLog.calls) != 1 || fakeLog.calls[0] != "billing.export" {
		t.Errorf("expected audit log with action billing.export, got %v", fakeLog.calls)
	}
}
