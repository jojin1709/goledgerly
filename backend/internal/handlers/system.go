package handlers

import (
	"context"
	"database/sql"
	"goledgerly/internal/config"
	"net/http"
	"runtime"
	"time"
)

// SystemHandler serves health and version endpoints.
type SystemHandler struct {
	db  *sql.DB
	cfg config.Config
}

// NewSystemHandler constructs a SystemHandler with injected dependencies.
func NewSystemHandler(db *sql.DB, cfg config.Config) *SystemHandler {
	return &SystemHandler{db: db, cfg: cfg}
}

// RegisterRoutes registers Phase 1 system routes on the standard net/http ServeMux.
func (h *SystemHandler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/health", h.Health)
	mux.HandleFunc("GET /api/v1/version", h.Version)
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
