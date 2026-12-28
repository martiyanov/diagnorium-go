package concisehtml

import (
	"testing"

	"github.com/martiyanov/diagnorium-go/internal/reportmodel"
)

func TestOverviewUsesOnlyCollectedData(t *testing.T) {
	f := func(v float64) *float64 { return &v }
	media := "SSD"
	r := &reportmodel.Report{
		DurationSec: 18.4,
		CPU:         reportmodel.CPU{LoadPercent: f(0)}, // a valid zero must be kept
		Memory:      reportmodel.Memory{LoadPercent: f(72.5), AvailableMB: f(2048), TotalMB: f(8192)},
		OS:          reportmodel.OS{SystemDrive: "C:"},
		Volumes: []reportmodel.Volume{{
			DriveLetter: "C:", FreeGB: f(42), SizeGB: f(120), FreePercent: f(35), MediaType: &media,
		}},
		Startup: reportmodel.Startup{Count: 12},
		Events: reportmodel.Events{
			WindowDays: 14, Bugchecks: make([]map[string]any, 2), WHEA: make([]map[string]any, 1),
			AppHangs: make([]map[string]any, 3), UnexpectedShutdownCount: 4,
		},
	}
	got := OverviewFor(r)
	if got.DurationSec != 18.4 || got.CPUSnapshot == nil || *got.CPUSnapshot != 0 {
		t.Fatalf("CPU/duration: %+v", got)
	}
	if got.MemoryLoad == nil || *got.MemoryLoad != 72.5 || got.SystemDrive != "C:" || got.SystemDriveFreeGB == nil || *got.SystemDriveFreeGB != 42 {
		t.Fatalf("memory/disk: %+v", got)
	}
	if got.SystemDriveMediaType != "SSD" || got.StartupCount == nil || *got.StartupCount != 12 {
		t.Fatalf("media/startup: %+v", got)
	}
	if !got.EventsChecked || got.Crashes != 2 || got.WHEA != 1 || got.AppHangs != 3 || got.UnexpectedShutdowns != 4 {
		t.Fatalf("events: %+v", got)
	}

	// A failed module must not turn into a zero or a healthy-looking value.
	r.Diagnostics.ModuleResults = []reportmodel.ModuleResult{
		{ID: "cpu.summary", Status: "error"},
		{ID: "memory.usage", Status: "timeout"},
		{ID: "volumes.summary", Status: "error"},
		{ID: "startup.inventory", Status: "error"},
		{ID: "events.summary", Status: "error"},
	}
	got = OverviewFor(r)
	if got.CPUSnapshot != nil || got.MemoryLoad != nil || got.SystemDrive != "" || got.StartupCount != nil || got.EventsChecked {
		t.Fatalf("failed modules leaked data: %+v", got)
	}
}

func TestVerdictFor(t *testing.T) {
	headline, lead := VerdictFor(&reportmodel.Report{})
	if headline == "" || lead == "" {
		t.Fatalf("empty verdict: %q / %q", headline, lead)
	}
}
