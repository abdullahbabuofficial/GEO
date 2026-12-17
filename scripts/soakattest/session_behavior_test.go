package main

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/abdullahbabuofficial/GEO/internal/auth"
	"github.com/abdullahbabuofficial/GEO/services/core-api/handlers"
)

type exitCode int

// TestSessionWritesPasskeyBeforeConsent fails consent after a real bootstrap.
// The source-order test only checks string positions, so a no-op save() or a
// save that moved below the consent call would still pass it.
func TestSessionWritesPasskeyBeforeConsent(t *testing.T) {
	prev := exitFunc
	exitFunc = func(code int) { panic(exitCode(code)) }
	t.Cleanup(func() { exitFunc = prev })

	const bootstrapToken = "soak-bootstrap-token-123456"
	t.Setenv("GEO_ENV", "development")
	t.Setenv("GEO_COOKIE_SECURE", "false")
	t.Setenv("GEO_OWNER_BOOTSTRAP_TOKEN", bootstrapToken)

	store := auth.NewMemoryStore()
	svc := &auth.Service{
		Store:          store,
		BootstrapToken: bootstrapToken,
		RPID:           "localhost",
		RPOrigins:      []string{"http://localhost:8080"},
		SessionTTL:     auth.DefaultSessionTTL(),
		StepUpTTL:      auth.DefaultStepUpTTL(),
		CeremonyTTL:    auth.DefaultCeremonyTTL(),
		CookieName:     "geo_session",
	}
	api := &handlers.API{Auth: svc, Store: store}
	inner := handlers.NewRouter(api, svc)

	var consent, enroll int
	var savedBeforeConsent bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPut && r.URL.Path == "/api/v1/consents":
			consent++
			st := loadOptional()
			savedBeforeConsent = st.PrivateKey != "" && st.CredentialID != "" && st.SessionCookie != ""
			http.Error(w, "consent unavailable", http.StatusInternalServerError)
			return
		case r.Method == http.MethodPost && strings.Contains(r.URL.Path, "/devices/enroll"):
			enroll++
		}
		inner.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)

	t.Setenv("CORE_URL", srv.URL)
	t.Setenv("SOAK_STATE_FILE", filepath.Join(t.TempDir(), "state.json"))

	defer func() {
		rec := recover()
		code, ok := rec.(exitCode)
		if !ok {
			t.Fatalf("session returned without the consent failure: %v", rec)
		}
		if code != 1 {
			t.Fatalf("exit %d", int(code))
		}
		if consent != 1 {
			t.Fatalf("consent calls = %d", consent)
		}
		if !savedBeforeConsent {
			t.Fatal("passkey state was not on disk before consent")
		}
		if enroll != 0 {
			t.Fatal("enrollment ran even though consent failed")
		}
		st := loadOptional()
		if st.PrivateKey == "" || st.CredentialID == "" || st.OwnerID == "" || st.SessionCookie == "" {
			t.Fatalf("retry would not be able to log in from %+v", st)
		}
	}()

	session()
	t.Fatal("session returned")
}
