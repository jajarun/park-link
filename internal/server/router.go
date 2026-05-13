package server

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/majh/park-link/internal/audit"
	"github.com/majh/park-link/internal/billing"
	"github.com/majh/park-link/internal/booking"
	"github.com/majh/park-link/internal/credit"
	"github.com/majh/park-link/internal/dispute"
	"github.com/majh/park-link/internal/notification"
	"github.com/majh/park-link/internal/platform/middleware"
	"github.com/majh/park-link/internal/spot"
	"github.com/majh/park-link/internal/user"
)

// Deps holds everything the router needs.
type Deps struct {
	Auth                *middleware.Auth
	UserHandler         *user.Handler
	SpotHandler         *spot.Handler
	BookingHandler      *booking.Handler
	CreditHandler       *credit.Handler
	NotificationHandler *notification.Handler
	BillingHandler      *billing.Handler
	DisputeHandler      *dispute.Handler
	AuditHandler        *audit.Handler
}

// New builds the Gin engine with all routes registered.
func New(d Deps) *gin.Engine {
	r := gin.New()
	r.Use(gin.Recovery())

	r.GET("/healthz", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"status": "ok"}) })

	api := r.Group("/api")
	d.UserHandler.RegisterRoutes(api)
	d.SpotHandler.RegisterRoutes(api)
	d.BookingHandler.RegisterRoutes(api)
	d.CreditHandler.RegisterRoutes(api)
	d.NotificationHandler.RegisterRoutes(api)
	d.BillingHandler.RegisterRoutes(api)
	d.DisputeHandler.RegisterRoutes(api)
	d.AuditHandler.RegisterRoutes(api)
	return r
}
