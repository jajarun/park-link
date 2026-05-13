package user

import (
	"context"
	"log/slog"

	"github.com/majh/park-link/internal/audit"
	"github.com/majh/park-link/internal/platform/httpx"
	pjwt "github.com/majh/park-link/internal/platform/jwt"
	"github.com/majh/park-link/internal/platform/wechat"
)

type Service struct {
	users     *UserRepository
	vehicles  *VehicleRepository
	wechat    wechat.Client
	jwt       *pjwt.Manager
	baseScore int
	audit     audit.Logger
}

func NewService(users *UserRepository, vehicles *VehicleRepository, wc wechat.Client, jm *pjwt.Manager, baseScore int, auditLog audit.Logger) *Service {
	return &Service{users: users, vehicles: vehicles, wechat: wc, jwt: jm, baseScore: baseScore, audit: auditLog}
}

// WechatLogin exchanges an OAuth code for a WeChat profile, finds or creates the
// matching user, refreshes the profile, rejects frozen accounts, and returns the
// user plus a signed JWT.
func (s *Service) WechatLogin(ctx context.Context, code string) (*User, string, error) {
	if code == "" {
		return nil, "", httpx.BadRequest("invalid_code", "code is required")
	}
	info, err := s.wechat.ExchangeCode(ctx, code)
	if err != nil {
		return nil, "", httpx.Unauthorized("wechat_auth_failed", "WeChat authorization failed")
	}
	u, err := s.users.FindByOpenID(info.OpenID)
	if err != nil {
		return nil, "", err
	}
	if u == nil {
		u = &User{
			WechatOpenID:  info.OpenID,
			WechatUnionID: info.UnionID,
			Nickname:      info.Nickname,
			AvatarURL:     info.AvatarURL,
			Status:        StatusActive,
			CreditScore:   s.baseScore,
		}
		if err := s.users.Create(u); err != nil {
			return nil, "", err
		}
	} else {
		if u.Status == StatusFrozen {
			return nil, "", httpx.Forbidden("account_frozen", "account is frozen")
		}
		if err := s.users.UpdateProfile(u.ID, info.Nickname, info.AvatarURL); err != nil {
			return nil, "", err
		}
		u.Nickname, u.AvatarURL = info.Nickname, info.AvatarURL
	}
	token, err := s.jwt.Issue(u.ID)
	if err != nil {
		return nil, "", err
	}
	return u, token, nil
}

func (s *Service) GetByID(id uint) (*User, error) {
	u, err := s.users.FindByID(id)
	if err != nil {
		return nil, err
	}
	if u == nil {
		return nil, httpx.NotFound("user_not_found", "user not found")
	}
	return u, nil
}

func (s *Service) UpdateProfile(id uint, nickname, avatarURL string) (*User, error) {
	cur, err := s.GetByID(id)
	if err != nil {
		return nil, err
	}
	if nickname == "" {
		nickname = cur.Nickname
	}
	if avatarURL == "" {
		avatarURL = cur.AvatarURL
	}
	if err := s.users.UpdateProfile(id, nickname, avatarURL); err != nil {
		return nil, err
	}
	return s.GetByID(id)
}

func (s *Service) AddVehicle(userID uint, plateNo, note string) (*Vehicle, error) {
	if plateNo == "" {
		return nil, httpx.BadRequest("invalid_plate", "plate_no is required")
	}
	existing, err := s.vehicles.ListByUser(userID)
	if err != nil {
		return nil, err
	}
	for _, v := range existing {
		if v.PlateNo == plateNo {
			return nil, httpx.Conflict("duplicate_plate", "vehicle already registered")
		}
	}
	v := &Vehicle{UserID: userID, PlateNo: plateNo, Note: note}
	if err := s.vehicles.Create(v); err != nil {
		return nil, err
	}
	return v, nil
}

func (s *Service) ListVehicles(userID uint) ([]Vehicle, error) { return s.vehicles.ListByUser(userID) }

func (s *Service) DeleteVehicle(id, userID uint) error {
	owned, err := s.vehicles.GetOwned(id, userID)
	if err != nil {
		return err
	}
	if owned == nil {
		return httpx.NotFound("vehicle_not_found", "vehicle not found")
	}
	return s.vehicles.Delete(id, userID)
}

func validRole(role string) bool { return role == RoleOwner || role == RoleAdmin }
func validStatus(s string) bool  { return s == StatusActive || s == StatusFrozen }

func (s *Service) GrantRole(targetID uint, role string, actorUserID uint) error {
	if !validRole(role) {
		return httpx.BadRequest("invalid_role", "role must be owner or admin")
	}
	if _, err := s.GetByID(targetID); err != nil {
		return err
	}
	if err := s.users.AddRole(targetID, role); err != nil {
		return err
	}
	if err := s.audit.Log(context.Background(), actorUserID, "user.grant_role", "user", targetID, role); err != nil {
		slog.Error("audit log failed", "action", "user.grant_role", "err", err)
	}
	return nil
}

func (s *Service) RevokeRole(targetID uint, role string, actorUserID uint) error {
	if !validRole(role) {
		return httpx.BadRequest("invalid_role", "role must be owner or admin")
	}
	if _, err := s.GetByID(targetID); err != nil {
		return err
	}
	if err := s.users.RemoveRole(targetID, role); err != nil {
		return err
	}
	if err := s.audit.Log(context.Background(), actorUserID, "user.revoke_role", "user", targetID, role); err != nil {
		slog.Error("audit log failed", "action", "user.revoke_role", "err", err)
	}
	return nil
}

func (s *Service) SetStatus(targetID uint, status string, actorUserID uint) error {
	if !validStatus(status) {
		return httpx.BadRequest("invalid_status", "status must be active or frozen")
	}
	if _, err := s.GetByID(targetID); err != nil {
		return err
	}
	if err := s.users.SetStatus(targetID, status); err != nil {
		return err
	}
	if err := s.audit.Log(context.Background(), actorUserID, "user.set_status", "user", targetID, status); err != nil {
		slog.Error("audit log failed", "action", "user.set_status", "err", err)
	}
	return nil
}

func (s *Service) Search(q string, limit int) ([]User, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	return s.users.Search(q, limit)
}

// EnsureAdmin creates the user for openID if needed and grants the admin role.
// Used for bootstrapping the first administrator at startup.
func (s *Service) EnsureAdmin(openID string) error {
	if openID == "" {
		return nil
	}
	u, err := s.users.FindByOpenID(openID)
	if err != nil {
		return err
	}
	if u == nil {
		u = &User{WechatOpenID: openID, Status: StatusActive, CreditScore: s.baseScore, Nickname: "管理员"}
		if err := s.users.Create(u); err != nil {
			return err
		}
	}
	return s.users.AddRole(u.ID, RoleAdmin)
}
