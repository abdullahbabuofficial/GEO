package auth

import (
	"context"
	"testing"
	"time"
)

func TestStartupProbeContextBoundsBackground(t *testing.T) {
	ctx, cancel := startupProbeContext(context.Background())
	defer cancel()
	deadline, ok := ctx.Deadline()
	if !ok {
		t.Fatal("schema and role checks need a deadline")
	}
	remaining := time.Until(deadline)
	if remaining > startupProbeTimeout+time.Second || remaining < startupProbeTimeout-time.Second {
		t.Fatalf("probe deadline %s, want about %s", remaining, startupProbeTimeout)
	}
}

func TestStartupProbeContextKeepsCancelledParent(t *testing.T) {
	parent, cancel := context.WithCancel(context.Background())
	cancel()
	ctx, stop := startupProbeContext(parent)
	defer stop()
	if ctx.Err() == nil {
		t.Fatal("a cancelled caller must not leave startup probes running")
	}
}
