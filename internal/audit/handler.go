package audit

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/majh/park-link/internal/platform/httpx"
	"github.com/majh/park-link/internal/platform/middleware"
)

// auditLogView is the JSON representation of a single AuditLog entry.
type auditLogView struct {
	ID          uint   `json:"id"`
	ActorUserID uint   `json:"actor_user_id"`
	TargetID    uint   `json:"target_id"`
	Action      string `json:"action"`
	TargetType  string `json:"target_type"`
	Detail      string `json:"detail"`
	CreatedAt   string `json:"created_at"`
}

func toAuditLogView(l AuditLog) auditLogView {
	return auditLogView{
		ID:          l.ID,
		ActorUserID: l.ActorUserID,
		TargetID:    l.TargetID,
		Action:      l.Action,
		TargetType:  l.TargetType,
		Detail:      l.Detail,
		CreatedAt:   l.CreatedAt.UTC().Format("2006-01-02T15:04:05Z07:00"),
	}
}

// Handler handles HTTP requests for querying audit logs.
type Handler struct {
	repo *AuditRepository
	auth *middleware.Auth
}

// NewHandler constructs an audit Handler.
func NewHandler(repo *AuditRepository, auth *middleware.Auth) *Handler {
	return &Handler{repo: repo, auth: auth}
}

// RegisterRoutes wires audit-log endpoints under the given router group.
func (h *Handler) RegisterRoutes(api *gin.RouterGroup) {
	admin := api.Group("/admin", h.auth.RequireAuth(), h.auth.RequireRole("admin"))
	admin.GET("/audit-logs", h.searchAuditLogs)
}

// GET /admin/audit-logs?action=&target_type=&actor_user_id=&target_id=
func (h *Handler) searchAuditLogs(c *gin.Context) {
	action := c.Query("action")
	targetType := c.Query("target_type")

	var actorID uint
	if s := c.Query("actor_user_id"); s != "" {
		if v, err := strconv.ParseUint(s, 10, 64); err == nil {
			actorID = uint(v)
		}
	}
	var targetID uint
	if s := c.Query("target_id"); s != "" {
		if v, err := strconv.ParseUint(s, 10, 64); err == nil {
			targetID = uint(v)
		}
	}

	logs, err := h.repo.Search(action, targetType, actorID, targetID, 100)
	if err != nil {
		httpx.Error(c, err)
		return
	}
	views := make([]auditLogView, 0, len(logs))
	for _, l := range logs {
		views = append(views, toAuditLogView(l))
	}
	httpx.Respond(c, views)
}
