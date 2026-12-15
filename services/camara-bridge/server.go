package main

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"time"
)

// Server is the CAMARA bridge HTTP surface.
type Server struct {
	cfg      Config
	log      *slog.Logger
	provider Provider
	deduper  EventDeduper
	evidence ConfidenceEvidenceSink
	life     *SubscriptionLifecycle
}

func NewServer(
	cfg Config,
	log *slog.Logger,
	provider Provider,
	deduper EventDeduper,
	evidence ConfidenceEvidenceSink,
	life *SubscriptionLifecycle,
) *Server {
	return &Server{
		cfg: cfg, log: log, provider: provider,
		deduper: deduper, evidence: evidence, life: life,
	}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /healthz", s.handleHealthz)

	// Carrier webhook — Geofencing Subscriptions 0.6.0 CloudEvents.
	mux.HandleFunc("POST /webhooks/camara", s.handleCamaraWebhook)

	// Admin-facing status (simulated vs provider).
	mux.HandleFunc("GET /admin/status", s.handleAdminStatus)
	mux.HandleFunc("GET /admin/subscriptions/quota", s.handleQuota)

	// Convenience proxy for Location Verification 3.1.0 / SIM Swap 2.2.0 (dev).
	mux.HandleFunc("POST /v1/verify-location", s.handleVerifyLocation)
	mux.HandleFunc("POST /v1/sim-swap/check", s.handleSimSwap)

	return recoverMiddleware(mux)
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
