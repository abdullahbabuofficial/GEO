package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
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

	api := &handlers.API{
		Auth:  authSvc,
		Store: store,
		DB:    pool,
		Ready: func() error {
			if pool == nil {
				return nil
			}
			c, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			return pool.Ping(c)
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
}
