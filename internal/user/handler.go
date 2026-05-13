package user

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"github.com/majh/park-link/internal/platform/httpx"
	"github.com/majh/park-link/internal/platform/middleware"
)

type Handler struct {
	svc  *Service
	auth *middleware.Auth
}

func NewHandler(svc *Service, auth *middleware.Auth) *Handler { return &Handler{svc: svc, auth: auth} }

type userView struct {
	ID          uint     `json:"id"`
	Nickname    string   `json:"nickname"`
	AvatarURL   string   `json:"avatar_url"`
	Status      string   `json:"status"`
	CreditScore int      `json:"credit_score"`
	Roles       []string `json:"roles"`
}

func toUserView(u *User) userView {
	return userView{ID: u.ID, Nickname: u.Nickname, AvatarURL: u.AvatarURL, Status: u.Status, CreditScore: u.CreditScore, Roles: u.RoleNames()}
}

type vehicleView struct {
	ID      uint   `json:"id"`
	PlateNo string `json:"plate_no"`
	Note    string `json:"note"`
}

func toVehicleView(v *Vehicle) vehicleView {
	return vehicleView{ID: v.ID, PlateNo: v.PlateNo, Note: v.Note}
}

// currentUser retrieves the authenticated *User from the gin context.
// It returns nil if RequireAuth did not run or the stored value is not *User.
func currentUser(c *gin.Context) *User {
	v, ok := c.Get(middleware.CurrentUserKey)
	if !ok {
		return nil
	}
	u, _ := v.(*User)
	return u
}

// RegisterRoutes wires all user-related endpoints under the given router group.
func (h *Handler) RegisterRoutes(r *gin.RouterGroup) {
	r.POST("/auth/wechat/login", h.wechatLogin)

	me := r.Group("/me", h.auth.RequireAuth())
	me.GET("", h.getMe)
	me.PATCH("", h.updateMe)
	me.GET("/vehicles", h.listVehicles)
	me.POST("/vehicles", h.addVehicle)
	me.DELETE("/vehicles/:id", h.deleteVehicle)

	admin := r.Group("/admin", h.auth.RequireAuth(), h.auth.RequireRole(RoleAdmin))
	admin.GET("/users", h.searchUsers)
	admin.POST("/users/:id/roles", h.grantRole)
	admin.DELETE("/users/:id/roles/:role", h.revokeRole)
	admin.POST("/users/:id/status", h.setStatus)
}

func (h *Handler) wechatLogin(c *gin.Context) {
	var req struct {
		Code string `json:"code"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Error(c, httpx.BadRequest("invalid_body", "invalid request body"))
		return
	}
	u, token, err := h.svc.WechatLogin(c.Request.Context(), req.Code)
	if err != nil {
		httpx.Error(c, err)
		return
	}
	httpx.Respond(c, gin.H{"token": token, "user": toUserView(u)})
}

func (h *Handler) getMe(c *gin.Context) {
	u := currentUser(c)
	httpx.Respond(c, toUserView(u))
}

func (h *Handler) updateMe(c *gin.Context) {
	var req struct {
		Nickname  string `json:"nickname"`
		AvatarURL string `json:"avatar_url"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Error(c, httpx.BadRequest("invalid_body", "invalid request body"))
		return
	}
	u, err := h.svc.UpdateProfile(currentUser(c).ID, req.Nickname, req.AvatarURL)
	if err != nil {
		httpx.Error(c, err)
		return
	}
	httpx.Respond(c, toUserView(u))
}

func (h *Handler) listVehicles(c *gin.Context) {
	list, err := h.svc.ListVehicles(currentUser(c).ID)
	if err != nil {
		httpx.Error(c, err)
		return
	}
	views := make([]vehicleView, 0, len(list))
	for i := range list {
		views = append(views, toVehicleView(&list[i]))
	}
	httpx.Respond(c, views)
}

func (h *Handler) addVehicle(c *gin.Context) {
	var req struct {
		PlateNo string `json:"plate_no"`
		Note    string `json:"note"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Error(c, httpx.BadRequest("invalid_body", "invalid request body"))
		return
	}
	v, err := h.svc.AddVehicle(currentUser(c).ID, req.PlateNo, req.Note)
	if err != nil {
		httpx.Error(c, err)
		return
	}
	httpx.Created(c, toVehicleView(v))
}

func (h *Handler) deleteVehicle(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		httpx.Error(c, httpx.BadRequest("invalid_id", "invalid vehicle id"))
		return
	}
	if err := h.svc.DeleteVehicle(uint(id), currentUser(c).ID); err != nil {
		httpx.Error(c, err)
		return
	}
	httpx.NoContent(c)
}

func (h *Handler) searchUsers(c *gin.Context) {
	list, err := h.svc.Search(c.Query("q"), 50)
	if err != nil {
		httpx.Error(c, err)
		return
	}
	views := make([]userView, 0, len(list))
	for i := range list {
		views = append(views, toUserView(&list[i]))
	}
	httpx.Respond(c, views)
}

func parsePathID(c *gin.Context) (uint, bool) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		httpx.Error(c, httpx.BadRequest("invalid_id", "invalid user id"))
		return 0, false
	}
	return uint(id), true
}

func (h *Handler) grantRole(c *gin.Context) {
	id, ok := parsePathID(c)
	if !ok {
		return
	}
	var req struct {
		Role string `json:"role"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Error(c, httpx.BadRequest("invalid_body", "invalid request body"))
		return
	}
	if err := h.svc.GrantRole(id, req.Role, currentUser(c).ID); err != nil {
		httpx.Error(c, err)
		return
	}
	httpx.NoContent(c)
}

func (h *Handler) revokeRole(c *gin.Context) {
	id, ok := parsePathID(c)
	if !ok {
		return
	}
	if err := h.svc.RevokeRole(id, c.Param("role"), currentUser(c).ID); err != nil {
		httpx.Error(c, err)
		return
	}
	httpx.NoContent(c)
}

func (h *Handler) setStatus(c *gin.Context) {
	id, ok := parsePathID(c)
	if !ok {
		return
	}
	var req struct {
		Status string `json:"status"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Error(c, httpx.BadRequest("invalid_body", "invalid request body"))
		return
	}
	if err := h.svc.SetStatus(id, req.Status, currentUser(c).ID); err != nil {
		httpx.Error(c, err)
		return
	}
	httpx.NoContent(c)
}
