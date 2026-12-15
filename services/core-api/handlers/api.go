package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/abdullahbabuofficial/GEO/internal/auth"
	"github.com/abdullahbabuofficial/GEO/internal/observability"
	"github.com/abdullahbabuofficial/GEO/services/core-api/middleware"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

const maxJSONBodyBytes = 1 << 20 // 1 MiB

// LiveDeviceClearer deletes volatile Redis live:device:{id} state on revoke.
type LiveDeviceClearer func(ctx context.Context, deviceID string) error

// API holds shared dependencies for HTTP handlers.
type API struct {
	Auth               *auth.Service
	Store              auth.Store
	DB                 *pgxpool.Pool
	Redis              *redis.Client
	Resources          *ResourceStore
	Metrics            *observability.Metrics
	RecoveryLimiter    *middleware.RecoveryLimiter
	LiveTTL            time.Duration
	Ready              func() error
	ClearLiveDevice    LiveDeviceClearer
	HealthProbes       HealthProbeConfig
	HealthProber       *HealthProber
	HealthCacheTTL     time.Duration
	HealthProbeTimeout time.Duration

	initMu sync.Mutex

	fenceMu       sync.Mutex
	fenceSeq      atomic.Int64
	fenceVersions map[string]geofenceCacheMark
}

func (a *API) healthProber() *HealthProber {
	a.initMu.Lock()
	defer a.initMu.Unlock()
	if a.HealthProber != nil {
		return a.HealthProber
	}
	cfg := a.HealthProbes
	if cfg.IngestGatewayURL == "" {
		cfg.IngestGatewayURL = strings.TrimSpace(os.Getenv("INGEST_GATEWAY_HEALTH_URL"))
	}
	if cfg.CamaraBridgeURL == "" {
		cfg.CamaraBridgeURL = strings.TrimSpace(os.Getenv("CAMARA_BRIDGE_HEALTH_URL"))
	}
	if cfg.CamaraUpstreamURL == "" {
		cfg.CamaraUpstreamURL = strings.TrimSpace(os.Getenv("CAMARA_UPSTREAM_HEALTH_URL"))
	}
	if cfg.CamaraMode == "" {
		cfg.CamaraMode = strings.TrimSpace(os.Getenv("CAMARA_MODE"))
	}
	if a.HealthCacheTTL > 0 {
		cfg.CacheTTL = a.HealthCacheTTL
	}
	if a.HealthProbeTimeout > 0 {
		cfg.PerProbeTimeout = a.HealthProbeTimeout
		if cfg.OverallTimeout <= 0 {
			overall := a.HealthProbeTimeout + 150*time.Millisecond
			if overall > DefaultHealthOverallTimeout {
				overall = DefaultHealthOverallTimeout
			}
			cfg.OverallTimeout = overall
		}
	}
	a.HealthProber = NewHealthProber(cfg)
	return a.HealthProber
}

func (a *API) recoveryLimiter() *middleware.RecoveryLimiter {
	a.initMu.Lock()
	defer a.initMu.Unlock()
	if a.RecoveryLimiter == nil {
		a.RecoveryLimiter = middleware.DefaultRecoveryLimiter()
	}
	return a.RecoveryLimiter
}

func (a *API) appendAudit(ctx context.Context, ownerID, actor, action, resourceType, resourceID string, meta map[string]any) {
	if a.Store == nil || ownerID == "" {
		return
	}
	if actor == "" {
		actor = "owner"
	}
	_, _ = a.Store.AppendAuditEvent(ctx, auth.AuditEvent{
		OwnerID:      ownerID,
		Actor:        actor,
		Action:       action,
		ResourceType: resourceType,
		ResourceID:   resourceID,
		Metadata:     meta,
		CreatedAt:    time.Now().UTC(),
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func isMaxBytesError(err error) bool {
	var maxErr *http.MaxBytesError
	return errors.As(err, &maxErr)
}

func writeBodyError(w http.ResponseWriter, err error, validationMessage string) {
	if isMaxBytesError(err) {
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]any{
			"error": map[string]any{"code": "payload_too_large", "message": "request body exceeds 1 MiB limit"},
		})
		return
	}
	if validationMessage == "" {
		validationMessage = "invalid_json"
	}
	writeJSON(w, http.StatusBadRequest, map[string]any{
		"error": map[string]any{"code": "validation_error", "message": validationMessage},
	})
}

func writeError(w http.ResponseWriter, err error) {
	err = auth.AsUnavailable(err)
	switch {
	case isMaxBytesError(err):
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]any{
			"error": map[string]any{"code": "payload_too_large", "message": "request body exceeds 1 MiB limit"},
		})
	case errors.Is(err, auth.ErrConflict):
		writeJSON(w, http.StatusConflict, map[string]any{
			"error": map[string]any{"code": "conflict", "message": "duplicate_credential"},
		})
	case errors.Is(err, auth.ErrTooManyCeremonies):
		w.Header().Set("Retry-After", "60")
		writeJSON(w, http.StatusTooManyRequests, map[string]any{
			"error": map[string]any{"code": "rate_limited", "message": "too_many_ceremonies"},
		})
	case errors.Is(err, auth.ErrDBUnavailable):
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{
			"error": map[string]any{"code": "service_unavailable", "message": "database_unavailable"},
		})
	case errors.Is(err, auth.ErrAlreadySetup):
		writeJSON(w, http.StatusConflict, map[string]any{
			"error": map[string]any{"code": "conflict", "message": "setup_already_completed"},
		})
	case errors.Is(err, auth.ErrInvalidBootstrap):
		writeJSON(w, http.StatusUnauthorized, map[string]any{
			"error": map[string]any{"code": "unauthorized", "message": "invalid_bootstrap_token"},
		})
	case errors.Is(err, auth.ErrUnauthorized), errors.Is(err, auth.ErrInvalidSession):
		writeJSON(w, http.StatusUnauthorized, map[string]any{
			"error": map[string]any{"code": "unauthorized", "message": "unauthorized"},
		})
	case errors.Is(err, auth.ErrSessionExpired):
		writeJSON(w, http.StatusUnauthorized, map[string]any{
			"error": map[string]any{"code": "unauthorized", "message": "expired_session"},
		})
	case errors.Is(err, auth.ErrStepUpRequired):
		writeJSON(w, http.StatusForbidden, map[string]any{
			"error": map[string]any{"code": "step_up_required", "message": "Fresh FIDO2 step-up required"},
		})
	case errors.Is(err, auth.ErrNotFound):
		writeJSON(w, http.StatusNotFound, map[string]any{
			"error": map[string]any{"code": "not_found", "message": "not found"},
		})
	case errors.Is(err, auth.ErrInvalidEnrollment), errors.Is(err, auth.ErrCeremonyExpired):
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"error": map[string]any{"code": "validation_error", "message": err.Error()},
		})
	case errors.Is(err, auth.ErrInvalidRecovery):
		writeJSON(w, http.StatusUnauthorized, map[string]any{
			"error": map[string]any{"code": "unauthorized", "message": "invalid_recovery_code"},
		})
	case errors.Is(err, auth.ErrSetupIncomplete):
		writeJSON(w, http.StatusConflict, map[string]any{
			"error": map[string]any{"code": "conflict", "message": "setup_required"},
		})
	default:
		writeJSON(w, http.StatusInternalServerError, map[string]any{
			"error": map[string]any{"code": "internal_error", "message": "internal_error"},
		})
	}
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBodyBytes)
	defer r.Body.Close()
	dec := json.NewDecoder(r.Body)
	return dec.Decode(dst)
}

// decodeOptionalJSON decodes a JSON body when present, returning nil for empty bodies
// while still enforcing the 1 MiB MaxBytesReader limit.
func decodeOptionalJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	err := decodeJSON(w, r, dst)
	if errors.Is(err, io.EOF) {
		return nil
	}
	return err
}

func requireSession(r *http.Request) (*auth.Session, error) {
	if middleware.SessionUnavailable(r.Context()) {
		return nil, auth.ErrDBUnavailable
	}
	sess := middleware.SessionFrom(r.Context())
	if sess == nil {
		return nil, auth.ErrUnauthorized
	}
	return sess, nil
}
