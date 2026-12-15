package main

import (
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

func main() {
	addr := envOr("INGEST_GATEWAY_ADDR", ":8081")
	ttlSec, _ := strconv.Atoi(envOr("LIVE_LOCATION_TTL_SECONDS", "90"))
	if ttlSec <= 0 {
		ttlSec = 90
	}

	var rdb *redis.Client
	if redisURL := strings.TrimSpace(os.Getenv("REDIS_URL")); redisURL != "" {
		opt, err := redis.ParseURL(redisURL)
		if err != nil {
			log.Fatalf("REDIS_URL: %v", err)
		}
		rdb = redis.NewClient(opt)
	} else {
		log.Printf("REDIS_URL unset — using in-memory live store")
	}

	deviceSecrets := parseKV(os.Getenv("INGEST_DEVICE_SECRETS"))
	liveTokens := parseKV(os.Getenv("INGEST_LIVE_TOKENS"))
	if len(liveTokens) == 0 {
		// Dev scaffold token — replace in production.
		liveTokens["dev-live-token"] = "*"
	}

	gw := &Gateway{
		Live:       NewLiveStore(rdb),
		Trips:      NewMemoryTripStore(),
		Recording:  NewRecordingRegistry(),
		Hub:        NewLiveHub(),
		DeviceAuth: NewDeviceAuth(deviceSecrets),
		LiveAuth:   NewLiveClientAuth(liveTokens),
		LiveTTL:    time.Duration(ttlSec) * time.Second,
	}

	log.Printf("ingest-gateway listening on %s (live TTL=%ds)", addr, ttlSec)
	if err := http.ListenAndServe(addr, NewRouter(gw)); err != nil {
		log.Fatal(err)
	}
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

// parseKV parses "id:secret,id2:secret2" maps.
func parseKV(raw string) map[string]string {
	out := map[string]string{}
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return out
	}
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		k, v, ok := strings.Cut(part, ":")
		if !ok {
			continue
		}
		out[strings.TrimSpace(k)] = strings.TrimSpace(v)
	}
	return out
}
