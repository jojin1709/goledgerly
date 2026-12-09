package updater

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCheckForUpdate_NewerVersionAvailable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(githubRelease{
			TagName:     "v1.2.0",
			Name:        "GoLedgerly v1.2.0",
			Body:        "New GST features and bug fixes.",
			HTMLURL:     "https://github.com/jojin1709/goledgerly/releases/tag/v1.2.0",
			PublishedAt: "2026-12-10T10:00:00Z",
			Assets: []githubAsset{
				{
					Name:               "GoLedgerly.exe",
					Size:               12000000,
					BrowserDownloadURL: "https://github.com/jojin1709/goledgerly/releases/download/v1.2.0/GoLedgerly.exe",
				},
				{
					Name:               "GoLedgerly-Setup-1.2.0.exe",
					Size:               14000000,
					BrowserDownloadURL: "https://github.com/jojin1709/goledgerly/releases/download/v1.2.0/GoLedgerly-Setup-1.2.0.exe",
				},
			},
		})
	}))
	defer srv.Close()

	info, err := CheckForUpdate(context.Background(), "1.1.0", srv.URL, srv.Client())
	if err != nil {
		t.Fatalf("CheckForUpdate: %v", err)
	}
	if !info.UpdateAvailable {
		t.Fatalf("expected UpdateAvailable=true for 1.1.0 -> 1.2.0")
	}
	if info.LatestVersion != "1.2.0" {
		t.Fatalf("expected LatestVersion=1.2.0, got %q", info.LatestVersion)
	}
	if info.AssetName != "GoLedgerly-Setup-1.2.0.exe" {
		t.Fatalf("expected setup installer to be preferred, got %q", info.AssetName)
	}
}

func TestCheckForUpdate_AlreadyUpToDate(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(githubRelease{
			TagName: "v1.1.0",
			HTMLURL: "https://github.com/jojin1709/goledgerly/releases/tag/v1.1.0",
		})
	}))
	defer srv.Close()

	info, err := CheckForUpdate(context.Background(), "1.1.0", srv.URL, srv.Client())
	if err != nil {
		t.Fatalf("CheckForUpdate: %v", err)
	}
	if info.UpdateAvailable {
		t.Fatalf("expected UpdateAvailable=false when versions match")
	}
}

func TestIsAllowedDownloadURL(t *testing.T) {
	if !IsAllowedDownloadURL("https://github.com/jojin1709/goledgerly/releases/download/v1.2.0/GoLedgerly-Setup-1.2.0.exe") {
		t.Fatalf("expected official github release URL to be allowed")
	}
	if IsAllowedDownloadURL("https://evil.example.com/payload.exe") {
		t.Fatalf("expected untrusted URL to be rejected")
	}
}
