//go:build windows

package watch

import (
	"math"
	"strconv"
	"testing"
	"time"
)

func TestCollectorWindowsMetrics(t *testing.T) {
	if !Supported() {
		t.Skip("not on Windows")
	}
	c := NewCollector()
	defer c.Close()
	if _, err := c.Collect(); err != nil {
		t.Fatalf("first collect: %v", err)
	}
	time.Sleep(1200 * time.Millisecond)
	s, err := c.Collect()
	if err != nil {
		t.Fatalf("second collect: %v", err)
	}
	if s.Time.IsZero() {
		t.Fatal("zero timestamp")
	}
	if s.CPUPercent == nil {
		t.Fatalf("CPU not measured; problems=%v", s.Problems)
	}
	if *s.CPUPercent < 0 || *s.CPUPercent > 100 || math.IsNaN(*s.CPUPercent) {
		t.Fatalf("CPU out of range: %v", *s.CPUPercent)
	}
	if s.MemoryTotalMB == nil || *s.MemoryTotalMB <= 0 {
		t.Fatalf("memory total not measured: %+v problems=%v", s.MemoryTotalMB, s.Problems)
	}
	if s.MemoryAvailableMB == nil || *s.MemoryAvailableMB < 0 || *s.MemoryAvailableMB > *s.MemoryTotalMB {
		t.Fatalf("memory available out of range: %+v", s.MemoryAvailableMB)
	}
	if s.MemoryLoadPercent == nil || *s.MemoryLoadPercent < 0 || *s.MemoryLoadPercent > 100 {
		t.Fatalf("memory load out of range: %+v", s.MemoryLoadPercent)
	}
	if s.CommitPercent != nil && (*s.CommitPercent < 0 || *s.CommitPercent > 100) {
		t.Fatalf("commit percent out of range: %v", *s.CommitPercent)
	}
	if s.SystemDriveFreePct != nil && (*s.SystemDriveFreePct < 0 || *s.SystemDriveFreePct > 100) {
		t.Fatalf("drive free percent out of range: %v", *s.SystemDriveFreePct)
	}
	for _, p := range []*float64{s.DiskLatencyMs, s.DiskQueue, s.PagesInputPerSec} {
		if p != nil && (math.IsNaN(*p) || math.IsInf(*p, 0)) {
			t.Fatalf("non-finite PDH value: %v", *p)
		}
	}
	if len(s.TopCPU) == 0 {
		t.Logf("top processes unavailable (may be access denied); problems=%v", s.Problems)
	}
	t.Logf("cpu=%v memAvail=%v/%v load=%v commit=%v diskMs=%v queue=%v pages=%v top=%d problems=%v",
		*s.CPUPercent, *s.MemoryAvailableMB, *s.MemoryTotalMB, *s.MemoryLoadPercent,
		ptrLog(s.CommitPercent), ptrLog(s.DiskLatencyMs), ptrLog(s.DiskQueue), ptrLog(s.PagesInputPerSec), len(s.TopCPU), s.Problems)
}

func ptrLog(p *float64) string {
	if p == nil {
		return "unavailable"
	}
	return fmtFloat(*p)
}

func fmtFloat(v float64) string {
	return strconv.FormatFloat(v, 'f', 2, 64)
}
