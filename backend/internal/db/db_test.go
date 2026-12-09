package db

import (
	"context"
	"path/filepath"
	"testing"
)

func TestOpenMigrateAndIntegrity(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "test.db")

	conn, err := Open(ctx, Options{Path: dbPath, BusyTimeoutMs: 3000})
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer conn.Close()

	var journalMode string
	if err := conn.QueryRowContext(ctx, "PRAGMA journal_mode;").Scan(&journalMode); err != nil {
		t.Fatalf("query journal_mode: %v", err)
	}
	if journalMode != "wal" {
		t.Fatalf("expected WAL journal_mode, got %q", journalMode)
	}

	var fk int
	if err := conn.QueryRowContext(ctx, "PRAGMA foreign_keys;").Scan(&fk); err != nil {
		t.Fatalf("query foreign_keys: %v", err)
	}
	if fk != 1 {
		t.Fatalf("expected foreign_keys=1, got %d", fk)
	}

	if err := CheckIntegrity(ctx, conn); err != nil {
		t.Fatalf("CheckIntegrity failed: %v", err)
	}

	// Verify idempotent re-migration.
	if err := Migrate(ctx, conn); err != nil {
		t.Fatalf("idempotent Migrate failed: %v", err)
	}
}

func TestImmutabilityTriggers(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "immutability.db")
	conn, err := Open(ctx, Options{Path: dbPath})
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer conn.Close()

	// Seed company, account, and a posted journal entry.
	_, err = conn.ExecContext(ctx, `
		INSERT INTO companies (id, name, state_code) VALUES (1, 'Test Electricals', '27');
		INSERT INTO accounts (id, company_id, code, name, account_type) VALUES (1, 1, '1000', 'Cash', 'asset');
		INSERT INTO accounts (id, company_id, code, name, account_type) VALUES (2, 1, '4000', 'Sales', 'income');
		INSERT INTO journal_entries (id, company_id, entry_number, entry_date, is_posted) VALUES (1, 1, 'JV-1', '2026-04-01', 1);
		INSERT INTO journal_lines (journal_entry_id, account_id, debit_paise, credit_paise) VALUES (1, 1, 1000, 0);
		INSERT INTO journal_lines (journal_entry_id, account_id, debit_paise, credit_paise) VALUES (1, 2, 0, 1000);
	`)
	if err != nil {
		t.Fatalf("seed failed: %v", err)
	}

	if _, err := conn.ExecContext(ctx, `DELETE FROM journal_entries WHERE id = 1`); err == nil {
		t.Fatal("expected delete on posted journal_entry to be blocked by trigger")
	}
	if _, err := conn.ExecContext(ctx, `UPDATE journal_entries SET narration = 'tamper' WHERE id = 1`); err == nil {
		t.Fatal("expected update on posted journal_entry to be blocked by trigger")
	}
}
