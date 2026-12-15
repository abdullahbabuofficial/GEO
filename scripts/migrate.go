// migrate.go — simple ordered SQL migration runner for GEO Sentinel.
//
// Usage:
//
//	DATABASE_URL=postgres://... go run ./scripts up
//	DATABASE_URL=postgres://... go run ./scripts status
//	DATABASE_URL=postgres://... go run ./scripts down
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const schemaTable = "schema_migrations"

func main() {
	if len(os.Args) < 2 {
		fatal("usage: migrate.go <up|status|down>")
	}
	cmd := os.Args[1]
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		fatal("DATABASE_URL is required")
	}

	root, err := findRepoRoot()
	if err != nil {
		fatal(err.Error())
	}
	dir := filepath.Join(root, "database", "migrations")

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		fatal("connect: %v", err)
	}
	defer conn.Close(ctx)

	if err := ensureMigrationsTable(ctx, conn); err != nil {
		fatal("%v", err)
	}

	files, err := listMigrations(dir)
	if err != nil {
		fatal("%v", err)
	}

	applied, err := appliedSet(ctx, conn)
	if err != nil {
		fatal("%v", err)
	}

	switch cmd {
	case "status":
		for _, f := range files {
			name := filepath.Base(f)
			mark := "pending"
			if applied[name] {
				mark = "applied"
			}
			fmt.Printf("%-10s %s\n", mark, name)
		}
	case "up":
		for _, f := range files {
			name := filepath.Base(f)
			if applied[name] {
				fmt.Printf("skip %s\n", name)
				continue
			}
			body, err := os.ReadFile(f)
			if err != nil {
				fatal("read %s: %v", name, err)
			}
			fmt.Printf("apply %s ...\n", name)
			if err := applyMigration(ctx, conn, name, string(body), true); err != nil {
				fatal("exec %s: %v", name, err)
			}
			fmt.Printf("ok    %s\n", name)
		}
		fmt.Println("migrations complete")
	case "down":
		var last string
		for _, f := range files {
			name := filepath.Base(f)
			if applied[name] {
				last = name
			}
		}
		if last == "" {
			fatal("no applied migrations")
		}
		downName := strings.TrimSuffix(last, ".sql") + ".down.sql"
		downPath := filepath.Join(dir, downName)
		body, err := os.ReadFile(downPath)
		if err != nil {
			fatal("no down migration for %s (%s)", last, downName)
		}
		fmt.Printf("revert %s ...\n", last)
		if err := applyMigration(ctx, conn, downName, string(body), false); err != nil {
			fatal("down %s: %v", downName, err)
		}
		if _, err := conn.Exec(ctx, `DELETE FROM schema_migrations WHERE filename = $1`, last); err != nil {
			fatal("unrecord %s: %v", last, err)
		}
		fmt.Printf("ok    %s\n", downName)
	default:
		fatal("unknown command %q (want up|status|down)", cmd)
	}
}

func ensureMigrationsTable(ctx context.Context, conn *pgx.Conn) error {
	_, err := conn.Exec(ctx, `
CREATE TABLE IF NOT EXISTS schema_migrations (
  filename   TEXT PRIMARY KEY,
  applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
)`)
	if err != nil {
		return fmt.Errorf("ensure schema_migrations: %w", err)
	}
	return nil
}

func appliedSet(ctx context.Context, conn *pgx.Conn) (map[string]bool, error) {
	rows, err := conn.Query(ctx, `SELECT filename FROM schema_migrations`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		out[name] = true
	}
	return out, rows.Err()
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

func applyMigration(ctx context.Context, conn *pgx.Conn, name, body string, record bool) error {
	if strings.Contains(body, "migrate:no-transaction") {
		if err := execAutocommit(ctx, conn, body); err != nil {
			return err
		}
		if record {
			_, err := conn.Exec(ctx, `INSERT INTO schema_migrations (filename, applied_at) VALUES ($1, now())`, name)
			return err
		}
		return nil
	}
	tx, err := conn.Begin(ctx)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, body); err != nil {
		_ = tx.Rollback(ctx)
		return err
	}
	if record {
		if _, err := tx.Exec(ctx, `INSERT INTO schema_migrations (filename, applied_at) VALUES ($1, now())`, name); err != nil {
			_ = tx.Rollback(ctx)
			return err
		}
	}
	return tx.Commit(ctx)
}

func execAutocommit(ctx context.Context, conn *pgx.Conn, body string) error {
	stmts, err := splitSQL(body)
	if err != nil {
		return err
	}
	for _, stmt := range stmts {
		if _, err := conn.Exec(ctx, stmt); err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "42710" && isCreateRole(stmt) {
				fmt.Printf("role already exists, continuing\n")
				continue
			}
			return err
		}
	}
	return nil
}

func fatal(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "migrate: "+format+"\n", args...)
	os.Exit(1)
}
