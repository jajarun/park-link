package spot

import (
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/majh/park-link/internal/platform/httpx"
	"github.com/majh/park-link/internal/platform/middleware"
	"github.com/majh/park-link/internal/user"
)

type Handler struct {
	svc  *Service
	auth *middleware.Auth
}

func NewHandler(svc *Service, auth *middleware.Auth) *Handler { return &Handler{svc: svc, auth: auth} }

func currentUserID(c *gin.Context) uint {
	v, _ := c.Get(middleware.CurrentUserKey)
	if u, ok := v.(*user.User); ok {
		return u.ID
	}
	return 0
}

func rfc3339Ptr(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.UTC().Format(time.RFC3339)
	return &s
}
func datePtr(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.UTC().Format("2006-01-02")
	return &s
}

type spotView struct {
	ID              uint   `json:"id"`
	Code            string `json:"code"`
	Area            string `json:"area"`
	RefOwnerName    string `json:"ref_owner_name"`
	OwnerUserID     uint   `json:"owner_user_id"`
	OwnershipStatus string `json:"ownership_status"`
	Status          string `json:"status"`
}
type claimView struct {
	ID             uint    `json:"id"`
	SpotID         uint    `json:"spot_id"`
	UserID         uint    `json:"user_id"`
	Proof          string  `json:"proof"`
	Status         string  `json:"status"`
	ReviewerUserID uint    `json:"reviewer_user_id"`
	ReviewNote     string  `json:"review_note"`
	ReviewedAt     *string `json:"reviewed_at"`
	CreatedAt      string  `json:"created_at"`
}
type ruleView struct {
	ID            uint    `json:"id"`
	SpotID        uint    `json:"spot_id"`
	Kind          string  `json:"kind"`
	Weekday       int     `json:"weekday"`
	StartMinute   int     `json:"start_minute"`
	EndMinute     int     `json:"end_minute"`
	StartAt       *string `json:"start_at"`
	EndAt         *string `json:"end_at"`
	DealMode      string  `json:"deal_mode"`
	Unit          string  `json:"unit"`
	PriceCents    int64   `json:"price_cents"`
	EffectiveFrom *string `json:"effective_from"`
	EffectiveTo   *string `json:"effective_to"`
	Status        string  `json:"status"`
}
type availableSpotView struct {
	Spot          spotView   `json:"spot"`
	OwnerNickname string     `json:"owner_nickname"`
	MatchedRules  []ruleView `json:"matched_rules"`
}
type spotDetailView struct {
	Spot          spotView   `json:"spot"`
	OwnerNickname string     `json:"owner_nickname"`
	ActiveRules   []ruleView `json:"active_rules"`
}

func toSpotView(s ParkingSpot) spotView {
	return spotView{ID: s.ID, Code: s.Code, Area: s.Area, RefOwnerName: s.RefOwnerName, OwnerUserID: s.OwnerUserID, OwnershipStatus: s.OwnershipStatus, Status: s.Status}
}
func toClaimView(c SpotOwnershipClaim) claimView {
	return claimView{ID: c.ID, SpotID: c.SpotID, UserID: c.UserID, Proof: c.Proof, Status: c.Status, ReviewerUserID: c.ReviewerUserID, ReviewNote: c.ReviewNote, ReviewedAt: rfc3339Ptr(c.ReviewedAt), CreatedAt: c.CreatedAt.UTC().Format(time.RFC3339)}
}
func toRuleView(r AvailabilityRule) ruleView {
	return ruleView{ID: r.ID, SpotID: r.SpotID, Kind: r.Kind, Weekday: r.Weekday, StartMinute: r.StartMinute, EndMinute: r.EndMinute, StartAt: rfc3339Ptr(r.StartAt), EndAt: rfc3339Ptr(r.EndAt), DealMode: r.DealMode, Unit: r.Unit, PriceCents: r.PriceCents, EffectiveFrom: datePtr(r.EffectiveFrom), EffectiveTo: datePtr(r.EffectiveTo), Status: r.Status}
}

func (h *Handler) RegisterRoutes(api *gin.RouterGroup) {
	me := api.Group("/me", h.auth.RequireAuth())
	me.GET("/spots", h.listMySpots)
	me.GET("/claims", h.listMyClaims)
	me.POST("/claims", h.submitClaim)
	me.GET("/spots/:id/availability", h.listRules)
	me.POST("/spots/:id/availability", h.addRule)
	me.DELETE("/spots/:id/availability/:ruleId", h.deleteRule)
	me.PATCH("/spots/:id", h.setSpotStatus)

	admin := api.Group("/admin", h.auth.RequireAuth(), h.auth.RequireRole(user.RoleAdmin))
	admin.GET("/spots", h.adminSearchSpots)
	admin.POST("/spots", h.adminCreateSpot)
	admin.POST("/spots/import", h.adminImportSpots)
	admin.PATCH("/spots/:id", h.adminUpdateSpot)
	admin.DELETE("/spots/:id", h.adminDeleteSpot)
	admin.GET("/claims", h.adminListClaims)
	admin.POST("/claims/:id/approve", h.adminApproveClaim)
	admin.POST("/claims/:id/reject", h.adminRejectClaim)

	// NOTE: gin's httprouter supports static segment "available" coexisting with
	// param segment ":id" at the same level (static wins). Using /spots/available form.
	pub := api.Group("/spots", h.auth.RequireAuth())
	pub.GET("/available", h.listAvailable)
	pub.GET("/:id", h.getSpotDetail)
}

func parseID(c *gin.Context, name string) (uint, bool) {
	v, err := strconv.ParseUint(c.Param(name), 10, 64)
	if err != nil {
		httpx.Error(c, httpx.BadRequest("invalid_id", "invalid "+name))
		return 0, false
	}
	return uint(v), true
}

func parseRFC3339Ptr(s *string) (*time.Time, *httpx.APIError) {
	if s == nil || *s == "" {
		return nil, nil
	}
	t, err := time.Parse(time.RFC3339, *s)
	if err != nil {
		return nil, httpx.BadRequest("invalid_time", "expected RFC3339 timestamp")
	}
	u := t.UTC()
	return &u, nil
}
func parseDatePtr(s *string) (*time.Time, *httpx.APIError) {
	if s == nil || *s == "" {
		return nil, nil
	}
	t, err := time.Parse("2006-01-02", *s)
	if err != nil {
		return nil, httpx.BadRequest("invalid_date", "expected YYYY-MM-DD date")
	}
	u := t.UTC()
	return &u, nil
}

// --- owner handlers ---

func (h *Handler) listMySpots(c *gin.Context) {
	list, err := h.svc.ListMySpots(currentUserID(c))
	if err != nil {
		httpx.Error(c, err)
		return
	}
	out := make([]spotView, 0, len(list))
	for _, s := range list {
		out = append(out, toSpotView(s))
	}
	httpx.Respond(c, out)
}

func (h *Handler) listMyClaims(c *gin.Context) {
	list, err := h.svc.ListMyClaims(currentUserID(c))
	if err != nil {
		httpx.Error(c, err)
		return
	}
	out := make([]claimView, 0, len(list))
	for _, x := range list {
		out = append(out, toClaimView(x))
	}
	httpx.Respond(c, out)
}

func (h *Handler) submitClaim(c *gin.Context) {
	var req struct {
		SpotCode string `json:"spot_code"`
		Proof    string `json:"proof"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Error(c, httpx.BadRequest("invalid_body", "invalid request body"))
		return
	}
	cl, err := h.svc.SubmitClaim(currentUserID(c), req.SpotCode, req.Proof)
	if err != nil {
		httpx.Error(c, err)
		return
	}
	httpx.Created(c, toClaimView(*cl))
}

func (h *Handler) listRules(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	list, err := h.svc.ListRules(currentUserID(c), id)
	if err != nil {
		httpx.Error(c, err)
		return
	}
	out := make([]ruleView, 0, len(list))
	for _, r := range list {
		out = append(out, toRuleView(r))
	}
	httpx.Respond(c, out)
}

func (h *Handler) addRule(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	var req struct {
		Kind          string  `json:"kind"`
		Weekday       int     `json:"weekday"`
		StartMinute   int     `json:"start_minute"`
		EndMinute     int     `json:"end_minute"`
		StartAt       *string `json:"start_at"`
		EndAt         *string `json:"end_at"`
		DealMode      string  `json:"deal_mode"`
		Unit          string  `json:"unit"`
		PriceCents    int64   `json:"price_cents"`
		EffectiveFrom *string `json:"effective_from"`
		EffectiveTo   *string `json:"effective_to"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Error(c, httpx.BadRequest("invalid_body", "invalid request body"))
		return
	}
	startAt, aerr := parseRFC3339Ptr(req.StartAt)
	if aerr != nil {
		httpx.Error(c, aerr)
		return
	}
	endAt, aerr := parseRFC3339Ptr(req.EndAt)
	if aerr != nil {
		httpx.Error(c, aerr)
		return
	}
	effFrom, aerr := parseDatePtr(req.EffectiveFrom)
	if aerr != nil {
		httpx.Error(c, aerr)
		return
	}
	effTo, aerr := parseDatePtr(req.EffectiveTo)
	if aerr != nil {
		httpx.Error(c, aerr)
		return
	}
	r, err := h.svc.AddRule(currentUserID(c), id, RuleInput{
		Kind: req.Kind, Weekday: req.Weekday, StartMinute: req.StartMinute, EndMinute: req.EndMinute,
		StartAt: startAt, EndAt: endAt, DealMode: req.DealMode, Unit: req.Unit, PriceCents: req.PriceCents,
		EffectiveFrom: effFrom, EffectiveTo: effTo,
	})
	if err != nil {
		httpx.Error(c, err)
		return
	}
	httpx.Created(c, toRuleView(*r))
}

func (h *Handler) deleteRule(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	ruleID, ok := parseID(c, "ruleId")
	if !ok {
		return
	}
	if err := h.svc.DeleteRule(currentUserID(c), id, ruleID); err != nil {
		httpx.Error(c, err)
		return
	}
	httpx.NoContent(c)
}

func (h *Handler) setSpotStatus(c *gin.Context) {
	id, ok := parseID(c, "id")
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
	if err := h.svc.SetSpotStatus(currentUserID(c), id, req.Status); err != nil {
		httpx.Error(c, err)
		return
	}
	httpx.NoContent(c)
}

// --- admin handlers ---

func (h *Handler) adminSearchSpots(c *gin.Context) {
	list, err := h.svc.SearchSpots(c.Query("code"), c.Query("area"), c.Query("ownership_status"), 100)
	if err != nil {
		httpx.Error(c, err)
		return
	}
	out := make([]spotView, 0, len(list))
	for _, s := range list {
		out = append(out, toSpotView(s))
	}
	httpx.Respond(c, out)
}

func (h *Handler) adminCreateSpot(c *gin.Context) {
	var req struct {
		Code         string `json:"code"`
		Area         string `json:"area"`
		RefOwnerName string `json:"ref_owner_name"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Error(c, httpx.BadRequest("invalid_body", "invalid request body"))
		return
	}
	s, err := h.svc.CreateSpot(req.Code, req.Area, req.RefOwnerName)
	if err != nil {
		httpx.Error(c, err)
		return
	}
	httpx.Created(c, toSpotView(*s))
}

func (h *Handler) adminImportSpots(c *gin.Context) {
	var req struct {
		Items []struct {
			Code         string `json:"code"`
			Area         string `json:"area"`
			RefOwnerName string `json:"ref_owner_name"`
		} `json:"items"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Error(c, httpx.BadRequest("invalid_body", "invalid request body"))
		return
	}
	items := make([]ImportItem, 0, len(req.Items))
	for _, it := range req.Items {
		items = append(items, ImportItem{Code: it.Code, Area: it.Area, RefOwnerName: it.RefOwnerName})
	}
	created, updated, err := h.svc.ImportSpots(items)
	if err != nil {
		httpx.Error(c, err)
		return
	}
	httpx.Respond(c, gin.H{"created": created, "updated": updated})
}

func (h *Handler) adminUpdateSpot(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	var req struct {
		Area         string `json:"area"`
		RefOwnerName string `json:"ref_owner_name"`
		Status       string `json:"status"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Error(c, httpx.BadRequest("invalid_body", "invalid request body"))
		return
	}
	s, err := h.svc.UpdateSpot(id, req.Area, req.RefOwnerName, req.Status)
	if err != nil {
		httpx.Error(c, err)
		return
	}
	httpx.Respond(c, toSpotView(*s))
}

func (h *Handler) adminDeleteSpot(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	if err := h.svc.DeleteSpot(id, currentUserID(c)); err != nil {
		httpx.Error(c, err)
		return
	}
	httpx.NoContent(c)
}

func (h *Handler) adminListClaims(c *gin.Context) {
	list, err := h.svc.ListClaims(c.Query("status"), 100)
	if err != nil {
		httpx.Error(c, err)
		return
	}
	out := make([]claimView, 0, len(list))
	for _, x := range list {
		out = append(out, toClaimView(x))
	}
	httpx.Respond(c, out)
}

func (h *Handler) adminApproveClaim(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	cl, err := h.svc.ApproveClaim(currentUserID(c), id)
	if err != nil {
		httpx.Error(c, err)
		return
	}
	httpx.Respond(c, toClaimView(*cl))
}

func (h *Handler) adminRejectClaim(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	var req struct {
		Note string `json:"note"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Error(c, httpx.BadRequest("invalid_body", "invalid request body"))
		return
	}
	cl, err := h.svc.RejectClaim(currentUserID(c), id, req.Note)
	if err != nil {
		httpx.Error(c, err)
		return
	}
	httpx.Respond(c, toClaimView(*cl))
}

// --- renter / public handlers ---

func (h *Handler) listAvailable(c *gin.Context) {
	fromS, toS := c.Query("from"), c.Query("to")
	if fromS == "" || toS == "" {
		httpx.Error(c, httpx.BadRequest("invalid_window", "from and to are required (RFC3339)"))
		return
	}
	from, err := time.Parse(time.RFC3339, fromS)
	if err != nil {
		httpx.Error(c, httpx.BadRequest("invalid_time", "from must be RFC3339"))
		return
	}
	to, err := time.Parse(time.RFC3339, toS)
	if err != nil {
		httpx.Error(c, httpx.BadRequest("invalid_time", "to must be RFC3339"))
		return
	}
	list, aerr := h.svc.ListAvailable(c.Query("area"), from.UTC(), to.UTC())
	if aerr != nil {
		httpx.Error(c, aerr)
		return
	}
	out := make([]availableSpotView, 0, len(list))
	for _, a := range list {
		rv := make([]ruleView, 0, len(a.MatchedRules))
		for _, r := range a.MatchedRules {
			rv = append(rv, toRuleView(r))
		}
		out = append(out, availableSpotView{Spot: toSpotView(a.Spot), OwnerNickname: a.OwnerNickname, MatchedRules: rv})
	}
	httpx.Respond(c, out)
}

func (h *Handler) getSpotDetail(c *gin.Context) {
	id, ok := parseID(c, "id")
	if !ok {
		return
	}
	d, err := h.svc.GetSpotDetail(id)
	if err != nil {
		httpx.Error(c, err)
		return
	}
	rv := make([]ruleView, 0, len(d.ActiveRules))
	for _, r := range d.ActiveRules {
		rv = append(rv, toRuleView(r))
	}
	httpx.Respond(c, spotDetailView{Spot: toSpotView(d.Spot), OwnerNickname: d.OwnerNickname, ActiveRules: rv})
}
