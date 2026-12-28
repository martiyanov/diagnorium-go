package watch

import (
	"math"
	"strings"
	"time"

	"github.com/martiyanov/diagnorium-go/internal/applang"
)

// Digest kinds. Four different outcomes are kept apart on purpose:
//   - changes: a measured value changed around the mark (or a process stood out);
//   - no_changes: the comparison was built and nothing crossed a threshold;
//   - high_load: level thresholds fired without a notable change (for example
//     the CPU was already at 90% before the mark); this is never reported as
//     "no changes";
//   - insufficient_data: the comparison was not built because coverage is
//     below 80% or there are no measurements.
const (
	DigestKindChanges          = "changes"
	DigestKindNoChanges        = "no_changes"
	DigestKindHighLoad         = "high_load"
	DigestKindInsufficientData = "insufficient_data"
)

// DigestMetric is one stable position in the compact summary. The in-app
// summary always shows the same four positions in the same order: CPU, disk
// latency, memory, disk queue. Empty values are the literal "—", never zero.
type DigestMetric struct {
	Key        string   `json:"key"`
	Label      string   `json:"label"`
	Unit       string   `json:"unit"`
	DeltaUnit  string   `json:"delta_unit,omitempty"`
	Before     string   `json:"before"`
	Around     string   `json:"around"`
	After      string   `json:"after"`
	MaxAround  string   `json:"max_around"`
	Delta      string   `json:"delta"`
	Change     string   `json:"change"`
	Trend      string   `json:"trend"` // up, down, flat, missing
	DeltaValue *float64 `json:"delta_value,omitempty"`
	Missing    bool     `json:"missing,omitempty"`
}

// Digest is the single computed summary shared by the HTML report and the
// in-app "what changed" panel. It is a pure function of the saved Episode and
// never changes the JSON schema or invents a cause.
type Digest struct {
	Kind        string         `json:"kind"`
	Title       string         `json:"title"`
	Summary     string         `json:"summary,omitempty"`
	Metrics     []DigestMetric `json:"metrics"`
	Action      string         `json:"action"`
	EpisodeID   string         `json:"episode_id"`
	TriggeredAt string         `json:"triggered_at,omitempty"`
	Complete    bool           `json:"complete"`
	Comparable  bool           `json:"comparable"`
	TopProcess  string         `json:"top_process,omitempty"`
	Measured    []string       `json:"measured,omitempty"`
	NotMeasured string         `json:"not_measured,omitempty"`
	NextSteps   []string       `json:"next_steps,omitempty"`
}

// digestMetricOrder is the fixed order of the four in-app metrics. It is not
// sorted by the magnitude of incomparable deltas.
var digestMetricOrder = []string{"cpu", "disk_latency", "memory_load", "disk_queue"}

func digestMetricLabel(key string) (label, unit string) {
	switch key {
	case "cpu":
		return tr("Процессор", "Processor"), "%"
	case "disk_latency":
		return tr("Задержка диска", "Disk latency"), tr("мс", "ms")
	case "memory_load":
		return tr("Память", "Memory"), "%"
	case "disk_queue":
		return tr("Очередь диска", "Disk queue"), ""
	case "commit":
		return "Commit", "%"
	case "pages":
		return tr("Обмен страниц", "Page swapping"), tr("стр/с", "pages/s")
	}
	return key, ""
}

func digestMetricDigits(key string) int {
	switch key {
	case "disk_latency":
		return 1
	case "disk_queue":
		return 2
	default:
		return 0
	}
}

// digestMetricValue formats a single window value with its unit, e.g. "87%",
// "31 мс" or "1,6".
func digestMetricValue(v float64, key, unit string) string {
	digits := digestMetricDigits(key)
	switch unit {
	case "%":
		return fmtNum(v, digits) + "%"
	case "":
		return fmtNum(v, digits)
	default:
		return fmtNum(v, digits) + " " + unit
	}
}

// digestMetricCompact is the value without a per-value unit, used in the
// "3 → 31 мс" and "0,2 → 1,6" change strings.
func digestMetricCompact(v float64, key, unit string) string {
	digits := digestMetricDigits(key)
	if unit == "%" {
		return fmtNum(v, digits) + "%"
	}
	return fmtNum(v, digits)
}

func roundTo(v float64, digits int) float64 {
	p := math.Pow10(digits)
	return math.Round(v*p) / p
}

// digestDelta formats the change of the average around the mark relative to
// "before" with an explicit sign: "+63 п.п.", "+28 мс", "+1,4". A value that
// rounds to zero is shown without a sign ("0 п.п.").
func digestDelta(diff float64, key, unit string) (text, trend string) {
	digits := digestMetricDigits(key)
	rounded := roundTo(diff, digits)
	if rounded == 0 {
		trend = "flat"
		if unit == "%" {
			return "0 " + tr("п.п.", "p.p."), trend
		}
		if unit != "" {
			return "0 " + unit, trend
		}
		return "0", trend
	}
	sign := "+"
	if rounded < 0 {
		sign = "−"
		rounded = -rounded
		trend = "down"
	} else {
		trend = "up"
	}
	if unit == "%" {
		return sign + fmtNum(rounded, digits) + " " + tr("п.п.", "p.p."), trend
	}
	abs := digestMetricCompact(rounded, key, unit)
	if unit != "" {
		return sign + abs + " " + unit, trend
	}
	return sign + abs, trend
}

// makeDigestMetric builds one metric position from a MetricComparison. When a
// window has no valid measurements the value is "—".
func makeDigestMetric(m MetricComparison) DigestMetric {
	label, unit := digestMetricLabel(m.Key)
	if m.Key == "commit" || m.Key == "pages" {
		label, unit = m.Label, m.Unit
	}
	dm := DigestMetric{Key: m.Key, Label: label, Unit: unit, Before: "—", Around: "—", After: "—", MaxAround: "—", Delta: "—", Change: "—", Trend: "missing", Missing: true}
	if unit == "%" {
		dm.DeltaUnit = tr("п.п.", "p.p.")
	} else {
		dm.DeltaUnit = unit
	}
	if m.Earlier.Count > 0 {
		dm.Before = digestMetricValue(m.Earlier.Mean, m.Key, unit)
	}
	if m.Around.Count > 0 {
		dm.Around = digestMetricValue(m.Around.Mean, m.Key, unit)
		dm.MaxAround = digestMetricValue(m.Around.Max, m.Key, unit)
	}
	if m.Later.Count > 0 {
		dm.After = digestMetricValue(m.Later.Mean, m.Key, unit)
	}
	if m.AroundChange != nil && m.Earlier.Count > 0 && m.Around.Count > 0 {
		diff := *m.AroundChange
		dm.DeltaValue = &diff
		dm.Delta, dm.Trend = digestDelta(diff, m.Key, unit)
		suffix := ""
		if unit != "" && unit != "%" {
			suffix = " " + unit
		}
		dm.Change = digestMetricCompact(m.Earlier.Mean, m.Key, unit) + " → " + digestMetricCompact(m.Around.Mean, m.Key, unit) + suffix
		dm.Missing = false
	}
	return dm
}

func digestEmptyMetric(key string) DigestMetric {
	label, unit := digestMetricLabel(key)
	dm := DigestMetric{Key: key, Label: label, Unit: unit, Before: "—", Around: "—", After: "—", MaxAround: "—", Delta: "—", Change: "—", Trend: "missing", Missing: true}
	if unit == "%" {
		dm.DeltaUnit = tr("п.п.", "p.p.")
	} else {
		dm.DeltaUnit = unit
	}
	return dm
}

func digestHasKey(keys []string, key string) bool {
	for _, k := range keys {
		if k == key {
			return true
		}
	}
	return false
}

func joinNames(names []string, ru bool) string {
	switch len(names) {
	case 0:
		return ""
	case 1:
		return names[0]
	case 2:
		if ru {
			return names[0] + " и " + names[1]
		}
		return names[0] + " and " + names[1]
	default:
		if ru {
			return strings.Join(names[:len(names)-1], ", ") + " и " + names[len(names)-1]
		}
		return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
	}
}

// digestChangeTitle builds a meaningful heading from the metrics whose change
// crossed a threshold. The order is the comparison order, so it is stable.
func digestChangeTitle(deltaKeys []string, topName string) string {
	var names []string
	seen := map[string]bool{}
	ru := !applang.IsEN()
	add := func(key, ruName, enName string) {
		if !digestHasKey(deltaKeys, key) {
			return
		}
		name := enName
		if ru {
			name = ruName
		}
		if !seen[name] {
			seen[name] = true
			names = append(names, name)
		}
	}
	add("cpu", "процессор", "processor")
	add("disk_latency", "диск", "disk")
	add("disk_queue", "диск", "disk")
	add("memory_load", "память", "memory")
	add("commit", "память", "memory")
	add("pages", "обмен страниц", "page swapping")
	if len(names) == 0 {
		if topName != "" {
			return trf("Процесс %s занимал заметную долю CPU", "Process %s used a noticeable share of CPU", topName)
		}
		return tr("Высокая нагрузка около отметки", "High load around the mark")
	}
	if ru {
		return "Выросла нагрузка на " + joinNames(names, true)
	}
	return "Higher load around the mark: " + joinNames(names, false)
}

func digestMeasured() []string {
	return []string{
		tr("Процессор", "Processor"),
		tr("Память", "Memory"),
		tr("Диск", "Disk"),
		tr("Обмен страниц", "Page swapping"),
	}
}

func digestNotMeasured() string {
	return tr("GPU, FPS, температура, сеть и дисковая активность отдельных процессов.", "GPU, FPS, temperature, network and per-process disk activity.")
}

func digestNextSteps() []string {
	return []string{
		tr("Запишите ещё один эпизод непосредственно в момент замедления.", "Record another episode right at the moment of the slowdown."),
		tr("Если торможение постоянное — выполните проверку компьютера.", "If the slowdown is constant, run the computer check."),
		tr("Если медленно работают сайты — проверьте интернет.", "If websites are slow, check the internet."),
		tr("Если зависает конкретная программа — обратите внимание на неё в следующем эпизоде.", "If one particular program freezes, pay attention to it in the next episode."),
	}
}

// digestShortAction maps the first (highest-priority) finding to one concise
// action for the in-app summary. The full report keeps the longer explanation
// from episodeAdvice; the threshold decision itself is not duplicated here.
func digestShortAction(key string) string {
	switch key {
	case "cpu":
		return tr("Проверьте, какие процессы нагружали процессор около отметки.", "Check which processes were loading the processor around the mark.")
	case "memory_load", "commit", "pages":
		return tr("Закройте лишние программы и вкладки, проверьте автозагрузку.", "Close unnecessary programs and tabs and review startup.")
	case "disk_latency":
		return tr("Проверьте, что активно писало на диск около отметки: обновления, резервное копирование, антивирусная проверка.", "Check what was writing to the disk around the mark: updates, backups, an antivirus scan.")
	case "disk_queue":
		return tr("Проверьте, какие программы активно работали с диском около отметки.", "Check which programs were actively using the disk around the mark.")
	}
	return ""
}

// SummarizeDigest computes the compact summary for an Episode. It reuses the
// same SummarizeEpisode and episodeAdvice calculations as the HTML report, so
// the app and the report always agree on the numbers and the conclusion.
func SummarizeDigest(ep Episode) Digest {
	cmp := SummarizeEpisode(ep)
	summary := episodeAdviceDetailed(ep, cmp)
	return buildDigest(ep, cmp, summary)
}

// buildDigest is the shared implementation behind SummarizeDigest and the
// HTML report. Callers that already computed the comparison and advice pass
// them in so the report and the app cannot disagree.
func buildDigest(ep Episode, cmp EpisodeComparison, summary adviceSummary) Digest {
	d := Digest{
		EpisodeID:   ep.ID,
		Complete:    ep.Complete,
		Comparable:  cmp.Comparable,
		Measured:    digestMeasured(),
		NotMeasured: digestNotMeasured(),
		NextSteps:   digestNextSteps(),
		TopProcess:  summary.topName,
	}
	if !ep.TriggeredAt.IsZero() {
		d.TriggeredAt = ep.TriggeredAt.UTC().Format(time.RFC3339)
	}
	d.Metrics = make([]DigestMetric, 0, len(digestMetricOrder))
	if cmp.Comparable {
		byKey := make(map[string]MetricComparison, len(cmp.Metrics))
		for _, m := range cmp.Metrics {
			byKey[m.Key] = m
		}
		for _, key := range digestMetricOrder {
			if m, ok := byKey[key]; ok {
				d.Metrics = append(d.Metrics, makeDigestMetric(m))
			} else {
				d.Metrics = append(d.Metrics, digestEmptyMetric(key))
			}
		}
	} else {
		for _, key := range digestMetricOrder {
			d.Metrics = append(d.Metrics, digestEmptyMetric(key))
		}
	}

	switch {
	case !cmp.Comparable:
		d.Kind = DigestKindInsufficientData
		d.Title = tr("Недостаточно данных для сравнения", "Not enough data to compare")
		d.Summary = cmp.Reason
	case len(summary.advice) == 0:
		d.Kind = DigestKindNoChanges
		d.Title = tr("Заметных изменений не обнаружено", "No notable changes found")
		d.Summary = summary.noChanges
	case len(summary.deltaKeys) > 0 || summary.topName != "":
		d.Kind = DigestKindChanges
		d.Title = digestChangeTitle(summary.deltaKeys, summary.topName)
	default:
		d.Kind = DigestKindHighLoad
		d.Title = tr("Высокая нагрузка около отметки", "High load around the mark")
		d.Summary = tr("Около отметки измеренные показатели были высокими, хотя заметного роста относительно «до» не было. Сработали пороги по уровню, а не по изменению. Это наблюдение по измерениям, а не диагноз.", "The measured values were high around the mark even though there was no notable growth compared with “before”. Level thresholds were triggered, not the change. This is an observation from measurements, not a diagnosis.")
	}
	switch d.Kind {
	case DigestKindNoChanges:
		if len(d.NextSteps) > 0 {
			d.Action = d.NextSteps[0]
		}
	case DigestKindInsufficientData:
		d.Action = tr("Запишите эпизод ещё раз и дождитесь полного окна после отметки.", "Record the episode again and wait for the full window after the mark.")
	default:
		if len(summary.deltaKeys) > 0 {
			d.Action = digestShortAction(summary.deltaKeys[0])
		} else if summary.topName != "" {
			d.Action = tr("Проверьте, что это за программа и нужна ли она вам сейчас.", "Check what this program is and whether you need it now.")
		} else if len(summary.levelKeys) > 0 {
			d.Action = digestShortAction(summary.levelKeys[0])
		}
		if d.Action == "" && len(summary.advice) > 0 {
			d.Action = summary.advice[0].Action
		}
	}
	return d
}
