//go:build windows

package main

import "github.com/martiyanov/diagnorium-go/internal/applang"

// Official external pages opened from the "Полезное" tab. The WebView2 bridge
// accepts only these IDs; the page never navigates to arbitrary URLs.
var externalURLs = map[string]string{
	// Antivirus / one-time scanners (official vendor pages).
	"kvrt":   "https://www.kaspersky.ru/downloads/free-virus-removal-tool",
	"drweb":  "https://free.drweb.com/download+cureit+free/",
	"safety": "https://learn.microsoft.com/ru-ru/defender-endpoint/safety-scanner-download",
	"eset":   "https://www.eset.com/int/home/online-scanner/",
	// Remote assistance (research 23.12.2026: Russia-friendly options first).
	"rudesktop":   "https://rudesktop.ru/",
	"litemanager": "https://litemanager.ru/download/",
	"getscreen":   "https://getscreen.me/ru/",
	"rustdesk":    "https://rustdesk.com/",
	// Open-source repository: current app source, site and tests.
	"repo": "https://github.com/martiyanov/diagnorium-go",
	// Feedback: opens the default mail app with a prepared subject.
	"feedback": "mailto:support@diagnorium.com?subject=Diagnorium%20feedback",
	// Official HWiNFO website; Diagnorium never downloads or installs it.
	"hwinfo": "https://www.hwinfo.com/",
	// Google AI Mode: opened only by an explicit user action. No report data is
	// passed via the URL; the user decides what to paste or attach there.
	"google-ai": "https://www.google.com/ai",
}

func externalURL(id string) (string, bool) {
	// Watch guide and the deterministic demo report follow the interface
	// language: RU → diagnorium.ru, EN → diagnorium.com/en.
	switch id {
	case "watchGuide":
		if applang.IsEN() {
			return "https://diagnorium.com/en/watch/", true
		}
		return "https://diagnorium.ru/watch/", true
	case "watchExample":
		if applang.IsEN() {
			return "https://diagnorium.com/en/watch/example/", true
		}
		return "https://diagnorium.ru/watch/example/", true
	case "coolingGuide":
		return coolingGuideURL(), true
	}
	u, ok := externalURLs[id]
	return u, ok
}

// coolingGuideURL returns the official guide about getting a CSV log from
// HWiNFO and choosing it in Diagnorium. The HWiNFO program itself is a
// separate product: Diagnorium only links to it and never downloads or runs it.
func coolingGuideURL() string {
	if applang.IsEN() {
		return "https://diagnorium.com/en/guides/hwinfo-cooling/"
	}
	return "https://diagnorium.ru/guides/hwinfo-cooling/"
}

// updateDownloadURL and updateReleaseNotesURL are fixed official pages for
// the manual update flow (B118). They are not read from the manifest, so a
// compromised manifest cannot redirect the user to an arbitrary page.
func updateDownloadURL() string {
	if applang.IsEN() {
		return "https://diagnorium.com/en/download/"
	}
	return "https://diagnorium.ru/download/"
}

func updateReleaseNotesURL(version string) string {
	if validReleaseVersion(version) {
		return "https://github.com/martiyanov/diagnorium-go/releases/tag/v" + version
	}
	return "https://github.com/martiyanov/diagnorium-go/releases"
}

// validReleaseVersion accepts only a strict stable X.Y.Z version. It is used
// before building the release notes URL; the update package validates the same
// version separately.
func validReleaseVersion(v string) bool {
	parts := 0
	for _, p := range splitVersion(v) {
		if p == "" {
			return false
		}
		for _, c := range p {
			if c < '0' || c > '9' {
				return false
			}
		}
		parts++
	}
	return parts == 3 && len(v) <= 20
}

func splitVersion(v string) []string {
	out := []string{""}
	for _, c := range v {
		if c == '.' {
			out = append(out, "")
			continue
		}
		out[len(out)-1] += string(c)
	}
	return out
}
