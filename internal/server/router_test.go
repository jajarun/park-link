package server_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/majh/park-link/internal/audit"
	"github.com/majh/park-link/internal/billing"
	"github.com/majh/park-link/internal/booking"
	"github.com/majh/park-link/internal/credit"
	"github.com/majh/park-link/internal/dispute"
	"github.com/majh/park-link/internal/notification"
	pjwt "github.com/majh/park-link/internal/platform/jwt"
	"github.com/majh/park-link/internal/platform/middleware"
	"github.com/majh/park-link/internal/platform/wechat"
	"github.com/majh/park-link/internal/server"
	"github.com/majh/park-link/internal/spot"
	"github.com/majh/park-link/internal/testsupport"
	"github.com/majh/park-link/internal/user"
)

type testServer struct {
	engine      *gin.Engine
	userSvc     *user.Service
	db          *gorm.DB
	spotSvc     *spot.Service
	bookingSvc  *booking.Service
	billingSvc  *billing.Service
	creditSvc   *credit.Service
	disputeSvc  *dispute.Service
	notifSvc    *notification.Service
}

func newTestServer(t *testing.T) (*gin.Engine, *user.Service, *gorm.DB, *spot.Service, *booking.Service) {
	t.Helper()
	ts := newFullTestServer(t)
	return ts.engine, ts.userSvc, ts.db, ts.spotSvc, ts.bookingSvc
}

func newFullTestServer(t *testing.T) *testServer {
	t.Helper()
	gin.SetMode(gin.TestMode)
	db := testsupport.NewDB(t)
	userRepo := user.NewUserRepository(db)
	jm := pjwt.NewManager("test-secret", time.Hour)

	auditLog := audit.NewDBLogger(db)

	usvc := user.NewService(userRepo, user.NewVehicleRepository(db), wechat.NewStubClient(), jm, 100, auditLog)
	ssvc := spot.NewService(spot.NewSpotRepository(db), spot.NewClaimRepository(db), spot.NewRuleRepository(db), userRepo, db, auditLog)

	notifRepo := notification.NewNotificationRepository(db)
	notifSvc := notification.NewService(notifRepo, nil)

	bsvc := booking.NewService(
		booking.NewBookingRepository(db), booking.NewPassRepository(db), booking.NewVisitorLinkRepository(db),
		spot.NewSpotRepository(db), spot.NewRuleRepository(db),
		user.NewVehicleRepository(db),
		notifSvc, db,
		1000, 30, 24,
	)

	creditSvc := credit.NewService(
		credit.NewEventRepository(db), userRepo, db,
		credit.Deltas{RenterOverdue: -5, RenterNoShow: -10, OwnerDefault: -5},
		100,
	)
	billingRepo := billing.NewBillingRepository(db)
	billingSvc := billing.NewService(billingRepo, billing.NewAccountingPayment(billingRepo), spot.NewSpotRepository(db), auditLog)

	disputeSvc := dispute.NewService(
		dispute.NewDisputeRepository(db),
		booking.NewBookingRepository(db),
		spot.NewSpotRepository(db),
		auditLog,
		db,
	)

	spotRepoForHook := spot.NewSpotRepository(db)
	bsvc.SetHooks(booking.Hooks{
		OnCompleted: func(b booking.Booking) error {
			return billingSvc.RecordCompletion(context.Background(), b)
		},
		OnOverdue: func(b booking.Booking) error {
			return creditSvc.AddRenterOverdue(context.Background(), b.RenterUserID, b.ID)
		},
		OnNoShow: func(b booking.Booking) error {
			switch b.Status {
			case booking.StatusCompleted:
				return creditSvc.AddRenterNoShow(context.Background(), b.RenterUserID, b.ID)
			case booking.StatusRejected:
				sp, _ := spotRepoForHook.FindByID(b.SpotID)
				if sp == nil {
					return nil
				}
				return creditSvc.AddOwnerDefault(context.Background(), sp.OwnerUserID, b.ID)
			}
			return nil
		},
	})

	auth := middleware.NewAuth(jm, func(id uint) (middleware.AuthUser, error) {
		u, err := userRepo.FindByID(id)
		if u == nil {
			return nil, err
		}
		return u, err
	})
	eng := server.New(server.Deps{
		Auth:                auth,
		UserHandler:         user.NewHandler(usvc, auth),
		SpotHandler:         spot.NewHandler(ssvc, auth),
		BookingHandler:      booking.NewHandler(bsvc, auth),
		CreditHandler:       credit.NewHandler(creditSvc, auth, auditLog),
		NotificationHandler: notification.NewHandler(notifSvc, auth),
		BillingHandler:      billing.NewHandler(billingSvc, auth),
		DisputeHandler:      dispute.NewHandler(disputeSvc, auth),
		AuditHandler:        audit.NewHandler(audit.NewAuditRepository(db), auth),
	})

	return &testServer{
		engine:     eng,
		userSvc:    usvc,
		db:         db,
		spotSvc:    ssvc,
		bookingSvc: bsvc,
		billingSvc: billingSvc,
		creditSvc:  creditSvc,
		disputeSvc: disputeSvc,
		notifSvc:   notifSvc,
	}
}

func doJSON(t *testing.T, r http.Handler, method, path, token string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func loginAs(t *testing.T, r http.Handler, code string) (token string, userID uint) {
	t.Helper()
	w := doJSON(t, r, http.MethodPost, "/api/auth/wechat/login", "", map[string]string{"code": code})
	if w.Code != http.StatusOK {
		t.Fatalf("login %s: status %d body %s", code, w.Code, w.Body.String())
	}
	var resp struct {
		Data struct {
			Token string `json:"token"`
			User  struct {
				ID uint `json:"id"`
			} `json:"user"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode login: %v", err)
	}
	return resp.Data.Token, resp.Data.User.ID
}

func TestHealthz(t *testing.T) {
	r, _, _, _, _ := newTestServer(t)
	w := doJSON(t, r, http.MethodGet, "/healthz", "", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("status %d", w.Code)
	}
}

func TestLoginThenGetMe(t *testing.T) {
	r, _, _, _, _ := newTestServer(t)
	token, _ := loginAs(t, r, "alice")
	w := doJSON(t, r, http.MethodGet, "/api/me", token, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("me: status %d body %s", w.Code, w.Body.String())
	}
	w = doJSON(t, r, http.MethodGet, "/api/me", "", nil)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("me without token: status %d", w.Code)
	}
}

func TestVehicleEndpoints(t *testing.T) {
	r, _, _, _, _ := newTestServer(t)
	token, _ := loginAs(t, r, "bob")
	w := doJSON(t, r, http.MethodPost, "/api/me/vehicles", token, map[string]string{"plate_no": "京A11111"})
	if w.Code != http.StatusCreated {
		t.Fatalf("add vehicle: status %d body %s", w.Code, w.Body.String())
	}
	var created struct {
		Data struct {
			ID uint `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &created)

	w = doJSON(t, r, http.MethodGet, "/api/me/vehicles", token, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("list vehicles: status %d", w.Code)
	}

	w = doJSON(t, r, http.MethodPost, "/api/me/vehicles", token, map[string]string{"plate_no": "京A11111"})
	if w.Code != http.StatusConflict {
		t.Fatalf("duplicate: status %d", w.Code)
	}

	w = doJSON(t, r, http.MethodDelete, "/api/me/vehicles/"+strconv.FormatUint(uint64(created.Data.ID), 10), token, nil)
	if w.Code != http.StatusNoContent {
		t.Fatalf("delete: status %d", w.Code)
	}
}

func TestAdminGuardNonAdmin(t *testing.T) {
	r, _, _, _, _ := newTestServer(t)
	token, _ := loginAs(t, r, "carl")
	w := doJSON(t, r, http.MethodGet, "/api/admin/users", token, nil)
	if w.Code != http.StatusForbidden {
		t.Fatalf("non-admin admin route: status %d", w.Code)
	}
}

func TestAdminUserManagement(t *testing.T) {
	r, svc, _, _, _ := newTestServer(t)
	if err := svc.EnsureAdmin("stub-openid-admin"); err != nil {
		t.Fatalf("ensure admin: %v", err)
	}
	adminToken, _ := loginAs(t, r, "admin") // openid stub-openid-admin
	_, targetID := loginAs(t, r, "target")

	w := doJSON(t, r, http.MethodPost, "/api/admin/users/"+strconv.FormatUint(uint64(targetID), 10)+"/roles", adminToken, map[string]string{"role": "owner"})
	if w.Code != http.StatusNoContent {
		t.Fatalf("grant role: status %d body %s", w.Code, w.Body.String())
	}
	w = doJSON(t, r, http.MethodPost, "/api/admin/users/"+strconv.FormatUint(uint64(targetID), 10)+"/status", adminToken, map[string]string{"status": "frozen"})
	if w.Code != http.StatusNoContent {
		t.Fatalf("freeze: status %d", w.Code)
	}
	w = doJSON(t, r, http.MethodPost, "/api/auth/wechat/login", "", map[string]string{"code": "target"})
	if w.Code != http.StatusForbidden {
		t.Fatalf("frozen login: status %d", w.Code)
	}
	w = doJSON(t, r, http.MethodGet, "/api/admin/users?q=", adminToken, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("search users: status %d", w.Code)
	}
}

func TestStaleTokenReturns401(t *testing.T) {
	r, _, db, _, _ := newTestServer(t)
	token, id := loginAs(t, r, "stale-user")

	// Verify the token works before deletion.
	w := doJSON(t, r, http.MethodGet, "/api/me", token, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("pre-delete /api/me: status %d body %s", w.Code, w.Body.String())
	}

	// Delete the user row to simulate a stale JWT.
	if err := db.Exec("DELETE FROM users WHERE id = ?", id).Error; err != nil {
		t.Fatalf("delete user: %v", err)
	}

	// The token is still valid JWT-wise, but the user no longer exists — must be 401.
	w = doJSON(t, r, http.MethodGet, "/api/me", token, nil)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("stale token: expected 401 got %d body %s", w.Code, w.Body.String())
	}
}

func TestSpotClaimAndAvailabilityFlow(t *testing.T) {
	r, svc, _, _, _ := newTestServer(t)
	if err := svc.EnsureAdmin("stub-openid-admin"); err != nil {
		t.Fatalf("ensure admin: %v", err)
	}
	adminToken, _ := loginAs(t, r, "admin")
	ownerToken, _ := loginAs(t, r, "owner")
	renterToken, _ := loginAs(t, r, "renter")

	// admin creates a spot
	w := doJSON(t, r, http.MethodPost, "/api/admin/spots", adminToken, map[string]string{"code": "A-101", "area": "1栋", "ref_owner_name": "张三"})
	if w.Code != http.StatusCreated {
		t.Fatalf("create spot: %d %s", w.Code, w.Body.String())
	}

	// owner submits claim
	w = doJSON(t, r, http.MethodPost, "/api/me/claims", ownerToken, map[string]string{"spot_code": "A-101", "proof": "房本"})
	if w.Code != http.StatusCreated {
		t.Fatalf("submit claim: %d %s", w.Code, w.Body.String())
	}
	var claimResp struct {
		Data struct {
			ID uint `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &claimResp)

	// non-admin cannot approve
	w = doJSON(t, r, http.MethodPost, "/api/admin/claims/"+strconv.FormatUint(uint64(claimResp.Data.ID), 10)+"/approve", ownerToken, nil)
	if w.Code != http.StatusForbidden {
		t.Fatalf("non-admin approve: %d", w.Code)
	}
	// admin approves
	w = doJSON(t, r, http.MethodPost, "/api/admin/claims/"+strconv.FormatUint(uint64(claimResp.Data.ID), 10)+"/approve", adminToken, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("approve: %d %s", w.Code, w.Body.String())
	}

	// owner lists own spots
	w = doJSON(t, r, http.MethodGet, "/api/me/spots", ownerToken, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("my spots: %d", w.Code)
	}
	var spotsResp struct {
		Data []struct {
			ID              uint   `json:"id"`
			OwnershipStatus string `json:"ownership_status"`
		} `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &spotsResp)
	if len(spotsResp.Data) != 1 || spotsResp.Data[0].OwnershipStatus != "confirmed" {
		t.Fatalf("my spots: %+v", spotsResp.Data)
	}
	spotID := spotsResp.Data[0].ID

	// owner adds a one_off availability rule
	w = doJSON(t, r, http.MethodPost, "/api/me/spots/"+strconv.FormatUint(uint64(spotID), 10)+"/availability", ownerToken, map[string]any{
		"kind": "one_off", "start_at": "2026-06-01T08:00:00Z", "end_at": "2026-06-01T20:00:00Z",
		"deal_mode": "auto", "unit": "hour", "price_cents": 500,
	})
	if w.Code != http.StatusCreated {
		t.Fatalf("add rule: %d %s", w.Code, w.Body.String())
	}

	// renter queries available spots in-window
	w = doJSON(t, r, http.MethodGet, "/api/spots/available?from=2026-06-01T09:00:00Z&to=2026-06-01T12:00:00Z", renterToken, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("available: %d %s", w.Code, w.Body.String())
	}
	var availResp struct {
		Data []struct {
			Spot struct {
				ID uint `json:"id"`
			} `json:"spot"`
			MatchedRules []any `json:"matched_rules"`
		} `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &availResp)
	if len(availResp.Data) != 1 || availResp.Data[0].Spot.ID != spotID || len(availResp.Data[0].MatchedRules) != 1 {
		t.Fatalf("available: %+v", availResp.Data)
	}
	// out-of-window => empty
	w = doJSON(t, r, http.MethodGet, "/api/spots/available?from=2026-06-05T09:00:00Z&to=2026-06-05T12:00:00Z", renterToken, nil)
	var emptyResp struct {
		Data []any `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &emptyResp)
	if len(emptyResp.Data) != 0 {
		t.Fatalf("expected empty: %+v", emptyResp.Data)
	}
	// missing from/to => 400
	w = doJSON(t, r, http.MethodGet, "/api/spots/available", renterToken, nil)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("missing window: %d", w.Code)
	}
	// spot detail
	w = doJSON(t, r, http.MethodGet, "/api/spots/"+strconv.FormatUint(uint64(spotID), 10), renterToken, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("detail: %d %s", w.Code, w.Body.String())
	}
}

func TestAdminImportSpots(t *testing.T) {
	r, svc, _, _, _ := newTestServer(t)
	if err := svc.EnsureAdmin("stub-openid-admin"); err != nil {
		t.Fatalf("ensure admin: %v", err)
	}
	adminToken, _ := loginAs(t, r, "admin")
	w := doJSON(t, r, http.MethodPost, "/api/admin/spots/import", adminToken, map[string]any{
		"items": []map[string]string{
			{"code": "C-1", "area": "3栋", "ref_owner_name": "甲"},
			{"code": "C-2", "area": "3栋", "ref_owner_name": "乙"},
		},
	})
	if w.Code != http.StatusOK {
		t.Fatalf("import: %d %s", w.Code, w.Body.String())
	}
	var resp struct {
		Data struct {
			Created int
			Updated int
		} `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &resp)
	if resp.Data.Created != 2 {
		t.Fatalf("import counts: %+v", resp.Data)
	}
}

// helper: setup a confirmed-active spot with owner and a rule, returning tokens/IDs.
func setupSpotWithOwnerAndRule(t *testing.T, db *gorm.DB, spotCode string, ownerUserID uint, dealMode string) (spotID uint, ruleID uint) {
	t.Helper()
	sp := &spot.ParkingSpot{
		Code:            spotCode,
		Area:            "Test",
		RefOwnerName:    "owner",
		OwnerUserID:     ownerUserID,
		OwnershipStatus: spot.OwnershipConfirmed,
		Status:          spot.SpotActive,
	}
	if err := spot.NewSpotRepository(db).Create(sp); err != nil {
		t.Fatalf("create spot: %v", err)
	}
	startAt := time.Date(2026, 6, 1, 8, 0, 0, 0, time.UTC)
	endAt := time.Date(2026, 6, 1, 20, 0, 0, 0, time.UTC)
	rule := &spot.AvailabilityRule{
		SpotID:     sp.ID,
		Kind:       spot.RuleOneOff,
		StartAt:    &startAt,
		EndAt:      &endAt,
		DealMode:   dealMode,
		Unit:       spot.UnitHour,
		PriceCents: 500,
		Status:     "active",
	}
	if err := spot.NewRuleRepository(db).Create(rule); err != nil {
		t.Fatalf("create rule: %v", err)
	}
	return sp.ID, rule.ID
}

func TestBookingAutoFlow(t *testing.T) {
	r, usvc, db, _, _ := newTestServer(t)
	if err := usvc.EnsureAdmin("stub-openid-admin"); err != nil {
		t.Fatalf("ensure admin: %v", err)
	}
	adminToken, _ := loginAs(t, r, "admin")

	// Create owner user via login
	_, ownerID := loginAs(t, r, "booking-owner-auto")
	spotID, _ := setupSpotWithOwnerAndRule(t, db, "AUTO-1", ownerID, spot.DealAuto)

	// Renter login and add vehicle
	renterToken, _ := loginAs(t, r, "booking-renter-auto")
	w := doJSON(t, r, http.MethodPost, "/api/me/vehicles", renterToken, map[string]string{"plate_no": "沪B11111"})
	if w.Code != http.StatusCreated {
		t.Fatalf("add vehicle: %d %s", w.Code, w.Body.String())
	}
	var vehicleResp struct {
		Data struct {
			ID uint `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &vehicleResp)
	vehicleID := vehicleResp.Data.ID

	// POST /api/bookings
	w = doJSON(t, r, http.MethodPost, "/api/bookings", renterToken, map[string]any{
		"spot_id":    spotID,
		"vehicle_id": vehicleID,
		"start":      "2026-06-01T09:00:00Z",
		"end":        "2026-06-01T12:00:00Z",
	})
	if w.Code != http.StatusCreated {
		t.Fatalf("create booking: %d %s", w.Code, w.Body.String())
	}
	var bookingResp struct {
		Data struct {
			Booking struct {
				ID     uint   `json:"id"`
				Status string `json:"status"`
			} `json:"booking"`
			Pass *struct {
				PassCode string `json:"pass_code"`
			} `json:"pass"`
		} `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &bookingResp)
	if bookingResp.Data.Booking.Status != "confirmed" {
		t.Fatalf("expected confirmed, got %s", bookingResp.Data.Booking.Status)
	}
	if bookingResp.Data.Pass == nil || bookingResp.Data.Pass.PassCode == "" {
		t.Fatalf("expected non-empty pass_code, got %+v", bookingResp.Data.Pass)
	}
	bookingID := bookingResp.Data.Booking.ID
	passCode := bookingResp.Data.Pass.PassCode

	// GET /api/bookings/:id
	w = doJSON(t, r, http.MethodGet, "/api/bookings/"+strconv.FormatUint(uint64(bookingID), 10), renterToken, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("get booking: %d %s", w.Code, w.Body.String())
	}

	// Admin enter
	w = doJSON(t, r, http.MethodPost, "/api/admin/passes/"+passCode+"/enter", adminToken, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("enter: %d %s", w.Code, w.Body.String())
	}
	var enterResp struct {
		Data struct {
			Booking struct {
				Status string `json:"status"`
			} `json:"booking"`
		} `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &enterResp)
	if enterResp.Data.Booking.Status != "in_progress" {
		t.Fatalf("expected in_progress after enter, got %s", enterResp.Data.Booking.Status)
	}

	// Admin exit
	w = doJSON(t, r, http.MethodPost, "/api/admin/passes/"+passCode+"/exit", adminToken, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("exit: %d %s", w.Code, w.Body.String())
	}
	var exitResp struct {
		Data struct {
			Booking struct {
				Status string `json:"status"`
			} `json:"booking"`
		} `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &exitResp)
	if exitResp.Data.Booking.Status != "completed" {
		t.Fatalf("expected completed after exit, got %s", exitResp.Data.Booking.Status)
	}

	// Now test approval-mode spot
	_, owner2ID := loginAs(t, r, "booking-owner2-approval")
	spot2ID, _ := setupSpotWithOwnerAndRule(t, db, "APPR-1", owner2ID, spot.DealApproval)
	owner2Token, _ := loginAs(t, r, "booking-owner2-approval")

	// Renter books approval spot
	w = doJSON(t, r, http.MethodPost, "/api/bookings", renterToken, map[string]any{
		"spot_id":    spot2ID,
		"vehicle_id": vehicleID,
		"start":      "2026-06-01T09:00:00Z",
		"end":        "2026-06-01T12:00:00Z",
	})
	if w.Code != http.StatusCreated {
		t.Fatalf("approval booking: %d %s", w.Code, w.Body.String())
	}
	var apprBookingResp struct {
		Data struct {
			Booking struct {
				ID     uint   `json:"id"`
				Status string `json:"status"`
			} `json:"booking"`
			Pass interface{} `json:"pass"`
		} `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &apprBookingResp)
	if apprBookingResp.Data.Booking.Status != "pending_approval" {
		t.Fatalf("expected pending_approval, got %s", apprBookingResp.Data.Booking.Status)
	}
	if apprBookingResp.Data.Pass != nil {
		t.Fatalf("expected null pass for approval booking, got %v", apprBookingResp.Data.Pass)
	}
	apprBookingID := apprBookingResp.Data.Booking.ID

	// Non-owner tries to approve => 403
	w = doJSON(t, r, http.MethodPost, "/api/bookings/"+strconv.FormatUint(uint64(apprBookingID), 10)+"/approve", renterToken, nil)
	if w.Code != http.StatusForbidden {
		t.Fatalf("non-owner approve should be 403, got %d %s", w.Code, w.Body.String())
	}

	// Owner approves => 200 confirmed+pass
	w = doJSON(t, r, http.MethodPost, "/api/bookings/"+strconv.FormatUint(uint64(apprBookingID), 10)+"/approve", owner2Token, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("owner approve: %d %s", w.Code, w.Body.String())
	}
	var approvedResp struct {
		Data struct {
			Booking struct {
				Status string `json:"status"`
			} `json:"booking"`
			Pass *struct {
				PassCode string `json:"pass_code"`
			} `json:"pass"`
		} `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &approvedResp)
	if approvedResp.Data.Booking.Status != "confirmed" {
		t.Fatalf("after approve, expected confirmed got %s", approvedResp.Data.Booking.Status)
	}
	if approvedResp.Data.Pass == nil || approvedResp.Data.Pass.PassCode == "" {
		t.Fatalf("expected pass after approve")
	}
}

func TestBookingCancel(t *testing.T) {
	r, usvc, db, _, _ := newTestServer(t)
	if err := usvc.EnsureAdmin("stub-openid-admin"); err != nil {
		t.Fatalf("ensure admin: %v", err)
	}
	adminToken, _ := loginAs(t, r, "admin")

	_, ownerID := loginAs(t, r, "cancel-owner")
	spotID, _ := setupSpotWithOwnerAndRule(t, db, "CANCEL-1", ownerID, spot.DealAuto)

	renterToken, _ := loginAs(t, r, "cancel-renter")
	w := doJSON(t, r, http.MethodPost, "/api/me/vehicles", renterToken, map[string]string{"plate_no": "粤A22222"})
	if w.Code != http.StatusCreated {
		t.Fatalf("add vehicle: %d %s", w.Code, w.Body.String())
	}
	var vResp struct {
		Data struct {
			ID uint `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &vResp)

	// Book
	w = doJSON(t, r, http.MethodPost, "/api/bookings", renterToken, map[string]any{
		"spot_id":    spotID,
		"vehicle_id": vResp.Data.ID,
		"start":      "2026-06-01T09:00:00Z",
		"end":        "2026-06-01T12:00:00Z",
	})
	if w.Code != http.StatusCreated {
		t.Fatalf("create booking: %d %s", w.Code, w.Body.String())
	}
	var br struct {
		Data struct {
			Booking struct {
				ID uint `json:"id"`
			} `json:"booking"`
			Pass *struct {
				PassCode string `json:"pass_code"`
			} `json:"pass"`
		} `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &br)
	bookingID := br.Data.Booking.ID
	passCode := br.Data.Pass.PassCode

	// Cancel
	w = doJSON(t, r, http.MethodPost, "/api/bookings/"+strconv.FormatUint(uint64(bookingID), 10)+"/cancel", renterToken, map[string]string{"note": "changed mind"})
	if w.Code != http.StatusOK {
		t.Fatalf("cancel: %d %s", w.Code, w.Body.String())
	}
	var cancelResp struct {
		Data struct {
			Status string `json:"status"`
		} `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &cancelResp)
	if cancelResp.Data.Status != "cancelled" {
		t.Fatalf("expected cancelled, got %s", cancelResp.Data.Status)
	}

	// Enter with revoked pass => should fail (non-200)
	w = doJSON(t, r, http.MethodPost, "/api/admin/passes/"+passCode+"/enter", adminToken, nil)
	if w.Code == http.StatusOK {
		t.Fatalf("enter after cancel should fail, got 200")
	}
}

func TestVisitorFlow(t *testing.T) {
	r, _, db, _, _ := newTestServer(t)

	// Create owner via login and set up spot
	_, ownerID := loginAs(t, r, "visitor-owner")
	ownerToken, _ := loginAs(t, r, "visitor-owner")
	sp := &spot.ParkingSpot{
		Code:            "VIS-1",
		Area:            "Test",
		RefOwnerName:    "visitor-owner",
		OwnerUserID:     ownerID,
		OwnershipStatus: spot.OwnershipConfirmed,
		Status:          spot.SpotActive,
	}
	if err := spot.NewSpotRepository(db).Create(sp); err != nil {
		t.Fatalf("create spot: %v", err)
	}
	spotID := sp.ID

	// Owner creates visitor link
	w := doJSON(t, r, http.MethodPost, "/api/me/spots/"+strconv.FormatUint(uint64(spotID), 10)+"/visitor-links", ownerToken, map[string]any{
		"max_uses":    1,
		"valid_hours": 48,
	})
	if w.Code != http.StatusCreated {
		t.Fatalf("create visitor link: %d %s", w.Code, w.Body.String())
	}
	var linkResp struct {
		Data struct {
			Token string `json:"token"`
		} `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &linkResp)
	token := linkResp.Data.Token
	if token == "" {
		t.Fatalf("expected token in response")
	}

	// No-auth GET /api/visitor/links/:token => 200
	w = doJSON(t, r, http.MethodGet, "/api/visitor/links/"+token, "", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("visitor get link: %d %s", w.Code, w.Body.String())
	}

	// POST /api/visitor/links/:token/bookings => 201 confirmed, amount_cents==0
	w = doJSON(t, r, http.MethodPost, "/api/visitor/links/"+token+"/bookings", "", map[string]any{
		"visitor_name":  "客人",
		"visitor_phone": "13800000001",
		"visitor_plate": "京A9999",
		"start":         "2026-06-01T09:00:00Z",
		"end":           "2026-06-01T12:00:00Z",
	})
	if w.Code != http.StatusCreated {
		t.Fatalf("visitor create booking: %d %s", w.Code, w.Body.String())
	}
	var vBookingResp struct {
		Data struct {
			Booking struct {
				Status      string `json:"status"`
				AmountCents int64  `json:"amount_cents"`
			} `json:"booking"`
			Pass *struct {
				PassCode string `json:"pass_code"`
			} `json:"pass"`
		} `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &vBookingResp)
	if vBookingResp.Data.Booking.Status != "confirmed" {
		t.Fatalf("visitor booking status: expected confirmed, got %s", vBookingResp.Data.Booking.Status)
	}
	if vBookingResp.Data.Booking.AmountCents != 0 {
		t.Fatalf("visitor booking amount: expected 0, got %d", vBookingResp.Data.Booking.AmountCents)
	}
	if vBookingResp.Data.Pass == nil || vBookingResp.Data.Pass.PassCode == "" {
		t.Fatalf("expected pass_code for visitor booking")
	}
	visitorPassCode := vBookingResp.Data.Pass.PassCode

	// Second POST (over max_uses) => 409
	w = doJSON(t, r, http.MethodPost, "/api/visitor/links/"+token+"/bookings", "", map[string]any{
		"visitor_name":  "客人2",
		"visitor_phone": "13800000002",
		"visitor_plate": "京B9999",
		"start":         "2026-06-01T14:00:00Z",
		"end":           "2026-06-01T16:00:00Z",
	})
	if w.Code != http.StatusConflict {
		t.Fatalf("second visitor booking should be 409, got %d %s", w.Code, w.Body.String())
	}

	// GET /api/visitor/passes/:passCode => 200
	w = doJSON(t, r, http.MethodGet, "/api/visitor/passes/"+visitorPassCode, "", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("visitor get pass: %d %s", w.Code, w.Body.String())
	}
}

func TestSweepsViaService(t *testing.T) {
	_, _, db, _, svc := newTestServer(t)

	// Insert a confirmed-active spot
	sp := &spot.ParkingSpot{
		Code:            "SWEEP-1",
		Area:            "Test",
		OwnerUserID:     999,
		OwnershipStatus: spot.OwnershipConfirmed,
		Status:          spot.SpotActive,
	}
	if err := spot.NewSpotRepository(db).Create(sp); err != nil {
		t.Fatalf("create spot: %v", err)
	}

	// Insert an in_progress booking with end_at in the past
	pastEnd := time.Now().UTC().Add(-2 * time.Hour)
	pastStart := pastEnd.Add(-1 * time.Hour)
	b := &booking.Booking{
		SpotID:       sp.ID,
		RenterUserID: 888,
		Source:       booking.SourceRenter,
		StartAt:      pastStart,
		EndAt:        pastEnd,
		Status:       booking.StatusInProgress,
	}
	br := booking.NewBookingRepository(db)
	if err := br.Create(b); err != nil {
		t.Fatalf("create booking: %v", err)
	}

	// RunOverdueSweep should mark it overdue
	count, err := svc.RunOverdueSweep(time.Now().UTC())
	if err != nil {
		t.Fatalf("RunOverdueSweep: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected 1 overdue, got %d", count)
	}

	// Re-fetch booking and verify status
	updated, err := br.FindByID(b.ID)
	if err != nil {
		t.Fatalf("find booking: %v", err)
	}
	if updated == nil || updated.Status != booking.StatusOverdue {
		t.Fatalf("expected overdue status, got %v", updated)
	}
}

// ---- New integration tests for Task 14 ----

// runAutoBookingFlow creates an auto booking, enters, and exits it.
// Returns (renterToken, renterID, passCode, bookingID, period).
func runAutoBookingFlow(t *testing.T, ts *testServer, renterCode, ownerCode, spotCode, plateNo string) (renterToken string, renterID uint, passCode string, bookingID uint, period string) {
	t.Helper()
	r := ts.engine
	db := ts.db

	// Create admin
	if err := ts.userSvc.EnsureAdmin("stub-openid-admin"); err != nil {
		t.Fatalf("ensure admin: %v", err)
	}
	adminToken, _ := loginAs(t, r, "admin")

	// Create owner and spot with rule
	_, ownerID := loginAs(t, r, ownerCode)
	sID, _ := setupSpotWithOwnerAndRule(t, db, spotCode, ownerID, spot.DealAuto)

	// Renter login and add vehicle
	renterToken, renterID = loginAs(t, r, renterCode)
	w := doJSON(t, r, http.MethodPost, "/api/me/vehicles", renterToken, map[string]string{"plate_no": plateNo})
	if w.Code != http.StatusCreated {
		t.Fatalf("add vehicle: %d %s", w.Code, w.Body.String())
	}
	var vResp struct {
		Data struct{ ID uint `json:"id"` } `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &vResp)

	// Book
	w = doJSON(t, r, http.MethodPost, "/api/bookings", renterToken, map[string]any{
		"spot_id":    sID,
		"vehicle_id": vResp.Data.ID,
		"start":      "2026-06-01T09:00:00Z",
		"end":        "2026-06-01T12:00:00Z",
	})
	if w.Code != http.StatusCreated {
		t.Fatalf("create booking: %d %s", w.Code, w.Body.String())
	}
	var bResp struct {
		Data struct {
			Booking struct {
				ID     uint   `json:"id"`
				Status string `json:"status"`
			} `json:"booking"`
			Pass *struct{ PassCode string `json:"pass_code"` } `json:"pass"`
		} `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &bResp)
	passCode = bResp.Data.Pass.PassCode
	bookingID = bResp.Data.Booking.ID

	// Enter
	w = doJSON(t, r, http.MethodPost, "/api/admin/passes/"+passCode+"/enter", adminToken, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("enter: %d %s", w.Code, w.Body.String())
	}
	// Exit
	w = doJSON(t, r, http.MethodPost, "/api/admin/passes/"+passCode+"/exit", adminToken, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("exit: %d %s", w.Code, w.Body.String())
	}
	period = time.Now().UTC().Format("2006-01")
	return
}

func TestBillingOnExit(t *testing.T) {
	ts := newFullTestServer(t)
	r := ts.engine

	_, renterID, _, _, period := runAutoBookingFlow(t, ts, "billing-renter", "billing-owner", "BILL-1", "京C11111")

	// Renter should see 1 billing record
	renterToken, _ := loginAs(t, r, "billing-renter")
	w := doJSON(t, r, http.MethodGet, "/api/me/billing?as=renter&period="+period, renterToken, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("renter billing: %d %s", w.Code, w.Body.String())
	}
	var billingResp struct {
		Data []struct {
			RenterUserID uint `json:"renter_user_id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &billingResp)
	if len(billingResp.Data) < 1 {
		t.Fatalf("expected >=1 billing record for renter, got %d (renterID=%d)", len(billingResp.Data), renterID)
	}

	// Admin sees same period via /admin/billing
	if err := ts.userSvc.EnsureAdmin("stub-openid-admin"); err != nil {
		t.Fatalf("ensure admin: %v", err)
	}
	adminToken, _ := loginAs(t, r, "admin")
	w = doJSON(t, r, http.MethodGet, "/api/admin/billing?period="+period, adminToken, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("admin billing: %d %s", w.Code, w.Body.String())
	}
	var adminBillingResp struct {
		Data []any `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &adminBillingResp)
	if len(adminBillingResp.Data) < 1 {
		t.Fatalf("expected >=1 billing record in admin view, got %d", len(adminBillingResp.Data))
	}
}

func TestOverdueAddsCreditEvent(t *testing.T) {
	ts := newFullTestServer(t)
	r := ts.engine
	db := ts.db

	// Create renter user
	renterToken, renterID := loginAs(t, r, "overdue-renter")

	// Insert a spot
	sp := &spot.ParkingSpot{
		Code:            "OVERDUE-SPOT",
		Area:            "Test",
		OwnerUserID:     999,
		OwnershipStatus: spot.OwnershipConfirmed,
		Status:          spot.SpotActive,
	}
	if err := spot.NewSpotRepository(db).Create(sp); err != nil {
		t.Fatalf("create spot: %v", err)
	}

	// Insert an in_progress booking with end_at in the past
	pastEnd := time.Now().UTC().Add(-2 * time.Hour)
	pastStart := pastEnd.Add(-1 * time.Hour)
	b := &booking.Booking{
		SpotID:       sp.ID,
		RenterUserID: renterID,
		Source:       booking.SourceRenter,
		StartAt:      pastStart,
		EndAt:        pastEnd,
		Status:       booking.StatusInProgress,
	}
	if err := booking.NewBookingRepository(db).Create(b); err != nil {
		t.Fatalf("create booking: %v", err)
	}

	// Run overdue sweep
	count, err := ts.bookingSvc.RunOverdueSweep(time.Now().UTC())
	if err != nil {
		t.Fatalf("RunOverdueSweep: %v", err)
	}
	if count < 1 {
		t.Fatalf("expected >=1 overdue, got %d", count)
	}

	// Check credit via HTTP
	w := doJSON(t, r, http.MethodGet, "/api/me/credit", renterToken, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("credit: %d %s", w.Code, w.Body.String())
	}
	var creditResp struct {
		Data struct {
			Score  int `json:"score"`
			Events []struct {
				Delta int `json:"delta"`
			} `json:"events"`
		} `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &creditResp)
	if creditResp.Data.Score >= 100 {
		t.Fatalf("expected score < 100 after overdue, got %d", creditResp.Data.Score)
	}
	if len(creditResp.Data.Events) == 0 {
		t.Fatalf("expected >=1 credit event, got 0")
	}
}

func TestAdminCreditAdjust(t *testing.T) {
	ts := newFullTestServer(t)
	r := ts.engine

	// Admin setup
	if err := ts.userSvc.EnsureAdmin("stub-openid-admin"); err != nil {
		t.Fatalf("ensure admin: %v", err)
	}
	adminToken, _ := loginAs(t, r, "admin")
	targetToken, targetID := loginAs(t, r, "credit-target")

	// Admin adjusts credit
	w := doJSON(t, r, http.MethodPost,
		"/api/admin/users/"+strconv.FormatUint(uint64(targetID), 10)+"/credit",
		adminToken,
		map[string]any{"delta": -3, "note": "test penalty"},
	)
	if w.Code != http.StatusOK {
		t.Fatalf("admin adjust: %d %s", w.Code, w.Body.String())
	}

	// Target user sees reduced score
	w = doJSON(t, r, http.MethodGet, "/api/me/credit", targetToken, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("credit: %d %s", w.Code, w.Body.String())
	}
	var creditResp struct {
		Data struct {
			Score  int   `json:"score"`
			Events []any `json:"events"`
		} `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &creditResp)
	if creditResp.Data.Score != 97 {
		t.Fatalf("expected score 97, got %d", creditResp.Data.Score)
	}
	if len(creditResp.Data.Events) == 0 {
		t.Fatalf("expected >=1 event, got 0")
	}

	// Admin queries audit logs for credit.admin_adjust
	w = doJSON(t, r, http.MethodGet, "/api/admin/audit-logs?action=credit.admin_adjust", adminToken, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("audit logs: %d %s", w.Code, w.Body.String())
	}
	var auditResp struct {
		Data []any `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &auditResp)
	if len(auditResp.Data) < 1 {
		t.Fatalf("expected >=1 audit entry for credit.admin_adjust, got %d", len(auditResp.Data))
	}
}

func TestDisputeFlow(t *testing.T) {
	ts := newFullTestServer(t)
	r := ts.engine
	db := ts.db

	// Admin setup
	if err := ts.userSvc.EnsureAdmin("stub-openid-admin"); err != nil {
		t.Fatalf("ensure admin: %v", err)
	}
	adminToken, _ := loginAs(t, r, "admin")

	// Create renter and booking
	renterToken, renterID := loginAs(t, r, "dispute-renter")

	sp := &spot.ParkingSpot{
		Code:            "DISPUTE-SPOT",
		Area:            "Test",
		OwnerUserID:     999,
		OwnershipStatus: spot.OwnershipConfirmed,
		Status:          spot.SpotActive,
	}
	if err := spot.NewSpotRepository(db).Create(sp); err != nil {
		t.Fatalf("create spot: %v", err)
	}
	b := &booking.Booking{
		SpotID:       sp.ID,
		RenterUserID: renterID,
		Source:       booking.SourceRenter,
		StartAt:      time.Now().UTC(),
		EndAt:        time.Now().UTC().Add(2 * time.Hour),
		Status:       booking.StatusConfirmed,
	}
	if err := booking.NewBookingRepository(db).Create(b); err != nil {
		t.Fatalf("create booking: %v", err)
	}

	// Renter creates dispute
	w := doJSON(t, r, http.MethodPost,
		"/api/bookings/"+strconv.FormatUint(uint64(b.ID), 10)+"/disputes",
		renterToken,
		map[string]string{"description": "there was an issue"},
	)
	if w.Code != http.StatusCreated {
		t.Fatalf("create dispute: %d %s", w.Code, w.Body.String())
	}
	var disputeResp struct {
		Data struct {
			ID     uint   `json:"id"`
			Status string `json:"status"`
		} `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &disputeResp)
	disputeID := disputeResp.Data.ID
	if disputeResp.Data.Status != "open" {
		t.Fatalf("expected open, got %s", disputeResp.Data.Status)
	}

	// Admin processes
	w = doJSON(t, r, http.MethodPost,
		"/api/admin/disputes/"+strconv.FormatUint(uint64(disputeID), 10)+"/process",
		adminToken, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("process dispute: %d %s", w.Code, w.Body.String())
	}

	// Admin resolves
	w = doJSON(t, r, http.MethodPost,
		"/api/admin/disputes/"+strconv.FormatUint(uint64(disputeID), 10)+"/resolve",
		adminToken,
		map[string]string{"resolution": "refunded"},
	)
	if w.Code != http.StatusOK {
		t.Fatalf("resolve dispute: %d %s", w.Code, w.Body.String())
	}

	// Admin audit logs should have dispute.resolve
	w = doJSON(t, r, http.MethodGet, "/api/admin/audit-logs?action=dispute.resolve", adminToken, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("audit logs: %d %s", w.Code, w.Body.String())
	}
	var auditResp struct {
		Data []any `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &auditResp)
	if len(auditResp.Data) < 1 {
		t.Fatalf("expected >=1 audit entry for dispute.resolve, got %d", len(auditResp.Data))
	}
}

func TestNotificationsPersist(t *testing.T) {
	ts := newFullTestServer(t)
	r := ts.engine

	// Run auto flow which triggers booking lifecycle notifications
	renterToken, _, _, _, _ := runAutoBookingFlow(t, ts, "notif-renter", "notif-owner", "NOTIF-1", "京D11111")

	// Re-login to get a fresh token (runAutoBookingFlow may have changed state)
	renterToken, _ = loginAs(t, r, "notif-renter")

	// GET /api/me/notifications should return >=1 row
	w := doJSON(t, r, http.MethodGet, "/api/me/notifications", renterToken, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("notifications: %d %s", w.Code, w.Body.String())
	}
	var notifResp struct {
		Data []any `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &notifResp)
	if len(notifResp.Data) < 1 {
		t.Fatalf("expected >=1 notification, got %d", len(notifResp.Data))
	}
}

func TestAuditLogQuery(t *testing.T) {
	ts := newFullTestServer(t)
	r := ts.engine

	// Admin setup
	if err := ts.userSvc.EnsureAdmin("stub-openid-admin"); err != nil {
		t.Fatalf("ensure admin: %v", err)
	}
	adminToken, adminID := loginAs(t, r, "admin")
	_, targetID := loginAs(t, r, "audit-target")

	// Admin grants role to target
	w := doJSON(t, r, http.MethodPost,
		"/api/admin/users/"+strconv.FormatUint(uint64(targetID), 10)+"/roles",
		adminToken,
		map[string]string{"role": "owner"},
	)
	if w.Code != http.StatusNoContent {
		t.Fatalf("grant role: %d %s", w.Code, w.Body.String())
	}

	// Query audit logs for user.grant_role
	w = doJSON(t, r, http.MethodGet, "/api/admin/audit-logs?action=user.grant_role", adminToken, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("audit logs: %d %s", w.Code, w.Body.String())
	}
	var auditResp struct {
		Data []struct {
			Action      string `json:"action"`
			ActorUserID uint   `json:"actor_user_id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &auditResp)
	if len(auditResp.Data) < 1 {
		t.Fatalf("expected >=1 audit entry, got 0 (adminID=%d, targetID=%d)", adminID, targetID)
	}
	if auditResp.Data[0].Action != "user.grant_role" {
		t.Fatalf("expected action user.grant_role, got %s", auditResp.Data[0].Action)
	}
}

func TestBillingExportCSV(t *testing.T) {
	ts := newFullTestServer(t)
	r := ts.engine

	// Run auto booking to generate a billing record
	_, _, _, _, period := runAutoBookingFlow(t, ts, "csv-renter", "csv-owner", "CSV-1", "京E11111")

	// Admin export
	if err := ts.userSvc.EnsureAdmin("stub-openid-admin"); err != nil {
		t.Fatalf("ensure admin: %v", err)
	}
	adminToken, _ := loginAs(t, r, "admin")

	w := doJSON(t, r, http.MethodGet, "/api/admin/billing/export?period="+period, adminToken, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("export: %d %s", w.Code, w.Body.String())
	}
	ct := w.Header().Get("Content-Type")
	if !strings.Contains(ct, "text/csv") {
		t.Fatalf("expected Content-Type text/csv, got %s", ct)
	}
	body := w.Body.String()
	if !strings.HasPrefix(body, "booking_id,renter_user_id,owner_user_id,amount_cents,period,created_at") {
		t.Fatalf("unexpected CSV header: %s", body[:min(len(body), 100)])
	}
	lines := strings.Split(strings.TrimSpace(body), "\n")
	if len(lines) < 2 {
		t.Fatalf("expected >=2 lines in CSV (header + data), got %d", len(lines))
	}
}

// Silence linter warning about unused slog import.
var _ = slog.Default
var _ = io.Discard

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
