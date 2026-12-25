package securityscan

import (
	"bytes"
	"html/template"
	"sort"
	"strconv"
	"strings"

	"github.com/martiyanov/diagnorium-go/internal/reportstyle"
)

type secItem struct {
	Title  string
	Detail string
}

type secIssue struct {
	Tag    string
	Title  string
	What   string
	Detail string
	Action string
	Items  []secItem
	More   string
}

type secKV struct {
	Label string
	Value string
}

type secView struct {
	Headline   string
	Lead       string
	Meta       string
	Counts     string
	Notes      []secIssue
	OKLine     string
	NotChecked []string
	Tech       []secKV
	Version    string
}

func secPlural(n int, one, few, many string) string {
	m10, m100 := n%10, n%100
	if m10 == 1 && m100 != 11 {
		return one
	}
	if m10 >= 2 && m10 <= 4 && (m100 < 12 || m100 > 14) {
		return few
	}
	return many
}

func secFnum(v float64) string {
	return strings.ReplaceAll(strconv.FormatFloat(v, 'f', 1, 64), ".", ",")
}

func secDate(s string) string {
	// 2026-12-23 -> 23.12.2026; leave unknown values as-is.
	if len(s) >= 10 && s[4] == '-' && s[7] == '-' {
		return s[8:10] + "." + s[5:7] + "." + s[0:4]
	}
	return s
}

func secState(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "running":
		return "работает"
	case "stopped":
		return "остановлена"
	case "start pending":
		return "запускается"
	case "stop pending":
		return "останавливается"
	case "paused":
		return "приостановлена"
	default:
		if strings.TrimSpace(s) == "" {
			return "состояние неизвестно"
		}
		return s
	}
}

func secServiceName(s Service) string {
	if strings.TrimSpace(s.DisplayName) != "" {
		return strings.TrimSpace(s.DisplayName)
	}
	return strings.TrimSpace(s.Name)
}

func secDriverName(d Driver) string {
	if strings.TrimSpace(d.DisplayName) != "" {
		return strings.TrimSpace(d.DisplayName)
	}
	return strings.TrimSpace(d.Name)
}

func secCertName(c Certificate) string {
	if strings.TrimSpace(c.Subject) != "" {
		return strings.TrimSpace(c.Subject)
	}
	return strings.TrimSpace(c.FriendlyName)
}

// familiarOutsideService suppresses the noise from expected Windows components
// installed under Program Files: Microsoft Edge, Defender, OpenSSH, etc. A
// truly unfamiliar service still reaches "что стоит проверить".
func familiarOutsideService(s Service) bool {
	p := strings.ToLower(strings.ReplaceAll(s.PathName, "/", `\`))
	for _, marker := range []string{
		`\microsoft\`, `\windows defender\`, `\openssh\`, `\windows media player\`,
	} {
		if strings.Contains(p, marker) {
			return true
		}
	}
	n := strings.ToLower(strings.TrimSpace(s.Name))
	return strings.HasPrefix(n, "microsoft") || strings.Contains(n, "defender") || strings.Contains(n, "openssh")
}

func buildSecView(r *Report) secView {
	v := secView{Version: "0.3.0"}
	if r.GeneratedAtLocal != "" {
		v.Meta = r.GeneratedAtLocal
		if r.DurationSec > 0 {
			v.Meta += " · " + secFnum(r.DurationSec) + " с"
		}
	}
	if r.Elevated {
		v.Meta += " · с правами администратора"
	} else {
		v.Meta += " · без прав администратора"
	}
	s := r.Summary
	knownOutside := 0
	var cnt []string
	cnt = append(cnt, strconv.Itoa(s.Services)+" "+secPlural(s.Services, "служба", "службы", "служб"))
	cnt = append(cnt, strconv.Itoa(s.Drivers)+" "+secPlural(s.Drivers, "драйвер", "драйвера", "драйверов"))
	cnt = append(cnt, strconv.Itoa(s.RootCertificates)+" "+secPlural(s.RootCertificates, "сертификат", "сертификата", "сертификатов"))
	cnt = append(cnt, strconv.Itoa(s.TCPListeners+s.TCPConnections+s.TCPOtherStates+s.UDPEndpoints)+" "+secPlural(s.TCPListeners+s.TCPConnections+s.TCPOtherStates+s.UDPEndpoints, "сетевая запись", "сетевые записи", "сетевых записей"))
	v.Counts = strings.Join(cnt, " · ")

	// Notes are facts worth a look, not accusations. Keep the list short.
	if s.ServicesOutsideWindows > 0 {
		var items []secItem
		for _, svc := range r.Services {
			if !outsideWindows(svc.PathName) {
				continue
			}
			if familiarOutsideService(svc) {
				knownOutside++
				continue
			}
			items = append(items, secItem{
				Title:  secServiceName(svc),
				Detail: strings.TrimSpace(svc.PathName) + " · " + secState(svc.State),
			})
		}
		sort.SliceStable(items, func(i, j int) bool { return strings.ToLower(items[i].Title) < strings.ToLower(items[j].Title) })
		more := ""
		if len(items) > 15 {
			more = "Показаны первые 15 из " + strconv.Itoa(len(items)) + "."
			items = items[:15]
		}
		if len(items) > 0 {
			v.Notes = append(v.Notes, secIssue{
				Tag:    "К сведению",
				Title:  strconv.Itoa(len(items)) + " " + secPlural(len(items), "служба запускается", "службы запускаются", "служб запускаются") + " не из папки Windows",
				What:   "Обычно это службы установленных программ — например, защитного ПО, браузера или средств удалённого доступа. Это не признак вируса, но эти программы стоит узнавать.",
				Action: "Посмотрите список ниже. Если какая-то служба вам незнакома, не отключайте её вслепую: проверьте название в интернете или покажите специалисту.",
				Items:  items, More: more,
			})
		}
	}
	if s.DriversOutsideWindows > 0 {
		var items []secItem
		for _, d := range r.Drivers {
			if !outsideWindows(d.PathName) {
				continue
			}
			items = append(items, secItem{Title: secDriverName(d), Detail: strings.TrimSpace(d.PathName) + " · " + secState(d.State)})
		}
		sort.SliceStable(items, func(i, j int) bool { return strings.ToLower(items[i].Title) < strings.ToLower(items[j].Title) })
		more := ""
		if len(items) > 15 {
			more = "Показаны первые 15 из " + strconv.Itoa(len(items)) + "."
			items = items[:15]
		}
		v.Notes = append(v.Notes, secIssue{
			Tag:    "К сведению",
			Title:  strconv.Itoa(s.DriversOutsideWindows) + " " + secPlural(s.DriversOutsideWindows, "драйвер загружается", "драйвера загружаются", "драйверов загружаются") + " не из папки Windows",
			What:   "Это может быть драйвер установленного оборудования или защитной программы. Проверьте, узнаёте ли вы эти устройства.",
			Action: "Если драйвер незнаком, не отключайте его без проверки: покажите список специалисту или проверьте подпись и издателя файла.",
			Items:  items, More: more,
		})
	}
	if s.LongLivedRootCertificates > 0 {
		var items []secItem
		for _, c := range r.Certificates {
			if len(c.NotAfter) >= 4 && c.NotAfter[:4] >= "2050" {
				items = append(items, secItem{Title: secCertName(c), Detail: "действует до " + secDate(c.NotAfter)})
			}
		}
		more := ""
		if len(items) > 10 {
			more = "Показаны первые 10 из " + strconv.Itoa(len(items)) + "."
			items = items[:10]
		}
		v.Notes = append(v.Notes, secIssue{
			Tag:    "К сведению",
			Title:  "Есть корневые сертификаты со сроком действия после 2050 года",
			What:   "Долгий срок сам по себе не означает перехват: так бывает у корпоративных и некоторых государственных сертификатов. Но такие сертификаты стоит узнавать.",
			Action: "Посмотрите список. Если сертификат вам незнаком, не удаляйте его вслепую — это может нарушить работу программ или сети. Покажите список специалисту.",
			Items:  items, More: more,
		})
	}

	// Gaps: things the scan did not establish. Concise and honest.
	if s.UnknownProcessPaths > 0 {
		v.NotChecked = append(v.NotChecked, "Для "+strconv.Itoa(s.UnknownProcessPaths)+" сетевых "+secPlural(s.UnknownProcessPaths, "записи", "записей", "записей")+" Windows не указала программу. Часто это из-за запуска без прав администратора — это не значит, что там что-то опасное.")
	}
	if !r.Elevated {
		v.NotChecked = append(v.NotChecked, "Проверка шла без прав администратора — часть путей и сетевых соединений могла быть не видна. Для более полной картины запустите её от имени администратора.")
	}
	incomplete := 0
	for _, m := range r.Modules {
		st := strings.ToLower(strings.TrimSpace(m.Status))
		if st == "ok" {
			continue
		}
		if st == "partial" {
			incomplete++
			v.NotChecked = append(v.NotChecked, "Проверка «"+m.Title+"» выполнена не полностью.")
			continue
		}
		incomplete++
		switch st {
		case "access_denied":
			v.NotChecked = append(v.NotChecked, "Проверка «"+m.Title+"»: нет доступа.")
		case "timeout":
			v.NotChecked = append(v.NotChecked, "Проверка «"+m.Title+"» не уложилась во время.")
		case "unavailable":
			v.NotChecked = append(v.NotChecked, "Проверка «"+m.Title+"»: данные недоступны.")
		default:
			v.NotChecked = append(v.NotChecked, "Проверка «"+m.Title+"» не выполнена.")
		}
	}
	v.NotChecked = append(v.NotChecked, "Это не антивирусная проверка: Diagnorium не ищет вирусы, не проверяет подписи файлов, антивирус, брандмауэр и настройки сети.")

	switch {
	case incomplete > 0 && len(v.Notes) > 0:
		v.Headline = "Проверка неполная"
		v.Lead = "Часть проверок не выполнена; найдено " + strconv.Itoa(len(v.Notes)) + " " + secPlural(len(v.Notes), "наблюдение", "наблюдения", "наблюдений") + " — что стоит проверить. Судить об отсутствии проблем по неполным данным нельзя."
	case incomplete > 0:
		v.Headline = "Проверка неполная"
		v.Lead = "Часть проверок не выполнена — судить об отсутствии проблем нельзя. Смотрите «Что не удалось выяснить»."
	case len(v.Notes) > 0:
		v.Headline = "Явных проблем не найдено"
		v.Lead = "Есть " + strconv.Itoa(len(v.Notes)) + " " + secPlural(len(v.Notes), "наблюдение", "наблюдения", "наблюдений") + " — что стоит проверить. Это не диагноз и не оценка опасности."
	default:
		v.Headline = "Явных проблем не найдено"
		v.Lead = "Проверки выполнены, замечаний нет. Это не антивирусная проверка."
	}

	var ok []string
	if s.Services > 0 {
		ok = append(ok, "службы — "+strconv.Itoa(s.Services))
	}
	if s.Drivers > 0 {
		ok = append(ok, "драйверы — "+strconv.Itoa(s.Drivers))
	}
	if s.RootCertificates > 0 {
		ok = append(ok, "корневые сертификаты — "+strconv.Itoa(s.RootCertificates))
	}
	if total := s.TCPListeners + s.TCPConnections + s.TCPOtherStates + s.UDPEndpoints; total > 0 {
		ok = append(ok, "сетевые записи — "+strconv.Itoa(total))
	}
	if incomplete == 0 && len(ok) > 0 {
		v.OKLine = "Проверено: " + strings.Join(ok, ", ") + "."
		if s.ServicesOutsideWindows == 0 {
			v.OKLine += " Служб вне папки Windows нет."
		} else if knownOutside > 0 {
			v.OKLine += " " + strconv.Itoa(knownOutside) + " " + secPlural(knownOutside, "служба работает", "службы работают", "служб работают") + " из Program Files — это штатные компоненты Microsoft и OpenSSH."
		}
		if s.DriversOutsideWindows == 0 {
			v.OKLine += " Драйверов вне папки Windows нет."
		}
		if s.LongLivedRootCertificates == 0 {
			v.OKLine += " Корневых сертификатов со сроком после 2050 года нет."
		}
	}

	v.Tech = append(v.Tech,
		secKV{"Службы", strconv.Itoa(s.Services) + " " + secPlural(s.Services, "запись", "записи", "записей") + "; работают — " + strconv.Itoa(s.RunningServices) + "; вне папки Windows — " + strconv.Itoa(s.ServicesOutsideWindows)},
		secKV{"Драйверы", strconv.Itoa(s.Drivers) + " " + secPlural(s.Drivers, "запись", "записи", "записей") + "; загружены — " + strconv.Itoa(s.RunningDrivers) + "; вне папки Windows — " + strconv.Itoa(s.DriversOutsideWindows)},
		secKV{"Корневые сертификаты", strconv.Itoa(s.RootCertificates) + " " + secPlural(s.RootCertificates, "запись", "записи", "записей") + "; уникальных — " + strconv.Itoa(s.UniqueRootCertificates)},
		secKV{"Сетевые записи", "слушателей — " + strconv.Itoa(s.TCPListeners) + ", установленных соединений — " + strconv.Itoa(s.TCPConnections) + ", UDP — " + strconv.Itoa(s.UDPEndpoints) + ", программа не определена — " + strconv.Itoa(s.UnknownProcessPaths)},
		secKV{"Права", func() string {
			if r.Elevated {
				return "с правами администратора"
			}
			return "без прав администратора"
		}()},
	)
	return v
}

func renderConcise(r *Report) ([]byte, error) {
	if r.Summary == (Summary{}) && (len(r.Services)+len(r.Drivers)+len(r.Certificates)+len(r.Endpoints) > 0) {
		Summarize(r)
	}
	v := buildSecView(r)
	var buf bytes.Buffer
	if err := template.Must(template.New("security-concise").Parse(secPageTemplate)).Execute(&buf, v); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

var secPageTemplate = strings.Replace(`<!doctype html>
<html lang="ru">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'; font-src data:; base-uri 'none'; form-action 'none'">
<title>Проверка служб и соединений — Diagnorium</title>
<style>
/*{{REPORT_STYLE}}*/
</style>
</head>
<body>
<div class="page">
<header class="top">
  <div class="brand"><i>D</i>Diagnorium</div>
  <div class="meta">Отчёт о службах и сети<br>{{.Meta}}</div>
</header>
<main>
<h1>{{.Headline}}</h1>
<p class="lead">{{.Lead}}</p>
<p class="passport">{{.Counts}}</p>

{{if .Notes}}
<section>
<h2>Что стоит проверить</h2>
{{range .Notes}}
<article class="issue">
  <p class="tag">{{.Tag}}</p>
  <h3>{{.Title}}</h3>
  <p>{{.What}}</p>
  {{if .Items}}<div class="items">{{range .Items}}<div class="item"><span class="name">{{.Title}}</span><span class="path">{{.Detail}}</span></div>{{end}}</div>{{end}}
  {{if .More}}<p class="detail">{{.More}}</p>{{end}}
  {{if .Action}}<div class="action"><b>Что сделать</b><p>{{.Action}}</p></div>{{end}}
</article>
{{end}}
</section>
{{end}}

{{if .OKLine}}
<section class="ok">
  <h2>Других проблем не обнаружено</h2>
  <p>{{.OKLine}}</p>
</section>
{{end}}

{{if .NotChecked}}
<section>
<h2>Что не удалось выяснить</h2>
<ul class="small">
{{range .NotChecked}}<li>{{.}}</li>{{end}}
</ul>
</section>
{{end}}

{{if .Tech}}
<details>
<summary>Подробности для специалиста</summary>
<table>
{{range .Tech}}<tr><td>{{.Label}}</td><td>{{.Value}}</td></tr>{{end}}
</table>
</details>
{{end}}

<footer>
Это снимок на момент проверки, а не оценка защищённости. Diagnorium только читает данные и ничего не меняет. В отчёте есть пути и сетевые адреса — не публикуйте его без необходимости. Версия {{.Version}}.
</footer>
</main>
</div>
</body>
</html>`,
	"/*{{REPORT_STYLE}}*/", reportstyle.ConciseCSS, 1)
