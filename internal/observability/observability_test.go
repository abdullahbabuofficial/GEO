package observability

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRedactingHandler_RedactsSensitiveKeys(t *testing.T) {
	var buf bytes.Buffer
	inner := slog.NewJSONHandler(&buf, nil)
	logger := slog.New(&RedactingHandler{inner: inner})
	logger.Info("event", "latitude", 1.23, "token", "secret", "device_id", "abc")
	out := buf.String()
	if strings.Contains(out, "1.23") || strings.Contains(out, "secret") {
		t.Fatalf("expected redaction, got %s", out)
	}
	if !strings.Contains(out, "abc") {
		t.Fatalf("expected device_id preserved, got %s", out)
	}
	_ = context.Background()
}

func TestRedactingHandler_RedactsMessageBodiesAndValues(t *testing.T) {
	var buf bytes.Buffer
	logger := NewLoggerWithWriter(&buf, "camara-bridge", slog.LevelInfo)

	logger.Info("rx latitude=1.2 longitude=4.56")
	logger.Info("fix lat=23.8 lon=90.4 msisdn=+8801711000000")
	logger.Warn("auth failed Bearer superSecretJwt123",
		"detail", "lat=23.8103 lon=90.4125",
		"err", errors.New("upstream failed for phone=+8801999888777"),
		"device_id", "dev-safe-1",
	)

	out := buf.String()
	for _, forbidden := range []string{
		"1.2",
		"4.56",
		"23.8",
		"90.4",
		"23.8103",
		"90.4125",
		"+8801711000000",
		"+8801999888777",
		"superSecretJwt123",
	} {
		if strings.Contains(out, forbidden) {
			t.Fatalf("expected %q to be redacted in log output: %s", forbidden, out)
		}
	}
	if !strings.Contains(out, "[REDACTED]") {
		t.Fatalf("expected [REDACTED] placeholder in output: %s", out)
	}
	if !strings.Contains(out, "dev-safe-1") {
		t.Fatalf("expected safe device_id preserved in output: %s", out)
	}
	if !strings.Contains(out, `"service":"camara-bridge"`) {
		t.Fatalf("expected service tag in output: %s", out)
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
