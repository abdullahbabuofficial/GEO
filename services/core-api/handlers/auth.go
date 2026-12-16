package handlers

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/abdullahbabuofficial/GEO/internal/auth"
	"github.com/abdullahbabuofficial/GEO/services/core-api/middleware"
)

// requestOrigin prefers the browser Origin header. When it is absent, the
// origin is rebuilt from X-Forwarded-Proto / X-Forwarded-Host / X-Forwarded-Port,
// which nginx sets from $host and a non-default listen port.
func requestOrigin(r *http.Request) string {
	if r == nil {
		return ""
	}
	if origin := strings.TrimSpace(r.Header.Get("Origin")); origin != "" {
		return origin
	}
	// No forwarded headers: keep the historical "no request origin" path so
	// callers without a browser Origin still use the configured GEO_RP_ID.
	host := strings.TrimSpace(r.Header.Get("X-Forwarded-Host"))
	proto := strings.TrimSpace(r.Header.Get("X-Forwarded-Proto"))
	if host == "" && proto == "" {
		return ""
	}
	if host == "" {
		host = r.Host
	}
	origin, ok := auth.ForwardedOrigin(proto, host, r.Header.Get("X-Forwarded-Port"))
	if !ok {
		return ""
	}
	return origin
}

// Me returns OpenAPI AuthMeResponse when authenticated, else setup status.
func (a *API) Me(w http.ResponseWriter, r *http.Request) {
	if middleware.SessionUnavailable(r.Context()) {
		writeError(w, auth.ErrDBUnavailable)
		return
	}
	status, err := a.Auth.Status(r.Context())
	if err != nil {
		writeError(w, auth.AsUnavailable(err))
		return
	}
	if sess := middleware.SessionFrom(r.Context()); sess != nil {
		owner, err := a.Store.GetOwnerByID(r.Context(), sess.OwnerID)
		if err != nil {
			if !errors.Is(err, auth.ErrNotFound) {
				writeError(w, auth.AsUnavailable(err))
				return
			}
		} else {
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
	if err := decodeJSON(w, r, &body); err != nil {
		writeBodyError(w, err, "invalid json")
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

type setupOptionsBody struct {
	BootstrapToken    string `json:"bootstrap_token"`
	BootstrapTokenAlt string `json:"bootstrapToken"`
	DisplayName       string `json:"display_name"`
	DisplayNameAlt    string `json:"displayName"`
}

// SetupOptions handles POST /api/v1/auth/setup/options to start a WebAuthn bootstrap ceremony.
func (a *API) SetupOptions(w http.ResponseWriter, r *http.Request) {
	var body setupOptionsBody
	if err := decodeOptionalJSON(w, r, &body); err != nil {
		writeBodyError(w, err, "invalid_json")
		return
	}
	token := body.BootstrapToken
	if token == "" {
		token = body.BootstrapTokenAlt
	}
	if token == "" {
		token = r.Header.Get("X-GEO-Bootstrap-Token")
	}
	displayName := body.DisplayName
	if displayName == "" {
		displayName = body.DisplayNameAlt
	}
	ctx := auth.WithRequestOrigin(
		auth.WithClientIP(r.Context(), middleware.ClientIP(r)),
		requestOrigin(r),
	)
	opts, err := a.Auth.BeginBootstrap(ctx, token, displayName)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, opts)
}

type setupFinishBody struct {
	BootstrapToken    string          `json:"bootstrap_token"`
	BootstrapTokenAlt string          `json:"bootstrapToken"`
	CeremonyID        string          `json:"ceremony_id"`
	CeremonyIDAlt     string          `json:"ceremonyId"`
	DisplayName       string          `json:"display_name"`
	DisplayNameAlt    string          `json:"displayName"`
	Attestation       json.RawMessage `json:"attestation"`
	FriendlyName      string          `json:"friendly_name"`
	FriendlyNameAlt   string          `json:"friendlyName"`
}

// Setup handles POST /api/v1/auth/setup.
func (a *API) Setup(w http.ResponseWriter, r *http.Request) {
	var body setupFinishBody
	if err := decodeJSON(w, r, &body); err != nil {
		writeBodyError(w, err, "invalid_json")
		return
	}
	req := auth.SetupRequest{
		BootstrapToken: firstNonEmpty(body.BootstrapToken, body.BootstrapTokenAlt, r.Header.Get("X-GEO-Bootstrap-Token")),
		CeremonyID:     firstNonEmpty(body.CeremonyID, body.CeremonyIDAlt),
		DisplayName:    firstNonEmpty(body.DisplayName, body.DisplayNameAlt),
		Attestation:    body.Attestation,
		FriendlyName:   firstNonEmpty(body.FriendlyName, body.FriendlyNameAlt),
	}
	ctx := auth.WithRequestOrigin(
		auth.WithClientIP(r.Context(), middleware.ClientIP(r)),
		requestOrigin(r),
	)
	res, err := a.Auth.Bootstrap(ctx, req)
	if err != nil {
		writeError(w, err)
		return
	}
	a.appendAudit(r.Context(), res.OwnerID, "owner", "owner.bootstrap", "owner", res.OwnerID, map[string]any{
		"session_id": res.SessionID,
	})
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
	ctx := auth.WithClientIP(r.Context(), middleware.ClientIP(r))
	ctx = auth.WithSessionBound(ctx)
	ctx = auth.WithRequestOrigin(ctx, requestOrigin(r))
	opts, err := a.Auth.BeginRegistration(ctx, sess.OwnerID)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, opts)
}

type registerFinishBody struct {
	CeremonyID      string          `json:"ceremonyId"`
	CeremonyIDAlt   string          `json:"ceremony_id"`
	Attestation     json.RawMessage `json:"attestation"`
	FriendlyName    string          `json:"friendlyName"`
	FriendlyNameAlt string          `json:"friendly_name"`
}

// RegisterFinish handles WebAuthn registration finish.
func (a *API) RegisterFinish(w http.ResponseWriter, r *http.Request) {
	sess, err := requireSession(r)
	if err != nil {
		writeError(w, err)
		return
	}
	var body registerFinishBody
	if err := decodeJSON(w, r, &body); err != nil {
		writeBodyError(w, err, "invalid_json")
		return
	}
	req := auth.FinishRegistrationRequest{
		CeremonyID:   firstNonEmpty(body.CeremonyID, body.CeremonyIDAlt),
		Attestation:  body.Attestation,
		FriendlyName: firstNonEmpty(body.FriendlyName, body.FriendlyNameAlt),
	}
	ctx := auth.WithRequestOrigin(
		auth.WithClientIP(r.Context(), middleware.ClientIP(r)),
		requestOrigin(r),
	)
	cred, err := a.Auth.FinishRegistration(ctx, sess.OwnerID, req)
	if err != nil {
		writeError(w, err)
		return
	}
	a.appendAudit(r.Context(), sess.OwnerID, "owner", "auth.credential_added", "credential", cred.ID, map[string]any{
		"friendly_name": cred.FriendlyName,
	})
	writeJSON(w, http.StatusCreated, map[string]any{
		"id":           cred.ID,
		"friendlyName": cred.FriendlyName,
	})
}

type loginOptionsReq struct {
	StepUp    bool `json:"step_up"`
	StepUpAlt bool `json:"stepUp"`
}

// LoginOptions starts WebAuthn login (ARCHITECTURE path).
func (a *API) LoginOptions(w http.ResponseWriter, r *http.Request) {
	var req loginOptionsReq
	if err := decodeOptionalJSON(w, r, &req); err != nil {
		writeBodyError(w, err, "invalid_json")
		return
	}
	stepUp := req.StepUp || req.StepUpAlt
	ctx := auth.WithRequestOrigin(
		auth.WithClientIP(r.Context(), middleware.ClientIP(r)),
		requestOrigin(r),
	)
	if stepUp {
		if _, err := requireSession(r); err != nil {
			writeError(w, err)
			return
		}
		ctx = auth.WithSessionBound(ctx)
	}
	opts, err := a.Auth.BeginLogin(ctx, stepUp)
	if err != nil {
		writeError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, opts)
}

type loginVerifyBody struct {
	CeremonyID      string          `json:"ceremonyId"`
	CeremonyIDAlt   string          `json:"ceremony_id"`
	Assertion       json.RawMessage `json:"assertion"`
	CredentialID    string          `json:"credentialId"`
	CredentialIDAlt string          `json:"credential_id"`
	SessionID       string          `json:"sessionId"`
	SessionIDAlt    string          `json:"session_id"`
	StepUp          bool            `json:"step_up"`
	StepUpAlt       bool            `json:"stepUp"`
}

// LoginVerify finishes WebAuthn login or admin step-up.
func (a *API) LoginVerify(w http.ResponseWriter, r *http.Request) {
	var body loginVerifyBody
	if err := decodeJSON(w, r, &body); err != nil {
		writeBodyError(w, err, "invalid_json")
		return
	}
	wantStepUp := body.StepUp || body.StepUpAlt
	req := auth.FinishLoginRequest{
		CeremonyID:   firstNonEmpty(body.CeremonyID, body.CeremonyIDAlt),
		Assertion:    body.Assertion,
		CredentialID: firstNonEmpty(body.CredentialID, body.CredentialIDAlt),
		SessionID:    firstNonEmpty(body.SessionID, body.SessionIDAlt),
	}

	// Bind step-up strictly to the active cookie session.
	cookieSess := middleware.SessionFrom(r.Context())
	if cookieSess != nil {
		if req.SessionID != "" && req.SessionID != cookieSess.ID {
			writeError(w, auth.ErrUnauthorized)
			return
		}
		req.SessionID = cookieSess.ID
	} else {
		if wantStepUp {
			if middleware.SessionUnavailable(r.Context()) {
				writeError(w, auth.ErrDBUnavailable)
				return
			}
			writeError(w, auth.ErrUnauthorized)
			return
		}
		// Prevent elevating an arbitrary session ID without holding its cookie.
		req.SessionID = ""
	}

	// Missing assertion with no ceremony must fail closed with 401.
	if req.CeremonyID == "" && len(bytes.TrimSpace(req.Assertion)) == 0 {
		writeError(w, auth.ErrUnauthorized)
		return
	}

	ctx := auth.WithRequestOrigin(
		auth.WithClientIP(r.Context(), middleware.ClientIP(r)),
		requestOrigin(r),
	)
	res, err := a.Auth.FinishLogin(ctx, req)
	if err != nil {
		writeError(w, err)
		return
	}
	if wantStepUp && !res.StepUp {
		writeError(w, auth.ErrUnauthorized)
		return
	}
	if res.SessionToken != "" {
		middleware.SetSessionCookie(w, a.Auth.CookieName, res.SessionToken, res.ExpiresAt)
	}

	ownerID := ""
	var updatedSess *auth.Session
	if a.Store != nil {
		if s, err := a.Store.GetSessionByID(r.Context(), res.SessionID); err == nil {
			updatedSess = s
			ownerID = s.OwnerID
		}
	}
	if cookieSess != nil && ownerID == "" {
		ownerID = cookieSess.OwnerID
	} else if ownerID == "" && a.Store != nil {
		if o, err := a.Store.GetOwner(r.Context()); err == nil {
			ownerID = o.ID
		}
	}
	action := "auth.login"
	if res.StepUp {
		action = "auth.step_up"
	}
	a.appendAudit(r.Context(), ownerID, "owner", action, "session", res.SessionID, map[string]any{
		"step_up": res.StepUp,
	})

	resp := map[string]any{
		"sessionId": res.SessionID,
		"expiresAt": res.ExpiresAt,
		"stepUp":    res.StepUp,
	}
	if res.StepUp && updatedSess != nil && updatedSess.StepUpExpiresAt != nil {
		resp["step_up_expires_at"] = updatedSess.StepUpExpiresAt.UTC().Format(time.RFC3339)
	}
	writeJSON(w, http.StatusOK, resp)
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

// Recovery consumes a hashed recovery code with sliding-window brute-force throttling.
func (a *API) Recovery(w http.ResponseWriter, r *http.Request) {
	limiter := a.recoveryLimiter()
	keys := []string{"ip:" + middleware.ClientIP(r)}
	if sess := middleware.SessionFrom(r.Context()); sess != nil {
		keys = append(keys, "sess:"+sess.ID)
	}
	for _, k := range keys {
		if ok, retryAfter := limiter.Check(k); !ok {
			secs := int(retryAfter.Seconds())
			if secs < 1 {
				secs = 1
			}
			w.Header().Set("Retry-After", strconv.Itoa(secs))
			writeJSON(w, http.StatusTooManyRequests, map[string]any{
				"error": map[string]any{
					"code":    "rate_limited",
					"message": "too_many_recovery_attempts",
				},
			})
			return
		}
	}

	var req recoveryReq
	if err := decodeJSON(w, r, &req); err != nil {
		writeBodyError(w, err, "invalid_json")
		return
	}
	if req.Code == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"error": map[string]any{"code": "validation_error", "message": "code required"},
		})
		return
	}

	res, err := a.Auth.ConsumeRecovery(r.Context(), req.Code)
	if err != nil {
		if errors.Is(err, auth.ErrInvalidRecovery) {
			for _, k := range keys {
				limiter.RecordFailure(k)
			}
		}
		writeError(w, err)
		return
	}

	for _, k := range keys {
		limiter.Reset(k)
	}
	ownerID := ""
	if a.Store != nil {
		if s, err := a.Store.GetSessionByID(r.Context(), res.SessionID); err == nil {
			ownerID = s.OwnerID
		} else if o, err := a.Store.GetOwner(r.Context()); err == nil {
			ownerID = o.ID
		}
	}
	a.appendAudit(r.Context(), ownerID, "owner", "auth.recovery", "session", res.SessionID, nil)

	middleware.SetSessionCookie(w, a.Auth.CookieName, res.SessionToken, res.ExpiresAt)
	writeJSON(w, http.StatusOK, map[string]any{
		"sessionId": res.SessionID,
		"expiresAt": res.ExpiresAt,
		"rebind":    true,
	})
}

// Logout revokes the current session and clears the cookie.
// A database outage leaves the cookie in place and returns 503 so the
// client can retry. Clearing it first would drop the only copy of the token
// while the server session stayed valid.
func (a *API) Logout(w http.ResponseWriter, r *http.Request) {
	if middleware.SessionUnavailable(r.Context()) {
		writeError(w, auth.ErrDBUnavailable)
		return
	}
	if sess := middleware.SessionFrom(r.Context()); sess != nil {
		if err := a.Store.RevokeSession(r.Context(), sess.ID); err != nil {
			writeError(w, auth.AsUnavailable(err))
			return
		}
		a.appendAudit(r.Context(), sess.OwnerID, "owner", "auth.logout", "session", sess.ID, nil)
	}
	middleware.ClearSessionCookie(w, a.Auth.CookieName)
	writeJSON(w, http.StatusOK, map[string]string{"status": "logged_out"})
}

// ClearStepUp clears admin step-up elevation on the current session while keeping the owner session active.
func (a *API) ClearStepUp(w http.ResponseWriter, r *http.Request) {
	sess, err := requireSession(r)
	if err != nil {
		writeError(w, err)
		return
	}
	if err := a.Store.ClearStepUp(r.Context(), sess.ID); err != nil {
		writeError(w, err)
		return
	}
	a.appendAudit(r.Context(), sess.OwnerID, "owner", "auth.step_up_cleared", "session", sess.ID, nil)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":             true,
		"step_up_active": false,
	})
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}
