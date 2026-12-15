// Package observability provides OpenTelemetry and structured logging helpers
// that never include coordinates, MSISDN, tokens, or location-bearing URLs.
package observability

import (
	"context"
	"log/slog"
	"os"
	"strings"
)

// NewLogger returns a slog logger with a redacting handler wrapper.
func NewLogger(level slog.Level) *slog.Logger {
	h := slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: level})
	return slog.New(&RedactingHandler{inner: h})
}

// RedactingHandler strips sensitive keys before logging.
type RedactingHandler struct {
	inner slog.Handler
}

func (h *RedactingHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.inner.Enabled(ctx, level)
}

func (h *RedactingHandler) Handle(ctx context.Context, r slog.Record) error {
	attrs := make([]slog.Attr, 0, r.NumAttrs())
	r.Attrs(func(a slog.Attr) bool {
		if isSensitiveKey(a.Key) {
			attrs = append(attrs, slog.String(a.Key, "[REDACTED]"))
			return true
		}
		attrs = append(attrs, a)
		return true
	})
	nr := slog.NewRecord(r.Time, r.Level, r.Message, r.PC)
	for _, a := range attrs {
		nr.AddAttrs(a)
	}
	return h.inner.Handle(ctx, nr)
}

func (h *RedactingHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	out := make([]slog.Attr, 0, len(attrs))
	for _, a := range attrs {
		if isSensitiveKey(a.Key) {
			out = append(out, slog.String(a.Key, "[REDACTED]"))
			continue
		}
		out = append(out, a)
	}
	return &RedactingHandler{inner: h.inner.WithAttrs(out)}
}

func (h *RedactingHandler) WithGroup(name string) slog.Handler {
	return &RedactingHandler{inner: h.inner.WithGroup(name)}
}

func isSensitiveKey(key string) bool {
	k := strings.ToLower(key)
	switch {
	case strings.Contains(k, "lat"),
		strings.Contains(k, "lon"),
		strings.Contains(k, "lng"),
		strings.Contains(k, "coord"),
		strings.Contains(k, "msisdn"),
		strings.Contains(k, "phone"),
		strings.Contains(k, "token"),
		strings.Contains(k, "password"),
		strings.Contains(k, "secret"),
		strings.Contains(k, "authorization"),
		strings.Contains(k, "cookie"),
		strings.Contains(k, "location"):
		return true
	default:
		return false
	}
}

// ServiceName constants for traces.
const (
	ServiceCoreAPI       = "geo-core-api"
	ServiceIngestGateway = "geo-ingest-gateway"
	ServiceCamaraBridge  = "geo-camara-bridge"
)
