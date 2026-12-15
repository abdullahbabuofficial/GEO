package auth_test

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/abdullahbabuofficial/GEO/internal/auth"
	"github.com/stretchr/testify/require"
)

func TestSaveCredentialSignCountIsMonotonic(t *testing.T) {
	ctx := context.Background()
	store := auth.NewMemoryStore()
	cred := auth.Credential{ID: "cred-1", CredentialID: []byte("abc"), SignCount: 0}
	require.NoError(t, store.SaveCredential(ctx, cred))

	cred.SignCount = 0
	require.NoError(t, store.SaveCredential(ctx, cred))

	cred.SignCount = 1
	require.NoError(t, store.SaveCredential(ctx, cred))

	stale := cred
	stale.SignCount = 1
	require.ErrorIs(t, store.SaveCredential(ctx, stale), auth.ErrUnauthorized)
	back := cred
	back.SignCount = 0
	require.ErrorIs(t, store.SaveCredential(ctx, back), auth.ErrUnauthorized)

	got, err := store.GetCredentialByCredentialID(ctx, []byte("abc"))
	require.NoError(t, err)
	require.Equal(t, uint32(1), got.SignCount)

	var wg sync.WaitGroup
	start := make(chan struct{})
	errs := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			next := cred
			next.SignCount = 2
			errs <- store.SaveCredential(ctx, next)
		}()
	}
	close(start)
	wg.Wait()
	close(errs)
	var okN, denyN int
	for err := range errs {
		if err == nil {
			okN++
			continue
		}
		require.ErrorIs(t, err, auth.ErrUnauthorized)
		denyN++
	}
	require.Equal(t, 1, okN)
	require.Equal(t, 1, denyN)
	got, err = store.GetCredentialByCredentialID(ctx, []byte("abc"))
	require.NoError(t, err)
	require.Equal(t, uint32(2), got.SignCount)
}

func TestCeremonyExpiryIsPrunedAndCapped(t *testing.T) {
	ctx := context.Background()
	store := auth.NewMemoryStore()
	require.NoError(t, store.SaveCeremony(ctx, auth.Ceremony{
		ID:        "expired",
		ExpiresAt: time.Now().UTC().Add(-time.Minute),
		Challenge: []byte{1},
	}))
	require.NoError(t, store.SaveCeremony(ctx, auth.Ceremony{
		ID:        "live",
		ExpiresAt: time.Now().UTC().Add(time.Minute),
		Challenge: []byte{2},
	}))
	_, err := store.TakeCeremony(ctx, "expired")
	require.ErrorIs(t, err, auth.ErrCeremonyExpired)
	got, err := store.TakeCeremony(ctx, "live")
	require.NoError(t, err)
	require.Equal(t, "live", got.ID)

	base := time.Now().UTC().Add(time.Minute)
	for i := 0; i < 48; i++ {
		require.NoError(t, store.SaveCeremony(ctx, auth.Ceremony{
			ID:        fmt.Sprintf("live-%d", i),
			Kind:      auth.CeremonyLogin,
			ExpiresAt: base.Add(time.Duration(i) * time.Second),
			Challenge: []byte{byte(i)},
		}))
	}
	err = store.SaveCeremony(ctx, auth.Ceremony{
		ID:        "one-too-many",
		Kind:      auth.CeremonyLogin,
		ExpiresAt: time.Now().UTC().Add(2 * time.Minute),
	})
	require.ErrorIs(t, err, auth.ErrTooManyCeremonies)
	got, err = store.TakeCeremony(ctx, "live-0")
	require.NoError(t, err)
	require.Equal(t, "live-0", got.ID)
}

func TestFloodFromOneIPDoesNotEvictAnother(t *testing.T) {
	ctx := context.Background()
	store := auth.NewMemoryStore()
	exp := time.Now().UTC().Add(time.Minute)
	require.NoError(t, store.SaveCeremony(ctx, auth.Ceremony{
		ID: "owner", Kind: auth.CeremonyLogin, ClientIP: "203.0.113.10", ExpiresAt: exp, Challenge: []byte{1},
	}))
	var denied bool
	for i := 0; i < 20; i++ {
		err := store.SaveCeremony(ctx, auth.Ceremony{
			ID:        fmt.Sprintf("flood-%d", i),
			Kind:      auth.CeremonyLogin,
			ClientIP:  "203.0.113.20",
			ExpiresAt: exp,
			Challenge: []byte{2},
		})
		if err != nil {
			require.ErrorIs(t, err, auth.ErrTooManyCeremonies)
			denied = true
		}
	}
	require.True(t, denied)
	got, err := store.TakeCeremony(ctx, "owner")
	require.NoError(t, err)
	require.Equal(t, "owner", got.ID)
}

func TestAnonymousFloodDoesNotTouchAuthenticatedCeremony(t *testing.T) {
	ctx := context.Background()
	store := auth.NewMemoryStore()
	exp := time.Now().UTC().Add(time.Minute)
	require.NoError(t, store.SaveCeremony(ctx, auth.Ceremony{
		ID: "step", Kind: auth.CeremonyStepUp, Authenticated: true, ClientIP: "203.0.113.10", ExpiresAt: exp, Challenge: []byte{1},
	}))
	for i := 0; i < 30; i++ {
		_ = store.SaveCeremony(ctx, auth.Ceremony{
			ID:        fmt.Sprintf("anon-%d", i),
			Kind:      auth.CeremonyBootstrap,
			ClientIP:  "203.0.113.99",
			ExpiresAt: exp,
			Challenge: []byte{9},
		})
	}
	got, err := store.TakeCeremony(ctx, "step")
	require.NoError(t, err)
	require.Equal(t, auth.CeremonyStepUp, got.Kind)

	require.NoError(t, store.SaveCeremony(ctx, auth.Ceremony{
		ID: "reg", Kind: auth.CeremonyRegister, Authenticated: true, ClientIP: "203.0.113.10", ExpiresAt: exp, Challenge: []byte{3},
	}))
	reg, err := store.TakeCeremony(ctx, "reg")
	require.NoError(t, err)
	require.Equal(t, auth.CeremonyRegister, reg.Kind)
}
