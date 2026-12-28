//go:build windows

package sysload

import (
	"fmt"
	"math"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	modKernel32        = windows.NewLazySystemDLL("kernel32.dll")
	procGetSystemTimes = modKernel32.NewProc("GetSystemTimes")
)

type systemTimes struct {
	idle, kernel, user uint64
}

func rawFT(ft windows.Filetime) uint64 {
	return uint64(ft.HighDateTime)<<32 | uint64(ft.LowDateTime)
}

func readSystemTimes() (systemTimes, error) {
	var idle, kernel, user windows.Filetime
	r, _, e := procGetSystemTimes.Call(
		uintptr(unsafe.Pointer(&idle)),
		uintptr(unsafe.Pointer(&kernel)),
		uintptr(unsafe.Pointer(&user)),
	)
	if r == 0 {
		if e != nil && e != windows.Errno(0) {
			return systemTimes{}, e
		}
		return systemTimes{}, fmt.Errorf("GetSystemTimes returned 0")
	}
	return systemTimes{idle: rawFT(idle), kernel: rawFT(kernel), user: rawFT(user)}, nil
}

// Sampler collects CPU load for a bounded period. It uses GetSystemTimes
// deltas (the same source as Watch) and never calls WMI. A sampled 0% is a
// valid value, not "no data".
type Sampler struct {
	interval time.Duration
	start    time.Time
	stopCh   chan struct{}
	doneCh   chan struct{}
	once     sync.Once
	mu       sync.Mutex
	samples  []Sample
}

// StartSampler reads a baseline immediately and then samples at interval.
// If the baseline cannot be read, Stop returns an empty series.
func StartSampler(interval time.Duration) *Sampler {
	if interval < 100*time.Millisecond {
		interval = time.Second
	}
	s := &Sampler{
		interval: interval,
		start:    time.Now(),
		stopCh:   make(chan struct{}),
		doneCh:   make(chan struct{}),
	}
	baseline, err := readSystemTimes()
	if err != nil {
		close(s.doneCh)
		return s
	}
	go s.loop(baseline)
	return s
}

func (s *Sampler) loop(prev systemTimes) {
	defer close(s.doneCh)
	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()
	for {
		select {
		case <-s.stopCh:
			return
		case <-ticker.C:
			cur, err := readSystemTimes()
			if err != nil {
				continue
			}
			if cur.idle < prev.idle || cur.kernel < prev.kernel || cur.user < prev.user {
				prev = cur
				continue
			}
			di := cur.idle - prev.idle
			total := (cur.kernel - prev.kernel) + (cur.user - prev.user)
			prev = cur
			if total == 0 || di > total {
				continue
			}
			v := 100 * float64(total-di) / float64(total)
			if v < 0 {
				v = 0
			}
			if v > 100 {
				v = 100
			}
			sample := Sample{
				TMS:     int(time.Since(s.start).Milliseconds()),
				Percent: math.Round(v*10) / 10,
			}
			s.mu.Lock()
			s.samples = append(s.samples, sample)
			s.mu.Unlock()
		}
	}
}

// Stop ends sampling, waits for the loop and returns a copy of the samples and
// the actual measurement window.
func (s *Sampler) Stop() ([]Sample, time.Duration) {
	s.once.Do(func() { close(s.stopCh) })
	<-s.doneCh
	s.mu.Lock()
	defer s.mu.Unlock()
	out := append([]Sample(nil), s.samples...)
	return out, time.Since(s.start)
}
