package main

import (
	"context"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/abdullahbabuofficial/GEO/internal/observability"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	cfg := LoadConfig()
	log := observability.NewLogger("camara-bridge")
	observability.ConfigureTracing(log, "camara-bridge")

	provider := NewProviderFromConfig(cfg)
	var deduper EventDeduper = NewMemoryEventDeduper(cfg.DedupTTL)
	var evidence ConfidenceEvidenceSink = NewMemoryEvidenceStore(log)
	var consentChecker func(ctx context.Context, ownerID string) (bool, error)
	var readyCheck func(ctx context.Context) error

	var pool *pgxpool.Pool
	if cfg.DatabaseURL != "" {
		p, err := pgxpool.New(context.Background(), cfg.DatabaseURL)
		if err != nil {
			log.Error("failed to initialize postgres pool", "err", err)
			os.Exit(1)
		}
		pool = p
		defer pool.Close()

		pingCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		if err := pool.Ping(pingCtx); err != nil {
			log.Warn("postgres ping failed at startup; /readyz will fail closed until reachable", "err", err)
		}
		cancel()

		deduper = NewPostgresEventDeduper(pool)
		evidence = NewPostgresEvidenceStore(pool, log)
		consentChecker = NewPostgresConsentChecker(pool)
		readyCheck = func(ctx context.Context) error {
			c, cancel := context.WithTimeout(ctx, 2*time.Second)
			defer cancel()
			return pool.Ping(c)
		}
	} else {
		log.Info("DATABASE_URL unset; using in-memory dedup and evidence stores")
	}

	life := NewSubscriptionLifecycle(log, provider, 100)

	stop := make(chan struct{})
	go runSweepLoop(life, stop)

	srv := NewServer(cfg, log, provider, deduper, evidence, life)
	srv.ConsentChecker = consentChecker
	srv.ReadyCheck = readyCheck

	httpSrv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Info("camara-bridge listening",
			"addr", cfg.Addr,
			"mode", cfg.Mode,
			"release", "CAMARA r4.3",
		)
		if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			errCh <- err
		}
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	select {
	case err := <-errCh:
		log.Error("camara-bridge stopped unexpectedly", "err", err)
		close(stop)
		os.Exit(1)
	case sig := <-sigCh:
		log.Info("camara-bridge shutting down", "signal", sig.String())
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := httpSrv.Shutdown(shutdownCtx); err != nil {
			log.Error("camara-bridge graceful shutdown error", "err", err)
		}
		close(stop)
	}
}
