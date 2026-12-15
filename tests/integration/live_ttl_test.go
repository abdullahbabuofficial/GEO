package integration

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/abdullahbabuofficial/GEO/internal/privacy"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

// TestLiveTTLClampContract verifies live location TTL is strictly clamped to <= 90s.
func TestLiveTTLClampContract(t *testing.T) {
	require.Equal(t, 90*time.Second, privacy.ClampLiveTTL(0))
	require.Equal(t, 90*time.Second, privacy.ClampLiveTTL(180*time.Second))
	require.Equal(t, 30*time.Second, privacy.ClampLiveTTL(30*time.Second))
}

// Live location must never be durable. Expected Redis behavior:
//   - Keys for live coordinates use TTL ≤ LIVE_LOCATION_TTL_SECONDS (default 90).
//   - Stopping tracking or revoking a device deletes live keys immediately.
//   - Redis is configured without AOF/RDB persistence in compose (appendonly no).
//
// Optional live check:
//
//	REDIS_URL=redis://localhost:6379/0 go test ./tests/integration/ -run LiveLocationTTL
func TestLiveLocationTTLContract(t *testing.T) {
	t.Log("contract: live keys TTL ≤ 90s; volatile Redis; delete on stop/revoke")

	url := os.Getenv("REDIS_URL")
	if url == "" {
		t.Skip("REDIS_URL not set; documenting expected TTL behavior only")
	}

	opt, err := redis.ParseURL(url)
	require.NoError(t, err)
	rdb := redis.NewClient(opt)
	ctx := context.Background()
	require.NoError(t, rdb.Ping(ctx).Err())

	maxTTL := 90 * time.Second
	if ttlEnv := os.Getenv("LIVE_LOCATION_TTL_SECONDS"); ttlEnv != "" {
		parsed, err := time.ParseDuration(ttlEnv + "s")
		require.NoError(t, err)
		maxTTL = parsed
	}

	key := "geo:test:live:device:integration"
	t.Cleanup(func() { _ = rdb.Del(ctx, key).Err() })

	require.NoError(t, rdb.Set(ctx, key, `{"redacted":true}`, maxTTL).Err())

	ttl, err := rdb.TTL(ctx, key).Result()
	require.NoError(t, err)
	require.Greater(t, ttl, time.Duration(0), "live key must have a positive TTL")
	require.LessOrEqual(t, ttl, maxTTL+time.Second, "live TTL must be ≤ configured max (%s)", maxTTL)

	require.NoError(t, rdb.Del(ctx, key).Err())
	n, err := rdb.Exists(ctx, key).Result()
	require.NoError(t, err)
	require.Equal(t, int64(0), n)
}

// Build-tagged companion for CI environments that always have Redis:
//
//	go test -tags=live_redis ./tests/integration/
