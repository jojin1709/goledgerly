package backup

import (
	"context"
	"goledgerly/internal/db"
	"os"
	"path/filepath"
	"testing"
)

func TestBackupVerifyRetentionAndRestore(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()
	dbPath := filepath.Join(tmp, "live.db")
	backupDir := filepath.Join(tmp, "backups")

	conn, err := db.Open(ctx, db.Options{Path: dbPath})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	defer func() {
		if conn != nil {
			_ = conn.Close()
		}
	}()

	_, err = conn.ExecContext(ctx, `INSERT INTO companies (id, name, state_code) VALUES (1, 'Original Co', '27');`)
	if err != nil {
		t.Fatalf("seed company: %v", err)
	}

	mgr := NewManager(conn, dbPath, backupDir, 2, nil)

	rec1, err := mgr.CreateBackup(ctx, "manual")
	if err != nil {
		t.Fatalf("create backup 1: %v", err)
	}
	if !rec1.IntegrityOK || rec1.SizeBytes == 0 || rec1.SHA256 == "" {
		t.Fatalf("unexpected backup record: %+v", rec1)
	}

	history, err := mgr.ListHistory(ctx, 10)
	if err != nil {
		t.Fatalf("list history: %v", err)
	}
	if len(history) != 1 || history[0].SHA256 != rec1.SHA256 {
		t.Fatalf("expected 1 backup_history entry matching rec1, got %+v", history)
	}

	// Modify live database after backup 1.
	_, err = conn.ExecContext(ctx, `UPDATE companies SET name = 'Modified Co' WHERE id = 1;`)
	if err != nil {
		t.Fatalf("update company: %v", err)
	}

	// Create 2 more backups to verify retention keeps at most 2 backup files.
	if _, err := mgr.CreateBackup(ctx, "manual"); err != nil {
		t.Fatalf("create backup 2: %v", err)
	}
	rec3, err := mgr.CreateBackup(ctx, "manual")
	if err != nil {
		t.Fatalf("create backup 3: %v", err)
	}

	entries, err := os.ReadDir(backupDir)
	if err != nil {
		t.Fatalf("read backup dir: %v", err)
	}
	if len(entries) != 2 {
		t.Fatalf("expected retention=2 backup files on disk, got %d", len(entries))
	}

	// Restore from rec3? First let's test restoring an earlier state: create a fresh
	// backup of a known state, mutate, then restore from that backup.
	_, err = conn.ExecContext(ctx, `UPDATE companies SET name = 'After Backup 3' WHERE id = 1;`)
	if err != nil {
		t.Fatalf("update company again: %v", err)
	}

	restoredConn, err := mgr.RestoreFromBackup(ctx, rec3.FilePath, rec3.SHA256)
	if err != nil {
		t.Fatalf("restore failed: %v", err)
	}
	conn = restoredConn

	var name string
	if err := conn.QueryRowContext(ctx, `SELECT name FROM companies WHERE id = 1`).Scan(&name); err != nil {
		t.Fatalf("query restored company: %v", err)
	}
	if name != "Modified Co" {
		t.Fatalf("expected restored name 'Modified Co', got %q", name)
	}
}
