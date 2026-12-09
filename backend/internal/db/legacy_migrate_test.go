package db

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestMigrateLegacyDatabase(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()

	// Create a legacy database with WAL data and a backup file.
	legacyDir := filepath.Join(tmp, "legacy", "data")
	legacyDB := filepath.Join(legacyDir, "goledgerly.db")
	legacyBackups := filepath.Join(legacyDir, "backups")
	if err := os.MkdirAll(legacyBackups, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(legacyBackups, "old-backup.db"), []byte("bak"), 0o644); err != nil {
		t.Fatal(err)
	}

	conn, err := Open(ctx, Options{Path: legacyDB})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(ctx, `INSERT INTO companies (id, name, state_code) VALUES (1, 'Legacy Shop', '27')`); err != nil {
		t.Fatal(err)
	}
	_ = conn.Close()

	destDB := filepath.Join(tmp, "Documents", "GoLedgerly", "data", "goledgerly.db")
	destBackups := filepath.Join(tmp, "Documents", "GoLedgerly", "backups")

	migratedFrom, err := MigrateLegacyDatabaseIfNeeded(ctx, destDB, destBackups, []string{legacyDB}, false, nil)
	if err != nil {
		t.Fatalf("MigrateLegacyDatabaseIfNeeded failed: %v", err)
	}
	if migratedFrom == "" {
		t.Fatal("expected migration to occur")
	}

	// Original legacy DB must still exist (never deleted automatically).
	if _, err := os.Stat(legacyDB); err != nil {
		t.Fatalf("legacy DB should be preserved: %v", err)
	}
	// Legacy backup must have been copied.
	if _, err := os.Stat(filepath.Join(destBackups, "old-backup.db")); err != nil {
		t.Fatalf("expected legacy backup to be copied: %v", err)
	}

	// Verify migrated DB contents.
	destConn, err := Open(ctx, Options{Path: destDB})
	if err != nil {
		t.Fatal(err)
	}
	var name string
	if err := destConn.QueryRowContext(ctx, `SELECT name FROM companies WHERE id = 1`).Scan(&name); err != nil {
		t.Fatal(err)
	}
	_ = destConn.Close()
	if name != "Legacy Shop" {
		t.Fatalf("expected 'Legacy Shop', got %q", name)
	}

	// Subsequent run when destDB exists must be a no-op even if multiple candidates exist.
	secondLegacy := filepath.Join(tmp, "other", "goledgerly.db")
	if err := os.MkdirAll(filepath.Dir(secondLegacy), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(secondLegacy, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if m2, err := MigrateLegacyDatabaseIfNeeded(ctx, destDB, destBackups, []string{legacyDB, secondLegacy}, false, nil); err != nil || m2 != "" {
		t.Fatalf("expected no-op when destination already exists, got (%q, %v)", m2, err)
	}

	// Multiple candidates when dest does NOT exist must return an explicit conflict error.
	freshDest := filepath.Join(tmp, "Documents2", "GoLedgerly", "data", "goledgerly.db")
	if _, err := MigrateLegacyDatabaseIfNeeded(ctx, freshDest, destBackups, []string{legacyDB, secondLegacy}, false, nil); err == nil {
		t.Fatal("expected conflict error when multiple legacy DBs exist")
	}
}
