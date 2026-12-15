// Package observability provides OpenTelemetry, Prometheus metrics, and
// structured logging helpers that never include coordinates, MSISDN, tokens,
// or location-bearing URLs.
package observability

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"

	"github.com/abdullahbabuofficial/GEO/internal/privacy"
)

const redactedValue = "[REDACTED]"

// NewLogger returns a JSON slog logger wrapped with RedactingHandler and
// tagged with serviceName. Level defaults to slog.LevelInfo and may be
// overridden via LOG_LEVEL (debug, info, warn, error).
func NewLogger(serviceName string) *slog.Logger {
	return NewLoggerWithLevel(serviceName, parseLogLevel(os.Getenv("LOG_LEVEL")))
}

// NewLoggerWithLevel returns a redacting JSON slog logger at the given level.
func NewLoggerWithLevel(serviceName string, level slog.Level) *slog.Logger {
	return NewLoggerWithWriter(os.Stdout, serviceName, level)
}

// NewLoggerWithWriter returns a redacting JSON slog logger writing to w.
func NewLoggerWithWriter(w io.Writer, serviceName string, level slog.Level) *slog.Logger {
	if w == nil {
		w = os.Stdout
	}
	h := slog.NewJSONHandler(w, &slog.HandlerOptions{Level: level})
	logger := slog.New(&RedactingHandler{inner: h})
	if strings.TrimSpace(serviceName) != "" {
		logger = logger.With("service", serviceName)
	}
	return logger
}

func parseLogLevel(raw string) slog.Level {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

// RedactingHandler strips sensitive keys, sensitive attribute values, and
// sensitive tokens/coordinates/MSISDNs from log message bodies before emission.
type RedactingHandler struct {
	inner slog.Handler
}

func (h *RedactingHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.inner.Enabled(ctx, level)
}

func (h *RedactingHandler) Handle(ctx context.Context, r slog.Record) error {
	attrs := make([]slog.Attr, 0, r.NumAttrs())
	r.Attrs(func(a slog.Attr) bool {
		attrs = append(attrs, redactAttr(a))
		return true
	})
	nr := slog.NewRecord(r.Time, r.Level, privacy.RedactString(r.Message), r.PC)
	nr.AddAttrs(attrs...)
	return h.inner.Handle(ctx, nr)
}

func (h *RedactingHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	out := make([]slog.Attr, 0, len(attrs))
	for _, a := range attrs {
		out = append(out, redactAttr(a))
	}
	return &RedactingHandler{inner: h.inner.WithAttrs(out)}
}

func (h *RedactingHandler) WithGroup(name string) slog.Handler {
	return &RedactingHandler{inner: h.inner.WithGroup(name)}
}

func redactAttr(a slog.Attr) slog.Attr {
	if isSensitiveKey(a.Key) {
		return slog.String(a.Key, redactedValue)
	}
	v := a.Value.Resolve()
	switch v.Kind() {
	case slog.KindString:
		return slog.String(a.Key, privacy.RedactString(v.String()))
	case slog.KindGroup:
		group := v.Group()
		out := make([]slog.Attr, 0, len(group))
		for _, ga := range group {
			out = append(out, redactAttr(ga))
		}
		return slog.Attr{Key: a.Key, Value: slog.GroupValue(out...)}
	case slog.KindAny:
		switch val := v.Any().(type) {
		case error:
			if val != nil {
				return slog.String(a.Key, privacy.RedactString(val.Error()))
			}
		case map[string]any:
			return slog.Any(a.Key, privacy.RedactMap(val))
		case fmt.Stringer:
			if val != nil {
				return slog.String(a.Key, privacy.RedactString(val.String()))
			}
		}
	}
	return slog.Attr{Key: a.Key, Value: v}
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
		strings.Contains(k, "mobile"),
		strings.Contains(k, "token"),
		strings.Contains(k, "password"),
		strings.Contains(k, "secret"),
		strings.Contains(k, "authorization"),
		strings.Contains(k, "cookie"),
		strings.Contains(k, "location"),
		strings.Contains(k, "signature"),
		strings.Contains(k, "api_key"),
		strings.Contains(k, "apikey"),
		strings.Contains(k, "session"):
		return true
	default:
		return false
	}
}

// ServiceName constants for logs, metrics, and traces.
const (
	ServiceCoreAPI       = "geo-core-api"
	ServiceIngestGateway = "geo-ingest-gateway"
	ServiceCamaraBridge  = "geo-camara-bridge"
)
