// migrate.go — simple ordered SQL migration runner for GEO Sentinel.
//
// Usage:
//
//	DATABASE_URL=postgres://... go run ./scripts/migrate.go up
//	DATABASE_URL=postgres://... go run ./scripts/migrate.go status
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
		fatal("usage: migrate.go <up|status>")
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
			if strings.Contains(string(body), "-- migrate:no-transaction") {
				if err := execAutocommit(ctx, conn, string(body)); err != nil {
					fatal("exec %s: %v", name, err)
				}
				if _, err := conn.Exec(ctx,
					`INSERT INTO schema_migrations (filename, applied_at) VALUES ($1, now())`,
					name,
				); err != nil {
					fatal("record %s: %v", name, err)
				}
				fmt.Printf("ok    %s\n", name)
				continue
			}
			tx, err := conn.Begin(ctx)
			if err != nil {
				fatal("begin: %v", err)
			}
			if _, err := tx.Exec(ctx, string(body)); err != nil {
				_ = tx.Rollback(ctx)
				fatal("exec %s: %v", name, err)
			}
			if _, err := tx.Exec(ctx,
				`INSERT INTO schema_migrations (filename, applied_at) VALUES ($1, now())`,
				name,
			); err != nil {
				_ = tx.Rollback(ctx)
				fatal("record %s: %v", name, err)
			}
			if err := tx.Commit(ctx); err != nil {
				fatal("commit %s: %v", name, err)
			}
			fmt.Printf("ok    %s\n", name)
		}
		fmt.Println("migrations complete")
	default:
		fatal("unknown command %q (want up|status)", cmd)
	}
}

// execAutocommit runs each statement in its own implicit transaction.
// Required for CREATE ROLE, which PostgreSQL rejects inside a transaction block.
func execAutocommit(ctx context.Context, conn *pgx.Conn, body string) error {
	for _, stmt := range splitSQL(body) {
		if _, err := conn.Exec(ctx, stmt); err != nil {
			var pgErr *pgconn.PgError
			if strings.Contains(strings.ToUpper(stmt), "CREATE ROLE") && errors.As(err, &pgErr) && pgErr.Code == "42710" {
				continue
			}
			return err
		}
	}
	return nil
}

func splitSQL(body string) []string {
	var stmts []string
	var b strings.Builder
	for _, line := range strings.Split(body, "\n") {
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "--") {
			continue
		}
		b.WriteString(line)
		b.WriteByte('\n')
		if strings.HasSuffix(trim, ";") {
			stmt := strings.TrimSpace(b.String())
			stmt = strings.TrimSuffix(stmt, ";")
			stmt = strings.TrimSpace(stmt)
			if stmt != "" {
				stmts = append(stmts, stmt)
			}
			b.Reset()
		}
	}
	if tail := strings.TrimSpace(b.String()); tail != "" {
		stmts = append(stmts, strings.TrimSuffix(tail, ";"))
	}
	return stmts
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
		if strings.HasSuffix(name, ".sql") {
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
