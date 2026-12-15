package privacy

import (
	"strings"
	"testing"
	"time"
)

func TestRedactString_LatLonMSISDNToken(t *testing.T) {
	// Synthetic fixture for the redactor. Not a credential.
	in := `device lat=51.5074 lon=-0.1278 msisdn=+447700900123 token=eyJhbGciOiJIUzI1NiJ9.abc authorization=Bearer supersecret` // gitleaks:allow
	out := RedactString(in)

	if strings.Contains(out, "51.5074") || strings.Contains(out, "-0.1278") {
		t.Fatalf("coordinates leaked: %s", out)
	}
	if strings.Contains(out, "447700900123") {
		t.Fatalf("msisdn leaked: %s", out)
	}
	if strings.Contains(out, "supersecret") || strings.Contains(out, "eyJhbGciOiJIUzI1NiJ9") {
		t.Fatalf("token leaked: %s", out)
	}
	if !strings.Contains(out, "[REDACTED]") {
		t.Fatalf("expected redaction markers: %s", out)
	}
}

func TestRedactMap_SensitiveKeys(t *testing.T) {
	in := map[string]any{
		"device_id": "dev-1",
		"lat":       51.5,
		"longitude": -0.12,
		"msisdn":    "+447700900123",
		"token":     "abc.def",
		"note":      "ok lat=1.23 lon=4.56",
		"nested": map[string]any{
			"access_token": "secret",
			"status":       "active",
		},
	}
	out := RedactMap(in)

	if out["device_id"] != "dev-1" {
		t.Fatalf("device_id changed: %v", out["device_id"])
	}
	if out["lat"] != "[REDACTED]" || out["longitude"] != "[REDACTED]" {
		t.Fatalf("coords not redacted: %v", out)
	}
	if out["msisdn"] != "[REDACTED]" || out["token"] != "[REDACTED]" {
		t.Fatalf("identifiers not redacted: %v", out)
	}
	note, _ := out["note"].(string)
	if strings.Contains(note, "1.23") {
		t.Fatalf("note coordinates leaked: %s", note)
	}
	nested, _ := out["nested"].(map[string]any)
	if nested["access_token"] != "[REDACTED]" {
		t.Fatalf("nested token not redacted: %v", nested)
	}
	if nested["status"] != "active" {
		t.Fatalf("nested status changed: %v", nested)
	}
}

func TestClampLiveTTL(t *testing.T) {
	if got := ClampLiveTTL(0); got != LiveLocationMaxTTL {
		t.Fatalf("zero => %v", got)
	}
	if got := ClampLiveTTL(5 * time.Minute); got != LiveLocationMaxTTL {
		t.Fatalf("overcap => %v", got)
	}
	if got := ClampLiveTTL(30 * time.Second); got != 30*time.Second {
		t.Fatalf("valid => %v", got)
	}
}

func TestRetentionExpired(t *testing.T) {
	now := time.Date(2026, 3, 15, 12, 0, 0, 0, time.UTC)
	stored := now.Add(-2 * time.Hour)
	if !Expired(stored, time.Hour, now) {
		t.Fatal("expected expired")
	}
	if Expired(stored, 3*time.Hour, now) {
		t.Fatal("expected still retained")
	}
	until := RetainUntil(stored, time.Hour)
	if !until.Equal(stored.Add(time.Hour)) {
		t.Fatalf("retain until %v", until)
	}
}

func TestCacheControlConstants(t *testing.T) {
	if CacheControlNoStore != "no-store" {
		t.Fatal(CacheControlNoStore)
	}
	if !strings.Contains(CacheControlNoStoreNoCache, "no-store") {
		t.Fatal(CacheControlNoStoreNoCache)
	}
}
