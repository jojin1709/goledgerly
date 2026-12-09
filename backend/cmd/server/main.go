package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"goledgerly/internal/backup"
	"goledgerly/internal/config"
	"goledgerly/internal/db"
	"goledgerly/internal/server"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"
	"time"
)

func main() {
	cfg, cfgErr := config.LoadFromEnv()
	if cfgErr != nil {
		// Fall back to default log dir if config failed validation.
		fallback := config.DefaultConfig()
		logger, closeLog := initLogger(fallback.LogDir)
		defer closeLog()
		logger.Error("invalid configuration", "error", cfgErr)
		showErrorDialog("GoLedgerly Startup Error", fmt.Sprintf("Invalid configuration:\n%v", cfgErr))
		os.Exit(1)
	}

	defaultOpenBrowser := cfg.Mode == config.ModeLocal && server.HasEmbeddedUI()
	openBrowser := flag.Bool("open-browser", defaultOpenBrowser, "Open default web browser when server is ready")
	noTray := flag.Bool("no-tray", false, "Disable native Windows system tray icon")
	flag.Parse()

	if err := cfg.EnsureDirectories(); err != nil {
		logger, closeLog := initLogger("")
		defer closeLog()
		logger.Error("failed to create data directories", "error", err)
		showErrorDialog("GoLedgerly Startup Error", fmt.Sprintf("Could not create data directories:\n%v", err))
		os.Exit(1)
	}

	logger, closeLog := initLogger(cfg.LogDir)
	defer closeLog()

	logger.Info("initializing GoLedgerly",
		"version", cfg.Version,
		"mode", cfg.Mode,
		"data_dir", cfg.DataDir,
		"db_path", cfg.DBPath,
		"backup_dir", cfg.BackupDir,
	)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// Safe Phase 4 -> Phase 5 legacy database migration (skipped if GOLEDGERLY_DB_PATH is explicit).
	legacyCandidates := discoverLegacyDBCandidates()
	if migratedFrom, err := db.MigrateLegacyDatabaseIfNeeded(ctx, cfg.DBPath, cfg.BackupDir, legacyCandidates, cfg.DBPathExplicit, logger); err != nil {
		logger.Error("legacy database migration failed", "error", err)
		showErrorDialog("GoLedgerly Database Migration Error", fmt.Sprintf("Failed to migrate existing database:\n%v", err))
		os.Exit(1)
	} else if migratedFrom != "" {
		logger.Info("legacy database migrated safely", "source", migratedFrom, "destination", cfg.DBPath)
	}

	conn, err := db.Open(ctx, db.Options{
		Path:          cfg.DBPath,
		BusyTimeoutMs: cfg.DBBusyTimeoutMs,
	})
	if err != nil {
		logger.Error("failed to initialize database", "error", err)
		showErrorDialog("GoLedgerly Database Error", fmt.Sprintf("Failed to open database:\n%v", err))
		os.Exit(1)
	}
	defer conn.Close()

	if err := db.CheckIntegrity(ctx, conn); err != nil {
		logger.Error("database integrity check failed on startup", "error", err)
		showErrorDialog("GoLedgerly Integrity Error", fmt.Sprintf("Database integrity check failed:\n%v", err))
		os.Exit(1)
	}

	backupMgr := backup.NewManager(conn, cfg.DBPath, cfg.BackupDir, cfg.BackupRetentionCount, logger)
	backupMgr.StartScheduler(ctx, cfg.BackupInterval)

	rootHandler, _, err := server.BuildRouterWithBackup(ctx, conn, cfg, backupMgr, logger)
	if err != nil {
		logger.Error("failed to initialize application router", "error", err)
		showErrorDialog("GoLedgerly Startup Error", fmt.Sprintf("Failed to initialize application:\n%v", err))
		os.Exit(1)
	}

	srv := &http.Server{
		Addr:         cfg.Address(),
		Handler:      rootHandler,
		ReadTimeout:  cfg.ReadTimeout,
		WriteTimeout: cfg.WriteTimeout,
		IdleTimeout:  cfg.IdleTimeout,
	}

	serverErrCh := make(chan error, 1)
	go func() {
		logger.Info("starting GoLedgerly HTTP server",
			"address", cfg.Address(),
			"mode", cfg.Mode,
			"embedded_ui", server.HasEmbeddedUI(),
		)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErrCh <- err
			logger.Error("http server error", "error", err)
			stop()
		}
		close(serverErrCh)
	}()

	displayHost := cfg.Host
	if displayHost == "" || displayHost == "0.0.0.0" {
		displayHost = "127.0.0.1"
	}
	appURL := fmt.Sprintf("http://%s:%d", displayHost, cfg.Port)

	if *openBrowser {
		go waitAndOpenBrowser(ctx, appURL, logger)
	}

	useTray := !*noTray && cfg.Mode == config.ModeLocal && !isHeadlessEnv()
	if useTray {
		runTrayLoop(ctx, stop, appURL, cfg.DataDir, logger)
	} else {
		<-ctx.Done()
	}

	if srvErr := <-serverErrCh; srvErr != nil {
		showErrorDialog("GoLedgerly Server Error", fmt.Sprintf("HTTP server failed on %s:\n%v", cfg.Address(), srvErr))
		os.Exit(1)
	}

	logger.Info("shutting down GoLedgerly server")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("graceful shutdown failed", "error", err)
	}
}

func initLogger(logDir string) (*slog.Logger, func()) {
	var writers []io.Writer
	writers = append(writers, os.Stdout)

	var logFile *os.File
	if logDir != "" {
		if err := os.MkdirAll(logDir, 0o755); err == nil {
			logPath := filepath.Join(logDir, "goledgerly.log")
			if f, openErr := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644); openErr == nil {
				logFile = f
				writers = append(writers, f)
			}
		}
	}

	logger := slog.New(slog.NewJSONHandler(io.MultiWriter(writers...), &slog.HandlerOptions{Level: slog.LevelInfo}))
	closeFn := func() {
		if logFile != nil {
			_ = logFile.Close()
		}
	}
	return logger, closeFn
}

func discoverLegacyDBCandidates() []string {
	var candidates []string
	if exePath, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exePath)
		candidates = append(candidates, filepath.Join(exeDir, "data", "goledgerly.db"))
	}
	candidates = append(candidates, filepath.Join(".", "data", "goledgerly.db"))
	return candidates
}

func isHeadlessEnv() bool {
	return os.Getenv("CI") != "" || os.Getenv("GOLEDGERLY_HEADLESS") == "1"
}

func waitAndOpenBrowser(ctx context.Context, appURL string, logger *slog.Logger) {
	healthURL := appURL + "/api/v1/health"
	client := &http.Client{Timeout: 1 * time.Second}

	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if ctx.Err() != nil {
			return
		}
		resp, err := client.Get(healthURL)
		if err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				if launchErr := launchBrowser(appURL); launchErr != nil {
					logger.Warn("failed to open browser automatically", "url", appURL, "error", launchErr)
				}
				return
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(150 * time.Millisecond):
		}
	}
}

func launchBrowser(url string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	return cmd.Start()
}
