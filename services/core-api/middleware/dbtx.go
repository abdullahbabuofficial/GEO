package middleware

import (
	"context"
	"log"
	"net/http"
	"time"

	"github.com/abdullahbabuofficial/GEO/internal/auth"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// OwnerTransaction opens one transaction for the request and sets
// app.current_owner_id (SET LOCAL via set_config is_local=true) when a session
// is already on the context. /healthz and /readyz do not take a transaction.
// If the pool cannot begin a transaction the response is 503.
func OwnerTransaction(pool *pgxpool.Pool) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if pool == nil || r.URL.Path == "/healthz" || r.URL.Path == "/readyz" {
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
			defer func() {
				if rec := recover(); rec != nil {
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
			sw := &statusWriter{ResponseWriter: w}
			ctx := auth.ContextWithTx(r.Context(), tx)
			next.ServeHTTP(sw, r.WithContext(ctx))
			if sw.status >= 500 {
				return
			}
			cctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			err = tx.Commit(cctx)
			cancel()
			if err != nil {
				log.Printf("request transaction: commit failed")
				return
			}
			committed = true
		})
	}
}

func writeServiceUnavailable(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusServiceUnavailable)
	_, _ = w.Write([]byte(`{"error":{"code":"service_unavailable","message":"database_unavailable"}}`))
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (s *statusWriter) WriteHeader(code int) {
	if s.status == 0 {
		s.status = code
	}
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusWriter) Write(b []byte) (int, error) {
	if s.status == 0 {
		s.status = http.StatusOK
	}
	return s.ResponseWriter.Write(b)
}

func (s *statusWriter) Unwrap() http.ResponseWriter { return s.ResponseWriter }
