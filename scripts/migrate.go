// migrate.go — ordered SQL migration runner for GEO Sentinel.
//
// Usage:
//
//	DATABASE_URL=postgres://... go run ./scripts/migrate.go up
//	DATABASE_URL=postgres://... go run ./scripts/migrate.go down
//	DATABASE_URL=postgres://... go run ./scripts/migrate.go status
//	DATABASE_URL=postgres://... go run ./scripts/migrate.go verify
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	schemaTable      = "schema_migrations"
	migrationLockKey = "geo_sentinel_migrations"
)

func main() {
	if err := run(); err != nil {
		fatal("%v", err)
	}
}

func run() error {
	if len(os.Args) < 2 {
		return fmt.Errorf("usage: migrate.go <up|down|status|verify>")
	}
	cmd := os.Args[1]
	switch cmd {
	case "up", "down", "status", "verify":
	default:
		return fmt.Errorf("unknown command %q (want up|down|status|verify)", cmd)
	}

	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		return fmt.Errorf("DATABASE_URL is required")
	}

	root, err := findRepoRoot()
	if err != nil {
		return err
	}
	dir := filepath.Join(root, "database", "migrations")

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return fmt.Errorf("connect: %w", err)
	}
	defer func() {
		closeCtx, closeCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer closeCancel()
		_ = conn.Close(closeCtx)
	}()

	if err := acquireAdvisoryLock(ctx, conn); err != nil {
		return err
	}
	defer releaseAdvisoryLock(conn)

	if err := ensureMigrationsTable(ctx, conn); err != nil {
		return err
	}

	files, err := listMigrations(dir)
	if err != nil {
		return err
	}

	applied, err := appliedChecksums(ctx, conn)
	if err != nil {
		return err
	}

	switch cmd {
	case "status":
		for _, f := range files {
			name := filepath.Base(f)
			mark := "pending"
			if recorded, ok := applied[name]; ok {
				body, err := os.ReadFile(f)
				if err != nil {
					return fmt.Errorf("read %s: %w", name, err)
				}
				diskSum := sha256Hex(body)
				if recorded != "" && recorded != diskSum {
					mark = "mismatch"
				} else {
					mark = "applied"
				}
			}
			fmt.Printf("%-10s %s\n", mark, name)
		}
		return nil

	case "verify":
		var issues []string
		seen := make(map[string]bool, len(files))
		for _, f := range files {
			name := filepath.Base(f)
			seen[name] = true
			body, err := os.ReadFile(f)
			if err != nil {
				return fmt.Errorf("read %s: %w", name, err)
			}
			diskSum := sha256Hex(body)
			recorded, ok := applied[name]
			if !ok {
				issues = append(issues, fmt.Sprintf("pending migration %s", name))
				continue
			}
			if recorded != "" && recorded != diskSum {
				issues = append(issues, fmt.Sprintf("checksum mismatch for %s: recorded=%s disk=%s", name, recorded, diskSum))
			}
		}
		var extras []string
		for name := range applied {
			if !seen[name] {
				extras = append(extras, name)
			}
		}
		sort.Strings(extras)
		for _, name := range extras {
			issues = append(issues, fmt.Sprintf("applied migration missing from disk: %s", name))
		}
		if len(issues) > 0 {
			return fmt.Errorf("verification failed:\n  - %s", strings.Join(issues, "\n  - "))
		}
		fmt.Printf("verify ok (%d migrations verified)\n", len(files))
		return nil

	case "up":
		for _, f := range files {
			name := filepath.Base(f)
			body, err := os.ReadFile(f)
			if err != nil {
				return fmt.Errorf("read %s: %w", name, err)
			}
			diskSum := sha256Hex(body)
			if recorded, ok := applied[name]; ok {
				if recorded != "" && recorded != diskSum {
					return fmt.Errorf("checksum mismatch for %s: recorded=%s disk=%s", name, recorded, diskSum)
				}
				fmt.Printf("skip %s\n", name)
				continue
			}
			fmt.Printf("apply %s ...\n", name)
			tx, err := conn.Begin(ctx)
			if err != nil {
				return fmt.Errorf("begin: %w", err)
			}
			if _, err := tx.Exec(ctx, string(body)); err != nil {
				_ = tx.Rollback(ctx)
				return fmt.Errorf("exec %s: %w", name, err)
			}
			if _, err := tx.Exec(ctx,
				`INSERT INTO schema_migrations (filename, applied_at, checksum) VALUES ($1, now(), $2)`,
				name, diskSum,
			); err != nil {
				_ = tx.Rollback(ctx)
				return fmt.Errorf("record %s: %w", name, err)
			}
			if err := tx.Commit(ctx); err != nil {
				return fmt.Errorf("commit %s: %w", name, err)
			}
			fmt.Printf("ok    %s\n", name)
		}
		fmt.Println("migrations complete")
		return nil
	case "down":
		return migrateDown(ctx, conn, dir, applied)
	}
	return nil
}

func migrateDown(ctx context.Context, conn *pgx.Conn, dir string, applied map[string]string) error {
	files, err := listMigrations(dir)
	if err != nil {
		return err
	}
	var last string
	for _, f := range files {
		name := filepath.Base(f)
		if _, ok := applied[name]; ok {
			last = name
		}
	}
	if last == "" {
		return fmt.Errorf("no applied migrations")
	}
	downName := strings.TrimSuffix(last, ".sql") + ".down.sql"
	body, err := os.ReadFile(filepath.Join(dir, downName))
	if err != nil {
		return fmt.Errorf("no down migration for %s", last)
	}
	fmt.Printf("revert %s ...\n", last)
	if bytes.HasPrefix(bytes.TrimSpace(body), []byte("-- migrate:no-transaction")) {
		if _, err := conn.Exec(ctx, string(body)); err != nil {
			return fmt.Errorf("exec %s: %w", downName, err)
		}
	} else {
		tx, err := conn.Begin(ctx)
		if err != nil {
			return fmt.Errorf("begin: %w", err)
		}
		if _, err := tx.Exec(ctx, string(body)); err != nil {
			_ = tx.Rollback(ctx)
			return fmt.Errorf("exec %s: %w", downName, err)
		}
		if err := tx.Commit(ctx); err != nil {
			return fmt.Errorf("commit %s: %w", downName, err)
		}
	}
	if _, err := conn.Exec(ctx, `DELETE FROM schema_migrations WHERE filename = $1`, last); err != nil {
		return fmt.Errorf("unrecord %s: %w", last, err)
	}
	fmt.Printf("ok    %s\n", downName)
	return nil
}

func acquireAdvisoryLock(ctx context.Context, conn *pgx.Conn) error {
	if _, err := conn.Exec(ctx, `SELECT pg_advisory_lock(hashtext($1))`, migrationLockKey); err != nil {
		return fmt.Errorf("acquire migration advisory lock: %w", err)
	}
	return nil
}

func releaseAdvisoryLock(conn *pgx.Conn) {
	unlockCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, _ = conn.Exec(unlockCtx, `SELECT pg_advisory_unlock(hashtext($1))`, migrationLockKey)
}

func ensureMigrationsTable(ctx context.Context, conn *pgx.Conn) error {
	_, err := conn.Exec(ctx, `
CREATE TABLE IF NOT EXISTS schema_migrations (
  filename   TEXT PRIMARY KEY,
  applied_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  checksum   TEXT
)`)
	if err != nil {
		return fmt.Errorf("ensure schema_migrations: %w", err)
	}
	_, err = conn.Exec(ctx, `ALTER TABLE schema_migrations ADD COLUMN IF NOT EXISTS checksum TEXT`)
	if err != nil {
		return fmt.Errorf("ensure schema_migrations.checksum: %w", err)
	}
	return nil
}

func appliedChecksums(ctx context.Context, conn *pgx.Conn) (map[string]string, error) {
	rows, err := conn.Query(ctx, `SELECT filename, COALESCE(checksum, '') FROM schema_migrations`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var name, checksum string
		if err := rows.Scan(&name, &checksum); err != nil {
			return nil, err
		}
		out[name] = checksum
	}
	return out, rows.Err()
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func listMigrations(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read migrations dir: %w", err)
	}
	var files []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if strings.HasSuffix(name, ".sql") && !strings.HasSuffix(name, ".down.sql") {
			files = append(files, filepath.Join(dir, name))
		}
	}
	sort.Strings(files)
	return files, nil
}

func findRepoRoot() (string, error) {
	wd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	dir := wd
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("go.mod not found from %s", wd)
		}
		dir = parent
	}
}

func fatal(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "migrate: "+format+"\n", args...)
	os.Exit(1)
}
