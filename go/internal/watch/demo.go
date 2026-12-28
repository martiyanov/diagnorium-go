package watch

import "time"

// DemoEpisode returns one deterministic, clearly fictional episode used for
// the "Example report" on the site and in the app. It is never saved to the
// real episode history by the app: the generator writes standalone demo HTML
// with an explicit demo banner, and JSON/HTML history only uses watch files
// saved by the Watch process.
//
// Values are chosen so the three windows have exact averages:
//
//	CPU            24%  -> 87% (max 94%)  -> 31%
//	Disk latency    3ms -> 31ms (max 48ms) -> 4ms
//	Memory         62%  -> 64% (max 65%)  -> 63%
//	Disk queue     0.2  -> 1.6 (max 2.2)  -> 0.3
func DemoEpisode() Episode {
	trigger := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	ep := Episode{
		SchemaVersion:      1,
		ID:                 "watch-20261228-120000-a1b2c3",
		Trigger:            "manual",
		TriggeredAt:        trigger,
		PreSeconds:         60,
		PostSeconds:        60,
		Complete:           true,
		IntervalSeconds:    5,
		PreCoveredSeconds:  55,
		PostCoveredSeconds: 55,
	}
	aroundTop := []struct {
		app, work, browser float64
	}{
		{72, 18, 12},
		{76, 20, 14.3},
		{78, 22, 13},
		{78, 21, 11},
		{78, 19, 10},
		{78, 18, 9},
	}
	aroundIdx := 0
	for off := -55; off <= 55; off += 5 {
		cpu, mem, commit, lat, queue, pages := 24.0, 62.0, 58.0, 3.0, 0.2, 12.0
		var top []ProcessSample
		switch {
		case off >= -15 && off <= 10:
			cpuVals := []float64{78, 84, 88, 91, 94, 87}
			cpu = cpuVals[aroundIdx]
			memVals := []float64{63, 63, 64, 64, 65, 65}
			mem = memVals[aroundIdx]
			commit = 60
			latVals := []float64{18, 24, 28, 32, 36, 48}
			lat = latVals[aroundIdx]
			queueVals := []float64{0.8, 1.2, 1.5, 1.8, 2.1, 2.2}
			queue = queueVals[aroundIdx]
			pageVals := []float64{40, 60, 80, 100, 120, 80}
			pages = pageVals[aroundIdx]
			t := aroundTop[aroundIdx]
			top = []ProcessSample{
				{Name: "example-app.exe", PID: 4100, CPUPercent: t.app},
				{Name: "work-app.exe", PID: 5220, CPUPercent: t.work},
				{Name: "browser.exe", PID: 6388, CPUPercent: t.browser},
			}
			aroundIdx++
		case off > 10:
			cpuVals := []float64{34, 32, 31, 30, 29, 30, 31, 32, 30}
			afterIdx := (off - 15) / 5
			if afterIdx < 0 {
				afterIdx = 0
			}
			if afterIdx >= len(cpuVals) {
				afterIdx = len(cpuVals) - 1
			}
			cpu = cpuVals[afterIdx]
			afterLat := []float64{5, 4, 4, 3, 3, 4, 4, 4, 5}
			lat = afterLat[afterIdx]
			mem, commit, queue, pages = 63, 59, 0.3, 18
			top = []ProcessSample{
				{Name: "example-app.exe", PID: 4100, CPUPercent: 43},
				{Name: "work-app.exe", PID: 5220, CPUPercent: 6.6},
				{Name: "browser.exe", PID: 6388, CPUPercent: 5.2},
			}
		default:
			top = []ProcessSample{
				{Name: "example-app.exe", PID: 4100, CPUPercent: 16},
				{Name: "work-app.exe", PID: 5220, CPUPercent: 6},
				{Name: "browser.exe", PID: 6388, CPUPercent: 3},
			}
		}
		total := 16384.0
		avail := total * (1 - mem/100)
		free := 42.0
		ep.Samples = append(ep.Samples, Sample{
			Time:               trigger.Add(time.Duration(off) * time.Second),
			CPUPercent:         fpVal(cpu),
			MemoryTotalMB:      fpVal(total),
			MemoryAvailableMB:  fpVal(avail),
			MemoryLoadPercent:  fpVal(mem),
			CommitTotalMB:      fpVal(16384),
			CommitLimitMB:      fpVal(32768),
			CommitPercent:      fpVal(commit),
			PagesInputPerSec:   fpVal(pages),
			DiskLatencyMs:      fpVal(lat),
			DiskQueue:          fpVal(queue),
			SystemDriveFreePct: fpVal(free),
			TopCPU:             top,
		})
	}
	return ep
}

func fpVal(v float64) *float64 { return &v }
