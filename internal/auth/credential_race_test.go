package auth

import (
	"bytes"
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestSaveCredentialDoesNotOverwriteExistingKey(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	owner := uuid.NewString()
	credID := []byte("same-credential-id")
	original := Credential{
		ID:           uuid.NewString(),
		OwnerID:      owner,
		CredentialID: credID,
		PublicKey:    []byte("original-public-key"),
		SignCount:    4,
		CreatedAt:    time.Now().UTC(),
	}
	if err := store.SaveCredential(ctx, original); err != nil {
		t.Fatal(err)
	}
	dup := original
	dup.ID = uuid.NewString()
	dup.PublicKey = []byte("replaced-public-key")
	dup.SignCount = 0
	err := store.SaveCredential(ctx, dup)
	if !errors.Is(err, ErrConflict) {
		t.Fatalf("duplicate credential: %v", err)
	}
	got, err := store.GetCredentialByCredentialID(ctx, credID)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got.PublicKey, original.PublicKey) || got.SignCount != original.SignCount {
		t.Fatalf("existing key was overwritten: %+v", got)
	}
}

func TestConcurrentSignCountDoesNotRegress(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryStore()
	owner := uuid.NewString()
	credID := []byte("race-credential")
	if err := store.SaveCredential(ctx, Credential{
		ID: uuid.NewString(), OwnerID: owner, CredentialID: credID, PublicKey: []byte("pk"), CreatedAt: time.Now().UTC(),
	}); err != nil {
		t.Fatal(err)
	}
	const n = 32
	var wg sync.WaitGroup
	for i := 1; i <= n; i++ {
		wg.Add(1)
		go func(v uint32) {
			defer wg.Done()
			_ = store.UpdateCredentialSignCount(ctx, owner, credID, v, time.Now().UTC())
		}(uint32(i))
	}
	wg.Wait()
	got, err := store.GetCredentialByCredentialID(ctx, credID)
	if err != nil {
		t.Fatal(err)
	}
	if got.SignCount != n {
		t.Fatalf("sign count %d, want %d (a later lower write won)", got.SignCount, n)
	}
	if err := store.UpdateCredentialSignCount(ctx, owner, credID, n-1, time.Now().UTC()); !errors.Is(err, ErrUnauthorized) {
		t.Fatalf("lower sign count: %v", err)
	}
	got, err = store.GetCredentialByCredentialID(ctx, credID)
	if err != nil || got.SignCount != n {
		t.Fatalf("after rejected write: %+v %v", got, err)
	}
}

func TestLookupAuthErrMapsDatabaseFailureToUnavailable(t *testing.T) {
	if got := lookupAuthErr(ErrNotFound); !errors.Is(got, ErrUnauthorized) {
		t.Fatalf("not found: %v", got)
	}
	if got := lookupAuthErr(ErrDBUnavailable); !errors.Is(got, ErrDBUnavailable) {
		t.Fatalf("unavailable: %v", got)
	}
	if got := lookupAuthErr(errors.New("closed pool")); !errors.Is(got, ErrDBUnavailable) || errors.Is(got, ErrUnauthorized) {
		t.Fatalf("closed pool: %v", got)
	}
}
