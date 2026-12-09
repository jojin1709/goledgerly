package main

import (
	"context"
	"goledgerly/internal/backup"
	"goledgerly/internal/db"
	"io"
	"log/slog"
	"net"
	"net/http"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestShutdownManager_IdempotentConcurrentCalls(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	srv := &http.Server{Handler: http.NewServeMux()}
	go func() { _ = srv.Serve(ln) }()

	var winCalls, workerCalls, dbCalls atomic.Int32
	mgr := newShutdownManager(
		slog.New(slog.NewTextHandler(io.Discard, nil)),
		cancel,
		srv,
		ln,
		2*time.Second,
		func() { winCalls.Add(1) },
		func(context.Context) error { workerCalls.Add(1); return nil },
		func() error { dbCalls.Add(1); return nil },
	)

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := mgr.Shutdown("concurrent_exit"); err != nil {
				t.Errorf("unexpected shutdown error: %v", err)
			}
		}()
	}
	wg.Wait()

	if ctx.Err() == nil {
		t.Fatalf("expected root context to be cancelled")
	}
	if winCalls.Load() != 1 || workerCalls.Load() != 1 || dbCalls.Load() != 1 {
		t.Fatalf("expected each cleanup hook to run exactly once, got win=%d worker=%d db=%d",
			winCalls.Load(), workerCalls.Load(), dbCalls.Load())
	}
}

func TestShutdownManager_ActiveRequestFinishesBeforeDBClose(t *testing.T) {
	_, cancel := context.WithCancel(context.Background())
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}

	reqStarted := make(chan struct{})
	var dbClosedBeforeReqDone atomic.Bool
	var reqDone atomic.Bool

	mux := http.NewServeMux()
	mux.HandleFunc("/slow", func(w http.ResponseWriter, r *http.Request) {
		close(reqStarted)
		time.Sleep(150 * time.Millisecond)
		reqDone.Store(true)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	srv := &http.Server{Handler: mux}
	go func() { _ = srv.Serve(ln) }()

	mgr := newShutdownManager(
		slog.New(slog.NewTextHandler(io.Discard, nil)),
		cancel,
		srv,
		ln,
		3*time.Second,
		nil,
		nil,
		func() error {
			if !reqDone.Load() {
				dbClosedBeforeReqDone.Store(true)
			}
			return nil
		},
	)

	respCh := make(chan int, 1)
	go func() {
		resp, err := http.Get("http://" + ln.Addr().String() + "/slow")
		if err != nil {
			respCh <- 0
			return
		}
		_ = resp.Body.Close()
		respCh <- resp.StatusCode
	}()

	<-reqStarted
	if err := mgr.Shutdown("active_request"); err != nil {
		t.Fatalf("shutdown error: %v", err)
	}
	if code := <-respCh; code != http.StatusOK {
		t.Fatalf("expected active request to complete with 200, got %d", code)
	}
	if dbClosedBeforeReqDone.Load() {
		t.Fatalf("database was closed before active HTTP request completed")
	}

	// Verify listener is released and port can be rebound.
	rebind, err := net.Listen("tcp", ln.Addr().String())
	if err != nil {
		t.Fatalf("expected port %s to be released after shutdown: %v", ln.Addr().String(), err)
	}
	_ = rebind.Close()
}

func TestShutdownManager_TimeoutForcesCloseAndReleasesPort(t *testing.T) {
	_, cancel := context.WithCancel(context.Background())
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}

	reqStarted := make(chan struct{})
	releaseReq := make(chan struct{})
	defer close(releaseReq)

	mux := http.NewServeMux()
	mux.HandleFunc("/hung", func(w http.ResponseWriter, r *http.Request) {
		close(reqStarted)
		select {
		case <-releaseReq:
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
		}
	})

	srv := &http.Server{Handler: mux}
	go func() { _ = srv.Serve(ln) }()

	var dbClosed atomic.Bool
	mgr := newShutdownManager(
		slog.New(slog.NewTextHandler(io.Discard, nil)),
		cancel,
		srv,
		ln,
		150*time.Millisecond,
		nil,
		nil,
		func() error {
			dbClosed.Store(true)
			return nil
		},
	)

	go func() {
		_, _ = http.Get("http://" + ln.Addr().String() + "/hung")
	}()
	<-reqStarted

	err = mgr.Shutdown("timeout_test")
	if err == nil {
		t.Fatalf("expected shutdown timeout error when request hung past deadline")
	}
	if !dbClosed.Load() {
		t.Fatalf("expected DB close to still run after forced HTTP server close")
	}

	rebind, err := net.Listen("tcp", ln.Addr().String())
	if err != nil {
		t.Fatalf("expected port to be released after forced close: %v", err)
	}
	_ = rebind.Close()
}

func TestShutdownManager_WaitsForBackupAndPreservesDBIntegrity(t *testing.T) {
	tmp := t.TempDir()
	dbPath := filepath.Join(tmp, "goledgerly.db")
	backupDir := filepath.Join(tmp, "backups")

	ctx, cancel := context.WithCancel(context.Background())
	conn, err := db.Open(ctx, db.Options{Path: dbPath, BusyTimeoutMs: 5000})
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	bMgr := backup.NewManager(conn, dbPath, backupDir, 5, logger)
	bMgr.StartScheduler(ctx, 10*time.Millisecond)

	// Let scheduler run or trigger a concurrent manual backup.
	time.Sleep(40 * time.Millisecond)

	mgr := newShutdownManager(
		logger,
		cancel,
		nil,
		nil,
		5*time.Second,
		nil,
		bMgr.Wait,
		conn.Close,
	)

	if err := mgr.Shutdown("backup_shutdown"); err != nil {
		t.Fatalf("shutdown with active backup scheduler failed: %v", err)
	}

	// Reopen DB after shutdown to confirm integrity and immediate relaunchability.
	conn2, err := db.Open(context.Background(), db.Options{Path: dbPath, BusyTimeoutMs: 5000})
	if err != nil {
		t.Fatalf("reopen db after shutdown: %v", err)
	}
	defer conn2.Close()
	if err := db.CheckIntegrity(context.Background(), conn2); err != nil {
		t.Fatalf("integrity check failed after relaunch: %v", err)
	}
}
