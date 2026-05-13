package dispute

import (
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/majh/park-link/internal/platform/httpx"
	"github.com/majh/park-link/internal/platform/middleware"
	"github.com/majh/park-link/internal/user"
)

// disputeView is the JSON representation of a Dispute.
type disputeView struct {
	ID              uint    `json:"id"`
	InitiatorUserID uint    `json:"initiator_user_id"`
	BookingID       uint    `json:"booking_id"`
	HandlerUserID   uint    `json:"handler_user_id"`
	Description     string  `json:"description"`
	Status          string  `json:"status"`
	Resolution      string  `json:"resolution"`
	CreatedAt       string  `json:"created_at"`
	ResolvedAt      *string `json:"resolved_at"`
}

func toDisputeView(d *Dispute) disputeView {
	v := disputeView{
		ID:              d.ID,
		InitiatorUserID: d.InitiatorUserID,
		BookingID:       d.BookingID,
		HandlerUserID:   d.HandlerUserID,
		Description:     d.Description,
		Status:          d.Status,
		Resolution:      d.Resolution,
		CreatedAt:       d.CreatedAt.UTC().Format(time.RFC3339),
	}
	if d.ResolvedAt != nil {
		s := d.ResolvedAt.UTC().Format(time.RFC3339)
		v.ResolvedAt = &s
	}
	return v
}

// Handler holds the dispute HTTP handlers.
type Handler struct {
	svc  *Service
	auth *middleware.Auth
}

// NewHandler constructs a dispute Handler.
func NewHandler(svc *Service, auth *middleware.Auth) *Handler {
	return &Handler{svc: svc, auth: auth}
}

// currentUserID extracts the authenticated user's ID from the gin context.
func currentUserID(c *gin.Context) uint {
	v, _ := c.Get(middleware.CurrentUserKey)
	if u, ok := v.(*user.User); ok {
		return u.ID
	}
	return 0
}

// parseID parses a uint path parameter by name; writes a 400 error and returns false on failure.
func parseID(c *gin.Context, name string) (uint, bool) {
	v, err := strconv.ParseUint(c.Param(name), 10, 64)
	if err != nil {
		httpx.Error(c, httpx.BadRequest("invalid_id", "invalid "+name))
		return 0, false
	}
	return uint(v), true
}

// RegisterRoutes registers dispute routes on the given router group.
func (h *Handler) RegisterRoutes(api *gin.RouterGroup) {
	authed := api.Group("", h.auth.RequireAuth())
	authed.POST("/bookings/:id/disputes", h.createDispute)
	authed.GET("/me/disputes", h.listMyDisputes)

	admin := api.Group("/admin", h.auth.RequireAuth(), h.auth.RequireRole(user.RoleAdmin))
	admin.GET("/disputes", h.adminSearchDisputes)
	admin.POST("/disputes/:id/process", h.adminProcessDispute)
	admin.POST("/disputes/:id/resolve", h.adminResolveDispute)
}

func (h *Handler) createDispute(c *gin.Context) {
	bookingID, ok := parseID(c, "id")
	if !ok {
		return
	}
	var req struct {
		Description string `json:"description"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Error(c, httpx.BadRequest("invalid_body", "invalid request body"))
		return
	}
	d, err := h.svc.Create(c.Request.Context(), currentUserID(c), bookingID, req.Description)
	if err != nil {
		httpx.Error(c, err)
		return
	}
	httpx.Created(c, toDisputeView(d))
}

func (h *Handler) listMyDisputes(c *gin.Context) {
	list, err := h.svc.ListMine(c.Request.Context(), currentUserID(c))
	if err != nil {
		httpx.Error(c, err)
		return
	}
	out := make([]disputeView, 0, len(list))
	for i := range list {
		out = append(out, toDisputeView(&list[i]))
	}
	httpx.Respond(c, out)
}

func (h *Handler) adminSearchDisputes(c *gin.Context) {
	status := c.Query("status")
	list, err := h.svc.SearchAdmin(c.Request.Context(), status, 100)
	if err != nil {
		httpx.Error(c, err)
		return
	}
	out := make([]disputeView, 0, len(list))
	for i := range list {
		out = append(out, toDisputeView(&list[i]))
	}
	httpx.Respond(c, out)
}

func (h *Handler) adminProcessDispute(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	d, err := h.svc.Process(c.Request.Context(), currentUserID(c), id)
	if err != nil {
		httpx.Error(c, err)
		return
	}
	httpx.Respond(c, toDisputeView(d))
}

func (h *Handler) adminResolveDispute(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	var req struct {
		Resolution string `json:"resolution"`
	}
	_ = c.ShouldBindJSON(&req)
	d, err := h.svc.Resolve(c.Request.Context(), currentUserID(c), id, req.Resolution)
	if err != nil {
		httpx.Error(c, err)
		return
	}
	httpx.Respond(c, toDisputeView(d))
}
