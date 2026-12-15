//go:build ignore

// retention.go — least-privilege scheduled retention purge CLI for GEO Sentinel.
//
// Invokes the SECURITY DEFINER retention purge helpers created by migrations
// 010_retention.sql and 012_roles_rls_retention.sql using the non-superuser
// geo_maintenance role. Emits a structured JSON summary with zero PII or
// coordinates.
//
// Usage:
//
//	MAINTENANCE_DATABASE_URL=postgres://geo_maintenance:...@127.0.0.1:5432/geo_sentinel?sslmode=disable \
//	  go run ./scripts/retention.go --trip-days=7 --audit-days=90 --dedup-days=7
//
//	# Build standalone binary for Docker / Helm CronJob:
//	go build -trimpath -ldflags="-s -w" -o retention ./scripts/retention.go
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/abdullahbabuofficial/GEO/internal/privacy"
	"github.com/jackc/pgx/v5"
)

const (
	retentionLockKey = "geo_sentinel_retention"
	defaultTripDays  = int(privacy.TripPointMinRetention / (24 * time.Hour))
	defaultAuditDays = int(privacy.AuditLogMinRetention / (24 * time.Hour))
	defaultDedupDays = 7
	defaultTimeout   = 2 * time.Minute
)

var retentionFunctions = []string{
	"public.retention_purge_trip_points(integer)",
	"public.retention_purge_audit_events(integer)",
	"public.retention_purge_camara_dedup(integer)",
}

type retentionConfig struct {
	tripDays        int
	auditDays       int
	dedupDays       int
	dryRun          bool
	allowDefaultDSN bool
	allowSuperuser  bool
	timeout         time.Duration
}

type retentionSummary struct {
	Status             string `json:"status"`
	DryRun             bool   `json:"dry_run"`
	Role               string `json:"role"`
	TripDays           int    `json:"trip_days"`
	AuditDays          int    `json:"audit_days"`
	DedupDays          int    `json:"dedup_days"`
	FunctionsVerified  bool   `json:"functions_verified,omitempty"`
	TripPointsDeleted  int64  `json:"trip_points_deleted"`
	AuditEventsDeleted int64  `json:"audit_events_deleted"`
	CamaraDedupDeleted int64  `json:"camara_dedup_deleted"`
	DurationMS         int64  `json:"duration_ms"`
	CompletedAt        string `json:"completed_at"`
}

func main() {
	cfg := parseFlags()
	if err := run(cfg); err != nil {
		fmt.Fprintf(os.Stderr, "retention: %v\n", err)
		os.Exit(1)
	}
}

func parseFlags() retentionConfig {
	var cfg retentionConfig
	flag.IntVar(&cfg.tripDays, "trip-days", defaultTripDays, "Retention window in days for trip_points (default matches privacy.TripPointMinRetention)")
	flag.IntVar(&cfg.auditDays, "audit-days", defaultAuditDays, "Retention window in days for audit_events (default matches privacy.AuditLogMinRetention)")
	flag.IntVar(&cfg.dedupDays, "dedup-days", defaultDedupDays, "Retention window in days for camara_events_dedup")
	flag.BoolVar(&cfg.dryRun, "dry-run", false, "Verify role and EXECUTE privileges without deleting rows")
	flag.BoolVar(&cfg.allowDefaultDSN, "allow-default-dsn", false, "Allow falling back to DATABASE_URL when MAINTENANCE_DATABASE_URL is unset (dev only)")
	flag.BoolVar(&cfg.allowSuperuser, "allow-superuser", false, "Allow running as a PostgreSQL superuser role (not recommended; use geo_maintenance)")
	flag.DurationVar(&cfg.timeout, "timeout", defaultTimeout, "Bounded context timeout for the retention purge run")
	flag.Parse()
	return cfg
}

func resolveDSN(allowDefault bool) (string, error) {
	if dsn := strings.TrimSpace(os.Getenv("MAINTENANCE_DATABASE_URL")); dsn != "" {
		return dsn, nil
	}
	if allowDefault {
		if dsn := strings.TrimSpace(os.Getenv("DATABASE_URL")); dsn != "" {
			return dsn, nil
		}
		return "", errors.New("MAINTENANCE_DATABASE_URL and DATABASE_URL are both empty")
	}
	return "", errors.New("MAINTENANCE_DATABASE_URL is required (pass --allow-default-dsn to fall back to DATABASE_URL in dev)")
}

func run(cfg retentionConfig) error {
	start := time.Now()

	if cfg.tripDays < 1 {
		return fmt.Errorf("--trip-days must be >= 1 (got %d)", cfg.tripDays)
	}
	if cfg.auditDays < 1 {
		return fmt.Errorf("--audit-days must be >= 1 (got %d)", cfg.auditDays)
	}
	if cfg.dedupDays < 1 {
		return fmt.Errorf("--dedup-days must be >= 1 (got %d)", cfg.dedupDays)
	}
	if cfg.timeout <= 0 {
		return fmt.Errorf("--timeout must be positive (got %s)", cfg.timeout)
	}

	dsn, err := resolveDSN(cfg.allowDefaultDSN)
	if err != nil {
		return err
	}

	// Parse DSN without echoing credentials in any error message.
	pgCfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		return errors.New("invalid maintenance database DSN")
	}

	ctx, cancel := context.WithTimeout(context.Background(), cfg.timeout)
	defer cancel()

	conn, err := pgx.ConnectConfig(ctx, pgCfg)
	if err != nil {
		return fmt.Errorf("connect postgres (%s:%d/%s as %s): %w", pgCfg.Host, pgCfg.Port, pgCfg.Database, pgCfg.User, err)
	}
	defer func() {
		closeCtx, closeCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer closeCancel()
		_ = conn.Close(closeCtx)
	}()

	roleName, isSuperuser, err := inspectCurrentRole(ctx, conn)
	if err != nil {
		return err
	}
	if isSuperuser && !cfg.allowSuperuser {
		return fmt.Errorf("connected role %q is a PostgreSQL SUPERUSER; use least-privilege geo_maintenance or pass --allow-superuser explicitly", roleName)
	}

	locked, err := tryAcquireRetentionLock(ctx, conn)
	if err != nil {
		return err
	}
	if !locked {
		return errors.New("another retention purge session is currently active")
	}
	defer releaseRetentionLock(conn)

	if cfg.dryRun {
		if err := verifyPurgePrivileges(ctx, conn, roleName); err != nil {
			return err
		}
		return emitSummary(retentionSummary{
			Status:            "dry_run",
			DryRun:            true,
			Role:              roleName,
			TripDays:          cfg.tripDays,
			AuditDays:         cfg.auditDays,
			DedupDays:         cfg.dedupDays,
			FunctionsVerified: true,
			DurationMS:        time.Since(start).Milliseconds(),
			CompletedAt:       time.Now().UTC().Format(time.RFC3339),
		})
	}

	var tripDeleted, auditDeleted, dedupDeleted int64
	if err := conn.QueryRow(ctx, `SELECT retention_purge_trip_points($1)`, cfg.tripDays).Scan(&tripDeleted); err != nil {
		return fmt.Errorf("retention_purge_trip_points: %w", err)
	}
	if err := conn.QueryRow(ctx, `SELECT retention_purge_audit_events($1)`, cfg.auditDays).Scan(&auditDeleted); err != nil {
		return fmt.Errorf("retention_purge_audit_events: %w", err)
	}
	if err := conn.QueryRow(ctx, `SELECT retention_purge_camara_dedup($1)`, cfg.dedupDays).Scan(&dedupDeleted); err != nil {
		return fmt.Errorf("retention_purge_camara_dedup: %w", err)
	}

	return emitSummary(retentionSummary{
		Status:             "ok",
		DryRun:             false,
		Role:               roleName,
		TripDays:           cfg.tripDays,
		AuditDays:          cfg.auditDays,
		DedupDays:          cfg.dedupDays,
		TripPointsDeleted:  tripDeleted,
		AuditEventsDeleted: auditDeleted,
		CamaraDedupDeleted: dedupDeleted,
		DurationMS:         time.Since(start).Milliseconds(),
		CompletedAt:        time.Now().UTC().Format(time.RFC3339),
	})
}

func inspectCurrentRole(ctx context.Context, conn *pgx.Conn) (string, bool, error) {
	var roleName string
	var isSuperuser bool
	err := conn.QueryRow(ctx, `SELECT current_user, rolsuper FROM pg_roles WHERE rolname = current_user`).Scan(&roleName, &isSuperuser)
	if err != nil {
		return "", false, fmt.Errorf("verify current role privileges: %w", err)
	}
	return roleName, isSuperuser, nil
}

func verifyPurgePrivileges(ctx context.Context, conn *pgx.Conn, roleName string) error {
	for _, fn := range retentionFunctions {
		var canExec bool
		err := conn.QueryRow(ctx, `SELECT has_function_privilege(current_user, $1, 'EXECUTE')`, fn).Scan(&canExec)
		if err != nil {
			return fmt.Errorf("verify function %s: %w", fn, err)
		}
		if !canExec {
			return fmt.Errorf("role %q lacks EXECUTE privilege on %s", roleName, fn)
		}
	}
	return nil
}

func tryAcquireRetentionLock(ctx context.Context, conn *pgx.Conn) (bool, error) {
	var acquired bool
	if err := conn.QueryRow(ctx, `SELECT pg_try_advisory_lock(hashtext($1))`, retentionLockKey).Scan(&acquired); err != nil {
		return false, fmt.Errorf("acquire retention advisory lock: %w", err)
	}
	return acquired, nil
}

func releaseRetentionLock(conn *pgx.Conn) {
	unlockCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, _ = conn.Exec(unlockCtx, `SELECT pg_advisory_unlock(hashtext($1))`, retentionLockKey)
}

func emitSummary(summary retentionSummary) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetEscapeHTML(false)
	return enc.Encode(summary)
}
