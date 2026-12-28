// Package sysload provides a lightweight CPU load sampler for the duration of
// a Quick Scan. It is intentionally additive: the diagnostic report schema 0.2
// is not changed; the series is a presentation model for the GUI.
package sysload

import "math"

// SampleIntervalMS is the default sampling interval.
const SampleIntervalMS = 1000

// Minimum data needed to draw a CPU sparkline. A single snapshot or a short
// partial series must never be presented as a trend.
const (
	MinPlotSamples  = 10
	MinPlotCoverage = 0.80
)

// Sample is one valid CPU load interval measurement. A real zero is kept as a
// value; missing/unavailable intervals are simply not appended.
type Sample struct {
	TMS     int     `json:"t_ms"`
	Percent float64 `json:"percent"`
}

// Summary is the series and its descriptive statistics for the check window.
type Summary struct {
	Samples    []Sample `json:"samples,omitempty"`
	IntervalMS int      `json:"interval_ms"`
	WindowSec  float64  `json:"window_sec,omitempty"`
	Coverage   float64  `json:"coverage,omitempty"`
	Avg        *float64 `json:"avg,omitempty"`
	Max        *float64 `json:"max,omitempty"`
	Plot       bool     `json:"plot,omitempty"`
}

func f64(v float64) *float64 { return &v }

// Summarize copies samples, computes average/max and decides whether the
// series is complete enough for a sparkline. A valid zero is included; an
// absent interval is not invented.
func Summarize(samples []Sample, intervalMS int, windowSec float64) Summary {
	if intervalMS <= 0 {
		intervalMS = SampleIntervalMS
	}
	out := Summary{IntervalMS: intervalMS, WindowSec: windowSec}
	if len(samples) == 0 {
		return out
	}
	out.Samples = append([]Sample(nil), samples...)
	var sum, max float64
	for i, s := range out.Samples {
		if s.Percent < 0 {
			out.Samples[i].Percent = 0
		}
		if s.Percent > 100 {
			out.Samples[i].Percent = 100
		}
		sum += out.Samples[i].Percent
		if i == 0 || out.Samples[i].Percent > max {
			max = out.Samples[i].Percent
		}
	}
	out.Avg = f64(math.Round(sum/float64(len(out.Samples))*10) / 10)
	out.Max = f64(math.Round(max*10) / 10)
	if windowSec > 0 {
		expected := windowSec / (float64(intervalMS) / 1000)
		if expected > 0 {
			cov := float64(len(out.Samples)) / expected
			if cov > 1 {
				cov = 1
			}
			out.Coverage = math.Round(cov*100) / 100
		}
	}
	out.Plot = len(out.Samples) >= MinPlotSamples && out.Coverage >= MinPlotCoverage
	return out
}
