//go:build !windows

package main

import "os/exec"

func showErrorDialog(title, message string) {
	// Non-Windows platforms rely on stderr/log file output.
	_, _ = title, message
}

func openFolderInExplorer(dir string) error {
	return exec.Command("xdg-open", dir).Start()
}
