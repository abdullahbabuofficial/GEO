package observability

import (
	"bytes"
	"context"
	"log/slog"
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
