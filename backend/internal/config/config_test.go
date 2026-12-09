package config

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestDefaultConfigValid(t *testing.T) {
	cfg := DefaultConfig()
	if err := cfg.Validate(); err != nil {
		t.Fatalf("expected default config to be valid, got: %v", err)
	}
	if cfg.Host != "127.0.0.1" {
		t.Fatalf("expected default host 127.0.0.1, got %s", cfg.Host)
	}
	if !strings.Contains(cfg.DBPath, filepath.Join("GoLedgerly", "data", "goledgerly.db")) {
		t.Fatalf("expected Documents\\GoLedgerly\\data\\goledgerly.db default path, got %s", cfg.DBPath)
	}
}

func TestEnvOverridesAndEnsureDirectories(t *testing.T) {
	tmp := t.TempDir()
	dbPath := filepath.Join(tmp, "Shop Data (GST)", "goledgerly.db")
	bakDir := filepath.Join(tmp, "Shop Backups")
	t.Setenv("GOLEDGERLY_DB_PATH", dbPath)
	t.Setenv("GOLEDGERLY_BACKUP_DIR", bakDir)

	cfg, err := LoadFromEnv()
	if err != nil {
		t.Fatalf("LoadFromEnv failed: %v", err)
	}
	if !cfg.DBPathExplicit || !cfg.BackupDirExplicit {
		t.Fatal("expected explicit override flags to be true")
	}
	if err := cfg.EnsureDirectories(); err != nil {
		t.Fatalf("EnsureDirectories failed: %v", err)
	}
}

func TestValidateRejectsNetworkShareDBPath(t *testing.T) {
	cfg := DefaultConfig()
	cfg.DBPath = `\\fileserver\shared\goledgerly.db`
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected UNC network share path to be rejected")
	}
}

func TestValidateRejectsWildcardCORSWithCredentials(t *testing.T) {
	cfg := DefaultConfig()
	cfg.AllowedOrigins = []string{"*"}
	cfg.AllowCredentials = true
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected wildcard CORS with credentials to be rejected")
	}
}

func TestValidateLANModeRequiresAuthSecretAndOrigins(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Mode = ModeLAN
	cfg.Host = "0.0.0.0"
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected LAN mode without auth secret to be rejected")
	}

	cfg.AuthSecret = "super-secret-lan-key-1234"
	cfg.AllowedOrigins = nil
	if err := cfg.Validate(); err == nil {
		t.Fatal("expected LAN mode without explicit origins to be rejected")
	}

	cfg.AllowedOrigins = []string{"http://192.168.1.10:5173"}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("expected valid LAN config, got: %v", err)
	}
}
