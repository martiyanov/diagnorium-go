package securityscan

import (
	"bytes"
	"html/template"
	"strconv"
	"strings"

	"github.com/martiyanov/diagnorium-go/internal/applang"
	"github.com/martiyanov/diagnorium-go/internal/reportstyle"
)

// RenderHTML returns a self-contained HTML security report. It has no scripts,
// no external resources, no forms and no social-share surface; all data is
// escaped by html/template. The report is local and may contain sensitive
// paths, addresses and certificate subjects.
func RenderHTML(r *Report) ([]byte, error) {
	if r == nil {
		return nil, nil
	}
	return renderConcise(r)
}

// renderLegacyHTML is kept for the site's extended web report. The GUI now
// uses the concise problem-first renderer above.
func renderLegacyHTML(r *Report) ([]byte, error) {
	tpl := securityTemplate
	if applang.IsEN() {
		tpl = securityTemplateEN
	}
	t, err := template.New("security").Funcs(template.FuncMap{
		"status":     moduleStatus,
		"state":      stateText,
		"svcState":   serviceState,
		"yesNo":      yesNo,
		"store":      storeText,
		"orDash":     orDash,
		"pathStatus": pathStatusText,
		"addr":       endpointAddr,
	}).Parse(strings.Replace(tpl, "/*{{REPORT_TOKENS}}*/", reportstyle.Tokens, 1))
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := t.Execute(&buf, r); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// ModuleStatus reports the status of one collector module.
func (r *Report) ModuleStatus(id string) string {
	for _, m := range r.Modules {
		if m.ID == id {
			return m.Status
		}
	}
	return "not_run"
}

// HasData is false when the module did not produce a usable result; the HTML
// summary then shows "нет данных" instead of a misleading zero.
func (r *Report) HasData(id string) bool {
	st := r.ModuleStatus(id)
	return st == "ok" || st == "partial"
}

// NoFindings reports whether the scan is complete and has nothing worth
// checking: every module returned ok and none of the observations listed by
// the concise report is present. The full report uses it to say "no changes
// needed" instead of implying that something must be fixed.
func (r *Report) NoFindings() bool {
	if r == nil || len(r.Modules) == 0 {
		return false
	}
	for _, m := range r.Modules {
		if strings.ToLower(strings.TrimSpace(m.Status)) != "ok" {
			return false
		}
	}
	for _, s := range r.Services {
		if outsideWindows(s.PathName) && !familiarOutsideService(s) {
			return false
		}
	}
	for _, d := range r.Drivers {
		if outsideWindows(d.PathName) {
			return false
		}
	}
	for _, c := range r.Certificates {
		if len(c.NotAfter) >= 4 && c.NotAfter[:4] >= "2050" {
			return false
		}
	}
	for _, e := range r.Endpoints {
		if e.PathStatus != "ok" && e.PathStatus != "" {
			return false
		}
	}
	return true
}

func orDash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "—"
	}
	return s
}

func yesNo(v bool) string {
	if v {
		return tr("да", "yes")
	}
	return tr("нет", "no")
}

func moduleStatus(s string) string {
	switch s {
	case "ok":
		return tr("выполнено", "completed")
	case "partial":
		return tr("частично", "partial")
	case "access_denied":
		return tr("нет доступа", "access denied")
	case "timeout":
		return tr("таймаут", "timeout")
	case "unavailable":
		return tr("недоступно", "unavailable")
	case "not_run":
		return tr("не запускалось", "not run")
	default:
		return s
	}
}

func serviceState(s string) string {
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
		return s
	}
}

func stateText(s string) string {
	switch s {
	case "LISTENING":
		return tr("слушает", "listening")
	case "ESTABLISHED":
		return tr("установлено", "established")
	case "UDP":
		return "UDP"
	case "TIME_WAIT":
		return "TIME_WAIT"
	case "CLOSE_WAIT":
		return "CLOSE_WAIT"
	case "SYN_SENT":
		return "SYN_SENT"
	default:
		return s
	}
}

func storeText(s string) string {
	switch s {
	case "CurrentUser":
		return tr("текущий пользователь", "current user")
	case "LocalMachine":
		return tr("компьютер", "computer")
	default:
		return s
	}
}

func endpointAddr(address string, port uint16) string {
	if strings.Contains(address, ":") && !strings.HasPrefix(address, "[") {
		address = "[" + address + "]"
	}
	if port == 0 && address == "" {
		return "—"
	}
	return address + ":" + strconv.FormatUint(uint64(port), 10)
}

func pathStatusText(s string) string {
	switch s {
	case "ok", "":
		return ""
	case "access_denied":
		return tr("нет доступа к пути", "path access denied")
	case "not_found":
		return tr("процесс не найден", "process not found")
	case "unavailable":
		return tr("путь недоступен", "path unavailable")
	default:
		return s
	}
}

const securityTemplate = `<!doctype html>
<html lang="ru">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="referrer" content="no-referrer">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'; img-src data:; base-uri 'none'; form-action 'none'; object-src 'none'">
<title>Проверка служб и соединений — Diagnorium</title>
<style>
/*{{REPORT_TOKENS}}*/

*{box-sizing:border-box}
html,body{margin:0;background:var(--bg);color:var(--text);font-family:var(--sans);line-height:1.5}
body::before{content:"";display:block;height:4px;background:var(--accent)}
.wrap{max-width:1180px;margin:0 auto;padding:34px 28px 46px}
.kicker{font-family:var(--mono);font-size:10px;font-weight:500;letter-spacing:.12em;text-transform:uppercase;color:var(--accent)}
h1{font-family:var(--sans);font-weight:700;font-size:clamp(34px,4.5vw,52px);line-height:1.05;letter-spacing:-.035em;margin:12px 0 10px;max-width:1000px;color:var(--ink)}
.lead{font-size:17px;max-width:900px;color:var(--text);margin:0 0 14px}
.meta{font-family:var(--mono);font-size:11px;color:var(--muted);display:flex;gap:18px;flex-wrap:wrap;border-top:1px solid var(--line);border-bottom:1px solid var(--line);padding:10px 0;margin:18px 0 20px}
.notice{border:1px solid var(--line);border-left:4px solid var(--accent);background:var(--surface);padding:15px 18px;margin:0 0 22px;font-size:14px}
.notice strong{display:block;font-size:17px;margin-bottom:4px;color:var(--ink)}
h2{font-family:var(--sans);font-weight:650;font-size:28px;line-height:1.12;letter-spacing:-.025em;margin:34px 0 8px;color:var(--ink)}
h2 small{font-family:var(--mono);font-size:11px;color:var(--muted);font-weight:400;letter-spacing:.02em;margin-left:7px}
.small{font-size:12.5px;color:var(--muted);margin:0 0 12px;max-width:900px}
.stats{display:grid;grid-template-columns:repeat(6,minmax(0,1fr));gap:1px;background:var(--line);border:1px solid var(--line);margin:10px 0 22px}
.stat{background:var(--surface);padding:13px 14px;min-height:82px}
.stat b{display:block;font-family:var(--mono);font-size:27px;font-weight:500;line-height:1;color:var(--ink)}
.stat span{display:block;font-size:11px;color:var(--muted);margin-top:7px;line-height:1.25}
.tablewrap{overflow-x:auto;border:1px solid var(--line);background:var(--surface);margin:0 0 8px}
table{border-collapse:collapse;width:100%;font-size:12.5px}
th,td{text-align:left;vertical-align:top;padding:8px 10px;border-bottom:1px solid var(--line);overflow-wrap:anywhere}
th{font-family:var(--mono);font-size:9.5px;letter-spacing:.06em;text-transform:uppercase;color:var(--muted);font-weight:500;background:var(--bg);position:sticky;top:0}
tr:last-child td{border-bottom:0}
td.mono,.mono{font-family:var(--mono);font-size:11px}
td.path{min-width:240px;max-width:360px}
.tag{display:inline-block;border:1px solid var(--line);border-radius:3px;padding:1px 6px;font-family:var(--mono);font-size:10px;white-space:nowrap;color:var(--muted);background:var(--surface)}
.tag.ok{border-color:var(--line-strong);background:var(--wash);color:var(--accent)}
.tag.warn{border-color:#d9c48f;background:var(--amber-wash);color:var(--amber)}
.tag.bad{border-color:#e4b6a5;background:var(--signal-wash);color:var(--signal-ink)}
.facts{display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:12px;margin:12px 0 0}
.fact{border:1px solid var(--line);background:var(--surface);padding:13px 15px}
.fact b{display:block;font-size:22px;font-family:var(--mono);font-weight:500;color:var(--ink)}
.fact span{font-size:12px;color:var(--muted)}
.next{border-top:2px solid var(--ink);margin-top:34px;padding-top:6px}
.next p{max-width:920px;font-size:14px}
.footer{font-family:var(--mono);font-size:10px;color:var(--muted);border-top:1px solid var(--line);margin-top:32px;padding-top:12px;display:flex;justify-content:space-between;gap:12px;flex-wrap:wrap}
details{margin-top:8px}
summary{cursor:pointer;font-size:13px;font-weight:600;color:var(--ink)}
details .tablewrap{margin-top:9px}
a{color:var(--accent)}
@media(max-width:850px){.wrap{padding:24px 16px 34px}.stats{grid-template-columns:repeat(2,minmax(0,1fr))}.facts{grid-template-columns:1fr}th{position:static}h1{font-size:37px}}
@media print{.wrap{padding:0}.notice,.tablewrap,.facts{break-inside:avoid}th{position:static}body{background:#fff}}
</style>
</head>
<body>
<div class="wrap">
  <div class="kicker">Diagnorium · проверка служб и соединений</div>
  <h1>Состояние защиты и сетевой активности</h1>
  <p class="lead">Снимок служб, драйверов, корневых сертификатов и сетевых соединений. Это не антивирусная проверка: Diagnorium показывает факты, которые стоит проверить, и не определяет вредоносность программ.</p>
  <div class="meta"><span>Снимок: {{.GeneratedAtLocal}}</span><span>Длительность: {{printf "%.2f" .DurationSec}} с</span><span>Права: {{if .Elevated}}администратор{{else}}обычные{{end}}</span><span>Схема: {{.SchemaVersion}}</span></div>

  <div class="notice"><strong>Не приговор и не «система безопасна».</strong> Открытый порт не обязательно означает доступ из интернета; самоподписанный или долгий корневой сертификат не доказывает перехват; незнакомая служба или драйвер может быть легальной. Отчёт не заменяет антивирус, осмотр специалиста и проверку настройки сети.</div>

  <div class="stats">
    <div class="stat"><b>{{if .HasData "security.services"}}{{.Summary.Services}}{{else}}—{{end}}</b><span>{{if .HasData "security.services"}}служб Windows<br>работают: {{.Summary.RunningServices}}{{else}}службы: нет данных{{end}}</span></div>
    <div class="stat"><b>{{if .HasData "security.drivers"}}{{.Summary.Drivers}}{{else}}—{{end}}</b><span>{{if .HasData "security.drivers"}}системных драйверов<br>работают: {{.Summary.RunningDrivers}}{{else}}драйверы: нет данных{{end}}</span></div>
    <div class="stat"><b>{{if .HasData "security.certificates"}}{{.Summary.RootCertificates}}{{else}}—{{end}}</b><span>{{if .HasData "security.certificates"}}записей корневых сертификатов<br>пользователь: {{.Summary.UserRootCertificates}}, компьютер: {{.Summary.MachineRootCertificates}}; уникальных: {{.Summary.UniqueRootCertificates}}{{else}}сертификаты: нет данных{{end}}</span></div>
    <div class="stat"><b>{{if .HasData "security.endpoints"}}{{.Summary.TCPListeners}}{{else}}—{{end}}</b><span>{{if .HasData "security.endpoints"}}TCP-слушателей{{else}}сеть: нет данных{{end}}</span></div>
    <div class="stat"><b>{{if .HasData "security.endpoints"}}{{.Summary.TCPConnections}}{{else}}—{{end}}</b><span>{{if .HasData "security.endpoints"}}TCP-соединений (ESTABLISHED){{else}}сеть: нет данных{{end}}</span></div>
    <div class="stat"><b>{{if .HasData "security.endpoints"}}{{.Summary.UDPEndpoints}}{{else}}—{{end}}</b><span>{{if .HasData "security.endpoints"}}UDP-конечных точек{{else}}сеть: нет данных{{end}}</span></div>
  </div>

  <h2>Что проверялось</h2>
  <div class="tablewrap"><table>
    <thead><tr><th>Проверка</th><th>Статус</th><th>Записей</th><th>Время</th><th>Примечание</th></tr></thead>
    <tbody>{{range .Modules}}<tr><td>{{.Title}}</td><td><span class="tag {{if eq .Status "ok"}}ok{{else if eq .Status "partial"}}warn{{else}}bad{{end}}">{{status .Status}}</span></td><td>{{if or (eq .Status "ok") (eq .Status "partial")}}{{.Count}}{{else}}—{{end}}</td><td class="mono">{{.DurationMS}} мс</td><td>{{if .Error}}<strong>Ошибка:</strong> {{.Error}}<br>{{end}}{{range .Notes}}{{.}} {{end}}</td></tr>{{end}}</tbody>
  </table></div>
  <p class="small">В этот срез не входят: подписи исполняемых файлов, состояние антивируса и брандмауэра, настройки прокси, задачи и расширенная автозагрузка, WFP/NDIS-фильтры и Performance Scan. Это следующий этап. Права администратора не требуются; часть путей процессов может быть недоступна и тогда помечена как «нет доступа».</p>

  {{if or .Summary.ServicesOutsideWindows .Summary.DriversOutsideWindows .Summary.LongLivedRootCertificates .Summary.UnknownProcessPaths}}
  <h2>Факты, которые обычно смотрят первыми</h2>
  <p class="small">Это просто факты для ручной проверки, а не оценка опасности.</p>
  <div class="facts">
    <div class="fact"><b>{{.Summary.ServicesOutsideWindows}}</b><span>служб с путём вне папки Windows</span></div>
    <div class="fact"><b>{{.Summary.DriversOutsideWindows}}</b><span>драйверов с путём вне папки Windows</span></div>
    <div class="fact"><b>{{.Summary.LongLivedRootCertificates}}</b><span>корневых сертификатов со сроком до 2050 года и позже</span></div>
    <div class="fact"><b>{{.Summary.UnknownProcessPaths}}</b><span>сетевых записей без определённого пути процесса</span></div>
  </div>
  {{end}}

  <h2>Службы Windows <small>{{.Summary.Services}} записей</small></h2>
  <p class="small">Имя, состояние, тип запуска, учётная запись и путь к исполняемому файлу из WMI. Аргументы запуска не сохраняются: путь выделяется до .exe/.sys; если его нельзя надёжно выделить, путь не показывается. Это не проверка подписи.</p>
  <div class="tablewrap"><table>
    <thead><tr><th>Имя</th><th>Отображаемое имя</th><th>Состояние</th><th>Запуск</th><th>Учётная запись</th><th>Путь к исполняемому файлу</th></tr></thead>
    <tbody>{{range .Services}}<tr><td class="mono">{{.Name}}</td><td>{{orDash .DisplayName}}</td><td>{{svcState .State}}</td><td>{{orDash .StartMode}}</td><td class="mono">{{orDash .StartName}}</td><td class="path mono">{{orDash .PathName}}{{if .PathUnconfirmed}} <span class="tag warn">путь не распознан</span>{{end}}</td></tr>{{end}}</tbody>
  </table></div>

  <h2>Системные драйверы <small>{{.Summary.Drivers}} записей</small></h2>
  <p class="small">Системные драйверы из Win32_SystemDriver. Подпись и издатель в этом срезе не проверяются.</p>
  <div class="tablewrap"><table>
    <thead><tr><th>Имя</th><th>Отображаемое имя</th><th>Состояние</th><th>Запуск</th><th>Тип</th><th>Путь к драйверу</th></tr></thead>
    <tbody>{{range .Drivers}}<tr><td class="mono">{{.Name}}</td><td>{{orDash .DisplayName}}</td><td>{{svcState .State}}</td><td>{{orDash .StartMode}}</td><td class="mono">{{orDash .ServiceType}}</td><td class="path mono">{{orDash .PathName}}{{if .PathUnconfirmed}} <span class="tag warn">путь не распознан</span>{{end}}</td></tr>{{end}}</tbody>
  </table></div>

  <h2>Корневые сертификаты <small>{{.Summary.RootCertificates}} записей</small></h2>
  <p class="small">Только доверенные корневые хранилища CurrentUser\Root и LocalMachine\Root. Закрытые ключи не читаются. «Subject совпадает с Issuer» — факт о сертификате, а не признак атаки; одно и то же имя не доказывает самоподписанность.</p>
  <details><summary>Показать таблицу сертификатов</summary><div class="tablewrap"><table>
    <thead><tr><th>Хранилище</th><th>Субъект</th><th>Издатель</th><th>Действует до</th><th>Отпечаток</th><th>Subject совпадает с Issuer</th></tr></thead>
    <tbody>{{range .Certificates}}<tr><td>{{store .Store}}</td><td>{{.Subject}}</td><td>{{.Issuer}}</td><td class="mono">{{orDash .NotAfter}}</td><td class="mono">{{.Thumbprint}}</td><td>{{yesNo .SubjectIssuerMatch}}</td></tr>{{end}}</tbody>
  </table></div></details>

  <h2>TCP и UDP <small>{{.Summary.TCPListeners}} слушателей · {{.Summary.TCPConnections}} установленных · {{.Summary.TCPOtherStates}} прочих TCP · {{.Summary.UDPEndpoints}} UDP</small></h2>
  <p class="small">Таблицы GetExtendedTcpTable / GetExtendedUdpTable (IPv4 и IPv6) и сопоставление PID с процессом. Reverse DNS не выполнялся, соединения не устанавливались. PID мог быть переиспользован между сбором таблицы и чтением пути.</p>
  <details open><summary>Показать сетевые записи</summary><div class="tablewrap"><table>
    <thead><tr><th>Протокол</th><th>Состояние</th><th>Локальный адрес</th><th>Удалённый адрес</th><th>PID</th><th>Процесс</th><th>Путь процесса</th></tr></thead>
    <tbody>{{range .Endpoints}}<tr><td class="mono">{{.Protocol}} {{.Family}}</td><td>{{state .State}}</td><td class="mono">{{addr .LocalAddress .LocalPort}}</td><td class="mono">{{if .RemoteAddress}}{{addr .RemoteAddress .RemotePort}}{{else}}—{{end}}</td><td class="mono">{{.PID}}</td><td>{{orDash .ProcessName}}</td><td class="path mono">{{orDash .ProcessPath}}{{if .PathStatus}} <span class="tag warn">{{pathStatus .PathStatus}}</span>{{end}}</td></tr>{{end}}</tbody>
  </table></div></details>

  <section class="next">
    <h2>Что делать с этим</h2>
    <p>Если среди служб, драйверов, сертификатов или слушателей есть незнакомые вам компоненты, не делайте вывод по одному названию или открытому порту. Проверьте назначение и издателя, при сомнении запустите антивирусную проверку через «Безопасность Windows» или другой официальный сканер, при необходимости обратитесь к специалисту; на рабочем компьютере — в ИБ.</p>
    <p>Если есть основания подозревать слежку, не работайте с чувствительными данными на этом компьютере; при необходимости отключите сеть. Diagnorium ничего не удаляет, не останавливает службы и не меняет систему.</p>
    {{if .NoFindings}}<p><b>Ничего менять не нужно.</b> Проверки выполнены, замечаний нет. Это не антивирусная проверка и не оценка защищённости.</p>{{end}}
    <p><b>Как проверить результат.</b> После обновления, удаления или настройки незнакомой программы запустите проверку ещё раз: число незнакомых служб, драйверов, сертификатов и сетевых записей должно уменьшиться. Если вы проверяли подпись файла, имя подписанта должно совпадать с издателем программы. Сама запись в списке не доказывает вредоносность и не является вердиктом.</p>
    <p class="small">{{range .Notes}}{{.}}<br>{{end}}</p>
  </section>
  <div class="footer"><span>Diagnorium · проверка служб и соединений · локальный файл</span><span>без отправки на сервер · без внешних запросов</span></div>
</div>
</body>
</html>`
