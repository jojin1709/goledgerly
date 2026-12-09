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
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"sync/atomic"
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

	headless := flag.Bool("headless", false, "Run server without opening the native desktop window")
	noTray := flag.Bool("no-tray", false, "Disable native Windows system tray icon")
	flag.Parse()
	suppressDialogs := *headless || isHeadlessEnv()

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

	// Ensure Windows child processes (e.g. msedgewebview2.exe) terminate when GoLedgerly exits.
	_ = assignProcessKillOnCloseJob(logger)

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

	if err := db.CheckIntegrity(ctx, conn); err != nil {
		_ = conn.Close()
		logger.Error("database integrity check failed on startup", "error", err)
		showErrorDialog("GoLedgerly Integrity Error", fmt.Sprintf("Database integrity check failed:\n%v", err))
		os.Exit(1)
	}

	backupMgr := backup.NewManager(conn, cfg.DBPath, cfg.BackupDir, cfg.BackupRetentionCount, logger)
	backupMgr.StartScheduler(ctx, cfg.BackupInterval)

	var shutdownMgr *shutdownManager
	cfg.OnShutdown = func(reason string) {
		if shutdownMgr != nil {
			_ = shutdownMgr.Shutdown(reason)
		}
	}

	rootHandler, _, err := server.BuildRouterWithBackup(ctx, conn, cfg, backupMgr, logger)
	if err != nil {
		stop()
		_ = backupMgr.Wait(context.Background())
		_ = conn.Close()
		logger.Error("failed to initialize application router", "error", err)
		showErrorDialog("GoLedgerly Startup Error", fmt.Sprintf("Failed to initialize application:\n%v", err))
		os.Exit(1)
	}

	useDesktopWindow := runtime.GOOS == "windows" && !*headless && cfg.Mode == config.ModeLocal && server.HasEmbeddedUI() && !isHeadlessEnv()
	useTray := !*noTray && cfg.Mode == config.ModeLocal && !isHeadlessEnv()

	var activeWin atomic.Pointer[desktopWindow]
	var trayWgDone chan struct{}

	ln, listenErr := net.Listen("tcp", cfg.Address())

	srv := &http.Server{
		Addr:         cfg.Address(),
		Handler:      rootHandler,
		ReadTimeout:  cfg.ReadTimeout,
		WriteTimeout: cfg.WriteTimeout,
		IdleTimeout:  cfg.IdleTimeout,
	}

	shutdownMgr = newShutdownManager(
		logger,
		stop,
		srv,
		ln,
		cfg.ShutdownTimeout,
		func() {
			if w := activeWin.Load(); w != nil {
				w.Close()
			}
		},
		func(wCtx context.Context) error {
			err := backupMgr.Wait(wCtx)
			if trayWgDone != nil {
				select {
				case <-trayWgDone:
				case <-wCtx.Done():
					if err == nil {
						err = wCtx.Err()
					}
				}
			}
			return err
		},
		conn.Close,
	)

	if listenErr != nil {
		logger.Error("failed to bind TCP listener", "address", cfg.Address(), "error", listenErr)
		_ = shutdownMgr.Shutdown("port_unavailable")
		showStartupError(suppressDialogs, "GoLedgerly — Port Unavailable",
			fmt.Sprintf("Could not start GoLedgerly on %s because the port is already in use or blocked.\n\nPlease close any other application using port %d (or set GOLEDGERLY_PORT) and try again.\n\nDetails: %v", cfg.Address(), cfg.Port, listenErr),
		)
		os.Exit(1)
	}

	serverErrCh := make(chan error, 1)
	go func() {
		logger.Info("starting GoLedgerly HTTP server",
			"address", cfg.Address(),
			"mode", cfg.Mode,
			"embedded_ui", server.HasEmbeddedUI(),
		)
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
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

	onOpenWindow := func() {
		if w := activeWin.Load(); w != nil {
			w.Focus()
		}
	}

	exitReason := "signal_or_normal_exit"
	if useDesktopWindow {
		wvVer, ok := isWebView2RuntimeAvailable()
		if !ok {
			logger.Error("Microsoft Edge WebView2 Runtime is not installed")
			_ = shutdownMgr.Shutdown("webview2_runtime_missing")
			showStartupError(suppressDialogs, "GoLedgerly — WebView2 Runtime Required",
				"Microsoft Edge WebView2 Runtime is required to run GoLedgerly Desktop.\n\n"+
					"GoLedgerly does not open external web browsers.\n\n"+
					"Please install the Microsoft Edge WebView2 Evergreen Bootstrapper from:\n"+
					"https://go.microsoft.com/fwlink/p/?LinkId=2124703\n\n"+
					"Or re-run GoLedgerly-Setup to install WebView2 automatically.",
			)
			os.Exit(1)
		}
		logger.Info("detected WebView2 Runtime", "version", wvVer)

		if !waitForServerReady(ctx, appURL, 10*time.Second) {
			logger.Error("local backend did not become healthy in time", "url", appURL)
			_ = shutdownMgr.Shutdown("server_unhealthy")
			showErrorDialog("GoLedgerly Startup Error", fmt.Sprintf("Local server failed to start on %s.", cfg.Address()))
			os.Exit(1)
		}

		if useTray {
			trayWgDone = make(chan struct{})
			go func() {
				defer close(trayWgDone)
				runTrayLoop(ctx, stop, appURL, cfg.DataDir, onOpenWindow, logger)
			}()
		}

		if err := runDesktopWindow(ctx, stop, appURL, logger, func(win *desktopWindow) {
			activeWin.Store(win)
		}); err != nil {
			logger.Error("desktop window failed", "error", err)
			_ = shutdownMgr.Shutdown("desktop_window_error")
			showErrorDialog("GoLedgerly Desktop Error", fmt.Sprintf("Failed to open GoLedgerly desktop window:\n%v", err))
			os.Exit(1)
		}
		exitReason = "desktop_window_closed"
	} else if useTray {
		runTrayLoop(ctx, stop, appURL, cfg.DataDir, onOpenWindow, logger)
		exitReason = "tray_or_signal_exit"
	} else {
		<-ctx.Done()
	}

	_ = shutdownMgr.Shutdown(exitReason)

	if srvErr := <-serverErrCh; srvErr != nil {
		showErrorDialog("GoLedgerly Server Error", fmt.Sprintf("HTTP server failed on %s:\n%v", cfg.Address(), srvErr))
		os.Exit(1)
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

func showStartupError(suppressDialog bool, title, message string) {
	if suppressDialog {
		return
	}
	showErrorDialog(title, message)
}

func isHeadlessEnv() bool {
	return os.Getenv("CI") != "" || os.Getenv("GOLEDGERLY_HEADLESS") == "1"
}

func waitForServerReady(ctx context.Context, appURL string, timeout time.Duration) bool {
	healthURL := appURL + "/api/v1/health"
	client := &http.Client{Timeout: 1 * time.Second}

	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if ctx.Err() != nil {
			return false
		}
		resp, err := client.Get(healthURL)
		if err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return true
			}
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(100 * time.Millisecond):
		}
	}
	return false
}
