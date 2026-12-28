package watch

import (
	"math"
	"time"
)

// WindowStats describes one metric in one time window. Count is the number of
// valid (non-null, finite) measurements; Mean/Max are only meaningful when
// Count > 0.
type WindowStats struct {
	Count int
	Mean  float64
	Max   float64
}

// MetricComparison is a factual comparison for one metric across the three
// windows around the user's mark. AroundChange is Around.Mean - Earlier.Mean;
// it is nil when either window has no valid measurement.
type MetricComparison struct {
	Key    string
	Label  string
	Unit   string
	Digits int

	Earlier WindowStats
	Around  WindowStats
	Later   WindowStats

	AroundChange *float64
}

func (m MetricComparison) Valid() bool {
	return m.Earlier.Count > 0 && m.Around.Count > 0
}

// EpisodeComparison is a descriptive summary, not a diagnosis. It splits an
// episode into three non-overlapping windows relative to the user's mark:
//
//	earlier: [-60s, -15s)
//	around:  [-15s, +15s)
//	later:   [+15s, +60s)
//
// A sample at time t is a delta covering the interval (t-interval, t], which
// is how the Windows collector measures rates. Coverage is the union of those
// intervals clipped to each window; a window below 80% coverage blocks the
// comparison instead of producing a misleading number.
type EpisodeComparison struct {
	Comparable bool
	Reason     string

	EarlierCoverage float64
	AroundCoverage  float64
	LaterCoverage   float64

	Metrics []MetricComparison
}

type comparisonMetric struct {
	key    string
	label  string
	unit   string
	digits int
	get    func(Sample) *float64
}

func comparisonMetrics() []comparisonMetric {
	return []comparisonMetric{
		{"cpu", "CPU", "%", 0, func(s Sample) *float64 { return s.CPUPercent }},
		{"memory_load", tr("Занято RAM", "RAM in use"), "%", 0, func(s Sample) *float64 { return s.MemoryLoadPercent }},
		{"commit", "Commit", "%", 0, func(s Sample) *float64 { return s.CommitPercent }},
		{"disk_latency", tr("Диск: задержка", "Disk: latency"), tr("мс", "ms"), 1, func(s Sample) *float64 { return s.DiskLatencyMs }},
		{"disk_queue", tr("Диск: очередь", "Disk: queue"), "", 2, func(s Sample) *float64 { return s.DiskQueue }},
		{"pages", tr("Обмен страниц", "Page swapping"), tr("стр/с", "pages/s"), 0, func(s Sample) *float64 { return s.PagesInputPerSec }},
	}
}

type comparisonWindow struct {
	name    string
	fromRel time.Duration
	toRel   time.Duration
}

var comparisonWindows = []comparisonWindow{
	{tr("До отметки", "Before the mark"), -60 * time.Second, -15 * time.Second},
	{tr("Около отметки", "Around the mark"), -15 * time.Second, 15 * time.Second},
	{tr("После", "After the mark"), 15 * time.Second, 60 * time.Second},
}

// SummarizeEpisode is a pure function over the saved Episode: it does not
// touch the collector, Monitor or the JSON format. It computes descriptive
// averages/maxima in three windows around the mark and the change of the
// average around the mark relative to "earlier". It never says what caused a
// slowdown or what to upgrade.
func SummarizeEpisode(ep Episode) EpisodeComparison {
	out := EpisodeComparison{}
	interval := time.Duration(ep.IntervalSeconds * float64(time.Second))
	if interval <= 0 {
		interval = 5 * time.Second
	}
	trigger := ep.TriggeredAt

	// Coverage of each window from the samples that actually exist. A sample
	// at t covers (t-interval, t]; this matches rate counters and makes
	// "around the mark" include the sample taken just before the mark.
	covers := make([]float64, len(comparisonWindows))
	for i, w := range comparisonWindows {
		start := trigger.Add(w.fromRel)
		end := trigger.Add(w.toRel)
		covers[i] = windowCoverage(ep.Samples, start, end, interval)
	}
	out.EarlierCoverage, out.AroundCoverage, out.LaterCoverage = covers[0], covers[1], covers[2]

	if len(ep.Samples) == 0 {
		out.Reason = tr("В эпизоде нет измерений — сравнивать нечего.", "The episode has no measurements — nothing to compare.")
		return out
	}
	if covers[0] < 0.8 || covers[1] < 0.8 || covers[2] < 0.8 {
		out.Reason = tr("Недостаточное покрытие окон для сравнения (нужно ≥80% в каждом): ", "Insufficient window coverage for comparison (≥80% needed in each): ") +
			tr("до отметки ", "before the mark ") + fmtPercent(covers[0]) + tr(", около отметки ", ", around the mark ") + fmtPercent(covers[1]) +
			tr(", после ", ", after the mark ") + fmtPercent(covers[2]) + tr(". Сравнительный вывод не строится.", ". No comparison conclusion is drawn.")
		return out
	}

	type cell struct {
		sum, max float64
		count    int
	}
	collect := func(get func(Sample) *float64, w comparisonWindow) WindowStats {
		start := trigger.Add(w.fromRel)
		end := trigger.Add(w.toRel)
		c := cell{}
		c.max = math.Inf(-1)
		for _, s := range ep.Samples {
			if s.Time.Before(start) || !s.Time.Before(end) {
				continue
			}
			v, ok := ptrVal(get(s))
			if !ok {
				continue
			}
			c.sum += v
			if v > c.max {
				c.max = v
			}
			c.count++
		}
		if c.count == 0 {
			return WindowStats{}
		}
		return WindowStats{Count: c.count, Mean: c.sum / float64(c.count), Max: c.max}
	}

	for _, metric := range comparisonMetrics() {
		m := MetricComparison{
			Key: metric.key, Label: metric.label, Unit: metric.unit, Digits: metric.digits,
			Earlier: collect(metric.get, comparisonWindows[0]),
			Around:  collect(metric.get, comparisonWindows[1]),
			Later:   collect(metric.get, comparisonWindows[2]),
		}
		if m.Earlier.Count > 0 && m.Around.Count > 0 {
			delta := m.Around.Mean - m.Earlier.Mean
			m.AroundChange = &delta
		}
		out.Metrics = append(out.Metrics, m)
	}
	out.Comparable = true
	return out
}

// windowCoverage computes the union length of sample intervals (t-interval, t]
// clipped to [start, end). Samples outside the window are ignored.
func windowCoverage(samples []Sample, start, end time.Time, interval time.Duration) float64 {
	if !end.After(start) || interval <= 0 {
		return 0
	}
	type span struct{ from, to time.Time }
	spans := make([]span, 0, len(samples))
	for _, s := range samples {
		// Sample at t represents the preceding interval. Ignore samples whose
		// interval does not overlap the window.
		from, to := s.Time.Add(-interval), s.Time
		if !to.After(start) || !from.Before(end) {
			continue
		}
		if from.Before(start) {
			from = start
		}
		if to.After(end) {
			to = end
		}
		spans = append(spans, span{from, to})
	}
	if len(spans) == 0 {
		return 0
	}
	// Samples are normally ordered; sort defensively for callers that construct
	// Episodes manually.
	for i := 1; i < len(spans); i++ {
		for j := i; j > 0 && spans[j].from.Before(spans[j-1].from); j-- {
			spans[j], spans[j-1] = spans[j-1], spans[j]
		}
	}
	var total float64
	cursor := spans[0].from
	for _, sp := range spans {
		if sp.to.Before(cursor) || sp.to.Equal(cursor) {
			continue
		}
		if sp.from.Before(cursor) {
			sp.from = cursor
		}
		total += sp.to.Sub(sp.from).Seconds()
		cursor = sp.to
	}
	return total / end.Sub(start).Seconds()
}

func fmtPercent(v float64) string {
	return fmtNum(v*100, 0) + "%"
}
