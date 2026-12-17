package handlers

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/abdullahbabuofficial/GEO/internal/auth"
	"github.com/jackc/pgx/v5"
)

func TestDuplicateCredentialErrTxCommitRollbackIs409(t *testing.T) {
	err := fmt.Errorf("%w: %w", auth.ErrConflict, pgx.ErrTxCommitRollback)
	if !errors.Is(err, auth.ErrConflict) || !errors.Is(err, pgx.ErrTxCommitRollback) {
		t.Fatalf("wrapped error lost a sentinel: %v", err)
	}
	rr := httptest.NewRecorder()
	writeError(rr, err)
	if rr.Code != http.StatusConflict {
		t.Fatalf("status %d body %s, want 409", rr.Code, rr.Body.String())
	}
	if rr.Code == http.StatusServiceUnavailable {
		t.Fatalf("duplicate credential became 503: %s", rr.Body.String())
	}
	body := rr.Body.String()
	if !strings.Contains(body, "conflict") || !strings.Contains(body, "duplicate_credential") {
		t.Fatalf("body %s", body)
	}
}
