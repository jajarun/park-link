package spot

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/majh/park-link/internal/audit"
	"github.com/majh/park-link/internal/platform/httpx"
	"github.com/majh/park-link/internal/user"
)

type Service struct {
	spots  *SpotRepository
	claims *ClaimRepository
	rules  *RuleRepository
	users  *user.UserRepository
	db     *gorm.DB
	audit  audit.Logger
}

func NewService(spots *SpotRepository, claims *ClaimRepository, rules *RuleRepository, users *user.UserRepository, db *gorm.DB, auditLog audit.Logger) *Service {
	return &Service{spots: spots, claims: claims, rules: rules, users: users, db: db, audit: auditLog}
}

type RuleInput struct {
	Kind          string
	Weekday       int
	StartMinute   int
	EndMinute     int
	StartAt       *time.Time
	EndAt         *time.Time
	DealMode      string
	Unit          string
	PriceCents    int64
	EffectiveFrom *time.Time
	EffectiveTo   *time.Time
}

type ImportItem struct {
	Code         string
	Area         string
	RefOwnerName string
}

type AvailableSpot struct {
	Spot          ParkingSpot
	OwnerNickname string
	MatchedRules  []AvailabilityRule
}

type SpotDetail struct {
	Spot          ParkingSpot
	OwnerNickname string
	ActiveRules   []AvailabilityRule
}

func validStatus(s string) bool { return s == SpotActive || s == SpotDisabled }

func (s *Service) ownedConfirmedSpot(userID, spotID uint) (*ParkingSpot, error) {
	sp, err := s.spots.FindByID(spotID)
	if err != nil {
		return nil, err
	}
	if sp == nil {
		return nil, httpx.NotFound("spot_not_found", "parking spot not found")
	}
	if sp.OwnerUserID != userID || sp.OwnershipStatus != OwnershipConfirmed {
		return nil, httpx.Forbidden("not_your_spot", "this spot is not yours")
	}
	return sp, nil
}

func (s *Service) nicknameOf(userID uint) string {
	if userID == 0 {
		return ""
	}
	u, err := s.users.FindByID(userID)
	if err != nil || u == nil {
		return ""
	}
	return u.Nickname
}

// --- owner side ---

func (s *Service) ListMySpots(userID uint) ([]ParkingSpot, error) {
	return s.spots.ListOwnedBy(userID)
}
func (s *Service) ListMyClaims(userID uint) ([]SpotOwnershipClaim, error) {
	return s.claims.ListByUser(userID)
}

func (s *Service) SubmitClaim(userID uint, spotCode, proof string) (*SpotOwnershipClaim, error) {
	if spotCode == "" {
		return nil, httpx.BadRequest("invalid_code", "spot_code is required")
	}
	sp, err := s.spots.FindByCode(spotCode)
	if err != nil {
		return nil, err
	}
	if sp == nil {
		sp = &ParkingSpot{Code: spotCode, OwnershipStatus: OwnershipPending, Status: SpotActive}
		if err := s.spots.Create(sp); err != nil {
			return nil, err
		}
	} else {
		switch sp.OwnershipStatus {
		case OwnershipConfirmed:
			return nil, httpx.Conflict("already_owned", "spot already has a confirmed owner")
		case OwnershipFrozen:
			return nil, httpx.Conflict("spot_frozen", "spot is frozen")
		}
		dup, err := s.claims.HasPendingForSpotByUser(sp.ID, userID)
		if err != nil {
			return nil, err
		}
		if dup {
			return nil, httpx.Conflict("claim_exists", "you already have a pending claim for this spot")
		}
		if sp.OwnershipStatus == OwnershipUnclaimed {
			sp.OwnershipStatus = OwnershipPending
			if err := s.spots.Update(sp); err != nil {
				return nil, err
			}
		}
	}
	c := &SpotOwnershipClaim{SpotID: sp.ID, UserID: userID, Proof: proof, Status: ClaimPending}
	if err := s.claims.Create(c); err != nil {
		return nil, err
	}
	return c, nil
}

func validateRuleInput(in RuleInput) error {
	if !ValidDealMode(in.DealMode) {
		return httpx.BadRequest("invalid_rule", "deal_mode must be auto or approval")
	}
	if !ValidUnit(in.Unit) {
		return httpx.BadRequest("invalid_rule", "unit must be hour, day or month")
	}
	if in.PriceCents <= 0 {
		return httpx.BadRequest("invalid_rule", "price_cents must be positive")
	}
	if in.EffectiveFrom != nil && in.EffectiveTo != nil && in.EffectiveTo.Before(*in.EffectiveFrom) {
		return httpx.BadRequest("invalid_rule", "effective_to is before effective_from")
	}
	switch in.Kind {
	case RuleWeekly:
		if in.Weekday < 0 || in.Weekday > 6 {
			return httpx.BadRequest("invalid_rule", "weekday must be 0..6")
		}
		if in.StartMinute < 0 || in.EndMinute > 1440 || in.StartMinute >= in.EndMinute {
			return httpx.BadRequest("invalid_rule", "start_minute/end_minute out of range")
		}
	case RuleOneOff:
		if in.StartAt == nil || in.EndAt == nil || !in.StartAt.Before(*in.EndAt) {
			return httpx.BadRequest("invalid_rule", "start_at must be before end_at")
		}
	default:
		return httpx.BadRequest("invalid_rule", "kind must be weekly or one_off")
	}
	return nil
}

func (s *Service) AddRule(userID, spotID uint, in RuleInput) (*AvailabilityRule, error) {
	if _, err := s.ownedConfirmedSpot(userID, spotID); err != nil {
		return nil, err
	}
	if err := validateRuleInput(in); err != nil {
		return nil, err
	}
	r := &AvailabilityRule{
		SpotID: spotID, Kind: in.Kind, Weekday: in.Weekday,
		StartMinute: in.StartMinute, EndMinute: in.EndMinute,
		StartAt: in.StartAt, EndAt: in.EndAt,
		DealMode: in.DealMode, Unit: in.Unit, PriceCents: in.PriceCents,
		EffectiveFrom: in.EffectiveFrom, EffectiveTo: in.EffectiveTo,
		Status: SpotActive,
	}
	if err := s.rules.Create(r); err != nil {
		return nil, err
	}
	return r, nil
}

func (s *Service) ListRules(userID, spotID uint) ([]AvailabilityRule, error) {
	if _, err := s.ownedConfirmedSpot(userID, spotID); err != nil {
		return nil, err
	}
	return s.rules.ListBySpot(spotID)
}

func (s *Service) DeleteRule(userID, spotID, ruleID uint) error {
	if _, err := s.ownedConfirmedSpot(userID, spotID); err != nil {
		return err
	}
	r, err := s.rules.FindByID(ruleID)
	if err != nil {
		return err
	}
	if r == nil || r.SpotID != spotID {
		return httpx.NotFound("rule_not_found", "availability rule not found")
	}
	return s.rules.Delete(ruleID)
}

func (s *Service) SetSpotStatus(userID, spotID uint, status string) error {
	sp, err := s.ownedConfirmedSpot(userID, spotID)
	if err != nil {
		return err
	}
	if !validStatus(status) {
		return httpx.BadRequest("invalid_status", "status must be active or disabled")
	}
	sp.Status = status
	return s.spots.Update(sp)
}

// --- admin side ---

func (s *Service) CreateSpot(code, area, refOwnerName string) (*ParkingSpot, error) {
	if code == "" {
		return nil, httpx.BadRequest("invalid_code", "code is required")
	}
	existing, err := s.spots.FindByCode(code)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return nil, httpx.Conflict("spot_exists", "a spot with this code already exists")
	}
	sp := &ParkingSpot{Code: code, Area: area, RefOwnerName: refOwnerName, OwnershipStatus: OwnershipUnclaimed, Status: SpotActive}
	if err := s.spots.Create(sp); err != nil {
		return nil, err
	}
	return sp, nil
}

func (s *Service) ImportSpots(items []ImportItem) (created, updated int, err error) {
	for _, it := range items {
		if it.Code == "" {
			continue
		}
		existing, e := s.spots.FindByCode(it.Code)
		if e != nil {
			return created, updated, e
		}
		if existing == nil {
			created++
		} else {
			updated++
		}
		if e := s.spots.UpsertByCode(&ParkingSpot{Code: it.Code, Area: it.Area, RefOwnerName: it.RefOwnerName, OwnershipStatus: OwnershipUnclaimed, Status: SpotActive}); e != nil {
			return created, updated, e
		}
	}
	return created, updated, nil
}

func (s *Service) UpdateSpot(spotID uint, area, refOwnerName, status string) (*ParkingSpot, error) {
	sp, err := s.spots.FindByID(spotID)
	if err != nil {
		return nil, err
	}
	if sp == nil {
		return nil, httpx.NotFound("spot_not_found", "parking spot not found")
	}
	if area != "" {
		sp.Area = area
	}
	if refOwnerName != "" {
		sp.RefOwnerName = refOwnerName
	}
	if status != "" {
		if !validStatus(status) {
			return nil, httpx.BadRequest("invalid_status", "status must be active or disabled")
		}
		sp.Status = status
	}
	if err := s.spots.Update(sp); err != nil {
		return nil, err
	}
	return sp, nil
}

func (s *Service) DeleteSpot(spotID uint, actorAdminID uint) error {
	sp, err := s.spots.FindByID(spotID)
	if err != nil {
		return err
	}
	if sp == nil {
		return httpx.NotFound("spot_not_found", "parking spot not found")
	}
	if sp.OwnershipStatus != OwnershipUnclaimed {
		return httpx.Conflict("spot_in_use", "only unclaimed spots can be deleted")
	}
	if err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := NewRuleRepository(tx).DeleteBySpot(spotID); err != nil {
			return err
		}
		return NewSpotRepository(tx).Delete(spotID)
	}); err != nil {
		return err
	}
	if err := s.audit.Log(context.Background(), actorAdminID, "spot.delete", "parking_spot", spotID, ""); err != nil {
		slog.Error("audit log failed", "action", "spot.delete", "err", err)
	}
	return nil
}

func (s *Service) SearchSpots(code, area, ownershipStatus string, limit int) ([]ParkingSpot, error) {
	return s.spots.Search(code, area, ownershipStatus, limit)
}

func (s *Service) ListClaims(status string, limit int) ([]SpotOwnershipClaim, error) {
	return s.claims.ListByStatus(status, limit)
}

func (s *Service) ApproveClaim(adminID, claimID uint) (*SpotOwnershipClaim, error) {
	c, err := s.claims.FindByID(claimID)
	if err != nil {
		return nil, err
	}
	if c == nil {
		return nil, httpx.NotFound("claim_not_found", "claim not found")
	}
	if c.Status != ClaimPending {
		return nil, httpx.Conflict("claim_not_pending", "claim is not pending")
	}
	sp, err := s.spots.FindByID(c.SpotID)
	if err != nil {
		return nil, err
	}
	if sp == nil {
		return nil, httpx.NotFound("spot_not_found", "parking spot not found")
	}
	if sp.OwnershipStatus == OwnershipConfirmed {
		return nil, httpx.Conflict("already_owned", "spot already has a confirmed owner")
	}
	now := time.Now().UTC()
	err = s.db.Transaction(func(tx *gorm.DB) error {
		cr := NewClaimRepository(tx)
		sr := NewSpotRepository(tx)
		c.Status = ClaimApproved
		c.ReviewerUserID = adminID
		c.ReviewedAt = &now
		if err := cr.Update(c); err != nil {
			return err
		}
		sp.OwnerUserID = c.UserID
		sp.OwnershipStatus = OwnershipConfirmed
		if err := sr.Update(sp); err != nil {
			return err
		}
		others, err := cr.ListPendingForSpot(sp.ID)
		if err != nil {
			return err
		}
		for i := range others {
			if others[i].ID == c.ID {
				continue
			}
			others[i].Status = ClaimRejected
			others[i].ReviewerUserID = adminID
			others[i].ReviewedAt = &now
			others[i].ReviewNote = "该车位已绑定其他用户"
			if err := cr.Update(&others[i]); err != nil {
				return err
			}
		}
		return user.NewUserRepository(tx).AddRole(c.UserID, user.RoleOwner)
	})
	if err != nil {
		return nil, err
	}
	if err := s.audit.Log(context.Background(), adminID, "spot.approve_claim", "claim", claimID, ""); err != nil {
		slog.Error("audit log failed", "action", "spot.approve_claim", "err", err)
	}
	return c, nil
}

func (s *Service) RejectClaim(adminID, claimID uint, note string) (*SpotOwnershipClaim, error) {
	c, err := s.claims.FindByID(claimID)
	if err != nil {
		return nil, err
	}
	if c == nil {
		return nil, httpx.NotFound("claim_not_found", "claim not found")
	}
	if c.Status != ClaimPending {
		return nil, httpx.Conflict("claim_not_pending", "claim is not pending")
	}
	now := time.Now().UTC()
	c.Status = ClaimRejected
	c.ReviewerUserID = adminID
	c.ReviewNote = note
	c.ReviewedAt = &now
	if err := s.claims.Update(c); err != nil {
		return nil, err
	}
	sp, err := s.spots.FindByID(c.SpotID)
	if err != nil {
		return nil, err
	}
	if sp != nil && sp.OwnershipStatus == OwnershipPending {
		pend, err := s.claims.ListPendingForSpot(sp.ID)
		if err != nil {
			return nil, err
		}
		if len(pend) == 0 {
			sp.OwnershipStatus = OwnershipUnclaimed
			if err := s.spots.Update(sp); err != nil {
				return nil, err
			}
		}
	}
	if err := s.audit.Log(context.Background(), adminID, "spot.reject_claim", "claim", claimID, note); err != nil {
		slog.Error("audit log failed", "action", "spot.reject_claim", "err", err)
	}
	return c, nil
}

// --- renter / public side ---

func (s *Service) ListAvailable(area string, from, to time.Time) ([]AvailableSpot, error) {
	if !from.Before(to) {
		return nil, httpx.BadRequest("invalid_window", "from must be before to")
	}
	cands, err := s.spots.ListConfirmedActive()
	if err != nil {
		return nil, err
	}
	out := make([]AvailableSpot, 0)
	for i := range cands {
		sp := cands[i]
		if area != "" && !strings.Contains(sp.Area, area) {
			continue
		}
		rules, err := s.rules.ListActiveBySpot(sp.ID)
		if err != nil {
			return nil, err
		}
		var matched []AvailabilityRule
		for _, r := range rules {
			if RuleCovers(r, from, to) {
				matched = append(matched, r)
			}
		}
		if len(matched) > 0 {
			out = append(out, AvailableSpot{Spot: sp, OwnerNickname: s.nicknameOf(sp.OwnerUserID), MatchedRules: matched})
		}
	}
	return out, nil
}

func (s *Service) GetSpotDetail(spotID uint) (*SpotDetail, error) {
	sp, err := s.spots.FindByID(spotID)
	if err != nil {
		return nil, err
	}
	if sp == nil {
		return nil, httpx.NotFound("spot_not_found", "parking spot not found")
	}
	rules, err := s.rules.ListActiveBySpot(spotID)
	if err != nil {
		return nil, err
	}
	return &SpotDetail{Spot: *sp, OwnerNickname: s.nicknameOf(sp.OwnerUserID), ActiveRules: rules}, nil
}
