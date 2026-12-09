package server

import (
	"context"
	"encoding/json"
	"goledgerly/internal/config"
	"goledgerly/internal/db"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
)

func TestOpenAPIAndSwaggerEndpoints(t *testing.T) {
	tmp := t.TempDir()
	conn, err := db.Open(context.Background(), db.Options{Path: filepath.Join(tmp, "test.db")})
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer conn.Close()

	cfg := config.DefaultConfig()
	cfg.DBPath = filepath.Join(tmp, "test.db")
	cfg.BackupDir = filepath.Join(tmp, "backups")
	cfg.LogDir = filepath.Join(tmp, "logs")

	handler, _, err := BuildRouter(context.Background(), conn, cfg, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatalf("BuildRouter: %v", err)
	}

	for _, ep := range []string{"/api/v1/openapi.json", "/api/v1/swagger.json"} {
		req := httptest.NewRequest(http.MethodGet, ep, nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s returned status %d", ep, rec.Code)
		}
		var doc map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
			t.Fatalf("%s returned invalid JSON: %v", ep, err)
		}
		if doc["openapi"] != "3.0.3" {
			t.Fatalf("%s openapi=%v, want 3.0.3", ep, doc["openapi"])
		}
	}
}
