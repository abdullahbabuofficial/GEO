package main

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/abdullahbabuofficial/GEO/internal/privacy"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/gorilla/websocket"
)

// NewRouter builds the ingest-gateway HTTP/WS surface.
func NewRouter(g *Gateway) http.Handler {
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

	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"service":"ingest-gateway"}`))
	})

	r.Get("/ws/v1/telemetry", g.handleTelemetryWS)
	r.Get("/ws/v1/live", g.handleLiveWS)

	// Test/control helpers for recording state (scaffold; core-api will own these).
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
	deviceID := r.Header.Get("X-Device-Id")
	sessionID := r.Header.Get("X-Device-Session")
	ts := r.Header.Get("X-Device-Timestamp")
	sig := r.Header.Get("X-Device-Signature")

	// Handshake body is empty; signature covers headers-derived identity.
	if _, err := g.DeviceAuth.ValidateTelemetryAuth(deviceID, sessionID, ts, sig, ""); err != nil {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	conn, err := g.wsUpgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()

	_ = conn.SetReadDeadline(time.Now().Add(120 * time.Second))
	conn.SetPongHandler(func(string) error {
		_ = conn.SetReadDeadline(time.Now().Add(120 * time.Second))
		return nil
	})

	for {
		_, data, err := conn.ReadMessage()
		if err != nil {
			return
		}
		_ = conn.SetReadDeadline(time.Now().Add(120 * time.Second))

		var msg TelemetryMessage
		if err := json.Unmarshal(data, &msg); err != nil {
			_ = conn.WriteJSON(AckMessage{OK: false, Error: "bad_json"})
			continue
		}
		if msg.DeviceID == "" {
			msg.DeviceID = deviceID
		}
		if msg.DeviceID != deviceID {
			_ = conn.WriteJSON(AckMessage{OK: false, Error: "device_mismatch"})
			continue
		}

		ack := g.HandleTelemetry(r.Context(), msg)
		if err := conn.WriteJSON(ack); err != nil {
			return
		}
	}
}

func (g *Gateway) handleLiveWS(w http.ResponseWriter, r *http.Request) {
	scope, err := g.LiveAuth.Authorize(r.Header.Get("Authorization"))
	if err != nil {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}

	conn, err := g.wsUpgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}

	client := &liveClient{
		conn:  conn,
		scope: scope,
		send:  make(chan []byte, 16),
	}
	g.Hub.register(client)

	go func() {
		defer func() {
			g.Hub.unregister(client)
			_ = conn.Close()
		}()
		for payload := range client.send {
			_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			if err := conn.WriteMessage(websocket.TextMessage, payload); err != nil {
				return
			}
		}
	}()

	// Read loop: keep-alives / disconnect detection.
	for {
		if _, _, err := conn.ReadMessage(); err != nil {
			g.Hub.unregister(client)
			_ = conn.Close()
			return
		}
	}
}

func (g *Gateway) handleStartRecording(w http.ResponseWriter, r *http.Request) {
	deviceID := chi.URLParam(r, "deviceID")
	var body struct {
		TripID string `json:"trip_id"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&body)
	if body.TripID == "" {
		http.Error(w, "trip_id required", http.StatusBadRequest)
		return
	}
	g.Recording.Start(deviceID, body.TripID)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "trip_id": body.TripID})
}

func (g *Gateway) handleStopRecording(w http.ResponseWriter, r *http.Request) {
	deviceID := chi.URLParam(r, "deviceID")
	g.Recording.Stop(deviceID)
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"ok":true}`))
}
