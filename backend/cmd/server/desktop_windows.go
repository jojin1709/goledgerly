//go:build windows

package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"

	"github.com/jchv/go-webview2"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const webView2ClientGUID = `{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}`

var (
	modShell32                               = syscall.NewLazyDLL("shell32.dll")
	modKernel32                              = syscall.NewLazyDLL("kernel32.dll")
	procSetCurrentProcessExplicitAppUserModelID = modShell32.NewProc("SetCurrentProcessExplicitAppUserModelID")
	procGetModuleHandleW                     = modKernel32.NewProc("GetModuleHandleW")
	procLoadImageW                           = modUser32.NewProc("LoadImageW")
	procSendMessageW                         = modUser32.NewProc("SendMessageW")
	procShowWindow                           = modUser32.NewProc("ShowWindow")
	procSetForegroundWindow                  = modUser32.NewProc("SetForegroundWindow")
	procIsIconic                             = modUser32.NewProc("IsIconic")
)

const (
	wmSetIcon         = 0x0080
	wmQueryEndSession = 0x0011
	wmEndSession      = 0x0016
	iconSmall         = 0
	iconBig           = 1
	imageIcon         = 1
	lrDefaultSize     = 0x00000040
	swRestore         = 9
	swShow            = 5
)

// assignProcessKillOnCloseJob places the current process in a Windows Job Object
// configured with JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE. Any child processes spawned
// by GoLedgerly (such as msedgewebview2.exe) inherit this job and are guaranteed
// by the kernel to terminate when GoLedgerly exits, without affecting unrelated
// Edge/WebView2 processes belonging to other applications.
func assignProcessKillOnCloseJob(logger *slog.Logger) windows.Handle {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		logger.Debug("CreateJobObject skipped", "error", err)
		return 0
	}

	info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{
		BasicLimitInformation: windows.JOBOBJECT_BASIC_LIMIT_INFORMATION{
			LimitFlags: windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE,
		},
	}
	if _, err := windows.SetInformationJobObject(
		job,
		windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)),
		uint32(unsafe.Sizeof(info)),
	); err != nil {
		logger.Debug("SetInformationJobObject skipped", "error", err)
		_ = windows.CloseHandle(job)
		return 0
	}

	if err := windows.AssignProcessToJobObject(job, windows.CurrentProcess()); err != nil {
		logger.Debug("AssignProcessToJobObject skipped", "error", err)
		_ = windows.CloseHandle(job)
		return 0
	}
	return job
}

type desktopWindow struct {
	mu     sync.Mutex
	wv     webview2.WebView
	closed atomic.Bool
}

func (d *desktopWindow) Focus() {
	d.mu.Lock()
	wv := d.wv
	d.mu.Unlock()
	if wv == nil {
		return
	}
	wv.Dispatch(func() {
		hwnd := uintptr(wv.Window())
		if hwnd == 0 {
			return
		}
		isMin, _, _ := procIsIconic.Call(hwnd)
		if isMin != 0 {
			_, _, _ = procShowWindow.Call(hwnd, swRestore)
		} else {
			_, _, _ = procShowWindow.Call(hwnd, swShow)
		}
		_, _, _ = procSetForegroundWindow.Call(hwnd)
	})
}

func (d *desktopWindow) Close() {
	if !d.closed.CompareAndSwap(false, true) {
		return
	}
	d.mu.Lock()
	wv := d.wv
	d.mu.Unlock()
	if wv != nil {
		wv.Terminate()
	}
}

// isWebView2RuntimeAvailable checks whether Microsoft Edge WebView2 Runtime
// (Evergreen or Fixed Version via WEBVIEW2_BROWSER_EXECUTABLE_FOLDER) is installed.
func isWebView2RuntimeAvailable() (string, bool) {
	if fixed := strings.TrimSpace(os.Getenv("WEBVIEW2_BROWSER_EXECUTABLE_FOLDER")); fixed != "" {
		if info, err := os.Stat(fixed); err == nil && info.IsDir() {
			return "fixed:" + fixed, true
		}
	}

	type regCheck struct {
		root registry.Key
		path string
	}
	checks := []regCheck{
		{registry.LOCAL_MACHINE, `SOFTWARE\WOW6432Node\Microsoft\EdgeUpdate\Clients\` + webView2ClientGUID},
		{registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\EdgeUpdate\Clients\` + webView2ClientGUID},
		{registry.CURRENT_USER, `Software\Microsoft\EdgeUpdate\Clients\` + webView2ClientGUID},
	}

	for _, chk := range checks {
		k, err := registry.OpenKey(chk.root, chk.path, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		pv, _, valErr := k.GetStringValue("pv")
		_ = k.Close()
		pv = strings.TrimSpace(pv)
		if valErr == nil && pv != "" && pv != "0.0.0.0" {
			return pv, true
		}
	}
	return "", false
}

func webView2UserDataDir() string {
	base, err := os.UserCacheDir()
	if err != nil || strings.TrimSpace(base) == "" {
		base = os.TempDir()
	}
	dir := filepath.Join(base, "GoLedgerly", "WebView2")
	_ = os.MkdirAll(dir, 0o755)
	return dir
}

func setAppUserModelID(appID string) {
	if ptr, err := syscall.UTF16PtrFromString(appID); err == nil {
		_, _, _ = procSetCurrentProcessExplicitAppUserModelID.Call(uintptr(unsafe.Pointer(ptr)))
	}
}

func applyWindowIcon(hwnd uintptr) {
	if hwnd == 0 {
		return
	}
	hInst, _, _ := procGetModuleHandleW.Call(0)
	if hInst == 0 {
		return
	}
	// Resource ID 1 is embedded by goversioninfo from assets/goledgerly.ico.
	if hBig, _, _ := procLoadImageW.Call(hInst, 1, imageIcon, 32, 32, lrDefaultSize); hBig != 0 {
		_, _, _ = procSendMessageW.Call(hwnd, wmSetIcon, iconBig, hBig)
	}
	if hSmall, _, _ := procLoadImageW.Call(hInst, 1, imageIcon, 16, 16, lrDefaultSize); hSmall != 0 {
		_, _, _ = procSendMessageW.Call(hwnd, wmSetIcon, iconSmall, hSmall)
	}
}

func runDesktopWindow(
	ctx context.Context,
	stop context.CancelFunc,
	appURL string,
	logger *slog.Logger,
	onReady func(win *desktopWindow),
) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	setAppUserModelID("GoLedgerly.Desktop")

	wv := webview2.NewWithOptions(webview2.WebViewOptions{
		Debug:     false,
		AutoFocus: true,
		DataPath:  webView2UserDataDir(),
		WindowOptions: webview2.WindowOptions{
			Title:  "GoLedgerly — GST Billing & Accounting",
			Width:  1280,
			Height: 840,
			IconId: 1,
			Center: true,
		},
	})
	if wv == nil {
		return errors.New("failed to create WebView2 desktop window")
	}

	wv.SetSize(1024, 680, webview2.HintMin)
	wv.SetSize(1280, 840, webview2.HintNone)
	applyWindowIcon(uintptr(wv.Window()))

	win := &desktopWindow{wv: wv}
	if onReady != nil {
		onReady(win)
	}

	go func() {
		<-ctx.Done()
		win.Close()
	}()

	logger.Info("opening GoLedgerly WebView2 desktop window", "url", appURL)
	wv.Navigate(appURL)
	wv.Run()

	win.closed.Store(true)
	win.mu.Lock()
	win.wv = nil
	win.mu.Unlock()
	wv.Destroy()

	stop()
	return nil
}
