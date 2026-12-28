package watch

import (
	"regexp"
	"strings"
	"testing"
	"time"
)

var watchCyrillicRe = regexp.MustCompile(`[А-Яа-яЁё]`)

func assertWatchNoCyrillic(t *testing.T, label, text string) {
	t.Helper()
	if m := watchCyrillicRe.FindString(text); m != "" {
		idx := strings.Index(text, m)
		start := idx - 70
		if start < 0 {
			start = 0
		}
		end := idx + 70
		if end > len(text) {
			end = len(text)
		}
		t.Errorf("%s contains Cyrillic %q near %q", label, m, text[start:end])
	}
}

func TestWatchReportEnglish(t *testing.T) {
	t.Setenv("DIAGNORIUM_LANG", "en")
	ep := comparisonEpisode()
	ep.Note = tr("Запись прервана до конца окна после отметки.", "The recording was interrupted before the end of the window after the mark.")
	for i := range ep.Samples {
		ep.Samples[i].TopCPU = []ProcessSample{{Name: "chrome.exe", CPUPercent: 40}}
	}
	out, err := RenderHTML(ep)
	if err != nil {
		t.Fatal(err)
	}
	h := string(out)
	for _, want := range []string{
		`<html lang="en">`, "<title>Diagnorium Capture a slowdown — episode watch-compare</title>",
		"What was happening when it started to slow down", "Before the mark · Around the mark · After",
		"Processor", "Memory", "Commit", "Disk latency", "Disk queue",
		"How the values changed", "CPU load", "Physical memory in use", "Page swapping",
		"What changed around the mark", "Before the mark", "Around the mark", "After",
		"higher by 70 p.p.", "n=8", "The causes of the slowdown are not established",
		"Processes with the highest average CPU load", "chrome.exe", "Measurements",
		"Disk, ms", "Top process", "Limitations", "This is a record of measurements, not a diagnosis",
		"Recording complete", "local file, no network", "The recording was interrupted",
		"Capture a slowdown · episode recording", "Capture a slowdown · local file",
	} {
		if !strings.Contains(h, want) {
			t.Errorf("EN watch report missing %q", want)
		}
	}
	assertWatchNoCyrillic(t, "EN watch report", h)
}

func TestWatchReportEnglishShortEpisode(t *testing.T) {
	t.Setenv("DIAGNORIUM_LANG", "en")
	trigger := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	ep := Episode{SchemaVersion: 1, ID: "short", TriggeredAt: trigger, IntervalSeconds: 1, Complete: true}
	for off := -3; off <= 3; off++ {
		ep.Samples = append(ep.Samples, Sample{Time: trigger.Add(time.Duration(off) * time.Second), CPUPercent: fp(95)})
	}
	out, err := RenderHTML(ep)
	if err != nil {
		t.Fatal(err)
	}
	h := string(out)
	for _, want := range []string{"Comparison not built.", "Insufficient window coverage for comparison", "before the mark", "around the mark", "after the mark", "Not enough data to compare"} {
		if !strings.Contains(h, want) {
			t.Errorf("EN short watch report missing %q", want)
		}
	}
	assertWatchNoCyrillic(t, "EN short watch report", h)
}

func TestWatchComparisonEnglishLabels(t *testing.T) {
	t.Setenv("DIAGNORIUM_LANG", "en")
	cmp := SummarizeEpisode(comparisonEpisode())
	if !cmp.Comparable {
		t.Fatalf("comparison should be comparable: %s", cmp.Reason)
	}
	byKey := map[string]MetricComparison{}
	for _, m := range cmp.Metrics {
		byKey[m.Key] = m
	}
	if got := byKey["memory_load"].Label; got != "RAM in use" {
		t.Errorf("EN memory label = %q", got)
	}
	if got := byKey["disk_latency"].Label + ", " + byKey["disk_latency"].Unit; got != "Disk: latency, ms" {
		t.Errorf("EN disk label/unit = %q", got)
	}
	if got := byKey["pages"].Label + ", " + byKey["pages"].Unit; got != "Page swapping, pages/s" {
		t.Errorf("EN pages label/unit = %q", got)
	}
	empty := SummarizeEpisode(Episode{})
	if empty.Reason != "The episode has no measurements — nothing to compare." {
		t.Errorf("EN empty reason = %q", empty.Reason)
	}
	assertWatchNoCyrillic(t, "EN comparison reason", empty.Reason)
}
