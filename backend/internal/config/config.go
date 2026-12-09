package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// AppVersion is overridden at build time via -ldflags "-X goledgerly/internal/config.AppVersion=...".
var AppVersion = "1.2.0"

// ServerMode defines how the GoLedgerly HTTP server binds and enforces security.
type ServerMode string

const (
	ModeLocal ServerMode = "local"
	ModeLAN   ServerMode = "lan"
)

// Config holds all runtime configuration for the GoLedgerly backend.
type Config struct {
	AppName              string
	Version              string
	Mode                 ServerMode
	Host                 string
	Port                 int
	DataDir              string
	DBPath               string
	DBPathExplicit       bool
	DBBusyTimeoutMs      int
	BackupDir            string
	BackupDirExplicit    bool
	LogDir               string
	BackupRetentionCount int
	BackupInterval       time.Duration
	AllowedOrigins       []string
	AllowCredentials     bool
	AuthSecret           string
	LogLevel             string
	ReadTimeout          time.Duration
	WriteTimeout         time.Duration
	IdleTimeout          time.Duration
	ShutdownTimeout      time.Duration
	OnShutdown           func(reason string) `json:"-"`
}

// DefaultDataRoot returns the safe persistent data directory under Documents\GoLedgerly.
func DefaultDataRoot() (string, error) {
	docs, err := resolveDocumentsDir()
	if err != nil {
		return "", fmt.Errorf("resolve Documents directory: %w", err)
	}
	return filepath.Join(docs, "GoLedgerly"), nil
}

// DefaultConfig returns safe defaults using %USERPROFILE%\Documents\GoLedgerly
// for persistent accounting data and backups.
func DefaultConfig() Config {
	dataRoot, err := DefaultDataRoot()
	if err != nil {
		dataRoot = filepath.Join(".", "GoLedgerlyData")
	}
	return Config{
		AppName:              "GoLedgerly",
		Version:              AppVersion,
		Mode:                 ModeLocal,
		Host:                 "127.0.0.1",
		Port:                 8080,
		DataDir:              dataRoot,
		DBPath:               filepath.Join(dataRoot, "data", "goledgerly.db"),
		DBBusyTimeoutMs:      5000,
		BackupDir:            filepath.Join(dataRoot, "backups"),
		LogDir:               filepath.Join(dataRoot, "logs"),
		BackupRetentionCount: 14,
		BackupInterval:       24 * time.Hour,
		AllowedOrigins:       []string{"http://localhost:5173", "http://127.0.0.1:5173"},
		AllowCredentials:     true,
		LogLevel:             "info",
		ReadTimeout:          15 * time.Second,
		WriteTimeout:         30 * time.Second,
		IdleTimeout:          60 * time.Second,
		ShutdownTimeout:      10 * time.Second,
	}
}

// LoadFromEnv loads configuration from environment variables on top of DefaultConfig.
func LoadFromEnv() (Config, error) {
	cfg := DefaultConfig()

	if v := strings.TrimSpace(os.Getenv("GOLEDGERLY_MODE")); v != "" {
		cfg.Mode = ServerMode(strings.ToLower(v))
		if cfg.Mode == ModeLAN && strings.TrimSpace(os.Getenv("GOLEDGERLY_HOST")) == "" {
			cfg.Host = "0.0.0.0"
		}
	}
	if v := strings.TrimSpace(os.Getenv("GOLEDGERLY_HOST")); v != "" {
		cfg.Host = v
	}
	if v := strings.TrimSpace(os.Getenv("GOLEDGERLY_PORT")); v != "" {
		port, err := strconv.Atoi(v)
		if err != nil || port < 1 || port > 65535 {
			return Config{}, fmt.Errorf("invalid GOLEDGERLY_PORT %q", v)
		}
		cfg.Port = port
	}
	if v := strings.TrimSpace(os.Getenv("GOLEDGERLY_DB_PATH")); v != "" {
		cfg.DBPath = v
		cfg.DBPathExplicit = true
		cfg.DataDir = filepath.Dir(filepath.Dir(v))
		if !cfg.BackupDirExplicit {
			cfg.LogDir = filepath.Join(filepath.Dir(v), "logs")
		}
	}
	if v := strings.TrimSpace(os.Getenv("GOLEDGERLY_DB_BUSY_TIMEOUT_MS")); v != "" {
		ms, err := strconv.Atoi(v)
		if err != nil || ms < 100 {
			return Config{}, fmt.Errorf("invalid GOLEDGERLY_DB_BUSY_TIMEOUT_MS %q", v)
		}
		cfg.DBBusyTimeoutMs = ms
	}
	if v := strings.TrimSpace(os.Getenv("GOLEDGERLY_BACKUP_DIR")); v != "" {
		cfg.BackupDir = v
		cfg.BackupDirExplicit = true
	}
	if v := strings.TrimSpace(os.Getenv("GOLEDGERLY_LOG_DIR")); v != "" {
		cfg.LogDir = v
	}
	if v := strings.TrimSpace(os.Getenv("GOLEDGERLY_BACKUP_RETENTION")); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			return Config{}, fmt.Errorf("invalid GOLEDGERLY_BACKUP_RETENTION %q", v)
		}
		cfg.BackupRetentionCount = n
	}
	if v := strings.TrimSpace(os.Getenv("GOLEDGERLY_ALLOWED_ORIGINS")); v != "" {
		parts := strings.Split(v, ",")
		origins := make([]string, 0, len(parts))
		for _, p := range parts {
			trimmed := strings.TrimSpace(p)
			if trimmed != "" {
				origins = append(origins, trimmed)
			}
		}
		cfg.AllowedOrigins = origins
	}
	if v := strings.TrimSpace(os.Getenv("GOLEDGERLY_AUTH_SECRET")); v != "" {
		cfg.AuthSecret = v
	}
	if v := strings.TrimSpace(os.Getenv("GOLEDGERLY_LOG_LEVEL")); v != "" {
		cfg.LogLevel = strings.ToLower(v)
	}

	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// Validate enforces security, network-share, and CORS invariants.
func (c Config) Validate() error {
	if c.Mode != ModeLocal && c.Mode != ModeLAN {
		return fmt.Errorf("unsupported mode %q: must be %q or %q", c.Mode, ModeLocal, ModeLAN)
	}
	if c.Port < 1 || c.Port > 65535 {
		return fmt.Errorf("invalid port %d", c.Port)
	}
	if strings.TrimSpace(c.DBPath) == "" {
		return errors.New("db path must not be empty")
	}
	if isNetworkSharePath(c.DBPath) {
		return fmt.Errorf("db path %q appears to be a network share; SQLite must reside on local disk", c.DBPath)
	}
	if strings.TrimSpace(c.BackupDir) == "" {
		return errors.New("backup directory must not be empty")
	}
	if c.BackupRetentionCount < 1 {
		return errors.New("backup retention count must be at least 1")
	}
	for _, origin := range c.AllowedOrigins {
		if origin == "*" && c.AllowCredentials {
			return errors.New("wildcard origin '*' cannot be used with credentialed CORS requests")
		}
	}
	if c.Mode == ModeLAN {
		if len(c.AuthSecret) < 16 {
			return errors.New("lan mode requires GOLEDGERLY_AUTH_SECRET of at least 16 characters")
		}
		if len(c.AllowedOrigins) == 0 {
			return errors.New("lan mode requires explicit GOLEDGERLY_ALLOWED_ORIGINS")
		}
	}
	return nil
}

// EnsureDirectories creates the database parent, backup, and log directories.
func (c Config) EnsureDirectories() error {
	dirs := []string{
		filepath.Dir(c.DBPath),
		c.BackupDir,
	}
	if strings.TrimSpace(c.LogDir) != "" {
		dirs = append(dirs, c.LogDir)
	}
	for _, d := range dirs {
		if d == "" || d == "." {
			continue
		}
		if err := os.MkdirAll(d, 0o755); err != nil {
			return fmt.Errorf("create directory %q: %w", d, err)
		}
	}
	return nil
}

// Address returns host:port for net/http Server.
func (c Config) Address() string {
	return fmt.Sprintf("%s:%d", c.Host, c.Port)
}

func isNetworkSharePath(p string) bool {
	cleaned := strings.TrimSpace(p)
	return strings.HasPrefix(cleaned, `\\`) || strings.HasPrefix(cleaned, "//")
}
