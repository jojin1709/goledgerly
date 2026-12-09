//go:build windows

package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"
)

func TestIsWebView2RuntimeAvailable_FixedFolderOverride(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("WEBVIEW2_BROWSER_EXECUTABLE_FOLDER", tmp)

	ver, ok := isWebView2RuntimeAvailable()
	if !ok {
		t.Fatalf("expected WebView2 runtime to be detected via fixed folder override")
	}
	if ver != "fixed:"+tmp {
		t.Fatalf("unexpected version %q, want %q", ver, "fixed:"+tmp)
	}
}

func TestIsWebView2RuntimeAvailable_InvalidFixedFolderFallsBackToRegistry(t *testing.T) {
	t.Setenv("WEBVIEW2_BROWSER_EXECUTABLE_FOLDER", filepathMissing(t))
	// Just ensure it does not panic and returns a boolean.
	_, _ = isWebView2RuntimeAvailable()
}

func filepathMissing(t *testing.T) string {
	t.Helper()
	d := t.TempDir()
	_ = os.RemoveAll(d)
	return d
}

func TestWaitForServerReady(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/health" {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"status":"healthy"}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	if !waitForServerReady(context.Background(), srv.URL, 2*time.Second) {
		t.Fatalf("expected waitForServerReady to succeed for healthy server")
	}
}
