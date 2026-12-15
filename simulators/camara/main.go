package main

import (
	"log/slog"
	"net/http"
	"os"
	"time"
)

func main() {
	addr := envOr("CAMARA_SIM_ADDR", ":8090")
	clientID := envOr("CAMARA_SIM_CLIENT_ID", "geo-sim-client")
	clientSecret := envOr("CAMARA_SIM_CLIENT_SECRET", "geo-sim-secret")
	webhookSecret := envOr("CAMARA_SIM_WEBHOOK_SECRET", "dev-webhook-secret")

	log := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	sim := NewSimulator(log, clientID, clientSecret, webhookSecret)

	srv := &http.Server{
		Addr:              addr,
		Handler:           sim.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Info("camara simulator listening", "addr", addr, "mode", modeLabel, "release", "CAMARA r4.3")
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Error("server stopped", "err", err.Error())
		os.Exit(1)
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
