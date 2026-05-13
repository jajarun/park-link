package server

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/majh/park-link/internal/booking"
	"github.com/majh/park-link/internal/platform/middleware"
	"github.com/majh/park-link/internal/spot"
	"github.com/majh/park-link/internal/user"
)

// Deps holds everything the router needs. Future plans add more handlers here.
type Deps struct {
	Auth           *middleware.Auth
	UserHandler    *user.Handler
	SpotHandler    *spot.Handler
	BookingHandler *booking.Handler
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
	return r
}
