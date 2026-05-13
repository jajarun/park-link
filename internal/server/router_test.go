package server_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	pjwt "github.com/majh/park-link/internal/platform/jwt"
	"github.com/majh/park-link/internal/platform/middleware"
	"github.com/majh/park-link/internal/platform/wechat"
	"github.com/majh/park-link/internal/server"
	"github.com/majh/park-link/internal/spot"
	"github.com/majh/park-link/internal/testsupport"
	"github.com/majh/park-link/internal/user"
)

func newTestServer(t *testing.T) (*gin.Engine, *user.Service, *gorm.DB, *spot.Service) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	db := testsupport.NewDB(t)
	userRepo := user.NewUserRepository(db)
	jm := pjwt.NewManager("test-secret", time.Hour)
	usvc := user.NewService(userRepo, user.NewVehicleRepository(db), wechat.NewStubClient(), jm, 100)
	ssvc := spot.NewService(spot.NewSpotRepository(db), spot.NewClaimRepository(db), spot.NewRuleRepository(db), userRepo, db)
	auth := middleware.NewAuth(jm, func(id uint) (middleware.AuthUser, error) {
		u, err := userRepo.FindByID(id)
		if u == nil {
			return nil, err
		}
		return u, err
	})
	eng := server.New(server.Deps{Auth: auth, UserHandler: user.NewHandler(usvc, auth), SpotHandler: spot.NewHandler(ssvc, auth)})
	return eng, usvc, db, ssvc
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
	r, _, _, _ := newTestServer(t)
	w := doJSON(t, r, http.MethodGet, "/healthz", "", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("status %d", w.Code)
	}
}

func TestLoginThenGetMe(t *testing.T) {
	r, _, _, _ := newTestServer(t)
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
	r, _, _, _ := newTestServer(t)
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
	r, _, _, _ := newTestServer(t)
	token, _ := loginAs(t, r, "carl")
	w := doJSON(t, r, http.MethodGet, "/api/admin/users", token, nil)
	if w.Code != http.StatusForbidden {
		t.Fatalf("non-admin admin route: status %d", w.Code)
	}
}

func TestAdminUserManagement(t *testing.T) {
	r, svc, _, _ := newTestServer(t)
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
	r, _, db, _ := newTestServer(t)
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
	r, svc, _, _ := newTestServer(t)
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
			Spot         struct{ ID uint `json:"id"` } `json:"spot"`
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
	r, svc, _, _ := newTestServer(t)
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
