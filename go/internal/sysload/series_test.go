package sysload

import "testing"

func TestSummarizePlotRules(t *testing.T) {
	mk := func(n int, v float64) []Sample {
		out := make([]Sample, n)
		for i := range out {
			out[i] = Sample{TMS: (i + 1) * 1000, Percent: v}
		}
		return out
	}
	if got := Summarize(nil, 1000, 20); got.Plot || got.Avg != nil || len(got.Samples) != 0 {
		t.Fatalf("empty series: %+v", got)
	}
	// Ten valid intervals over ten seconds is enough for a chart.
	if got := Summarize(mk(10, 0), 1000, 10); !got.Plot || got.Avg == nil || *got.Avg != 0 || got.Max == nil || *got.Max != 0 {
		t.Fatalf("zero series should be valid and plottable: %+v", got)
	}
	if got := Summarize(mk(9, 10), 1000, 9); got.Plot {
		t.Fatalf("nine intervals must not be plotted: %+v", got)
	}
	if got := Summarize(mk(10, 10), 1000, 20); got.Plot || got.Coverage >= MinPlotCoverage {
		t.Fatalf("half coverage must not be plotted: %+v", got)
	}
	got := Summarize([]Sample{{TMS: 1000, Percent: 20}, {TMS: 2000, Percent: 80}}, 1000, 2)
	if got.Avg == nil || *got.Avg != 50 || got.Max == nil || *got.Max != 80 {
		t.Fatalf("avg/max: %+v", got)
	}
}
