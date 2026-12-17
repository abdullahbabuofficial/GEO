package integration

import (
	"os"
	"regexp"
	"testing"
)

// The soak ingest container and scripts/soak.sh must share one TTL cap.
// Comparing against .env LIVE_LOCATION_TTL_SECONDS (usually 90) lets a 90s
// write pass, and a 3s key can expire during an extra redis round trip.
func TestSoakLiveTTLIsSharedAndCheckedImmediately(t *testing.T) {
	compose, err := os.ReadFile("../../infrastructure/docker/docker-compose.soak.yml")
	if err != nil {
		t.Fatal(err)
	}
	script, err := os.ReadFile("../../scripts/soak.sh")
	if err != nil {
		t.Fatal(err)
	}
	composeText := string(compose)
	scriptText := string(script)

	if !regexp.MustCompile(`LIVE_LOCATION_TTL_SECONDS:\s*\$\{SOAK_LIVE_TTL_SECONDS:-15\}`).MatchString(composeText) {
		t.Fatalf("soak compose must set LIVE_LOCATION_TTL_SECONDS from SOAK_LIVE_TTL_SECONDS default 15, got:\n%s", composeText)
	}
	if !regexp.MustCompile(`SOAK_LIVE_TTL_SECONDS="\$\{SOAK_LIVE_TTL_SECONDS:-15\}"`).MatchString(scriptText) {
		t.Fatal("soak.sh must default SOAK_LIVE_TTL_SECONDS to 15")
	}
	if regexp.MustCompile(`MAX_TTL="\$\{LIVE_LOCATION_TTL_SECONDS:-90\}"`).MatchString(scriptText) {
		t.Fatal("soak.sh must not cap the live key with the host LIVE_LOCATION_TTL_SECONDS default of 90")
	}
	ackFail := regexp.MustCompile(`expected ingest ack ok=true`).FindStringIndex(scriptText)
	ttlPos := regexp.MustCompile(`redis_cli TTL`).FindStringIndex(scriptText)
	if ackFail == nil || ttlPos == nil || ackFail[0] > ttlPos[0] {
		t.Fatal("soak.sh must reject a failed ingest ack before reading Redis TTL or device_id")
	}
	adminPos := regexp.MustCompile(`camara-bridge simulated`).FindStringIndex(scriptText)
	pingPos := regexp.MustCompile(`redis_cli PING`).FindStringIndex(scriptText)
	if ttlPos == nil || adminPos == nil {
		t.Fatal("soak.sh missing TTL read or admin check")
	}
	if ttlPos[0] > adminPos[0] {
		t.Fatal("TTL must be read before later soak steps")
	}
	if pingPos != nil && pingPos[0] < ttlPos[0] {
		t.Fatal("do not PING Redis before the live TTL read; that extra round trip can expire a short key")
	}
}
