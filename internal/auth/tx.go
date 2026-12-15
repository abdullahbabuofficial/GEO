package auth

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"
	"sync"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type txCtxKey struct{}

type hookCtxKey struct{}

type commitHooks struct {
	mu   sync.Mutex
	fns  []func()
	done []func(committed bool)
}

// ContextWithCommitHooks attaches a list of callbacks that run only after the
// request transaction commits. Without this, AfterCommit runs immediately.
func ContextWithCommitHooks(ctx context.Context) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	if ctx.Value(hookCtxKey{}) != nil {
		return ctx
	}
	return context.WithValue(ctx, hookCtxKey{}, &commitHooks{})
}

// AfterCommit runs fn after the request transaction commits. If the request
// has no transaction, fn runs immediately.
func AfterCommit(ctx context.Context, fn func()) {
	if fn == nil {
		return
	}
	h, _ := ctx.Value(hookCtxKey{}).(*commitHooks)
	if h == nil {
		fn()
		return
	}
	h.mu.Lock()
	h.fns = append(h.fns, fn)
	h.mu.Unlock()
}

// RunAfterCommit runs callbacks registered with AfterCommit.
func RunAfterCommit(ctx context.Context) {
	h, _ := ctx.Value(hookCtxKey{}).(*commitHooks)
	if h == nil {
		return
	}
	h.mu.Lock()
	fns := h.fns
	h.fns = nil
	h.mu.Unlock()
	for _, fn := range fns {
		fn()
	}
}

// HasCommitHooks reports whether ctx will defer OnTxDone until RunTxDone.
func HasCommitHooks(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	_, ok := ctx.Value(hookCtxKey{}).(*commitHooks)
	return ok
}

// OnTxDone runs fn when the request transaction finishes. committed is false
// when the transaction rolls back. Without hooks, fn runs immediately as committed.
func OnTxDone(ctx context.Context, fn func(committed bool)) {
	if fn == nil {
		return
	}
	h, _ := ctx.Value(hookCtxKey{}).(*commitHooks)
	if h == nil {
		fn(true)
		return
	}
	h.mu.Lock()
	h.done = append(h.done, fn)
	h.mu.Unlock()
}

// RunTxDone runs callbacks registered with OnTxDone. It is safe to call once.
func RunTxDone(ctx context.Context, committed bool) {
	h, _ := ctx.Value(hookCtxKey{}).(*commitHooks)
	if h == nil {
		return
	}
	h.mu.Lock()
	fns := h.done
	h.done = nil
	h.mu.Unlock()
	for _, fn := range fns {
		fn(committed)
	}
}

// Querier is the subset of pgx used inside an owner-scoped transaction.
type Querier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// ContextWithTx stores the request transaction. Store methods and geofence
// writes reuse it so SET LOCAL app.current_owner_id applies to every statement.
func ContextWithTx(ctx context.Context, tx pgx.Tx) context.Context {
	if ctx == nil || tx == nil {
		return ctx
	}
	return context.WithValue(ctx, txCtxKey{}, tx)
}

// TxFromContext returns the request transaction, or nil.
func TxFromContext(ctx context.Context) pgx.Tx {
	if ctx == nil {
		return nil
	}
	tx, _ := ctx.Value(txCtxKey{}).(pgx.Tx)
	return tx
}

// ExecInOwnerTx runs fn in the request transaction when one is present, otherwise
// in a short transaction on pool. When ownerID is set it executes
// set_config('app.current_owner_id', ownerID, true), which is SET LOCAL.
func ExecInOwnerTx(ctx context.Context, pool *pgxpool.Pool, ownerID string, fn func(context.Context, Querier) error) error {
	if tx := TxFromContext(ctx); tx != nil {
		if err := ensureOwner(ctx, tx, ownerID); err != nil {
			return err
		}
		return mapDBErr(fn(ctx, tx))
	}
	if pool == nil {
		return ErrDBUnavailable
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return mapDBErr(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := ensureOwner(ctx, tx, ownerID); err != nil {
		return err
	}
	if err := fn(ctx, tx); err != nil {
		return mapDBErr(err)
	}
	return mapDBErr(tx.Commit(ctx))
}

// ensureOwner sets the transaction-local owner GUC. An empty ownerID leaves it
// unset (fail closed: policies match zero rows). A second, different owner in
// the same transaction is rejected.
func ensureOwner(ctx context.Context, q Querier, ownerID string) error {
	if ownerID == "" {
		return nil
	}
	if _, err := uuid.Parse(ownerID); err != nil {
		return fmt.Errorf("owner id: %w", err)
	}
	var current string
	if err := q.QueryRow(ctx, `SELECT COALESCE(current_setting('app.current_owner_id', true), '')`).Scan(&current); err != nil {
		return mapDBErr(err)
	}
	if current != "" && current != ownerID {
		return ErrUnauthorized
	}
	if current == ownerID {
		return nil
	}
	_, err := q.Exec(ctx, `SELECT set_config('app.current_owner_id', $1, true)`, ownerID)
	return mapDBErr(err)
}

func mapDBErr(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, ErrNotFound) || errors.Is(err, ErrAlreadySetup) || errors.Is(err, ErrInvalidRecovery) ||
		errors.Is(err, ErrDBUnavailable) || errors.Is(err, ErrCeremonyExpired) || errors.Is(err, ErrUnauthorized) ||
		errors.Is(err, ErrInvalidEnrollment) || errors.Is(err, ErrDeviceRevoked) || errors.Is(err, ErrConflict) {
		return err
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if isUnavailable(err) {
		// Do not attach the driver error: it can contain the DSN.
		return fmt.Errorf("%w: database unavailable", ErrDBUnavailable)
	}
	return err
}

func isUnavailable(err error) bool {
	var netErr net.Error
	if errors.As(err, &netErr) {
		return true
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "08000", "08001", "08003", "08004", "08006", "08007", "53300", "57P01", "57P02", "57P03", "57P05":
			return true
		}
	}
	msg := strings.ToLower(err.Error())
	for _, part := range []string{
		"connection refused",
		"connection reset",
		"broken pipe",
		"conn closed",
		"closed pool",
		"failed to connect",
		"dial tcp",
		"i/o timeout",
	} {
		if strings.Contains(msg, part) {
			return true
		}
	}
	return false
}
