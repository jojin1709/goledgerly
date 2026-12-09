package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"sync"
	"time"
)

type shutdownManager struct {
	once            sync.Once
	done            chan struct{}
	mu              sync.Mutex
	err             error
	logger          *slog.Logger
	cancel          context.CancelFunc
	srv             *http.Server
	listener        net.Listener
	shutdownTimeout time.Duration
	closeWindow     func()
	waitWorkers     func(context.Context) error
	closeDB         func() error
}

func newShutdownManager(
	logger *slog.Logger,
	cancel context.CancelFunc,
	srv *http.Server,
	listener net.Listener,
	shutdownTimeout time.Duration,
	closeWindow func(),
	waitWorkers func(context.Context) error,
	closeDB func() error,
) *shutdownManager {
	if logger == nil {
		logger = slog.Default()
	}
	if shutdownTimeout <= 0 {
		shutdownTimeout = 10 * time.Second
	}
	return &shutdownManager{
		done:            make(chan struct{}),
		logger:          logger,
		cancel:          cancel,
		srv:             srv,
		listener:        listener,
		shutdownTimeout: shutdownTimeout,
		closeWindow:     closeWindow,
		waitWorkers:     waitWorkers,
		closeDB:         closeDB,
	}
}

// Shutdown executes the full application teardown sequence at most once,
// regardless of how many exit paths trigger it concurrently.
func (s *shutdownManager) Shutdown(reason string) error {
	s.once.Do(func() {
		defer close(s.done)

		s.logger.Info("initiating application shutdown", "reason", reason)

		if s.cancel != nil {
			s.cancel()
		}
		if s.closeWindow != nil {
			s.closeWindow()
		}

		var errs []error

		// 1. Gracefully drain active HTTP requests, then force-close if timed out.
		if s.srv != nil {
			httpCtx, httpCancel := context.WithTimeout(context.Background(), s.shutdownTimeout)
			if err := s.srv.Shutdown(httpCtx); err != nil {
				s.logger.Warn("http graceful shutdown timed out or failed; forcing close", "error", err)
				errs = append(errs, err)
				if closeErr := s.srv.Close(); closeErr != nil && !errors.Is(closeErr, http.ErrServerClosed) {
					errs = append(errs, closeErr)
				}
			}
			httpCancel()
		}

		// Ensure the TCP listener is released even if Serve was never started.
		if s.listener != nil {
			if err := s.listener.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
				errs = append(errs, err)
			}
		}

		// 2. Wait for background workers (backup scheduler, tray loop, etc.) before closing SQLite.
		if s.waitWorkers != nil {
			workerCtx, workerCancel := context.WithTimeout(context.Background(), s.shutdownTimeout)
			if err := s.waitWorkers(workerCtx); err != nil {
				s.logger.Warn("background worker shutdown wait timed out", "error", err)
				errs = append(errs, err)
			}
			workerCancel()
		}

		// 3. Close SQLite database connections only after dependent workers have stopped.
		if s.closeDB != nil {
			if err := s.closeDB(); err != nil {
				s.logger.Error("failed to close database cleanly", "error", err)
				errs = append(errs, err)
			}
		}

		s.mu.Lock()
		s.err = errors.Join(errs...)
		s.mu.Unlock()

		if s.err != nil {
			s.logger.Warn("application shutdown completed with warnings", "error", s.err)
		} else {
			s.logger.Info("application shutdown completed cleanly")
		}
	})

	<-s.done
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.err
}
