//go:build windows

// Diagnorium GUI: a native WebView2 window around the existing Go quick-scan
// core. It does not start a localhost server; the UI is set directly as HTML.
// If the WebView2 runtime is unavailable, it falls back to running the scan and
// opening the standalone HTML report in the default browser.
package main

import (
	"context"
	"embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unsafe"

	webview2 "github.com/jchv/go-webview2"
	"github.com/martiyanov/diagnorium-go/internal/applang"
	"github.com/martiyanov/diagnorium-go/internal/concisehtml"
	"github.com/martiyanov/diagnorium-go/internal/netcheck"
	"github.com/martiyanov/diagnorium-go/internal/quickrun"
	"github.com/martiyanov/diagnorium-go/internal/reportmodel"
	"github.com/martiyanov/diagnorium-go/internal/securityscan"
	"github.com/martiyanov/diagnorium-go/internal/sysload"
	"golang.org/x/sys/windows"
)

//go:embed ui.html logo.svg fonts/*.woff2
var guiAssets embed.FS

type netProgressEvent struct {
	Done    int                       `json:"done"`
	Total   int                       `json:"total"`
	Stage   string                    `json:"stage,omitempty"`
	Label   string                    `json:"label,omitempty"`
	Detail  string                    `json:"detail,omitempty"`
	Chain   []netcheck.ChainLink      `json:"chain,omitempty"`
	Metrics *netcheck.ProgressMetrics `json:"metrics,omitempty"`
}

type netDoneEvent struct {
	OK              bool                  `json:"ok"`
	Error           string                `json:"error,omitempty"`
	ErrorDetail     string                `json:"error_detail,omitempty"`
	Path            string                `json:"path,omitempty"`
	Summary         string                `json:"summary,omitempty"`
	OpenError       string                `json:"openError,omitempty"`
	Connection      netcheck.Connection   `json:"connection,omitempty"`
	Ping            []netcheck.PingTarget `json:"ping,omitempty"`
	DNS             []netcheck.DNSCheck   `json:"dns,omitempty"`
	TCP             []netcheck.TCPCheck   `json:"tcp,omitempty"`
	Speed           netcheck.SpeedResult  `json:"speed,omitempty"`
	Bufferbloat     netcheck.Bufferbloat  `json:"bufferbloat,omitempty"`
	DurationSeconds float64               `json:"duration_seconds,omitempty"`
}

type progressEvent struct {
	Done  int    `json:"done"`
	Total int    `json:"total"`
	Title string `json:"title,omitempty"`
	Phase string `json:"phase,omitempty"`
}

type doneEvent struct {
	OK          bool                      `json:"ok"`
	Cancelled   bool                      `json:"cancelled,omitempty"`
	Error       string                    `json:"error,omitempty"`
	ErrorDetail string                    `json:"error_detail,omitempty"`
	Path        string                    `json:"path,omitempty"`
	OKCount     int                       `json:"okCount"`
	ErrorCount  int                       `json:"errorCount"`
	Total       int                       `json:"total"`
	Summary     []concisehtml.SummaryItem `json:"summary,omitempty"`
	NextSteps   []concisehtml.NextStep    `json:"next_steps,omitempty"`
	Headline    string                    `json:"headline,omitempty"`
	Lead        string                    `json:"lead,omitempty"`
	Overview    *concisehtml.Overview     `json:"overview,omitempty"`
	CPU         *sysload.Summary          `json:"cpu,omitempty"`
	// AISummary is the cleaned, allowlisted plain-text summary for an external
	// AI (concisehtml.AISummary). It is only sent to the local UI; nothing is
	// uploaded and this text is never written to the GUI log.
	AISummary string `json:"ai_summary,omitempty"`
}

type gui struct {
	w webview2.WebView

	mu       sync.Mutex
	scanning bool
	cancel   context.CancelFunc
	path     string
	gen      uint64

	securityScanning bool
	securityCancel   context.CancelFunc
	securityPath     string
	securityGen      uint64
	securityWG       sync.WaitGroup

	netcheckRunning bool
	netcheckCancel  context.CancelFunc
	netcheckPath    string
	netcheckGen     uint64
	netcheckWG      sync.WaitGroup

	updateRunning bool
	updateGen     uint64
	updateWG      sync.WaitGroup
	updateLatest  string
}

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "--worker":
			os.Exit(quickrun.RunWorker(os.Args[2:], os.Stdin, os.Stdout, os.Stderr))
		case "--webview-ui":
			os.Exit(runWebViewUI())
		case "--security-run":
			os.Exit(runSecurityChild(os.Args[2:]))
		case "--netcheck":
			os.Exit(runNetcheckGUI())
		case "--watch":
			os.Exit(runWatchTray())
		case "--watch-smoke":
			os.Exit(runWatchSmoke())
		case "--watch-full-smoke":
			_ = os.Setenv("DIAGNORIUM_WATCH_FULL_SMOKE", "1")
			os.Exit(runWatchSmoke())
		case "--native":
			// Force the native fallback (used for the Windows gate and as a
			// manual workaround if WebView2 is unusable).
			os.Exit(runFallback())
		case "--native-runtime-missing":
			_ = os.Setenv("DIAGNORIUM_RUNTIME_MISSING", "1")
			os.Exit(runFallback())
		case "--native-hc":
			_ = os.Setenv("DIAGNORIUM_FORCE_HC", "1")
			os.Exit(runFallback())
		case "--native-dpi150":
			_ = os.Setenv("DIAGNORIUM_FORCE_SCALE", "1.5")
			os.Exit(runFallback())
		case "--native-smoke-quick", "--native-smoke-security", "--native-smoke-useful", "--native-smoke-focus", "--native-smoke-repeat", "--native-smoke-cancel":
			_ = os.Setenv("DIAGNORIUM_SMOKE", strings.TrimPrefix(os.Args[1], "--native-smoke-"))
			os.Exit(runFallback())
		case "--smoke-timeout", "--smoke-security-timeout":
			// Force an unrealistically small deadline to exercise timeout UI.
			if os.Args[1] == "--smoke-security-timeout" {
				_ = os.Setenv("DIAGNORIUM_SECURITY_TIMEOUT_MS", "20")
				_ = os.Setenv("DIAGNORIUM_SMOKE", "security")
			} else {
				_ = os.Setenv("DIAGNORIUM_QUICK_TIMEOUT_MS", "20")
				_ = os.Setenv("DIAGNORIUM_SMOKE", "quick")
			}
			os.Exit(runSupervisor())
		case "--smoke-close", "--smoke-close-security":
			_ = os.Setenv("DIAGNORIUM_SMOKE", strings.TrimPrefix(os.Args[1], "--smoke-"))
			os.Exit(runSupervisor())
		case "--smoke-quick", "--smoke-security", "--smoke-cancel", "--smoke-useful", "--smoke-repeat", "--smoke-netcheck":
			// Internal smoke mode: after the WebView2 page is actually ready,
			// call the same Go method as the visible button. Used by the
			// Windows gate automation; not shown in the UI.
			_ = os.Setenv("DIAGNORIUM_SMOKE", strings.TrimPrefix(os.Args[1], "--smoke-"))
			os.Exit(runSupervisor())
		}
	}
	os.Exit(runSupervisor())
}

// runWebViewUI is the WebView2 child; runSupervisor starts it and falls back
// to native walk if it exits with an error (including go-webview2 log.Fatal).
func runWebViewUI() int {
	prepareWebView2Runtime()
	if !webview2RuntimeAvailable() {
		return 2
	}
	html, err := renderUIHTML()
	if err != nil {
		messageBox(applang.T("Не удалось загрузить интерфейс Diagnorium: ", "Could not load the Diagnorium interface: ")+err.Error(), "Diagnorium")
		return 1
	}

	w := webview2.NewWithOptions(webview2.WebViewOptions{
		AutoFocus:       true,
		BlockNavigation: true,
		DataPath:        webviewDataPath(),
		WindowOptions: webview2.WindowOptions{
			Title:  mainWindowTitle(),
			Width:  1100,
			Height: 700,
			Center: true,
		},
	})
	if w == nil {
		return 2
	}
	defer w.Destroy()

	g := &gui{w: w}
	logGUI("webview-ui: window created, runtime available=%v", webview2RuntimeAvailable())
	for name, fn := range map[string]any{
		"uiLog":               g.uiLog,
		"uiReady":             g.uiReady,
		"startQuickScan":      g.startQuickScan,
		"cancelScan":          g.cancelScan,
		"openReportInBrowser": g.openReportInBrowser,
		"openReportFolder":    g.openReportFolder,
		"saveReportAs":        g.saveReportAs,
		"copyText":            g.copyText,
		"saveAIText":          g.saveAIText,
		"openWindowsSecurity": g.openWindowsSecurity,
		"openExternal":        g.openExternal,
		"openStartupManager":  g.openStartupManager,
		"openStartupHelp":     g.openStartupHelp,
		"startWatch":          startWatchFromGUI,
		"requestWatchMark":    requestWatchMark,
		"watchStatus":         watchStatusMap,
		"openWatchReport":     g.openWatchReport,
		"startNetcheck":       g.startNetcheck,
		"cancelNetcheck":      g.cancelNetcheck,
		"openNetcheckReport":  g.openNetcheckReport,
		"checkCooling":        g.checkCooling,
		"checkUpdate":         g.checkUpdate,
		"openUpdateDownload":  g.openUpdateDownload,
		"openUpdateNotes":     g.openUpdateNotes,
		"getLanguageSetting":  g.getLanguageSetting,
		"setLanguageSetting":  g.setLanguageSetting,

		"startSecurityScan":           g.startSecurityScan,
		"cancelSecurityScan":          g.cancelSecurityScan,
		"openSecurityReportInBrowser": g.openSecurityReportInBrowser,
		"openSecurityReportFolder":    g.openSecurityReportFolder,
		"saveSecurityReportAs":        g.saveSecurityReportAs,
	} {
		if err := w.Bind(name, fn); err != nil {
			logGUI("webview-ui: bind %s failed: %v", name, err)
			messageBox(applang.T("Не удалось подключить интерфейс: ", "Could not connect the interface: ")+err.Error(), "Diagnorium")
			return 1
		}
	}
	logGUI("webview-ui: bindings ok; SetHtml len=%d", len(html))
	w.SetHtml(html)
	logGUI("webview-ui: SetHtml returned; Run")
	// The supervisor must not treat a created WebView2 window as success: a
	// blank window can be created while rendering has failed. The page calls
	// the bound uiReady() only after fonts are ready and a frame was painted.
	w.Run()
	logGUI("webview-ui: Run returned")

	g.mu.Lock()
	if g.cancel != nil {
		g.cancel()
	}
	if g.securityCancel != nil {
		g.securityCancel()
	}
	if g.netcheckCancel != nil {
		g.netcheckCancel()
	}
	g.mu.Unlock()
	// On window close, wait briefly for the security worker and its Job Object
	// to be reaped; Job KILL_ON_JOB_CLOSE handles the process tree.
	done := make(chan struct{})
	go func() { g.securityWG.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
	}
	return 0
}

func (g *gui) startNetcheck() error {
	g.mu.Lock()
	if g.scanning || g.securityScanning || g.netcheckRunning {
		g.mu.Unlock()
		return errors.New(applang.T("Проверка уже идёт. Дождитесь её окончания.", "A check is already running. Wait for it to finish."))
	}
	ctx, cancel := context.WithCancel(context.Background())
	g.netcheckRunning = true
	g.netcheckCancel = cancel
	g.netcheckPath = ""
	g.netcheckGen++
	gen := g.netcheckGen
	g.mu.Unlock()
	g.netcheckWG.Add(1)
	go g.runNetcheck(ctx, gen)
	return nil
}

func (g *gui) cancelNetcheck() error {
	g.mu.Lock()
	cancel := g.netcheckCancel
	g.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	return nil
}

func (g *gui) openNetcheckReport() error {
	g.mu.Lock()
	path := g.netcheckPath
	g.mu.Unlock()
	return openReportFileFor(path)
}

func (g *gui) runNetcheck(ctx context.Context, gen uint64) {
	defer g.netcheckWG.Done()
	runCtx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	res := netcheck.Run(runCtx, netcheck.Config{
		Version: netcheckVersion,
		OnProgress: func(p netcheck.Progress) {
			g.emitNetFor(gen, "window.__netProgress", netProgressEvent{
				Done: p.Done, Total: p.Total, Stage: p.Stage, Label: p.Label, Detail: p.Detail, Chain: p.Chain, Metrics: p.Metrics,
			})
		},
	})
	path, saveErr := writeNetcheckReport(res)
	g.mu.Lock()
	if g.netcheckGen == gen {
		g.netcheckRunning = false
		g.netcheckCancel = nil
		g.netcheckPath = path
	}
	g.mu.Unlock()
	if saveErr != nil {
		g.emitNetFor(gen, "window.__netDone", netDoneEvent{OK: false, Error: applang.T("Не удалось сохранить отчёт о сети. Проверьте, доступна ли папка для записи.", "Could not save the network report. Check that the folder is writable."), ErrorDetail: saveErr.Error()})
		return
	}
	// The result screen is now self-contained in the app; the browser report
	// opens only when the user presses the button. This matches the Computer
	// check and keeps the first result in the program.
	done := netDoneEvent{
		OK: true, Path: path, Summary: netcheck.Summary(res), Connection: res.Connection,
		Ping: res.Ping, DNS: res.DNS, TCP: res.TCP, Speed: res.Speed, Bufferbloat: res.Bufferbloat,
		DurationSeconds: res.DurationSeconds,
	}
	g.emitNetFor(gen, "window.__netDone", done)
}

func (g *gui) startQuickScan() error {
	g.mu.Lock()
	if g.scanning || g.securityScanning {
		g.mu.Unlock()
		return errors.New(applang.T("Проверка уже идёт.", "A check is already running."))
	}
	ctx, cancel := context.WithCancel(context.Background())
	g.scanning = true
	g.cancel = cancel
	g.path = ""
	g.gen++
	gen := g.gen
	g.mu.Unlock()

	go g.runScan(ctx, gen)
	return nil
}

func (g *gui) cancelScan() error {
	g.mu.Lock()
	cancel := g.cancel
	g.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	return nil
}

func (g *gui) runScan(ctx context.Context, gen uint64) {
	logGUI("runScan: start gen=%d", gen)
	timeout := 90 * time.Second
	if v := os.Getenv("DIAGNORIUM_QUICK_TIMEOUT_MS"); v != "" {
		if ms, e := strconv.Atoi(v); e == nil && ms > 0 {
			timeout = time.Duration(ms) * time.Millisecond
		}
	}
	// A light CPU series for the in-app result. It is a presentation model and
	// never enters the diagnostic JSON schema 0.2 or the saved report.
	sampler := sysload.StartSampler(time.Duration(sysload.SampleIntervalMS) * time.Millisecond)
	report, err := quickrun.RunQuick(ctx, quickrun.Options{
		Workers: 4,
		Timeout: timeout,
		OnStart: func(p quickrun.Progress) {
			g.emitFor(gen, "window.__diagProgress", progressEvent{Done: p.Done, Total: p.Total, Title: p.Title, Phase: "start"})
		},
		OnProgress: func(p quickrun.Progress) {
			g.emitFor(gen, "window.__diagProgress", progressEvent{Done: p.Done, Total: p.Total, Title: p.Title, Phase: "done"})
		},
	})
	samples, window := sampler.Stop()
	if err != nil {
		g.finishScan(gen, "")
		if errors.Is(err, context.Canceled) {
			g.emitFor(gen, "window.__diagDone", doneEvent{Cancelled: true})
			return
		}
		msg := applang.T("Не удалось выполнить проверку. Попробуйте ещё раз.", "The check failed. Try again.")
		if errors.Is(err, context.DeadlineExceeded) {
			msg = applang.T("Проверка не уложилась в отведённое время. Попробуйте ещё раз.", "The check did not finish in time. Try again.")
		}
		g.emitFor(gen, "window.__diagDone", doneEvent{OK: false, Error: msg, ErrorDetail: err.Error()})
		return
	}
	logGUI("runScan: quickrun returned, err=%v", err)
	_, path, err := writeReport(report)
	if err != nil {
		g.finishScan(gen, "")
		g.emitFor(gen, "window.__diagDone", doneEvent{OK: false, Error: applang.T("Не удалось сохранить отчёт. Проверьте, доступна ли папка для записи.", "Could not save the report. Check that the folder is writable."), ErrorDetail: err.Error()})
		return
	}
	okCount, errorCount, total := summarize(report)
	summary := concisehtml.SummaryFor(report)
	headline, lead := concisehtml.VerdictFor(report)
	overview := concisehtml.OverviewFor(report)
	cpu := sysload.Summarize(samples, sysload.SampleIntervalMS, window.Seconds())
	aiSummary := concisehtml.AISummary(report)
	g.finishScan(gen, path)
	logGUI("runScan: emitting done path=%q summary=%d", path, len(summary))
	g.emitFor(gen, "window.__diagDone", doneEvent{OK: true, Path: path, OKCount: okCount, ErrorCount: errorCount, Total: total, Summary: summary, NextSteps: concisehtml.NextStepsFor(report), Headline: headline, Lead: lead, Overview: &overview, CPU: &cpu, AISummary: aiSummary})
}

// finishScan stores the ready report path (or clears it on failure) and
// releases the scanning state. A stale scan cannot overwrite a newer one.
func (g *gui) finishScan(gen uint64, path string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if gen != g.gen {
		return
	}
	g.scanning = false
	g.cancel = nil
	g.path = path
}

func (g *gui) emitFor(gen uint64, fn string, v any) {
	g.mu.Lock()
	current := g.gen
	g.mu.Unlock()
	if current != gen {
		return
	}
	g.emit(fn, v)
}

// emitNetFor is emitFor for the independent netcheck generation counter.
func (g *gui) emitNetFor(gen uint64, fn string, v any) {
	g.mu.Lock()
	current := g.netcheckGen
	g.mu.Unlock()
	if current != gen {
		return
	}
	g.emit(fn, v)
}

func (g *gui) startSecurityScan() error {
	g.mu.Lock()
	if g.scanning || g.securityScanning {
		g.mu.Unlock()
		return errors.New(applang.T("Проверка уже идёт.", "A check is already running."))
	}
	ctx, cancel := context.WithCancel(context.Background())
	g.securityScanning = true
	g.securityCancel = cancel
	g.securityPath = ""
	g.securityGen++
	gen := g.securityGen
	g.mu.Unlock()
	g.securityWG.Add(1)
	go g.runSecurityScan(ctx, gen)
	return nil
}

func (g *gui) runSecurityWorker(ctx context.Context, gen uint64) (*securityscan.Report, error) {
	return runSecurityWorker(ctx, func(done, total int) {
		g.emitSecurityFor(gen, "window.__secProgress", progressEvent{Done: done, Total: total})
	})
}

func (g *gui) cancelSecurityScan() error {
	g.mu.Lock()
	cancel := g.securityCancel
	g.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	return nil
}

func (g *gui) runSecurityScan(ctx context.Context, gen uint64) {
	defer g.securityWG.Done()
	report, err := g.runSecurityWorker(ctx, gen)
	if err != nil {
		g.finishSecurityScan(gen, "")
		if errors.Is(err, context.Canceled) {
			g.emitSecurityFor(gen, "window.__secDone", doneEvent{Cancelled: true})
			return
		}
		msg := applang.T("Не удалось выполнить расширенную проверку. Попробуйте ещё раз.", "The extended check failed. Try again.")
		if errors.Is(err, context.DeadlineExceeded) {
			msg = applang.T("Расширенная проверка не уложилась в отведённое время. Попробуйте ещё раз.", "The extended check did not finish in time. Try again.")
		}
		g.emitSecurityFor(gen, "window.__secDone", doneEvent{OK: false, Error: msg, ErrorDetail: err.Error()})
		return
	}
	html, err := securityscan.RenderHTML(report)
	if err != nil {
		g.finishSecurityScan(gen, "")
		g.emitSecurityFor(gen, "window.__secDone", doneEvent{OK: false, Error: applang.T("Не удалось собрать отчёт расширенной проверки.", "Could not build the extended report."), ErrorDetail: err.Error()})
		return
	}
	path, err := saveReportHTMLPrefix(html, "diagnorium-security-report-")
	if err != nil {
		g.finishSecurityScan(gen, "")
		g.emitSecurityFor(gen, "window.__secDone", doneEvent{OK: false, Error: applang.T("Не удалось сохранить отчёт расширенной проверки. Проверьте, доступна ли папка для записи.", "Could not save the extended report. Check that the folder is writable."), ErrorDetail: err.Error()})
		return
	}
	completed, problems := 0, 0
	for _, m := range report.Modules {
		if m.Status == "ok" {
			completed++
		}
		if m.Status != "ok" || m.Error != "" {
			problems++
		}
	}
	g.finishSecurityScan(gen, path)
	g.emitSecurityFor(gen, "window.__secDone", doneEvent{OK: true, Path: path, OKCount: completed, ErrorCount: problems, Total: len(report.Modules)})
}

func (g *gui) finishSecurityScan(gen uint64, path string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if gen != g.securityGen {
		return
	}
	g.securityScanning = false
	g.securityCancel = nil
	g.securityPath = path
}

func (g *gui) emitSecurityFor(gen uint64, fn string, v any) {
	g.mu.Lock()
	current := g.securityGen
	g.mu.Unlock()
	if current != gen {
		return
	}
	g.emit(fn, v)
}

func (g *gui) openSecurityReportInBrowser() error {
	return openReportFileFor(g.securityReportPath())
}
func (g *gui) openSecurityReportFolder() error {
	return openReportFolderFor(g.securityReportPath())
}
func (g *gui) saveSecurityReportAs() (string, error) {
	return saveSecurityReportAsFor(g.securityReportPath())
}

func (g *gui) securityReportPath() string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.securityPath
}

func summarize(r *reportmodel.Report) (okCount, errorCount, total int) {
	total = len(reportmodel.AllModuleIDs)
	for _, m := range r.Diagnostics.ModuleResults {
		if m.OK {
			okCount++
		}
		if m.Error != nil {
			errorCount++
		}
	}
	return
}

func (g *gui) emit(fn string, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		return
	}
	code := fn + " && " + fn + "(" + string(b) + ");"
	g.w.Dispatch(func() { g.w.Eval(code) })
}

func (g *gui) reportPath() string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.path
}

func (g *gui) openReportInBrowser() error { return openReportFileFor(g.reportPath()) }
func (g *gui) openReportFolder() error    { return openReportFolderFor(g.reportPath()) }
func (g *gui) saveReportAs() (string, error) {
	return saveReportAsFor(g.reportPath())
}

func openReportFileFor(path string) error {
	if path == "" {
		return errors.New(applang.T("Отчёт ещё не готов.", "The report is not ready yet."))
	}
	return openPath(path)
}

func openReportFolderFor(path string) error {
	if path == "" {
		return errors.New(applang.T("Отчёт ещё не готов.", "The report is not ready yet."))
	}
	return openPath(filepath.Dir(path))
}

func (g *gui) openWindowsSecurity() error {
	return openWindowsSecurityURI()
}

// openExternal opens only allowlisted official pages; the webview never
// navigates to arbitrary URLs itself.
func (g *gui) openExternal(id string) error {
	target, ok := externalURL(id)
	if !ok {
		return errors.New(applang.T("неизвестный инструмент", "unknown tool"))
	}
	return openPath(target)
}

// openStartupManager opens Windows Task Manager on its Startup tab. The
// /0 /startup switch is widely used but not formally documented, so a failure
// falls back to the Settings startup-apps page instead of silently doing
// nothing. It only opens a Windows tool; Diagnorium never disables anything.
func (g *gui) openStartupManager() error {
	cmd := exec.Command("taskmgr.exe", "/0", "/startup")
	if err := cmd.Start(); err == nil {
		go func() { _ = cmd.Wait() }()
		return nil
	}
	return openPath("ms-settings:startupapps")
}

// openStartupHelp opens Microsoft's official startup-apps instructions in the
// current interface language. The in-app text remains the primary short guide;
// this is the detailed external fallback.
func (g *gui) openStartupHelp() error {
	if applang.IsEN() {
		return openPath("https://support.microsoft.com/en-us/windows/experience/startup-boot/configure-startup-applications-in-windows")
	}
	return openPath("https://support.microsoft.com/ru-ru/windows/experience/startup-boot/configure-startup-applications-in-windows")
}

// languageInfo is returned to the WebView2 language block. Setting is the
// saved choice ("auto", "ru" or "en"); Language is the language this window is
// currently rendered in. The GUI and Watch share applang's setting file.
type languageInfo struct {
	Setting  string `json:"setting"`
	Language string `json:"language"`
}

// getLanguageSetting tells the language block which radio option is saved and
// which language is active right now. applang.ReadSetting never fails: an
// unknown or missing file means "auto".
func (g *gui) getLanguageSetting() languageInfo {
	return languageInfo{Setting: applang.ReadSetting(), Language: string(applang.Current())}
}

// setLanguageSetting saves the user's choice through applang.SetSetting. The
// new language takes effect after the app restarts. Watch is a separate
// process and keeps running; this method never touches it.
func (g *gui) setLanguageSetting(setting string) error {
	s := strings.ToLower(strings.TrimSpace(setting))
	if s != "auto" && s != "ru" && s != "en" {
		return errors.New(applang.T("Неизвестный язык интерфейса.", "Unknown interface language."))
	}
	if err := applang.SetSetting(s); err != nil {
		return errors.New(applang.T("Не удалось сохранить настройку языка: ", "Could not save the language setting: ") + err.Error())
	}
	return nil
}

// writeReport builds the standalone HTML and saves it under the user's
// Diagnorium/Reports cache directory with a unique timestamped name. It never
// overwrites a previous report and never writes next to the EXE by default.
func writeReport(report *reportmodel.Report) (string, string, error) {
	html, err := concisehtml.Generate(report)
	if err != nil {
		return "", "", err
	}
	path, err := saveReportHTML(html)
	if err != nil {
		return "", "", err
	}
	// The site form accepts JSON as well as the self-describing HTML. Keep a
	// JSON sidecar next to the HTML so the user can attach either file without
	// hunting for a conversion step.
	jsonPath := strings.TrimSuffix(path, filepath.Ext(path)) + ".json"
	data, jerr := json.Marshal(report)
	if jerr == nil {
		jerr = os.WriteFile(jsonPath, data, 0o600)
	}
	if jerr != nil {
		logGUI("write json sidecar: %v", jerr)
	}
	return string(html), path, nil
}

func saveReportHTML(html []byte) (string, error) {
	return saveReportHTMLPrefix(html, "diagnorium-report-")
}

func saveReportHTMLPrefix(html []byte, prefix string) (string, error) {
	var roots []string
	if cache, err := os.UserCacheDir(); err == nil {
		roots = append(roots, filepath.Join(cache, "Diagnorium", "Reports"))
	}
	roots = append(roots, filepath.Join(os.TempDir(), "Diagnorium", "Reports"))
	var lastErr error
	for _, dir := range roots {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			lastErr = err
			continue
		}
		f, err := os.CreateTemp(dir, prefix+time.Now().Format("20060102-150405")+"-*.html")
		if err != nil {
			lastErr = err
			continue
		}
		name := f.Name()
		_, werr := f.Write(html)
		cerr := f.Close()
		if werr == nil {
			werr = cerr
		}
		if werr != nil {
			_ = os.Remove(name)
			lastErr = werr
			continue
		}
		return name, nil
	}
	if lastErr == nil {
		lastErr = errors.New(applang.T("не найдено доступное место для отчёта", "no writable location for the report"))
	}
	return "", lastErr
}

var (
	user32          = windows.NewLazySystemDLL("user32")
	procMessageBoxW = user32.NewProc("MessageBoxW")
)

func messageBox(text, title string) {
	t, err := windows.UTF16PtrFromString(text)
	if err != nil {
		return
	}
	c, err := windows.UTF16PtrFromString(title)
	if err != nil {
		return
	}
	_, _, _ = procMessageBoxW.Call(0, uintptr(unsafe.Pointer(t)), uintptr(unsafe.Pointer(c)), 0x00000040)
}

// renderUIHTML inlines the locally embedded fonts and logo into the UI page.
// Everything is served from the EXE as data URIs: the page never needs the
// network, and the WebView2 CSP can stay strict (no remote origins).
func renderUIHTML() (string, error) {
	ui, err := guiAssets.ReadFile("ui.html")
	if err != nil {
		return "", err
	}
	html := string(ui)
	// B45: the interface language is resolved once per window from the shared
	// setting (or DIAGNORIUM_LANG). The JS dictionary uses the same strings;
	// data-lang-setting lets the language block mark the saved radio option
	// even before the bridge answers (and when the page is opened without it).
	html = strings.ReplaceAll(html, "{{LANG}}", string(applang.Current()))
	html = strings.ReplaceAll(html, "{{LANG_SETTING}}", applang.ReadSetting())
	html = strings.ReplaceAll(html, "{{TITLE}}", mainWindowTitle())
	fonts := map[string]string{
		"{{FONT_SANS_CYR}}":  "fonts/golos-text-cyrillic.woff2",
		"{{FONT_SANS_LAT}}":  "fonts/golos-text-latin.woff2",
		"{{FONT_MONO_CYR}}":  "fonts/jetbrains-mono-cyrillic.woff2",
		"{{FONT_MONO_LAT}}":  "fonts/jetbrains-mono-latin.woff2",
		"{{FONT_SERIF_CYR}}": "fonts/literata-cyrillic-wght-normal.woff2",
		"{{FONT_SERIF_LAT}}": "fonts/literata-latin-wght-normal.woff2",
	}
	for placeholder, name := range fonts {
		data, err := guiAssets.ReadFile(name)
		if err != nil {
			return "", err
		}
		html = strings.ReplaceAll(html, placeholder, base64.StdEncoding.EncodeToString(data))
	}
	logo, err := guiAssets.ReadFile("logo.svg")
	if err != nil {
		return "", err
	}
	html = strings.ReplaceAll(html, "{{LOGO}}", "data:image/svg+xml;base64,"+base64.StdEncoding.EncodeToString(logo))
	return html, nil
}

// uiReady is called by the page after the document and fonts have rendered.
// It writes the handshake file watched by runSupervisor; without it the
// supervisor treats WebView2 startup as failed and opens the native fallback.
func (g *gui) uiReady() bool {
	logGUI("uiReady: called by page")
	if mode := os.Getenv("DIAGNORIUM_SMOKE"); mode == "quick" || mode == "security" || mode == "cancel" || mode == "close" || mode == "close-security" || mode == "useful" || mode == "repeat" || mode == "netcheck" {
		logGUI("uiReady: smoke mode=%q", mode)
		if mode == "security" || mode == "close-security" {
			g.w.Eval(`document.getElementById("tab-security").click()`)
		}
		if mode == "useful" {
			g.w.Eval(`document.getElementById("tab-useful").click()`)
		}
		go func() {
			time.Sleep(700 * time.Millisecond)
			switch mode {
			case "security":
				_ = g.startSecurityScan()
			case "cancel":
				_ = g.startQuickScan()
				time.Sleep(500 * time.Millisecond)
				_ = g.cancelScan()
			case "close":
				_ = g.startQuickScan()
				time.Sleep(350 * time.Millisecond)
				g.w.Destroy()
			case "close-security":
				_ = g.startSecurityScan()
				time.Sleep(500 * time.Millisecond)
				g.w.Destroy()
			case "useful":
				// just show the tab; no scan
			case "netcheck":
				g.w.Dispatch(func() { g.w.Eval(`document.querySelector("[data-netcheck]").click()`) })
			case "quick":
				// Go through the real home button so the diagnostics tab,
				// progress screen and result are what the user actually sees.
				logGUI("smoke quick: clicking home-quick")
				g.w.Dispatch(func() {
					g.w.Eval(`document.getElementById("home-quick").click()`)
					logGUI("smoke quick: eval dispatched")
				})
			case "repeat":
				// Full UI path: click Start, wait for the Go scan to finish,
				// click "Повторить", wait for the second result.
				g.w.Eval(`document.getElementById("start-btn").click()`)
				waitForScan := func(prevGen uint64) bool {
					for i := 0; i < 120; i++ {
						time.Sleep(250 * time.Millisecond)
						g.mu.Lock()
						done := !g.scanning && g.gen > prevGen
						g.mu.Unlock()
						if done {
							return true
						}
					}
					return false
				}
				waitForScan(0)
				time.Sleep(400 * time.Millisecond)
				g.w.Eval(`document.getElementById("again-btn").click()`)
				waitForScan(1)
			default:
				_ = g.startQuickScan()
			}
		}()
	}
	if readyPath := os.Getenv("DIAGNORIUM_WEBVIEW_READY"); readyPath != "" {
		if err := os.WriteFile(readyPath, []byte("ready"), 0o600); err != nil {
			logGUI("uiReady: write failed: %v", err)
			return false
		}
	}
	return true
}

// uiLog forwards a short diagnostic message from the page to the GUI log.
func (g *gui) uiLog(msg string) error {
	logGUI("page: %s", msg)
	return nil
}
