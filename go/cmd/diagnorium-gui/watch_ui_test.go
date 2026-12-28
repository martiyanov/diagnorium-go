package main

import (
	"os"
	"strings"
	"testing"
)

func readUISource(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile("ui.html")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// TestWebviewWatchPanel checks the B110 "Capture a slowdown" home panel and
// the in-app summary hooks. The Windows files are not compiled on macOS/Linux,
// so the markup, script and bridge are checked as text.
func TestWebviewWatchPanel(t *testing.T) {
	html := readUISource(t)
	dict := webviewI18N(t, html)
	for _, want := range []string{
		`id="watch-live"`, `id="watch-start-btn"`, `id="watch-mark-btn"`,
		`id="watch-state"`, `id="watch-detail"`, `id="watch-report-btn"`,
		`data-i18n="watch.kicker"`, `data-i18n="watch.title"`, `data-i18n="watch.lead"`,
		`data-i18n="watch.step1"`, `data-i18n="watch.step2"`, `data-i18n="watch.step3"`,
		`id="watch-how-btn"`, `id="watch-example-btn"`, `id="watch-check-btn"`,
		`data-i18n="watch.forkTitle"`, `data-i18n="watch.checkComputer"`,
		`data-i18n="watch.howItWorks"`, `data-i18n="watch.example"`,
		`data-i18n="watch.local"`,
		`id="watch-summary"`, `id="watch-summary-kicker"`, `id="watch-summary-title"`,
		`id="watch-summary-sub"`, `id="watch-summary-complete"`, `id="watch-summary-metrics"`,
		`id="watch-summary-action"`, `id="watch-summary-open"`, `id="watch-summary-again"`,
		`id="watch-mark-error"`, `id="app-toast"`, `id="app-toast-text"`,
		`id="app-toast-go"`, `id="app-toast-close"`,
		`data-i18n="watch.summaryKicker"`, `data-i18n="watch.whatChanged"`,
		`data-i18n="watch.summaryAction"`, `data-i18n="watch.openReport"`,
		`data-i18n="watch.recordAnother"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("ui.html is missing %q", want)
		}
	}
	// Existing keys/buttons required by webview_lang_test and the tray flow.
	for key, want := range map[string][2]string{
		"watch.start":         {"Начать наблюдение →", "Start Watch →"},
		"watch.mark":          {"Сейчас тормозит", "It’s slow now"},
		"watch.offTitle":      {"Наблюдение выключено", "Watch is off"},
		"watch.kicker":        {"ЕСЛИ КОМПЬЮТЕР ТОРМОЗИТ ПЕРИОДИЧЕСКИ", "IF YOUR COMPUTER SLOWS DOWN NOW AND THEN"},
		"watch.title":         {"Поймать торможение", "Capture a slowdown"},
		"watch.lead":          {"Запишите, что происходит с компьютером именно в момент замедления.", "Record what is happening to your computer right at the moment of the slowdown."},
		"watch.local":         {"Работает в фоне. Данные остаются на компьютере.", "Runs in the background. Data stays on your computer."},
		"watch.summaryKicker": {"ЭПИЗОД ЗАПИСАН", "EPISODE RECORDED"},
	} {
		if got := dict["ru"][key]; got != want[0] {
			t.Errorf("RU %q = %q, want %q", key, got, want[0])
		}
		if got := dict["en"][key]; got != want[1] {
			t.Errorf("EN %q = %q, want %q", key, got, want[1])
		}
	}
	// The summary is rendered from the Go digest; JavaScript must not read the
	// episode JSON file itself.
	scriptStart := strings.Index(html, "<script>")
	script := html[scriptStart:]
	for _, want := range []string{
		"st.last_digest", "digest.metrics", "digest.title", "digest.action",
		"digest.complete", "watchLastEpisodeKey", "renderWatchSummary", "renderWatchLive",
		"watchOnHomeIdle", "showWatchToast", `win.openExternal("watchGuide")`,
		`win.openExternal("watchExample")`, "win.openWatchReport",
		"last_mark_error", "hideForLive", `liveState === "warming" || liveState === "capturing"`,
	} {
		if !strings.Contains(script, want) {
			t.Errorf("Watch script is missing %q", want)
		}
	}
	for _, forbidden := range []string{"fetch(", "XMLHttpRequest", "watch-202", "JSON.parse(st.last_digest"} {
		if strings.Contains(script, forbidden) {
			t.Errorf("Watch script must not read report JSON in JS (%q)", forbidden)
		}
	}
	// The "check the computer" fork must start the computer check.
	for _, want := range []string{
		`$("watch-check-btn").addEventListener("click"`, `setTab("diagnostics")`, `const b = $("start-btn")`,
	} {
		if !strings.Contains(script, want) {
			t.Errorf("watch-check-btn handler missing %q", want)
		}
	}
}

// TestWatchSummaryAndRoutingBridge checks the Go side: last_digest is computed
// from the latest watch-*.json in Go, the routing decision uses the visible
// main window at completion time, and errors never present "episode saved".
func TestWatchSummaryAndRoutingBridge(t *testing.T) {
	live, err := os.ReadFile("watch_live_windows.go")
	if err != nil {
		t.Fatal(err)
	}
	liveSrc := string(live)
	for _, want := range []string{
		`LastDigest           *watch.Digest`, `json:"last_digest,omitempty"`,
		`LastMarkError        string`, `json:"last_mark_error,omitempty"`,
		`watch.LatestEpisode(watch.DefaultDir())`, `watch.SummarizeDigest(ep)`,
		`out.LastDigest = latestEpisodeDigest()`, `f.LastDigest = out.LastDigest`,
		`out.LastMarkError = c.lastMarkErr`,
		`func openWatchReport() error`, `func (g *gui) openWatchReport() error`,
	} {
		if !strings.Contains(liveSrc, want) {
			t.Errorf("watch_live_windows.go is missing %q", want)
		}
	}

	win, err := os.ReadFile("watch_windows.go")
	if err != nil {
		t.Fatal(err)
	}
	winSrc := string(win)
	for _, want := range []string{
		`func mainWindowShown() bool`, `win.IsWindowVisible(hwnd)`, `win.IsIconic(hwnd)`,
		`func watchResultRoute() watchRoute`, `return routeInApp`, `return routeBrowser`,
		`func (c *watchController) finishMark(err error, jsonPath, htmlPath string, complete bool, route watchRoute)`,
		`route := watchResultRoute()`,
		`c.finishMark(nil, jsonPath, htmlPath, ep.Complete, route)`,
		`if !c.smoke && route == routeBrowser`,
		`c.lastMarkErr = err.Error()`, `c.lastMarkErr = ""`,
		`Episode saved. The summary is in the Diagnorium window.`,
		`Episode saved. Opening the report in your browser.`,
		`Could not save the episode: `,
		`Capture a slowdown: ready to record`, `Diagnorium Capture a slowdown`,
	} {
		if !strings.Contains(winSrc, want) {
			t.Errorf("watch_windows.go is missing %q", want)
		}
	}
	// The route must be decided after the episode is saved and before the
	// browser is opened; the old unconditional openPath(htmlPath) is gone.
	saveIdx := strings.Index(winSrc, "watch.SaveEpisode(c.dir, ep)")
	routeIdx := strings.Index(winSrc, "route := watchResultRoute()")
	openIdx := strings.Index(winSrc, "if err := openPath(htmlPath); err != nil")
	if saveIdx < 0 || routeIdx < 0 || openIdx < 0 || !(saveIdx < routeIdx && routeIdx < openIdx) {
		t.Errorf("route must be decided after saving and before opening: save=%d route=%d open=%d", saveIdx, routeIdx, openIdx)
	}
	// Error path: no browser opening and no success notification; the summary
	// renderer also hides itself when last_mark_error is set.
	ui := readUISource(t)
	if !strings.Contains(ui, `const hasError = !!(st && st.last_mark_error)`) || !strings.Contains(ui, "if (!digest || hideForLive || hasError) { box.hidden = true; return; }") {
		t.Error("ui.html must hide the in-app summary when the last save failed")
	}
	if !strings.Contains(ui, `errEl.hidden = !st.last_mark_error`) {
		t.Error("ui.html must show the save error in the Watch panel")
	}
	// The old unconditional "open the report in the browser" flow is removed.
	if strings.Contains(winSrc, "Episode saved. Opening the report in your browser.") && !strings.Contains(winSrc, "if route == routeInApp") {
		t.Error("browser notification must be conditional on the route")
	}
}

// TestWatchGuideAndExampleLinks checks the allowlisted URLs follow the UI
// language: RU → diagnorium.ru, EN → diagnorium.com/en.
func TestWatchGuideAndExampleLinks(t *testing.T) {
	b, err := os.ReadFile("links_windows.go")
	if err != nil {
		t.Fatal(err)
	}
	src := string(b)
	for _, want := range []string{
		`"watchGuide"`, `"watchExample"`, `applang.IsEN()`,
		`https://diagnorium.com/en/watch/`, `https://diagnorium.ru/watch/`,
		`https://diagnorium.com/en/watch/example/`, `https://diagnorium.ru/watch/example/`,
	} {
		if !strings.Contains(src, want) {
			t.Errorf("links_windows.go is missing %q", want)
		}
	}
	main, err := os.ReadFile("main_windows.go")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(main), `"openWatchReport":     g.openWatchReport`) {
		t.Error("main_windows.go must bind openWatchReport")
	}
}

// TestWatchFallbackTexts makes sure the native fallback uses the new name and
// still opens the latest report rather than a removed helper.
func TestWatchFallbackTexts(t *testing.T) {
	b, err := os.ReadFile("fallback_windows.go")
	if err != nil {
		t.Fatal(err)
	}
	src := string(b)
	for _, want := range []string{
		"Capture a slowdown is off", "Capture a slowdown is on",
		"CAPTURE A SLOWDOWN · EPISODE RECORDING", "openLatestWatchReport()",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("fallback_windows.go is missing %q", want)
		}
	}
	if !strings.Contains(src, "func openLatestWatchReport()") {
		// The implementation lives in watch_live_windows.go; the fallback only
		// calls it. This assertion documents that the call target exists.
		live, _ := os.ReadFile("watch_live_windows.go")
		if !strings.Contains(string(live), "func openLatestWatchReport()") {
			t.Error("openLatestWatchReport is not defined in watch_live_windows.go")
		}
	}
}
