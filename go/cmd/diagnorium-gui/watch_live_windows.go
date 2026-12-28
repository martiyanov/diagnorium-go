//go:build windows

package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/martiyanov/diagnorium-go/internal/applang"
	"github.com/martiyanov/diagnorium-go/internal/watch"
)

// watchLiveStatus is written by the --watch process once a second and read by
// the main window. It deliberately contains only a small live summary: the
// detailed episode remains in the local HTML/JSON report.
type watchLiveStatus struct {
	UpdatedAt            string        `json:"updated_at"`
	Running              bool          `json:"running"`
	State                string        `json:"state"` // off, warming, ready, paused, capturing, error
	StatusText           string        `json:"status_text"`
	Samples              int           `json:"samples"`
	SpanSeconds          float64       `json:"span_seconds"`
	PreSeconds           int           `json:"pre_seconds"`
	Progress             int           `json:"progress"`
	CaptureRemainingSecs int           `json:"capture_remaining_seconds"`
	CPUPercent           *float64      `json:"cpu_percent"`
	MemoryLoadPercent    *float64      `json:"memory_load_percent"`
	DiskLatencyMs        *float64      `json:"disk_latency_ms"`
	TopProcess           string        `json:"top_process"`
	TopProcessCPU        *float64      `json:"top_process_cpu"`
	Episodes             int           `json:"episodes"`
	LastReport           string        `json:"last_report"`
	LastReportAt         string        `json:"last_report_at"`
	LastDigest           *watch.Digest `json:"last_digest,omitempty"`
	LastMarkError        string        `json:"last_mark_error,omitempty"`
	LastError            string        `json:"last_error,omitempty"`
}

func watchStatusPath() string {
	return filepath.Join(filepath.Dir(watch.DefaultDir()), "status.json")
}

func watchMarkRequestPath() string {
	return filepath.Join(filepath.Dir(watch.DefaultDir()), "mark-request")
}

// requestWatchMark asks the running Watch process to record an episode. The
// main window and Watch are separate processes, so the request is a small
// atomic file picked up by statusLoop on the next tick.
func requestWatchMark() error {
	path := watchMarkRequestPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(time.Now().Format(time.RFC3339Nano)), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func latestEpisodeInfo() (int, string, string) {
	dir := watch.DefaultDir()
	paths, _ := filepath.Glob(filepath.Join(dir, "watch-*.json"))
	n := len(paths)
	report := watch.LatestReport(dir)
	if report == "" {
		return n, "", ""
	}
	at := ""
	if st, err := os.Stat(report); err == nil {
		at = st.ModTime().Format("2006-01-02 15:04")
	}
	return n, report, at
}

// latestEpisodeDigest loads the newest saved watch-*.json in Go and computes
// the same Digest the HTML report uses. The in-app summary never parses JSON
// in JavaScript; it receives this field through the bridge.
func latestEpisodeDigest() *watch.Digest {
	ep, _, err := watch.LatestEpisode(watch.DefaultDir())
	if err != nil {
		return nil
	}
	d := watch.SummarizeDigest(ep)
	return &d
}

// readWatchStatus returns the latest live snapshot. A missing or stale status
// file means Watch is not running; the last report remains available.
func readWatchStatus() watchLiveStatus {
	out := watchLiveStatus{
		State: "off", StatusText: applang.T("Поймать торможение не запущено", "Capture a slowdown is not running"),
		PreSeconds: 60, Running: false,
	}
	out.Episodes, out.LastReport, out.LastReportAt = latestEpisodeInfo()
	out.LastDigest = latestEpisodeDigest()
	if b, err := os.ReadFile(watchStatusPath()); err == nil {
		var f watchLiveStatus
		if json.Unmarshal(b, &f) == nil {
			t, terr := time.Parse(time.RFC3339, f.UpdatedAt)
			if terr == nil && time.Since(t) < 12*time.Second {
				f.Running = true
				// Always compute the saved-episode summary in this process too:
				// it works after an app restart and with a Watch process that
				// predates the digest field.
				f.LastDigest = out.LastDigest
				if f.Episodes == 0 {
					f.Episodes = out.Episodes
				}
				if f.LastReport == "" {
					f.LastReport = out.LastReport
					f.LastReportAt = out.LastReportAt
				}
				out = f
				return out
			}
		}
	}
	return out
}

func watchStatusMap() map[string]any {
	b, _ := json.Marshal(readWatchStatus())
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	return m
}

// openWatchReport opens the newest saved watch-*.html. The path is computed
// in Go (never passed from JavaScript), so the bridge cannot open arbitrary
// files; the in-app summary uses this instead of a local path.
func openWatchReport() error {
	p := watch.LatestReport(watch.DefaultDir())
	if p == "" {
		return errors.New(applang.T("Отчётов пока нет. Нажмите «Сейчас тормозит» во время замедления.",
			"No reports yet. Choose “It’s slow now” when the PC slows down."))
	}
	if err := openPath(p); err != nil {
		return errors.New(applang.T("Не удалось открыть отчёт: ", "Could not open the report: ") + err.Error())
	}
	return nil
}

func (g *gui) openWatchReport() error { return openWatchReport() }

// openLatestWatchReport is the native-fallback entry point (it has no JS
// bridge).
func openLatestWatchReport() { _ = openWatchReport() }

// writeLiveStatus atomically publishes a one-second snapshot for the main UI.
func (c *watchController) writeLiveStatus() {
	now := time.Now()
	st := c.m.Status()
	out := watchLiveStatus{
		UpdatedAt: now.Format(time.RFC3339), Running: true,
		PreSeconds: int(c.pre / time.Second), Samples: st.Samples,
		SpanSeconds: st.Span.Seconds(), LastError: st.LastError,
	}
	if out.PreSeconds <= 0 {
		out.PreSeconds = 60
	}
	switch {
	case st.Paused:
		out.State, out.StatusText = "paused", applang.T("На паузе", "Paused")
	case st.Capturing:
		out.State = "capturing"
	default:
		if st.Ready {
			out.State, out.StatusText = "ready", applang.T("Готов к записи", "Ready to record")
		} else {
			out.State, out.StatusText = "warming", applang.T("Накапливаю данные", "Collecting data")
		}
	}
	if st.Capturing {
		c.mu.Lock()
		start := c.markStart
		c.mu.Unlock()
		total := c.post
		if total <= 0 {
			total = 60 * time.Second
		}
		elapsed := now.Sub(start)
		if elapsed < 0 {
			elapsed = 0
		}
		pct := int(elapsed * 100 / total)
		if pct > 100 {
			pct = 100
		}
		out.Progress = pct
		rem := int((total - elapsed).Seconds())
		if rem < 0 {
			rem = 0
		}
		out.CaptureRemainingSecs = rem
		out.StatusText = applang.T("Записываю эпизод", "Recording an episode")
	} else {
		p := 0
		if out.PreSeconds > 0 {
			p = int(st.Span.Seconds() * 100 / float64(out.PreSeconds))
		}
		if p > 100 {
			p = 100
		}
		if p < 0 {
			p = 0
		}
		out.Progress = p
	}
	if s, ok := c.m.Latest(); ok {
		out.CPUPercent = s.CPUPercent
		out.MemoryLoadPercent = s.MemoryLoadPercent
		out.DiskLatencyMs = s.DiskLatencyMs
		if len(s.TopCPU) > 0 {
			out.TopProcess = s.TopCPU[0].Name
			v := s.TopCPU[0].CPUPercent
			out.TopProcessCPU = &v
		}
	}
	out.Episodes, out.LastReport, out.LastReportAt = latestEpisodeInfo()
	out.LastDigest = latestEpisodeDigest()
	c.mu.Lock()
	out.LastMarkError = c.lastMarkErr
	c.mu.Unlock()
	path := watchStatusPath()
	_ = os.MkdirAll(filepath.Dir(path), 0o700)
	if b, err := json.Marshal(out); err == nil {
		tmp := path + ".tmp"
		if os.WriteFile(tmp, b, 0o600) == nil {
			_ = os.Rename(tmp, path)
		}
	}
}

func (c *watchController) statusLoop() {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	c.writeLiveStatus()
	for {
		select {
		case <-c.ctx.Done():
			_ = os.Remove(watchStatusPath())
			return
		case <-t.C:
			if _, err := os.Stat(watchMarkRequestPath()); err == nil {
				_ = os.Remove(watchMarkRequestPath())
				c.mw.Synchronize(func() { c.mark() })
			}
			c.writeLiveStatus()
		}
	}
}
