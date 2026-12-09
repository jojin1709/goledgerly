package handlers

import (
	"goledgerly/internal/backup"
	"goledgerly/internal/models"
	"net/http"
	"path/filepath"
	"time"
)

// BackupDTO exposes backup metadata without leaking server filesystem paths.
type BackupDTO struct {
	ID           int64     `json:"id"`
	FileName     string    `json:"file_name"`
	SizeBytes    int64     `json:"size_bytes"`
	SHA256       string    `json:"sha256"`
	BackupType   string    `json:"backup_type"`
	IntegrityOK  bool      `json:"integrity_ok"`
	Status       string    `json:"status"`
	ErrorMessage string    `json:"error_message,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
}

func toBackupDTO(r models.BackupRecord) BackupDTO {
	return BackupDTO{
		ID:           r.ID,
		FileName:     filepath.Base(r.FilePath),
		SizeBytes:    r.SizeBytes,
		SHA256:       r.SHA256,
		BackupType:   r.BackupType,
		IntegrityOK:  r.IntegrityOK,
		Status:       r.Status,
		ErrorMessage: r.ErrorMessage,
		CreatedAt:    r.CreatedAt,
	}
}

// BackupHandler serves GET/POST /api/v1/backups.
type BackupHandler struct {
	mgr *backup.Manager
}

// NewBackupHandler constructs a BackupHandler.
func NewBackupHandler(mgr *backup.Manager) *BackupHandler {
	return &BackupHandler{mgr: mgr}
}

// List handles GET /api/v1/backups.
func (h *BackupHandler) List(w http.ResponseWriter, r *http.Request) {
	if h.mgr == nil {
		WriteError(w, http.StatusServiceUnavailable, "backup_unavailable", "backup manager not configured")
		return
	}
	records, err := h.mgr.ListHistory(r.Context(), 50)
	if err != nil {
		writeMappedError(w, err, nil)
		return
	}
	items := make([]BackupDTO, 0, len(records))
	for _, rec := range records {
		items = append(items, toBackupDTO(rec))
	}
	WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

// Create handles POST /api/v1/backups.
func (h *BackupHandler) Create(w http.ResponseWriter, r *http.Request) {
	if h.mgr == nil {
		WriteError(w, http.StatusServiceUnavailable, "backup_unavailable", "backup manager not configured")
		return
	}
	rec, err := h.mgr.CreateBackup(r.Context(), "manual")
	if err != nil {
		WriteError(w, http.StatusInternalServerError, "backup_failed", err.Error())
		return
	}
	WriteJSON(w, http.StatusCreated, toBackupDTO(rec))
}
