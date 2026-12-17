package observability

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRedactingHandler_RedactsSensitiveKeys(t *testing.T) {
	var buf bytes.Buffer
	inner := slog.NewJSONHandler(&buf, &slog.HandlerOptions{
		ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
			if len(groups) == 0 && a.Key == slog.TimeKey {
				return slog.Attr{}
			}
			return a
		},
	})
	logger := slog.New(&RedactingHandler{inner: inner})
	logger.Info("event", "latitude", 1.23, "token", "secret", "device_id", "abc")
	var rec map[string]any
	if err := json.Unmarshal(buf.Bytes(), &rec); err != nil {
		t.Fatal(err)
	}
	if rec["latitude"] != "[REDACTED]" || rec["token"] != "[REDACTED]" {
		t.Fatalf("expected redacted attributes, got %#v", rec)
	}
	if rec["device_id"] != "abc" {
		t.Fatalf("expected device_id preserved, got %#v", rec["device_id"])
	}
	if _, ok := rec["time"]; ok {
		t.Fatalf("time attribute should be removed in this test: %#v", rec)
	}
	_ = context.Background()
}

func TestRedactingHandler_RedactsMessageBodiesAndValues(t *testing.T) {
	var buf bytes.Buffer
	inner := slog.NewJSONHandler(&buf, &slog.HandlerOptions{
		Level: slog.LevelInfo,
		ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
			// Drop the clock so a fractional timestamp cannot collide with a
			// coordinate fragment such as "1.2".
			if len(groups) == 0 && a.Key == slog.TimeKey {
				return slog.Attr{}
			}
			return a
		},
	})
	logger := slog.New(&RedactingHandler{inner: inner}).With("service", "camara-bridge")

	logger.Info("rx latitude=1.2 longitude=4.56")
	logger.Info("fix lat=23.8 lon=90.4 msisdn=+8801711000000")
	logger.Warn("auth failed Bearer superSecretJwt123",
		"detail", "lat=23.8103 lon=90.4125",
		"err", errors.New("upstream failed for phone=+8801999888777"),
		"device_id", "dev-safe-1",
	)

	forbidden := []string{
		"1.2",
		"4.56",
		"23.8",
		"90.4",
		"23.8103",
		"90.4125",
		"+8801711000000",
		"+8801999888777",
		"superSecretJwt123",
	}
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 3 {
		t.Fatalf("expected 3 log records, got %d: %s", len(lines), buf.String())
	}
	for i, line := range lines {
		var rec map[string]any
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			t.Fatalf("line %d: %v", i, err)
		}
		if _, ok := rec["time"]; ok {
			t.Fatalf("line %d still has a time attribute: %s", i, line)
		}
		msg, _ := rec["msg"].(string)
		detail, _ := rec["detail"].(string)
		errText, _ := rec["err"].(string)
		for _, secret := range forbidden {
			for _, field := range []string{msg, detail, errText} {
				if strings.Contains(field, secret) {
					t.Fatalf("line %d field still contains %q: %s", i, secret, line)
				}
			}
		}
		if !strings.Contains(msg, "[REDACTED]") && !strings.Contains(detail, "[REDACTED]") && !strings.Contains(errText, "[REDACTED]") {
			t.Fatalf("line %d missing [REDACTED]: %s", i, line)
		}
	}
	var last map[string]any
	if err := json.Unmarshal([]byte(lines[2]), &last); err != nil {
		t.Fatal(err)
	}
	if last["device_id"] != "dev-safe-1" {
		t.Fatalf("device_id = %#v", last["device_id"])
	}
	if last["service"] != "camara-bridge" {
		t.Fatalf("service = %#v", last["service"])
	}
}

func TestMetrics_HandlerAndMiddlewareLowCardinality(t *testing.T) {
	m := NewMetrics("camara-bridge")

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	mux.Handle("GET /metrics", m.Handler())

	ts := httptest.NewServer(m.Middleware(mux))
	t.Cleanup(ts.Close)

	// Send a request containing sensitive query params to ensure labels never capture them.
	resp, err := http.Get(ts.URL + "/healthz?lat=23.8103&lon=90.4125&msisdn=+8801711000000&device=dev-99")
	if err != nil {
		t.Fatalf("GET /healthz failed: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /healthz status=%d", resp.StatusCode)
	}

	mResp, err := http.Get(ts.URL + "/metrics")
	if err != nil {
		t.Fatalf("GET /metrics failed: %v", err)
	}
	defer mResp.Body.Close()
	if mResp.StatusCode != http.StatusOK {
		t.Fatalf("GET /metrics status=%d want 200", mResp.StatusCode)
	}

	var body bytes.Buffer
	_, _ = body.ReadFrom(mResp.Body)
	metricsText := body.String()

	if !strings.Contains(metricsText, "geo_http_requests_total") {
		t.Fatalf("expected geo_http_requests_total in /metrics output:\n%s", metricsText)
	}
	if !strings.Contains(metricsText, `service="camara-bridge"`) {
		t.Fatalf("expected service label in /metrics output:\n%s", metricsText)
	}
	for _, forbidden := range []string{
		"23.8103",
		"90.4125",
		"+8801711000000",
		"msisdn",
		"latitude",
		"longitude",
		"dev-99",
		"/healthz",
	} {
		if strings.Contains(metricsText, forbidden) {
			t.Fatalf("found forbidden high-cardinality/PII token %q in /metrics:\n%s", forbidden, metricsText)
		}
	}
}

func TestConfigureTracing(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
	var buf bytes.Buffer
	logger := NewLoggerWithWriter(&buf, "camara-bridge", slog.LevelInfo)

	if enabled := ConfigureTracing(logger, "camara-bridge"); enabled {
		t.Fatalf("expected tracing disabled when env unset")
	}
	if !strings.Contains(buf.String(), `"otel_enabled":false`) {
		t.Fatalf("expected otel_enabled=false log, got %s", buf.String())
	}

	buf.Reset()
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "https://user:secretpass@otel.internal:4318?token=abc")
	if enabled := ConfigureTracing(logger, "camara-bridge"); !enabled {
		t.Fatalf("expected tracing enabled when env set")
	}
	out := buf.String()
	if !strings.Contains(out, `"otel_enabled":true`) {
		t.Fatalf("expected otel_enabled=true log, got %s", out)
	}
	if strings.Contains(out, "secretpass") || strings.Contains(out, "token=abc") {
		t.Fatalf("expected OTLP credentials stripped from log, got %s", out)
	}
}
