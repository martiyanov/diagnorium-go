package watch

import (
	"context"
	"errors"
	"sync"
	"time"
)

// ErrPaused is returned when an episode is requested while monitoring is paused.
var ErrPaused = errors.New("watch: monitoring is paused")

// ErrCaptureBusy is returned when an episode is already being recorded.
var ErrCaptureBusy = errors.New("watch: an episode is already being recorded")

// Config controls the sampling interval and the recorded interval around a
// user mark. Defaults: 5 seconds, 60 seconds before and 60 seconds after.
type Config struct {
	Interval time.Duration
	Pre      time.Duration
	Post     time.Duration
}

func (c Config) normalized() Config {
	if c.Interval <= 0 {
		c.Interval = 5 * time.Second
	}
	if c.Pre <= 0 {
		c.Pre = 60 * time.Second
	}
	if c.Post <= 0 {
		c.Post = 60 * time.Second
	}
	return c
}

// Monitor owns the collection loop and the in-memory ring buffer. All public
// methods are safe for concurrent use. External output (JSON/HTML) is written
// by SaveEpisode after Capture returns.
type Monitor struct {
	c   Collector
	cfg Config

	mu          sync.Mutex
	ring        []Sample
	ringCap     int
	paused      bool
	capturing   bool
	lastSample  time.Time
	lastErrText string
}

// NewMonitor creates a Monitor. Call Run in a goroutine to start sampling.
func NewMonitor(c Collector, cfg Config) *Monitor {
	cfg = cfg.normalized()
	// Keep at least five minutes (bounded by the pre-window), so the ring is
	// useful for diagnostics even if a later UI wants a bit more context.
	cap := int((5 * time.Minute) / cfg.Interval)
	if need := int(cfg.Pre/cfg.Interval) + 3; cap < need {
		cap = need
	}
	if cap < 2 {
		cap = 2
	}
	return &Monitor{c: c, cfg: cfg, ringCap: cap}
}

// Run samples immediately and then every Config.Interval until ctx is done.
// A failing collector is retried on the next tick; the last error is exposed
// by LastError. Run does not close the collector; call Close after Run exits.
func (m *Monitor) Run(ctx context.Context) {
	m.sampleOnce()
	t := time.NewTicker(m.cfg.Interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			m.sampleOnce()
		}
	}
}

func (m *Monitor) sampleOnce() {
	m.mu.Lock()
	if m.paused {
		m.mu.Unlock()
		return
	}
	last := m.lastSample
	m.mu.Unlock()

	now := time.Now().UTC()
	if !last.IsZero() && now.Sub(last) > m.cfg.Interval*5/2 {
		// Sleep/hibernation or a stalled loop: baselines are no longer valid.
		m.c.Reset()
		m.mu.Lock()
		m.ring = nil
		m.lastSample = time.Time{}
		m.mu.Unlock()
	}
	s, err := m.c.Collect()
	if err != nil {
		m.mu.Lock()
		m.lastErrText = err.Error()
		m.mu.Unlock()
		return
	}
	if s.Time.IsZero() {
		s.Time = now
	}
	m.mu.Lock()
	if m.paused {
		m.mu.Unlock()
		return
	}
	m.ring = append(m.ring, s)
	if len(m.ring) > m.ringCap {
		m.ring = append([]Sample(nil), m.ring[len(m.ring)-m.ringCap:]...)
	}
	m.lastSample = s.Time
	m.lastErrText = ""
	m.mu.Unlock()
}

// SetPaused stops or resumes collection. Pausing while an episode is being
// recorded is rejected. Resuming clears baselines and the ring buffer.
func (m *Monitor) SetPaused(paused bool) error {
	m.mu.Lock()
	if m.capturing && paused {
		m.mu.Unlock()
		return ErrCaptureBusy
	}
	changed := m.paused != paused
	m.paused = paused
	if paused {
		m.mu.Unlock()
		return nil
	}
	if !changed {
		m.mu.Unlock()
		return nil
	}
	m.ring = nil
	m.lastSample = time.Time{}
	m.mu.Unlock()
	m.c.Reset()
	return nil
}

// Paused reports whether sampling is paused.
func (m *Monitor) Paused() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.paused
}

// Capturing reports whether an episode is currently being recorded.
func (m *Monitor) Capturing() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.capturing
}

// LastError returns the last collector error, if any.
func (m *Monitor) LastError() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.lastErrText
}

// Capture records an episode: it snapshots the ring at the mark, keeps
// sampling for cfg.Post (Run must be running), and returns the combined
// measurements. A single Capture may run at a time. If ctx ends early the
// episode is returned with Complete=false instead of being lost.
func (m *Monitor) Capture(ctx context.Context) (Episode, error) {
	m.mu.Lock()
	if m.paused {
		m.mu.Unlock()
		return Episode{}, ErrPaused
	}
	if m.capturing {
		m.mu.Unlock()
		return Episode{}, ErrCaptureBusy
	}
	m.capturing = true
	trigger := time.Now().UTC()
	pre := append([]Sample(nil), m.ring...)
	m.mu.Unlock()

	// The sampler keeps adding to the ring in the background; wait for the
	// requested post-window (or an exit/cancel).
	timer := time.NewTimer(m.cfg.Post)
	canceled := false
	select {
	case <-timer.C:
	case <-ctx.Done():
		canceled = true
	}
	timer.Stop()

	m.mu.Lock()
	after := append([]Sample(nil), m.ring...)
	m.capturing = false
	m.mu.Unlock()

	cutoff := trigger.Add(-m.cfg.Pre)
	samples := make([]Sample, 0, len(pre)+len(after))
	seen := make(map[int64]bool, len(pre)+len(after))
	add := func(s Sample) {
		key := s.Time.UnixNano()
		if seen[key] {
			return
		}
		seen[key] = true
		samples = append(samples, s)
	}
	for _, s := range pre {
		if s.Time.Before(cutoff) || s.Time.After(trigger) {
			continue
		}
		add(s)
	}
	postCount := 0
	for _, s := range after {
		if !s.Time.After(trigger) {
			continue
		}
		add(s)
		postCount++
	}

	ep := Episode{
		SchemaVersion:   1,
		ID:              newEpisodeID(trigger),
		Trigger:         "manual",
		TriggeredAt:     trigger,
		PreSeconds:      int(m.cfg.Pre / time.Second),
		PostSeconds:     int(m.cfg.Post / time.Second),
		Complete:        !canceled && postCount > 0,
		IntervalSeconds: m.cfg.Interval.Seconds(),
		Samples:         samples,
	}
	switch {
	case canceled:
		ep.Note = "Запись прервана до конца окна после отметки."
	case postCount == 0:
		ep.Note = "После отметки не успело прийти ни одного измерения."
	case len(pre) == 0:
		ep.Note = "Перед отметкой не было измерений — запись началась слишком поздно."
		ep.Complete = false
	}
	return ep, nil
}

// Close releases collector resources. Call after Run has returned.
func (m *Monitor) Close() error {
	if m.c == nil {
		return nil
	}
	return m.c.Close()
}
