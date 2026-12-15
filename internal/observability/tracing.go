package observability

import (
	"log/slog"
	"net/url"
	"os"
	"strings"
)

// ConfigureTracing inspects OTEL_EXPORTER_OTLP_ENDPOINT and logs honestly
// whether OTLP export is configured. It never claims traces are exported when
// the endpoint is unset and never logs credentials or query parameters.
func ConfigureTracing(logger *slog.Logger, serviceName string) (enabled bool) {
	if logger == nil {
		logger = slog.Default()
	}
	endpoint := strings.TrimSpace(os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT"))
	if endpoint == "" {
		logger.Info("tracing disabled; OTEL_EXPORTER_OTLP_ENDPOINT is unset",
			"service", serviceName,
			"otel_enabled", false,
		)
		return false
	}

	logger.Info("otlp tracing endpoint configured",
		"service", serviceName,
		"otel_enabled", true,
		"otlp_endpoint", sanitizeOTLPEndpoint(endpoint),
	)
	return true
}

func sanitizeOTLPEndpoint(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		// Fall back to host-only form if scheme was omitted (e.g. "otel-collector:4317").
		if idx := strings.IndexAny(raw, "?#@"); idx >= 0 {
			return "[REDACTED]"
		}
		return raw
	}
	return u.Scheme + "://" + u.Host
}
