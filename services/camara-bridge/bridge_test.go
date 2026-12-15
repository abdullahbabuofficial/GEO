package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func testServer(t *testing.T, secret string) *Server {
	t.Helper()
	cfg := Config{
		Addr:          ":0",
		Mode:          ModeSimulator,
		WebhookSecret: secret,
		SimulatorURL:  "http://127.0.0.1:9", // unused in webhook tests
		DedupTTL:      time.Hour,
	}
	log := slog.Default()
	provider := ProviderStub{} // webhook tests do not need a live provider
	// Use simulator mode label via cfg — override provider for status clarity.
	_ = provider
	sim := NewSimulatorAdapter(cfg.SimulatorURL, "id", "secret")
	deduper := NewMemoryEventDeduper(cfg.DedupTTL)
	evidence := NewMemoryEvidenceSink(log)
	life := NewSubscriptionLifecycle(log, sim, 10)
	return NewServer(cfg, log, sim, deduper, evidence, life)
}

func TestWebhookAuthFailure(t *testing.T) {
	srv := testServer(t, "correct-secret")
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)

	body := []byte(`{"specversion":"1.0","id":"evt-1","type":"org.camaraproject.geofencing.v0.area-entered","source":"test","data":{"mode":"simulated"}}`)

	// Missing signature
	resp, err := http.Post(ts.URL+"/webhooks/camara", "application/cloudevents+json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("missing sig: status=%d body=%s", resp.StatusCode, raw)
	}

	// Wrong signature
	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/webhooks/camara", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/cloudevents+json")
	req.Header.Set("X-Camara-Signature", signHMAC("wrong-secret", body))
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("bad sig: status=%d body=%s", resp.StatusCode, raw)
	}
}

func TestWebhookDedupDuplicateEventIDs(t *testing.T) {
	secret := "dedup-secret"
	srv := testServer(t, secret)
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)

	body := freshWebhookBody("evt-dup-42", `"subscriptionId":"sub-1","mode":"simulated","device":{"phoneNumber":"+15550001111"}`)
	sig := signHMAC(secret, body)

	post := func() (int, map[string]any) {
		req, _ := http.NewRequest(http.MethodPost, ts.URL+"/webhooks/camara", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/cloudevents+json")
		req.Header.Set("X-Camara-Signature", sig)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var out map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&out)
		return resp.StatusCode, out
	}

	code1, out1 := post()
	if code1 != http.StatusOK {
		t.Fatalf("first delivery status=%d out=%v", code1, out1)
	}
	if out1["status"] != "accepted" {
		t.Fatalf("first status field=%v", out1["status"])
	}

	code2, out2 := post()
	if code2 != http.StatusOK {
		t.Fatalf("second delivery status=%d out=%v", code2, out2)
	}
	if out2["status"] != "duplicate" {
		t.Fatalf("expected duplicate, got %v", out2)
	}
}

func TestMemoryDeduperDirect(t *testing.T) {
	d := NewMemoryEventDeduper(time.Minute)
	dup, err := d.Exists(context.Background(), "abc")
	if err != nil || dup {
		t.Fatalf("first exists: dup=%v err=%v", dup, err)
	}
	if err := d.Mark(context.Background(), "abc"); err != nil {
		t.Fatal(err)
	}
	dup, err = d.Exists(context.Background(), "abc")
	if err != nil || !dup {
		t.Fatalf("second exists: dup=%v err=%v", dup, err)
	}
}

func TestWebhookRejectsEmptySecret(t *testing.T) {
	srv := testServer(t, "")
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)

	body := []byte(`{"specversion":"1.0","id":"evt-1","type":"org.camaraproject.geofencing.v0.area-entered","source":"test"}`)
	resp, err := http.Post(ts.URL+"/webhooks/camara", "application/cloudevents+json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("status=%d want 503", resp.StatusCode)
	}
}

func TestAdminRequiresToken(t *testing.T) {
	srv := testServer(t, "s")
	srv.cfg.AdminToken = "admin-secret"
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)

	resp, err := http.Get(ts.URL + "/admin/status")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("no token status=%d", resp.StatusCode)
	}

	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/admin/status", nil)
	req.Header.Set("X-Geo-Admin-Token", "admin-secret")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("with token status=%d", resp.StatusCode)
	}
}

func TestSimulatorModeIgnoresPayloadProviderLabel(t *testing.T) {
	secret := "sim-secret"
	srv := testServer(t, secret)
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)

	body := freshWebhookBody("evt-sim-1", `"mode":"provider","device":{"phoneNumber":"+15550001111"}`)
	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/webhooks/camara", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/cloudevents+json")
	req.Header.Set("X-Camara-Signature", signHMAC(secret, body))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status=%d out=%v", resp.StatusCode, out)
	}
	if out["mode"] != "simulated" {
		t.Fatalf("expected simulated mode, got %v", out["mode"])
	}
}

func TestWebhookRejectsStaleAndDuplicateReplay(t *testing.T) {
	secret := "stale-secret"
	srv := testServer(t, secret)
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)

	stale := []byte(`{
		"specversion":"1.0",
		"id":"evt-stale",
		"type":"org.camaraproject.geofencing.v0.area-entered",
		"source":"test",
		"time":"2020-01-01T00:00:00Z",
		"data":{"mode":"simulated"}
	}`)
	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/webhooks/camara", bytes.NewReader(stale))
	req.Header.Set("Content-Type", "application/cloudevents+json")
	req.Header.Set("X-Camara-Signature", signHMAC(secret, stale))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized || !bytes.Contains(raw, []byte("stale_event")) {
		t.Fatalf("stale status=%d body=%s", resp.StatusCode, raw)
	}

	// A signed replay of an already-accepted fresh event is idempotent.
	body := freshWebhookBody("evt-replay", `"mode":"simulated"`)
	sig := signHMAC(secret, body)
	post := func() (int, string) {
		req, _ := http.NewRequest(http.MethodPost, ts.URL+"/webhooks/camara", bytes.NewReader(body))
		req.Header.Set("X-Camara-Signature", sig)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(raw)
	}
	if code, raw := post(); code != http.StatusOK || !bytes.Contains([]byte(raw), []byte("accepted")) {
		t.Fatalf("first replay window status=%d body=%s", code, raw)
	}
	if code, raw := post(); code != http.StatusOK || !bytes.Contains([]byte(raw), []byte("duplicate")) {
		t.Fatalf("duplicate status=%d body=%s", code, raw)
	}
}

func freshWebhookBody(id, dataFields string) []byte {
	now := time.Now().UTC().Format(time.RFC3339)
	return []byte(fmt.Sprintf(`{
		"specversion":"1.0",
		"id":%q,
		"type":"org.camaraproject.geofencing.v0.area-entered",
		"source":"urn:geo-sentinel:camara-simulator",
		"time":%q,
		"data":{%s}
	}`, id, now, dataFields))
}

func TestTruncateIDShortSafe(t *testing.T) {
	if got := truncateID("ab", 8); got != "ab" {
		t.Fatalf("got %q", got)
	}
	if got := truncateID("abcdefghij", 8); got != "abcdefgh" {
		t.Fatalf("got %q", got)
	}
}

func TestHealthz(t *testing.T) {
	srv := testServer(t, "s")
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	resp, err := http.Get(ts.URL + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status=%d", resp.StatusCode)
	}
}
