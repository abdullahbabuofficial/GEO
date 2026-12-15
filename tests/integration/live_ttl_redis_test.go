//go:build live_redis

package integration

import (
	"os"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestLiveRedisRequired fails closed when REDIS_URL is missing under -tags=live_redis.
func TestLiveRedisRequired(t *testing.T) {
	if testing.Short() {
		t.Skip("short")
	}
	require.NotEmpty(t, os.Getenv("REDIS_URL"), "REDIS_URL is required under -tags=live_redis")
	TestLiveLocationTTLContract(t)
}
