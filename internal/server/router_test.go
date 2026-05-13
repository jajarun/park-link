package server_test

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/majh/park-link/internal/booking"
	pjwt "github.com/majh/park-link/internal/platform/jwt"
	"github.com/majh/park-link/internal/platform/middleware"
	"github.com/majh/park-link/internal/platform/notify"
	"github.com/majh/park-link/internal/platform/wechat"
	"github.com/majh/park-link/internal/server"
	"github.com/majh/park-link/internal/spot"
	"github.com/majh/park-link/internal/testsupport"
	"github.com/majh/park-link/internal/user"
)

func newTestServer(t *testing.T) (*gin.Engine, *user.Service, *gorm.DB, *spot.Service, *booking.Service) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	db := testsupport.NewDB(t)
	userRepo := user.NewUserRepository(db)
	jm := pjwt.NewManager("test-secret", time.Hour)
	usvc := user.NewService(userRepo, user.NewVehicleRepository(db), wechat.NewStubClient(), jm, 100)
	ssvc := spot.NewService(spot.NewSpotRepository(db), spot.NewClaimRepository(db), spot.NewRuleRepository(db), userRepo, db)
	notifier := notify.NewLogNotifier(slog.New(slog.NewTextHandler(io.Discard, nil)))
	bsvc := booking.NewService(
		booking.NewBookingRepository(db), booking.NewPassRepository(db), booking.NewVisitorLinkRepository(db),
		spot.NewSpotRepository(db), spot.NewRuleRepository(db),
		user.NewVehicleRepository(db),
		notifier, db,
		1000, 30, 24,
	)
	auth := middleware.NewAuth(jm, func(id uint) (middleware.AuthUser, error) {
		u, err := userRepo.FindByID(id)
		if u == nil {
			return nil, err
		}
		return u, err
	})
	eng := server.New(server.Deps{
		Auth:           auth,
		UserHandler:    user.NewHandler(usvc, auth),
		SpotHandler:    spot.NewHandler(ssvc, auth),
		BookingHandler: booking.NewHandler(bsvc, auth),
	})
	return eng, usvc, db, ssvc, bsvc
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
