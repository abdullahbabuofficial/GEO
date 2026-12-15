package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/abdullahbabuofficial/GEO/internal/auth"
	"github.com/abdullahbabuofficial/GEO/services/core-api/middleware"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

// LiveDeviceClearer deletes volatile Redis live:device:{id} state on revoke.
type LiveDeviceClearer func(ctx context.Context, deviceID string) error

// API holds shared dependencies for HTTP handlers.
type API struct {
	Auth      *auth.Service
	Store     auth.Store
	DB        *pgxpool.Pool
	Redis     *redis.Client
	Resources *ResourceStore
	// fenceVersions records the newest applied geofence cache version per
	// owner and id. Tombstones expire; live entries stay. Guarded by geofenceCacheMu.
	fenceVersions   map[string]geofenceCacheMark
	LiveTTL         time.Duration
	Ready           func() error
	ClearLiveDevice LiveDeviceClearer
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, auth.ErrDBUnavailable):
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{
			"error": map[string]any{"code": "service_unavailable", "message": "database_unavailable"},
		})
	case errors.Is(err, auth.ErrConflict):
		writeJSON(w, http.StatusConflict, map[string]any{
			"error": map[string]any{"code": "conflict", "message": "credential_already_registered"},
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

func decodeJSON(r *http.Request, dst any) error {
	defer r.Body.Close()
	dec := json.NewDecoder(r.Body)
	return dec.Decode(dst)
}

func requireSession(r *http.Request) (*auth.Session, error) {
	sess := middleware.SessionFrom(r.Context())
	if sess == nil {
		return nil, auth.ErrUnauthorized
	}
	return sess, nil
}
