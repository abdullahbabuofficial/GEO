package main

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Simulator is an in-memory CAMARA r4.3-oriented stub.
type Simulator struct {
	log           *slog.Logger
	clientID      string
	clientSecret  string
	webhookSecret string
	mu            sync.RWMutex
	tokens        map[string]time.Time // token -> expiry
	devices       map[string]deviceState
	simSwaps      map[string]simSwapState
	subscriptions map[string]*subscription
	httpClient    *http.Client
}

func NewSimulator(log *slog.Logger, clientID, clientSecret, webhookSecret string) *Simulator {
	return &Simulator{
		log:           log,
		clientID:      clientID,
		clientSecret:  clientSecret,
		webhookSecret: webhookSecret,
		tokens:        make(map[string]time.Time),
		devices:       make(map[string]deviceState),
		simSwaps:      make(map[string]simSwapState),
		subscriptions: make(map[string]*subscription),
		httpClient:    &http.Client{Timeout: 5 * time.Second},
	}
}

func (s *Simulator) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "mode": modeLabel})
	})

	mux.HandleFunc("POST /oauth2/v1/token", s.handleToken)

	// Location Verification 3.1.0
	mux.Handle("POST /location-verification/v1/verify", s.withBearer(http.HandlerFunc(s.handleVerify)))
	// Geofencing Subscriptions 0.6.0
	mux.Handle("POST /geofencing/v0.6/subscriptions", s.withBearer(http.HandlerFunc(s.handleCreateSubscription)))
	mux.Handle("GET /geofencing/v0.6/subscriptions", s.withBearer(http.HandlerFunc(s.handleListSubscriptions)))
	mux.Handle("GET /geofencing/v0.6/subscriptions/{id}", s.withBearer(http.HandlerFunc(s.handleGetSubscription)))
	mux.Handle("DELETE /geofencing/v0.6/subscriptions/{id}", s.withBearer(http.HandlerFunc(s.handleDeleteSubscription)))
	// SIM Swap 2.2.0
	mux.Handle("POST /sim-swap/v2/check", s.withBearer(http.HandlerFunc(s.handleSimSwapCheck)))

	// Local-only simulation controls (no bearer — not a CAMARA surface).
	mux.HandleFunc("POST /simulate/device-location", s.handleSetDeviceLocation)
	mux.HandleFunc("POST /simulate/geofence-event", s.handleSimulateGeofenceEvent)
	mux.HandleFunc("POST /simulate/sim-swap", s.handleSimulateSimSwap)

	return recoverMiddleware(mux)
}

func recoverMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "panic", "mode": modeLabel})
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func (s *Simulator) withBearer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		if !strings.HasPrefix(auth, "Bearer ") {
			writeJSON(w, http.StatusUnauthorized, map[string]any{
				"status": 401, "code": "UNAUTHENTICATED", "message": "missing bearer token", "mode": modeLabel,
			})
			return
		}
		token := strings.TrimPrefix(auth, "Bearer ")
		s.mu.RLock()
		exp, ok := s.tokens[token]
		s.mu.RUnlock()
		if !ok || time.Now().After(exp) {
			writeJSON(w, http.StatusUnauthorized, map[string]any{
				"status": 401, "code": "UNAUTHENTICATED", "message": "invalid or expired token", "mode": modeLabel,
			})
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Simulator) handleToken(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_request", "mode": modeLabel})
		return
	}
	if r.Form.Get("grant_type") != "client_credentials" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "unsupported_grant_type", "mode": modeLabel})
		return
	}
	id, secret := r.Form.Get("client_id"), r.Form.Get("client_secret")
	if id == "" || secret == "" {
		if u, p, ok := r.BasicAuth(); ok {
			id, secret = u, p
		}
	}
	if id != s.clientID || secret != s.clientSecret {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "invalid_client", "mode": modeLabel})
		return
	}
	token := "sim-" + newID()
	exp := time.Now().Add(time.Hour)
	s.mu.Lock()
	s.tokens[token] = exp
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{
		"access_token": token,
		"token_type":   "Bearer",
		"expires_in":   3600,
		"mode":         modeLabel,
	})
}

// handleVerify implements Location Verification 3.1.0 against the simulated UE position.
func (s *Simulator) handleVerify(w http.ResponseWriter, r *http.Request) {
	var req verifyRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"status": 400, "code": "INVALID_ARGUMENT", "message": "bad json", "mode": modeLabel})
		return
	}
	if req.Device.PhoneNumber == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"status": 400, "code": "INVALID_ARGUMENT", "message": "device.phoneNumber required", "mode": modeLabel})
		return
	}
	if !strings.EqualFold(req.Area.AreaType, "CIRCLE") || req.Area.Radius <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"status": 400, "code": "INVALID_ARGUMENT", "message": "CIRCLE area with positive radius required", "mode": modeLabel})
		return
	}

	s.mu.RLock()
	loc, ok := s.devices[req.Device.PhoneNumber]
	s.mu.RUnlock()
	if !ok {
		writeJSON(w, http.StatusOK, verifyResponse{
			VerificationResult: "UNKNOWN",
			Mode:               modeLabel,
		})
		return
	}

	d := distanceMeters(loc.Latitude, loc.Longitude, req.Area.Center.Latitude, req.Area.Center.Longitude)
	result := "FALSE"
	match := 0
	if d <= req.Area.Radius {
		result = "TRUE"
		match = int(100 * (1 - d/req.Area.Radius))
		if match < 50 {
			match = 50
		}
		if match > 99 {
			match = 99
		}
	} else if d <= req.Area.Radius*1.25 {
		result = "PARTIAL"
		match = 30
	}

	resp := verifyResponse{
		VerificationResult: result,
		MatchRate:          &match,
		LastLocationTime:   loc.UpdatedAt.UTC().Format(time.RFC3339),
		Mode:               modeLabel,
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Simulator) handleCreateSubscription(w http.ResponseWriter, r *http.Request) {
	var req createSubscriptionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"status": 400, "code": "INVALID_ARGUMENT", "message": "bad json", "mode": modeLabel})
		return
	}
	if req.Sink == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"status": 400, "code": "INVALID_ARGUMENT", "message": "sink required", "mode": modeLabel})
		return
	}
	area := req.Config.SubscriptionDetail.Area
	if !strings.EqualFold(area.AreaType, "CIRCLE") || area.Radius <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"status": 400, "code": "INVALID_ARGUMENT", "message": "circles only", "mode": modeLabel})
		return
	}
	if len(req.Types) == 0 {
		req.Types = []string{
			"org.camaraproject.geofencing.v0.area-entered",
			"org.camaraproject.geofencing.v0.area-left",
		}
	}

	id := newID()
	now := time.Now().UTC()
	sub := &subscription{
		ID:        id,
		Protocol:  "HTTP",
		Sink:      req.Sink,
		Types:     req.Types,
		Config:    req.Config,
		StartsAt:  now,
		ExpiresAt: req.Config.SubscriptionExpireTime,
		Status:    "ACTIVE",
		Mode:      modeLabel,
	}
	s.mu.Lock()
	s.subscriptions[id] = sub
	s.mu.Unlock()
	writeJSON(w, http.StatusCreated, sub)
}

func (s *Simulator) handleListSubscriptions(w http.ResponseWriter, _ *http.Request) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*subscription, 0, len(s.subscriptions))
	for _, sub := range s.subscriptions {
		out = append(out, sub)
	}
	writeJSON(w, http.StatusOK, map[string]any{"subscriptions": out, "mode": modeLabel})
}

func (s *Simulator) handleGetSubscription(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	s.mu.RLock()
	sub, ok := s.subscriptions[id]
	s.mu.RUnlock()
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"status": 404, "code": "NOT_FOUND", "message": "subscription not found", "mode": modeLabel})
		return
	}
	writeJSON(w, http.StatusOK, sub)
}

func (s *Simulator) handleDeleteSubscription(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	s.mu.Lock()
	_, ok := s.subscriptions[id]
	if ok {
		delete(s.subscriptions, id)
	}
	s.mu.Unlock()
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"status": 404, "code": "NOT_FOUND", "message": "subscription not found", "mode": modeLabel})
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Simulator) handleSimSwapCheck(w http.ResponseWriter, r *http.Request) {
	var req simSwapCheckRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"status": 400, "code": "INVALID_ARGUMENT", "message": "bad json", "mode": modeLabel})
		return
	}
	if req.PhoneNumber == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"status": 400, "code": "INVALID_ARGUMENT", "message": "phoneNumber required", "mode": modeLabel})
		return
	}
	s.mu.RLock()
	st, ok := s.simSwaps[req.PhoneNumber]
	s.mu.RUnlock()

	resp := simSwapCheckResponse{Swapped: false, Mode: modeLabel}
	if ok {
		resp.Swapped = st.Swapped
		if !st.ChangedAt.IsZero() {
			resp.LatestSimChange = st.ChangedAt.UTC().Format(time.RFC3339)
		}
		if req.MaxAge != nil && st.Swapped && !st.ChangedAt.IsZero() {
			ageH := time.Since(st.ChangedAt).Hours()
			if ageH > float64(*req.MaxAge) {
				resp.Swapped = false
			}
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Simulator) handleSetDeviceLocation(w http.ResponseWriter, r *http.Request) {
	var req deviceLocationRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.PhoneNumber == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "phoneNumber, latitude, longitude required", "mode": modeLabel})
		return
	}
	s.mu.Lock()
	s.devices[req.PhoneNumber] = deviceState{
		Latitude:  req.Latitude,
		Longitude: req.Longitude,
		UpdatedAt: time.Now().UTC(),
	}
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "mode": modeLabel})
}

func (s *Simulator) handleSimulateSimSwap(w http.ResponseWriter, r *http.Request) {
	var req simulateSimSwapRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.PhoneNumber == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "phoneNumber required", "mode": modeLabel})
		return
	}
	changed := time.Now().UTC()
	if req.ChangedAt != "" {
		if t, err := time.Parse(time.RFC3339, req.ChangedAt); err == nil {
			changed = t
		}
	}
	s.mu.Lock()
	s.simSwaps[req.PhoneNumber] = simSwapState{Swapped: req.Swapped, ChangedAt: changed}
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "mode": modeLabel})
}

func (s *Simulator) handleSimulateGeofenceEvent(w http.ResponseWriter, r *http.Request) {
	var req simulateGeofenceEventRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "bad json", "mode": modeLabel})
		return
	}
	switch req.EventType {
	case "org.camaraproject.geofencing.v0.area-entered",
		"org.camaraproject.geofencing.v0.area-left":
	default:
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "unsupported eventType", "mode": modeLabel})
		return
	}

	s.mu.RLock()
	sub, ok := s.subscriptions[req.SubscriptionID]
	s.mu.RUnlock()
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "subscription not found", "mode": modeLabel})
		return
	}

	eventID := newID()
	now := time.Now().UTC()
	data := map[string]any{
		"subscriptionId": sub.ID,
		"area": map[string]any{
			"areaType": "CIRCLE",
			"center": map[string]float64{
				"latitude":  sub.Config.SubscriptionDetail.Area.Center.Latitude,
				"longitude": sub.Config.SubscriptionDetail.Area.Center.Longitude,
			},
			"radius": sub.Config.SubscriptionDetail.Area.Radius,
		},
		"device": map[string]string{
			"phoneNumber": sub.Config.SubscriptionDetail.Device.PhoneNumber,
		},
		"mode": modeLabel,
	}
	ce := map[string]any{
		"specversion":     "1.0",
		"id":              eventID,
		"source":          "urn:geo-sentinel:camara-simulator",
		"type":            req.EventType,
		"time":            now.Format(time.RFC3339Nano),
		"datacontenttype": "application/json",
		"data":            data,
	}
	body, err := json.Marshal(ce)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "marshal failed", "mode": modeLabel})
		return
	}

	httpReq, err := http.NewRequestWithContext(r.Context(), http.MethodPost, sub.Sink, bytes.NewReader(body))
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": "sink request build failed", "mode": modeLabel})
		return
	}
	httpReq.Header.Set("Content-Type", "application/cloudevents+json")
	httpReq.Header.Set("Ce-Id", eventID)
	httpReq.Header.Set("Ce-Type", req.EventType)
	httpReq.Header.Set("Ce-Source", "urn:geo-sentinel:camara-simulator")
	httpReq.Header.Set("Ce-Specversion", "1.0")
	httpReq.Header.Set("Ce-Time", now.Format(time.RFC3339Nano))
	sig := signBody(s.webhookSecret, body)
	httpReq.Header.Set("X-Camara-Signature", "sha256="+sig)

	resp, err := s.httpClient.Do(httpReq)
	if err != nil {
		s.log.Warn("geofence cloud event delivery failed", "subscription_id", sub.ID, "err", err.Error())
		writeJSON(w, http.StatusBadGateway, map[string]any{
			"error":   "sink delivery failed",
			"eventId": eventID,
			"mode":    modeLabel,
		})
		return
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)

	writeJSON(w, http.StatusAccepted, map[string]any{
		"delivered":      true,
		"eventId":        eventID,
		"sinkStatus":     resp.StatusCode,
		"subscriptionId": sub.ID,
		"mode":           modeLabel,
	})
}

func signBody(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}

func newID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		fmt.Fprintf(w, `{"error":"encode failed","mode":%q}`, modeLabel)
	}
}
