package auth

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type txCtxKey struct{}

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

// WithoutTx returns a context that will not reuse a request transaction.
// Callers that must commit before updating process memory use it.
func WithoutTx(ctx context.Context) context.Context {
	if ctx == nil {
		return context.Background()
	}
	return context.WithValue(ctx, txCtxKey{}, pgx.Tx(nil))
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
