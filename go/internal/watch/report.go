package watch

import (
	"fmt"
	"html/template"
	"math"
	"strings"
	"time"

	"github.com/martiyanov/diagnorium-go/internal/applang"
	"github.com/martiyanov/diagnorium-go/internal/reportstyle"
)

type reportProcess struct {
	Name   string
	Avg    string
	Max    string
	Picked string
}

type reportRow struct {
	Time      string
	Phase     string
	Class     string
	CPU       string
	Available string
	Load      string
	Commit    string
	DiskMs    string
	DiskQueue string
	Top       string
}

type reportData struct {
	Episode      Episode
	When         string
	Status       string
	Coverage     string
	Demo         bool
	Digest       Digest
	Metrics      []DigestMetric
	Sparklines   []sparkView
	Summary      reportSummary
	Comparison   comparisonView
	Advice       []reportAdvice
	AdviceNote   string
	Takeaway     string
	TakeawayKind string
	Top          []reportProcess
	Rows         []reportRow
	Limitations  []string
	Problems     []string
}

type comparisonRow struct {
	Label, Earlier, Around, Later, Change string
}

type comparisonView struct {
	Comparable bool
	Note       string
	Rows       []comparisonRow
}

type reportSummary struct {
	DiskFree string
}

// sparkView is one script-free SVG sparkline. Paths contain one path per
// contiguous run of valid samples: a missing value (or a time gap) starts a
// new path, so the line is never drawn through a gap and is never smoothed.
type sparkView struct {
	Key       string
	Label     string
	ScaleText string
	MaxText   string
	GapsText  string
	Aria      string
	MarkX     string
	Paths     []string
	HasData   bool
}

func (r reportData) hasData() bool { return len(r.Episode.Samples) > 0 }

// RenderHTML renders a standalone, script-free episode report. All process
// names and other text go through html/template; no external URLs or assets
// are referenced, so the file can be opened offline.
func RenderHTML(ep Episode) ([]byte, error) {
	return renderHTML(ep, false)
}

// RenderDemoHTML renders the same report with an explicit DEMO banner. The
// demo episode is fictional; it is never part of the real episode history.
func RenderDemoHTML(ep Episode) ([]byte, error) {
	return renderHTML(ep, true)
}

// DemoReportCSS returns the full CSS used by the standalone report. The demo
// generator also writes it next to the site so the hosted example keeps its
// styling even when the site CSP blocks inline <style>; the inline copy keeps
// a downloaded demo report self-contained offline.
func DemoReportCSS() string {
	return reportstyle.MonitorCSS + watchReportCSS
}

func renderHTML(ep Episode, demo bool) ([]byte, error) {
	d := buildReportData(ep, demo)
	tpl := reportTemplate
	if applang.IsEN() {
		tpl = reportTemplateEN
	}
	var b strings.Builder
	if err := tpl.Execute(&b, d); err != nil {
		return nil, err
	}
	return []byte(b.String()), nil
}

func fmtNum(v float64, digits int) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return "—"
	}
	s := fmt.Sprintf("%.*f", digits, v)
	if digits > 0 {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	if applang.IsEN() {
		return s
	}
	return strings.ReplaceAll(s, ".", ",")
}

func ptrVal(p *float64) (float64, bool) {
	if p == nil || math.IsNaN(*p) || math.IsInf(*p, 0) {
		return 0, false
	}
	return *p, true
}

func buildReportData(ep Episode, demo bool) reportData {
	d := reportData{Episode: ep, Demo: demo}
	if applang.IsEN() {
		d.When = ep.TriggeredAt.Local().Format("2006-01-02 15:04:05")
	} else {
		d.When = ep.TriggeredAt.Local().Format("02.01.2006 15:04:05")
	}
	d.Status = tr("Запись полная", "Recording complete")
	if !ep.Complete {
		d.Status = tr("Запись неполная", "Recording incomplete")
	}
	if ep.Note != "" {
		d.Status += " · " + ep.Note
	}
	if len(ep.Samples) > 0 {
		first, last := ep.Samples[0].Time, ep.Samples[len(ep.Samples)-1].Time
		span := last.Sub(first).Seconds()
		d.Coverage = trf("измерений: %d · покрытие ≈ %s с · интервал %s с", "samples: %d · coverage ≈ %s s · interval %s s",
			len(ep.Samples), fmtNum(span, 0), fmtNum(ep.IntervalSeconds, 1))
	}

	var freeVals []float64
	problemSet := map[string]bool{}
	for _, s := range ep.Samples {
		if v, ok := ptrVal(s.SystemDriveFreePct); ok {
			freeVals = append(freeVals, v)
		}
		for _, p := range s.Problems {
			if p != "" && !problemSet[p] {
				problemSet[p] = true
				d.Problems = append(d.Problems, p)
			}
		}
	}
	if len(freeVals) > 0 {
		d.Summary.DiskFree = trf("минимум %s%% на системном диске", "minimum %s%% on the system drive", fmtNum(minVal(freeVals), 0))
	}

	// One calculation for the report and for the in-app summary.
	cmp := SummarizeEpisode(ep)
	summary := episodeAdviceDetailed(ep, cmp)
	d.Digest = buildDigest(ep, cmp, summary)
	d.Advice = summary.advice
	d.Comparison = comparisonView{Comparable: cmp.Comparable, Note: cmp.Reason}
	byKey := map[string]MetricComparison{}
	if cmp.Comparable {
		for _, m := range cmp.Metrics {
			byKey[m.Key] = m
			row := comparisonRow{
				Label:   metricLabel(m),
				Earlier: fmtWindowStats(m.Earlier, m.Unit, m.Digits),
				Around:  fmtWindowStats(m.Around, m.Unit, m.Digits),
				Later:   fmtWindowStats(m.Later, m.Unit, m.Digits),
				Change:  fmtAroundChange(m),
			}
			d.Comparison.Rows = append(d.Comparison.Rows, row)
		}
	}

	// First-screen metric cards in report order: CPU, memory, commit, disk
	// latency, disk queue. The 4-position in-app summary order is separate.
	for _, key := range []string{"cpu", "memory_load", "commit", "disk_latency", "disk_queue"} {
		if m, ok := byKey[key]; ok {
			d.Metrics = append(d.Metrics, makeDigestMetric(m))
		} else {
			d.Metrics = append(d.Metrics, digestEmptyMetric(key))
		}
	}
	d.Sparklines = buildSparklines(ep)

	switch d.Digest.Kind {
	case DigestKindChanges:
		if len(d.Advice) == 1 {
			d.Takeaway = trf("В отчёте одно наблюдение. Начните с «%s»: ниже — что видно, что это может означать, что сделать и как проверить результат.", "The report has one observation. Start with “%s”: below are what is visible, what it may mean, what to do and how to check the result.", d.Advice[0].Title)
		} else {
			d.Takeaway = trf("В отчёте %d наблюдения. Начните с «%s»; остальные — ниже. Для каждого пункта есть основание, возможное значение, действие и способ проверки.", "The report has %d observations. Start with “%s”; the rest are below. Each item has a measured basis, possible meaning, action and verification.", len(d.Advice), d.Advice[0].Title)
		}
		d.TakeawayKind = "warn"
	case DigestKindHighLoad:
		d.Takeaway = d.Digest.Title + ". " + d.Digest.Summary
		if len(d.Advice) > 0 {
			d.Takeaway += " " + trf("Начните с «%s».", "Start with “%s”.", d.Advice[0].Title)
		}
		d.TakeawayKind = "warn"
	default:
		d.Takeaway = d.Digest.Title + ". " + d.Digest.Summary
	}
	if cmp.Comparable {
		d.AdviceNote = tr("Рекомендация появляется, только если изменение среднего около отметки к «до» достигает порога (CPU — 15 п.п., занятая RAM — 10 п.п., commit — 15 п.п., задержка диска — 10 мс, очередь диска — 1, обмен страниц — 500 стр/с, доля процесса — 25% всех CPU) или если около отметки высокий уровень (CPU ≥80%, RAM ≥90%, commit ≥90%, задержка ≥20 мс или максимум ≥100 мс, очередь ≥2, обмен страниц ≥1000 стр/с). Высокая нагрузка без заметного роста отмечается отдельным результатом. Это наблюдения, а не диагноз.",
			"A recommendation appears only when the change in the average around the mark vs “before” reaches a threshold (CPU — 15 p.p., RAM in use — 10 p.p., commit — 15 p.p., disk latency — 10 ms, disk queue — 1, page swapping — 500 pages/s, a process share — 25% of all CPUs) or when the level around the mark is high (CPU ≥80%, RAM ≥90%, commit ≥90%, disk latency ≥20 ms or maximum ≥100 ms, queue ≥2, page swapping ≥1000 pages/s). High load without notable growth is reported as a separate result. These are observations, not a diagnosis.")
	}

	// Aggregate top processes across samples by image name. This is descriptive:
	// a process share is a measured fact, not an upgrade recommendation.
	procList := aggregateTopProcesses(ep)
	for i, a := range procList {
		if i >= 5 {
			break
		}
		avg := a.Sum / float64(len(ep.Samples))
		d.Top = append(d.Top, reportProcess{
			Name: a.Name, Avg: fmtNum(avg, 1), Max: fmtNum(a.Max, 1),
			Picked: trf("%.1f %% в среднем по эпизоду", "%.1f%% average over the episode", avg),
		})
	}

	// Rows for the measurement table. Phases follow the same windows as the
	// comparison: before the mark, around it (±15 s) and after it.
	for _, s := range ep.Samples {
		row := reportRow{Time: s.Time.Local().Format("15:04:05")}
		rel := s.Time.Sub(ep.TriggeredAt)
		switch {
		case rel >= -15*time.Second && rel < 15*time.Second:
			row.Phase = tr("около отметки", "around the mark")
		case rel < 0:
			row.Phase = tr("до", "before")
		default:
			row.Phase = tr("после", "after")
			row.Class = "after"
		}
		row.CPU = optPercent(s.CPUPercent, 0)
		row.Available = optMB(s.MemoryAvailableMB)
		row.Load = optPercent(s.MemoryLoadPercent, 0)
		row.Commit = optPercent(s.CommitPercent, 0)
		row.DiskMs = optNum(s.DiskLatencyMs, 1)
		row.DiskQueue = optNum(s.DiskQueue, 2)
		if len(s.TopCPU) > 0 {
			row.Top = fmt.Sprintf("%s (%s %%)", s.TopCPU[0].Name, fmtNum(s.TopCPU[0].CPUPercent, 1))
		} else {
			row.Top = "—"
		}
		d.Rows = append(d.Rows, row)
	}
	d.Limitations = []string{
		tr("Это запись измерений, а не диагноз: узкое место автоматически не определяется, рекомендаций по апгрейду нет.", "This is a record of measurements, not a diagnosis: no bottleneck is determined automatically and there are no upgrade recommendations."),
		tr("Не измеряются GPU, FPS, температура, сеть и дисковая активность отдельных процессов; бенчмарков нет. Сравнение около отметки — средние и максимумы в окнах −60…−15 / −15…+15 / +15…+60 с; это не доказательство причины. При покрытии окна менее 80% сравнение не строится.", "GPU, FPS, temperature, network and per-process disk activity are not measured; there are no benchmarks. The comparison around the mark is averages and maxima in the windows −60…−15 / −15…+15 / +15…+60 s; this is not proof of a cause. When a window's coverage is below 80%, the comparison is not built."),
		tr("Пороги — эвристики, а не доказательство неисправности. Отчёт различает четыре результата: заметные изменения, отсутствие заметных изменений, высокую нагрузку около отметки и недостаток данных.", "Thresholds are heuristics, not proof of a fault. The report distinguishes four outcomes: notable changes, no notable changes, high load around the mark, and not enough data."),
		tr("CPU — средняя загрузка всех логических процессоров (кроме систем с более чем 64 логическими CPU); дисковые счётчики — агрегат _Total, а не отдельный системный накопитель.", "CPU is the average load of all logical processors (except systems with more than 64 logical CPUs); disk counters are the _Total aggregate, not an individual system drive."),
		tr("Недоступные значения обозначены «—» и не равны нулю; часть процессов недоступна без прав администратора. Данные только локально: наблюдение не отправляет их в сеть.", "Unavailable values are shown as “—” and are not zero; some processes are unavailable without administrator rights. Data stays local: Watch does not send it to the network."),
	}
	return d
}

// buildSparklines builds the six script-free sparklines. Values are real
// sample values; no point is interpolated or smoothed over a missing sample.
func buildSparklines(ep Episode) []sparkView {
	defs := []struct {
		key, ruLabel, enLabel string
		unitRU, unitEN        string
		fixedMax              float64
		get                   func(Sample) *float64
	}{
		{"cpu", "Загрузка процессора", "CPU load", "%", "%", 100, func(s Sample) *float64 { return s.CPUPercent }},
		{"memory_load", "Занятая физическая память", "Physical memory in use", "%", "%", 100, func(s Sample) *float64 { return s.MemoryLoadPercent }},
		{"commit", "Commit", "Commit", "%", "%", 100, func(s Sample) *float64 { return s.CommitPercent }},
		{"pages", "Обмен страниц", "Page swapping", "стр/с", "pages/s", 0, func(s Sample) *float64 { return s.PagesInputPerSec }},
		{"disk_latency", "Задержка диска", "Disk latency", "мс", "ms", 0, func(s Sample) *float64 { return s.DiskLatencyMs }},
		{"disk_queue", "Очередь диска", "Disk queue", "ед.", "units", 0, func(s Sample) *float64 { return s.DiskQueue }},
	}
	var out []sparkView
	for _, def := range defs {
		label := def.ruLabel
		unit := def.unitRU
		if applang.IsEN() {
			label = def.enLabel
			unit = def.unitEN
		}
		sv := sparkView{Key: def.key, Label: label}
		digits := digestMetricDigits(def.key)
		if def.key == "pages" {
			digits = 0
		}
		unitSuffix := ""
		if unit != "" {
			if unit == "%" {
				unitSuffix = "%"
			} else {
				unitSuffix = " " + unit
			}
		}
		// Scale: percentages use 0..100; other metrics use a rounded-up real
		// maximum so the scale is labelled and no value is invented.
		scaleMax := def.fixedMax
		maxSeen := 0.0
		have := false
		missing := 0
		for _, s := range ep.Samples {
			v, ok := ptrVal(def.get(s))
			if !ok {
				missing++
				continue
			}
			if !have || v > maxSeen {
				maxSeen = v
				have = true
			}
		}
		if scaleMax <= 0 {
			if have && maxSeen > 0 {
				scaleMax = niceCeil(maxSeen)
			} else {
				scaleMax = 1
			}
		}
		if !have {
			sv.GapsText = tr("нет измерений", "no measurements")
			out = append(out, sv)
			continue
		}
		sv.HasData = true
		sv.ScaleText = trf("шкала 0–%s%s", "scale 0–%s%s", fmtNum(scaleMax, digits), unitSuffix)
		sv.MaxText = trf("максимум %s%s", "maximum %s%s", fmtNum(maxSeen, digits), unitSuffix)
		sv.GapsText = trf("пропусков: %d", "gaps: %d", missing)

		// Time axis: the full episode window around the mark.
		trigger := ep.TriggeredAt
		pre := time.Duration(ep.PreSeconds) * time.Second
		post := time.Duration(ep.PostSeconds) * time.Second
		if pre <= 0 {
			pre = 60 * time.Second
		}
		if post <= 0 {
			post = 60 * time.Second
		}
		start, end := trigger.Add(-pre), trigger.Add(post)
		span := end.Sub(start).Seconds()
		if span <= 0 {
			span = 120
		}
		interval := time.Duration(ep.IntervalSeconds * float64(time.Second))
		if interval <= 0 {
			interval = 5 * time.Second
		}
		const width, height, padX, padTop, padBottom = 600.0, 90.0, 6.0, 8.0, 8.0
		xOf := func(t time.Time) float64 {
			rel := t.Sub(start).Seconds() / span
			if rel < 0 {
				rel = 0
			}
			if rel > 1 {
				rel = 1
			}
			return padX + rel*(width-2*padX)
		}
		yOf := func(v float64) float64 {
			if v < 0 {
				v = 0
			}
			if v > scaleMax {
				v = scaleMax
			}
			return padTop + (1-v/scaleMax)*(height-padTop-padBottom)
		}
		markX := xOf(trigger)
		sv.MarkX = fmt.Sprintf("%.1f", markX)

		var run []string
		var lastTime time.Time
		flush := func() {
			if len(run) == 0 {
				return
			}
			if len(run) == 1 {
				// A lone valid sample is shown as a tiny round-capped segment,
				// not joined to its neighbours across the gap.
				sv.Paths = append(sv.Paths, run[0]+" h 0.01")
			} else {
				sv.Paths = append(sv.Paths, strings.Join(run, " "))
			}
			run = nil
		}
		for _, s := range ep.Samples {
			v, ok := ptrVal(def.get(s))
			if !ok {
				flush()
				lastTime = time.Time{}
				continue
			}
			if !lastTime.IsZero() && s.Time.Sub(lastTime) > interval*3/2 {
				// A real time gap (missed samples or sleep) breaks the line.
				flush()
			}
			x, y := xOf(s.Time), yOf(v)
			if len(run) == 0 {
				run = append(run, fmt.Sprintf("M %.1f %.1f", x, y))
			} else {
				run = append(run, fmt.Sprintf("L %.1f %.1f", x, y))
			}
			lastTime = s.Time
		}
		flush()
		aria := trf("%s по времени; вертикальная линия — отметка пользователя; пропуски не соединяются", "%s over time; the vertical line is the user's mark; gaps are not connected", label)
		sv.Aria = aria
		out = append(out, sv)
	}
	return out
}

// niceCeil rounds a positive value up to a readable scale bound.
func niceCeil(v float64) float64 {
	if v <= 0 || math.IsNaN(v) || math.IsInf(v, 0) {
		return 1
	}
	exp := math.Floor(math.Log10(v))
	base := math.Pow(10, exp)
	for _, mult := range []float64{1, 1.2, 1.5, 2, 2.5, 3, 4, 5, 6, 8, 10} {
		if x := mult * base; x >= v-1e-9 {
			return x
		}
	}
	return 10 * base
}

func metricLabel(m MetricComparison) string {
	if m.Unit == "" {
		return m.Label
	}
	return m.Label + ", " + m.Unit
}

func fmtWindowStats(w WindowStats, unit string, digits int) string {
	if w.Count == 0 {
		return "—"
	}
	suffix := ""
	if unit != "" {
		suffix = " " + unit
	}
	return tr("ср. ", "avg. ") + fmtNum(w.Mean, digits) + suffix +
		tr(" · макс. ", " · max. ") + fmtNum(w.Max, digits) + suffix +
		" · n=" + fmt.Sprintf("%d", w.Count)
}

func fmtAroundChange(m MetricComparison) string {
	if m.AroundChange == nil {
		return "—"
	}
	v := *m.AroundChange
	unit := m.Unit
	if unit == "%" {
		unit = tr("п.п.", "p.p.")
	} else if unit == "" {
		unit = tr("ед.", "units")
	}
	// Treat differences below half of the displayed precision as "no change".
	threshold := 0.5 * math.Pow10(-m.Digits)
	if math.Abs(v) < threshold {
		return tr("без изменений", "no change")
	}
	dir := tr("выше", "higher")
	if v < 0 {
		dir = tr("ниже", "lower")
		v = -v
	}
	return dir + tr(" на ", " by ") + fmtNum(v, m.Digits) + " " + unit
}

func minVal(v []float64) float64 {
	m := v[0]
	for _, x := range v[1:] {
		if x < m {
			m = x
		}
	}
	return m
}

func optNum(p *float64, digits int) string {
	if v, ok := ptrVal(p); ok {
		return fmtNum(v, digits)
	}
	return "—"
}

func optPercent(p *float64, digits int) string {
	if v, ok := ptrVal(p); ok {
		return fmtNum(v, digits) + " %"
	}
	return "—"
}

func optMB(p *float64) string {
	if v, ok := ptrVal(p); ok {
		return fmtNum(v, 0) + tr(" МБ", " MB")
	}
	return "—"
}

// watchReportCSS extends the shared monitor report tokens with the
// Watch-specific first screen, sparklines and no-changes block. Both language
// templates include the same const so RU and EN cannot drift apart.
const watchReportCSS = `
.advice{border:1px solid var(--line);border-left:4px solid var(--accent);border-radius:4px;background:var(--surface);padding:12px 15px;margin:10px 0}
.advice h3{font-family:var(--sans);font-size:16px;line-height:1.3;font-weight:650;margin:0 0 6px;color:var(--ink)}
.advice p{margin:0 0 6px;font-size:14px}
.advice p:last-child{margin-bottom:0}
.advice b{font-family:var(--mono);font-size:10.5px;font-weight:500;letter-spacing:.05em;text-transform:uppercase;color:var(--accent)}
.advice p.check b{color:var(--muted)}
.advice-note{font-size:12.5px;color:var(--muted);margin:0 0 8px}
.demo-banner{border:2px solid var(--signal);background:var(--signal-wash);color:var(--ink);padding:11px 14px;margin:0 0 16px;font-size:13px;line-height:1.5}
.demo-banner b{font-family:var(--mono);font-size:11px;letter-spacing:.06em;color:var(--signal-ink)}
.verdict{border:1px solid var(--line);border-top:2px solid var(--ink);border-radius:4px;background:var(--surface);padding:16px 18px 12px;margin:18px 0 0}
.verdict h2{margin:0 0 6px;font-size:25px}
.verdict-summary{margin:0 0 8px;font-size:15px;line-height:1.45;color:var(--ink)}
.verdict-summary b{font-weight:650}
.demo-note{margin:0 0 8px;color:var(--muted)}
.verdict .lead{font-size:13px;color:var(--muted);margin:0 0 12px;max-width:780px}
.metrics{display:flex;flex-direction:column;gap:8px}
.metric{border:1px solid var(--line);border-radius:4px;padding:10px 12px;background:var(--bg)}
.metric-head{display:flex;align-items:baseline;justify-content:space-between;gap:12px;margin-bottom:6px}
.metric-head h3{margin:0;font-size:15px;font-weight:650;color:var(--ink)}
.delta{font-family:var(--mono);font-size:12px;font-weight:500;padding:2px 7px;border-radius:2px;background:var(--wash);color:var(--accent);white-space:nowrap}
.delta.trend-up{background:var(--signal-wash);color:var(--signal-ink)}
.delta.trend-down{background:var(--wash);color:var(--accent)}
.delta.trend-flat,.delta.trend-missing{background:var(--bg);color:var(--muted);border:1px solid var(--line)}
.metric-cells{display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:8px}
.cell{display:flex;flex-direction:column;gap:2px;padding:6px 9px;border-radius:3px}
.cell-label{font-family:var(--mono);font-size:9.5px;letter-spacing:.05em;text-transform:uppercase;color:var(--muted)}
.cell-value{font-family:var(--mono);font-size:28px;font-weight:500;line-height:1.05;letter-spacing:-.03em;color:var(--ink)}
.cell.is-around{background:var(--wash)}
.cell.is-around .cell-value{color:var(--accent-dark)}
.metric-foot{display:flex;justify-content:space-between;gap:10px;flex-wrap:wrap;margin-top:7px;font-size:12px;color:var(--muted)}
.metric-foot b{font-family:var(--mono);font-weight:500;color:var(--text)}
.spark-grid{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:10px;margin-top:12px}
.spark{border:1px solid var(--line);border-radius:4px;background:var(--surface);padding:9px 11px 8px;margin:0}
.spark figcaption{display:flex;justify-content:space-between;gap:10px;align-items:baseline;margin-bottom:2px}
.spark-label{font-family:var(--mono);font-size:10.5px;letter-spacing:.04em;text-transform:uppercase;color:var(--ink)}
.spark-scale{font-family:var(--mono);font-size:10px;color:var(--muted);white-space:nowrap}
.spark svg{display:block;width:100%;height:88px}
.spark-top{stroke:var(--line);stroke-width:1;stroke-dasharray:2 4}
.spark-base{stroke:var(--line-strong);stroke-width:1}
.spark-mark{stroke:var(--signal);stroke-width:1.5;stroke-dasharray:3 3}
.spark-line{fill:none;stroke:var(--accent);stroke-width:2;stroke-linejoin:round;stroke-linecap:round;vector-effect:non-scaling-stroke}
.spark-foot{display:flex;justify-content:space-between;gap:8px;flex-wrap:wrap;font-size:11px;color:var(--muted);font-family:var(--mono)}
.spark-empty{height:88px;display:flex;align-items:center;justify-content:center;color:var(--muted);font-family:var(--mono);font-size:13px;border:1px dashed var(--line);border-radius:3px;margin:4px 0 0}
.nochange{border:1px solid var(--line);border-left:4px solid var(--accent);border-radius:4px;background:var(--surface);padding:15px 18px;margin:12px 0}
.nochange h3{margin:0 0 6px;font-size:20px;line-height:1.25;color:var(--ink)}
.nochange h4{margin:14px 0 5px;font-family:var(--mono);font-size:10.5px;letter-spacing:.06em;text-transform:uppercase;color:var(--accent)}
.nochange p{margin:0 0 8px;font-size:14px}
.nc-grid{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:14px;margin-top:12px}
.nc-grid h4{margin-top:0}
.nc-grid ul{margin:4px 0 0}
.nochange ol{margin:5px 0 0;padding-left:22px}
.nochange li{margin:4px 0;font-size:14px}
.load-callout{margin:12px 0}
.next-steps{margin:8px 0 12px;padding-left:22px}
.next-steps li{margin:5px 0;font-size:14px}
.facts-line{font-size:12.5px;color:var(--muted);margin:10px 0 0}
.table-wrap{overflow-x:auto;margin-top:10px}
.table-wrap table{margin-top:0}
@media(max-width:640px){.spark-grid,.nc-grid{grid-template-columns:1fr}.cell-value{font-size:23px}.metric-cells{gap:4px}.cell{padding:5px 6px}}
`

var reportTemplate = template.Must(template.New("watch-report").Parse(strings.Replace(`<!doctype html>
<html lang="ru">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Diagnorium Поймать торможение — эпизод {{.Episode.ID}}</title>{{if .Demo}}
<meta name="robots" content="noindex,follow">{{end}}{{if .Demo}}
<link rel="stylesheet" href="/assets/watch-demo.css">{{end}}
<style>
/*{{REPORT_STYLE}}*/
</style>
</head>
<body><main>
{{if .Demo}}<div class="demo-banner"><b>ДЕМО-ДАННЫЕ.</b> Это вымышленный пример для сайта и приложения: имена процессов вымышлены, эпизод не сохраняется в историю реальных записей и не является данными с вашего компьютера.</div>{{end}}
<header>
<div class="kicker">Diagnorium Поймать торможение · запись эпизода</div>
<h1>Что происходило, когда стало тормозить</h1>
<div><span class="badge">ЭПИЗОД {{.Episode.ID}}</span><span class="status{{if not .Episode.Complete}} bad{{end}}">{{.Status}}</span></div>
<div class="meta"><span>Отметка: {{.When}}</span><span>До: {{.Episode.PreSeconds}} с · около: −15…+15 с · после: {{.Episode.PostSeconds}} с</span><span>{{.Coverage}}</span></div>
</header>
{{if .Problems}}<div class="note warn"><b>Замечания сбора:</b><ul>{{range .Problems}}<li>{{.}}</li>{{end}}</ul></div>{{end}}
<p>Локальная запись измерений до, около и после вашей отметки. <b>Это не диагноз и не автоматический разбор узкого места.</b> «Поймать торможение» 1.7.3 сохраняет факты и показывает, что изменилось около отметки; выводы о причине — отдельный этап.</p>
{{if .Takeaway}}<div class="note{{if eq .TakeawayKind "warn"}} warn{{end}}"><b>Главное:</b> {{.Takeaway}}{{if .Advice}} <span class="small">Отчёт — описание измерений, а не диагноз; проверьте результат после действия.</span>{{end}}</div>{{end}}
<section class="verdict" aria-labelledby="verdict-title">
<h2 id="verdict-title">До отметки · Около отметки · После</h2>
<p class="verdict-summary"><b>{{.Digest.Title}}.</b>{{if .Digest.Summary}} {{.Digest.Summary}}{{end}}</p>
{{if .Demo}}<p class="small demo-note">Условный пример визуализации. Рост нагрузки совпал с отметкой, но не доказывает причину торможения.</p>{{end}}
<p class="lead">Средние значения в трёх окнах относительно вашей отметки. Крупное число — среднее по окну; максимум около отметки показан вторичным текстом. «Около отметки» — окно −15…+15 с: программа не знает точную длительность замедления, отметка ставится в момент нажатия. Изменение — разница средних «около отметки» и «до отметки».</p>
<div class="metrics">{{range .Metrics}}
<article class="metric">
  <div class="metric-head"><h3>{{.Label}}</h3><span class="delta trend-{{.Trend}}">{{if eq .Trend "up"}}↑{{else if eq .Trend "down"}}↓{{else if eq .Trend "flat"}}→{{else}}—{{end}} {{.Delta}}</span></div>
  <div class="metric-cells">
    <div class="cell"><span class="cell-label">До отметки</span><b class="cell-value">{{.Before}}</b></div>
    <div class="cell is-around"><span class="cell-label">Около отметки</span><b class="cell-value">{{.Around}}</b></div>
    <div class="cell"><span class="cell-label">После</span><b class="cell-value">{{.After}}</b></div>
  </div>
  <div class="metric-foot"><span>изменение среднего: <b>{{.Change}}</b></span><span>максимум около отметки: <b>{{.MaxAround}}</b></span></div>
</article>
{{end}}</div>
{{if .Summary.DiskFree}}<p class="facts-line">Свободное место на системном диске: {{.Summary.DiskFree}}.</p>{{end}}
</section>
<h2>Как менялись показатели</h2>
<p class="small">Шаг измерений — {{.Episode.IntervalSeconds}} с. Вертикальная линия — ваша отметка. Пропуски показаны разрывами: линия не соединяет отсутствующие измерения и не сглаживается. Шкала каждого графика подписана; значения взяты из измерений эпизода.</p>
<div class="spark-grid">{{range .Sparklines}}
<figure class="spark">
  <figcaption><span class="spark-label">{{.Label}}</span><span class="spark-scale">{{if .ScaleText}}{{.ScaleText}}{{else}}—{{end}}</span></figcaption>
  {{if .HasData}}<svg viewBox="0 0 600 90" preserveAspectRatio="none" role="img" aria-label="{{.Aria}}">
    <line class="spark-top" x1="6" y1="8" x2="594" y2="8"/>
    <line class="spark-base" x1="6" y1="82" x2="594" y2="82"/>
    <line class="spark-mark" x1="{{.MarkX}}" y1="4" x2="{{.MarkX}}" y2="86"/>
    {{range .Paths}}<path class="spark-line" d="{{.}}"/>{{end}}
  </svg>
  <div class="spark-foot"><span>{{.MaxText}}</span><span>{{.GapsText}}</span></div>{{else}}<div class="spark-empty">— нет измерений</div>{{end}}
</figure>
{{end}}</div>
<h2>Что изменилось около отметки</h2>
{{if .Comparison.Comparable}}
<p class="small">Средние и максимумы в трёх окнах относительно вашей отметки: «до отметки» — от −60 до −15 с, «около отметки» — от −15 до +15 с, «после» — от +15 до +60 с. Отметка пользователя не обязательно совпадает с началом замедления. Это описание измерений, а не вывод о причине.</p>
<div class="table-wrap"><table><thead><tr><th>Показатель</th><th>До отметки<br>−60…−15 с</th><th>Около отметки<br>−15…+15 с</th><th>После<br>+15…+60 с</th><th>Изменение среднего<br>около отметки к «до»</th></tr></thead><tbody>{{range .Comparison.Rows}}<tr><td>{{.Label}}</td><td>{{.Earlier}}</td><td>{{.Around}}</td><td>{{.Later}}</td><td>{{.Change}}</td></tr>{{end}}</tbody></table></div>
<p class="small">«ср.» — среднее арифметическое валидных измерений в окне; «макс.» — максимум; n — число валидных измерений. Изменение — разница средних; знак «выше/ниже» означает только направление показателя. Причины замедления не установлены.</p>
{{else}}<div class="note"><b>Сравнение не сформировано.</b> {{.Comparison.Note}}</div>{{end}}
<h2>Что делать</h2>
{{if .AdviceNote}}<p class="advice-note">{{.AdviceNote}}</p>{{end}}
{{if eq .Digest.Kind "high_load"}}<div class="note warn load-callout"><b>{{.Digest.Title}}.</b> {{.Digest.Summary}}</div>{{end}}
{{if .Advice}}{{range .Advice}}
<article class="advice">
  <h3>{{.Title}}</h3>
  <p><b>Что видно</b> {{.Observed}}</p>
  <p><b>Что это может означать</b> {{.Meaning}}</p>
  {{if .Action}}<p><b>Что сделать</b> {{.Action}}</p>{{end}}
  {{if .Check}}<p class="check"><b>Как проверить результат</b> {{.Check}}</p>{{end}}
</article>
{{end}}{{else if eq .Digest.Kind "no_changes"}}
<section class="nochange" aria-labelledby="nochange-title">
  <h3 id="nochange-title">{{.Digest.Title}}</h3>
  <p>{{.Digest.Summary}}</p>
  <div class="nc-grid">
    <div><h4>Что измерено</h4><ul>{{range .Digest.Measured}}<li>{{.}}</li>{{end}}</ul></div>
    <div><h4>Не измерялись</h4><p>{{.Digest.NotMeasured}}</p></div>
  </div>
  <h4>Что проверить дальше</h4>
  <ol>{{range .Digest.NextSteps}}<li>{{.}}</li>{{end}}</ol>
</section>
{{end}}
<h2>Процессы с наибольшей средней загрузкой CPU</h2>
{{if .Top}}<div class="table-wrap"><table><thead><tr><th>Процесс</th><th>Средняя доля всех CPU</th><th>Максимум</th></tr></thead><tbody>{{range .Top}}<tr><td>{{.Name}}</td><td class="num">{{.Avg}} %</td><td class="num">{{.Max}} %</td></tr>{{end}}</tbody></table></div>{{if .Demo}}<p class="small">Имена процессов вымышлены: это демонстрационный пример, а не данные с вашего компьютера.</p>{{end}}{{else}}<p class="small">Топ процессов недоступен: снимки процессов не собирались или не хватило времени.</p>{{end}}
<h2>Измерения</h2>
{{if .Rows}}<div class="table-wrap"><table><thead><tr><th>Время</th><th>Фаза</th><th>CPU</th><th>Свободно RAM</th><th>Занято RAM</th><th>Commit</th><th>Диск, мс</th><th>Очередь</th><th>Топ-процесс</th></tr></thead><tbody>{{range .Rows}}<tr class="{{.Class}}"><td class="mono">{{.Time}}</td><td>{{.Phase}}</td><td class="num">{{.CPU}}</td><td class="num">{{.Available}}</td><td class="num">{{.Load}}</td><td class="num">{{.Commit}}</td><td class="num">{{.DiskMs}}</td><td class="num">{{.DiskQueue}}</td><td>{{.Top}}</td></tr>{{end}}</tbody></table></div>{{else}}<p>Нет измерений.</p>{{end}}
<h2>Что измерено и чего нет</h2>
<div class="nc-grid">
  <div><h4>Что измерено</h4><ul>{{range .Digest.Measured}}<li>{{.}}</li>{{end}}</ul></div>
  <div><h4>Не измерялись</h4><p>{{.Digest.NotMeasured}}</p></div>
</div>
<h2>Если торможение повторится</h2>
<ol class="next-steps">{{range .Digest.NextSteps}}<li>{{.}}</li>{{end}}</ol>
<h2>Ограничения</h2>
<ul>{{range .Limitations}}<li>{{.}}</li>{{end}}</ul>
<footer>Diagnorium Поймать торможение · локальный файл, без сети · не заключение; проверьте данные перед решениями.</footer>
</main></body></html>`,
	"/*{{REPORT_STYLE}}*/", reportstyle.MonitorCSS+watchReportCSS, 1)))
