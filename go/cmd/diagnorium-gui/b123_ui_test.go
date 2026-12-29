package main

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// B123: user-facing errors are human messages with a next step, optional
// technical Details and a retry; raw bridge/JS errors never become the main text.
func TestB123HumanErrorsInWebview(t *testing.T) {
	ui := readUISource(t)
	if !strings.Contains(ui, `function showUserError(el, opts)`) {
		t.Fatal("ui.html must define the shared human-error helper")
	}
	if !strings.Contains(ui, `function errText(e)`) {
		t.Fatal("ui.html must separate technical text into errText()")
	}
	// Every .error container is an alert and is a div (Details is flow content).
	for _, m := range regexp.MustCompile(`<(p|div) class="error" id="[^"]+"[^>]*>`).FindAllString(ui, -1) {
		if !strings.HasPrefix(m, "<div ") {
			t.Errorf("error container must be a div: %s", m)
		}
		if !strings.Contains(m, `role="alert"`) {
			t.Errorf("error container must have role=alert: %s", m)
		}
	}
	if regexp.MustCompile(`<p class="error"`).MatchString(ui) {
		t.Error("no <p class=\"error\"> containers may remain")
	}
	if !strings.Contains(ui, `<div class="watch-mark-error" id="watch-mark-error" role="alert" hidden></div>`) {
		t.Error("watch-mark-error must be a role=alert div")
	}
	// No raw JS/Bridge error text passed to showError().
	for _, re := range []*regexp.Regexp{
		regexp.MustCompile(`showError\([^\n]*\.message`),
		regexp.MustCompile(`showError\([^\n]*String\(e`),
	} {
		if m := re.FindString(ui); m != "" {
			t.Errorf("raw error text passed to showError(): %s", m)
		}
	}
	// Technical Go details are a separate field, never the human message.
	if !strings.Contains(ui, `details: r.error_detail || ""`) {
		t.Error("scan errors must show r.error_detail under Details")
	}
	for _, want := range []string{
		`t("errors.openReportBrowser")`, `t("errors.openReportBrowserHint")`,
		`t("errors.saveReport")`, `t("errors.saveReportHint")`,
		`t("errors.openPage")`, `t("errors.openPageHint")`,
		`t("errors.openWinSec")`, `t("errors.openWinSecHint")`,
		`t("errors.retry")`, `t("errors.details")`,
		`t("watch.saveError")`, `t("watch.saveErrorHint")`,
	} {
		if !strings.Contains(ui, want) {
			t.Errorf("ui.html is missing human error key %s", want)
		}
	}
}

// B123: answer next to the number — Key point above the tiles, a finding next
// to its tile and a jump to the existing next step.
func TestB123AnswerNextToNumber(t *testing.T) {
	ui := readUISource(t)
	for _, want := range []string{
		`id="result-key"`, `id="result-key-body"`, `data-i18n="result.key"`,
		`id="ov-cpu-meaning"`, `id="ov-memory-meaning"`, `id="ov-disk-meaning"`,
		`id="ov-startup-meaning"`, `id="ov-stability-meaning"`,
		`id="ov-cpu-action"`, `id="ov-memory-action"`, `id="ov-disk-action"`,
		`id="ov-stability-action"`,
		`function renderTileAnswers(items, steps)`, `function summaryItemNode(it)`,
		`renderResultSummary(r.summary, r.next_steps)`,
		`data-goto-area`, `li.classList.add("is-next-target")`,
	} {
		if !strings.Contains(ui, want) {
			t.Errorf("ui.html is missing %q", want)
		}
	}
	// The first summary item moves to Key point and must not also be rendered
	// in the lower "In short" list.
	if !strings.Contains(ui, `if (idx === 0) return;`) {
		t.Error("the first summary item must not be rendered twice")
	}
}

// B123: Watch has no dead "—"/"No episodes yet" empty state and no raw error text.
func TestB123WatchEmptyState(t *testing.T) {
	ui := readUISource(t)
	for _, want := range []string{
		`data-i18n="watch.noEpisodesHint"`, `t("watch.noEpisodesHint")`,
		`fmtWatchPct(st.cpu_percent, true)`, `fmtWatchPct(st.memory_load_percent, true)`,
		`fmtWatchMs(st.disk_latency_ms, true)`, `t("watch.pending")`,
		`t("watch.collectError")`,
	} {
		if !strings.Contains(ui, want) {
			t.Errorf("ui.html is missing %q", want)
		}
	}
	if strings.Contains(ui, `detail += " · " + st.last_error`) {
		t.Error("Watch must not append raw last_error to the visible detail")
	}
	if strings.Contains(ui, `t("watch.noEpisodes")`) {
		t.Error("the dead 'No episodes yet' text must not be used in the live card")
	}
	if !strings.Contains(ui, `errEl.hidden = !st.last_mark_error`) {
		t.Error("watch-mark-error visibility contract changed")
	}
}

// B123: the native fallback shows human messages and logs raw errors locally.
func TestB123NativeFallbackHumanErrors(t *testing.T) {
	b, err := os.ReadFile("fallback_windows.go")
	if err != nil {
		t.Fatal(err)
	}
	src := string(b)
	if !strings.Contains(src, `func logNativeError(where string, err error)`) {
		t.Fatal("fallback must log raw errors locally")
	}
	if strings.Contains(src, `+err.Error()`) || strings.Contains(src, `+ err.Error()`) {
		t.Error("fallback dialogs must not append raw err.Error() to user text")
	}
	for _, want := range []string{
		"Could not open the report. Try again.",
		"Could not save the report. Check free space and folder access.",
		"Could not open the page. Check your internet connection and default browser.",
		"Could not run the check. Try again.",
		"Could not save the report. Check that the folder is writable, then try again.",
		"Check free disk space and choose “It’s slow now” again.",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("fallback is missing human text %q", want)
		}
	}
	// The raw watch error is logged, not shown.
	if !strings.Contains(src, `logNativeError("save watch episode", errors.New(st.LastMarkError))`) {
		t.Error("fallback must log the raw Watch save error")
	}
	// Raw details are emitted as a separate field by the bridge.
	m, err := os.ReadFile("main_windows.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`ErrorDetail string`, `json:"error_detail,omitempty"`, `ErrorDetail: err.Error()`, `ErrorDetail: saveErr.Error()`} {
		if !strings.Contains(string(m), want) {
			t.Errorf("main_windows.go is missing %q", want)
		}
	}
}
