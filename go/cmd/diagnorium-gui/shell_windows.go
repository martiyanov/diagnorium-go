//go:build windows

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"github.com/martiyanov/diagnorium-go/internal/applang"
)

var (
	shell32          = windows.NewLazySystemDLL("shell32")
	procShellExecute = shell32.NewProc("ShellExecuteW")
)

// logGUI appends a small diagnostic breadcrumb to %LOCALAPPDATA%\Diagnorium\logs\gui.log.
// It is only used to diagnose WebView2 startup problems (the GUI has no console).
func logGUI(format string, args ...any) {
	if os.Getenv("DIAGNORIUM_DEBUG") != "1" {
		return
	}
	dir := filepath.Join(os.TempDir(), "Diagnorium", "logs")
	if cache, err := os.UserCacheDir(); err == nil {
		dir = filepath.Join(cache, "Diagnorium", "logs")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return
	}
	f, err := os.OpenFile(filepath.Join(dir, "gui.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = fmt.Fprintf(f, "%s %s\n", time.Now().Format("2006-01-02 15:04:05.000"), fmt.Sprintf(format, args...))
}

// openPath opens a document, folder or URI with the default handler via the
// standard ShellExecuteW API. Callers must only pass paths/URLs derived by Go;
// no value from the report or from JavaScript is accepted as a target.
func openPath(target string) error {
	target = strings.TrimSpace(target)
	if target == "" {
		return fmt.Errorf("%s", applang.T("пустой путь", "empty path"))
	}
	verb, err := windows.UTF16PtrFromString("open")
	if err != nil {
		return err
	}
	file, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return err
	}
	r, _, callErr := procShellExecute.Call(
		0,
		uintptr(unsafe.Pointer(verb)),
		uintptr(unsafe.Pointer(file)),
		0, 0, 1, // SW_SHOWNORMAL
	)
	if r <= 32 {
		if callErr != nil {
			return fmt.Errorf("ShellExecuteW: %w", callErr)
		}
		return fmt.Errorf("ShellExecuteW: %s %d", applang.T("код", "code"), r)
	}
	return nil
}

func openWindowsSecurityURI() error {
	return openPath("ms-settings:windowsdefender")
}

// bundledWebView2RuntimeDir returns the WebView2 Fixed Version Runtime folder
// shipped next to the EXE (if it contains the runtime binary). It lets the app
// work without installing anything or downloading a runtime: the user only
// extracts the distribution folder and runs Diagnorium.exe.
func bundledWebView2RuntimeDir() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	base := filepath.Dir(exe)
	candidates := []string{
		filepath.Join(base, "WebView2Runtime"),
		filepath.Join(base, "WebView2Runtime", "Microsoft.WebView2.FixedVersionRuntime.133.0.3065.92.x64"),
		filepath.Join(base, "runtime", "WebView2Runtime"),
	}
	for _, dir := range candidates {
		if info, err := os.Stat(filepath.Join(dir, "msedgewebview2.exe")); err == nil && !info.IsDir() {
			return dir
		}
	}
	return ""
}

// prepareWebView2Runtime makes the bundled runtime the loader's default
// browser folder before WebView2 initializes. The official loader honors
// WEBVIEW2_BROWSER_EXECUTABLE_FOLDER when no explicit browser folder is passed.
// In test environments, callers can still override it explicitly.
func prepareWebView2Runtime() {
	if os.Getenv("WEBVIEW2_BROWSER_EXECUTABLE_FOLDER") != "" {
		return
	}
	if dir := bundledWebView2RuntimeDir(); dir != "" {
		_ = os.Setenv("WEBVIEW2_BROWSER_EXECUTABLE_FOLDER", dir)
	}
}

// webview2RuntimeAvailable checks for the bundled Fixed Version Runtime first,
// then for the Microsoft-documented EdgeUpdate client key of the Evergreen
// Runtime before calling into go-webview2. The library itself uses log.Fatal
// in some initialization paths, so the main process also supervises the
// WebView child and falls back if it exits badly.
func webview2RuntimeAvailable() bool {
	if bundledWebView2RuntimeDir() != "" {
		return true
	}
	const client = `{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}`
	paths := []struct {
		root registry.Key
		path string
	}{
		{registry.LOCAL_MACHINE, `SOFTWARE\WOW6432Node\Microsoft\EdgeUpdate\Clients\` + client},
		{registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\EdgeUpdate\Clients\` + client},
		{registry.CURRENT_USER, `Software\Microsoft\EdgeUpdate\Clients\` + client},
	}
	for _, item := range paths {
		k, err := registry.OpenKey(item.root, item.path, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		pv, _, err := k.GetStringValue("pv")
		_ = k.Close()
		if err != nil {
			continue
		}
		pv = strings.TrimSpace(pv)
		if pv != "" && pv != "0.0.0.0" {
			return true
		}
	}
	return false
}

// windowsUTF16 converts a Go string to a NUL-terminated UTF-16 pointer.
func windowsUTF16(v string) (*uint16, error) {
	return windows.UTF16PtrFromString(v)
}
