package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func testServer(t *testing.T, secret string) (*Server, *MemoryEvidenceStore) {
	t.Helper()
	cfg := Config{
		Addr:          ":0",
		Mode:          ModeSimulator,
		WebhookSecret: secret,
		SimulatorURL:  "http://127.0.0.1:9", // unused in webhook tests
		DedupTTL:      time.Hour,
	}
	log := slog.Default()
	sim := NewSimulatorAdapter(cfg.SimulatorURL, "id", "secret")
	deduper := NewMemoryEventDeduper(cfg.DedupTTL)
	evidence := NewMemoryEvidenceStore(log)
	life := NewSubscriptionLifecycle(log, sim, 10)
	return NewServer(cfg, log, sim, deduper, evidence, life), evidence
}

func TestWebhookAuthFailure(t *testing.T) {
	srv, _ := testServer(t, "correct-secret")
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
	srv, evidence := testServer(t, secret)
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)

	body := []byte(`{
		"specversion":"1.0",
		"id":"evt-dup-42",
		"type":"org.camaraproject.geofencing.v0.area-entered",
		"source":"urn:geo-sentinel:camara-simulator",
		"time":"2026-01-01T00:00:00Z",
		"data":{"subscriptionId":"sub-1","mode":"simulated","device":{"phoneNumber":"+15550001111"}}
	}`)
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
	if got := len(evidence.Snapshot()); got != 1 {
		t.Fatalf("expected exactly 1 evidence item, got %d", got)
	}
}

func TestWebhookDedupConcurrentIdenticalEventIDs(t *testing.T) {
	secret := "concurrent-secret"
	srv, evidence := testServer(t, secret)
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)

	body := []byte(`{
		"specversion":"1.0",
		"id":"evt-race-99",
		"type":"org.camaraproject.geofencing.v0.area-entered",
		"source":"urn:geo-sentinel:camara-simulator",
		"time":"2026-01-01T00:00:00Z",
		"data":{"subscriptionId":"sub-race","mode":"simulated","device":{"phoneNumber":"+15550002222"}}
	}`)
	sig := signHMAC(secret, body)

	start := make(chan struct{})
	var wg sync.WaitGroup
	results := make([]string, 2)
	errs := make([]error, 2)

	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-start
			req, err := http.NewRequest(http.MethodPost, ts.URL+"/webhooks/camara", bytes.NewReader(body))
			if err != nil {
				errs[idx] = err
				return
			}
			req.Header.Set("Content-Type", "application/cloudevents+json")
			req.Header.Set("X-Camara-Signature", sig)
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				errs[idx] = err
				return
			}
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				errs[idx] = errors.New("unexpected status " + resp.Status)
				return
			}
			var out map[string]any
			if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
				errs[idx] = err
				return
			}
			status, _ := out["status"].(string)
			results[idx] = status
		}(i)
	}

	close(start)
	wg.Wait()

	for i, err := range errs {
		if err != nil {
			t.Fatalf("goroutine %d failed: %v", i, err)
		}
	}

	acceptedCount := 0
	duplicateCount := 0
	for _, st := range results {
		switch st {
		case "accepted":
			acceptedCount++
		case "duplicate":
			duplicateCount++
		default:
			t.Fatalf("unexpected webhook status %q (all=%v)", st, results)
		}
	}
	if acceptedCount != 1 || duplicateCount != 1 {
		t.Fatalf("expected 1 accepted and 1 duplicate, got results=%v", results)
	}
	if got := len(evidence.Snapshot()); got != 1 {
		t.Fatalf("expected exactly 1 stored evidence item, got %d", got)
	}
}

func TestWebhookConsentRevoked(t *testing.T) {
	secret := "consent-secret"
	srv, evidence := testServer(t, secret)
	srv.ConsentChecker = func(_ context.Context, _ string) (bool, error) {
		return false, nil
	}
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)

	body := []byte(`{
		"specversion":"1.0",
		"id":"evt-consent-denied-1",
		"type":"org.camaraproject.geofencing.v0.area-entered",
		"source":"urn:geo-sentinel:camara-simulator",
		"data":{"subscriptionId":"sub-c1","mode":"simulated","device":{"phoneNumber":"+15550003333"}}
	}`)
	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/webhooks/camara", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/cloudevents+json")
	req.Header.Set("X-Camara-Signature", signHMAC(secret, body))

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusAccepted {
		t.Fatalf("status=%d want 200 or 202", resp.StatusCode)
	}
	raw, _ := io.ReadAll(resp.Body)
	if strings.Contains(string(raw), "+15550003333") {
		t.Fatalf("response leaked phoneNumber PII: %s", raw)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if out["status"] != "consent_denied" {
		t.Fatalf("status=%v want consent_denied", out["status"])
	}
	if out["accepted"] != false {
		t.Fatalf("accepted=%v want false", out["accepted"])
	}
	if got := len(evidence.Snapshot()); got != 0 {
		t.Fatalf("expected 0 accepted confidence evidence items when consent revoked, got %d", got)
	}
	rejected := evidence.RejectedSnapshot()
	if len(rejected) != 1 || rejected[0].Accepted || rejected[0].RejectReason != "consent_denied" {
		t.Fatalf("expected 1 rejected consent_denied record, got %+v", rejected)
	}
}

func TestMemoryDeduperDirect(t *testing.T) {
	d := NewMemoryEventDeduper(time.Minute)
	claimed, err := d.TryClaim(context.Background(), ModeSimulator, "abc", "", nil)
	if err != nil || !claimed {
		t.Fatalf("first TryClaim: claimed=%v err=%v", claimed, err)
	}
	claimed, err = d.TryClaim(context.Background(), ModeSimulator, "abc", "", nil)
	if err != nil || claimed {
		t.Fatalf("second TryClaim: claimed=%v err=%v", claimed, err)
	}
}

func TestWebhookRejectsEmptySecret(t *testing.T) {
	srv, _ := testServer(t, "")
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
	srv, _ := testServer(t, "s")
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
	srv, _ := testServer(t, secret)
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)

	body := []byte(`{
		"specversion":"1.0",
		"id":"evt-sim-1",
		"type":"org.camaraproject.geofencing.v0.area-entered",
		"source":"test",
		"data":{"mode":"provider","device":{"phoneNumber":"+15550001111"}}
	}`)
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

func TestTruncateIDShortSafe(t *testing.T) {
	if got := truncateID("ab", 8); got != "ab" {
		t.Fatalf("got %q", got)
	}
	if got := truncateID("abcdefghij", 8); got != "abcdefgh" {
		t.Fatalf("got %q", got)
	}
}

func TestHealthzAndReadyz(t *testing.T) {
	srv, _ := testServer(t, "s")
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)

	resp, err := http.Get(ts.URL + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("healthz status=%d", resp.StatusCode)
	}

	resp, err = http.Get(ts.URL + "/readyz")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("readyz status=%d want 200", resp.StatusCode)
	}

	// Readyz must fail closed when DB ping fails.
	srv.ReadyCheck = func(context.Context) error {
		return errors.New("db unreachable")
	}
	resp, err = http.Get(ts.URL + "/readyz")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("readyz failing check status=%d want 503", resp.StatusCode)
	}
}

func TestMetricsEndpoint(t *testing.T) {
	srv, _ := testServer(t, "s")
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)

	// Trigger at least one request so geo_http_requests_total is populated.
	hResp, err := http.Get(ts.URL + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	hResp.Body.Close()

	resp, err := http.Get(ts.URL + "/metrics")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("metrics status=%d want 200", resp.StatusCode)
	}
	body, _ := io.ReadAll(resp.Body)
	if !strings.Contains(string(body), "geo_http_requests_total") {
		t.Fatalf("expected geo_http_requests_total in /metrics output:\n%s", body)
	}
}
