package main

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestListMigrationsSkipsDownFiles(t *testing.T) {
	files, err := listMigrations(filepath.Join("..", "database", "migrations"))
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatal("no migrations")
	}
	for _, f := range files {
		if strings.HasSuffix(f, ".down.sql") {
			t.Fatalf("down file listed as an up migration: %s", f)
		}
	}
	var saw011, saw012 bool
	for _, f := range files {
		base := filepath.Base(f)
		if base == "011_remediation_schema.sql" {
			saw011 = true
		}
		if base == "012_roles_rls_retention.sql" {
			saw012 = true
		}
	}
	if !saw011 || !saw012 {
		t.Fatalf("missing 011/012 in %v", files)
	}
}
