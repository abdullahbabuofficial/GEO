package main

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/abdullahbabuofficial/GEO/internal/observability"
)

// Server is the CAMARA bridge HTTP surface.
type Server struct {
	cfg            Config
	log            *slog.Logger
	provider       Provider
	deduper        EventDeduper
	evidence       ConfidenceEvidenceSink
	life           *SubscriptionLifecycle
	metrics        *observability.Metrics
	ConsentChecker func(ctx context.Context, ownerID string) (bool, error)
	ReadyCheck     func(ctx context.Context) error
}

func NewServer(
	cfg Config,
	log *slog.Logger,
	provider Provider,
	deduper EventDeduper,
	evidence ConfidenceEvidenceSink,
	life *SubscriptionLifecycle,
) *Server {
	if log == nil {
		log = observability.NewLogger("camara-bridge")
	}
	return &Server{
		cfg:      cfg,
		log:      log,
		provider: provider,
		deduper:  deduper,
		evidence: evidence,
		life:     life,
		metrics:  observability.NewMetrics("camara-bridge"),
	}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", s.handleHealthz)
	mux.HandleFunc("GET /readyz", s.handleReadyz)
	if s.metrics != nil {
		mux.Handle("GET /metrics", s.metrics.Handler())
	}

	// Carrier webhook — Geofencing Subscriptions 0.6.0 CloudEvents.
	mux.HandleFunc("POST /webhooks/camara", s.handleCamaraWebhook)

	// Admin-facing status & subscription lifecycle (simulated vs provider) — requires X-Geo-Admin-Token.
	mux.HandleFunc("GET /admin/status", s.withAdmin(s.handleAdminStatus))
	mux.HandleFunc("GET /admin/subscriptions/quota", s.withAdmin(s.handleQuota))
	mux.HandleFunc("POST /admin/subscriptions", s.withAdmin(s.handleCreateSubscription))
	mux.HandleFunc("DELETE /admin/subscriptions/{id}", s.withAdmin(s.handleDeleteSubscription))

	// Location Verification 3.1.0 / SIM Swap 2.2.0 — same admin token gate as /admin/*.
	mux.HandleFunc("POST /v1/verify-location", s.withAdmin(s.handleVerifyLocation))
	mux.HandleFunc("POST /v1/sim-swap/check", s.withAdmin(s.handleSimSwap))

	h := recoverMiddleware(mux)
	if s.metrics != nil {
		h = s.metrics.Middleware(h)
	}
	return h
}

func (s *Server) withAdmin(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.authorizeAdmin(w, r) {
			return
		}
		next(w, r)
	}
}

// authorizeAdmin requires X-Geo-Admin-Token matching GEO_ADMIN_TOKEN.
// When the env token is unset: production rejects; development allows loopback only.
func (s *Server) authorizeAdmin(w http.ResponseWriter, r *http.Request) bool {
	header := strings.TrimSpace(r.Header.Get("X-Geo-Admin-Token"))
	if s.cfg.AdminToken == "" {
		if !s.cfg.IsProduction() && isLoopbackRequest(r) {
			s.log.Warn("admin route allowed via loopback; set GEO_ADMIN_TOKEN for non-local access")
			return true
		}
		s.log.Error("GEO_ADMIN_TOKEN unset; rejecting admin request")
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{
			"error": "admin_token_unconfigured",
		})
		return false
	}
	if subtle.ConstantTimeCompare([]byte(header), []byte(s.cfg.AdminToken)) != 1 {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
		return false
	}
	return true
}

func isLoopbackRequest(r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func recoverMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "panic"})
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func (s *Server) handleHealthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status": "ok",
		"mode":   s.provider.Mode(),
	})
}

func (s *Server) handleReadyz(w http.ResponseWriter, r *http.Request) {
	if s.ReadyCheck != nil {
		if err := s.ReadyCheck(r.Context()); err != nil {
			s.log.Warn("readyz dependency check failed", "err", err)
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{
				"status": "not_ready",
				"error":  "dependency_unavailable",
			})
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status": "ready",
		"mode":   s.provider.Mode(),
	})
}

func (s *Server) handleAdminStatus(w http.ResponseWriter, _ *http.Request) {
	active, limit := s.life.QuotaStatus()
	writeJSON(w, http.StatusOK, map[string]any{
		"service":              "camara-bridge",
		"camaraMode":           s.cfg.Mode,
		"providerMode":         s.provider.Mode(),
		"evidenceLabel":        modeLabel(s.provider.Mode()),
		"simulatorURL":         s.cfg.SimulatorURL,
		"release":              "CAMARA r4.3",
		"geofencingAPI":        "0.6.0",
		"locationVerification": "3.1.0",
		"simSwap":              "2.2.0",
		"quota": map[string]int{
			"active": active,
			"limit":  limit,
		},
	})
}

func (s *Server) handleQuota(w http.ResponseWriter, _ *http.Request) {
	active, limit := s.life.QuotaStatus()
	writeJSON(w, http.StatusOK, map[string]any{
		"active": active,
		"limit":  limit,
		"mode":   s.provider.Mode(),
	})
}

func (s *Server) handleVerifyLocation(w http.ResponseWriter, r *http.Request) {
	var req struct {
		PhoneNumber string  `json:"phoneNumber"`
		Latitude    float64 `json:"latitude"`
		Longitude   float64 `json:"longitude"`
		RadiusM     float64 `json:"radius"`
		MaxAgeSec   *int    `json:"maxAge"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad json"})
		return
	}
	res, err := s.provider.VerifyLocation(r.Context(), VerifyLocationRequest{
		PhoneNumber: req.PhoneNumber,
		Latitude:    req.Latitude,
		Longitude:   req.Longitude,
		RadiusM:     req.RadiusM,
		MaxAgeSec:   req.MaxAgeSec,
	})
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleSimSwap(w http.ResponseWriter, r *http.Request) {
	var req struct {
		PhoneNumber string `json:"phoneNumber"`
		MaxAgeHours *int   `json:"maxAge"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad json"})
		return
	}
	res, err := s.provider.CheckSIMSwap(r.Context(), SIMSwapRequest{
		PhoneNumber: req.PhoneNumber,
		MaxAgeHours: req.MaxAgeHours,
	})
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleCreateSubscription(w http.ResponseWriter, r *http.Request) {
	var req struct {
		EventType   string   `json:"event_type"`
		CallbackURL string   `json:"callback_url"`
		PhoneNumber string   `json:"phone_number"`
		Latitude    *float64 `json:"latitude"`
		Longitude   *float64 `json:"longitude"`
		RadiusM     *float64 `json:"radius_m"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad json"})
		return
	}
	eventType := strings.TrimSpace(req.EventType)
	if eventType == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "event_type required"})
		return
	}
	if !strings.HasPrefix(eventType, "org.camaraproject.geofencing.") {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "only geofencing subscription event types are supported upstream"})
		return
	}
	phone := strings.TrimSpace(req.PhoneNumber)
	if phone == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "phone_number required for upstream subscription"})
		return
	}
	if req.Latitude == nil || req.Longitude == nil || req.RadiusM == nil ||
		*req.Latitude < -90 || *req.Latitude > 90 || *req.Longitude < -180 || *req.Longitude > 180 || *req.RadiusM <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "valid latitude, longitude, and positive radius_m required"})
		return
	}
	sink := strings.TrimSpace(req.CallbackURL)
	if sink == "" {
		sink = "http://camara-bridge:8082/webhooks/camara"
	}
	sub, err := s.provider.CreateGeofenceSubscription(r.Context(), CreateSubscriptionRequest{
		PhoneNumber: phone,
		Area: CircleArea{
			Latitude:  *req.Latitude,
			Longitude: *req.Longitude,
			RadiusM:   *req.RadiusM,
		},
		SinkURL: sink,
		Types:   []string{eventType},
	})
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	if s.life != nil {
		s.life.Track(sub)
	}
	mode := s.provider.Mode()
	writeJSON(w, http.StatusCreated, map[string]any{
		"id":          sub.ID,
		"external_id": sub.ID,
		"status":      "active",
		"mode":        mode,
		"simulated":   mode != ModeProvider,
	})
}

func (s *Server) handleDeleteSubscription(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "id required"})
		return
	}
	var err error
	if s.life != nil {
		err = s.life.Cancel(r.Context(), id)
	} else {
		err = s.provider.DeleteGeofenceSubscription(r.Context(), id)
	}
	if err != nil {
		if strings.Contains(err.Error(), "status 404") {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// NewProviderFromConfig selects Simulator vs Provider adapter.
func NewProviderFromConfig(cfg Config) Provider {
	switch cfg.Mode {
	case ModeProvider:
		return ProviderStub{}
	default:
		return NewSimulatorAdapter(cfg.SimulatorURL, cfg.SimClientID, cfg.SimClientSecret)
	}
}

func runSweepLoop(life *SubscriptionLifecycle, stop <-chan struct{}) {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case now := <-t.C:
			life.SweepExpired(now)
		}
	}
}
