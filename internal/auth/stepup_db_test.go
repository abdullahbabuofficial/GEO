package auth

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type stepUpLookupStore struct {
	*MemoryStore
	sessionErr error
}

func (s stepUpLookupStore) GetSessionByID(ctx context.Context, id string) (*Session, error) {
	if s.sessionErr != nil {
		return nil, s.sessionErr
	}
	return s.MemoryStore.GetSessionByID(ctx, id)
}

func TestFinishLoginStepUpDatabaseOutageIsUnavailable(t *testing.T) {
	ctx := context.Background()
	base := NewMemoryStore()
	const ownerID = "00000000-0000-4000-8000-0000000000ab"
	require.NoError(t, base.CreateSession(ctx, Session{
		ID:        "sess-step",
		OwnerID:   ownerID,
		ExpiresAt: time.Now().UTC().Add(time.Hour),
	}))

	saveStepUp := func(id string) {
		t.Helper()
		require.NoError(t, base.SaveCeremony(ctx, Ceremony{
			ID:        id,
			Kind:      CeremonyStepUp,
			OwnerID:   ownerID,
			StepUp:    true,
			ExpiresAt: time.Now().UTC().Add(time.Minute),
			Challenge: []byte("challenge"),
		}))
	}

	svcFor := func(store Store) *Service {
		return &Service{
			Store:       store,
			RPID:        "localhost",
			RPOrigins:   []string{"http://localhost"},
			SessionTTL:  time.Hour,
			StepUpTTL:   time.Minute,
			CeremonyTTL: time.Minute,
		}
	}

	saveStepUp("cer-down")
	down := stepUpLookupStore{
		MemoryStore: base,
		sessionErr:  fmt.Errorf("session lookup: %w", errors.New("dial tcp 127.0.0.1:5432: connect: connection refused")),
	}
	_, err := svcFor(down).FinishLogin(ctx, FinishLoginRequest{
		CeremonyID: "cer-down",
		SessionID:  "sess-step",
		Assertion:  []byte("not-an-assertion"),
	})
	require.ErrorIs(t, err, ErrDBUnavailable)
	require.NotErrorIs(t, err, ErrInvalidSession)
	require.NotErrorIs(t, err, ErrUnauthorized)

	saveStepUp("cer-missing")
	missing := stepUpLookupStore{MemoryStore: base, sessionErr: ErrNotFound}
	_, err = svcFor(missing).FinishLogin(ctx, FinishLoginRequest{
		CeremonyID: "cer-missing",
		SessionID:  "sess-step",
		Assertion:  []byte("not-an-assertion"),
	})
	require.ErrorIs(t, err, ErrInvalidSession)
	require.NotErrorIs(t, err, ErrDBUnavailable)
}
