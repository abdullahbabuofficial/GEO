package main

import (
	"context"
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
		log.Fatalf("store: %v", err)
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
			c, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			if pool != nil {
				if err := pool.Ping(c); err != nil {
					return err
				}
			}
			if rdb != nil {
				if err := rdb.Ping(c).Err(); err != nil {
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

func isProduction() bool {
	env := strings.ToLower(strings.TrimSpace(os.Getenv("GEO_ENV")))
	return env == "production" || env == "prod"
}
