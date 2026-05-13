package main

import (
	"context"
	"log/slog"
	"os"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/majh/park-link/internal/booking"
	"github.com/majh/park-link/internal/notification"
	"github.com/majh/park-link/internal/platform/config"
	"github.com/majh/park-link/internal/platform/cron"
	"github.com/majh/park-link/internal/platform/database"
	pjwt "github.com/majh/park-link/internal/platform/jwt"
	"github.com/majh/park-link/internal/platform/middleware"
	"github.com/majh/park-link/internal/platform/wechat"
	"github.com/majh/park-link/internal/server"
	"github.com/majh/park-link/internal/spot"
	"github.com/majh/park-link/internal/user"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	cfg, err := config.Load()
	if err != nil {
		logger.Error("config", "err", err)
		os.Exit(1)
	}

	if err := database.Migrate(cfg.MigrateDSN); err != nil {
		logger.Error("migrate", "err", err)
		os.Exit(1)
	}
	db, err := database.Open(cfg.DatabaseDSN)
	if err != nil {
		logger.Error("db open", "err", err)
		os.Exit(1)
	}

	var wc wechat.Client
	if cfg.WechatStub {
		wc = wechat.NewStubClient()
	} else {
		wc = wechat.NewHTTPClient(cfg.WechatAppID, cfg.WechatAppSecret)
	}
	notifRepo := notification.NewNotificationRepository(db)
	notifSvc := notification.NewService(notifRepo, nil) // forward=nil for now

	gin.SetMode(gin.ReleaseMode)

	jm := pjwt.NewManager(cfg.JWTSecret, cfg.JWTTTL)
	userRepo := user.NewUserRepository(db)
	userSvc := user.NewService(userRepo, user.NewVehicleRepository(db), wc, jm, 100)

	if err := userSvc.EnsureAdmin(cfg.BootstrapAdminOpenID); err != nil {
		logger.Error("bootstrap admin", "err", err)
		os.Exit(1)
	}

	spotSvc := spot.NewService(
		spot.NewSpotRepository(db), spot.NewClaimRepository(db), spot.NewRuleRepository(db),
		userRepo, db,
	)

	bookingSvc := booking.NewService(
		booking.NewBookingRepository(db), booking.NewPassRepository(db), booking.NewVisitorLinkRepository(db),
		spot.NewSpotRepository(db), spot.NewRuleRepository(db),
		user.NewVehicleRepository(db),
		notifSvc, db,
		cfg.OverdueRatePerHourCents, cfg.ReminderLeadMinutes, cfg.VisitorLinkDefaultHours,
	)

	finder := func(id uint) (middleware.AuthUser, error) {
		u, err := userRepo.FindByID(id)
		if u == nil {
			return nil, err
		}
		return u, err
	}
	auth := middleware.NewAuth(jm, finder)
	engine := server.New(server.Deps{
		Auth:           auth,
		UserHandler:    user.NewHandler(userSvc, auth),
		SpotHandler:    spot.NewHandler(spotSvc, auth),
		BookingHandler: booking.NewHandler(bookingSvc, auth),
	})

	sched := cron.New(logger)
	interval := time.Duration(cfg.CronIntervalSeconds) * time.Second
	sched.AddJob("overdue_sweep", interval, func() {
		if _, err := bookingSvc.RunOverdueSweep(time.Now().UTC()); err != nil {
			logger.Error("overdue_sweep", "err", err)
		}
	})
	sched.AddJob("noshow_sweep", interval, func() {
		if _, err := bookingSvc.RunNoShowSweep(time.Now().UTC()); err != nil {
			logger.Error("noshow_sweep", "err", err)
		}
	})
	sched.AddJob("expire_passes", interval, func() {
		if _, err := bookingSvc.RunExpirePasses(time.Now().UTC()); err != nil {
			logger.Error("expire_passes", "err", err)
		}
	})
	sched.AddJob("reminders", interval, func() {
		if _, err := bookingSvc.RunReminders(time.Now().UTC()); err != nil {
			logger.Error("reminders", "err", err)
		}
	})
	sched.Start(context.Background())

	logger.Info("listening", "addr", cfg.HTTPAddr)
	if err := engine.Run(cfg.HTTPAddr); err != nil {
		logger.Error("server exited", "err", err)
		os.Exit(1)
	}
}
