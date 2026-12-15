//go:build integration

package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/abdullahbabuofficial/GEO/internal/auth"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// TestDuplicateCredentialStays409 proves a unique violation on
// webauthn_credentials stays the handler's 409. pgx reports COMMIT of that
// aborted transaction as ErrTxCommitRollback, not SQLSTATE 25P02.
func TestDuplicateCredentialStays409(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	ownerDSN, appDSN, cleanup := startGeoDB(t, ctx)
	defer cleanup()

	admin, err := pgx.Connect(ctx, ownerDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close(ctx)
	if _, err := admin.Exec(ctx, `TRUNCATE owners CASCADE`); err != nil {
		t.Fatal(err)
	}

	pool, err := pgxpool.New(ctx, appDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	store := auth.NewPostgresStore(pool)
	svc := &auth.Service{
		Store:          store,
		BootstrapToken: "bootstrap-secret-test",
		RPID:           "localhost",
		RPOrigins:      []string{"http://localhost"},
		SessionTTL:     time.Hour,
		CeremonyTTL:    5 * time.Minute,
		CookieName:     "geo_session",
	}
	h := NewRouter(&API{Auth: svc, Store: store, DB: pool, Resources: NewResourceStore()}, svc)

	boot := postJSON(t, h, "/api/v1/auth/setup", map[string]any{
		"bootstrap_token": "bootstrap-secret-test",
		"display_name":    "Owner",
	}, nil)
	if boot.Code != http.StatusCreated {
		t.Fatalf("setup %d %s", boot.Code, boot.Body.String())
	}
	cookie := findCookie(boot, "geo_session")
	if cookie == nil {
		t.Fatal("missing session")
	}
	cred := auth.EncodeB64([]byte("same-credential-id"))
	finishRegistration(t, h, cookie, cred, http.StatusCreated)
	finishRegistration(t, h, cookie, cred, http.StatusConflict)

	var n int
	if err := admin.QueryRow(ctx, `SELECT count(*) FROM webauthn_credentials WHERE credential_id = $1`, []byte("same-credential-id")).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("credential rows %d, want 1", n)
	}
}

func finishRegistration(t *testing.T, h http.Handler, cookie *http.Cookie, cred string, want int) {
	t.Helper()
	opts := postJSON(t, h, "/api/v1/auth/register/options", map[string]any{}, cookie)
	if opts.Code != http.StatusOK {
		t.Fatalf("options %d %s", opts.Code, opts.Body.String())
	}
	var body struct {
		CeremonyID string `json:"ceremonyId"`
	}
	if err := json.Unmarshal(opts.Body.Bytes(), &body); err != nil || body.CeremonyID == "" {
		t.Fatalf("ceremony %v %s", err, opts.Body.String())
	}
	rr := postJSON(t, h, "/api/v1/auth/register/verify", map[string]any{
		"ceremonyId":   body.CeremonyID,
		"credentialId": cred,
		"friendlyName": "Key",
	}, cookie)
	if rr.Code != want {
		t.Fatalf("verify %d want %d body %s", rr.Code, want, rr.Body.String())
	}
	if want == http.StatusConflict && (rr.Code == http.StatusServiceUnavailable || bytes.Contains(rr.Body.Bytes(), []byte("database_unavailable"))) {
		t.Fatalf("duplicate credential became 503: %s", rr.Body.String())
	}
}

func postJSON(t *testing.T, h http.Handler, path string, body any, cookie *http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	if cookie != nil {
		req.AddCookie(cookie)
	}
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	return rr
}

func findCookie(rr *httptest.ResponseRecorder, name string) *http.Cookie {
	for _, c := range rr.Result().Cookies() {
		if c.Name == name {
			return c
		}
	}
	return nil
}
