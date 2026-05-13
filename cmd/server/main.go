package main

import (
	"log/slog"
	"os"

	"github.com/gin-gonic/gin"
	"github.com/majh/park-link/internal/platform/config"
	"github.com/majh/park-link/internal/platform/database"
	pjwt "github.com/majh/park-link/internal/platform/jwt"
	"github.com/majh/park-link/internal/platform/middleware"
	"github.com/majh/park-link/internal/platform/notify"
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
	_ = notify.NewLogNotifier(logger) // wired into services in later plans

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

	finder := func(id uint) (middleware.AuthUser, error) {
		u, err := userRepo.FindByID(id)
		if u == nil {
			return nil, err
		}
		return u, err
	}
	auth := middleware.NewAuth(jm, finder)
	engine := server.New(server.Deps{
		Auth:        auth,
		UserHandler: user.NewHandler(userSvc, auth),
		SpotHandler: spot.NewHandler(spotSvc, auth),
	})

	logger.Info("listening", "addr", cfg.HTTPAddr)
	if err := engine.Run(cfg.HTTPAddr); err != nil {
		logger.Error("server exited", "err", err)
		os.Exit(1)
	}
}
