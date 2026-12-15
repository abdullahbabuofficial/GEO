package main

import (
	"os"
	"strconv"
	"strings"
	"time"
)

// Config loads CAMARA bridge runtime settings.
// CAMARA_MODE=simulator selects the local stub; "provider" is reserved.
type Config struct {
	Addr            string
	Mode            string // simulator | provider
	WebhookSecret   string
	SimulatorURL    string
	SimClientID     string
	SimClientSecret string
	DedupTTL        time.Duration
}

func LoadConfig() Config {
	ttlSec := envInt("CAMARA_DEDUP_TTL_SECONDS", 86400)
	return Config{
		Addr:            envOr("CAMARA_BRIDGE_ADDR", ":8082"),
		Mode:            strings.ToLower(envOr("CAMARA_MODE", "simulator")),
		WebhookSecret:   envOr("CAMARA_WEBHOOK_SECRET", "dev-webhook-secret"),
		SimulatorURL:    strings.TrimRight(envOr("CAMARA_SIMULATOR_URL", "http://localhost:8090"), "/"),
		SimClientID:     envOr("CAMARA_SIM_CLIENT_ID", "geo-sim-client"),
		SimClientSecret: envOr("CAMARA_SIM_CLIENT_SECRET", "geo-sim-secret"),
		DedupTTL:        time.Duration(ttlSec) * time.Second,
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envInt(key string, fallback int) int {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return fallback
	}
	return n
}
