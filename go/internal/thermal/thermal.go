// Package thermal classifies a short thermal profile (idle -> load -> cooldown)
// without claiming to diagnose thermal paste. It is deliberately independent
// of sensor drivers: a profile can come from an imported HWiNFO log or from a
// mock scenario in tests.
package thermal

import (
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/martiyanov/diagnorium-go/internal/applang"
)

type Verdict string

const (
	Insufficient Verdict = "insufficient"
	OK           Verdict = "ok"
	Watch        Verdict = "watch"
	Overheat     Verdict = "overheat"
)

// Sample is one point of a thermal profile. Temperatures are Celsius, load is
// percent (0..100), frequencies are MHz, power is watts. Nil means "sensor did
// not report this field".
type Sample struct {
	Second    int      `json:"second"`
	Phase     string   `json:"phase"` // idle | load | cooldown
	LoadPct   float64  `json:"load_pct"`
	TempC     float64  `json:"temp_c"`
	HotspotC  *float64 `json:"hotspot_c,omitempty"`
	FreqMHz   *float64 `json:"freq_mhz,omitempty"`
	PowerW    *float64 `json:"power_w,omitempty"`
	Throttled bool     `json:"throttled,omitempty"`
}

type Profile struct {
	ID       string   `json:"id"`
	Title    string   `json:"title"`
	Kind     string   `json:"kind"` // cpu | gpu
	LimitC   float64  `json:"limit_c"`
	AmbientC *float64 `json:"ambient_c,omitempty"`
	Mock     bool     `json:"mock,omitempty"`
	Samples  []Sample `json:"samples"`
}

type Analysis struct {
	Verdict          Verdict  `json:"verdict"`
	Headline         string   `json:"headline"`
	Reason           string   `json:"reason"`
	IdleC            float64  `json:"idle_c"`
	PeakC            float64  `json:"peak_c"`
	SteadyC          float64  `json:"steady_c"`
	DeltaC           float64  `json:"delta_c"`
	ThrottleDetected bool     `json:"throttle_detected"`
	SensorSuspect    bool     `json:"sensor_suspect"`
	LoadSeconds      int      `json:"load_seconds"`
	Caveats          []string `json:"caveats"`
}

func caveatText() string {
	return tr("По одному тепловому профилю нельзя отличить термопасту от пыли, вентилятора или прижима — это не диагноз, а повод проверить охлаждение.", "A single thermal profile cannot distinguish thermal paste from dust, a fan or mounting pressure — this is not a diagnosis, but a reason to check cooling.")
}

// Median returns the median of a non-empty slice.
func median(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	cp := append([]float64(nil), values...)
	sort.Float64s(cp)
	return cp[len(cp)/2]
}

// percentile returns a linearly nearest-rank percentile (0..100).
func percentile(values []float64, p float64) float64 {
	if len(values) == 0 {
		return 0
	}
	cp := append([]float64(nil), values...)
	sort.Float64s(cp)
	idx := int(math.Ceil(p/100*float64(len(cp)))) - 1
	if idx < 0 {
		idx = 0
	}
	if idx >= len(cp) {
		idx = len(cp) - 1
	}
	return cp[idx]
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }

// Analyze classifies the profile. It needs at least five valid idle samples and
// ten valid load samples. PeakC is the 95th percentile of load temperatures
// (single-sample spikes should not decide the verdict); steady is the median of
// the last up to 60 load samples.
func Analyze(p Profile) Analysis {
	a := Analysis{Verdict: Insufficient, Headline: tr("Данных о температуре недостаточно", "Not enough temperature data"), Caveats: []string{caveatText()}}
	var idle, load []float64
	var loadSamples []Sample
	var prevTemp float64
	var prevPhase string
	havePrev := false
	for _, s := range p.Samples {
		if s.TempC <= 0 || s.TempC > 150 {
			continue
		}
		if havePrev && strings.EqualFold(prevPhase, s.Phase) && math.Abs(s.TempC-prevTemp) > 25 {
			a.SensorSuspect = true
		}
		prevTemp, prevPhase, havePrev = s.TempC, s.Phase, true
		switch strings.ToLower(s.Phase) {
		case "idle":
			idle = append(idle, s.TempC)
		case "load":
			load = append(load, s.TempC)
			loadSamples = append(loadSamples, s)
		}
	}
	if len(idle) < 5 || len(load) < 10 {
		a.Reason = tr("Нужно не меньше 5 измерений в простое и 10 под нагрузкой.", "At least 5 idle measurements and 10 under load are needed.")
		return a
	}

	if a.SensorSuspect {
		a.Reason = tr("Температура скачет больше чем на 25 °C за секунду — похоже на шум или сбой датчика; нужен другой источник.", "The temperature jumps by more than 25 °C per second — this looks like sensor noise or a fault; another source is needed.")
		return a
	}

	a.IdleC = round1(median(idle[len(idle)-minInt(10, len(idle)):]))
	a.PeakC = round1(percentile(load, 95))
	a.SteadyC = round1(median(load[len(load)-minInt(60, len(load)):]))
	a.DeltaC = round1(a.PeakC - a.IdleC)
	a.LoadSeconds = len(loadSamples)

	// Throttling: explicit flag, or a meaningful frequency drop under load.
	// A power drop alone is not used: power limits are normal on many CPUs.
	firstFreq, lastFreq := frequencyMedians(loadSamples)
	if firstFreq > 0 && lastFreq > 0 && lastFreq < firstFreq*0.9 {
		a.ThrottleDetected = true
	}
	for _, s := range loadSamples {
		if s.Throttled {
			a.ThrottleDetected = true
		}
	}

	thresholdDelta := 40.0
	if strings.EqualFold(p.Kind, "gpu") {
		thresholdDelta = 35.0
	}
	limit := p.LimitC
	var reasons []string
	if a.ThrottleDetected {
		reasons = append(reasons, tr("под нагрузкой зафиксировано снижение частоты или флаг троттлинга", "a frequency drop or throttling flag was recorded under load"))
	}
	if a.DeltaC >= thresholdDelta {
		reasons = append(reasons, tr("рост температуры от простоя больше ", "temperature rise from idle is more than ")+formatNum(thresholdDelta)+" °C")
	}
	switch {
	case limit > 0 && a.PeakC >= limit-2:
		a.Verdict = Overheat
		a.Headline = tr("Есть признаки перегрева", "Signs of overheating")
		reasons = append(reasons, tr("пик температуры близок к пределу ", "peak temperature is close to the limit ")+formatNum(limit)+" °C")
	case limit > 0 && a.ThrottleDetected && a.SteadyC >= limit-10:
		a.Verdict = Overheat
		a.Headline = tr("Есть признаки перегрева и троттлинга", "Signs of overheating and throttling")
	case limit > 0 && (a.PeakC >= limit-10 || a.DeltaC >= thresholdDelta || a.ThrottleDetected):
		a.Verdict = Watch
		a.Headline = tr("Температура выше ожидаемой — стоит проверить охлаждение", "Temperature is higher than expected — check cooling")
	case limit > 0:
		a.Verdict = OK
		a.Headline = tr("Признаков перегрева не видно", "No signs of overheating")
	case a.ThrottleDetected && a.PeakC >= 90 || a.PeakC >= 105:
		a.Verdict = Overheat
		a.Headline = tr("Есть признаки перегрева", "Signs of overheating")
		reasons = append(reasons, tr("предел температуры неизвестен, но пик очень высокий", "the temperature limit is unknown, but the peak is very high"))
	case a.PeakC >= 85 || a.DeltaC >= thresholdDelta || a.ThrottleDetected:
		a.Verdict = Watch
		a.Headline = tr("Температура под нагрузкой заметно выросла", "Temperature under load rose noticeably")
		reasons = append(reasons, tr("предел температуры для этого процессора неизвестен", "the temperature limit for this processor is unknown"))
	default:
		a.Verdict = Insufficient
		a.Headline = tr("Данных недостаточно для вывода", "Not enough data for a conclusion")
		a.Reason = tr("Неизвестен допустимый температурный предел; рост температуры выглядит умеренным, но это не подтверждено.", "The allowed temperature limit is unknown; the temperature rise looks moderate, but this is not confirmed.")
		return a
	}
	if len(reasons) > 0 {
		a.Reason = strings.Join(reasons, "; ") + "."
	}
	if a.Verdict == Overheat || a.Verdict == Watch {
		a.Caveats = append(a.Caveats, tr("Проверьте пыль, вентилятор и прижим радиатора; для оценки термопасты нужны одинаковые условия «до/после» и данные о мощности/частоте.", "Check dust, the fan and heatsink mounting; assessing thermal paste needs identical before/after conditions and power/frequency data."))
	}
	return a
}

func frequencyMedians(load []Sample) (float64, float64) {
	var first, last []float64
	firstN := minInt(15, maxInt(3, len(load)/3))
	lastN := minInt(30, maxInt(3, len(load)/3))
	for i, s := range load {
		if s.FreqMHz == nil {
			continue
		}
		if i < firstN {
			first = append(first, *s.FreqMHz)
		}
		if i >= len(load)-lastN {
			last = append(last, *s.FreqMHz)
		}
	}
	return median(first), median(last)
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func formatNum(v float64) string {
	s := strconv.FormatFloat(v, 'f', 1, 64)
	if applang.IsEN() {
		return s
	}
	return strings.ReplaceAll(s, ".", ",")
}
