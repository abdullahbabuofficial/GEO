package middleware

import (
	"bytes"
	"context"
	"errors"
	"log"
	"net/http"
	"time"

	"github.com/abdullahbabuofficial/GEO/internal/auth"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// OwnerTransaction opens one transaction for the request and sets
// app.current_owner_id (SET LOCAL via set_config is_local=true) when a session
// is already on the context. The handler's response is held until that
// transaction commits, so a client never sees success for a rolled-back write.
// /healthz, /readyz, and CORS preflight do not take a transaction.
// If the pool cannot begin a transaction the response is 503.
func OwnerTransaction(pool *pgxpool.Pool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if pool == nil || r.URL.Path == "/healthz" || r.URL.Path == "/readyz" || r.Method == http.MethodOptions {
				next.ServeHTTP(w, r)
				return
			}
			tx, err := pool.Begin(r.Context())
			if err != nil {
				log.Printf("request transaction: database unavailable")
				writeServiceUnavailable(w)
				return
			}
			committed := false
			var ctx context.Context
			defer func() {
				if rec := recover(); rec != nil {
					auth.RunTxDone(ctx, false)
					rb, cancel := context.WithTimeout(context.Background(), 2*time.Second)
					_ = tx.Rollback(rb)
					cancel()
					panic(rec)
				}
				if !committed {
					rb, cancel := context.WithTimeout(context.Background(), 2*time.Second)
					_ = tx.Rollback(rb)
					cancel()
				}
			}()
			if sess := SessionFrom(r.Context()); sess != nil && sess.OwnerID != "" {
				if _, err := uuid.Parse(sess.OwnerID); err != nil {
					writeServiceUnavailable(w)
					return
				}
				if _, err := tx.Exec(r.Context(), `SELECT set_config('app.current_owner_id', $1, true)`, sess.OwnerID); err != nil {
					log.Printf("request transaction: set owner failed")
					writeServiceUnavailable(w)
					return
				}
			}
			cw := &captureWriter{header: make(http.Header)}
			ctx = auth.ContextWithCommitHooks(auth.ContextWithTx(r.Context(), tx))
			next.ServeHTTP(cw, r.WithContext(ctx))
			if cw.status >= 500 {
				auth.RunTxDone(ctx, false)
				cw.flush(w)
				return
			}
			cctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			err = tx.Commit(cctx)
			cancel()
			if err != nil {
				// pgx turns COMMIT of an aborted transaction into
				// ErrTxCommitRollback (the server tag is ROLLBACK), not 25P02.
				// A duplicate credential is that case: keep the handler's 409.
				// A 2xx whose commit rolled back must not be flushed.
				if transactionAborted(err) && cw.status >= 400 && cw.status < 500 {
					auth.RunTxDone(ctx, false)
					cw.flush(w)
					return
				}
				log.Printf("request transaction: commit failed")
				auth.RunTxDone(ctx, false)
				writeServiceUnavailable(w)
				return
			}
			committed = true
			auth.RunAfterCommit(ctx)
			auth.RunTxDone(ctx, true)
			cw.flush(w)
		})
	}
}

func transactionAborted(err error) bool {
	if errors.Is(err, pgx.ErrTxCommitRollback) {
		return true
	}
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "25P02"
}

func writeServiceUnavailable(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusServiceUnavailable)
	_, _ = w.Write([]byte(`{"error":{"code":"service_unavailable","message":"database_unavailable"}}`))
}

// captureWriter records the handler response until the request transaction commits.
type captureWriter struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (c *captureWriter) Header() http.Header { return c.header }

func (c *captureWriter) WriteHeader(code int) {
	if c.status == 0 {
		c.status = code
	}
}

func (c *captureWriter) Write(b []byte) (int, error) {
	if c.status == 0 {
		c.status = http.StatusOK
	}
	return c.body.Write(b)
}

func (c *captureWriter) flush(w http.ResponseWriter) {
	dst := w.Header()
	for k, vals := range c.header {
		for _, v := range vals {
			dst.Add(k, v)
		}
	}
	code := c.status
	if code == 0 {
		code = http.StatusOK
	}
	w.WriteHeader(code)
	if c.body.Len() > 0 {
		_, _ = w.Write(c.body.Bytes())
	}
}
