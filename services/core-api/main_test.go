package main

import (
	"errors"
	"fmt"
	"testing"

	"github.com/abdullahbabuofficial/GEO/internal/auth"
)

func TestRefuseToStartOnlyForBypassRole(t *testing.T) {
	bypass := fmt.Errorf("%w: %w", auth.ErrDBUnavailable, auth.ErrRoleBypassesRLS)
	if !refuseToStart(bypass) {
		t.Fatal("superuser or BYPASSRLS must refuse startup")
	}
	if refuseToStart(auth.ErrDBUnavailable) {
		t.Fatal("a database outage must not be classified as a role bypass")
	}
	if refuseToStart(errors.New("schema missing")) {
		t.Fatal("unrelated error")
	}
}
