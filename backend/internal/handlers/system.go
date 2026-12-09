package handlers

import (
	"context"
	"database/sql"
	"encoding/json"
	"goledgerly/internal/config"
	"goledgerly/internal/updater"
	"net/http"
	"runtime"
	"time"
)

// SystemHandler serves health, version, system info, and update endpoints.
type SystemHandler struct {
	db  *sql.DB
	cfg config.Config
}

// NewSystemHandler constructs a SystemHandler with injected dependencies.
func NewSystemHandler(db *sql.DB, cfg config.Config) *SystemHandler {
	return &SystemHandler{db: db, cfg: cfg}
}

// RegisterRoutes registers system routes on the standard net/http ServeMux.
func (h *SystemHandler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/health", h.Health)
	mux.HandleFunc("GET /api/v1/version", h.Version)
	mux.HandleFunc("GET /api/v1/system/info", h.SystemInfo)
	mux.HandleFunc("GET /api/v1/system/update/check", h.CheckUpdate)
	mux.HandleFunc("POST /api/v1/system/update/apply", h.ApplyUpdate)
}

// Health verifies database connectivity and reports server readiness.
func (h *SystemHandler) Health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()

	dbStatus := "ok"
	statusCode := http.StatusOK
	if h.db == nil {
		dbStatus = "unconfigured"
		statusCode = http.StatusServiceUnavailable
	} else if err := h.db.PingContext(ctx); err != nil {
		dbStatus = "unreachable"
		statusCode = http.StatusServiceUnavailable
	}

	overall := "healthy"
	if statusCode != http.StatusOK {
		overall = "unhealthy"
	}

	WriteJSON(w, statusCode, map[string]any{
		"status":    overall,
		"database":  dbStatus,
		"mode":      string(h.cfg.Mode),
		"timestamp": time.Now().UTC().Format(time.RFC3339),
	})
}

// Version returns application and runtime version metadata.
func (h *SystemHandler) Version(w http.ResponseWriter, r *http.Request) {
	WriteJSON(w, http.StatusOK, map[string]any{
		"app":        h.cfg.AppName,
		"version":    h.cfg.Version,
		"go_version": runtime.Version(),
		"mode":       string(h.cfg.Mode),
	})
}

// SystemInfo returns storage paths, runtime metadata, developer credits, and legal links.
func (h *SystemHandler) SystemInfo(w http.ResponseWriter, r *http.Request) {
	WriteJSON(w, http.StatusOK, map[string]any{
		"app":           h.cfg.AppName,
		"version":       h.cfg.Version,
		"go_version":    runtime.Version(),
		"mode":          string(h.cfg.Mode),
		"data_dir":      h.cfg.DataDir,
		"db_path":       h.cfg.DBPath,
		"backup_dir":    h.cfg.BackupDir,
		"log_dir":       h.cfg.LogDir,
		"developer":     "JOJIN JOHN",
		"license":       "GNU GPL-3.0",
		"repo_url":      "https://github.com/jojin1709/goledgerly",
		"linkedin_url":  "https://www.linkedin.com/in/jojin-john/",
		"website_url":   "https://jojin1709.github.io/goledgerly/",
		"sponsor_url":   "https://github.com/sponsors/jojin1709",
		"support_email": "jojinn1709@gmail.com",
	})
}

// CheckUpdate queries GitHub Releases for a newer GoLedgerly version.
func (h *SystemHandler) CheckUpdate(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
	defer cancel()

	info, err := updater.CheckForUpdate(ctx, h.cfg.Version, "", nil)
	if err != nil {
		WriteError(w, http.StatusBadGateway, "update_check_failed", err.Error())
		return
	}
	WriteJSON(w, http.StatusOK, info)
}

type applyUpdateRequest struct {
	DownloadURL string `json:"download_url"`
	AssetName   string `json:"asset_name"`
}

// ApplyUpdate downloads the official GoLedgerly installer and launches the upgrade.
func (h *SystemHandler) ApplyUpdate(w http.ResponseWriter, r *http.Request) {
	var req applyUpdateRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64*1024)).Decode(&req); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid_json", "Invalid JSON request body")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()

	installerPath, err := updater.DownloadInstaller(ctx, req.DownloadURL, req.AssetName, nil)
	if err != nil {
		WriteError(w, http.StatusBadRequest, "update_download_failed", err.Error())
		return
	}
	if err := updater.LaunchInstaller(installerPath); err != nil {
		WriteError(w, http.StatusInternalServerError, "update_launch_failed", err.Error())
		return
	}

	WriteJSON(w, http.StatusAccepted, map[string]any{
		"status":         "installing",
		"installer_path": installerPath,
		"message":        "Update installer started. GoLedgerly will close and reopen after updating.",
	})

	if h.cfg.OnShutdown != nil {
		go func() {
			time.Sleep(350 * time.Millisecond)
			h.cfg.OnShutdown("app_update")
		}()
	}
}
