package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/abdullahbabuofficial/GEO/internal/auth"
	"github.com/abdullahbabuofficial/GEO/internal/observability"
	"github.com/abdullahbabuofficial/GEO/internal/privacy"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/gorilla/websocket"
)

const (
	defaultWSReadTimeout = 120 * time.Second
	defaultWSWriteWait   = 10 * time.Second
)

// NewRouter builds the ingest-gateway HTTP/WS surface.
func NewRouter(g *Gateway) http.Handler {
	if g.Metrics == nil {
		g.Metrics = observability.NewMetrics("ingest-gateway")
	}
	if g.Hub == nil {
		g.Hub = NewLiveHub()
	}

	upgrader := websocket.Upgrader{
		ReadBufferSize:  1024,
		WriteBufferSize: 1024,
		CheckOrigin:     g.checkOrigin,
	}
	g.wsUpgrader = &upgrader

	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Recoverer)
	r.Use(noStoreMiddleware)
	r.Use(g.Metrics.Middleware)

	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"service":"ingest-gateway"}`))
	})

	r.Get("/readyz", g.handleReadyz)
	r.Handle("/metrics", g.Metrics.Handler())

	r.Get("/ws/v1/telemetry", g.handleTelemetryWS)
	r.Get("/ws/v1/live", g.handleLiveWS)

	// Authenticated recording state control endpoints (F-08).
	r.Post("/v1/devices/{deviceID}/recording/start", g.handleStartRecording)
	r.Post("/v1/devices/{deviceID}/recording/stop", g.handleStopRecording)

	return r
}

func noStoreMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set(privacy.HeaderCacheControl, privacy.CacheControlNoStoreNoCache)
		w.Header().Set(privacy.HeaderPragma, privacy.PragmaNoCache)
		next.ServeHTTP(w, r)
	})
}

func (g *Gateway) handleReadyz(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()

	w.Header().Set("Content-Type", "application/json")
	if g.DB != nil {
		if err := g.DB.Ping(ctx); err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"ok":      false,
				"service": "ingest-gateway",
				"error":   "database_unavailable",
			})
			return
		}
	}
	if g.Redis != nil {
		if err := g.Redis.Ping(ctx).Err(); err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"ok":      false,
				"service": "ingest-gateway",
				"error":   "redis_unavailable",
			})
			return
		}
	}
	_, _ = w.Write([]byte(`{"ok":true,"service":"ingest-gateway"}`))
}

func (g *Gateway) checkOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	prod := isProductionEnv()
	if len(g.AllowOrigins) == 0 {
		// Development scaffold: allow all. Production requires GEO_RP_ORIGINS.
		return !prod
	}
	if origin == "" {
		// Non-browser clients (device apps) often omit Origin.
		return true
	}
	for _, allowed := range g.AllowOrigins {
		if strings.EqualFold(allowed, origin) {
			return true
		}
	}
	return false
}

func isProductionEnv() bool {
	env := strings.ToLower(strings.TrimSpace(os.Getenv("GEO_ENV")))
	return env == "production" || env == "prod"
}

func (g *Gateway) handleTelemetryWS(w http.ResponseWriter, r *http.Request) {
	if g.DeviceAuth == nil {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	deviceID := r.Header.Get("X-Device-Id")
	sessionID := r.Header.Get("X-Device-Session")
	ts := r.Header.Get("X-Device-Timestamp")
	sig := r.Header.Get("X-Device-Signature")

	// Handshake body is empty; signature covers headers-derived identity.
	claims, err := g.DeviceAuth.ValidateTelemetryAuthContext(r.Context(), deviceID, sessionID, ts, sig, "")
	if err != nil {
		if errors.Is(auth.AsUnavailable(err), auth.ErrDBUnavailable) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"ok":false,"error":"database_unavailable"}`))
			return
		}
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	conn, err := g.wsUpgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	if g.Metrics != nil {
		g.Metrics.ActiveWSConnections.WithLabelValues(g.Metrics.Service, "telemetry").Inc()
		defer g.Metrics.ActiveWSConnections.WithLabelValues(g.Metrics.Service, "telemetry").Dec()
	}
	defer conn.Close()

	_ = conn.SetReadDeadline(time.Now().Add(defaultWSReadTimeout))
	conn.SetPongHandler(func(string) error {
		_ = conn.SetReadDeadline(time.Now().Add(defaultWSReadTimeout))
		return nil
	})

	for {
		_, data, err := conn.ReadMessage()
		if err != nil {
			return
		}
		_ = conn.SetReadDeadline(time.Now().Add(defaultWSReadTimeout))

		var msg TelemetryMessage
		if err := json.Unmarshal(data, &msg); err != nil {
			_ = conn.WriteJSON(errorAck(claims.DeviceID, 0, time.Now().UTC(), "bad_json", "invalid json payload"))
			continue
		}
		if msg.DeviceID == "" {
			msg.DeviceID = claims.DeviceID
		}
		if msg.DeviceID != claims.DeviceID {
			_ = conn.WriteJSON(errorAck(claims.DeviceID, 0, time.Now().UTC(), "device_mismatch", "device_id mismatch"))
			continue
		}

		ack := g.HandleTelemetryWithClaims(r.Context(), msg, &claims)
		if err := conn.WriteJSON(ack); err != nil {
			return
		}
		if ack.Error == "device_revoked" {
			return
		}
	}
}

func (g *Gateway) liveReadTimeout() time.Duration {
	if g.LiveReadTimeout > 0 {
		return g.LiveReadTimeout
	}
	return defaultWSReadTimeout
}

func (g *Gateway) livePingInterval(readTimeout time.Duration) time.Duration {
	if g.LivePingInterval > 0 && g.LivePingInterval < readTimeout {
		return g.LivePingInterval
	}
	interval := readTimeout / 2
	if interval < 10*time.Millisecond {
		interval = 10 * time.Millisecond
	}
	return interval
}

func (g *Gateway) isLiveSessionActive(sessionID string) bool {
	if sessionID == "" {
		return true
	}
	if g.AuthStore == nil {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	sess, err := g.AuthStore.GetSessionByID(ctx, sessionID)
	if err != nil || sess == nil {
		return false
	}
	if sess.RevokedAt != nil || !time.Now().UTC().Before(sess.ExpiresAt) {
		return false
	}
	return true
}

func (g *Gateway) handleLiveWS(w http.ResponseWriter, r *http.Request) {
	var ownerID, sessionID, scope string

	// Primary authentication: owner browser session cookie (__Host-geo_session / geo_session).
	// A presented cookie whose lookup hits a database outage is 503. No cookie stays 401.
	sess, sessErr := resolveOwnerSession(r.Context(), r, g.AuthStore)
	if errors.Is(sessErr, auth.ErrDBUnavailable) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte(`{"ok":false,"error":"database_unavailable"}`))
		return
	}
	if sessErr == nil && sess != nil {
		ownerID = sess.OwnerID
		sessionID = sess.ID
	} else if !isProductionEnv() && g.LiveAuth != nil {
		// Optional non-wildcard dev bearer token when explicitly configured in INGEST_LIVE_TOKENS.
		if s, err := g.LiveAuth.Authorize(r.Header.Get("Authorization")); err == nil && s != "" {
			scope = s
		}
	}

	if ownerID == "" && scope == "" {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	conn, err := g.wsUpgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	if g.Metrics != nil {
		g.Metrics.ActiveWSConnections.WithLabelValues(g.Metrics.Service, "live").Inc()
		defer g.Metrics.ActiveWSConnections.WithLabelValues(g.Metrics.Service, "live").Dec()
	}

	client := &liveClient{
		conn:    conn,
		ownerID: ownerID,
		scope:   scope,
		send:    make(chan []byte, 32),
	}
	g.Hub.register(client)

	// Send initial live.hello frame immediately on connect.
	ttl := privacy.ClampLiveTTL(g.LiveTTL)
	hello := LiveHello{
		Type:       "live.hello",
		ServerTime: time.Now().UTC().Format(time.RFC3339),
		TTLSeconds: int(ttl.Seconds()),
		OwnerID:    ownerID,
	}
	if helloBytes, err := json.Marshal(hello); err == nil {
		client.send <- helloBytes
	}

	readTimeout := g.liveReadTimeout()
	pingInterval := g.livePingInterval(readTimeout)
	writeWait := defaultWSWriteWait
	if readTimeout < writeWait {
		writeWait = readTimeout
	}

	_ = conn.SetReadDeadline(time.Now().Add(readTimeout))
	conn.SetPongHandler(func(string) error {
		if !g.isLiveSessionActive(sessionID) {
			return errors.New("session revoked or expired")
		}
		_ = conn.SetReadDeadline(time.Now().Add(readTimeout))
		return nil
	})

	go func() {
		ticker := time.NewTicker(pingInterval)
		defer func() {
			ticker.Stop()
			g.Hub.unregister(client)
			_ = conn.Close()
		}()
		closeRevoked := func() {
			_ = conn.SetWriteDeadline(time.Now().Add(writeWait))
			_ = conn.WriteMessage(
				websocket.CloseMessage,
				websocket.FormatCloseMessage(websocket.ClosePolicyViolation, "session_revoked"),
			)
		}
		for {
			select {
			case payload, ok := <-client.send:
				if !ok {
					_ = conn.SetWriteDeadline(time.Now().Add(writeWait))
					_ = conn.WriteMessage(websocket.CloseMessage, []byte{})
					return
				}
				if !g.isLiveSessionActive(sessionID) {
					closeRevoked()
					return
				}
				_ = conn.SetWriteDeadline(time.Now().Add(writeWait))
				if err := conn.WriteMessage(websocket.TextMessage, payload); err != nil {
					return
				}
			case <-ticker.C:
				if !g.isLiveSessionActive(sessionID) {
					closeRevoked()
					return
				}
				_ = conn.SetWriteDeadline(time.Now().Add(writeWait))
				if err := conn.WriteMessage(websocket.PingMessage, nil); err != nil {
					return
				}
			}
		}
	}()

	// Read loop: enforces read deadline so idle/zombie sockets close cleanly.
	for {
		if _, _, err := conn.ReadMessage(); err != nil {
			g.Hub.unregister(client)
			_ = conn.Close()
			return
		}
		if !g.isLiveSessionActive(sessionID) {
			g.Hub.unregister(client)
			_ = conn.Close()
			return
		}
		_ = conn.SetReadDeadline(time.Now().Add(readTimeout))
	}
}

func (g *Gateway) authorizeRecordingControl(r *http.Request, deviceID string) (int, error) {
	// Option 1: explicit internal/admin bearer token (GEO_ADMIN_TOKEN).
	if g.AdminToken != "" {
		if tok := extractBearerToken(r.Header.Get("Authorization")); constantTimeTokenMatch(tok, g.AdminToken) {
			return http.StatusOK, nil
		}
	}

	// Option 2: owner session cookie verified against auth.Store + device ownership check.
	sess, err := resolveOwnerSession(r.Context(), r, g.AuthStore)
	if errors.Is(err, auth.ErrDBUnavailable) {
		return http.StatusServiceUnavailable, errors.New("database_unavailable")
	}
	if err != nil || sess == nil {
		return http.StatusUnauthorized, errors.New("unauthorized")
	}
	dev, err := g.AuthStore.GetDevice(r.Context(), deviceID)
	if err != nil {
		if errors.Is(err, auth.ErrNotFound) {
			return http.StatusNotFound, errors.New("device not found")
		}
		if errors.Is(auth.AsUnavailable(err), auth.ErrDBUnavailable) {
			return http.StatusServiceUnavailable, errors.New("database_unavailable")
		}
		return http.StatusInternalServerError, errors.New("device lookup failed")
	}
	if dev.OwnerID != sess.OwnerID {
		return http.StatusForbidden, errors.New("forbidden")
	}
	return http.StatusOK, nil
}

func (g *Gateway) handleStartRecording(w http.ResponseWriter, r *http.Request) {
	deviceID := chi.URLParam(r, "deviceID")
	if status, err := g.authorizeRecordingControl(r, deviceID); err != nil {
		http.Error(w, err.Error(), status)
		return
	}

	var body struct {
		TripID string `json:"trip_id"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&body)
	if strings.TrimSpace(body.TripID) == "" {
		http.Error(w, "trip_id required", http.StatusBadRequest)
		return
	}
	if g.Recording != nil {
		g.Recording.StartWithContext(r.Context(), deviceID, strings.TrimSpace(body.TripID))
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "trip_id": strings.TrimSpace(body.TripID)})
}

func (g *Gateway) handleStopRecording(w http.ResponseWriter, r *http.Request) {
	deviceID := chi.URLParam(r, "deviceID")
	if status, err := g.authorizeRecordingControl(r, deviceID); err != nil {
		http.Error(w, err.Error(), status)
		return
	}

	if g.Recording != nil {
		g.Recording.StopWithContext(r.Context(), deviceID)
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"ok":true}`))
}
