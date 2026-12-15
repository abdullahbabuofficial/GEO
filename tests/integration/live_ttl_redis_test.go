//go:build live_redis

package integration

import "testing"

// TestLiveRedisRequired fails closed when REDIS_URL is missing under -tags=live_redis.
func TestLiveRedisRequired(t *testing.T) {
	if testing.Short() {
		t.Skip("short")
	}
	TestLiveLocationTTLContract(t)
}
