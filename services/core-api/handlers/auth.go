package handlers

import (
	"net/http"
	"time"

	"github.com/abdullahbabuofficial/GEO/internal/auth"
	"github.com/abdullahbabuofficial/GEO/services/core-api/middleware"
)

// Me returns OpenAPI AuthMeResponse when authenticated, else setup status.
func (a *API) Me(w http.ResponseWriter, r *http.Request) {
	status, err := a.Auth.Status(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	if sess := middleware.SessionFrom(r.Context()); sess != nil {
		owner, err := a.Store.GetOwnerByID(r.Context(), sess.OwnerID)
		if err == nil {
			theme := owner.ThemePreference
			if theme == "" {
				theme = "system"
			}
			out := map[string]any{
				"owner_id":         owner.ID,
				"display_name":     owner.DisplayName,
				"setup_completed":  status.SetupCompleted,
				"step_up_active":   auth.HasStepUp(sess),
				"theme_preference": theme,
				"settings":         owner.Settings,
				"session_id":       sess.ID,
				"authenticated":    true,
			}
			if sess.StepUpExpiresAt != nil && auth.HasStepUp(sess) {
				out["step_up_expires_at"] = sess.StepUpExpiresAt.UTC().Format(time.RFC3339)
			}
			writeJSON(w, http.StatusOK, out)
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"setup_required":  status.SetupRequired,
		"setup_disabled":  status.SetupCompleted,
		"setup_completed": status.SetupCompleted,
		"authenticated":   false,
	})
}

// UpdateProfile patches owner display name, theme, and settings.
func (a *API) UpdateProfile(w http.ResponseWriter, r *http.Request) {
	sess, err := requireSession(r)
	if err != nil {
		writeError(w, err)
		return
	}
	owner, err := a.Store.GetOwnerByID(r.Context(), sess.OwnerID)
	if err != nil {
		writeError(w, err)
		return
	}
	var body struct {
		DisplayName     *string        `json:"display_name"`
		ThemePreference *string        `json:"theme_preference"`
		Settings        map[string]any `json:"settings"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"error": map[string]any{"code": "validation_error", "message": "invalid json"},
		})
		return
	}
	if body.DisplayName != nil {
		name := *body.DisplayName
		if len(name) < 2 {
			writeJSON(w, http.StatusBadRequest, map[string]any{
				"error": map[string]any{"code": "validation_error", "message": "display_name too short"},
			})
			return
		}
		owner.DisplayName = name
	}
	if body.ThemePreference != nil {
		theme := *body.ThemePreference
		switch theme {
		case "dark", "light", "system":
			owner.ThemePreference = theme
		default:
			writeJSON(w, http.StatusBadRequest, map[string]any{
				"error": map[string]any{"code": "validation_error", "message": "invalid theme_preference"},
			})
			return
		}
	}
	if body.Settings != nil {
		merged := make(map[string]any, len(owner.Settings)+len(body.Settings))
		for k, v := range owner.Settings {
			merged[k] = v
		}
		for k, v := range body.Settings {
			merged[k] = v
		}
		owner.Settings = merged
	}
	owner.UpdatedAt = time.Now().UTC()
	if err := a.Store.UpdateOwner(r.Context(), *owner); err != nil {
		writeError(w, err)
		return
	}
	a.Me(w, r)
}

// ListCredentials returns non-revoked WebAuthn credentials for the owner.
func (a *API) ListCredentials(w http.ResponseWriter, r *http.Request) {
	sess, err := requireSession(r)
	if err != nil {
		writeError(w, err)
		return
	}
	creds, err := a.Store.ListCredentials(r.Context(), sess.OwnerID)
	if err != nil {
		writeError(w, err)
		return
	}
	out := make([]map[string]any, 0, len(creds))
	for _, c := range creds {
		item := map[string]any{
			"id":            c.ID,
			"friendly_name": c.FriendlyName,
			"created_at":    c.CreatedAt.UTC().Format(time.RFC3339),
		}
		if c.LastUsedAt != nil {
			item["last_used_at"] = c.LastUsedAt.UTC().Format(time.RFC3339)
		}
		out = append(out, item)
	}
	writeJSON(w, http.StatusOK, map[string]any{"credentials": out})
}

// SetupOptions starts the one-time WebAuthn registration ceremony.
func (a *API) SetupOptions(w http.ResponseWriter, r *http.Request) {
	var body struct {
		DisplayName string `json:"display_name"`
	}
	_ = decodeJSON(r, &body)
	opts, err := a.Auth.BeginBootstrap(auth.WithClientIP(r.Context(), middleware.ClientIP(r)), body.DisplayName)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, opts)
}

// Setup handles POST /api/v1/auth/setup.
func (a *API) Setup(w http.ResponseWriter, r *http.Request) {
	var req auth.SetupRequest
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_json"})
		return
	}
	// Also accept token from header for bootstrap tooling.
	if req.BootstrapToken == "" {
		req.BootstrapToken = r.Header.Get("X-GEO-Bootstrap-Token")
	}
	res, err := a.Auth.Bootstrap(r.Context(), req)
	if err != nil {
		writeError(w, err)
		return
	}
	middleware.SetSessionCookie(w, a.Auth.CookieName, res.SessionToken, res.ExpiresAt)
	writeJSON(w, http.StatusCreated, map[string]any{
		"ownerId":       res.OwnerID,
		"sessionId":     res.SessionID,
		"expiresAt":     res.ExpiresAt,
		"recoveryCodes": res.RecoveryCodes,
	})
}

// RegisterBegin handles WebAuthn registration begin.
func (a *API) RegisterBegin(w http.ResponseWriter, r *http.Request) {
	sess, err := requireSession(r)
	if err != nil {
		writeError(w, err)
		return
	}
	opts, err := a.Auth.BeginRegistration(auth.WithClientIP(r.Context(), middleware.ClientIP(r)), sess.OwnerID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, opts)
}

// RegisterFinish handles WebAuthn registration finish.
func (a *API) RegisterFinish(w http.ResponseWriter, r *http.Request) {
	sess, err := requireSession(r)
	if err != nil {
		writeError(w, err)
		return
	}
	var req auth.FinishRegistrationRequest
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_json"})
		return
	}
	cred, err := a.Auth.FinishRegistration(r.Context(), sess.OwnerID, req)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"id":           cred.ID,
		"friendlyName": cred.FriendlyName,
	})
}

type loginOptionsReq struct {
	StepUp bool `json:"step_up"`
}

// LoginOptions starts WebAuthn login (ARCHITECTURE path).
func (a *API) LoginOptions(w http.ResponseWriter, r *http.Request) {
	var req loginOptionsReq
	_ = decodeJSON(r, &req)
	ctx := auth.WithClientIP(r.Context(), middleware.ClientIP(r))
	if req.StepUp && middleware.SessionFrom(r.Context()) != nil {
		ctx = auth.WithSessionBound(ctx)
	}
	opts, err := a.Auth.BeginLogin(ctx, req.StepUp)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, opts)
}

// LoginVerify finishes WebAuthn login.
func (a *API) LoginVerify(w http.ResponseWriter, r *http.Request) {
	var req auth.FinishLoginRequest
	if err := decodeJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_json"})
		return
	}
	if cookie := middleware.SessionFrom(r.Context()); cookie != nil {
		if req.SessionID != "" && req.SessionID != cookie.ID {
			writeError(w, auth.ErrUnauthorized)
			return
		}
		req.SessionID = cookie.ID
		req.SessionFromCookie = true
	} else {
		// A body session id is not a session cookie and cannot satisfy step-up.
		req.SessionID = ""
		req.SessionFromCookie = false
	}
	res, err := a.Auth.FinishLogin(r.Context(), req)
	if err != nil {
		writeError(w, err)
		return
	}
	if res.SessionToken != "" {
		middleware.SetSessionCookie(w, a.Auth.CookieName, res.SessionToken, res.ExpiresAt)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"sessionId": res.SessionID,
		"expiresAt": res.ExpiresAt,
		"stepUp":    res.StepUp,
	})
}

// WebAuthnLoginBegin aliases begin login under /webauthn/login/begin.
func (a *API) WebAuthnLoginBegin(w http.ResponseWriter, r *http.Request) {
	a.LoginOptions(w, r)
}

// WebAuthnLoginFinish aliases finish login.
func (a *API) WebAuthnLoginFinish(w http.ResponseWriter, r *http.Request) {
	a.LoginVerify(w, r)
}

// WebAuthnRegisterBegin aliases register begin.
func (a *API) WebAuthnRegisterBegin(w http.ResponseWriter, r *http.Request) {
	a.RegisterBegin(w, r)
}

// WebAuthnRegisterFinish aliases register finish.
func (a *API) WebAuthnRegisterFinish(w http.ResponseWriter, r *http.Request) {
	a.RegisterFinish(w, r)
}

type recoveryReq struct {
	Code string `json:"code"`
}

// Recovery consumes a hashed recovery code.
func (a *API) Recovery(w http.ResponseWriter, r *http.Request) {
	var req recoveryReq
	if err := decodeJSON(r, &req); err != nil || req.Code == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_json"})
		return
	}
	res, err := a.Auth.ConsumeRecovery(r.Context(), req.Code)
	if err != nil {
		writeError(w, err)
		return
	}
	middleware.SetSessionCookie(w, a.Auth.CookieName, res.SessionToken, res.ExpiresAt)
	writeJSON(w, http.StatusOK, map[string]any{
		"sessionId": res.SessionID,
		"expiresAt": res.ExpiresAt,
		"rebind":    true,
	})
}

// Logout revokes the current session and clears the cookie.
func (a *API) Logout(w http.ResponseWriter, r *http.Request) {
	if sess := middleware.SessionFrom(r.Context()); sess != nil {
		_ = a.Store.RevokeSession(r.Context(), sess.ID)
	}
	middleware.ClearSessionCookie(w, a.Auth.CookieName)
	writeJSON(w, http.StatusOK, map[string]string{"status": "logged_out"})
}
