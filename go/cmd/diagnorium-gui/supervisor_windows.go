//go:build windows

package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	webview2 "github.com/jchv/go-webview2"
)

// runSupervisor launches the WebView2 UI in a child process. go-webview2 has
// log.Fatal paths that cannot be recovered in-process; if the child fails or
// exits with an error, the parent starts the native walk fallback instead.
func runSupervisor() int {
	logGUI("supervisor: start; bundled=%q; runtime=%v", bundledWebView2RuntimeDir(), webview2RuntimeAvailable())
	prepareWebView2Runtime()
	// WebView2 + HTML/CSS is the primary GUI. Native Walk is the complete
	// functional fallback: used for --native / DIAGNORIUM_FORCE_NATIVE=1, when
	// the WebView2 Runtime is absent, or when the WebView2 child fails or does
	// not confirm that the page actually rendered within the startup window.
	if os.Getenv("DIAGNORIUM_FORCE_NATIVE") == "1" {
		logGUI("supervisor: forced native")
		return runFallback()
	}
	// Do not ship the 220 MB WebView2 runtime and never install it silently.
	// Preferred flow: when the runtime is absent, open the complete native
	// fallback immediately. Installing WebView2 is an optional, clearly
	// explained action inside the fallback; it starts only after an explicit
	// "Да" (default is "Нет"). No internet or decline => fallback keeps working.
	if !webview2RuntimeAvailable() {
		logGUI("supervisor: WebView2 runtime missing; opening native fallback (optional install inside)")
		os.Setenv("DIAGNORIUM_RUNTIME_MISSING", "1")
		return runFallback()
	}
	exe, err := os.Executable()
	if err != nil {
		return runFallback()
	}
	readyPath := filepath.Join(os.TempDir(), fmt.Sprintf("diagnorium-webview-ready-%d", os.Getpid()))
	_ = os.Remove(readyPath)
	defer os.Remove(readyPath)

	cmd := exec.Command(exe, "--webview-ui")
	// Do NOT set HideWindow here: it puts SW_HIDE into STARTUPINFO, and
	// Windows then ignores the child's first ShowWindow(SW_SHOW), leaving the
	// WebView2 window invisible. The EXE is a GUI-subsystem binary, so there
	// is no console window to hide.
	cmd.Env = append(os.Environ(), "DIAGNORIUM_WEBVIEW_READY="+readyPath)
	if err := cmd.Start(); err != nil {
		logGUI("supervisor: child start failed: %v", err)
		return runFallback()
	}
	logGUI("supervisor: child pid=%d readyPath=%s", cmd.Process.Pid, readyPath)
	waitCh := make(chan error, 1)
	go func() { waitCh <- cmd.Wait() }()

	// Do not trust a created window: a WebView2 window can be visible yet
	// blank. Wait for the page's uiReady() handshake (fonts + painted frame)
	// for up to 25 seconds, then kill the child and fall back to Walk.
	deadline := time.NewTimer(25 * time.Second)
	ticker := time.NewTicker(200 * time.Millisecond)
	defer deadline.Stop()
	defer ticker.Stop()
	ready := false
	for {
		select {
		case err := <-waitCh:
			logGUI("supervisor: child exited before/after ready; ready=%v err=%v", ready, err)
			if err == nil || isExitZero(err) {
				return 0
			}
			return runFallback()
		case <-ticker.C:
			if !ready {
				if _, statErr := os.Stat(readyPath); statErr == nil {
					ready = true
					logGUI("supervisor: UI_READY received")
					ticker.Stop()
				}
			}
		case <-deadline.C:
			if !ready {
				logGUI("supervisor: UI_READY timeout; killing child and falling back")
				_ = cmd.Process.Kill()
				<-waitCh
				return runFallback()
			}
			// Ready file arrived but the child is still running: wait for the
			// user to close the window.
			<-waitCh
			return 0
		}
	}
}

func isExitZero(err error) bool {
	var exitErr *exec.ExitError
	return errors.As(err, &exitErr) && exitErr.ExitCode() == 0
}

// runReportWindow is a separate WebView2 process for the detailed report. It
// has NO JavaScript-to-Go bindings: report data, whatever it contains, cannot
// call scan controls or the shell bridge. Without WebView2 the report opens in
// the default browser instead.
func runReportWindow(path string) int {
	prepareWebView2Runtime()
	html, err := os.ReadFile(path)
	if err != nil {
		messageBox("Не удалось открыть отчёт: "+err.Error(), "Diagnorium")
		return 1
	}
	// WebView2's SetHtml/NavigateToString path is documented with a 2 MB
	// limit. Large reports open in the default browser instead of a blank
	// window; ordinary quick/security reports remain well below this limit.
	if len(html) > 1800*1024 {
		if err := openPath(path); err != nil {
			messageBox("Отчёт слишком большой для окна, а браузер не открылся: "+err.Error(), "Diagnorium")
			return 1
		}
		return 0
	}
	if !webview2RuntimeAvailable() {
		if err := openPath(path); err != nil {
			messageBox("Не удалось открыть отчёт: "+err.Error(), "Diagnorium")
			return 1
		}
		return 0
	}
	w := webview2.NewWithOptions(webview2.WebViewOptions{
		AutoFocus: true,
		DataPath:  webviewDataPath(),
		WindowOptions: webview2.WindowOptions{
			Title:  "Diagnorium — отчёт",
			Width:  1180,
			Height: 900,
			Center: true,
		},
	})
	if w == nil {
		if err := openPath(path); err != nil {
			messageBox("Не удалось открыть отчёт: "+err.Error(), "Diagnorium")
			return 1
		}
		return 0
	}
	defer w.Destroy()
	w.SetHtml(string(html))
	w.Run()
	return 0
}

func webviewDataPath() string {
	root := os.TempDir()
	if cache, err := os.UserCacheDir(); err == nil {
		root = cache
	}
	path := filepath.Join(root, "Diagnorium", "WebView2")
	if err := os.MkdirAll(path, 0o700); err != nil {
		return os.TempDir()
	}
	return path
}
