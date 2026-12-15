package auth

import (
	"context"
	"fmt"
	"testing"
	"time"
)

// A flood of client addresses that never store a ceremony must not grow the
// rate map. Entries are also capped while ceremonies are created and consumed.
func TestCeremonyRateMapStaysBounded(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	exp := time.Now().UTC().Add(time.Minute)
	for i := 0; i < maxAnonymousCeremonies; i++ {
		ip := fmt.Sprintf("198.51.100.%d", (i%6)+1)
		err := store.SaveCeremony(ctx, Ceremony{
			ID:        fmt.Sprintf("held-%d", i),
			Kind:      CeremonyLogin,
			ClientIP:  ip,
			ExpiresAt: exp,
			Challenge: []byte{byte(i)},
		})
		if err != nil {
			t.Fatalf("seed %d %s: %v", i, ip, err)
		}
	}
	seeded := len(store.ceremonyRates)
	for i := 0; i < 2000; i++ {
		err := store.SaveCeremony(ctx, Ceremony{
			ID:        fmt.Sprintf("reject-%d", i),
			Kind:      CeremonyLogin,
			ClientIP:  fmt.Sprintf("203.0.113.%d.%d", i/250, i%250),
			ExpiresAt: exp,
			Challenge: []byte{9},
		})
		if err != ErrTooManyCeremonies {
			t.Fatalf("rejected flood %d: %v", i, err)
		}
	}
	if got := len(store.ceremonyRates); got != seeded {
		t.Fatalf("rejected flood grew rate map from %d to %d", seeded, got)
	}

	// Consuming ceremonies frees the outstanding cap. Unique source addresses
	// can then create again; the map still has to stay capped.
	for i := 0; i < maxAnonymousCeremonies; i++ {
		if _, err := store.TakeCeremony(ctx, fmt.Sprintf("held-%d", i)); err != nil {
			t.Fatalf("take held-%d: %v", i, err)
		}
	}
	for i := 0; i < 400; i++ {
		id := fmt.Sprintf("spin-%d", i)
		err := store.SaveCeremony(ctx, Ceremony{
			ID:        id,
			Kind:      CeremonyLogin,
			ClientIP:  fmt.Sprintf("192.0.2.%d", i),
			ExpiresAt: exp,
			Challenge: []byte{3},
		})
		if err != nil {
			t.Fatalf("spin %d: %v", i, err)
		}
		if _, err := store.TakeCeremony(ctx, id); err != nil {
			t.Fatalf("take spin %d: %v", i, err)
		}
	}
	if got := len(store.ceremonyRates); got > maxCeremonyRateKeys {
		t.Fatalf("rate map %d exceeds cap %d", got, maxCeremonyRateKeys)
	}
}
