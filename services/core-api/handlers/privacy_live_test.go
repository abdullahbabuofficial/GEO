package handlers_test

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/abdullahbabuofficial/GEO/internal/auth"
	"github.com/abdullahbabuofficial/GEO/services/core-api/handlers"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

func TestLiveAPILabelsSimulatedAndExpires(t *testing.T) {
	rawURL := os.Getenv("REDIS_URL")
	if rawURL == "" {
		t.Skip("REDIS_URL required")
	}
	opt, err := redis.ParseURL(rawURL)
	require.NoError(t, err)
	rdb := redis.NewClient(opt)
	ctx := context.Background()
	require.NoError(t, rdb.Ping(ctx).Err())

	api, svc, h := testAPI(t)
	api.Redis = rdb
	api.LiveTTL = 90 * time.Second

	boot := doJSON(t, h, http.MethodPost, "/api/v1/auth/setup", map[string]any{
		"bootstrap_token": "bootstrap-secret-test",
		"display_name":    "Owner",
	}, nil)
	cookie := sessionCookie(boot)
	require.NotNil(t, cookie)
	sess, err := svc.ResolveSession(ctx, cookie.Value)
	require.NoError(t, err)

	dev := auth.Device{
		ID:        "dev-sim",
		OwnerID:   sess.OwnerID,
		Label:     "Sim",
		Platform:  "web",
		Status:    auth.DeviceActive,
		CreatedAt: time.Now().UTC(),
	}
	require.NoError(t, svc.Store.CreateDevice(ctx, dev))

	key := "live:device:dev-sim"
	payload := `{"device_id":"dev-sim","lat":1.5,"lon":2.5,"updated_at":"` + time.Now().UTC().Format(time.RFC3339Nano) + `","simulated":true,"data_label":"simulated"}`
	require.NoError(t, rdb.Set(ctx, key, payload, 90*time.Second).Err())
	t.Cleanup(func() { _ = rdb.Del(ctx, key).Err() })

	ttl, err := rdb.TTL(ctx, key).Result()
	require.NoError(t, err)
	require.Greater(t, ttl, time.Duration(0))
	require.LessOrEqual(t, ttl, 90*time.Second)

	rr := doJSON(t, h, http.MethodGet, "/api/v1/locations/live", nil, []*http.Cookie{cookie})
	require.Equal(t, http.StatusOK, rr.Code)
	require.Equal(t, "no-store", rr.Header().Get("Cache-Control"))
	var body struct {
		Points []handlers.LiveLocationPoint `json:"points"`
	}
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &body))
	require.Len(t, body.Points, 1)
	require.True(t, body.Points[0].Simulated)
	require.Equal(t, "simulated", body.Points[0].DataLabel)
}

func TestTripPointsEmptyUntilRecording(t *testing.T) {
	_, svc, h := testAPI(t)
	boot := doJSON(t, h, http.MethodPost, "/api/v1/auth/setup", map[string]any{
		"bootstrap_token": "bootstrap-secret-test",
		"display_name":    "Owner",
	}, nil)
	cookie := sessionCookie(boot)
	sess, err := svc.ResolveSession(context.Background(), cookie.Value)
	require.NoError(t, err)
	require.NoError(t, svc.Store.CreateDevice(context.Background(), auth.Device{
		ID: "dev-norec", OwnerID: sess.OwnerID, Label: "D", Platform: "web", Status: auth.DeviceActive,
		CreatedAt: time.Now().UTC(),
	}))
	// Live start without record must not create a trip.
	rr := doJSON(t, h, http.MethodPost, "/api/v1/sessions/start", map[string]any{
		"device_id": "dev-norec",
		"record":    false,
	}, []*http.Cookie{cookie})
	require.Equal(t, http.StatusOK, rr.Code)
	var ts map[string]any
	require.NoError(t, json.Unmarshal(rr.Body.Bytes(), &ts))
	require.Equal(t, false, ts["recording"])
	_, hasTrip := ts["trip_id"]
	require.False(t, hasTrip)

	list := doJSON(t, h, http.MethodGet, "/api/v1/trips", nil, []*http.Cookie{cookie})
	require.Equal(t, http.StatusOK, list.Code)
	var trips struct {
		Trips []any `json:"trips"`
	}
	require.NoError(t, json.Unmarshal(list.Body.Bytes(), &trips))
	require.Empty(t, trips.Trips)
}
