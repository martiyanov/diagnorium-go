package concisehtml

import (
	"regexp"
	"strings"
	"testing"

	"github.com/martiyanov/diagnorium-go/internal/reportmodel"
)

var cyrillicRe = regexp.MustCompile(`[А-Яа-яЁё]`)

// englishReport exercises every finding branch with Latin-only raw data so a
// Cyrillic character left in the visible HTML means an untranslated UI string.
func englishReport() *reportmodel.Report {
	total, avail, load := 4096.0, 200.0, 95.0
	freeGB, freePct, sizeGB := 7.0, 5.0, 120.0
	smart := false
	hdd := "HDD"
	cpuLoad := 99.0
	cpuNorm, cpuRaw := 62.5, 250.0
	readErr := 3.0
	gpuDate := "2018-01-01"
	biosDate := "2015-05-05"
	shutdowns := 2
	badName := "BrokenDisk"
	return &reportmodel.Report{
		CollectedAtUTC: "2026-12-23T12:18:44Z",
		DurationSec:    8.5,
		Elevated:       false,
		Agent:          reportmodel.Agent{Version: "1.7.3"},
		OS:             reportmodel.OS{Caption: "Microsoft Windows 11 Home", Build: "26100", SystemDrive: "C:"},
		CPU:            reportmodel.CPU{Name: "Intel(R) Core(TM) i7-4770 CPU @ 3.40GHz", Cores: 4, LogicalProcessors: 4, LoadPercent: &cpuLoad},
		Memory: reportmodel.Memory{
			TotalMB: &total, AvailableMB: &avail, LoadPercent: &load,
			Pagefiles: []reportmodel.Pagefile{{Name: "C:\\pagefile.sys"}},
		},
		Volumes: []reportmodel.Volume{{DriveLetter: "C:", SizeGB: &sizeGB, FreeGB: &freeGB, FreePercent: &freePct, MediaType: &hdd}},
		Disks: []reportmodel.Disk{
			{FriendlyName: "SSD", HealthStatus: "Healthy", OperationalStatus: "OK", SmartCountersAvailable: smart},
			{FriendlyName: badName, HealthStatus: "Warning", OperationalStatus: "Degraded", ReadErrorsUncorrected: &readErr},
		},
		GPUs:    []reportmodel.GPU{{Name: "Old GPU", DriverVersion: "1.0", DriverDate: &gpuDate}},
		BIOS:    reportmodel.BIOS{Version: "1.0", ReleaseDate: &biosDate},
		Startup: reportmodel.Startup{Count: 16},
		Events: reportmodel.Events{
			WindowDays:              14,
			Bugchecks:               []map[string]any{{}},
			WHEA:                    []map[string]any{{}, {}},
			AppHangs:                []map[string]any{{}, {}},
			UpdateFailures:          []map[string]any{{}},
			UnexpectedShutdownCount: shutdowns,
		},
		Processes: reportmodel.Processes{TopCPU: []reportmodel.ProcessCPU{
			{Name: "chrome.exe", PID: 10, CPUPercentRaw: &cpuRaw, CPUPercentNormalized: &cpuNorm},
		}},
		Diagnostics: reportmodel.Diagnostics{ModuleResults: []reportmodel.ModuleResult{
			{ID: "thermal.acpi", Status: "error", Error: strp("go_collector_error")},
			{ID: "cleanup.sizes", Status: "skipped"},
			{ID: "events.summary", Status: "timeout"},
			{ID: "memory.usage", Status: "ok"},
			{ID: "startup.inventory", Status: "ok"},
			{ID: "volumes.summary", Status: "ok"},
			{ID: "storage.health", Status: "ok"},
			{ID: "gpu.summary", Status: "ok"},
			{ID: "bios.summary", Status: "ok"},
		}},
	}
}

func visibleHTML(t *testing.T, out []byte) string {
	t.Helper()
	dataRe := regexp.MustCompile(`(?s)<script type="application/json" id="diagnorium-data">.*?</script>`)
	h := string(out)
	if !dataRe.MatchString(h) {
		t.Fatal("embedded report data is missing")
	}
	return dataRe.ReplaceAllString(h, "")
}

func TestConciseReportEnglish(t *testing.T) {
	t.Setenv("DIAGNORIUM_LANG", "en")
	out, err := Generate(englishReport())
	if err != nil {
		t.Fatal(err)
	}
	visible := visibleHTML(t, out)
	for _, want := range []string{
		`<html lang="en">`, "<title>Diagnorium — check report</title>",
		"Found 7 issues", "What needs attention", "What to do", "Summary",
		"Bottlenecks: what the current data can tell", "What was not checked",
		"What to do next", "Temperature and SMART",
		"Detailed measurements for a specialist", "Startup: how to disable extra programs",
		"Why the processor is loaded",
		"Low free space on system drive C:", "The page file is on a slow drive",
		"Windows crashed", "Programs stop responding from time to time", "Windows Update history contains errors",
		"The graphics driver has not been updated for a long time", "BIOS has not been updated for a long time",
		"Many startup programs", "The processor was loaded at 99%", "Possible constraint: memory",
		"System drive is an HDD", "Page file on an HDD", "Startup: many visible entries",
	} {
		if !strings.Contains(visible, want) {
			t.Errorf("EN report missing %q", want)
		}
	}
	for _, gone := range []string{"Terms in plain words", `class="terms"`, "Not sure what a term means"} {
		if strings.Contains(visible, gone) {
			t.Errorf("EN report must not contain removed glossary markup %q", gone)
		}
	}
	if m := cyrillicRe.FindString(visible); m != "" {
		idx := strings.Index(visible, m)
		start := idx - 80
		if start < 0 {
			start = 0
		}
		end := idx + 80
		if end > len(visible) {
			end = len(visible)
		}
		t.Errorf("EN report still contains Cyrillic text %q near %q", m, visible[start:end])
	}
}

func TestConciseReportEnglishCalm(t *testing.T) {
	t.Setenv("DIAGNORIUM_LANG", "en")
	r := englishReport()
	r.Volumes[0].FreeGB, r.Volumes[0].FreePercent, r.Volumes[0].MediaType = nil, nil, nil
	r.Disks = []reportmodel.Disk{{FriendlyName: "SSD", HealthStatus: "Healthy", OperationalStatus: "OK", SmartCountersAvailable: true}}
	r.GPUs, r.BIOS.ReleaseDate = nil, nil
	r.Startup.Count = 3
	r.CPU.LoadPercent = nil
	r.Memory.LoadPercent = nil
	r.Memory.Pagefiles = nil
	r.Memory.AvailableMB = func() *float64 { v := 2000.0; return &v }()
	r.Events = reportmodel.Events{}
	r.Processes = reportmodel.Processes{}
	r.Elevated = true
	r.Diagnostics.ModuleResults = nil
	out, err := Generate(r)
	if err != nil {
		t.Fatal(err)
	}
	visible := visibleHTML(t, out)
	for _, want := range []string{"No problems found", "No other problems found in the available data", "The checks that could be completed found no issues", "Detailed measurements for a specialist"} {
		if !strings.Contains(visible, want) {
			t.Errorf("EN calm report missing %q", want)
		}
	}
	if m := cyrillicRe.FindString(visible); m != "" {
		t.Errorf("EN calm report still contains Cyrillic text %q", m)
	}
}

func TestConciseReportEnglishSummaryAndModuleNames(t *testing.T) {
	t.Setenv("DIAGNORIUM_LANG", "en")
	items := SummaryFor(englishReport())
	if len(items) == 0 {
		t.Fatal("expected summary items")
	}
	for _, it := range items {
		joined := it.Label + it.Title + it.Text + it.Action
		if m := cyrillicRe.FindString(joined); m != "" {
			t.Errorf("EN summary item contains Cyrillic %q: %+v", m, it)
		}
	}
	if got := ModuleName("thermal.acpi"); got != "Temperature sensor" {
		t.Errorf("EN ModuleName(thermal.acpi) = %q", got)
	}
	if got := ModuleName("memory.usage"); got != "Memory" {
		t.Errorf("EN ModuleName(memory.usage) = %q", got)
	}
	if got := ModuleName("unknown.module"); got != "unknown.module" {
		t.Errorf("unknown module ID must stay raw, got %q", got)
	}

	t.Setenv("DIAGNORIUM_LANG", "ru")
	if got := ModuleName("thermal.acpi"); got != "Датчик температуры" {
		t.Errorf("RU ModuleName(thermal.acpi) = %q", got)
	}
	items = SummaryFor(englishReport())
	for _, it := range items {
		if strings.Contains(it.Title, "Low free space") {
			t.Fatal("RU summary must stay Russian")
		}
	}
}

func TestConciseReportEnglishEventVariants(t *testing.T) {
	t.Setenv("DIAGNORIUM_LANG", "en")
	r := englishReport()
	r.Events.Bugchecks = nil
	r.Events.WHEA = []map[string]any{{}, {}}
	r.Events.UnexpectedShutdownCount = 2
	r.Events.AppHangs = nil
	r.Events.UpdateFailures = nil
	r.Diagnostics.ModuleResults = nil
	out, err := Generate(r)
	if err != nil {
		t.Fatal(err)
	}
	visible := visibleHTML(t, out)
	for _, want := range []string{
		"The event log contains hardware error reports",
		"Hardware error reports: 2.",
		"Windows shut down unexpectedly",
		"Unexpected shutdowns in 14 days: 2.",
		"Found 6 issues",
	} {
		if !strings.Contains(visible, want) {
			t.Errorf("EN event report missing %q", want)
		}
	}
	if m := cyrillicRe.FindString(visible); m != "" {
		t.Errorf("EN event report still contains Cyrillic text %q", m)
	}
}
