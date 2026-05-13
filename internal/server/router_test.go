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
	"github.com/majh/park-link/internal/testsupport"
	"github.com/majh/park-link/internal/user"
)

func newTestServer(t *testing.T) (*gin.Engine, *user.Service, *gorm.DB) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	db := testsupport.NewDB(t)
	userRepo := user.NewUserRepository(db)
	jm := pjwt.NewManager("test-secret", time.Hour)
	svc := user.NewService(userRepo, user.NewVehicleRepository(db), wechat.NewStubClient(), jm, 100)
	finder := func(id uint) (middleware.AuthUser, error) {
		u, err := userRepo.FindByID(id)
		if u == nil {
			return nil, err
		}
		return u, err
	}
	auth := middleware.NewAuth(jm, finder)
	return server.New(server.Deps{Auth: auth, UserHandler: user.NewHandler(svc, auth)}), svc, db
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
	r, _, _ := newTestServer(t)
	w := doJSON(t, r, http.MethodGet, "/healthz", "", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("status %d", w.Code)
	}
}

func TestLoginThenGetMe(t *testing.T) {
	r, _, _ := newTestServer(t)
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
	r, _, _ := newTestServer(t)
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
	r, _, _ := newTestServer(t)
	token, _ := loginAs(t, r, "carl")
	w := doJSON(t, r, http.MethodGet, "/api/admin/users", token, nil)
	if w.Code != http.StatusForbidden {
		t.Fatalf("non-admin admin route: status %d", w.Code)
	}
}

func TestAdminUserManagement(t *testing.T) {
	r, svc, _ := newTestServer(t)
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
	r, _, db := newTestServer(t)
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
