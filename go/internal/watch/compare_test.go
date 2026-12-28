package watch

import (
	"math"
	"strings"
	"testing"
	"time"
)

func fp(v float64) *float64 { return &v }

func comparisonEpisode() Episode {
	trigger := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	ep := Episode{
		SchemaVersion: 1, ID: "watch-compare", Trigger: "manual", TriggeredAt: trigger,
		PreSeconds: 60, PostSeconds: 60, IntervalSeconds: 5, Complete: true,
	}
	// Samples every 5 s from -55 to +55. With a 5-second sample interval the
	// windows should all pass the 80% coverage threshold.
	for off := -55; off <= 55; off += 5 {
		cpu, mem, commit, lat, queue := 20.0, 50.0, 30.0, 2.0, 0.1
		switch {
		case off >= -15 && off <= 10:
			cpu, mem, commit, lat, queue = 90.0, 60.0, 35.0, 50.0, 3.0
		case off > 10:
			cpu, mem, commit, lat, queue = 30.0, 55.0, 32.0, 3.0, 0.2
		}
		s := Sample{
			Time:              trigger.Add(time.Duration(off) * time.Second),
			CPUPercent:        fp(cpu),
			MemoryLoadPercent: fp(mem),
			CommitPercent:     fp(commit),
			DiskLatencyMs:     fp(lat),
			DiskQueue:         fp(queue),
		}
		// Only every other sample has paging data; absent values must not be
		// treated as zero or counted.
		if off%10 == 0 {
			s.PagesInputPerSec = fp(100)
		}
		ep.Samples = append(ep.Samples, s)
	}
	return ep
}

func TestSummarizeEpisodeThreeWindows(t *testing.T) {
	ep := comparisonEpisode()
	cmp := SummarizeEpisode(ep)
	if !cmp.Comparable {
		t.Fatalf("expected comparable, got: %s", cmp.Reason)
	}
	if cmp.EarlierCoverage < 0.8 || cmp.AroundCoverage < 0.8 || cmp.LaterCoverage < 0.8 {
		t.Fatalf("coverage below threshold: %v/%v/%v", cmp.EarlierCoverage, cmp.AroundCoverage, cmp.LaterCoverage)
	}
	byKey := map[string]MetricComparison{}
	for _, m := range cmp.Metrics {
		byKey[m.Key] = m
	}
	cpu := byKey["cpu"]
	if cpu.Earlier.Count != 8 || cpu.Around.Count != 6 || cpu.Later.Count != 9 {
		t.Fatalf("unexpected counts earlier=%d around=%d later=%d", cpu.Earlier.Count, cpu.Around.Count, cpu.Later.Count)
	}
	if ok, got := 20.0, cpu.Earlier.Mean; math.Abs(got-ok) > 1e-9 {
		t.Fatalf("earlier mean=%v, want %v", got, ok)
	}
	if cpu.Around.Mean != 90 || cpu.Around.Max != 90 || cpu.Later.Mean != 30 {
		t.Fatalf("unexpected cpu stats: %+v", cpu)
	}
	if cpu.AroundChange == nil || math.Abs(*cpu.AroundChange-70) > 1e-9 {
		t.Fatalf("around change = %v, want +70", cpu.AroundChange)
	}
	// Missing paging values: every other sample has pages.
	pages := byKey["pages"]
	if pages.Earlier.Count != 4 || pages.Around.Count != 3 || pages.Later.Count != 4 {
		t.Fatalf("paging counts should ignore nil values: %+v", pages)
	}
	if pages.Earlier.Mean != 100 || pages.Around.Mean != 100 {
		t.Fatalf("paging mean should be 100 (not diluted by nil): %+v", pages)
	}
	// Nil metrics stay unavailable, not zero.
	if byKey["nonexistent"].Key != "" {
		t.Fatal("unexpected metric")
	}
}

func TestSummarizeEpisodeInsufficientCoverage(t *testing.T) {
	trigger := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	ep := Episode{
		SchemaVersion: 1, ID: "short", TriggeredAt: trigger, IntervalSeconds: 1, Complete: true,
	}
	for off := -3; off <= 3; off++ {
		ep.Samples = append(ep.Samples, Sample{
			Time: trigger.Add(time.Duration(off) * time.Second), CPUPercent: fp(95),
		})
	}
	cmp := SummarizeEpisode(ep)
	if cmp.Comparable {
		t.Fatal("short episode must not produce a comparison")
	}
	if !strings.Contains(cmp.Reason, "80%") {
		t.Fatalf("reason should explain the 80%% coverage rule: %q", cmp.Reason)
	}
	if len(cmp.Metrics) != 0 {
		t.Fatalf("no comparison metrics should be produced when coverage is insufficient: %+v", cmp.Metrics)
	}
}

func TestSummarizeEpisodeHalfOpenBoundaries(t *testing.T) {
	trigger := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	ep := Episode{TriggeredAt: trigger, IntervalSeconds: 5, Complete: true}
	// Dense enough coverage with boundary samples exactly at -15 and +15.
	for off := -55; off <= 55; off += 5 {
		v := 20.0
		if off == -15 {
			v = 91
		}
		if off == 15 {
			v = 92
		}
		ep.Samples = append(ep.Samples, Sample{
			Time: trigger.Add(time.Duration(off) * time.Second), CPUPercent: fp(v),
		})
	}
	cmp := SummarizeEpisode(ep)
	if !cmp.Comparable {
		t.Fatalf("dense episode should compare: %s", cmp.Reason)
	}
	cpu := cmp.Metrics[0]
	// Half-open windows: -15 belongs to "around", +15 belongs to "later".
	if cpu.Earlier.Count != 8 || cpu.Around.Count != 6 || cpu.Later.Count != 9 {
		t.Fatalf("unexpected boundary counts earlier=%d around=%d later=%d", cpu.Earlier.Count, cpu.Around.Count, cpu.Later.Count)
	}
	if cpu.Around.Max < 91 || cpu.Later.Max < 92 {
		t.Fatalf("boundary samples were assigned to the wrong window: %+v", cpu)
	}
}

func TestComparisonRejectedWhenAnyWindowIsMissing(t *testing.T) {
	ep := comparisonEpisode()
	// Remove all post-mark samples; the "later" window is then uncovered even
	// though "earlier" and "around" are fine.
	keep := ep.Samples[:0]
	for _, s := range ep.Samples {
		if !s.Time.After(ep.TriggeredAt.Add(20 * time.Second)) {
			keep = append(keep, s)
		}
	}
	ep.Samples = keep
	cmp := SummarizeEpisode(ep)
	if cmp.Comparable {
		t.Fatalf("comparison must be blocked when later window is missing: %+v", cmp)
	}
	if !strings.Contains(cmp.Reason, "позже") && !strings.Contains(cmp.Reason, "80%") {
		t.Fatalf("reason should mention coverage: %q", cmp.Reason)
	}
}

func TestRenderHTMLContainsComparison(t *testing.T) {
	ep := comparisonEpisode()
	html, err := RenderHTML(ep)
	if err != nil {
		t.Fatal(err)
	}
	h := string(html)
	for _, want := range []string{
		"Что изменилось около отметки", "До отметки", "Около отметки", "После",
		"выше на 70 п.п.", "n=8", "n=6", "Причины замедления не установлены",
		"не вывод о причине", "−60…−15 с",
		"Загрузка процессора", "Занятая физическая память", "Обмен страниц",
	} {
		if !strings.Contains(h, want) {
			t.Errorf("report missing %q", want)
		}
	}
	if strings.Contains(h, "NaN") || strings.Contains(h, "+Inf") {
		t.Fatal("report contains NaN/Inf")
	}
}

func TestRenderHTMLShortEpisodeComparisonNotBuilt(t *testing.T) {
	trigger := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	ep := Episode{SchemaVersion: 1, ID: "short", TriggeredAt: trigger, IntervalSeconds: 1, Complete: true}
	for off := -3; off <= 3; off++ {
		ep.Samples = append(ep.Samples, Sample{Time: trigger.Add(time.Duration(off) * time.Second), CPUPercent: fp(95)})
	}
	html, err := RenderHTML(ep)
	if err != nil {
		t.Fatal(err)
	}
	h := string(html)
	if !strings.Contains(h, "Сравнение не сформировано") {
		t.Fatal("short episode should say comparison was not built")
	}
	if strings.Contains(h, "выше на") {
		t.Fatal("short episode must not show a comparison verdict")
	}
}
