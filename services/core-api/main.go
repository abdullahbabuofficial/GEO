package main

import (
	"context"
	"errors"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/abdullahbabuofficial/GEO/internal/auth"
	"github.com/abdullahbabuofficial/GEO/internal/observability"
	"github.com/abdullahbabuofficial/GEO/services/core-api/handlers"
)

func main() {
	logger := observability.NewLogger("core-api")
	observability.ConfigureTracing(logger, "core-api")

	ctx := context.Background()
	dbConfigured := strings.TrimSpace(os.Getenv("DATABASE_URL")) != ""
	store, pool, err := auth.OpenStore(ctx)
	if err != nil {
		if refuseToStart(err) {
			logger.Error("refusing to start: runtime role is superuser or bypasses row level security")
			os.Exit(1)
		}
		logger.Error("failed to initialize auth store", "error", err)
		os.Exit(1)
	}
	if pool != nil {
		defer pool.Close()
	}

	authSvc := auth.NewServiceFromEnv(store)
	if authSvc.SessionTTL == 0 {
		authSvc.SessionTTL = auth.DefaultSessionTTL()
	}
	if authSvc.CeremonyTTL == 0 {
		authSvc.CeremonyTTL = auth.DefaultCeremonyTTL()
	}
	if authSvc.StepUpTTL == 0 {
		authSvc.StepUpTTL = auth.DefaultStepUpTTL()
	}

	// Production: refuse empty bootstrap token so insecure open setup cannot linger.
	if isProduction() && strings.TrimSpace(authSvc.BootstrapToken) == "" {
		logger.Warn("GEO_ENV=production: bootstrap token unset; setup disabled until configured")
	}

	ttlSec, _ := strconv.Atoi(os.Getenv("LIVE_LOCATION_TTL_SECONDS"))
	if ttlSec <= 0 {
		ttlSec = 90
	}

	rdb := handlers.ParseRedisURL(os.Getenv("REDIS_URL"))
	if rdb != nil {
		pingCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		if err := rdb.Ping(pingCtx).Err(); err != nil {
			logger.Warn("redis unavailable at startup; live locations will return empty", "error", err)
		}
		cancel()
	} else {
		logger.Info("REDIS_URL unset; live locations will return empty lists")
	}

	metrics := observability.NewMetrics("core-api")
	api := &handlers.API{
		Auth:         authSvc,
		Store:        store,
		DB:           pool,
		Redis:        rdb,
		Resources:    handlers.NewResourceStore(),
		Metrics:      metrics,
		LiveTTL:      time.Duration(ttlSec) * time.Second,
		HealthProbes: handlers.HealthProbeConfigFromEnv(),
		Ready: func() error {
			if dbConfigured && pool == nil {
				return errors.New("database pool unavailable")
			}
			if pool != nil {
				c, cancel := context.WithTimeout(context.Background(), 2*time.Second)
				err := pool.Ping(c)
				cancel()
				if err != nil {
					return err
				}
			}
			if rdb != nil {
				c, cancel := context.WithTimeout(context.Background(), 2*time.Second)
				err := rdb.Ping(c).Err()
				cancel()
				if err != nil {
					return err
				}
			}
			return nil
		},
	}

	addr := os.Getenv("CORE_API_ADDR")
	if addr == "" {
		addr = ":8080"
	}

	srv := &http.Server{
		Addr:              addr,
		Handler:           handlers.NewRouter(api, authSvc),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		logger.Info("core-api listening", "addr", addr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Error("http server error", "error", err)
			os.Exit(1)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
	if rdb != nil {
		_ = rdb.Close()
	}
}

// refuseToStart reports whether the process must exit instead of listening.
// A database outage is not this case: OpenStore still fails closed, but only
// a superuser or BYPASSRLS role is the role-bypass refusal.
func refuseToStart(err error) bool {
	return errors.Is(err, auth.ErrRoleBypassesRLS)
}

func isProduction() bool {
	env := strings.ToLower(strings.TrimSpace(os.Getenv("GEO_ENV")))
	return env == "production" || env == "prod"
}
