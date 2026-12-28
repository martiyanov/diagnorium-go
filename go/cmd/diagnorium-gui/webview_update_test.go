package main

import (
	"os"
	"strings"
	"testing"
)

// B118/B116 WebView2 guard. These are source-level checks because the Windows
// bridge files are not compiled by `go test` on macOS/Linux.
func TestWebviewUpdateAndCoolingUI(t *testing.T) {
	html := webviewReadUI(t)
	dict := webviewI18N(t, html)
	for _, key := range []string{
		"about.title", "about.version", "about.check", "about.checking", "about.available",
		"about.installedNew", "about.upToDate", "about.revoked", "about.offline", "about.manifestError",
		"about.unsupported", "about.download", "about.notes", "about.later",
		"cooling.title", "cooling.lead", "cooling.step1", "cooling.step2", "cooling.step3",
		"cooling.step4", "cooling.guide", "cooling.pick", "cooling.cancel", "cooling.only",
		"cooling.site", "cooling.opened", "cooling.error",
	} {
		for _, lang := range []string{"ru", "en"} {
			if strings.TrimSpace(dict[lang][key]) == "" {
				t.Errorf("update/cooling key %q is missing from %s dictionary", key, lang)
			}
		}
	}
	for _, id := range []string{
		"about", "about-title", "check-update-btn", "update-result", "update-status", "update-actions",
		"update-download-btn", "update-notes-btn", "update-later-btn", "update-detail", "update-error",
		"cooling-intro", "cooling-intro-title", "cooling-guide-btn", "cooling-pick-btn",
		"cooling-cancel-btn", "cooling-site-btn",
	} {
		if !strings.Contains(html, `id="`+id+`"`) {
			t.Errorf("ui.html: id=%q is missing", id)
		}
	}
	for _, want := range []string{
		"window.__updateDone =", "win.checkUpdate()", "win.openUpdateDownload()", "win.openUpdateNotes()",
		`win.openExternal("coolingGuide")`, `win.openExternal("hwinfo")`, "Проверить охлаждение по логу HWiNFO",
		"Check cooling from an HWiNFO log",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("ui.html lost update/cooling hook %q", want)
		}
	}
	// The update check must remain a bridge call from the button; the page
	// must not get its own network API and the CSP must stay locked down.
	for _, forbidden := range []string{"fetch(", "XMLHttpRequest", "WebSocket(", "EventSource"} {
		if strings.Contains(html, forbidden) {
			t.Errorf("ui.html must not use network API %q", forbidden)
		}
	}
	if !strings.Contains(html, "connect-src 'none'") {
		t.Error("ui.html: CSP connect-src 'none' is missing")
	}
	// Old wording that contradicted the update check must be gone.
	for _, old := range []string{"единственное действие Diagnorium, которое обращается к сети", "the only Diagnorium action that uses the network"} {
		if strings.Contains(html, old) {
			t.Errorf("ui.html still contains outdated single-network claim %q", old)
		}
	}
	if !strings.Contains(html, "CSV обработан локально и никуда не отправлялся") {
		t.Error("ui.html: HWiNFO success note must say the CSV was processed locally")
	}
}

func TestUpdateGoSourceGuards(t *testing.T) {
	update, err := os.ReadFile("update_windows.go")
	if err != nil {
		t.Fatal(err)
	}
	src := string(update)
	for _, want := range []string{
		"var updateManifestURL = updcheck.DefaultManifestURL",
		"func (g *gui) checkUpdate() error",
		"func (g *gui) openUpdateDownload() error",
		"func (g *gui) openUpdateNotes() error",
		"window.__updateDone",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("update_windows.go lost %q", want)
		}
	}
	for _, forbidden := range []string{"os.Getenv", "os.Args", "flag.", "LookupEnv"} {
		if strings.Contains(src, forbidden) {
			t.Errorf("update_windows.go must not allow runtime manifest overrides (%q)", forbidden)
		}
	}
	mainSrc, err := os.ReadFile("main_windows.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"checkUpdate":`, `"openUpdateDownload":`, `"openUpdateNotes":`} {
		if !strings.Contains(string(mainSrc), want) {
			t.Errorf("main_windows.go does not bind %s", want)
		}
	}
	// The manifest is built from a strict version before opening release notes.
	linksSrc, err := os.ReadFile("links_windows.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"func updateDownloadURL()", "func updateReleaseNotesURL(", "func coolingGuideURL()", "https://www.hwinfo.com/"} {
		if !strings.Contains(string(linksSrc), want) {
			t.Errorf("links_windows.go lost %q", want)
		}
	}
	// Update check must not sneak into the local-only scan/watch pipeline.
	for _, f := range []string{
		"../../internal/quickrun/quickrun.go", "../../internal/watch/report.go", "../../internal/securityscan/model.go",
	} {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), "updcheck") || strings.Contains(string(b), "net/http") {
			t.Errorf("%s must stay local (references updcheck or net/http)", f)
		}
	}
}
