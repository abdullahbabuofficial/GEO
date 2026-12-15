package main

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestLocationVerificationHappyPath(t *testing.T) {
	sim := NewSimulator(slog.Default(), "geo-sim-client", "geo-sim-secret", "dev-webhook-secret")
	ts := httptest.NewServer(sim.Handler())
	t.Cleanup(ts.Close)

	// Seed simulated UE location near claimed center.
	seedBody := `{"phoneNumber":"+15551234567","latitude":37.7749,"longitude":-122.4194}`
	resp, err := http.Post(ts.URL+"/simulate/device-location", "application/json", bytes.NewBufferString(seedBody))
	if err != nil {
		t.Fatalf("seed location: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("seed status = %d", resp.StatusCode)
	}

	token := mustToken(t, ts.URL)

	verifyPayload := map[string]any{
		"device": map[string]string{"phoneNumber": "+15551234567"},
		"area": map[string]any{
			"areaType": "CIRCLE",
			"center":   map[string]float64{"latitude": 37.7749, "longitude": -122.4194},
			"radius":   500.0,
		},
	}
	body, _ := json.Marshal(verifyPayload)
	req, err := http.NewRequest(http.MethodPost, ts.URL+"/location-verification/v1/verify", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")

	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("verify: %v", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("verify status = %d body=%s", resp.StatusCode, raw)
	}

	var out verifyResponse
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if out.VerificationResult != "TRUE" {
		t.Fatalf("verificationResult = %q want TRUE", out.VerificationResult)
	}
	if out.Mode != "simulated" {
		t.Fatalf("mode = %q want simulated", out.Mode)
	}
	if out.MatchRate == nil || *out.MatchRate < 50 {
		t.Fatalf("matchRate missing or too low: %v", out.MatchRate)
	}
}

func mustToken(t *testing.T, base string) string {
	t.Helper()
	form := url.Values{}
	form.Set("grant_type", "client_credentials")
	form.Set("client_id", "geo-sim-client")
	form.Set("client_secret", "geo-sim-secret")
	resp, err := http.PostForm(base+"/oauth2/v1/token", form)
	if err != nil {
		t.Fatalf("token: %v", err)
	}
	defer resp.Body.Close()
	var tok struct {
		AccessToken string `json:"access_token"`
		Mode        string `json:"mode"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&tok); err != nil {
		t.Fatalf("token decode: %v", err)
	}
	if tok.AccessToken == "" || tok.Mode != "simulated" {
		t.Fatalf("unexpected token response: %+v", tok)
	}
	return tok.AccessToken
}
