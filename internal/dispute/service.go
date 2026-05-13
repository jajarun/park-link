package dispute

import (
	"context"
	"sort"
	"time"

	"gorm.io/gorm"

	"github.com/majh/park-link/internal/audit"
	"github.com/majh/park-link/internal/booking"
	"github.com/majh/park-link/internal/platform/httpx"
	"github.com/majh/park-link/internal/spot"
)

// Service provides business logic for disputes.
type Service struct {
	disputes *DisputeRepository
	bookings *booking.BookingRepository
	spots    *spot.SpotRepository
	audit    audit.Logger
	db       *gorm.DB
}

// NewService constructs a Service.
func NewService(
	disputes *DisputeRepository,
	bookings *booking.BookingRepository,
	spots *spot.SpotRepository,
	auditLog audit.Logger,
	db *gorm.DB,
) *Service {
	return &Service{
		disputes: disputes,
		bookings: bookings,
		spots:    spots,
		audit:    auditLog,
		db:       db,
	}
}

// Create creates a new dispute for the given booking.
// The actor must be the renter or the spot owner for that booking.
func (s *Service) Create(ctx context.Context, actorUserID, bookingID uint, description string) (*Dispute, error) {
	if description == "" {
		return nil, httpx.BadRequest("invalid_description", "description is required")
	}

	b, err := s.bookings.FindByID(bookingID)
	if err != nil {
		return nil, err
	}
	if b == nil {
		return nil, httpx.NotFound("booking_not_found", "booking not found")
	}

	sp, err := s.spots.FindByID(b.SpotID)
	if err != nil {
		return nil, err
	}

	isRenter := b.RenterUserID == actorUserID
	isOwner := sp != nil && sp.OwnerUserID == actorUserID
	if !isRenter && !isOwner {
		return nil, httpx.Forbidden("not_party_to_booking", "you are not a party to this booking")
	}

	d := &Dispute{
		InitiatorUserID: actorUserID,
		BookingID:       bookingID,
		Description:     description,
		Status:          StatusOpen,
	}
	if err := s.disputes.Create(d); err != nil {
		return nil, err
	}
	return d, nil
}

// ListMine returns disputes where the user is either the initiator or the spot owner
// of the booking. Results are deduplicated and sorted by ID desc, truncated to 200.
func (s *Service) ListMine(ctx context.Context, userID uint) ([]Dispute, error) {
	byInitiator, err := s.disputes.ListByInitiator(userID, "", 100)
	if err != nil {
		return nil, err
	}
	byOwner, err := s.disputes.ListByOwner(userID, "", 100)
	if err != nil {
		return nil, err
	}

	// Deduplicate by ID.
	seen := make(map[uint]struct{})
	combined := make([]Dispute, 0, len(byInitiator)+len(byOwner))
	for _, d := range byInitiator {
		if _, ok := seen[d.ID]; !ok {
			seen[d.ID] = struct{}{}
			combined = append(combined, d)
		}
	}
	for _, d := range byOwner {
		if _, ok := seen[d.ID]; !ok {
			seen[d.ID] = struct{}{}
			combined = append(combined, d)
		}
	}

	// Sort by ID desc.
	sort.Slice(combined, func(i, j int) bool { return combined[i].ID > combined[j].ID })

	// Truncate to 200.
	if len(combined) > 200 {
		combined = combined[:200]
	}
	return combined, nil
}

// SearchAdmin returns disputes optionally filtered by status (admin use).
func (s *Service) SearchAdmin(ctx context.Context, status string, limit int) ([]Dispute, error) {
	return s.disputes.Search(status, limit)
}

// Process transitions a dispute from open to processing and records the handler.
func (s *Service) Process(ctx context.Context, adminID, disputeID uint) (*Dispute, error) {
	d, err := s.disputes.FindByID(disputeID)
	if err != nil {
		return nil, err
	}
	if d == nil {
		return nil, httpx.NotFound("dispute_not_found", "dispute not found")
	}
	if d.Status != StatusOpen {
		return nil, httpx.Conflict("not_open", "dispute is not open")
	}

	d.Status = StatusProcessing
	d.HandlerUserID = adminID
	if err := s.disputes.Update(d); err != nil {
		return nil, err
	}

	// Best-effort audit log.
	_ = s.audit.Log(ctx, adminID, "dispute.process", "dispute", disputeID, "")
	return d, nil
}

// Resolve transitions a dispute from open or processing to resolved.
func (s *Service) Resolve(ctx context.Context, adminID, disputeID uint, resolution string) (*Dispute, error) {
	d, err := s.disputes.FindByID(disputeID)
	if err != nil {
		return nil, err
	}
	if d == nil {
		return nil, httpx.NotFound("dispute_not_found", "dispute not found")
	}
	if d.Status != StatusOpen && d.Status != StatusProcessing {
		return nil, httpx.Conflict("not_resolvable", "dispute cannot be resolved in its current state")
	}

	now := time.Now().UTC()
	d.Status = StatusResolved
	d.HandlerUserID = adminID
	d.Resolution = resolution
	d.ResolvedAt = &now
	if err := s.disputes.Update(d); err != nil {
		return nil, err
	}

	// Best-effort audit log.
	_ = s.audit.Log(ctx, adminID, "dispute.resolve", "dispute", disputeID, resolution)
	return d, nil
}
