//go:build windows

package main

import (
	"context"
	_ "embed"
	"fmt"
	"log/slog"
	"runtime"

	"fyne.io/systray"
)

//go:embed goledgerly.ico
var trayIconBytes []byte

func runTrayLoop(ctx context.Context, stop context.CancelFunc, appURL, dataDir string, logger *slog.Logger) {
	trayDone := make(chan struct{})

	go func() {
		defer close(trayDone)
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()

		systray.Run(func() {
			if len(trayIconBytes) > 0 {
				systray.SetIcon(trayIconBytes)
			}
			systray.SetTitle("GoLedgerly")
			systray.SetTooltip(fmt.Sprintf("GoLedgerly — Running on %s", appURL))

			mOpen := systray.AddMenuItem("Open GoLedgerly", "Open GoLedgerly in your default web browser")
			mData := systray.AddMenuItem("Open Data & Backups Folder", "Open accounting data and backups folder")
			systray.AddSeparator()
			mExit := systray.AddMenuItem("Exit GoLedgerly", "Gracefully shut down GoLedgerly")

			go func() {
				for {
					select {
					case <-ctx.Done():
						systray.Quit()
						return
					case <-mOpen.ClickedCh:
						if err := launchBrowser(appURL); err != nil {
							logger.Warn("tray failed to open browser", "url", appURL, "error", err)
						}
					case <-mData.ClickedCh:
						if err := openFolderInExplorer(dataDir); err != nil {
							logger.Warn("tray failed to open data folder", "dir", dataDir, "error", err)
						}
					case <-mExit.ClickedCh:
						logger.Info("exit requested from system tray")
						stop()
						systray.Quit()
						return
					}
				}
			}()
		}, func() {
			logger.Info("system tray stopped")
		})
	}()

	select {
	case <-ctx.Done():
		systray.Quit()
		<-trayDone
	case <-trayDone:
		// If tray initialization failed or exited early, keep server alive until ctx.Done().
		<-ctx.Done()
	}
}
