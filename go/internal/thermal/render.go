package thermal

import (
	"fmt"
	"html"
	"math"
	"strings"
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
	b.WriteString("<!doctype html><html lang=\"ru\"><head><meta charset=\"utf-8\"><meta name=\"viewport\" content=\"width=device-width, initial-scale=1\"><title>Тепловой тест — Diagnorium</title><style>")
	b.WriteString("body{margin:0;background:#f7f4ea;color:#20211e;font:16px/1.5 'Segoe UI',Arial,sans-serif}.page{max-width:980px;margin:0 auto;padding:28px 24px 40px}h1{font:400 34px Georgia,serif;margin:8px 0 4px}h2{font:400 23px Georgia,serif;margin:26px 0 10px}.meta{color:#6b6f62;font-size:13px}.mock{display:inline-block;background:#20211e;color:#d8f45b;padding:5px 9px;font:600 11px Consolas,monospace;letter-spacing:.08em;text-transform:uppercase;margin-bottom:12px}.verdict{border:1px solid #d8d3c1;border-left:6px solid #b7791f;background:#fffdf6;padding:16px 18px;margin:18px 0}.verdict.ok{border-left-color:#6a8f20}.verdict.bad{border-left-color:#a83420}.verdict.unknown{border-left-color:#6b6f62}.verdict h2{margin:0 0 5px;font-size:26px}.metrics{display:flex;flex-wrap:wrap;gap:10px;margin:14px 0}.metric{background:#fffdf6;border:1px solid #d8d3c1;padding:10px 13px;min-width:125px}.metric b{display:block;font-size:20px}.metric span{color:#565a4e;font-size:12px}.chart{background:#fffdf6;border:1px solid #d8d3c1;padding:8px;margin-top:12px;overflow-x:auto}ul{color:#3b3e34}.small{color:#6b6f62;font-size:13px}footer{margin-top:30px;border-top:1px solid #d8d3c1;padding-top:12px;color:#6b6f62;font-size:12px}@media print{body{background:#fff}.chart{break-inside:avoid}}</style></head><body><div class=\"page\">")
	b.WriteString(`<div class="meta">Diagnorium · тепловой профиль</div><h1>` + html.EscapeString(p.Title) + `</h1><div class="meta">`)
	if p.Mock {
		b.WriteString(`<span class="mock">MOCK-данные · это не измерение</span> `)
	}
	b.WriteString(html.EscapeString(kindLabel))
	if p.LimitC > 0 {
		b.WriteString(fmt.Sprintf(" · предел %s °C", formatNum(p.LimitC)))
	} else {
		b.WriteString(" · предел температуры неизвестен")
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
		metric("простой, °C", formatNum(a.IdleC))
	}
	metric("пик под нагрузкой, °C", formatNum(a.PeakC))
	metric("стабильно в конце нагрузки, °C", formatNum(a.SteadyC))
	metric("рост от простоя, °C", formatNum(a.DeltaC))
	metric("троттлинг", yesNo(a.ThrottleDetected))
	metric("точек в профиле", fmt.Sprintf("%d", len(p.Samples)))
	b.WriteString("</div>")
	b.WriteString(`<div class="chart">` + renderSVG(p, a) + `</div>`)
	if len(a.Caveats) > 0 {
		b.WriteString(`<h2>Что это значит</h2><ul>`)
		for _, c := range a.Caveats {
			b.WriteString(`<li>` + html.EscapeString(c) + `</li>`)
		}
		b.WriteString(`</ul>`)
	}
	b.WriteString(`<p class="small">График: температура (сверху) и загрузка (снизу) по точкам профиля. Для реального теста нужны одинаковые условия «до/после» и данные о мощности/частоте. Этот отчёт не является медицинским, юридическим или гарантийным заключением.</p>`)
	b.WriteString(`<footer>Diagnorium · тепловой профиль · локальный отчёт, никуда не отправляется автоматически</footer></div></body></html>`)
	return []byte(b.String())
}

func yesNo(v bool) string {
	if v {
		return "да"
	}
	return "нет"
}

func renderSVG(p Profile, a Analysis) string {
	const w, h = 920, 420
	const left, right, top, bottom = 56, 18, 24, 24
	plotW := w - left - right
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 %d %d" role="img" aria-label="График температуры и загрузки">`, w, h, w, h)
	b.WriteString(`<rect x="0" y="0" width="920" height="420" fill="#fffdf6"/>`)
	if len(p.Samples) == 0 {
		b.WriteString(`<text x="460" y="210" text-anchor="middle" fill="#6b6f62">Нет точек для графика</text></svg>`)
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
		fmt.Fprintf(&b, `<line x1="%d" y1="%.1f" x2="%d" y2="%.1f" stroke="#e4dfcf"/><text x="%d" y="%.1f" font-size="11" fill="#6b6f62" text-anchor="end">%.0f</text>`, left, yTemp(t), w-right, yTemp(t), left-7, yTemp(t)+4, t)
	}
	for _, t := range []float64{0, 50, 100} {
		fmt.Fprintf(&b, `<line x1="%d" y1="%.1f" x2="%d" y2="%.1f" stroke="#e4dfcf"/><text x="%d" y="%.1f" font-size="11" fill="#6b6f62" text-anchor="end">%.0f</text>`, left, yLoad(t), w-right, yLoad(t), left-7, yLoad(t)+4, t)
	}
	if p.LimitC > 0 {
		fmt.Fprintf(&b, `<line x1="%d" y1="%.1f" x2="%d" y2="%.1f" stroke="#a83420" stroke-dasharray="5 5"/><text x="%d" y="%.1f" font-size="11" fill="#a83420">предел %s °C</text>`, left, yTemp(p.LimitC), w-right, yTemp(p.LimitC), w-right-120, yTemp(p.LimitC)-6, formatNum(p.LimitC))
	}
	b.WriteString(`<text x="` + fmt.Sprint(left) + `" y="24" font-size="12" fill="#20211e">Температура, °C</text>`)
	b.WriteString(`<text x="` + fmt.Sprint(left) + `" y="` + fmt.Sprint(botY-10) + `" font-size="12" fill="#20211e">Загрузка, %</text>`)
	// temperature line
	b.WriteString(`<polyline fill="none" stroke="#a83420" stroke-width="2" points="`)
	for i, s := range p.Samples {
		fmt.Fprintf(&b, `%.1f,%.1f `, xOf(i), yTemp(s.TempC))
	}
	b.WriteString(`"/>`)
	// load line
	b.WriteString(`<polyline fill="none" stroke="#6a8f20" stroke-width="2" points="`)
	for i, s := range p.Samples {
		fmt.Fprintf(&b, `%.1f,%.1f `, xOf(i), yLoad(s.LoadPct))
	}
	b.WriteString(`"/>`)
	// phase boundaries
	lastPhase := ""
	for i, s := range p.Samples {
		if s.Phase != lastPhase {
			if i > 0 {
				fmt.Fprintf(&b, `<line x1="%.1f" y1="%d" x2="%.1f" y2="%d" stroke="#b8b3a2" stroke-dasharray="3 4"/>`, xOf(i), topY, xOf(i), botY+botH)
			}
			label := map[string]string{"idle": "простой", "load": "нагрузка", "cooldown": "остывание"}[s.Phase]
			if label != "" {
				fmt.Fprintf(&b, `<text x="%.1f" y="%d" font-size="11" fill="#565a4e">%s</text>`, xOf(i)+4, topY-4, label)
			}
			lastPhase = s.Phase
		}
	}
	fmt.Fprintf(&b, `<text x="%d" y="%d" font-size="11" fill="#6b6f62" text-anchor="end">%d с</text></svg>`, w-right, h-6, maxInt(0, n-1))
	_ = a
	return b.String()
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
