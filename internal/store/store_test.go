package store

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunReadOnlySQLRejectsNonSelectStatements(t *testing.T) {
	ctx := context.Background()
	s, err := Open(ctx, filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("Open error: %v", err)
	}
	defer s.Close()

	_, err = s.RunReadOnlySQL(ctx, `pragma foreign_keys`)
	if err == nil {
		t.Fatalf("RunReadOnlySQL expected error for pragma")
	}
	if !strings.Contains(err.Error(), "SELECT and EXPLAIN") {
		t.Fatalf("RunReadOnlySQL error = %q", err.Error())
	}
}

func TestRunReadOnlySQLAllowsExplain(t *testing.T) {
	ctx := context.Background()
	s, err := Open(ctx, filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("Open error: %v", err)
	}
	defer s.Close()

	rows, err := s.RunReadOnlySQL(ctx, `explain query plan select * from messages`)
	if err != nil {
		t.Fatalf("RunReadOnlySQL(explain) error: %v", err)
	}
	if len(rows) == 0 {
		t.Fatalf("RunReadOnlySQL(explain) returned no rows")
	}
}

func TestRunReadOnlySQLRejectsMultipleStatements(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	s, err := Open(ctx, filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatalf("Open error: %v", err)
	}
	defer s.Close()

	attachedPath := filepath.Join(dir, "attached.db")
	_, err = s.RunReadOnlySQL(ctx, `select 1; attach database '`+attachedPath+`' as aux`)
	if err == nil {
		t.Fatalf("RunReadOnlySQL expected error for multiple statements")
	}
	if !strings.Contains(err.Error(), "exactly one statement") {
		t.Fatalf("RunReadOnlySQL error = %q", err.Error())
	}
	if _, statErr := os.Stat(attachedPath); !os.IsNotExist(statErr) {
		t.Fatalf("RunReadOnlySQL created attached db: stat err=%v", statErr)
	}
}
