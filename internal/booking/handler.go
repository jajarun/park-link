package booking

import (
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/majh/park-link/internal/platform/httpx"
	"github.com/majh/park-link/internal/platform/middleware"
	"github.com/majh/park-link/internal/user"
)

// Handler holds the booking HTTP handlers.
type Handler struct {
	svc  *Service
	auth *middleware.Auth
}

// NewHandler constructs a booking Handler.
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

// currentUserIsAdmin reports whether the authenticated user has the admin role.
func currentUserIsAdmin(c *gin.Context) bool {
	v, _ := c.Get(middleware.CurrentUserKey)
	if u, ok := v.(*user.User); ok {
		return u.HasRole(user.RoleAdmin)
	}
	return false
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

// rfc3339 formats a time.Time as RFC3339 UTC.
func rfc3339(t time.Time) string { return t.UTC().Format(time.RFC3339) }

// rfc3339Ptr formats a *time.Time as *string RFC3339 UTC; nil → nil.
func rfc3339Ptr(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.UTC().Format(time.RFC3339)
	return &s
}

// ---------- view types ----------

type bookingView struct {
	ID               uint    `json:"id"`
	SpotID           uint    `json:"spot_id"`
	RenterUserID     uint    `json:"renter_user_id"`
	VehicleID        uint    `json:"vehicle_id"`
	VisitorName      string  `json:"visitor_name"`
	VisitorPhone     string  `json:"visitor_phone"`
	VisitorPlate     string  `json:"visitor_plate"`
	Source           string  `json:"source"`
	StartAt          string  `json:"start_at"`
	EndAt            string  `json:"end_at"`
	Status           string  `json:"status"`
	Unit             string  `json:"unit"`
	UnitPriceCents   int64   `json:"unit_price_cents"`
	DurationMinutes  int     `json:"duration_minutes"`
	AmountCents      int64   `json:"amount_cents"`
	OverdueRateCents int64   `json:"overdue_rate_cents"`
	DealMode         string  `json:"deal_mode"`
	EnteredAt        *string `json:"entered_at"`
	ExitedAt         *string `json:"exited_at"`
	CancelNote       string  `json:"cancel_note"`
	CreatedAt        string  `json:"created_at"`
}

type passView struct {
	ID        uint   `json:"id"`
	BookingID uint   `json:"booking_id"`
	SpotCode  string `json:"spot_code"`
	PlateNo   string `json:"plate_no"`
	ValidFrom string `json:"valid_from"`
	ValidTo   string `json:"valid_to"`
	PassCode  string `json:"pass_code"`
	Status    string `json:"status"`
}

type bookingWithPassView struct {
	Booking bookingView `json:"booking"`
	Pass    *passView   `json:"pass"`
}

type visitorLinkView struct {
	ID        uint   `json:"id"`
	Token     string `json:"token"`
	SpotID    uint   `json:"spot_id"`
	MaxUses   int    `json:"max_uses"`
	UsedCount int    `json:"used_count"`
	ExpiresAt string `json:"expires_at"`
	Status    string `json:"status"`
}

// ---------- converters ----------

func toBookingView(b *Booking) bookingView {
	return bookingView{
		ID:               b.ID,
		SpotID:           b.SpotID,
		RenterUserID:     b.RenterUserID,
		VehicleID:        b.VehicleID,
		VisitorName:      b.VisitorName,
		VisitorPhone:     b.VisitorPhone,
		VisitorPlate:     b.VisitorPlate,
		Source:           b.Source,
		StartAt:          rfc3339(b.StartAt),
		EndAt:            rfc3339(b.EndAt),
		Status:           b.Status,
		Unit:             b.Unit,
		UnitPriceCents:   b.UnitPriceCents,
		DurationMinutes:  b.DurationMinutes,
		AmountCents:      b.AmountCents,
		OverdueRateCents: b.OverdueRateCents,
		DealMode:         b.DealMode,
		EnteredAt:        rfc3339Ptr(b.EnteredAt),
		ExitedAt:         rfc3339Ptr(b.ExitedAt),
		CancelNote:       b.CancelNote,
		CreatedAt:        rfc3339(b.CreatedAt),
	}
}

func toPassView(p *AccessPass) *passView {
	if p == nil {
		return nil
	}
	return &passView{
		ID:        p.ID,
		BookingID: p.BookingID,
		SpotCode:  p.SpotCode,
		PlateNo:   p.PlateNo,
		ValidFrom: rfc3339(p.ValidFrom),
		ValidTo:   rfc3339(p.ValidTo),
		PassCode:  p.PassCode,
		Status:    p.Status,
	}
}

func toBookingWithPass(b *Booking, p *AccessPass) bookingWithPassView {
	return bookingWithPassView{
		Booking: toBookingView(b),
		Pass:    toPassView(p),
	}
}

func toVisitorLinkView(l *VisitorLink) visitorLinkView {
	return visitorLinkView{
		ID:        l.ID,
		Token:     l.Token,
		SpotID:    l.SpotID,
		MaxUses:   l.MaxUses,
		UsedCount: l.UsedCount,
		ExpiresAt: rfc3339(l.ExpiresAt),
		Status:    l.Status,
	}
}

// ---------- RegisterRoutes ----------

func (h *Handler) RegisterRoutes(api *gin.RouterGroup) {
	// Authenticated user routes
	authed := api.Group("", h.auth.RequireAuth())

	// Booking actions
	authed.POST("/bookings", h.createBooking)
	authed.GET("/me/bookings", h.listMyBookings)
	authed.GET("/bookings/:id", h.getBooking)
	authed.POST("/bookings/:id/cancel", h.cancelBooking)
	authed.POST("/bookings/:id/approve", h.approveBooking)
	authed.POST("/bookings/:id/reject", h.rejectBooking)

	// Visitor-link management (owner)
	authed.POST("/me/spots/:id/visitor-links", h.createVisitorLink)
	authed.GET("/me/spots/:id/visitor-links", h.listVisitorLinks)
	authed.POST("/me/visitor-links/:id/disable", h.disableVisitorLink)

	// Admin / guard routes
	admin := api.Group("/admin", h.auth.RequireAuth(), h.auth.RequireRole(user.RoleAdmin))
	admin.GET("/bookings", h.adminSearchBookings)
	admin.GET("/passes/:passCode", h.adminGetPass)
	admin.POST("/passes/:passCode/enter", h.adminEnter)
	admin.POST("/passes/:passCode/exit", h.adminExit)

	// Public visitor routes — NO auth middleware
	visitor := api.Group("/visitor")
	visitor.GET("/links/:token", h.visitorGetLink)
	visitor.POST("/links/:token/bookings", h.visitorCreateBooking)
	visitor.GET("/passes/:passCode", h.visitorGetPass)
}

// ---------- handlers ----------

func (h *Handler) createBooking(c *gin.Context) {
	var req struct {
		SpotID    uint   `json:"spot_id"`
		VehicleID uint   `json:"vehicle_id"`
		Start     string `json:"start"`
		End       string `json:"end"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Error(c, httpx.BadRequest("invalid_body", "invalid request body"))
		return
	}
	start, err := time.Parse(time.RFC3339, req.Start)
	if err != nil {
		httpx.Error(c, httpx.BadRequest("invalid_time", "start must be RFC3339"))
		return
	}
	end, err := time.Parse(time.RFC3339, req.End)
	if err != nil {
		httpx.Error(c, httpx.BadRequest("invalid_time", "end must be RFC3339"))
		return
	}
	b, p, svcErr := h.svc.CreateBooking(currentUserID(c), req.SpotID, req.VehicleID, start.UTC(), end.UTC())
	if svcErr != nil {
		httpx.Error(c, svcErr)
		return
	}
	httpx.Created(c, toBookingWithPass(b, p))
}

func (h *Handler) listMyBookings(c *gin.Context) {
	as := c.DefaultQuery("as", "renter")
	status := c.Query("status")
	uid := currentUserID(c)
	var list []Booking
	var err error
	if as == "owner" {
		list, err = h.svc.ListMyBookingsAsOwner(uid, status)
	} else {
		list, err = h.svc.ListMyBookingsAsRenter(uid, status)
	}
	if err != nil {
		httpx.Error(c, err)
		return
	}
	out := make([]bookingView, 0, len(list))
	for i := range list {
		out = append(out, toBookingView(&list[i]))
	}
	httpx.Respond(c, out)
}

func (h *Handler) getBooking(c *gin.Context) {
	id, ok := parseID(c, ":id")
	if !ok {
		return
	}
	b, p, err := h.svc.GetBooking(currentUserID(c), currentUserIsAdmin(c), id)
	if err != nil {
		httpx.Error(c, err)
		return
	}
	httpx.Respond(c, toBookingWithPass(b, p))
}

func (h *Handler) cancelBooking(c *gin.Context) {
	id, ok := parseID(c, ":id")
	if !ok {
		return
	}
	var req struct {
		Note string `json:"note"`
	}
	_ = c.ShouldBindJSON(&req)
	b, err := h.svc.CancelBooking(currentUserID(c), currentUserIsAdmin(c), id, req.Note)
	if err != nil {
		httpx.Error(c, err)
		return
	}
	httpx.Respond(c, toBookingView(b))
}

func (h *Handler) approveBooking(c *gin.Context) {
	id, ok := parseID(c, ":id")
	if !ok {
		return
	}
	b, p, err := h.svc.ApproveBooking(currentUserID(c), id)
	if err != nil {
		httpx.Error(c, err)
		return
	}
	httpx.Respond(c, toBookingWithPass(b, p))
}

func (h *Handler) rejectBooking(c *gin.Context) {
	id, ok := parseID(c, ":id")
	if !ok {
		return
	}
	var req struct {
		Note string `json:"note"`
	}
	_ = c.ShouldBindJSON(&req)
	b, err := h.svc.RejectBooking(currentUserID(c), id, req.Note)
	if err != nil {
		httpx.Error(c, err)
		return
	}
	httpx.Respond(c, toBookingView(b))
}

func (h *Handler) createVisitorLink(c *gin.Context) {
	spotID, ok := parseID(c, ":id")
	if !ok {
		return
	}
	var req struct {
		MaxUses    int `json:"max_uses"`
		ValidHours int `json:"valid_hours"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Error(c, httpx.BadRequest("invalid_body", "invalid request body"))
		return
	}
	lnk, err := h.svc.CreateVisitorLink(currentUserID(c), spotID, req.MaxUses, req.ValidHours)
	if err != nil {
		httpx.Error(c, err)
		return
	}
	httpx.Created(c, toVisitorLinkView(lnk))
}

func (h *Handler) listVisitorLinks(c *gin.Context) {
	spotID, ok := parseID(c, ":id")
	if !ok {
		return
	}
	list, err := h.svc.ListVisitorLinks(currentUserID(c), spotID)
	if err != nil {
		httpx.Error(c, err)
		return
	}
	out := make([]visitorLinkView, 0, len(list))
	for i := range list {
		out = append(out, toVisitorLinkView(&list[i]))
	}
	httpx.Respond(c, out)
}

func (h *Handler) disableVisitorLink(c *gin.Context) {
	id, ok := parseID(c, ":id")
	if !ok {
		return
	}
	if err := h.svc.DisableVisitorLink(currentUserID(c), id); err != nil {
		httpx.Error(c, err)
		return
	}
	httpx.NoContent(c)
}

func (h *Handler) adminSearchBookings(c *gin.Context) {
	status := c.Query("status")
	var spotID uint
	if s := c.Query("spot_id"); s != "" {
		v, err := strconv.ParseUint(s, 10, 64)
		if err != nil {
			httpx.Error(c, httpx.BadRequest("invalid_spot_id", "invalid spot_id"))
			return
		}
		spotID = uint(v)
	}
	list, err := h.svc.SearchBookings(status, spotID, 0)
	if err != nil {
		httpx.Error(c, err)
		return
	}
	out := make([]bookingView, 0, len(list))
	for i := range list {
		out = append(out, toBookingView(&list[i]))
	}
	httpx.Respond(c, out)
}

func (h *Handler) adminGetPass(c *gin.Context) {
	passCode := c.Param("passCode")
	p, b, err := h.svc.GetPassByCode(passCode)
	if err != nil {
		httpx.Error(c, err)
		return
	}
	httpx.Respond(c, toBookingWithPass(b, p))
}

func (h *Handler) adminEnter(c *gin.Context) {
	passCode := c.Param("passCode")
	b, p, err := h.svc.MarkEntry(passCode)
	if err != nil {
		httpx.Error(c, err)
		return
	}
	httpx.Respond(c, toBookingWithPass(b, p))
}

func (h *Handler) adminExit(c *gin.Context) {
	passCode := c.Param("passCode")
	b, p, err := h.svc.MarkExit(passCode)
	if err != nil {
		httpx.Error(c, err)
		return
	}
	httpx.Respond(c, toBookingWithPass(b, p))
}

func (h *Handler) visitorGetLink(c *gin.Context) {
	token := c.Param("token")
	lnk, sp, err := h.svc.GetVisitorLink(token)
	if err != nil {
		httpx.Error(c, err)
		return
	}
	httpx.Respond(c, gin.H{
		"link": toVisitorLinkView(lnk),
		"spot": gin.H{"id": sp.ID, "code": sp.Code, "area": sp.Area},
	})
}

func (h *Handler) visitorCreateBooking(c *gin.Context) {
	token := c.Param("token")
	var req struct {
		VisitorName  string `json:"visitor_name"`
		VisitorPhone string `json:"visitor_phone"`
		VisitorPlate string `json:"visitor_plate"`
		Start        string `json:"start"`
		End          string `json:"end"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Error(c, httpx.BadRequest("invalid_body", "invalid request body"))
		return
	}
	start, err := time.Parse(time.RFC3339, req.Start)
	if err != nil {
		httpx.Error(c, httpx.BadRequest("invalid_time", "start must be RFC3339"))
		return
	}
	end, err := time.Parse(time.RFC3339, req.End)
	if err != nil {
		httpx.Error(c, httpx.BadRequest("invalid_time", "end must be RFC3339"))
		return
	}
	b, p, svcErr := h.svc.CreateVisitorBooking(token, req.VisitorName, req.VisitorPhone, req.VisitorPlate, start.UTC(), end.UTC())
	if svcErr != nil {
		httpx.Error(c, svcErr)
		return
	}
	httpx.Created(c, toBookingWithPass(b, p))
}

func (h *Handler) visitorGetPass(c *gin.Context) {
	passCode := c.Param("passCode")
	p, err := h.svc.GetVisitorPass(passCode)
	if err != nil {
		httpx.Error(c, err)
		return
	}
	httpx.Respond(c, toPassView(p))
}
