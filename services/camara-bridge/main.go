package main

import (
	"log/slog"
	"net/http"
	"os"
	"time"
)

func main() {
	cfg := LoadConfig()
	log := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))

	provider := NewProviderFromConfig(cfg)
	deduper := NewMemoryEventDeduper(cfg.DedupTTL)
	evidence := NewMemoryEvidenceSink(log)
	life := NewSubscriptionLifecycle(log, provider, 100)

	stop := make(chan struct{})
	go runSweepLoop(life, stop)

	srv := NewServer(cfg, log, provider, deduper, evidence, life)
	httpSrv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	log.Info("camara-bridge listening",
		"addr", cfg.Addr,
		"mode", cfg.Mode,
		"service", "geo-camara-bridge",
		"release", "CAMARA r4.3",
	)
	if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Error("camara-bridge stopped", "err", err.Error())
		close(stop)
		os.Exit(1)
	}
	close(stop)
}
