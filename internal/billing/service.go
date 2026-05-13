package billing

import (
	"bytes"
	"context"
	"encoding/csv"
	"log/slog"
	"strconv"
	"time"

	"github.com/majh/park-link/internal/audit"
	"github.com/majh/park-link/internal/booking"
	"github.com/majh/park-link/internal/spot"
)

// Stats summarises billing activity for a given period.
type Stats struct {
	Period                    string
	TotalRecords              int64
	TotalRenterPayableCents   int64
	TotalOwnerReceivableCents int64
}

// Service orchestrates billing record creation and querying.
type Service struct {
	repo    *BillingRepository
	payment PaymentProvider
	spots   *spot.SpotRepository
	audit   audit.Logger
}

// NewService creates a Service with all required dependencies.
func NewService(repo *BillingRepository, payment PaymentProvider, spots *spot.SpotRepository, auditLog audit.Logger) *Service {
	return &Service{repo: repo, payment: payment, spots: spots, audit: auditLog}
}

// RecordCompletion creates (or idempotently finds) a billing record for a
// completed booking. Visitor bookings (RenterUserID==0) and zero-amount
// bookings are silently ignored.
func (s *Service) RecordCompletion(ctx context.Context, b booking.Booking) error {
	if b.RenterUserID == 0 || b.AmountCents <= 0 {
		return nil
	}
	sp, err := s.spots.FindByID(b.SpotID)
	if err != nil {
		return err
	}
	if sp == nil || sp.OwnerUserID == 0 {
		return nil
	}

	// Prefer ExitedAt for period calculation; fall back to EndAt.
	var periodTime time.Time
	if b.ExitedAt != nil {
		periodTime = b.ExitedAt.UTC()
	} else {
		periodTime = b.EndAt.UTC()
	}
	period := periodTime.Format("2006-01")

	_, err = s.payment.Charge(ctx, ChargeRequest{
		BookingID:    b.ID,
		RenterUserID: b.RenterUserID,
		OwnerUserID:  sp.OwnerUserID,
		AmountCents:  b.AmountCents,
		Period:       period,
	})
	return err
}

// ListByOwner returns billing records for the given owner.
func (s *Service) ListByOwner(ownerUserID uint, period string) ([]BillingRecord, error) {
	return s.repo.ListByOwner(ownerUserID, period, 200)
}

// ListByRenter returns billing records for the given renter.
func (s *Service) ListByRenter(renterUserID uint, period string) ([]BillingRecord, error) {
	return s.repo.ListByRenter(renterUserID, period, 200)
}

// ListByPeriod returns all billing records for the given period.
func (s *Service) ListByPeriod(period string) ([]BillingRecord, error) {
	return s.repo.ListByPeriod(period, 10000)
}

// MonthlySummary returns aggregate statistics for the given billing period.
func (s *Service) MonthlySummary(period string) (Stats, error) {
	total, renterPayable, ownerReceivable, err := s.repo.MonthlySummary(period)
	if err != nil {
		return Stats{}, err
	}
	return Stats{
		Period:                    period,
		TotalRecords:              total,
		TotalRenterPayableCents:   renterPayable,
		TotalOwnerReceivableCents: ownerReceivable,
	}, nil
}

// Export generates a CSV byte slice for all billing records in the given period,
// writes an audit log entry, and returns (bytes, filename, error).
func (s *Service) Export(ctx context.Context, adminID uint, period string) ([]byte, string, error) {
	records, err := s.ListByPeriod(period)
	if err != nil {
		return nil, "", err
	}

	var buf bytes.Buffer
	w := csv.NewWriter(&buf)

	// Header row.
	if err := w.Write([]string{"booking_id", "renter_user_id", "owner_user_id", "amount_cents", "period", "created_at"}); err != nil {
		return nil, "", err
	}
	for _, r := range records {
		if err := w.Write([]string{
			strconv.FormatUint(uint64(r.BookingID), 10),
			strconv.FormatUint(uint64(r.RenterUserID), 10),
			strconv.FormatUint(uint64(r.OwnerUserID), 10),
			strconv.FormatInt(r.AmountCents, 10),
			r.Period,
			r.CreatedAt.UTC().Format(time.RFC3339),
		}); err != nil {
			return nil, "", err
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return nil, "", err
	}

	// Best-effort audit log.
	if err := s.audit.Log(ctx, adminID, "billing.export", "period", 0, period); err != nil {
		slog.Default().Error("billing export audit log failed", "err", err)
	}

	filename := "billing_" + period + ".csv"
	return buf.Bytes(), filename, nil
}
