package privacy

import (
	"strings"
	"testing"
	"time"
)

func TestRedactString_LatLonMSISDNToken(t *testing.T) {
	in := `device lat=51.5074 lon=-0.1278 msisdn=+447700900123 token=eyJhbGciOiJIUzI1NiJ9.abc authorization=Bearer supersecret`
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

func TestRedactString_ComprehensivePatterns(t *testing.T) {
	cases := []struct {
		name      string
		input     string
		mustHide  []string
		mustKeep  []string
		wantToken string
	}{
		{
			name:      "kv_full_names",
			input:     `msg latitude=51.5074 longitude=-0.1278 device_id=dev-42`,
			mustHide:  []string{"51.5074", "-0.1278"},
			mustKeep:  []string{"device_id=dev-42", "latitude=[REDACTED]", "longitude=[REDACTED]"},
			wantToken: "[REDACTED]",
		},
		{
			name:      "kv_short_names_and_query",
			input:     `/live?lat=37.7749&lon=-122.4194&flat=12`,
			mustHide:  []string{"37.7749", "-122.4194"},
			mustKeep:  []string{"flat=12", "lat=[REDACTED]", "lon=[REDACTED]"},
			wantToken: "[REDACTED]",
		},
		{
			name:      "json_coordinates",
			input:     `{"device_id":"dev-1","latitude": 1.23, "longitude": -4.56, "coordinates": [-4.56, 1.23]}`,
			mustHide:  []string{"1.23", "-4.56"},
			mustKeep:  []string{`"device_id":"dev-1"`, `"latitude": [REDACTED]`, `"longitude": [REDACTED]`},
			wantToken: "[REDACTED]",
		},
		{
			name:      "msisdn_and_formatted_phone",
			input:     `msisdn=+447700900123 phone=+1-415-555-0199 status=ok`,
			mustHide:  []string{"447700900123", "415-555-0199"},
			mustKeep:  []string{"status=ok", "msisdn=[REDACTED]", "phone=[REDACTED]"},
			wantToken: "[REDACTED]",
		},
		{
			name:      "standalone_and_header_bearer",
			input:     `Bearer eyJhbGciOiJIUzI1NiJ9.payload.sig Authorization: Bearer another-secret-123`,
			mustHide:  []string{"eyJhbGciOiJIUzI1NiJ9", "another-secret-123"},
			mustKeep:  []string{"Bearer [REDACTED]"},
			wantToken: "[REDACTED]",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out := RedactString(tc.input)
			for _, h := range tc.mustHide {
				if strings.Contains(out, h) {
					t.Fatalf("leaked %q in %q", h, out)
				}
			}
			for _, k := range tc.mustKeep {
				if !strings.Contains(out, k) {
					t.Fatalf("expected %q in %q", k, out)
				}
			}
			if !strings.Contains(out, tc.wantToken) {
				t.Fatalf("expected %q in %q", tc.wantToken, out)
			}
		})
	}
}

func TestRetentionDefaults(t *testing.T) {
	if LiveLocationMaxTTL != 90*time.Second {
		t.Fatalf("LiveLocationMaxTTL = %v, want 90s", LiveLocationMaxTTL)
	}
	if TripPointMinRetention != 7*24*time.Hour {
		t.Fatalf("TripPointMinRetention = %v, want 7d", TripPointMinRetention)
	}
	if AuditLogMinRetention != 90*24*time.Hour {
		t.Fatalf("AuditLogMinRetention = %v, want 90d", AuditLogMinRetention)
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
