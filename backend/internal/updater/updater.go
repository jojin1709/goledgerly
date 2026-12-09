package updater

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	DefaultLatestReleaseURL = "https://api.github.com/repos/jojin1709/goledgerly/releases/latest"
	maxInstallerBytes       = 150 * 1024 * 1024 // 150 MB safety cap
)

// UpdateInfo describes the current vs latest GitHub release.
type UpdateInfo struct {
	CurrentVersion  string `json:"current_version"`
	LatestVersion   string `json:"latest_version"`
	UpdateAvailable bool   `json:"update_available"`
	ReleaseName     string `json:"release_name"`
	ReleaseNotes    string `json:"release_notes"`
	PublishedAt     string `json:"published_at"`
	AssetName       string `json:"asset_name,omitempty"`
	AssetSizeBytes  int64  `json:"asset_size_bytes,omitempty"`
	DownloadURL     string `json:"download_url,omitempty"`
	HTMLURL         string `json:"html_url"`
}

type githubAsset struct {
	Name               string `json:"name"`
	Size               int64  `json:"size"`
	BrowserDownloadURL string `json:"browser_download_url"`
}

type githubRelease struct {
	TagName     string        `json:"tag_name"`
	Name        string        `json:"name"`
	Body        string        `json:"body"`
	HTMLURL     string        `json:"html_url"`
	PublishedAt string        `json:"published_at"`
	Draft       bool          `json:"draft"`
	Prerelease  bool          `json:"prerelease"`
	Assets      []githubAsset `json:"assets"`
}

// CheckForUpdate queries GitHub Releases (or releaseURL in tests) and compares versions.
func CheckForUpdate(ctx context.Context, currentVersion, releaseURL string, client *http.Client) (UpdateInfo, error) {
	if releaseURL == "" {
		releaseURL = DefaultLatestReleaseURL
	}
	if client == nil {
		client = &http.Client{Timeout: 12 * time.Second}
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, releaseURL, nil)
	if err != nil {
		return UpdateInfo{}, fmt.Errorf("create update check request: %w", err)
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "GoLedgerly/"+strings.TrimSpace(currentVersion))

	resp, err := client.Do(req)
	if err != nil {
		return UpdateInfo{}, fmt.Errorf("contact update server: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return UpdateInfo{}, fmt.Errorf("update server returned HTTP %d", resp.StatusCode)
	}

	var rel githubRelease
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2*1024*1024)).Decode(&rel); err != nil {
		return UpdateInfo{}, fmt.Errorf("decode release metadata: %w", err)
	}

	latest := normalizeVersion(rel.TagName)
	current := normalizeVersion(currentVersion)

	asset := pickWindowsAsset(rel.Assets)
	info := UpdateInfo{
		CurrentVersion:  current,
		LatestVersion:   latest,
		UpdateAvailable: compareSemver(latest, current) > 0,
		ReleaseName:     rel.Name,
		ReleaseNotes:    rel.Body,
		PublishedAt:     rel.PublishedAt,
		HTMLURL:         rel.HTMLURL,
	}
	if asset != nil {
		info.AssetName = asset.Name
		info.AssetSizeBytes = asset.Size
		info.DownloadURL = asset.BrowserDownloadURL
	}
	return info, nil
}

// IsAllowedDownloadURL restricts update downloads to official GitHub release hosts.
func IsAllowedDownloadURL(raw string) bool {
	return strings.HasPrefix(raw, "https://github.com/jojin1709/goledgerly/") ||
		strings.HasPrefix(raw, "https://objects.githubusercontent.com/") ||
		strings.HasPrefix(raw, "https://release-assets.githubusercontent.com/")
}

// DownloadInstaller downloads the update binary to a temp folder and validates its PE header.
func DownloadInstaller(ctx context.Context, downloadURL, assetName string, client *http.Client) (string, error) {
	if !IsAllowedDownloadURL(downloadURL) {
		return "", errors.New("download URL is not from the official GoLedgerly GitHub repository")
	}
	safeName := filepath.Base(strings.TrimSpace(assetName))
	if safeName == "" || safeName == "." || !strings.HasSuffix(strings.ToLower(safeName), ".exe") {
		return "", errors.New("invalid update installer filename")
	}
	if client == nil {
		client = &http.Client{Timeout: 2 * time.Minute}
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, downloadURL, nil)
	if err != nil {
		return "", fmt.Errorf("create download request: %w", err)
	}
	req.Header.Set("User-Agent", "GoLedgerly-Updater")

	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("download update: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download failed with HTTP %d", resp.StatusCode)
	}

	updateDir := filepath.Join(os.TempDir(), "GoLedgerlyUpdate")
	if err := os.MkdirAll(updateDir, 0o755); err != nil {
		return "", fmt.Errorf("create temp update directory: %w", err)
	}
	destPath := filepath.Join(updateDir, safeName)
	f, err := os.OpenFile(destPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return "", fmt.Errorf("create update file: %w", err)
	}

	written, copyErr := io.Copy(f, io.LimitReader(resp.Body, maxInstallerBytes))
	closeErr := f.Close()
	if copyErr != nil {
		_ = os.Remove(destPath)
		return "", fmt.Errorf("write update file: %w", copyErr)
	}
	if closeErr != nil {
		_ = os.Remove(destPath)
		return "", fmt.Errorf("close update file: %w", closeErr)
	}
	if written < 1024 {
		_ = os.Remove(destPath)
		return "", errors.New("downloaded update file is unexpectedly small")
	}

	// Verify Windows PE ("MZ") header.
	hdr := make([]byte, 2)
	rf, err := os.Open(destPath)
	if err != nil {
		return "", err
	}
	_, readErr := io.ReadFull(rf, hdr)
	_ = rf.Close()
	if readErr != nil || hdr[0] != 'M' || hdr[1] != 'Z' {
		_ = os.Remove(destPath)
		return "", errors.New("downloaded file is not a valid Windows executable")
	}

	return destPath, nil
}

// LaunchInstaller starts the downloaded Inno Setup installer silently and
// triggers application shutdown so files can be replaced cleanly.
func LaunchInstaller(installerPath string) error {
	base := strings.ToLower(filepath.Base(installerPath))
	var cmd *exec.Cmd
	if strings.Contains(base, "setup") {
		cmd = exec.Command(installerPath, "/SILENT", "/CLOSEAPPLICATIONS", "/RESTARTAPPLICATIONS")
	} else {
		return errors.New("only GoLedgerly-Setup-*.exe supports automatic in-app installation; please download the setup installer")
	}
	return cmd.Start()
}

func pickWindowsAsset(assets []githubAsset) *githubAsset {
	for i := range assets {
		low := strings.ToLower(assets[i].Name)
		if strings.Contains(low, "setup") && strings.HasSuffix(low, ".exe") {
			return &assets[i]
		}
	}
	for i := range assets {
		if strings.EqualFold(assets[i].Name, "GoLedgerly.exe") {
			return &assets[i]
		}
	}
	return nil
}

func normalizeVersion(v string) string {
	v = strings.TrimSpace(v)
	v = strings.TrimPrefix(v, "v")
	v = strings.TrimPrefix(v, "V")
	if idx := strings.IndexAny(v, "-+"); idx >= 0 {
		v = v[:idx]
	}
	return v
}

func compareSemver(a, b string) int {
	pa := parseSemverParts(a)
	pb := parseSemverParts(b)
	for i := 0; i < 3; i++ {
		if pa[i] > pb[i] {
			return 1
		}
		if pa[i] < pb[i] {
			return -1
		}
	}
	return 0
}

func parseSemverParts(v string) [3]int {
	var out [3]int
	parts := strings.Split(normalizeVersion(v), ".")
	for i := 0; i < len(parts) && i < 3; i++ {
		n, err := strconv.Atoi(parts[i])
		if err == nil && n >= 0 {
			out[i] = n
		}
	}
	return out
}
