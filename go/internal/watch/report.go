package watch

import (
	"fmt"
	"html/template"
	"math"
	"sort"
	"strings"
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
	Episode     Episode
	When        string
	Status      string
	Coverage    string
	Summary     reportSummary
	Comparison  comparisonView
	Top         []reportProcess
	Rows        []reportRow
	CPUPoints   string
	MemPoints   string
	HasCPU      bool
	HasMem      bool
	Limitations []string
	Problems    []string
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
	var b strings.Builder
	if err := reportTemplate.Execute(&b, d); err != nil {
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
	d.When = ep.TriggeredAt.Local().Format("02.01.2006 15:04:05")
	d.Status = "Запись полная"
	if !ep.Complete {
		d.Status = "Запись неполная"
	}
	if ep.Note != "" {
		d.Status += " · " + ep.Note
	}
	if len(ep.Samples) > 0 {
		first, last := ep.Samples[0].Time, ep.Samples[len(ep.Samples)-1].Time
		span := last.Sub(first).Seconds()
		d.Coverage = fmt.Sprintf("измерений: %d · покрытие ≈ %s с · интервал %s с",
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
		d.Summary.CPU = fmt.Sprintf("средняя %s %% · максимум %s %%", fmtNum(avg, 1), fmtNum(max, 1))
		if highCount > 0 {
			d.Summary.CPU += fmt.Sprintf(" · ≥90 %% в %d из %d замеров", highCount, len(cpuVals))
		}
	}
	if len(availVals) > 0 || len(loadVals) > 0 {
		parts := []string{}
		if len(availVals) > 0 {
			parts = append(parts, "минимум свободно "+fmtNum(minVal(availVals), 0)+" МБ")
		}
		if len(loadVals) > 0 {
			parts = append(parts, "максимум занято "+fmtNum(maxVal(loadVals), 1)+" %")
		}
		d.Summary.Memory = strings.Join(parts, " · ")
	}
	if len(commitVals) > 0 {
		d.Summary.Commit = "максимум " + fmtNum(maxVal(commitVals), 1) + " % от лимита"
	}
	if len(diskVals) > 0 || len(queueVals) > 0 {
		parts := []string{}
		if len(diskVals) > 0 {
			parts = append(parts, "задержка до "+fmtNum(maxVal(diskVals), 1)+" мс")
		}
		if len(queueVals) > 0 {
			parts = append(parts, "очередь до "+fmtNum(maxVal(queueVals), 2))
		}
		d.Summary.Disk = strings.Join(parts, " · ")
	}
	if len(pagesVals) > 0 {
		d.Summary.Pages = "до " + fmtNum(maxVal(pagesVals), 0) + " страниц/с"
	}
	if len(freeVals) > 0 {
		d.Summary.DiskFree = "минимум " + fmtNum(minVal(freeVals), 1) + " % на системном диске"
	}

	// Descriptive three-window comparison (added in 0.4.2). This is a pure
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

	// Aggregate top processes across samples by image name. This is descriptive:
	// a process share is a measured fact, not an upgrade recommendation.
	type agg struct {
		name    string
		sum     float64
		max     float64
		present int
	}
	byName := map[string]*agg{}
	for _, s := range ep.Samples {
		for _, p := range s.TopCPU {
			key := strings.ToLower(p.Name)
			a := byName[key]
			if a == nil {
				a = &agg{name: p.Name}
				byName[key] = a
			}
			a.sum += p.CPUPercent
			if p.CPUPercent > a.max {
				a.max = p.CPUPercent
			}
			a.present++
		}
	}
	procList := make([]*agg, 0, len(byName))
	for _, a := range byName {
		procList = append(procList, a)
	}
	sort.SliceStable(procList, func(i, j int) bool {
		if procList[i].sum != procList[j].sum {
			return procList[i].sum > procList[j].sum
		}
		return procList[i].name < procList[j].name
	})
	for i, a := range procList {
		if i >= 5 {
			break
		}
		avg := a.sum / float64(len(ep.Samples))
		d.Top = append(d.Top, reportProcess{
			Name: a.name, Avg: fmtNum(avg, 1), Max: fmtNum(a.max, 1),
			Picked: fmt.Sprintf("%.1f %% в среднем по эпизоду", avg),
		})
	}

	// Rows for the measurement table.
	for _, s := range ep.Samples {
		row := reportRow{Time: s.Time.Local().Format("15:04:05")}
		if s.Time.After(ep.TriggeredAt) {
			row.Phase = "после"
		} else {
			row.Phase = "до"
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
		"Это запись измерений, а не диагноз. Watch MVP 0.1 не определяет узкое место автоматически и не даёт рекомендаций по апгрейду — это следующий этап.",
		"Нет GPU/FPS, температур и бенчмарков; «узкое место» по одному эпизоду не назначается.",
		"Сравнение «около отметки» — средние и максимумы в окнах −60…−15 с, −15…+15 с и +15…+60 с; это не доказательство причины. При покрытии окна менее 80% сравнение не строится.",
		"CPU — средняя загрузка всех логических процессоров, кроме систем с более чем 64 логическими CPU (GetSystemTimes ограничен группой процессоров). Дисковые счётчики — агрегат _Total по всем физическим дискам, а не отдельно системный накопитель.",
		"Недоступные значения обозначены «—» и не равны нулю. Часть системных процессов может быть недоступна без прав администратора; Watch не запрашивает повышение прав.",
		"Данные сохранены только на этом компьютере. Watch не отправляет ничего в сеть; отчёт можно передать вручную.",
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
	return "ср. " + fmtNum(w.Mean, digits) + suffix +
		" · макс. " + fmtNum(w.Max, digits) + suffix +
		" · n=" + fmt.Sprintf("%d", w.Count)
}

func fmtAroundChange(m MetricComparison) string {
	if m.AroundChange == nil {
		return "—"
	}
	v := *m.AroundChange
	unit := m.Unit
	if unit == "%" {
		unit = "п.п."
	} else if unit == "" {
		unit = "ед."
	}
	// Treat differences below half of the displayed precision as "no change".
	threshold := 0.5 * math.Pow10(-m.Digits)
	if math.Abs(v) < threshold {
		return "без изменений"
	}
	dir := "выше"
	if v < 0 {
		dir = "ниже"
		v = -v
	}
	return dir + " на " + fmtNum(v, m.Digits) + " " + unit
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
		return fmtNum(v, 0) + " МБ"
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

var reportTemplate = template.Must(template.New("watch-report").Parse(`<!doctype html>
<html lang="ru">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Diagnorium Watch — эпизод {{.Episode.ID}}</title>
<style>
:root{--paper:#F7F4EA;--ink:#20211E;--muted:#64655f;--line:#d9d5c8;--lime:#D8F45B;--card:#fffdf6;--red:#b42318}
*{box-sizing:border-box}body{margin:0;background:var(--paper);color:var(--ink);font:15px/1.5 -apple-system,BlinkMacSystemFont,"Segoe UI",Arial,sans-serif}
main{max-width:980px;margin:0 auto;padding:36px 22px 60px}
header{border-bottom:2px solid var(--ink);padding-bottom:18px;margin-bottom:22px}
.kicker{font:700 11px/1.2 ui-monospace,SFMono-Regular,Consolas,monospace;letter-spacing:.08em;text-transform:uppercase;color:var(--muted)}
h1{font-size:32px;line-height:1.15;margin:8px 0 8px}h2{font-size:18px;margin:26px 0 10px}
.badge{display:inline-block;background:var(--lime);border:1px solid var(--ink);padding:3px 8px;font:600 12px/1.3 ui-monospace,Consolas,monospace}
.status{display:inline-block;margin-left:8px;font-size:13px;color:var(--muted)}.bad{color:var(--red)}
.meta{display:flex;gap:18px;flex-wrap:wrap;margin-top:12px;color:var(--muted);font-size:13px}
.grid{display:grid;grid-template-columns:repeat(auto-fit,minmax(200px,1fr));gap:10px}
.card{border:1px solid var(--line);background:var(--card);padding:12px 14px}
.card .label{font:700 10px/1.2 ui-monospace,Consolas,monospace;letter-spacing:.06em;text-transform:uppercase;color:var(--muted);margin-bottom:5px}
.card .value{font-size:18px;font-weight:650;line-height:1.25}.card .sub{font-size:12px;color:var(--muted);margin-top:3px}
.chart{border:1px solid var(--line);background:var(--card);padding:10px 12px;margin-top:8px}
.chart svg{width:100%;height:100px;display:block}.chart .cap{font-size:12px;color:var(--muted);margin-bottom:4px}
table{border-collapse:collapse;width:100%;font-size:13px;background:var(--card)}th,td{border-bottom:1px solid var(--line);padding:6px 7px;text-align:left;vertical-align:top}
th{font-size:11px;text-transform:uppercase;letter-spacing:.04em;color:var(--muted);font-weight:700}td.num{font-variant-numeric:tabular-nums;white-space:nowrap}
tr.after td:first-child{border-left:3px solid var(--lime);padding-left:5px;font-weight:600}
.note{border-left:4px solid var(--lime);background:#fffbe7;padding:12px 14px;margin:16px 0;font-size:14px}
ul{margin:6px 0;padding-left:20px}li{margin:4px 0}.small{font-size:12px;color:var(--muted)}
.mono{font-family:ui-monospace,SFMono-Regular,Consolas,monospace}footer{margin-top:30px;border-top:1px solid var(--line);padding-top:14px;font-size:12px;color:var(--muted)}
@media print{body{background:#fff}main{max-width:none}.card,.chart,table{break-inside:avoid}}
</style>
</head>
<body><main>
<header>
<div class="kicker">Diagnorium Watch · запись эпизода</div>
<h1>Что происходило, когда стало тормозить</h1>
<div><span class="badge">ЭПИЗОД {{.Episode.ID}}</span><span class="status{{if not .Episode.Complete}} bad{{end}}">{{.Status}}</span></div>
<div class="meta"><span>Отметка: {{.When}}</span><span>До: {{.Episode.PreSeconds}} с · после: {{.Episode.PostSeconds}} с</span><span>{{.Coverage}}</span></div>
</header>
{{if .Problems}}<div class="note"><b>Замечания сбора:</b><ul>{{range .Problems}}<li>{{.}}</li>{{end}}</ul></div>{{end}}
<p>Это локальная запись измерений: она показывает, что происходило в системе до, во время и после вашей отметки. <b>Это не диагноз и не автоматический разбор узкого места.</b> Watch 0.4.2 сохраняет факты и показывает, что изменилось около отметки; выводы о причине и рекомендации — отдельный этап.</p>
<h2>Коротко</h2>
<div class="grid">
<div class="card"><div class="label">Процессор</div><div class="value">{{if .Summary.CPU}}{{.Summary.CPU}}{{else}}—{{end}}</div><div class="sub">средняя/максимум загрузки всех логических CPU</div></div>
<div class="card"><div class="label">Память</div><div class="value">{{if .Summary.Memory}}{{.Summary.Memory}}{{else}}—{{end}}</div><div class="sub">физическая память; «занято» — по счётчику Windows</div></div>
<div class="card"><div class="label">Диск</div><div class="value">{{if .Summary.Disk}}{{.Summary.Disk}}{{else}}—{{end}}</div><div class="sub">агрегат _Total по дискам; задержка и очередь</div></div>
<div class="card"><div class="label">Commit / файл подкачки</div><div class="value">{{if .Summary.Commit}}{{.Summary.Commit}}{{else}}—{{end}}</div><div class="sub">{{if .Summary.Pages}}обмен страниц: {{.Summary.Pages}}{{else}}обмен страниц: —{{end}}</div></div>
<div class="card"><div class="label">Системный диск</div><div class="value">{{if .Summary.DiskFree}}{{.Summary.DiskFree}}{{else}}—{{end}}</div><div class="sub">свободное место, %</div></div>
</div>
{{if .HasCPU}}<div class="chart"><div class="cap">Загрузка CPU, %</div><svg viewBox="0 0 600 100" preserveAspectRatio="none" role="img" aria-label="График загрузки CPU"><line x1="10" y1="50" x2="590" y2="50" stroke="#d9d5c8" stroke-width="1"/><polyline fill="none" stroke="#20211E" stroke-width="2" points="{{.CPUPoints}}"/></svg></div>{{end}}
{{if .HasMem}}<div class="chart"><div class="cap">Занятая физическая память, %</div><svg viewBox="0 0 600 100" preserveAspectRatio="none" role="img" aria-label="График занятости памяти"><line x1="10" y1="50" x2="590" y2="50" stroke="#d9d5c8" stroke-width="1"/><polyline fill="none" stroke="#20211E" stroke-width="2" points="{{.MemPoints}}"/></svg></div>{{end}}
<h2>Что изменилось около отметки</h2>
{{if .Comparison.Comparable}}
<p class="small">Средние и максимумы в трёх окнах относительно вашей отметки: «ранее» — от −60 до −15 с, «около отметки» — от −15 до +15 с, «позже» — от +15 до +60 с. Отметка пользователя не обязательно совпадает с началом замедления. Это описание измерений, а не вывод о причине.</p>
<table><thead><tr><th>Показатель</th><th>Ранее<br>−60…−15 с</th><th>Около отметки<br>−15…+15 с</th><th>Позже<br>+15…+60 с</th><th>Изменение среднего<br>около отметки к «ранее»</th></tr></thead><tbody>{{range .Comparison.Rows}}<tr><td>{{.Label}}</td><td>{{.Earlier}}</td><td>{{.Around}}</td><td>{{.Later}}</td><td>{{.Change}}</td></tr>{{end}}</tbody></table>
<p class="small">«ср.» — среднее арифметическое валидных измерений в окне; «макс.» — максимум; n — число валидных измерений. Изменение — разница средних; знак «выше/ниже» означает только направление показателя. Причины замедления не установлены.</p>
{{else}}<div class="note"><b>Сравнение не сформировано.</b> {{.Comparison.Note}}</div>{{end}}
<h2>Процессы с наибольшей средней загрузкой CPU</h2>
{{if .Top}}<table><thead><tr><th>Процесс</th><th>Средняя доля всех CPU</th><th>Максимум</th></tr></thead><tbody>{{range .Top}}<tr><td>{{.Name}}</td><td class="num">{{.Avg}} %</td><td class="num">{{.Max}} %</td></tr>{{end}}</tbody></table>{{else}}<p class="small">Топ процессов недоступен: снимки процессов не собирались или не хватило времени.</p>{{end}}
<h2>Измерения</h2>
{{if .Rows}}<table><thead><tr><th>Время</th><th>Фаза</th><th>CPU</th><th>Свободно RAM</th><th>Занято RAM</th><th>Commit</th><th>Диск, мс</th><th>Очередь</th><th>Топ-процесс</th></tr></thead><tbody>{{range .Rows}}<tr class="{{if eq .Phase "после"}}after{{end}}"><td class="mono">{{.Time}}</td><td>{{.Phase}}</td><td class="num">{{.CPU}}</td><td class="num">{{.Available}}</td><td class="num">{{.Load}}</td><td class="num">{{.Commit}}</td><td class="num">{{.DiskMs}}</td><td class="num">{{.DiskQueue}}</td><td>{{.Top}}</td></tr>{{end}}</tbody></table>{{else}}<p>Нет измерений.</p>{{end}}
<h2>Ограничения</h2>
<ul>{{range .Limitations}}<li>{{.}}</li>{{end}}</ul>
<footer>Diagnorium Watch MVP 0.1 · локальный файл, без сетевых запросов · не является медицинским, юридическим или сервисным заключением. Проверьте данные перед решениями об апгрейде или ремонте.</footer>
</main></body></html>
`))
