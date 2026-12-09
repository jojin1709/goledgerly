package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
)

// MigrateLegacyDatabaseIfNeeded safely discovers a Phase 4 SQLite database
// when the new Documents database does not yet exist, snapshots it via SQLite
// VACUUM INTO (preserving WAL/SHM consistency), verifies integrity, and copies
// legacy backup files without ever deleting or overwriting existing data.
func MigrateLegacyDatabaseIfNeeded(
	ctx context.Context,
	destDBPath string,
	destBackupDir string,
	candidates []string,
	explicitOverride bool,
	logger *slog.Logger,
) (string, error) {
	if explicitOverride || destDBPath == ":memory:" {
		return "", nil
	}
	if logger == nil {
		logger = slog.Default()
	}

	// Never overwrite an existing destination database.
	if _, err := os.Stat(destDBPath); err == nil {
		return "", nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("stat destination db %q: %w", destDBPath, err)
	}

	destAbs, _ := filepath.Abs(destDBPath)
	seen := make(map[string]bool)
	var found []string

	for _, cand := range candidates {
		if strings.TrimSpace(cand) == "" {
			continue
		}
		abs, err := filepath.Abs(cand)
		if err != nil {
			continue
		}
		key := strings.ToLower(filepath.Clean(abs))
		if key == strings.ToLower(filepath.Clean(destAbs)) || seen[key] {
			continue
		}
		seen[key] = true

		if info, err := os.Stat(abs); err == nil && !info.IsDir() && info.Size() > 0 {
			found = append(found, abs)
		}
	}

	if len(found) == 0 {
		return "", nil
	}
	if len(found) > 1 {
		return "", fmt.Errorf(
			"multiple legacy databases found (%s); cannot automatically choose one — set GOLEDGERLY_DB_PATH explicitly",
			strings.Join(found, ", "),
		)
	}

	srcPath := found[0]
	if err := os.MkdirAll(filepath.Dir(destDBPath), 0o755); err != nil {
		return "", fmt.Errorf("create destination db directory: %w", err)
	}

	tmpDest := destDBPath + ".migrating"
	_ = os.Remove(tmpDest)

	srcDSN := fmt.Sprintf("file:%s?_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)", filepath.ToSlash(srcPath))
	srcConn, err := sql.Open("sqlite", srcDSN)
	if err != nil {
		return "", fmt.Errorf("open legacy db %q: %w", srcPath, err)
	}
	defer srcConn.Close()

	// Checkpoint WAL if present and create a clean, consistent snapshot via VACUUM INTO.
	_, _ = srcConn.ExecContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE);")
	escapedTmp := strings.ReplaceAll(filepath.ToSlash(tmpDest), "'", "''")
	if _, err := srcConn.ExecContext(ctx, fmt.Sprintf("VACUUM INTO '%s';", escapedTmp)); err != nil {
		_ = os.Remove(tmpDest)
		return "", fmt.Errorf("snapshot legacy db %q: %w", srcPath, err)
	}
	_ = srcConn.Close()

	// Verify migrated database integrity before switching to it.
	verifyDSN := fmt.Sprintf("file:%s?mode=ro&_pragma=foreign_keys(1)", filepath.ToSlash(tmpDest))
	verifyConn, err := sql.Open("sqlite", verifyDSN)
	if err != nil {
		_ = os.Remove(tmpDest)
		return "", fmt.Errorf("open migrated db for verification: %w", err)
	}
	checkErr := CheckIntegrity(ctx, verifyConn)
	_ = verifyConn.Close()
	if checkErr != nil {
		_ = os.Remove(tmpDest)
		return "", fmt.Errorf("migrated db integrity check failed: %w", checkErr)
	}

	if err := os.Rename(tmpDest, destDBPath); err != nil {
		_ = os.Remove(tmpDest)
		return "", fmt.Errorf("finalize migrated db: %w", err)
	}

	// Preserve legacy backup files if present alongside the legacy data directory.
	legacyBackupDir := filepath.Join(filepath.Dir(srcPath), "backups")
	if destBackupDir != "" {
		copyLegacyBackups(legacyBackupDir, destBackupDir, logger)
	}

	logger.Info("migrated legacy database to Documents data directory",
		"from", srcPath,
		"to", destDBPath,
	)
	return srcPath, nil
}

func copyLegacyBackups(srcDir, dstDir string, logger *slog.Logger) {
	entries, err := os.ReadDir(srcDir)
	if err != nil {
		return
	}
	if err := os.MkdirAll(dstDir, 0o755); err != nil {
		logger.Warn("failed to create destination backup dir during migration", "error", err)
		return
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".db") {
			continue
		}
		dstFile := filepath.Join(dstDir, e.Name())
		if _, err := os.Stat(dstFile); err == nil {
			continue // never overwrite existing backup
		}
		srcFile := filepath.Join(srcDir, e.Name())
		if err := copyFileSimple(srcFile, dstFile); err != nil {
			logger.Warn("failed to copy legacy backup", "file", e.Name(), "error", err)
		}
	}
}

func copyFileSimple(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		_ = os.Remove(dst)
		return err
	}
	return out.Close()
}
