package thermal

import (
	"regexp"
	"strings"
	"testing"
)

var thermalCyrillicRe = regexp.MustCompile(`[А-Яа-яЁё]`)

func assertThermalNoCyrillic(t *testing.T, label, text string) {
	t.Helper()
	if m := thermalCyrillicRe.FindString(text); m != "" {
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

func TestThermalReportEnglish(t *testing.T) {
	t.Setenv("DIAGNORIUM_LANG", "en")
	p := driedPasteCPUProfile()
	p.Title = "CPU: dried paste or poor mounting"
	h := string(RenderHTML(p, Analyze(p)))
	for _, want := range []string{
		`<html lang="en">`, "<title>Thermal test — Diagnorium</title>",
		"Diagnorium · thermal profile", "MOCK data · not a measurement",
		"Signs of overheating", "What this means", "not a diagnosis",
		"Temperature, °C", "Load, %", "idle, °C", "peak under load, °C",
		"steady at the end of load, °C", "rise from idle, °C", "throttling",
		"profile points", "limit 100.0 °C", "thermal profile · local report",
		">idle<", ">load<", ">cooldown<",
	} {
		if !strings.Contains(h, want) {
			t.Errorf("EN thermal report missing %q", want)
		}
	}
	assertThermalNoCyrillic(t, "EN thermal report", h)
}

func TestThermalAnalyzeEnglishInsufficient(t *testing.T) {
	t.Setenv("DIAGNORIUM_LANG", "en")
	p := missingSensorProfile()
	a := Analyze(p)
	if a.Headline != "Not enough temperature data" {
		t.Errorf("EN insufficient headline = %q", a.Headline)
	}
	if a.Reason != "At least 5 idle measurements and 10 under load are needed." {
		t.Errorf("EN insufficient reason = %q", a.Reason)
	}
	for _, c := range a.Caveats {
		assertThermalNoCyrillic(t, "EN caveat", c)
	}
	h := string(RenderHTML(p, a))
	for _, want := range []string{"Not enough temperature data", "At least 5 idle measurements and 10 under load are needed."} {
		if !strings.Contains(h, want) {
			t.Errorf("EN insufficient thermal report missing %q", want)
		}
	}
	assertThermalNoCyrillic(t, "EN insufficient thermal report", h)
}

func TestThermalAnalyzeEnglishHealthy(t *testing.T) {
	t.Setenv("DIAGNORIUM_LANG", "en")
	p := goodCPUProfile()
	a := Analyze(p)
	if a.Headline != "No signs of overheating" {
		t.Errorf("EN healthy headline = %q", a.Headline)
	}
	for _, c := range a.Caveats {
		assertThermalNoCyrillic(t, "EN healthy caveat", c)
	}
}
