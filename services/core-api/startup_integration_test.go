//go:build integration

package main

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestStartupExitsOnSuperuserURL(t *testing.T) {
	dsn := os.Getenv("GEO_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("GEO_TEST_DATABASE_URL required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "go", "run", ".")
	cmd.Env = append(os.Environ(),
		"DATABASE_URL="+dsn,
		"CORE_API_ADDR=127.0.0.1:18099",
		"GEO_ENV=development",
	)
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("process exited 0: %s", out)
	}
	if ctx.Err() != nil {
		t.Fatalf("still listening after timeout: %s", out)
	}
	if !strings.Contains(string(out), "refusing to start") {
		t.Fatalf("exit without refuse: %v %s", err, out)
	}
}
