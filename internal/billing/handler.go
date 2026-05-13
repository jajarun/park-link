package billing

import (
	"time"

	"github.com/gin-gonic/gin"

	"github.com/majh/park-link/internal/platform/httpx"
	"github.com/majh/park-link/internal/platform/middleware"
	"github.com/majh/park-link/internal/user"
)

// Handler exposes billing queries over HTTP.
type Handler struct {
	svc  *Service
	auth *middleware.Auth
}

// NewHandler constructs a billing Handler.
func NewHandler(svc *Service, auth *middleware.Auth) *Handler {
	return &Handler{svc: svc, auth: auth}
}

func currentUserID(c *gin.Context) uint {
	v, _ := c.Get(middleware.CurrentUserKey)
	if u, ok := v.(*user.User); ok {
		return u.ID
	}
	return 0
}

// --- views ---

type billingRecordView struct {
	ID           uint   `json:"id"`
	BookingID    uint   `json:"booking_id"`
	RenterUserID uint   `json:"renter_user_id"`
	OwnerUserID  uint   `json:"owner_user_id"`
	AmountCents  int64  `json:"amount_cents"`
	Period       string `json:"period"`
	CreatedAt    string `json:"created_at"`
}

type statsView struct {
	Period                    string `json:"period"`
	TotalRecords              int64  `json:"total_records"`
	TotalRenterPayableCents   int64  `json:"total_renter_payable_cents"`
	TotalOwnerReceivableCents int64  `json:"total_owner_receivable_cents"`
}

func toBillingRecordView(r BillingRecord) billingRecordView {
	return billingRecordView{
		ID:           r.ID,
		BookingID:    r.BookingID,
		RenterUserID: r.RenterUserID,
		OwnerUserID:  r.OwnerUserID,
		AmountCents:  r.AmountCents,
		Period:       r.Period,
		CreatedAt:    r.CreatedAt.UTC().Format(time.RFC3339),
	}
}

// RegisterRoutes installs billing routes on the given router group.
func (h *Handler) RegisterRoutes(api *gin.RouterGroup) {
	me := api.Group("/me", h.auth.RequireAuth())
	me.GET("/billing", h.myBilling)

	admin := api.Group("/admin", h.auth.RequireAuth(), h.auth.RequireRole(user.RoleAdmin))
	admin.GET("/billing", h.adminListByPeriod)
	admin.GET("/billing/summary", h.adminSummary)
	admin.GET("/billing/export", h.adminExport)
}

// GET /me/billing?period=YYYY-MM&as=owner|renter
func (h *Handler) myBilling(c *gin.Context) {
	uid := currentUserID(c)
	period := c.Query("period")
	as := c.DefaultQuery("as", "owner")

	if as != "owner" && as != "renter" {
		httpx.Error(c, httpx.BadRequest("invalid_as", "as must be owner or renter"))
		return
	}

	var (
		recs []BillingRecord
		err  error
	)
	if as == "owner" {
		recs, err = h.svc.ListByOwner(uid, period)
	} else {
		recs, err = h.svc.ListByRenter(uid, period)
	}
	if err != nil {
		httpx.Error(c, err)
		return
	}

	out := make([]billingRecordView, 0, len(recs))
	for _, r := range recs {
		out = append(out, toBillingRecordView(r))
	}
	httpx.Respond(c, out)
}

// GET /admin/billing?period=YYYY-MM
func (h *Handler) adminListByPeriod(c *gin.Context) {
	period := c.Query("period")
	if period == "" {
		httpx.Error(c, httpx.BadRequest("invalid_period", "period is required (YYYY-MM)"))
		return
	}

	recs, err := h.svc.ListByPeriod(period)
	if err != nil {
		httpx.Error(c, err)
		return
	}

	out := make([]billingRecordView, 0, len(recs))
	for _, r := range recs {
		out = append(out, toBillingRecordView(r))
	}
	httpx.Respond(c, out)
}

// GET /admin/billing/summary?period=YYYY-MM
func (h *Handler) adminSummary(c *gin.Context) {
	period := c.Query("period")
	if period == "" {
		httpx.Error(c, httpx.BadRequest("invalid_period", "period is required (YYYY-MM)"))
		return
	}

	stats, err := h.svc.MonthlySummary(period)
	if err != nil {
		httpx.Error(c, err)
		return
	}

	httpx.Respond(c, statsView{
		Period:                    stats.Period,
		TotalRecords:              stats.TotalRecords,
		TotalRenterPayableCents:   stats.TotalRenterPayableCents,
		TotalOwnerReceivableCents: stats.TotalOwnerReceivableCents,
	})
}

// GET /admin/billing/export?period=YYYY-MM
func (h *Handler) adminExport(c *gin.Context) {
	period := c.Query("period")
	if period == "" {
		httpx.Error(c, httpx.BadRequest("invalid_period", "period is required (YYYY-MM)"))
		return
	}

	data, filename, err := h.svc.Export(c.Request.Context(), currentUserID(c), period)
	if err != nil {
		httpx.Error(c, err)
		return
	}

	c.Header("Content-Disposition", "attachment; filename=\""+filename+"\"")
	c.Data(200, "text/csv; charset=utf-8", data)
}
