package backup

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"goledgerly/internal/db"
	"goledgerly/internal/models"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Manager handles online SQLite backups, integrity checks, retention, and restores.
type Manager struct {
	conn           *sql.DB
	dbPath         string
	backupDir      string
	retentionCount int
	logger         *slog.Logger
	mu             sync.Mutex
	wg             sync.WaitGroup
}

// NewManager creates a backup Manager.
func NewManager(conn *sql.DB, dbPath, backupDir string, retentionCount int, logger *slog.Logger) *Manager {
	if retentionCount < 1 {
		retentionCount = 1
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &Manager{
		conn:           conn,
		dbPath:         dbPath,
		backupDir:      backupDir,
		retentionCount: retentionCount,
		logger:         logger,
	}
}

// CreateBackup performs a transactionally consistent online SQLite backup using
// VACUUM INTO, verifies its integrity, records it in backup_history, and applies
// retention without ever deleting the last remaining valid backup.
func (m *Manager) CreateBackup(ctx context.Context, backupType string) (models.BackupRecord, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if backupType != "manual" && backupType != "scheduled" && backupType != "pre_restore" {
		return models.BackupRecord{}, fmt.Errorf("invalid backup_type %q", backupType)
	}

	if err := os.MkdirAll(m.backupDir, 0o755); err != nil {
		m.recordFailure(ctx, "", backupType, err)
		return models.BackupRecord{}, fmt.Errorf("create backup dir: %w", err)
	}

	stamp := time.Now().UTC().Format("20060102T150405.000000000Z")
	finalPath := filepath.Join(m.backupDir, fmt.Sprintf("goledgerly-%s-%s.db", backupType, stamp))
	tmpPath := finalPath + ".tmp"
	_ = os.Remove(tmpPath)

	// SQLite VACUUM INTO produces a clean, consistent snapshot without blocking WAL readers.
	escapedTmp := strings.ReplaceAll(filepath.ToSlash(tmpPath), "'", "''")
	if _, err := m.conn.ExecContext(ctx, fmt.Sprintf("VACUUM INTO '%s';", escapedTmp)); err != nil {
		_ = os.Remove(tmpPath)
		m.recordFailure(ctx, finalPath, backupType, err)
		return models.BackupRecord{}, fmt.Errorf("vacuum into backup: %w", err)
	}

	if err := VerifyBackupFile(ctx, tmpPath); err != nil {
		_ = os.Remove(tmpPath)
		m.recordFailure(ctx, finalPath, backupType, err)
		return models.BackupRecord{}, fmt.Errorf("verify backup integrity: %w", err)
	}

	if err := os.Rename(tmpPath, finalPath); err != nil {
		_ = os.Remove(tmpPath)
		m.recordFailure(ctx, finalPath, backupType, err)
		return models.BackupRecord{}, fmt.Errorf("finalize backup file: %w", err)
	}

	info, err := os.Stat(finalPath)
	if err != nil {
		return models.BackupRecord{}, fmt.Errorf("stat backup: %w", err)
	}
	hash, err := fileSHA256(finalPath)
	if err != nil {
		return models.BackupRecord{}, fmt.Errorf("hash backup: %w", err)
	}

	rec := models.BackupRecord{
		FilePath:    finalPath,
		SizeBytes:   info.Size(),
		SHA256:      hash,
		BackupType:  backupType,
		IntegrityOK: true,
		Status:      "success",
	}

	res, err := m.conn.ExecContext(ctx, `
		INSERT INTO backup_history (file_path, size_bytes, sha256, backup_type, integrity_ok, status, error_message)
		VALUES (?, ?, ?, ?, 1, 'success', '')`,
		rec.FilePath, rec.SizeBytes, rec.SHA256, rec.BackupType,
	)
	if err != nil {
		return rec, fmt.Errorf("record backup history: %w", err)
	}
	rec.ID, _ = res.LastInsertId()

	if err := m.pruneOldBackups(); err != nil {
		m.logger.Warn("failed to prune old backups", "error", err)
	}

	return rec, nil
}

// VerifyBackupFile opens a backup SQLite file and runs integrity_check + foreign_key_check.
func VerifyBackupFile(ctx context.Context, path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("stat backup file: %w", err)
	}
	if info.Size() == 0 {
		return errors.New("backup file is empty")
	}

	dsn := fmt.Sprintf("file:%s?mode=ro&_pragma=foreign_keys(1)", filepath.ToSlash(path))
	testConn, err := sql.Open("sqlite", dsn)
	if err != nil {
		return fmt.Errorf("open backup for verification: %w", err)
	}
	defer testConn.Close()

	return db.CheckIntegrity(ctx, testConn)
}

// RestoreFromBackup validates backupPath, takes a pre_restore snapshot of the
// current database, closes the live connection, replaces the database file
// atomically, and returns a freshly opened *sql.DB.
func (m *Manager) RestoreFromBackup(ctx context.Context, backupPath string, expectedSHA256 string) (*sql.DB, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if err := VerifyBackupFile(ctx, backupPath); err != nil {
		return nil, fmt.Errorf("backup validation failed: %w", err)
	}
	if expectedSHA256 != "" {
		actual, err := fileSHA256(backupPath)
		if err != nil {
			return nil, fmt.Errorf("hash backup: %w", err)
		}
		if !strings.EqualFold(actual, expectedSHA256) {
			return nil, fmt.Errorf("sha256 mismatch: got %s, expected %s", actual, expectedSHA256)
		}
	}

	// Take a pre-restore safety snapshot if the live DB is healthy.
	if err := os.MkdirAll(m.backupDir, 0o755); err == nil {
		prePath := filepath.Join(m.backupDir, fmt.Sprintf("goledgerly-pre_restore-%s.db", time.Now().UTC().Format("20060102T150405Z")))
		escaped := strings.ReplaceAll(filepath.ToSlash(prePath), "'", "''")
		_, _ = m.conn.ExecContext(ctx, fmt.Sprintf("VACUUM INTO '%s';", escaped))
	}

	if err := m.conn.Close(); err != nil {
		return nil, fmt.Errorf("close live db before restore: %w", err)
	}

	// Copy verified backup to a temporary file next to the target DB, then replace.
	tmpRestore := m.dbPath + ".restoring"
	if err := copyFile(backupPath, tmpRestore); err != nil {
		return nil, fmt.Errorf("stage restore file: %w", err)
	}

	_ = os.Remove(m.dbPath + "-wal")
	_ = os.Remove(m.dbPath + "-shm")

	if err := os.Rename(tmpRestore, m.dbPath); err != nil {
		_ = os.Remove(tmpRestore)
		return nil, fmt.Errorf("replace database file: %w", err)
	}

	newConn, err := db.Open(ctx, db.Options{Path: m.dbPath})
	if err != nil {
		return nil, fmt.Errorf("reopen restored database: %w", err)
	}
	if err := db.CheckIntegrity(ctx, newConn); err != nil {
		_ = newConn.Close()
		return nil, fmt.Errorf("post-restore integrity check failed: %w", err)
	}

	m.conn = newConn
	return newConn, nil
}

// StartScheduler runs periodic backups in the background. Failures are logged
// and never crash or interrupt billing operations.
func (m *Manager) StartScheduler(ctx context.Context, interval time.Duration) {
	if interval <= 0 {
		interval = 24 * time.Hour
	}
	m.wg.Add(1)
	go func() {
		defer m.wg.Done()
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				bCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
				if _, err := m.CreateBackup(bCtx, "scheduled"); err != nil {
					m.logger.Error("scheduled backup failed", "error", err)
				} else {
					m.logger.Info("scheduled backup completed")
				}
				cancel()
			}
		}
	}()
}

// Wait blocks until the background scheduler exits and any in-flight backup
// operation releases the manager lock, or until ctx is cancelled.
func (m *Manager) Wait(ctx context.Context) error {
	done := make(chan struct{})
	go func() {
		m.wg.Wait()
		m.mu.Lock()
		m.mu.Unlock()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// ListHistory returns recent backup_history rows ordered newest-first.
func (m *Manager) ListHistory(ctx context.Context, limit int) ([]models.BackupRecord, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := m.conn.QueryContext(ctx, `
		SELECT id, file_path, size_bytes, sha256, backup_type, integrity_ok, status, error_message, created_at
		FROM backup_history ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []models.BackupRecord
	for rows.Next() {
		var r models.BackupRecord
		var integrityInt int
		var createdStr string
		if err := rows.Scan(&r.ID, &r.FilePath, &r.SizeBytes, &r.SHA256, &r.BackupType, &integrityInt, &r.Status, &r.ErrorMessage, &createdStr); err != nil {
			return nil, err
		}
		r.IntegrityOK = integrityInt == 1
		if t, parseErr := time.Parse(time.RFC3339Nano, createdStr); parseErr == nil {
			r.CreatedAt = t
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (m *Manager) recordFailure(ctx context.Context, path, backupType string, cause error) {
	if path == "" {
		path = filepath.Join(m.backupDir, "failed-backup")
	}
	_, _ = m.conn.ExecContext(ctx, `
		INSERT INTO backup_history (file_path, size_bytes, sha256, backup_type, integrity_ok, status, error_message)
		VALUES (?, 0, '', ?, 0, 'failed', ?)`,
		path, backupType, cause.Error(),
	)
}

func (m *Manager) pruneOldBackups() error {
	entries, err := os.ReadDir(m.backupDir)
	if err != nil {
		return err
	}
	var backups []os.FileInfo
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if strings.HasPrefix(name, "goledgerly-") && strings.HasSuffix(name, ".db") {
			if info, err := e.Info(); err == nil {
				backups = append(backups, info)
			}
		}
	}
	// Never delete the only valid backup.
	if len(backups) <= m.retentionCount || len(backups) <= 1 {
		return nil
	}

	sort.Slice(backups, func(i, j int) bool {
		return backups[i].ModTime().After(backups[j].ModTime())
	})

	for _, old := range backups[m.retentionCount:] {
		_ = os.Remove(filepath.Join(m.backupDir, old.Name()))
	}
	return nil
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}
