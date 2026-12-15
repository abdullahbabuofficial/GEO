package auth

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestOpenStoreEmptyUsesMemory(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	store, pool, err := OpenStore(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if pool != nil {
		t.Fatal("pool")
	}
	if _, ok := store.(*MemoryStore); !ok {
		t.Fatalf("got %T", store)
	}
}

func TestOpenStorePingFailureDoesNotUseMemory(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://geo_app:secret@127.0.0.1:1/geo_sentinel?sslmode=disable&connect_timeout=1")
	store, pool, err := OpenStore(context.Background())
	if pool != nil {
		pool.Close()
		t.Fatal("pool returned")
	}
	if _, ok := store.(*MemoryStore); ok {
		t.Fatal("memory fallback used")
	}
	if store != nil {
		t.Fatalf("store %T", store)
	}
	if !errors.Is(err, ErrDBUnavailable) {
		t.Fatalf("err %v", err)
	}
	if strings.Contains(err.Error(), "secret") {
		t.Fatalf("dsn leaked: %s", err)
	}
}

func TestUnavailableStoreIsNotMemory(t *testing.T) {
	s := NewUnavailableStore(ErrDBUnavailable)
	if _, ok := any(s).(Store); !ok {
		t.Fatal("not a store")
	}
	if _, err := s.GetSetupState(context.Background()); !errors.Is(err, ErrDBUnavailable) {
		t.Fatal(err)
	}
	if err := s.MarkSetupCompleted(context.Background(), time.Now()); !errors.Is(err, ErrDBUnavailable) {
		t.Fatal(err)
	}
	if _, err := s.TakeCeremony(context.Background(), "x"); !errors.Is(err, ErrDBUnavailable) {
		t.Fatal(err)
	}
}

func TestEnrollmentStateMapping(t *testing.T) {
	if toEnrollmentState(DeviceActive) != "enrolled" || fromEnrollmentState("enrolled") != DeviceActive {
		t.Fatal("active")
	}
	if toEnrollmentState(DevicePending) != "pending" || fromEnrollmentState("pending") != DevicePending {
		t.Fatal("pending")
	}
	if toEnrollmentState(DeviceRevoked) != "revoked" || fromEnrollmentState("revoked") != DeviceRevoked {
		t.Fatal("revoked")
	}
	if toEnrollmentState("expired") != "expired" {
		t.Fatal("expired")
	}
}
