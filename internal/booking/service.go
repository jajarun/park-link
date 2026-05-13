package booking

import (
	"context"
	"log/slog"
	"strconv"
	"time"

	"gorm.io/gorm"

	"github.com/majh/park-link/internal/platform/httpx"
	"github.com/majh/park-link/internal/platform/notify"
	"github.com/majh/park-link/internal/spot"
	"github.com/majh/park-link/internal/user"
)

// Hooks holds optional lifecycle callbacks invoked after successful DB transitions.
// Each hook receives a copy of the updated Booking. Hook errors are logged but
// do not roll back the underlying business operation.
type Hooks struct {
	OnCompleted func(b Booking) error
	OnOverdue   func(b Booking) error
	OnNoShow    func(b Booking) error
}

// Service implements the booking domain logic.
type Service struct {
	bookings *BookingRepository
	passes   *PassRepository
	links    *VisitorLinkRepository
	spots    *spot.SpotRepository
	rules    *spot.RuleRepository
	vehicles *user.VehicleRepository
	notifier notify.Notifier
	db       *gorm.DB
	hooks    Hooks

	overdueRate             int64 // cents per hour
	reminderLeadMinutes     int
	visitorLinkDefaultHours int
}

// NewService constructs the booking Service.
func NewService(
	bookings *BookingRepository,
	passes *PassRepository,
	links *VisitorLinkRepository,
	spots *spot.SpotRepository,
	rules *spot.RuleRepository,
	vehicles *user.VehicleRepository,
	notifier notify.Notifier,
	db *gorm.DB,
	overdueRatePerHourCents int64,
	reminderLeadMinutes int,
	visitorLinkDefaultHours int,
) *Service {
	return &Service{
		bookings:                bookings,
		passes:                  passes,
		links:                   links,
		spots:                   spots,
		rules:                   rules,
		vehicles:                vehicles,
		notifier:                notifier,
		db:                      db,
		overdueRate:             overdueRatePerHourCents,
		reminderLeadMinutes:     reminderLeadMinutes,
		visitorLinkDefaultHours: visitorLinkDefaultHours,
	}
}

// SetHooks replaces the lifecycle hooks on this service. Call before any
// bookings are processed; not safe for concurrent use.
func (s *Service) SetHooks(h Hooks) { s.hooks = h }

// runHook invokes fn(b) if fn is non-nil. Any error is logged; it is never
// propagated to the caller so that hook failures stay non-fatal.
func (s *Service) runHook(name string, fn func(Booking) error, b Booking) {
	if fn == nil {
		return
	}
	if err := fn(b); err != nil {
		slog.Default().Error("booking hook", "name", name, "err", err)
	}
}

// notify sends a notification and silently ignores errors.
func (s *Service) sendNotify(userID uint, template string, data map[string]string, link string) {
	if userID == 0 {
		return
	}
	_ = s.notifier.Send(context.Background(), notify.Message{
		UserID:   userID,
		Template: template,
		Data:     data,
		Link:     link,
	})
}

// genPassCode generates a unique pass code (hex32), retrying up to 5 times.
func (s *Service) genPassCode() (string, error) {
	for i := 0; i < 5; i++ {
		code, err := RandomCode(16)
		if err != nil {
			return "", err
		}
		existing, err := s.passes.FindByCode(code)
		if err != nil {
			return "", err
		}
		if existing == nil {
			return code, nil
		}
	}
	return "", httpx.Conflict("code_collision", "could not generate unique pass code")
}

// genToken generates a unique visitor link token (hex32), retrying up to 5 times.
func (s *Service) genToken() (string, error) {
	for i := 0; i < 5; i++ {
		tok, err := RandomCode(16)
		if err != nil {
			return "", err
		}
		existing, err := s.links.FindByToken(tok)
		if err != nil {
			return "", err
		}
		if existing == nil {
			return tok, nil
		}
	}
	return "", httpx.Conflict("token_collision", "could not generate unique token")
}

// CreateBooking creates a booking for a registered renter.
func (s *Service) CreateBooking(renterUserID, spotID, vehicleID uint, start, end time.Time) (*Booking, *AccessPass, error) {
	now := time.Now().UTC()

	if !start.Before(end) {
		return nil, nil, httpx.BadRequest("invalid_window", "start must be before end")
	}
	if !end.After(now) {
		return nil, nil, httpx.BadRequest("window_in_past", "end time must be in the future")
	}

	// Validate vehicle ownership
	vehicle, err := s.vehicles.GetOwned(vehicleID, renterUserID)
	if err != nil {
		return nil, nil, err
	}
	if vehicle == nil {
		return nil, nil, httpx.BadRequest("invalid_vehicle", "vehicle not found or not owned by you")
	}

	// Validate spot
	sp, err := s.spots.FindByID(spotID)
	if err != nil {
		return nil, nil, err
	}
	if sp == nil {
		return nil, nil, httpx.NotFound("spot_not_found", "parking spot not found")
	}
	if sp.OwnershipStatus != spot.OwnershipConfirmed || sp.Status != spot.SpotActive {
		return nil, nil, httpx.Conflict("spot_unavailable", "parking spot is not available")
	}

	// Find matching rule
	ruleList, err := s.rules.ListActiveBySpot(spotID)
	if err != nil {
		return nil, nil, err
	}
	var matchedRule *spot.AvailabilityRule
	for i := range ruleList {
		if spot.RuleCovers(ruleList[i], start, end) {
			matchedRule = &ruleList[i]
			break
		}
	}
	if matchedRule == nil {
		return nil, nil, httpx.Conflict("no_matching_rule", "no availability rule covers this time window")
	}

	p := ComputePricing(*matchedRule, start, end, s.overdueRate)

	// Pre-generate pass code outside transaction
	var passCode string
	if matchedRule.DealMode == spot.DealAuto {
		passCode, err = s.genPassCode()
		if err != nil {
			return nil, nil, err
		}
	}

	var b Booking
	var pass *AccessPass

	err = s.db.Transaction(func(tx *gorm.DB) error {
		br := NewBookingRepository(tx)
		pr := NewPassRepository(tx)

		overlap, err := br.HasActiveOverlap(spotID, start, end, 0)
		if err != nil {
			return err
		}
		if overlap {
			return httpx.Conflict("slot_taken", "this time slot is already booked")
		}

		b = Booking{
			SpotID:           spotID,
			RenterUserID:     renterUserID,
			VehicleID:        vehicleID,
			Source:           SourceRenter,
			StartAt:          start,
			EndAt:            end,
			RuleID:           matchedRule.ID,
			DealMode:         matchedRule.DealMode,
			Unit:             p.Unit,
			UnitPriceCents:   p.UnitPriceCents,
			DurationMinutes:  p.DurationMinutes,
			AmountCents:      p.AmountCents,
			OverdueRateCents: p.OverdueRateCents,
		}

		if matchedRule.DealMode == spot.DealAuto {
			b.Status = StatusConfirmed
			if err := br.Create(&b); err != nil {
				return err
			}
			ap := &AccessPass{
				BookingID: b.ID,
				SpotCode:  sp.Code,
				PlateNo:   vehicle.PlateNo,
				ValidFrom: start,
				ValidTo:   end,
				PassCode:  passCode,
				Status:    PassValid,
			}
			if err := pr.Create(ap); err != nil {
				return err
			}
			pass = ap
		} else {
			b.Status = StatusPendingApproval
			if err := br.Create(&b); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, nil, err
	}

	// Notifications
	if matchedRule.DealMode == spot.DealAuto {
		s.sendNotify(renterUserID, "booking_confirmed", map[string]string{"booking_id": strconv.FormatUint(uint64(b.ID), 10)}, "")
		s.sendNotify(sp.OwnerUserID, "spot_booked", map[string]string{"booking_id": strconv.FormatUint(uint64(b.ID), 10)}, "")
	} else {
		s.sendNotify(sp.OwnerUserID, "booking_approval_request", map[string]string{"booking_id": strconv.FormatUint(uint64(b.ID), 10)}, "")
	}

	return &b, pass, nil
}

// ApproveBooking approves a pending booking (owner action).
func (s *Service) ApproveBooking(ownerUserID, bookingID uint) (*Booking, *AccessPass, error) {
	b, err := s.bookings.FindByID(bookingID)
	if err != nil {
		return nil, nil, err
	}
	if b == nil {
		return nil, nil, httpx.NotFound("booking_not_found", "booking not found")
	}

	sp, err := s.spots.FindByID(b.SpotID)
	if err != nil {
		return nil, nil, err
	}
	if sp == nil || sp.OwnerUserID != ownerUserID {
		return nil, nil, httpx.Forbidden("not_your_spot", "this spot is not yours")
	}

	if b.Status != StatusPendingApproval {
		return nil, nil, httpx.Conflict("not_pending", "booking is not pending approval")
	}

	// Get vehicle plate
	plateNo := ""
	if b.VehicleID != 0 {
		v, verr := s.vehicles.GetOwned(b.VehicleID, b.RenterUserID)
		if verr == nil && v != nil {
			plateNo = v.PlateNo
		}
	}

	// Pre-generate pass code
	passCode, err := s.genPassCode()
	if err != nil {
		return nil, nil, err
	}

	var pass *AccessPass

	err = s.db.Transaction(func(tx *gorm.DB) error {
		br := NewBookingRepository(tx)
		pr := NewPassRepository(tx)

		overlap, err := br.HasActiveOverlap(b.SpotID, b.StartAt, b.EndAt, b.ID)
		if err != nil {
			return err
		}
		if overlap {
			return httpx.Conflict("slot_taken", "this time slot is already booked")
		}

		b.Status = StatusConfirmed
		if err := br.Update(b); err != nil {
			return err
		}

		ap := &AccessPass{
			BookingID: b.ID,
			SpotCode:  sp.Code,
			PlateNo:   plateNo,
			ValidFrom: b.StartAt,
			ValidTo:   b.EndAt,
			PassCode:  passCode,
			Status:    PassValid,
		}
		if err := pr.Create(ap); err != nil {
			return err
		}
		pass = ap
		return nil
	})
	if err != nil {
		return nil, nil, err
	}

	s.sendNotify(b.RenterUserID, "booking_approved", map[string]string{"booking_id": strconv.FormatUint(uint64(b.ID), 10)}, "")
	return b, pass, nil
}

// RejectBooking rejects a pending booking (owner action).
func (s *Service) RejectBooking(ownerUserID, bookingID uint, note string) (*Booking, error) {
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
	if sp == nil || sp.OwnerUserID != ownerUserID {
		return nil, httpx.Forbidden("not_your_spot", "this spot is not yours")
	}

	if b.Status != StatusPendingApproval {
		return nil, httpx.Conflict("not_pending", "booking is not pending approval")
	}

	b.Status = StatusRejected
	b.CancelNote = note
	if err := s.bookings.Update(b); err != nil {
		return nil, err
	}

	s.sendNotify(b.RenterUserID, "booking_rejected", map[string]string{"booking_id": strconv.FormatUint(uint64(b.ID), 10)}, "")
	return b, nil
}

// CancelBooking cancels a booking (renter or admin action).
func (s *Service) CancelBooking(actorUserID uint, isAdmin bool, bookingID uint, note string) (*Booking, error) {
	b, err := s.bookings.FindByID(bookingID)
	if err != nil {
		return nil, err
	}
	if b == nil {
		return nil, httpx.NotFound("booking_not_found", "booking not found")
	}

	if !isAdmin && b.RenterUserID != actorUserID {
		return nil, httpx.Forbidden("not_your_booking", "you do not have permission to cancel this booking")
	}

	if b.Status != StatusPendingApproval && b.Status != StatusConfirmed {
		return nil, httpx.Conflict("not_cancellable", "booking cannot be cancelled in its current state")
	}

	now := time.Now().UTC()
	if !now.Before(b.EndAt) {
		return nil, httpx.Conflict("too_late", "the booking end time has already passed")
	}

	sp, err := s.spots.FindByID(b.SpotID)
	if err != nil {
		return nil, err
	}
	ownerUserID := uint(0)
	if sp != nil {
		ownerUserID = sp.OwnerUserID
	}

	err = s.db.Transaction(func(tx *gorm.DB) error {
		br := NewBookingRepository(tx)
		pr := NewPassRepository(tx)

		b.Status = StatusCancelled
		b.CancelNote = note
		if err := br.Update(b); err != nil {
			return err
		}

		pass, err := pr.FindByBooking(b.ID)
		if err != nil {
			return err
		}
		if pass != nil && pass.Status == PassValid {
			pass.Status = PassRevoked
			if err := pr.Update(pass); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	s.sendNotify(ownerUserID, "booking_cancelled", map[string]string{"booking_id": strconv.FormatUint(uint64(b.ID), 10)}, "")
	return b, nil
}

// MarkEntry marks a booking as in-progress when the vehicle enters.
func (s *Service) MarkEntry(passCode string) (*Booking, *AccessPass, error) {
	pass, err := s.passes.FindByCode(passCode)
	if err != nil {
		return nil, nil, err
	}
	if pass == nil {
		return nil, nil, httpx.NotFound("pass_not_found", "access pass not found")
	}

	b, err := s.bookings.FindByID(pass.BookingID)
	if err != nil {
		return nil, nil, err
	}
	if b == nil {
		return nil, nil, httpx.NotFound("booking_not_found", "booking not found")
	}

	if b.Status != StatusConfirmed {
		return nil, nil, httpx.Conflict("not_confirmed", "booking is not in confirmed state")
	}

	err = s.db.Transaction(func(tx *gorm.DB) error {
		br := NewBookingRepository(tx)
		pr := NewPassRepository(tx)

		now := time.Now().UTC()
		b.Status = StatusInProgress
		b.EnteredAt = &now
		if err := br.Update(b); err != nil {
			return err
		}
		pass.Status = PassUsed
		return pr.Update(pass)
	})
	if err != nil {
		return nil, nil, err
	}

	return b, pass, nil
}

// MarkExit marks a booking as completed when the vehicle exits.
func (s *Service) MarkExit(passCode string) (*Booking, *AccessPass, error) {
	pass, err := s.passes.FindByCode(passCode)
	if err != nil {
		return nil, nil, err
	}
	if pass == nil {
		return nil, nil, httpx.NotFound("pass_not_found", "access pass not found")
	}

	b, err := s.bookings.FindByID(pass.BookingID)
	if err != nil {
		return nil, nil, err
	}
	if b == nil {
		return nil, nil, httpx.NotFound("booking_not_found", "booking not found")
	}

	if b.Status != StatusInProgress && b.Status != StatusOverdue {
		return nil, nil, httpx.Conflict("not_in_progress", "booking is not in progress")
	}

	err = s.db.Transaction(func(tx *gorm.DB) error {
		br := NewBookingRepository(tx)

		now := time.Now().UTC()
		b.ExitedAt = &now
		if now.After(b.EndAt) {
			b.AmountCents += OverdueSurchargeCents(b.OverdueRateCents, b.EndAt, now)
		}
		b.Status = StatusCompleted
		return br.Update(b)
	})
	if err != nil {
		return nil, nil, err
	}

	s.runHook("OnCompleted", s.hooks.OnCompleted, *b)
	return b, pass, nil
}

// GetBooking retrieves a booking with its pass (renter, spot owner, or admin).
func (s *Service) GetBooking(actorUserID uint, isAdmin bool, bookingID uint) (*Booking, *AccessPass, error) {
	b, err := s.bookings.FindByID(bookingID)
	if err != nil {
		return nil, nil, err
	}
	if b == nil {
		return nil, nil, httpx.NotFound("booking_not_found", "booking not found")
	}

	if !isAdmin && b.RenterUserID != actorUserID {
		sp, err := s.spots.FindByID(b.SpotID)
		if err != nil {
			return nil, nil, err
		}
		if sp == nil || sp.OwnerUserID != actorUserID {
			return nil, nil, httpx.Forbidden("forbidden", "you do not have permission to view this booking")
		}
	}

	pass, err := s.passes.FindByBooking(b.ID)
	if err != nil {
		return nil, nil, err
	}
	return b, pass, nil
}

// ListMyBookingsAsRenter returns bookings for the given renter.
func (s *Service) ListMyBookingsAsRenter(userID uint, status string) ([]Booking, error) {
	return s.bookings.ListByRenter(userID, status)
}

// ListMyBookingsAsOwner returns bookings for spots owned by the given user.
func (s *Service) ListMyBookingsAsOwner(userID uint, status string) ([]Booking, error) {
	return s.bookings.ListBySpotOwner(userID, status)
}

// SearchBookings searches bookings by status and/or spot (admin use).
func (s *Service) SearchBookings(status string, spotID uint, limit int) ([]Booking, error) {
	return s.bookings.Search(status, spotID, limit)
}

// GetPassByCode retrieves a pass and its associated booking by pass code.
func (s *Service) GetPassByCode(passCode string) (*AccessPass, *Booking, error) {
	pass, err := s.passes.FindByCode(passCode)
	if err != nil {
		return nil, nil, err
	}
	if pass == nil {
		return nil, nil, httpx.NotFound("pass_not_found", "access pass not found")
	}
	b, err := s.bookings.FindByID(pass.BookingID)
	if err != nil {
		return nil, nil, err
	}
	return pass, b, nil
}

// --- Visitor Link (owner side) ---

// CreateVisitorLink creates a visitor link for a spot owned by ownerUserID.
func (s *Service) CreateVisitorLink(ownerUserID, spotID uint, maxUses, validHours int) (*VisitorLink, error) {
	sp, err := s.spots.FindByID(spotID)
	if err != nil {
		return nil, err
	}
	if sp == nil || sp.OwnerUserID != ownerUserID || sp.OwnershipStatus != spot.OwnershipConfirmed {
		return nil, httpx.Forbidden("not_your_spot", "this spot is not yours")
	}

	if maxUses <= 0 {
		maxUses = 1
	}
	if validHours <= 0 {
		validHours = s.visitorLinkDefaultHours
	}

	token, err := s.genToken()
	if err != nil {
		return nil, err
	}

	link := &VisitorLink{
		Token:         token,
		SpotID:        spotID,
		CreatorUserID: ownerUserID,
		MaxUses:       maxUses,
		ExpiresAt:     time.Now().UTC().Add(time.Duration(validHours) * time.Hour),
		Status:        LinkActive,
	}
	if err := s.links.Create(link); err != nil {
		return nil, err
	}
	return link, nil
}

// ListVisitorLinks returns all visitor links for a spot owned by ownerUserID.
func (s *Service) ListVisitorLinks(ownerUserID, spotID uint) ([]VisitorLink, error) {
	sp, err := s.spots.FindByID(spotID)
	if err != nil {
		return nil, err
	}
	if sp == nil || sp.OwnerUserID != ownerUserID || sp.OwnershipStatus != spot.OwnershipConfirmed {
		return nil, httpx.Forbidden("not_your_spot", "this spot is not yours")
	}
	return s.links.ListBySpot(spotID)
}

// DisableVisitorLink disables a visitor link.
func (s *Service) DisableVisitorLink(ownerUserID, linkID uint) error {
	link, err := s.links.FindByID(linkID)
	if err != nil {
		return err
	}
	if link == nil {
		return httpx.NotFound("link_not_found", "visitor link not found")
	}
	if link.CreatorUserID != ownerUserID {
		return httpx.Forbidden("not_your_link", "this link is not yours")
	}
	link.Status = LinkDisabled
	return s.links.Update(link)
}

// --- Visitor (public side) ---

// GetVisitorLink validates and returns a visitor link and its spot.
func (s *Service) GetVisitorLink(token string) (*VisitorLink, *spot.ParkingSpot, error) {
	link, err := s.links.FindByToken(token)
	if err != nil {
		return nil, nil, err
	}
	if link == nil {
		return nil, nil, httpx.NotFound("link_not_found", "visitor link not found")
	}

	now := time.Now().UTC()
	if link.Status != LinkActive || link.UsedCount >= link.MaxUses || !link.ExpiresAt.After(now) {
		return nil, nil, httpx.Conflict("link_unusable", "visitor link is not usable")
	}

	sp, err := s.spots.FindByID(link.SpotID)
	if err != nil {
		return nil, nil, err
	}
	if sp == nil || sp.OwnershipStatus != spot.OwnershipConfirmed || sp.Status != spot.SpotActive {
		return nil, nil, httpx.Conflict("spot_unavailable", "parking spot is not available")
	}

	return link, sp, nil
}

// CreateVisitorBooking creates a booking via a visitor link (public, no auth).
func (s *Service) CreateVisitorBooking(token, name, phone, plate string, start, end time.Time) (*Booking, *AccessPass, error) {
	if name == "" || plate == "" {
		return nil, nil, httpx.BadRequest("invalid_visitor", "name and plate are required")
	}

	now := time.Now().UTC()
	if !start.Before(end) {
		return nil, nil, httpx.BadRequest("invalid_window", "start must be before end")
	}
	if !end.After(now) {
		return nil, nil, httpx.BadRequest("window_in_past", "end time must be in the future")
	}

	// Validate link + spot (snapshot)
	link, sp, err := s.GetVisitorLink(token)
	if err != nil {
		return nil, nil, err
	}

	// Pre-generate pass code
	passCode, err := s.genPassCode()
	if err != nil {
		return nil, nil, err
	}

	var b Booking
	var pass *AccessPass

	err = s.db.Transaction(func(tx *gorm.DB) error {
		lr := NewVisitorLinkRepository(tx)
		br := NewBookingRepository(tx)
		pr := NewPassRepository(tx)

		// Re-read link inside transaction for CAS
		freshLink, err := lr.FindByID(link.ID)
		if err != nil {
			return err
		}
		txNow := time.Now().UTC()
		if freshLink == nil || freshLink.Status != LinkActive || freshLink.UsedCount >= freshLink.MaxUses || !freshLink.ExpiresAt.After(txNow) {
			return httpx.Conflict("link_unusable", "visitor link is not usable")
		}

		overlap, err := br.HasActiveOverlap(sp.ID, start, end, 0)
		if err != nil {
			return err
		}
		if overlap {
			return httpx.Conflict("slot_taken", "this time slot is already booked")
		}

		b = Booking{
			SpotID:       sp.ID,
			Source:       SourceVisitorLink,
			VisitorName:  name,
			VisitorPhone: phone,
			VisitorPlate: plate,
			StartAt:      start,
			EndAt:        end,
			Status:       StatusConfirmed,
			Unit:         spot.UnitHour,
			AmountCents:  0,
		}
		if err := br.Create(&b); err != nil {
			return err
		}

		ap := &AccessPass{
			BookingID: b.ID,
			SpotCode:  sp.Code,
			PlateNo:   plate,
			ValidFrom: start,
			ValidTo:   end,
			PassCode:  passCode,
			Status:    PassValid,
		}
		if err := pr.Create(ap); err != nil {
			return err
		}
		pass = ap

		freshLink.UsedCount++
		return lr.Update(freshLink)
	})
	if err != nil {
		return nil, nil, err
	}

	s.sendNotify(sp.OwnerUserID, "visitor_booked", map[string]string{
		"visitor_name": name,
		"plate":        plate,
	}, "")

	return &b, pass, nil
}

// GetVisitorPass retrieves a pass by code (for visitor pass display).
func (s *Service) GetVisitorPass(passCode string) (*AccessPass, error) {
	pass, err := s.passes.FindByCode(passCode)
	if err != nil {
		return nil, err
	}
	if pass == nil {
		return nil, httpx.NotFound("pass_not_found", "access pass not found")
	}
	return pass, nil
}

// --- Sweep methods ---

// RunOverdueSweep marks in-progress bookings past their end time as overdue.
func (s *Service) RunOverdueSweep(now time.Time) (int, error) {
	candidates, err := s.bookings.ListOverdueCandidates(now)
	if err != nil {
		return 0, err
	}
	count := 0
	for i := range candidates {
		b := &candidates[i]
		b.Status = StatusOverdue
		if err := s.bookings.Update(b); err != nil {
			return count, err
		}

		s.runHook("OnOverdue", s.hooks.OnOverdue, *b)

		// Notify renter and owner
		s.sendNotify(b.RenterUserID, "booking_overdue", map[string]string{"booking_id": strconv.FormatUint(uint64(b.ID), 10)}, "")
		sp, _ := s.spots.FindByID(b.SpotID)
		if sp != nil {
			s.sendNotify(sp.OwnerUserID, "booking_overdue_owner", map[string]string{"booking_id": strconv.FormatUint(uint64(b.ID), 10)}, "")
		}
		count++
	}
	return count, nil
}

// RunNoShowSweep handles confirmed/pending bookings past end_at (no-show).
func (s *Service) RunNoShowSweep(now time.Time) (int, error) {
	candidates, err := s.bookings.ListNoShowCandidates(now)
	if err != nil {
		return 0, err
	}
	count := 0
	for i := range candidates {
		b := &candidates[i]

		if b.Status == StatusConfirmed {
			b.Status = StatusCompleted
			b.AmountCents = 0
			if err := s.bookings.Update(b); err != nil {
				return count, err
			}
			// Revoke pass if valid
			pass, err := s.passes.FindByBooking(b.ID)
			if err != nil {
				return count, err
			}
			if pass != nil && pass.Status == PassValid {
				pass.Status = PassRevoked
				if err := s.passes.Update(pass); err != nil {
					return count, err
				}
			}
			s.runHook("OnNoShow", s.hooks.OnNoShow, *b)
		} else if b.Status == StatusPendingApproval {
			b.Status = StatusRejected
			b.CancelNote = "审批超时未处理"
			if err := s.bookings.Update(b); err != nil {
				return count, err
			}
			s.runHook("OnNoShow", s.hooks.OnNoShow, *b)
		}
		count++
	}
	return count, nil
}

// RunExpirePasses marks valid passes past their valid_to as expired.
func (s *Service) RunExpirePasses(now time.Time) (int, error) {
	candidates, err := s.passes.ListExpireCandidates(now)
	if err != nil {
		return 0, err
	}
	count := 0
	for i := range candidates {
		p := &candidates[i]
		p.Status = PassExpired
		if err := s.passes.Update(p); err != nil {
			return count, err
		}
		count++
	}
	return count, nil
}

// RunReminders sends ending-soon reminders for in-progress bookings.
func (s *Service) RunReminders(now time.Time) (int, error) {
	until := now.Add(time.Duration(s.reminderLeadMinutes) * time.Minute)
	candidates, err := s.bookings.ListReminderCandidates(now, until)
	if err != nil {
		return 0, err
	}
	count := 0
	for i := range candidates {
		b := &candidates[i]
		s.sendNotify(b.RenterUserID, "booking_ending_soon", map[string]string{"booking_id": strconv.FormatUint(uint64(b.ID), 10)}, "")
		b.ReminderSent = true
		if err := s.bookings.Update(b); err != nil {
			return count, err
		}
		count++
	}
	return count, nil
}
