//go:build !windows

package main

import (
	"context"
	"log/slog"
)

func runTrayLoop(ctx context.Context, _ context.CancelFunc, _, _ string, _ func(), _ *slog.Logger) {
	<-ctx.Done()
}
