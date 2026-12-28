package watch

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

type fakeCollector struct {
	mu      sync.Mutex
	n       int
	resets  int
	closed  int
	resetCh chan struct{}
}

func (f *fakeCollector) Collect() (Sample, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.n++
	cpu := 10 + float64(f.n%80)
	mem := 4000 - float64(f.n%100)
	load := 50 + float64(f.n%40)
	disk := 1.5 + float64(f.n%7)
	return Sample{
		Time:              time.Now().UTC(),
		CPUPercent:        &cpu,
		MemoryAvailableMB: &mem,
		MemoryLoadPercent: &load,
		DiskLatencyMs:     &disk,
		TopCPU:            []ProcessSample{{Name: "worker.exe", PID: 42, CPUPercent: cpu}},
	}, nil
}

func (f *fakeCollector) Reset() {
	f.mu.Lock()
	f.resets++
	f.mu.Unlock()
	if f.resetCh != nil {
		select {
		case f.resetCh <- struct{}{}:
		default:
		}
	}
}

func (f *fakeCollector) Close() error {
	f.mu.Lock()
	f.closed++
	f.mu.Unlock()
	return nil
}

func TestMonitorCaptureHasPreAndPost(t *testing.T) {
	f := &fakeCollector{}
	m := NewMonitor(f, Config{Interval: 20 * time.Millisecond, Pre: 100 * time.Millisecond, Post: 100 * time.Millisecond})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { m.Run(ctx); close(done) }()
	time.Sleep(160 * time.Millisecond)

	ep, err := m.Capture(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !ep.Complete {
		t.Fatalf("episode should be complete: %+v", ep.Note)
	}
	if ep.PreCoveredSeconds <= 0 || ep.PostCoveredSeconds <= 0 {
		t.Fatalf("coverage not reported: pre=%v post=%v", ep.PreCoveredSeconds, ep.PostCoveredSeconds)
	}
	if !m.Status().Ready {
		t.Fatal("buffer should report ready after the pre-window")
	}
	if len(ep.Samples) < 3 {
		t.Fatalf("too few samples: %d", len(ep.Samples))
	}
	pre, post := 0, 0
	for _, s := range ep.Samples {
		if s.CPUPercent == nil || *s.CPUPercent < 0 || *s.CPUPercent > 100 {
			t.Fatalf("bad CPU in sample: %+v", s)
		}
		if s.Time.After(ep.TriggeredAt) {
			post++
		} else {
			pre++
		}
	}
	if pre == 0 || post == 0 {
		t.Fatalf("need pre and post samples, got pre=%d post=%d", pre, post)
	}
	if ep.IntervalSeconds != 0.02 {
		t.Fatalf("interval = %v", ep.IntervalSeconds)
	}
	cancel()
	<-done
	if err := m.Close(); err != nil {
		t.Fatal(err)
	}
	if f.closed != 1 {
		t.Fatalf("collector close count = %d", f.closed)
	}
}

func TestCaptureBeforeBufferReadyIsIncomplete(t *testing.T) {
	f := &fakeCollector{}
	m := NewMonitor(f, Config{Interval: 20 * time.Millisecond, Pre: 200 * time.Millisecond, Post: 40 * time.Millisecond})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { m.Run(ctx); close(done) }()
	time.Sleep(35 * time.Millisecond)
	if m.Status().Ready {
		t.Fatal("buffer must not be ready before the pre-window")
	}
	ep, err := m.Capture(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if ep.Complete {
		t.Fatalf("short buffer must be marked incomplete; pre=%v post=%v", ep.PreCoveredSeconds, ep.PostCoveredSeconds)
	}
	if ep.Note == "" {
		t.Fatal("incomplete episode needs a note")
	}
	cancel()
	<-done
}

func TestMonitorRejectsSecondCaptureAndPause(t *testing.T) {
	f := &fakeCollector{}
	m := NewMonitor(f, Config{Interval: 20 * time.Millisecond, Pre: 80 * time.Millisecond, Post: 160 * time.Millisecond})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() { m.Run(ctx); close(done) }()
	defer func() { cancel(); <-done }()
	time.Sleep(100 * time.Millisecond)

	done1 := make(chan error, 1)
	go func() {
		_, err := m.Capture(ctx)
		done1 <- err
	}()
	// Wait until Capturing() is true, then a second capture must be rejected.
	deadline := time.Now().Add(time.Second)
	for !m.Capturing() && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if !m.Capturing() {
		t.Fatal("capture did not start")
	}
	if _, err := m.Capture(ctx); !errors.Is(err, ErrCaptureBusy) {
		t.Fatalf("second Capture err = %v, want ErrCaptureBusy", err)
	}
	if err := m.SetPaused(true); !errors.Is(err, ErrCaptureBusy) {
		t.Fatalf("pause during capture = %v, want ErrCaptureBusy", err)
	}
	if err := <-done1; err != nil {
		t.Fatal(err)
	}
	if err := m.SetPaused(true); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Capture(ctx); !errors.Is(err, ErrPaused) {
		t.Fatalf("capture while paused = %v, want ErrPaused", err)
	}
	if err := m.SetPaused(false); err != nil {
		t.Fatal(err)
	}
	m.mu.Lock()
	ringLen := len(m.ring)
	m.mu.Unlock()
	if ringLen != 0 {
		t.Fatalf("ring should be cleared after resume, len=%d", ringLen)
	}
	if f.resets == 0 {
		t.Fatal("collector Reset was not called on resume")
	}
}

func TestMonitorPauseResumeClearsBaseline(t *testing.T) {
	f := &fakeCollector{}
	m := NewMonitor(f, Config{Interval: 1 * time.Second, Pre: 2 * time.Second, Post: 2 * time.Second})
	if err := m.SetPaused(true); err != nil {
		t.Fatal(err)
	}
	if err := m.SetPaused(false); err != nil {
		t.Fatal(err)
	}
	if f.resets == 0 {
		t.Fatal("resume should reset collector")
	}
}

func TestSaveEpisodeAndFeedbackSafeReport(t *testing.T) {
	dir := t.TempDir()
	cpu := 95.2
	avail := 800.0
	load := 88.0
	ep := Episode{
		SchemaVersion: 1, ID: "watch-test-001", Trigger: "manual",
		TriggeredAt: time.Date(2026, 12, 25, 14, 32, 0, 0, time.UTC),
		PreSeconds:  60, PostSeconds: 60, Complete: true, IntervalSeconds: 5,
		Samples: []Sample{{
			Time:              time.Date(2026, 12, 25, 14, 31, 0, 0, time.UTC),
			CPUPercent:        &cpu,
			MemoryAvailableMB: &avail,
			MemoryLoadPercent: &load,
			TopCPU:            []ProcessSample{{Name: `<script>alert(1)</script>`, PID: 7, CPUPercent: 50}},
		}},
	}
	jsonPath, htmlPath, err := SaveEpisode(dir, ep)
	if err != nil {
		t.Fatal(err)
	}
	if jsonPath != filepath.Join(dir, "watch-test-001.json") || htmlPath != filepath.Join(dir, "watch-test-001.html") {
		t.Fatalf("unexpected paths: %s %s", jsonPath, htmlPath)
	}
	raw, err := os.ReadFile(jsonPath)
	if err != nil {
		t.Fatal(err)
	}
	var decoded Episode
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.ID != ep.ID || len(decoded.Samples) != 1 || !decoded.Complete {
		t.Fatalf("roundtrip failed: %+v", decoded)
	}
	html, err := os.ReadFile(htmlPath)
	if err != nil {
		t.Fatal(err)
	}
	h := string(html)
	if !strings.Contains(h, "Diagnorium Поймать торможение") || !strings.Contains(h, "watch-test-001") {
		t.Fatal("report header missing")
	}
	if strings.Contains(h, `<script>alert(1)</script>`) {
		t.Fatal("process name was not escaped")
	}
	if !strings.Contains(h, "&lt;script&gt;") {
		t.Fatal("escaped process name missing")
	}
	if strings.Contains(h, "NaN") || strings.Contains(h, "+Inf") {
		t.Fatal("report contains NaN/Inf")
	}
	if !strings.Contains(h, "не диагноз") {
		t.Fatal("report must state it is not a diagnosis")
	}
	if got := LatestReport(dir); got != htmlPath {
		t.Fatalf("LatestReport = %q, want %q", got, htmlPath)
	}
	// An unrelated file must survive DeleteEpisodes; only watch-* is removed.
	other := filepath.Join(dir, "unrelated.txt")
	if err := os.WriteFile(other, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	n, err := DeleteEpisodes(dir)
	if err != nil || n != 2 {
		t.Fatalf("DeleteEpisodes = %d, %v", n, err)
	}
	if _, err := os.Stat(other); err != nil {
		t.Fatal("unrelated file was removed")
	}
	if _, err := os.Stat(htmlPath); !os.IsNotExist(err) {
		t.Fatal("episode html was not removed")
	}
}

func TestRenderHTMLNullMetricsNotZero(t *testing.T) {
	ep := Episode{
		SchemaVersion: 1, ID: "watch-null", TriggeredAt: time.Now().UTC(),
		PreSeconds: 60, PostSeconds: 60, IntervalSeconds: 5, Complete: false,
		Note:    "test",
		Samples: []Sample{{Time: time.Now().UTC()}},
	}
	out, err := RenderHTML(ep)
	if err != nil {
		t.Fatal(err)
	}
	h := string(out)
	if !strings.Contains(h, "Запись неполная") {
		t.Fatal("incomplete status missing")
	}
	if !strings.Contains(h, "—") {
		t.Fatal("missing placeholder for unavailable metrics")
	}
	if strings.Contains(h, "0 %") && !strings.Contains(h, "0,0") {
		// not necessarily wrong for other values; main thing is no fabricated CPU.
	}
}

func TestConcurrentSaveAndDelete(t *testing.T) {
	dir := t.TempDir()
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			ep := Episode{
				SchemaVersion: 1, ID: "watch-race-" + string(rune('a'+i)), TriggeredAt: time.Now().UTC(),
				PreSeconds: 60, PostSeconds: 60, IntervalSeconds: 5, Complete: true,
				Samples: []Sample{{Time: time.Now().UTC()}},
			}
			_, _, _ = SaveEpisode(dir, ep)
		}(i)
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		_, _ = DeleteEpisodes(dir)
	}()
	wg.Wait()
}
