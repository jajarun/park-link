package notification

import (
	"github.com/gin-gonic/gin"

	"github.com/majh/park-link/internal/platform/httpx"
	"github.com/majh/park-link/internal/platform/middleware"
	"github.com/majh/park-link/internal/user"
)

// Handler handles HTTP requests related to notifications.
type Handler struct {
	svc  *Service
	auth *middleware.Auth
}

// NewHandler creates a new notification Handler.
func NewHandler(svc *Service, auth *middleware.Auth) *Handler {
	return &Handler{svc: svc, auth: auth}
}

// notificationView is the JSON representation of a single Notification.
type notificationView struct {
	ID        uint   `json:"id"`
	Template  string `json:"template"`
	Content   string `json:"content"`
	Status    string `json:"status"`
	CreatedAt string `json:"created_at"`
}

// toNotificationView converts a Notification to its view representation.
func toNotificationView(n Notification) notificationView {
	return notificationView{
		ID:        n.ID,
		Template:  n.Template,
		Content:   n.Content,
		Status:    n.Status,
		CreatedAt: n.CreatedAt.UTC().Format("2006-01-02T15:04:05Z07:00"),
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

// RegisterRoutes wires notification-related endpoints under the given router group.
func (h *Handler) RegisterRoutes(api *gin.RouterGroup) {
	api.GET("/me/notifications", h.auth.RequireAuth(), h.listMyNotifications)
}

// listMyNotifications handles GET /me/notifications.
func (h *Handler) listMyNotifications(c *gin.Context) {
	uid := currentUserID(c)
	list, err := h.svc.ListByUser(uid, 50)
	if err != nil {
		httpx.Error(c, err)
		return
	}
	views := make([]notificationView, 0, len(list))
	for _, n := range list {
		views = append(views, toNotificationView(n))
	}
	httpx.Respond(c, views)
}
