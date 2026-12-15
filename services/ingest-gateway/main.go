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
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

func main() {
	logger := observability.NewLogger("ingest-gateway")
	observability.ConfigureTracing(logger, "ingest-gateway")
	metrics := observability.NewMetrics("ingest-gateway")

	addr := envOr("INGEST_GATEWAY_ADDR", ":8081")
	ttlSec, _ := strconv.Atoi(envOr("LIVE_LOCATION_TTL_SECONDS", "90"))
	if ttlSec <= 0 {
		ttlSec = 90
	}

	initCtx, initCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer initCancel()

	var (
		authStore auth.Store
		dbPool    *pgxpool.Pool
	)
	dbURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if dbURL != "" {
		var err error
		authStore, dbPool, err = auth.OpenStore(initCtx)
		if err != nil {
			logger.Error("failed to initialize Postgres store; refusing startup", "error", err)
			os.Exit(1)
		}
		defer dbPool.Close()
		logger.Info("connected to Postgres for durable trips, device auth, consents, and geofences")
	} else {
		if isProduction() {
			logger.Error("GEO_ENV=production requires DATABASE_URL; refusing in-memory fallback")
			os.Exit(1)
		}
		logger.Warn("DATABASE_URL unset — running with in-memory trip store (development only)")
	}

	tripStore, err := selectTripStore(dbURL, dbPool)
	if err != nil {
		logger.Error("trip store selection failed", "error", err)
		os.Exit(1)
	}

	var rdb *redis.Client
	if redisURL := strings.TrimSpace(os.Getenv("REDIS_URL")); redisURL != "" {
		opt, err := redis.ParseURL(redisURL)
		if err != nil {
			logger.Error("invalid REDIS_URL", "error", err)
			os.Exit(1)
		}
		rdb = redis.NewClient(opt)
		if err := rdb.Ping(initCtx).Err(); err != nil {
			logger.Error("failed to connect to Redis", "error", err)
			if isProduction() {
				os.Exit(1)
			}
		}
		defer func() { _ = rdb.Close() }()
	} else {
		logger.Warn("REDIS_URL unset — using in-memory live store")
	}

	deviceSecrets := parseKV(os.Getenv("INGEST_DEVICE_SECRETS"))
	deviceAuth := NewDeviceAuth(deviceSecrets)
	deviceAuth.RequireFrameSignature = isProduction() || envBool("INGEST_REQUIRE_FRAME_SIGNATURE", true)
	if authStore != nil {
		deviceAuth.Lookup = &AuthStoreDeviceLookup{Store: authStore}
	}

	var liveAuth *LiveClientAuth
	if !isProduction() {
		rawTokens := parseKV(os.Getenv("INGEST_LIVE_TOKENS"))
		liveAuth = NewLiveClientAuth(rawTokens)
	} else {
		liveAuth = NewLiveClientAuth(nil)
	}

	hub := NewLiveHub()
	hub.SetRedis(rdb)

	var geofences *GeofenceEvaluator
	if dbPool != nil {
		geofences = NewGeofenceEvaluator(
			NewPostgresGeofenceProvider(dbPool),
			NewPostgresAlertRecorder(dbPool),
			hub,
			metrics,
			logger,
		)
	}

	gw := &Gateway{
		Live:         NewLiveStore(rdb),
		Trips:        tripStore,
		Recording:    NewRedisRecordingRegistry(rdb),
		Hub:          hub,
		DeviceAuth:   deviceAuth,
		LiveAuth:     liveAuth,
		AuthStore:    authStore,
		Consent:      authStore,
		Geofences:    geofences,
		DB:           dbPool,
		Redis:        rdb,
		AdminToken:   strings.TrimSpace(os.Getenv("GEO_ADMIN_TOKEN")),
		LiveTTL:      time.Duration(ttlSec) * time.Second,
		AllowOrigins: splitCSV(os.Getenv("GEO_RP_ORIGINS")),
		Logger:       logger,
		Metrics:      metrics,
	}

	srv := &http.Server{
		Addr:              addr,
		Handler:           NewRouter(gw),
		ReadHeaderTimeout: 10 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("ingest-gateway listening", "addr", addr, "live_ttl_seconds", ttlSec)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	select {
	case err := <-errCh:
		if err != nil {
			logger.Error("ingest-gateway server error", "error", err)
			os.Exit(1)
		}
	case sig := <-sigCh:
		logger.Info("shutdown signal received", "signal", sig.String())
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		gw.Hub.CloseAll()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			logger.Error("graceful shutdown failed", "error", err)
			os.Exit(1)
		}
		logger.Info("ingest-gateway stopped cleanly")
	}
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func envBool(key string, fallback bool) bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv(key)))
	switch v {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	default:
		return fallback
	}
}

func isProduction() bool {
	env := strings.ToLower(strings.TrimSpace(os.Getenv("GEO_ENV")))
	return env == "production" || env == "prod"
}

func splitCSV(s string) []string {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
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
