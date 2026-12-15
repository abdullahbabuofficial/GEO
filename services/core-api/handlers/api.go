package handlers

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/abdullahbabuofficial/GEO/internal/auth"
	"github.com/abdullahbabuofficial/GEO/services/core-api/middleware"
	"github.com/jackc/pgx/v5/pgxpool"
)

// API holds shared dependencies for HTTP handlers.
type API struct {
	Auth   *auth.Service
	Store  auth.Store
	DB     *pgxpool.Pool
	Ready  func() error
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, auth.ErrAlreadySetup):
		writeJSON(w, http.StatusConflict, map[string]string{"error": "setup_already_completed"})
	case errors.Is(err, auth.ErrInvalidBootstrap):
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid_bootstrap_token"})
	case errors.Is(err, auth.ErrUnauthorized), errors.Is(err, auth.ErrInvalidSession):
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
	case errors.Is(err, auth.ErrSessionExpired):
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "expired_session"})
	case errors.Is(err, auth.ErrStepUpRequired):
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "step_up_required"})
	case errors.Is(err, auth.ErrNotFound):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not_found"})
	case errors.Is(err, auth.ErrInvalidEnrollment), errors.Is(err, auth.ErrCeremonyExpired):
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
	case errors.Is(err, auth.ErrInvalidRecovery):
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid_recovery_code"})
	case errors.Is(err, auth.ErrSetupIncomplete):
		writeJSON(w, http.StatusConflict, map[string]string{"error": "setup_required"})
	default:
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal_error"})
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
