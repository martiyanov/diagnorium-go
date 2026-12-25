package thermal

import (
	"fmt"
	"html"
	"math"
	"strings"

	"github.com/martiyanov/diagnorium-go/internal/applang"
	"github.com/martiyanov/diagnorium-go/internal/reportstyle"
)

// RenderHTML builds a standalone report with an inline SVG temperature/load
// graph. No external resources are loaded.
func RenderHTML(p Profile, a Analysis) []byte {
	var b strings.Builder
	kindLabel := "CPU"
	if strings.EqualFold(p.Kind, "gpu") {
		kindLabel = "GPU"
	}
	verdictClass := "watch"
	switch a.Verdict {
	case OK:
		verdictClass = "ok"
	case Overheat:
		verdictClass = "bad"
	case Insufficient:
		verdictClass = "unknown"
	}
	lang := "ru"
	if applang.IsEN() {
		lang = "en"
	}
	b.WriteString("<!doctype html><html lang=\"" + lang + "\"><head><meta charset=\"utf-8\"><meta name=\"viewport\" content=\"width=device-width, initial-scale=1\"><title>" + tr("Тепловой тест — Diagnorium", "Thermal test — Diagnorium") + "</title><style>")
	b.WriteString(reportstyle.Tokens)
	b.WriteString(thermalCSS)
	b.WriteString("</style></head><body><div class=\"page\">")
	b.WriteString(`<div class="meta">` + tr("Diagnorium · тепловой профиль", "Diagnorium · thermal profile") + `</div><h1>` + html.EscapeString(p.Title) + `</h1><div class="meta">`)
	if p.Mock {
		b.WriteString(`<span class="mock">` + tr("MOCK-данные · это не измерение", "MOCK data · not a measurement") + `</span> `)
	}
	b.WriteString(html.EscapeString(kindLabel))
	if p.LimitC > 0 {
		b.WriteString(tr(" · предел ", " · limit ") + formatNum(p.LimitC) + " °C")
	} else {
		b.WriteString(tr(" · предел температуры неизвестен", " · temperature limit unknown"))
	}
	b.WriteString("</div>")
	b.WriteString(`<div class="verdict ` + verdictClass + `"><h2>` + html.EscapeString(a.Headline) + `</h2>`)
	if a.Reason != "" {
		b.WriteString(`<div>` + html.EscapeString(a.Reason) + `</div>`)
	}
	b.WriteString(`</div><div class="metrics">`)
	metric := func(label, value string) {
		b.WriteString(`<div class="metric"><b>` + html.EscapeString(value) + `</b><span>` + html.EscapeString(label) + `</span></div>`)
	}
	if a.IdleC > 0 {
		metric(tr("простой, °C", "idle, °C"), formatNum(a.IdleC))
	}
	metric(tr("пик под нагрузкой, °C", "peak under load, °C"), formatNum(a.PeakC))
	metric(tr("стабильно в конце нагрузки, °C", "steady at the end of load, °C"), formatNum(a.SteadyC))
	metric(tr("рост от простоя, °C", "rise from idle, °C"), formatNum(a.DeltaC))
	metric(tr("троттлинг", "throttling"), yesNo(a.ThrottleDetected))
	metric(tr("точек в профиле", "profile points"), fmt.Sprintf("%d", len(p.Samples)))
	b.WriteString("</div>")
	b.WriteString(`<div class="chart">` + renderSVG(p, a) + `</div>`)
	if len(a.Caveats) > 0 {
		b.WriteString(`<h2>` + tr("Что это значит", "What this means") + `</h2><ul>`)
		for _, c := range a.Caveats {
			b.WriteString(`<li>` + html.EscapeString(c) + `</li>`)
		}
		b.WriteString(`</ul>`)
	}
	b.WriteString(`<p class="small">` + tr("График: температура (сверху) и загрузка (снизу) по точкам профиля. Для реального теста нужны одинаковые условия «до/после» и данные о мощности/частоте. Этот отчёт не является медицинским, юридическим или гарантийным заключением.", "Chart: temperature (top) and load (bottom) over the profile points. A real test needs identical before/after conditions and power/frequency data. This report is not a medical, legal or warranty conclusion.") + `</p>`)
	b.WriteString(`<footer>` + tr("Diagnorium · тепловой профиль · локальный отчёт, никуда не отправляется автоматически", "Diagnorium · thermal profile · local report, not sent anywhere automatically") + `</footer></div></body></html>`)
	return []byte(b.String())
}

const thermalCSS = `
*{box-sizing:border-box}
html{min-height:100%}
body{margin:0;background:var(--bg);color:var(--text);font-family:var(--sans);font-size:16px;line-height:1.55;-webkit-font-smoothing:antialiased}
body::before{content:"";display:block;height:4px;background:var(--accent)}
a{color:var(--accent)}
:focus-visible{outline:2px solid var(--ink);outline-offset:3px}
.page{max-width:980px;margin:0 auto;padding:30px 24px 44px}
h1{font-family:var(--sans);font-weight:700;font-size:34px;line-height:1.1;letter-spacing:-.03em;margin:8px 0 4px;color:var(--ink)}
h2{font-family:var(--sans);font-weight:650;font-size:23px;line-height:1.15;letter-spacing:-.02em;margin:26px 0 10px;color:var(--ink)}
.meta{color:var(--muted);font-family:var(--mono);font-size:11px;letter-spacing:.02em}
.mock{display:inline-block;background:var(--dark);color:#fff;padding:5px 9px;font-family:var(--mono);font-size:11px;font-weight:500;letter-spacing:.08em;text-transform:uppercase;margin-bottom:12px}
.verdict{border:1px solid var(--line);border-left:4px solid var(--amber);border-radius:4px;background:var(--surface);padding:16px 18px;margin:18px 0}
.verdict.ok{border-left-color:var(--accent)}
.verdict.bad{border-left-color:var(--signal)}
.verdict.unknown{border-left-color:var(--line-strong)}
.verdict h2{margin:0 0 5px;font-size:25px}
.metrics{display:flex;flex-wrap:wrap;gap:10px;margin:14px 0}
.metric{background:var(--surface);border:1px solid var(--line);border-radius:4px;padding:11px 13px;min-width:125px}
.metric b{display:block;font-family:var(--mono);font-size:19px;font-weight:500;color:var(--ink)}
.metric span{color:var(--muted);font-size:11.5px}
.chart{background:var(--surface);border:1px solid var(--line);border-radius:4px;padding:8px;margin-top:12px;overflow-x:auto}
ul{color:var(--text)}
.small{color:var(--muted);font-size:12.5px}
footer{margin-top:30px;border-top:1px solid var(--line);padding-top:12px;color:var(--muted);font-size:12px}
@media print{body{background:#fff}.chart{break-inside:avoid}}
`

func yesNo(v bool) string {
	if v {
		return tr("да", "yes")
	}
	return tr("нет", "no")
}

func renderSVG(p Profile, a Analysis) string {
	const w, h = 920, 420
	const left, right, top, bottom = 56, 18, 24, 24
	plotW := w - left - right
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 %d %d" role="img" aria-label="%s">`, w, h, w, h, tr("График температуры и загрузки", "Temperature and load chart"))
	b.WriteString(`<rect x="0" y="0" width="920" height="420" fill="#ffffff"/>`)
	if len(p.Samples) == 0 {
		b.WriteString(`<text x="460" y="210" text-anchor="middle" fill="#52635a">` + tr("Нет точек для графика", "No points for the chart") + `</text></svg>`)
		return b.String()
	}
	// top panel: temperature
	topY, topH := top+22, 185
	botY, botH := 270, 105
	n := len(p.Samples)
	maxTemp := 110.0
	for _, s := range p.Samples {
		if s.TempC > maxTemp {
			maxTemp = math.Ceil(s.TempC/10) * 10
		}
	}
	xOf := func(i int) float64 {
		if n <= 1 {
			return float64(left)
		}
		return float64(left) + float64(i)*float64(plotW)/float64(n-1)
	}
	yTemp := func(t float64) float64 { return float64(topY+topH) - t/maxTemp*float64(topH) }
	yLoad := func(v float64) float64 { return float64(botY+botH) - v/100*float64(botH) }
	// grid + labels
	for _, t := range []float64{0, 25, 50, 75, 100} {
		if t > maxTemp {
			continue
		}
		fmt.Fprintf(&b, `<line x1="%d" y1="%.1f" x2="%d" y2="%.1f" stroke="#cfd9d2"/><text x="%d" y="%.1f" font-size="11" fill="#52635a" text-anchor="end">%.0f</text>`, left, yTemp(t), w-right, yTemp(t), left-7, yTemp(t)+4, t)
	}
	for _, t := range []float64{0, 50, 100} {
		fmt.Fprintf(&b, `<line x1="%d" y1="%.1f" x2="%d" y2="%.1f" stroke="#cfd9d2"/><text x="%d" y="%.1f" font-size="11" fill="#52635a" text-anchor="end">%.0f</text>`, left, yLoad(t), w-right, yLoad(t), left-7, yLoad(t)+4, t)
	}
	if p.LimitC > 0 {
		fmt.Fprintf(&b, `<line x1="%d" y1="%.1f" x2="%d" y2="%.1f" stroke="#be3e2b" stroke-dasharray="5 5"/><text x="%d" y="%.1f" font-size="11" fill="#be3e2b">%s %s °C</text>`, left, yTemp(p.LimitC), w-right, yTemp(p.LimitC), w-right-120, yTemp(p.LimitC)-6, tr("предел", "limit"), formatNum(p.LimitC))
	}
	b.WriteString(`<text x="` + fmt.Sprint(left) + `" y="24" font-size="12" fill="#13211c">` + tr("Температура, °C", "Temperature, °C") + `</text>`)
	b.WriteString(`<text x="` + fmt.Sprint(left) + `" y="` + fmt.Sprint(botY-10) + `" font-size="12" fill="#13211c">` + tr("Загрузка, %", "Load, %") + `</text>`)
	// temperature line
	b.WriteString(`<polyline fill="none" stroke="#e26038" stroke-width="2" points="`)
	for i, s := range p.Samples {
		fmt.Fprintf(&b, `%.1f,%.1f `, xOf(i), yTemp(s.TempC))
	}
	b.WriteString(`"/>`)
	// load line
	b.WriteString(`<polyline fill="none" stroke="#125e52" stroke-width="2" points="`)
	for i, s := range p.Samples {
		fmt.Fprintf(&b, `%.1f,%.1f `, xOf(i), yLoad(s.LoadPct))
	}
	b.WriteString(`"/>`)
	// phase boundaries
	lastPhase := ""
	for i, s := range p.Samples {
		if s.Phase != lastPhase {
			if i > 0 {
				fmt.Fprintf(&b, `<line x1="%.1f" y1="%d" x2="%.1f" y2="%d" stroke="#9fb0a6" stroke-dasharray="3 4"/>`, xOf(i), topY, xOf(i), botY+botH)
			}
			label := map[string]string{"idle": tr("простой", "idle"), "load": tr("нагрузка", "load"), "cooldown": tr("остывание", "cooldown")}[s.Phase]
			if label != "" {
				fmt.Fprintf(&b, `<text x="%.1f" y="%d" font-size="11" fill="#52635a">%s</text>`, xOf(i)+4, topY-4, label)
			}
			lastPhase = s.Phase
		}
	}
	fmt.Fprintf(&b, `<text x="%d" y="%d" font-size="11" fill="#52635a" text-anchor="end">%d%s</text></svg>`, w-right, h-6, maxInt(0, n-1), tr(" с", " s"))
	_ = a
	return b.String()
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
