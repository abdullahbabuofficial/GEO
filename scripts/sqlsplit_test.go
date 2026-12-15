package main

import (
	"strings"
	"testing"
)

func TestSplitSQLDollarQuotes(t *testing.T) {
	src := `-- migrate:no-transaction
CREATE ROLE geo_app WITH LOGIN PASSWORD 'semi;colon';
CREATE OR REPLACE FUNCTION auth_owner_exists()
RETURNS BOOLEAN
LANGUAGE sql
AS $$
  SELECT EXISTS (SELECT 1 FROM owners);
$$;
ALTER ROLE geo_app WITH NOSUPERUSER;
`
	stmts, err := splitSQL(src)
	if err != nil {
		t.Fatal(err)
	}
	if len(stmts) != 3 {
		t.Fatalf("got %d statements: %#v", len(stmts), stmts)
	}
	if !isCreateRole(stmts[0]) {
		t.Fatalf("first statement not CREATE ROLE: %s", stmts[0])
	}
	if !strings.Contains(stmts[1], "SELECT EXISTS") || strings.Contains(stmts[1], "ALTER ROLE") {
		t.Fatalf("function body split wrong: %s", stmts[1])
	}
	if !strings.HasPrefix(stripLeadingComments(stmts[2]), "ALTER ROLE") {
		t.Fatalf("third: %s", stmts[2])
	}
}

func TestSplitSQLUnterminated(t *testing.T) {
	if _, err := splitSQL("SELECT $$unterminated"); err == nil {
		t.Fatal("expected error")
	}
}
