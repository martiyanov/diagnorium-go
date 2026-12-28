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
	}
	u, ok := externalURLs[id]
	return u, ok
}
