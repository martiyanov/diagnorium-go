package watch

import (
	"fmt"
	"html/template"
	"math"
	"strings"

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
	Summary      reportSummary
	Comparison   comparisonView
	Advice       []reportAdvice
	AdviceNote   string
	NoChanges    string
	Takeaway     string
	TakeawayKind string
	Top          []reportProcess
	Rows         []reportRow
	CPUPoints    string
	MemPoints    string
	HasCPU       bool
	HasMem       bool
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
	CPU      string
	Memory   string
	Commit   string
	Disk     string
	Pages    string
	DiskFree string
}

func (r reportData) hasData() bool { return len(r.Episode.Samples) > 0 }

// RenderHTML renders a standalone, script-free episode report. All process
// names and other text go through html/template; no external URLs or assets
// are referenced, so the file can be opened offline.
func RenderHTML(ep Episode) ([]byte, error) {
	d := buildReportData(ep)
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

func buildReportData(ep Episode) reportData {
	d := reportData{Episode: ep}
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

	// CPU, memory and disk summary.
	var cpuVals, availVals, loadVals, commitVals, diskVals, queueVals, pagesVals, freeVals []float64
	problemSet := map[string]bool{}
	for _, s := range ep.Samples {
		if v, ok := ptrVal(s.CPUPercent); ok {
			cpuVals = append(cpuVals, v)
		}
		if v, ok := ptrVal(s.MemoryAvailableMB); ok {
			availVals = append(availVals, v)
		}
		if v, ok := ptrVal(s.MemoryLoadPercent); ok {
			loadVals = append(loadVals, v)
		}
		if v, ok := ptrVal(s.CommitPercent); ok {
			commitVals = append(commitVals, v)
		}
		if v, ok := ptrVal(s.DiskLatencyMs); ok {
			diskVals = append(diskVals, v)
		}
		if v, ok := ptrVal(s.DiskQueue); ok {
			queueVals = append(queueVals, v)
		}
		if v, ok := ptrVal(s.PagesInputPerSec); ok {
			pagesVals = append(pagesVals, v)
		}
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
	if len(cpuVals) > 0 {
		d.HasCPU = true
		avg, max, _ := avgMax(cpuVals)
		highCount := 0
		for _, v := range cpuVals {
			if v >= 90 {
				highCount++
			}
		}
		d.Summary.CPU = trf("средняя %s %% · максимум %s %%", "average %s%% · maximum %s%%", fmtNum(avg, 1), fmtNum(max, 1))
		if highCount > 0 {
			d.Summary.CPU += trf(" · ≥90 %% в %d из %d замеров", " · ≥90%% in %d of %d samples", highCount, len(cpuVals))
		}
	}
	if len(availVals) > 0 || len(loadVals) > 0 {
		parts := []string{}
		if len(availVals) > 0 {
			parts = append(parts, trf("минимум свободно %s МБ", "minimum free %s MB", fmtNum(minVal(availVals), 0)))
		}
		if len(loadVals) > 0 {
			parts = append(parts, trf("максимум занято %s %%", "maximum in use %s%%", fmtNum(maxVal(loadVals), 1)))
		}
		d.Summary.Memory = strings.Join(parts, " · ")
	}
	if len(commitVals) > 0 {
		d.Summary.Commit = trf("максимум %s %% от лимита", "maximum %s%% of the limit", fmtNum(maxVal(commitVals), 1))
	}
	if len(diskVals) > 0 || len(queueVals) > 0 {
		parts := []string{}
		if len(diskVals) > 0 {
			parts = append(parts, trf("задержка до %s мс", "latency up to %s ms", fmtNum(maxVal(diskVals), 1)))
		}
		if len(queueVals) > 0 {
			parts = append(parts, trf("очередь до %s", "queue up to %s", fmtNum(maxVal(queueVals), 2)))
		}
		d.Summary.Disk = strings.Join(parts, " · ")
	}
	if len(pagesVals) > 0 {
		d.Summary.Pages = trf("до %s страниц/с", "up to %s pages/s", fmtNum(maxVal(pagesVals), 0))
	}
	if len(freeVals) > 0 {
		d.Summary.DiskFree = trf("минимум %s %% на системном диске", "minimum %s%% on the system drive", fmtNum(minVal(freeVals), 1))
	}

	// Descriptive three-window comparison (added in 1.5.3). This is a pure
	// summary of the saved samples; it does not change the JSON schema.
	cmp := SummarizeEpisode(ep)
	d.Comparison = comparisonView{Comparable: cmp.Comparable, Note: cmp.Reason}
	if cmp.Comparable {
		for _, m := range cmp.Metrics {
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
	d.Advice, d.NoChanges = episodeAdvice(ep, cmp)
	switch {
	case len(d.Advice) == 1:
		d.Takeaway = trf("В отчёте одно наблюдение. Начните с «%s»: ниже — что видно, что это может означать, что сделать и как проверить результат.", "The report has one observation. Start with “%s”: below are what is visible, what it may mean, what to do and how to check the result.", d.Advice[0].Title)
		d.TakeawayKind = "warn"
	case len(d.Advice) > 1:
		d.Takeaway = trf("В отчёте %d наблюдения. Начните с «%s»; остальные — ниже. Для каждого пункта есть основание, возможное значение, действие и способ проверки.", "The report has %d observations. Start with “%s”; the rest are below. Each item has a measured basis, possible meaning, action and verification.", len(d.Advice), d.Advice[0].Title)
		d.TakeawayKind = "warn"
	case d.NoChanges != "":
		d.Takeaway = d.NoChanges
		d.TakeawayKind = ""
	case !cmp.Comparable:
		d.Takeaway = tr("Сравнение около отметки не построено. Проверьте ограничения и замечания сбора; при необходимости запишите эпизод ещё раз.", "The comparison around the mark was not built. Check the limitations and collection issues; record the episode again if needed.")
		d.TakeawayKind = ""
	default:
		d.Takeaway = tr("Существенных изменений около отметки не найдено. Это не доказывает отсутствие проблемы: отметьте эпизод ещё раз в момент торможения.", "No notable changes around the mark were found. This does not prove there is no problem: mark the episode again when it slows down.")
	}
	if cmp.Comparable {
		d.AdviceNote = tr("Рекомендация появляется, только если изменение среднего около отметки к «ранее» достигает порога: CPU — 15 п.п., занятая RAM — 10 п.п., commit — 15 п.п., задержка диска — 10 мс, очередь диска — 1, обмен страниц — 500 стр/с; также учитывается высокая загрузка около отметки. Это наблюдения, а не диагноз.",
			"A recommendation appears only when the change in the average around the mark vs “earlier” reaches a threshold: CPU — 15 p.p., RAM in use — 10 p.p., commit — 15 p.p., disk latency — 10 ms, disk queue — 1, page swapping — 500 pages/s; a high level around the mark is also taken into account. These are observations, not a diagnosis.")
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

	// Rows for the measurement table.
	for _, s := range ep.Samples {
		row := reportRow{Time: s.Time.Local().Format("15:04:05")}
		if s.Time.After(ep.TriggeredAt) {
			row.Phase = tr("после", "after")
		} else {
			row.Phase = tr("до", "before")
		}
		row.CPU = optPercent(s.CPUPercent, 1)
		row.Available = optMB(s.MemoryAvailableMB)
		row.Load = optPercent(s.MemoryLoadPercent, 1)
		row.Commit = optPercent(s.CommitPercent, 1)
		row.DiskMs = optNum(s.DiskLatencyMs, 1)
		row.DiskQueue = optNum(s.DiskQueue, 2)
		if len(s.TopCPU) > 0 {
			row.Top = fmt.Sprintf("%s (%s %%)", s.TopCPU[0].Name, fmtNum(s.TopCPU[0].CPUPercent, 1))
		} else {
			row.Top = "—"
		}
		d.Rows = append(d.Rows, row)
	}
	d.CPUPoints = chartPoints(ep.Samples, func(s Sample) *float64 { return s.CPUPercent }, 100)
	d.MemPoints = chartPoints(ep.Samples, func(s Sample) *float64 { return s.MemoryLoadPercent }, 100)
	d.Limitations = []string{
		tr("Это запись измерений, а не диагноз: узкое место автоматически не определяется, рекомендаций по апгрейду нет.", "This is a record of measurements, not a diagnosis: no bottleneck is determined automatically and there are no upgrade recommendations."),
		tr("Нет GPU/FPS, температур и бенчмарков. Сравнение около отметки — средние и максимумы в окнах −60…−15 / −15…+15 / +15…+60 с; это не доказательство причины. При покрытии окна менее 80% сравнение не строится.", "No GPU/FPS, temperatures or benchmarks. The comparison around the mark is averages and maxima in the windows −60…−15 / −15…+15 / +15…+60 s; this is not proof of a cause. When a window's coverage is below 80%, the comparison is not built."),
		tr("CPU — средняя загрузка всех логических процессоров (кроме систем с более чем 64 логическими CPU); дисковые счётчики — агрегат _Total, а не отдельный системный накопитель.", "CPU is the average load of all logical processors (except systems with more than 64 logical CPUs); disk counters are the _Total aggregate, not an individual system drive."),
		tr("Недоступные значения обозначены «—» и не равны нулю; часть процессов недоступна без прав администратора. Данные только локально: наблюдение не отправляет их в сеть.", "Unavailable values are shown as “—” and are not zero; some processes are unavailable without administrator rights. Data stays local: Watch does not send it to the network."),
	}
	return d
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

func avgMax(v []float64) (avg, max float64, ok bool) {
	if len(v) == 0 {
		return 0, 0, false
	}
	max = v[0]
	for _, x := range v {
		avg += x
		if x > max {
			max = x
		}
	}
	return avg / float64(len(v)), max, true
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

func maxVal(v []float64) float64 {
	m := v[0]
	for _, x := range v[1:] {
		if x > m {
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

// chartPoints builds a compact SVG polyline for values in [0, maxVal].
// Unavailable samples are skipped, so the line has gaps rather than fake zeroes.
func chartPoints(samples []Sample, pick func(Sample) *float64, maxVal float64) string {
	if maxVal <= 0 {
		maxVal = 100
	}
	type point struct{ x, y float64 }
	pts := make([]point, 0, len(samples))
	for i, s := range samples {
		v, ok := ptrVal(pick(s))
		if !ok {
			continue
		}
		if v < 0 {
			v = 0
		}
		if v > maxVal {
			v = maxVal
		}
		x := 10.0
		if len(samples) > 1 {
			x += float64(i) * 580.0 / float64(len(samples)-1)
		}
		y := 8.0 + (1-v/maxVal)*84.0
		pts = append(pts, point{x, y})
	}
	if len(pts) == 0 {
		return ""
	}
	parts := make([]string, 0, len(pts))
	for _, p := range pts {
		parts = append(parts, fmt.Sprintf("%.1f,%.1f", p.x, p.y))
	}
	return strings.Join(parts, " ")
}

var reportTemplate = template.Must(template.New("watch-report").Parse(strings.Replace(`<!doctype html>
<html lang="ru">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Diagnorium Наблюдение — эпизод {{.Episode.ID}}</title>
<style>
/*{{REPORT_STYLE}}*/
.advice{border:1px solid var(--line);border-left:4px solid var(--accent);border-radius:4px;background:var(--surface);padding:12px 15px;margin:10px 0}
.advice h3{font-family:var(--sans);font-size:16px;line-height:1.3;font-weight:650;margin:0 0 6px;color:var(--ink)}
.advice p{margin:0 0 6px;font-size:14px}
.advice p:last-child{margin-bottom:0}
.advice b{font-family:var(--mono);font-size:10.5px;font-weight:500;letter-spacing:.05em;text-transform:uppercase;color:var(--accent)}
.advice p.check b{color:var(--muted)}
.advice-note{font-size:12.5px;color:var(--muted);margin:0 0 8px}
.advice-none{border:1px solid var(--line);border-left:4px solid var(--accent);border-radius:4px;background:var(--surface);padding:12px 15px;margin:10px 0;font-size:14px;color:var(--text)}
</style>
</head>
<body><main>
<header>
<div class="kicker">Diagnorium Наблюдение · запись эпизода</div>
<h1>Что происходило, когда стало тормозить</h1>
<div><span class="badge">ЭПИЗОД {{.Episode.ID}}</span><span class="status{{if not .Episode.Complete}} bad{{end}}">{{.Status}}</span></div>
<div class="meta"><span>Отметка: {{.When}}</span><span>До: {{.Episode.PreSeconds}} с · после: {{.Episode.PostSeconds}} с</span><span>{{.Coverage}}</span></div>
</header>
{{if .Problems}}<div class="note warn"><b>Замечания сбора:</b><ul>{{range .Problems}}<li>{{.}}</li>{{end}}</ul></div>{{end}}
<p>Локальная запись измерений до, во время и после вашей отметки. <b>Это не диагноз и не автоматический разбор узкого места.</b> Наблюдение 1.5.3 сохраняет факты и показывает, что изменилось около отметки; выводы о причине — отдельный этап.</p>
{{if .Takeaway}}<div class="note{{if eq .TakeawayKind "warn"}} warn{{end}}"><b>Главное:</b> {{.Takeaway}}{{if .Advice}} <span class="small">Отчёт — описание измерений, а не диагноз; проверьте результат после действия.</span>{{end}}</div>{{end}}
<h2>Коротко</h2>
<div class="grid">
<div class="card"><div class="label">Процессор</div><div class="value">{{if .Summary.CPU}}{{.Summary.CPU}}{{else}}—{{end}}</div><div class="sub">средняя/максимум загрузки всех логических CPU</div></div>
<div class="card"><div class="label">Память</div><div class="value">{{if .Summary.Memory}}{{.Summary.Memory}}{{else}}—{{end}}</div><div class="sub">физическая память; «занято» — по счётчику Windows</div></div>
<div class="card"><div class="label">Диск</div><div class="value">{{if .Summary.Disk}}{{.Summary.Disk}}{{else}}—{{end}}</div><div class="sub">агрегат _Total по дискам; задержка и очередь</div></div>
<div class="card"><div class="label">Commit / файл подкачки</div><div class="value">{{if .Summary.Commit}}{{.Summary.Commit}}{{else}}—{{end}}</div><div class="sub">{{if .Summary.Pages}}обмен страниц: {{.Summary.Pages}}{{else}}обмен страниц: —{{end}}</div></div>
<div class="card"><div class="label">Системный диск</div><div class="value">{{if .Summary.DiskFree}}{{.Summary.DiskFree}}{{else}}—{{end}}</div><div class="sub">свободное место, %</div></div>
</div>
{{if .HasCPU}}<div class="chart"><div class="cap">Загрузка CPU, %</div><svg viewBox="0 0 600 100" preserveAspectRatio="none" role="img" aria-label="График загрузки CPU"><line x1="10" y1="50" x2="590" y2="50" stroke="#cfd9d2" stroke-width="1"/><polyline fill="none" stroke="#125e52" stroke-width="2" points="{{.CPUPoints}}"/></svg></div>{{end}}
{{if .HasMem}}<div class="chart"><div class="cap">Занятая физическая память, %</div><svg viewBox="0 0 600 100" preserveAspectRatio="none" role="img" aria-label="График занятости памяти"><line x1="10" y1="50" x2="590" y2="50" stroke="#cfd9d2" stroke-width="1"/><polyline fill="none" stroke="#125e52" stroke-width="2" points="{{.MemPoints}}"/></svg></div>{{end}}
<h2>Что изменилось около отметки</h2>
{{if .Comparison.Comparable}}
<p class="small">Средние и максимумы в трёх окнах относительно вашей отметки: «ранее» — от −60 до −15 с, «около отметки» — от −15 до +15 с, «позже» — от +15 до +60 с. Отметка пользователя не обязательно совпадает с началом замедления. Это описание измерений, а не вывод о причине.</p>
<table><thead><tr><th>Показатель</th><th>Ранее<br>−60…−15 с</th><th>Около отметки<br>−15…+15 с</th><th>Позже<br>+15…+60 с</th><th>Изменение среднего<br>около отметки к «ранее»</th></tr></thead><tbody>{{range .Comparison.Rows}}<tr><td>{{.Label}}</td><td>{{.Earlier}}</td><td>{{.Around}}</td><td>{{.Later}}</td><td>{{.Change}}</td></tr>{{end}}</tbody></table>
<p class="small">«ср.» — среднее арифметическое валидных измерений в окне; «макс.» — максимум; n — число валидных измерений. Изменение — разница средних; знак «выше/ниже» означает только направление показателя. Причины замедления не установлены.</p>
{{else}}<div class="note"><b>Сравнение не сформировано.</b> {{.Comparison.Note}}</div>{{end}}
<h2>Что делать</h2>
{{if .AdviceNote}}<p class="advice-note">{{.AdviceNote}}</p>{{end}}
{{if .Advice}}{{range .Advice}}
<article class="advice">
  <h3>{{.Title}}</h3>
  <p><b>Что видно</b> {{.Observed}}</p>
  <p><b>Что это может означать</b> {{.Meaning}}</p>
  {{if .Action}}<p><b>Что сделать</b> {{.Action}}</p>{{end}}
  {{if .Check}}<p class="check"><b>Как проверить результат</b> {{.Check}}</p>{{end}}
</article>
{{end}}{{else if .NoChanges}}<div class="advice-none">{{.NoChanges}}</div>{{end}}
<h2>Процессы с наибольшей средней загрузкой CPU</h2>
{{if .Top}}<table><thead><tr><th>Процесс</th><th>Средняя доля всех CPU</th><th>Максимум</th></tr></thead><tbody>{{range .Top}}<tr><td>{{.Name}}</td><td class="num">{{.Avg}} %</td><td class="num">{{.Max}} %</td></tr>{{end}}</tbody></table>{{else}}<p class="small">Топ процессов недоступен: снимки процессов не собирались или не хватило времени.</p>{{end}}
<h2>Измерения</h2>
{{if .Rows}}<table><thead><tr><th>Время</th><th>Фаза</th><th>CPU</th><th>Свободно RAM</th><th>Занято RAM</th><th>Commit</th><th>Диск, мс</th><th>Очередь</th><th>Топ-процесс</th></tr></thead><tbody>{{range .Rows}}<tr class="{{if eq .Phase "после"}}after{{end}}"><td class="mono">{{.Time}}</td><td>{{.Phase}}</td><td class="num">{{.CPU}}</td><td class="num">{{.Available}}</td><td class="num">{{.Load}}</td><td class="num">{{.Commit}}</td><td class="num">{{.DiskMs}}</td><td class="num">{{.DiskQueue}}</td><td>{{.Top}}</td></tr>{{end}}</tbody></table>{{else}}<p>Нет измерений.</p>{{end}}
<h2>Ограничения</h2>
<ul>{{range .Limitations}}<li>{{.}}</li>{{end}}</ul>
<footer>Diagnorium Наблюдение · локальный файл, без сети · не заключение; проверьте данные перед решениями.</footer>
</main></body></html>`,
	"/*{{REPORT_STYLE}}*/", reportstyle.MonitorCSS, 1)))
