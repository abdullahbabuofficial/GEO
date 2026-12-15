package main

import (
	"bytes"
	"context"
	"encoding/json"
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
}

func TestMemoryDeduperDirect(t *testing.T) {
	d := NewMemoryEventDeduper(time.Minute)
	dup, err := d.Seen(context.Background(), "abc")
	if err != nil || dup {
		t.Fatalf("first seen: dup=%v err=%v", dup, err)
	}
	dup, err = d.Seen(context.Background(), "abc")
	if err != nil || !dup {
		t.Fatalf("second seen: dup=%v err=%v", dup, err)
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
