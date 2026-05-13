package credit

import (
	"context"

	"gorm.io/gorm"

	"github.com/majh/park-link/internal/user"
)

// Deltas holds the pre-configured credit score changes for automatic events.
type Deltas struct {
	RenterOverdue int
	RenterNoShow  int
	OwnerDefault  int
}

// Service manages credit events and keeps users.credit_score in sync.
type Service struct {
	events    *EventRepository
	users     *user.UserRepository
	db        *gorm.DB
	deltas    Deltas
	baseScore int
}

// NewService creates a new credit Service.
func NewService(events *EventRepository, users *user.UserRepository, db *gorm.DB, deltas Deltas, baseScore int) *Service {
	return &Service{
		events:    events,
		users:     users,
		db:        db,
		deltas:    deltas,
		baseScore: baseScore,
	}
}

// AddEvent records a credit event and recomputes the user's credit_score in a transaction.
// If userID == 0, it returns (nil, nil) immediately (guest/anonymous, no scoring).
func (s *Service) AddEvent(ctx context.Context, userID uint, eventType string, delta int, bookingID uint, actorUserID uint, note string) (*CreditEvent, error) {
	if userID == 0 {
		return nil, nil
	}

	var created CreditEvent
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		e := &CreditEvent{
			UserID:      userID,
			Type:        eventType,
			Delta:       delta,
			BookingID:   bookingID,
			ActorUserID: actorUserID,
			Note:        note,
		}
		txEvents := NewEventRepository(tx)
		if err := txEvents.Create(e); err != nil {
			return err
		}
		created = *e

		// Recompute and update credit_score.
		txUsers := user.NewUserRepository(tx)
		u, err := txUsers.FindByID(userID)
		if err != nil {
			return err
		}
		if u != nil {
			sum, err := txEvents.SumDeltaByUser(userID)
			if err != nil {
				return err
			}
			newScore := s.baseScore + sum
			if err := tx.Model(&user.User{}).Where("id = ?", userID).Update("credit_score", newScore).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &created, nil
}

// AddRenterOverdue records a renter_overdue event for the given user and booking.
func (s *Service) AddRenterOverdue(ctx context.Context, userID, bookingID uint) error {
	_, err := s.AddEvent(ctx, userID, EventRenterOverdue, s.deltas.RenterOverdue, bookingID, 0, "booking overdue")
	return err
}

// AddRenterNoShow records a renter_no_show event for the given user and booking.
func (s *Service) AddRenterNoShow(ctx context.Context, userID, bookingID uint) error {
	_, err := s.AddEvent(ctx, userID, EventRenterNoShow, s.deltas.RenterNoShow, bookingID, 0, "booking no-show")
	return err
}

// AddOwnerDefault records an owner_default event for the given user and booking.
func (s *Service) AddOwnerDefault(ctx context.Context, userID, bookingID uint) error {
	_, err := s.AddEvent(ctx, userID, EventOwnerDefault, s.deltas.OwnerDefault, bookingID, 0, "owner approval timeout")
	return err
}

// AdminAdjust records a manual_adjust event issued by an admin.
func (s *Service) AdminAdjust(ctx context.Context, targetUserID uint, delta int, adminID uint, note string) (*CreditEvent, error) {
	return s.AddEvent(ctx, targetUserID, EventManualAdjust, delta, 0, adminID, note)
}

// GetCurrentScore returns the computed credit score for a user (baseScore + sum of all deltas).
func (s *Service) GetCurrentScore(userID uint) (int, error) {
	sum, err := s.events.SumDeltaByUser(userID)
	if err != nil {
		return 0, err
	}
	return s.baseScore + sum, nil
}

// ListByUser returns the most recent credit events for a user.
func (s *Service) ListByUser(userID uint, limit int) ([]CreditEvent, error) {
	return s.events.ListByUser(userID, limit)
}
