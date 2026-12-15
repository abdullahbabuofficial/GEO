package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/abdullahbabuofficial/GEO/internal/auth"
	"github.com/abdullahbabuofficial/GEO/services/core-api/handlers"
)

func main() {
	ctx := context.Background()
	store, pool, err := auth.OpenStore(ctx)
	if err != nil {
		if refuseToStart(err) {
			log.Fatalf("refusing to start: runtime role is superuser or bypasses row level security")
		}
		if errors.Is(err, auth.ErrDBUnavailable) {
			// DATABASE_URL is set but Postgres cannot be used. Do not serve
			// sessions from memory. Setup and login return 503.
			log.Printf("auth store unavailable: %v", err)
			store = auth.NewUnavailableStore(err)
		} else {
			log.Fatalf("store: %v", err)
		}
	} else if pool != nil {
		log.Printf("auth store: postgres")
		defer pool.Close()
	} else {
		log.Printf("auth store: memory (DATABASE_URL unset)")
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
		log.Printf("GEO_ENV=production: bootstrap token unset (setup disabled until token configured)")
	}

	ttlSec, _ := strconv.Atoi(os.Getenv("LIVE_LOCATION_TTL_SECONDS"))
	if ttlSec <= 0 {
		ttlSec = 90
	}

	rdb := handlers.ParseRedisURL(os.Getenv("REDIS_URL"))
	if rdb != nil {
		pingCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		if err := rdb.Ping(pingCtx).Err(); err != nil {
			log.Printf("redis unavailable at startup (live locations will return empty): %v", err)
		}
		cancel()
	} else {
		log.Printf("REDIS_URL unset — live locations return empty lists")
	}

	api := &handlers.API{
		Auth:      authSvc,
		Store:     store,
		DB:        pool,
		Redis:     rdb,
		Resources: handlers.NewResourceStore(),
		LiveTTL:   time.Duration(ttlSec) * time.Second,
		Ready: func() error {
			if strings.TrimSpace(os.Getenv("DATABASE_URL")) != "" && pool == nil {
				return auth.ErrDBUnavailable
			}
			if pool == nil {
				return nil
			}
			c, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			if err := pool.Ping(c); err != nil {
				return auth.ErrDBUnavailable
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
		log.Printf("core-api listening on %s", addr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("listen: %v", err)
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
func refuseToStart(err error) bool {
	return errors.Is(err, auth.ErrRoleBypassesRLS)
}

func isProduction() bool {
	env := strings.ToLower(strings.TrimSpace(os.Getenv("GEO_ENV")))
	return env == "production" || env == "prod"
}
