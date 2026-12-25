package securityscan

import (
	"bytes"
	"html/template"
	"sort"
	"strconv"
	"strings"

	"github.com/martiyanov/diagnorium-go/internal/applang"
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
	// Check is the "how to verify" half of the finding: what to look at and
	// what a repeat check should show. It never declares a program malicious.
	Check string
	Items []secItem
	More  string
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
	s := strconv.FormatFloat(v, 'f', 1, 64)
	if applang.IsEN() {
		return s
	}
	return strings.ReplaceAll(s, ".", ",")
}

func secDate(s string) string {
	// 2026-12-23 -> 23.12.2026 in RU; ISO in EN. Leave unknown values as-is.
	if len(s) >= 10 && s[4] == '-' && s[7] == '-' {
		if applang.IsEN() {
			return s[:10]
		}
		return s[8:10] + "." + s[5:7] + "." + s[0:4]
	}
	return s
}

func secState(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "running":
		return tr("работает", "running")
	case "stopped":
		return tr("остановлена", "stopped")
	case "start pending":
		return tr("запускается", "starting")
	case "stop pending":
		return tr("останавливается", "stopping")
	case "paused":
		return tr("приостановлена", "paused")
	default:
		if strings.TrimSpace(s) == "" {
			return tr("состояние неизвестно", "state unknown")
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
			v.Meta += " · " + secFnum(r.DurationSec) + tr(" с", " s")
		}
	}
	if r.Elevated {
		v.Meta += tr(" · с правами администратора", " · with administrator rights")
	} else {
		v.Meta += tr(" · без прав администратора", " · without administrator rights")
	}
	s := r.Summary
	knownOutside := 0
	var cnt []string
	cnt = append(cnt, strconv.Itoa(s.Services)+" "+secCount(s.Services, "служба", "службы", "служб", "service", "services"))
	cnt = append(cnt, strconv.Itoa(s.Drivers)+" "+secCount(s.Drivers, "драйвер", "драйвера", "драйверов", "driver", "drivers"))
	cnt = append(cnt, strconv.Itoa(s.RootCertificates)+" "+secCount(s.RootCertificates, "сертификат", "сертификата", "сертификатов", "certificate", "certificates"))
	nNet := s.TCPListeners + s.TCPConnections + s.TCPOtherStates + s.UDPEndpoints
	cnt = append(cnt, strconv.Itoa(nNet)+" "+secCount(nNet, "сетевая запись", "сетевые записи", "сетевых записей", "network entry", "network entries"))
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
			more = trf("Показаны первые 15 из %d.", "Showing the first 15 of %d.", len(items))
			items = items[:15]
		}
		if len(items) > 0 {
			v.Notes = append(v.Notes, secIssue{
				Tag:    tr("К сведению", "For information"),
				Title:  strconv.Itoa(len(items)) + " " + secCount(len(items), "служба запускается", "службы запускаются", "служб запускаются", "service runs", "services run") + tr(" не из папки Windows", " outside the Windows folder"),
				What:   tr("Обычно это службы установленных программ — например, защитного ПО, браузера или средств удалённого доступа. Это не признак вируса, но эти программы стоит узнавать.", "These are usually services of installed programs — for example, security software, a browser or remote access tools. This is not a sign of a virus, but you should recognise these programs."),
				Action: tr("Посмотрите список ниже. Если служба незнакома, не отключайте её вслепую: проверьте подпись и издателя файла, путь и название программы или покажите специалисту.", "Look at the list below. If a service is unfamiliar, do not disable it blindly: check the file's signature and publisher, the path and the program name, or show it to a specialist."),
				Check:  tr("Откройте «Свойства» файла → «Цифровые подписи»: имя подписанта должно совпадать с издателем программы. Если подписи нет или издатель незнаком, не запускайте файл и покажите его специалисту. После обновления или удаления программы повторите проверку: число таких служб должно уменьшиться.", "Open the file's Properties → Digital Signatures: the signer name should match the program's publisher. If there is no signature or the publisher is unfamiliar, do not run the file and show it to a specialist. After updating or removing the program, repeat the check: the number of such services should go down."),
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
			more = trf("Показаны первые 15 из %d.", "Showing the first 15 of %d.", len(items))
			items = items[:15]
		}
		v.Notes = append(v.Notes, secIssue{
			Tag:    tr("К сведению", "For information"),
			Title:  strconv.Itoa(s.DriversOutsideWindows) + " " + secCount(s.DriversOutsideWindows, "драйвер загружается", "драйвера загружаются", "драйверов загружаются", "driver loads", "drivers load") + tr(" не из папки Windows", " outside the Windows folder"),
			What:   tr("Это может быть драйвер установленного оборудования или защитной программы. Проверьте, узнаёте ли вы эти устройства.", "This may be a driver of installed hardware or security software. Check whether you recognise these devices."),
			Action: tr("Если драйвер незнаком, не отключайте его без проверки: покажите список специалисту или проверьте подпись и издателя файла.", "If a driver is unfamiliar, do not disable it without checking: show the list to a specialist or check the file's signature and publisher."),
			Check:  tr("Откройте «Свойства» файла драйвера → «Цифровые подписи» и проверьте подписанта и издателя. Если подписи нет или издатель незнаком, не отключайте драйвер: покажите файл специалисту. После обновления драйвера у производителя компьютера повторите проверку: число таких драйверов не должно вырасти.", "Open the driver file's Properties → Digital Signatures and check the signer and publisher. If there is no signature or the publisher is unfamiliar, do not disable the driver: show the file to a specialist. After updating the driver from the PC manufacturer, repeat the check: the number of such drivers should not grow."),
			Items:  items, More: more,
		})
	}
	if s.LongLivedRootCertificates > 0 {
		var items []secItem
		for _, c := range r.Certificates {
			if len(c.NotAfter) >= 4 && c.NotAfter[:4] >= "2050" {
				items = append(items, secItem{Title: secCertName(c), Detail: tr("действует до ", "valid until ") + secDate(c.NotAfter)})
			}
		}
		more := ""
		if len(items) > 10 {
			more = trf("Показаны первые 10 из %d.", "Showing the first 10 of %d.", len(items))
			items = items[:10]
		}
		v.Notes = append(v.Notes, secIssue{
			Tag:    tr("К сведению", "For information"),
			Title:  tr("Есть корневые сертификаты со сроком действия после 2050 года", "Some root certificates are valid after 2050"),
			What:   tr("Долгий срок сам по себе не означает перехват: так бывает у корпоративных и некоторых государственных сертификатов. Но такие сертификаты стоит узнавать.", "A long validity period alone does not mean interception: corporate and some government certificates can be like this. But you should recognise such certificates."),
			Action: tr("Посмотрите список. Если сертификат вам незнаком, не удаляйте его вслепую — это может нарушить работу программ или сети. Покажите список специалисту.", "Look at the list. If a certificate is unfamiliar, do not delete it blindly — that may break programs or the network. Show the list to a specialist."),
			Check:  tr("Сверьте субъект и издателя сертификата с организациями, которым вы доверяете: например, работодатель, банк, антивирус. Если организация незнакома, не удаляйте сертификат вслепую — покажите его специалисту. После изменения списка корневых сертификатов повторите проверку: число таких сертификатов должно уменьшиться.", "Compare the certificate's subject and issuer with organisations you trust: for example your employer, bank or antivirus vendor. If the organisation is unfamiliar, do not delete the certificate blindly — show it to a specialist. After changing the root certificate list, repeat the check: the number of such certificates should go down."),
			Items:  items, More: more,
		})
	}

	// Gaps: things the scan did not establish. Concise and honest.
	if s.UnknownProcessPaths > 0 {
		v.NotChecked = append(v.NotChecked, trf("Для %d сетевых %s Windows не указала программу. Часто это из-за запуска без прав администратора — это не значит, что там что-то опасное.", "For %d network %s Windows did not report a program. This is often because the scan ran without administrator rights — it does not mean something dangerous is there.", s.UnknownProcessPaths, secCount(s.UnknownProcessPaths, "записи", "записей", "записей", "entry", "entries")))
	}
	if !r.Elevated {
		v.NotChecked = append(v.NotChecked, tr("Проверка шла без прав администратора — часть путей и сетевых соединений могла быть не видна. Для более полной картины запустите её от имени администратора.", "The check ran without administrator rights, so some paths and network connections may not have been visible. For a fuller picture, run it as administrator."))
	}
	incomplete := 0
	for _, m := range r.Modules {
		st := strings.ToLower(strings.TrimSpace(m.Status))
		if st == "ok" {
			continue
		}
		if st == "partial" {
			incomplete++
			v.NotChecked = append(v.NotChecked, trf("Проверка «%s» выполнена не полностью.", "The “%s” check did not complete fully.", m.Title))
			continue
		}
		incomplete++
		switch st {
		case "access_denied":
			v.NotChecked = append(v.NotChecked, trf("Проверка «%s»: нет доступа.", "The “%s” check: access denied.", m.Title))
		case "timeout":
			v.NotChecked = append(v.NotChecked, trf("Проверка «%s» не уложилась во время.", "The “%s” check timed out.", m.Title))
		case "unavailable":
			v.NotChecked = append(v.NotChecked, trf("Проверка «%s»: данные недоступны.", "The “%s” check: data unavailable.", m.Title))
		default:
			v.NotChecked = append(v.NotChecked, trf("Проверка «%s» не выполнена.", "The “%s” check did not run.", m.Title))
		}
	}
	v.NotChecked = append(v.NotChecked, tr("Это не антивирусная проверка: Diagnorium не ищет вирусы, не проверяет подписи файлов, антивирус, брандмауэр и настройки сети.", "This is not an antivirus check: Diagnorium does not scan for viruses or check file signatures, antivirus, firewall or network settings."))

	switch {
	case incomplete > 0 && len(v.Notes) > 0:
		v.Headline = tr("Проверка неполная", "The check is incomplete")
		v.Lead = trf("Часть проверок не выполнена; найдено %d %s — что стоит проверить. Судить об отсутствии проблем по неполным данным нельзя.", "Some checks did not complete; found %d %s worth checking. You cannot judge the absence of problems from incomplete data.", len(v.Notes), secCount(len(v.Notes), "наблюдение", "наблюдения", "наблюдений", "observation", "observations"))
	case incomplete > 0:
		v.Headline = tr("Проверка неполная", "The check is incomplete")
		v.Lead = tr("Часть проверок не выполнена — судить об отсутствии проблем нельзя. Смотрите «Что не удалось выяснить».", "Some checks did not complete — you cannot judge the absence of problems. See “What could not be determined”.")
	case len(v.Notes) > 0:
		v.Headline = tr("Явных проблем не найдено", "No obvious problems found")
		v.Lead = trf("Есть %d %s — что стоит проверить. Это не диагноз и не оценка опасности. Если все перечисленные компоненты вам знакомы, ничего менять не нужно; если нет — начните с проверки подписи и издателя.", "There are %d %s worth checking. This is not a diagnosis or a risk score. If all of the listed components are familiar to you, no changes are needed; if not, start by checking the signature and publisher.", len(v.Notes), secCount(len(v.Notes), "наблюдение", "наблюдения", "наблюдений", "observation", "observations"))
	default:
		v.Headline = tr("Явных проблем не найдено", "No obvious problems found")
		v.Lead = tr("Проверки выполнены, замечаний нет. Это не антивирусная проверка. Ничего менять не нужно.", "The checks completed with no findings. This is not an antivirus check. No changes needed.")
	}

	var ok []string
	if s.Services > 0 {
		ok = append(ok, tr("службы — ", "services — ")+strconv.Itoa(s.Services))
	}
	if s.Drivers > 0 {
		ok = append(ok, tr("драйверы — ", "drivers — ")+strconv.Itoa(s.Drivers))
	}
	if s.RootCertificates > 0 {
		ok = append(ok, tr("корневые сертификаты — ", "root certificates — ")+strconv.Itoa(s.RootCertificates))
	}
	if total := s.TCPListeners + s.TCPConnections + s.TCPOtherStates + s.UDPEndpoints; total > 0 {
		ok = append(ok, tr("сетевые записи — ", "network entries — ")+strconv.Itoa(total))
	}
	if incomplete == 0 && len(ok) > 0 {
		v.OKLine = tr("Проверено: ", "Checked: ") + strings.Join(ok, ", ") + "."
		if s.ServicesOutsideWindows == 0 {
			v.OKLine += tr(" Служб вне папки Windows нет.", " No services outside the Windows folder.")
		} else if knownOutside > 0 {
			v.OKLine += " " + strconv.Itoa(knownOutside) + " " + secCount(knownOutside, "служба работает", "службы работают", "служб работают", "service", "services") + tr(" из Program Files — это штатные компоненты Microsoft и OpenSSH.", " from Program Files — standard Microsoft and OpenSSH components.")
		}
		if s.DriversOutsideWindows == 0 {
			v.OKLine += tr(" Драйверов вне папки Windows нет.", " No drivers outside the Windows folder.")
		}
		if s.LongLivedRootCertificates == 0 {
			v.OKLine += tr(" Корневых сертификатов со сроком после 2050 года нет.", " No root certificates valid after 2050.")
		}
	}

	v.Tech = append(v.Tech,
		secKV{tr("Службы", "Services"), trf("%d %s; работают — %d; вне папки Windows — %d", "%d %s; running — %d; outside the Windows folder — %d", s.Services, secCount(s.Services, "запись", "записи", "записей", "entry", "entries"), s.RunningServices, s.ServicesOutsideWindows)},
		secKV{tr("Драйверы", "Drivers"), trf("%d %s; загружены — %d; вне папки Windows — %d", "%d %s; loaded — %d; outside the Windows folder — %d", s.Drivers, secCount(s.Drivers, "запись", "записи", "записей", "entry", "entries"), s.RunningDrivers, s.DriversOutsideWindows)},
		secKV{tr("Корневые сертификаты", "Root certificates"), trf("%d %s; уникальных — %d", "%d %s; unique — %d", s.RootCertificates, secCount(s.RootCertificates, "запись", "записи", "записей", "entry", "entries"), s.UniqueRootCertificates)},
		secKV{tr("Сетевые записи", "Network entries"), trf("слушателей — %d, установленных соединений — %d, UDP — %d, программа не определена — %d", "listeners — %d, established connections — %d, UDP — %d, process not determined — %d", s.TCPListeners, s.TCPConnections, s.UDPEndpoints, s.UnknownProcessPaths)},
		secKV{tr("Права", "Rights"), func() string {
			if r.Elevated {
				return tr("с правами администратора", "administrator")
			}
			return tr("без прав администратора", "standard user")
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
	tpl := secPageTemplate
	if applang.IsEN() {
		tpl = secPageTemplateEN
	}
	if err := template.Must(template.New("security-concise").Parse(tpl)).Execute(&buf, v); err != nil {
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
  {{if .Check}}<div class="action check"><b>Как проверить результат</b><p>{{.Check}}</p></div>{{end}}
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
