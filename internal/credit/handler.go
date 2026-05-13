package credit

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/majh/park-link/internal/audit"
	"github.com/majh/park-link/internal/platform/httpx"
	"github.com/majh/park-link/internal/platform/middleware"
	"github.com/majh/park-link/internal/user"
)

// Handler handles HTTP requests related to credit scores.
type Handler struct {
	svc      *Service
	auth     *middleware.Auth
	auditLog audit.Logger
}

// NewHandler creates a new credit Handler.
func NewHandler(svc *Service, auth *middleware.Auth, auditLog audit.Logger) *Handler {
	return &Handler{svc: svc, auth: auth, auditLog: auditLog}
}

// creditEventView is the JSON representation of a single credit event.
type creditEventView struct {
	ID        uint   `json:"id"`
	Type      string `json:"type"`
	Delta     int    `json:"delta"`
	BookingID uint   `json:"booking_id"`
	Note      string `json:"note"`
	CreatedAt string `json:"created_at"` // RFC3339
}

// myCreditView bundles the current score and recent events for the caller.
type myCreditView struct {
	Score  int               `json:"score"`
	Events []creditEventView `json:"events"`
}

// toCreditEventView converts a CreditEvent to its view representation.
func toCreditEventView(e CreditEvent) creditEventView {
	return creditEventView{
		ID:        e.ID,
		Type:      e.Type,
		Delta:     e.Delta,
		BookingID: e.BookingID,
		Note:      e.Note,
		CreatedAt: e.CreatedAt.UTC().Format("2006-01-02T15:04:05Z07:00"),
	}
}

// currentUserID extracts the authenticated user's ID from the gin context.
func currentUserID(c *gin.Context) uint {
	v, ok := c.Get(middleware.CurrentUserKey)
	if !ok {
		return 0
	}
	u, _ := v.(*user.User)
	if u == nil {
		return 0
	}
	return u.ID
}

// parseID parses a named URL parameter as uint.
func parseID(c *gin.Context, param string) (uint, bool) {
	id, err := strconv.ParseUint(c.Param(param), 10, 64)
	if err != nil {
		httpx.Error(c, httpx.BadRequest("invalid_id", "invalid id: "+param))
		return 0, false
	}
	return uint(id), true
}

// RegisterRoutes wires credit-related endpoints under the given router group.
func (h *Handler) RegisterRoutes(api *gin.RouterGroup) {
	api.GET("/me/credit", h.auth.RequireAuth(), h.getMyCredit)
	api.POST("/admin/users/:id/credit", h.auth.RequireAuth(), h.auth.RequireRole(user.RoleAdmin), h.adminAdjust)
}

// getMyCredit handles GET /me/credit — returns the caller's credit score and events.
func (h *Handler) getMyCredit(c *gin.Context) {
	uid := currentUserID(c)
	score, err := h.svc.GetCurrentScore(uid)
	if err != nil {
		httpx.Error(c, err)
		return
	}
	events, err := h.svc.ListByUser(uid, 50)
	if err != nil {
		httpx.Error(c, err)
		return
	}
	views := make([]creditEventView, 0, len(events))
	for _, e := range events {
		views = append(views, toCreditEventView(e))
	}
	httpx.Respond(c, myCreditView{Score: score, Events: views})
}

// adminAdjust handles POST /admin/users/:id/credit — manually adjusts a user's credit.
func (h *Handler) adminAdjust(c *gin.Context) {
	targetID, ok := parseID(c, "id")
	if !ok {
		return
	}
	var req struct {
		Delta int    `json:"delta"`
		Note  string `json:"note"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Error(c, httpx.BadRequest("invalid_body", "invalid request body"))
		return
	}
	if req.Delta == 0 {
		httpx.Error(c, httpx.BadRequest("invalid_delta", "delta must be non-zero"))
		return
	}
	adminID := currentUserID(c)
	event, err := h.svc.AdminAdjust(c.Request.Context(), targetID, req.Delta, adminID, req.Note)
	if err != nil {
		httpx.Error(c, err)
		return
	}
	_ = h.auditLog.Log(c.Request.Context(), adminID, "credit.admin_adjust", "user", targetID, "delta="+strconv.Itoa(req.Delta))
	httpx.Respond(c, toCreditEventView(*event))
}
