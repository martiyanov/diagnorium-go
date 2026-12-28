//go:build windows

package main

import (
	"context"
	"encoding/json"
	"time"

	"github.com/martiyanov/diagnorium-go/internal/updcheck"
)

// updateManifestURL is fixed at build time. Production builds use
// DefaultManifestURL; a gate/test build may override it with
// -ldflags "-X main.updateManifestURL=...", but the manifest host is still
// checked by the update package. There is deliberately no CLI flag,
// environment variable, settings file or WebView bridge that can change it.
var updateManifestURL = updcheck.DefaultManifestURL

type updateDoneEvent struct {
	State            string `json:"state"`
	InstalledVersion string `json:"installedVersion,omitempty"`
	LatestVersion    string `json:"latestVersion,omitempty"`
	ReleaseDate      string `json:"releaseDate,omitempty"`
}

func checkForUpdate(ctx context.Context) updcheck.Result {
	return updcheck.Check(ctx, updcheck.Options{
		ManifestURL:    updateManifestURL,
		CurrentVersion: appVersion,
		OSBuild:        updcheck.CurrentOSBuild(),
	})
}

// checkUpdate starts the manual update check and returns immediately. The
// network request runs in a goroutine; the result is emitted asynchronously
// to the WebView2 page, so the GUI thread is never blocked by the request.
// Repeated clicks while a check is running are ignored.
func (g *gui) checkUpdate() error {
	g.mu.Lock()
	if g.updateRunning {
		g.mu.Unlock()
		return nil
	}
	g.updateRunning = true
	g.updateGen++
	gen := g.updateGen
	g.mu.Unlock()
	g.updateWG.Add(1)
	go g.runUpdateCheck(gen)
	return nil
}

func (g *gui) runUpdateCheck(gen uint64) {
	defer g.updateWG.Done()
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	r := checkForUpdate(ctx)
	g.mu.Lock()
	if g.updateGen == gen {
		g.updateRunning = false
		g.updateLatest = r.LatestVersion
	}
	g.mu.Unlock()
	g.emitUpdate(gen, updateDoneEvent{
		State:            r.State,
		InstalledVersion: r.InstalledVersion,
		LatestVersion:    r.LatestVersion,
		ReleaseDate:      r.ReleaseDate,
	})
}

func (g *gui) emitUpdate(gen uint64, ev updateDoneEvent) {
	g.mu.Lock()
	current := g.updateGen == gen
	g.mu.Unlock()
	if !current {
		return
	}
	b, err := json.Marshal(ev)
	if err != nil {
		return
	}
	code := "window.__updateDone && window.__updateDone(" + string(b) + ");"
	g.w.Dispatch(func() { g.w.Eval(code) })
}

// openUpdateDownload and openUpdateNotes open fixed official pages only.
// The manifest's arbitrary URL fields are validated but are never used as
// navigation targets.
func (g *gui) openUpdateDownload() error { return openPath(updateDownloadURL()) }

func (g *gui) openUpdateNotes() error {
	g.mu.Lock()
	version := g.updateLatest
	g.mu.Unlock()
	return openPath(updateReleaseNotesURL(version))
}
