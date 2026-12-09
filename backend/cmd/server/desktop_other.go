//go:build !windows

package main

import (
	"context"
	"errors"
	"log/slog"
)

type desktopWindow struct{}

func (d *desktopWindow) Focus() {}

func (d *desktopWindow) Close() {}

func isWebView2RuntimeAvailable() (string, bool) {
	return "", false
}

func assignProcessKillOnCloseJob(_ *slog.Logger) uintptr {
	return 0
}

func runDesktopWindow(
	ctx context.Context,
	stop context.CancelFunc,
	appURL string,
	logger *slog.Logger,
	onReady func(win *desktopWindow),
) error {
	return errors.New("WebView2 desktop window is only supported on Windows")
}
