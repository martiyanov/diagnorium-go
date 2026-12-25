package netcheck

import (
	"fmt"
	"html/template"
	"math"
	"strings"

	"github.com/martiyanov/diagnorium-go/internal/applang"
	"github.com/martiyanov/diagnorium-go/internal/reportstyle"
)

type pingRow struct {
	Host, Sent, Recv, Loss, Avg, MinMax, Jitter, Error string
}
type dnsRow struct {
	Host, Time, Addresses, Error string
}
type tcpRow struct {
	Target, Time, Result string
}
type chainRow struct {
	Title, State, StateLabel, Summary, Detail string
}

type reportView struct {
	Version, When, Duration, ProbeProtocol string
	PingRows                               []pingRow
	PingCard, PingNote                     string
	DNSRows                                []dnsRow
	DNSCard                                string
	TCPRows                                []tcpRow
	TCPCard                                string
	SpeedDown, SpeedUp                     string
	SpeedDownMeta, SpeedUpMeta             string
	SpeedName, SpeedEndpoint               string
	SpeedError                             string
	SpeedSkipped                           bool
	BQSufficient                           bool
	BQIdle, BQDown, BQUpload               string
	BQDownDelta, BQUploadDelta             string
	BQDownLabel, BQUploadLabel             string
	BQNote, BQProtocol                     string
	Problems, Notes                        []string
	Summary                                string
	ChainRows                              []chainRow
	Observation                            string
	WhatToDo                               []string
	HowToCheck                             []string
	Facts                                  []string
	SpeedSkipNote                          string
}

func chainStateLabel(s LinkState) string {
	switch s {
	case LinkOK:
		return tr("есть", "OK")
	case LinkPartial:
		return tr("частично", "partial")
	case LinkFail:
		return tr("нет", "failed")
	case LinkSkipped:
		return tr("не проверялось", "not checked")
	default:
		return tr("нет данных", "no data")
	}
}

func fmtN(v float64, digits int) string {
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

func bqStat(s LatencyStats) string {
	if s.Count == 0 {
		return "—"
	}
	return fmtN(s.MedianMs, 1) + tr(" мс (медиана) · p95 ", " ms (median) · p95 ") + fmtN(s.P95Ms, 1) + tr(" мс · n=", " ms · n=") + fmt.Sprintf("%d", s.Count)
}

func deltaString(delta *float64) string {
	if delta == nil {
		return "—"
	}
	v := *delta
	if v > 0 {
		return "+" + fmtN(v, 1) + tr(" мс", " ms")
	}
	if v < 0 {
		return "−" + fmtN(math.Abs(v), 1) + tr(" мс", " ms")
	}
	return tr("0 мс", "0 ms")
}

// RenderHTML produces a standalone, script-free network-test report. No
// external resources are referenced; the file can be opened offline.
func RenderHTML(res Result, version string) ([]byte, error) {
	if version == "" {
		version = res.Version
	}
	when := res.StartedAt.Local().Format("02.01.2006 15:04:05")
	if applang.IsEN() {
		when = res.StartedAt.Local().Format("2006-01-02 15:04:05")
	}
	v := reportView{Version: version, When: when, Duration: fmtN(res.DurationSeconds, 1), Summary: Summary(res)}
	v.SpeedName = res.Speed.Server
	v.SpeedEndpoint = res.Speed.Endpoint
	v.SpeedSkipped = res.Speed.Skipped
	v.BQProtocol = res.Bufferbloat.ProbeProtocol
	v.BQSufficient = res.Bufferbloat.Sufficient
	v.BQNote = res.Bufferbloat.Note
	v.BQIdle = bqStat(res.Bufferbloat.Idle)
	v.BQDown = bqStat(res.Bufferbloat.DuringDownload)
	v.BQUpload = bqStat(res.Bufferbloat.DuringUpload)
	v.BQDownDelta = deltaString(res.Bufferbloat.DownloadDeltaMs)
	v.BQUploadDelta = deltaString(res.Bufferbloat.UploadDeltaMs)
	if res.Bufferbloat.DownloadDeltaMs != nil {
		v.BQDownLabel = BufferbloatLabel(*res.Bufferbloat.DownloadDeltaMs)
	}
	if res.Bufferbloat.UploadDeltaMs != nil {
		v.BQUploadLabel = BufferbloatLabel(*res.Bufferbloat.UploadDeltaMs)
	}
	if len(res.Connection.Links) == 4 {
		for _, l := range res.Connection.Links {
			v.ChainRows = append(v.ChainRows, chainRow{
				Title: l.Title, State: string(l.State), StateLabel: chainStateLabel(l.State),
				Summary: l.Summary, Detail: l.Detail,
			})
		}
		v.Observation = res.Connection.Observation
		v.WhatToDo = res.Connection.WhatToDo
		v.HowToCheck = res.Connection.HowToCheck
		v.Facts = res.Connection.Facts
	}
	if res.Speed.Skipped {
		v.SpeedSkipNote = res.Speed.SkipReason
		if v.SpeedSkipNote == "" {
			v.SpeedSkipNote = res.Connection.SkipReason
		}
	}

	pingOK, pingTotal := 0, len(res.Ping)
	for _, p := range res.Ping {
		row := pingRow{Host: p.Host, Sent: fmt.Sprintf("%d", p.Sent), Recv: fmt.Sprintf("%d", p.Received), Loss: fmtN(p.LossPercent, 0) + "%", Avg: "—", MinMax: "—", Jitter: "—", Error: p.Error}
		if p.Received > 0 {
			pingOK++
			row.Avg = fmtN(p.AvgMs, 1) + tr(" мс", " ms")
			row.MinMax = fmtN(p.MinMs, 1) + "…" + fmtN(p.MaxMs, 1) + tr(" мс", " ms")
			row.Jitter = fmtN(p.JitterMs, 1) + tr(" мс", " ms")
		}
		v.PingRows = append(v.PingRows, row)
	}
	if pingTotal == 0 {
		v.PingCard = tr("не проверялось", "not checked")
	} else {
		v.PingCard = trf("%d из %d узлов ответили", "%d of %d hosts responded", pingOK, pingTotal)
		if pingOK == 0 {
			v.PingNote = tr("ICMP не получил ответов. Провайдер или сеть может блокировать ICMP; это не обязательно потеря интернета — смотрите DNS и TCP.", "ICMP got no responses. The provider or network may be blocking ICMP; this is not necessarily a loss of internet — see DNS and TCP.")
		}
		if res.Ping[0].Received > 0 {
			v.PingCard = res.Ping[0].Host + ": " + fmtN(res.Ping[0].AvgMs, 1) + tr(" мс, потери ", " ms, loss ") + fmtN(res.Ping[0].LossPercent, 0) + "%"
		}
	}

	dnsOK := 0
	for _, d := range res.DNS {
		if d.Error == "" {
			dnsOK++
		}
		v.DNSRows = append(v.DNSRows, dnsRow{Host: d.Host, Time: fmtN(d.DurationMs, 0) + tr(" мс", " ms"), Addresses: strings.Join(d.Addresses, ", "), Error: d.Error})
	}
	if len(res.DNS) == 0 {
		v.DNSCard = tr("не проверялось", "not checked")
	} else {
		v.DNSCard = trf("%d из %d имён разрешились", "%d of %d names resolved", dnsOK, len(res.DNS))
	}

	tcpOK := 0
	for _, t := range res.TCP {
		if t.OK {
			tcpOK++
		}
		v.TCPRows = append(v.TCPRows, tcpRow{Target: t.Target, Time: fmtN(t.DurationMs, 0) + tr(" мс", " ms"), Result: map[bool]string{true: tr("подключение OK", "connection OK"), false: tr("ошибка: ", "error: ") + t.Error}[t.OK]})
	}
	if len(res.TCP) == 0 {
		v.TCPCard = tr("не проверялось", "not checked")
	} else {
		v.TCPCard = trf("%d из %d TCP:443 доступны", "%d of %d TCP:443 available", tcpOK, len(res.TCP))
	}

	if res.Speed.Skipped {
		v.SpeedDown, v.SpeedUp = "—", "—"
	} else {
		if res.Speed.DownloadBytes > 0 {
			v.SpeedDown = fmtN(res.Speed.DownloadMbps, 1) + tr(" Мбит/с", " Mbit/s")
			v.SpeedDownMeta = trf("скачано %.1f МБ за %.1f с", "downloaded %.1f MB in %.1f s", float64(res.Speed.DownloadBytes)/(1<<20), res.Speed.DownloadSeconds)
		} else {
			v.SpeedDown = "—"
		}
		if res.Speed.UploadBytes > 0 {
			v.SpeedUp = fmtN(res.Speed.UploadMbps, 1) + tr(" Мбит/с", " Mbit/s")
			v.SpeedUpMeta = trf("отправлено %.1f МБ за %.1f с", "uploaded %.1f MB in %.1f s", float64(res.Speed.UploadBytes)/(1<<20), res.Speed.UploadSeconds)
		} else {
			v.SpeedUp = "—"
		}
		var errs []string
		if res.Speed.DownloadError != "" {
			errs = append(errs, tr("скачивание: ", "download: ")+res.Speed.DownloadError)
		}
		if res.Speed.UploadError != "" {
			errs = append(errs, tr("отправка: ", "upload: ")+res.Speed.UploadError)
		}
		v.SpeedError = strings.Join(errs, "; ")
	}
	if res.Speed.Skipped && v.SpeedSkipNote == "" {
		v.SpeedSkipNote = tr("измерение скорости отключено", "speed test disabled")
	}

	v.Problems = res.Problems
	v.Notes = []string{
		tr("Цепочка «Компьютер → Роутер → Внешняя сеть → DNS» проверяется локально: она показывает, какие звенья ответили, но не определяет однозначно, где обрыв. Шлюз может не отвечать на ICMP и порты при работающем интернете.", "The chain “Computer → Router → External network → DNS” is checked locally: it shows which links answered, but does not determine exactly where the break is. The gateway may not answer ICMP and ports while the internet works."),
		tr("Тест запускается только вручную. Пакеты идут на собственный endpoint Diagnorium (diagnorium.ru/netcheck) и публичные адреса 1.5.1.1, 8.8.8.8, 9.9.9.9, ya.ru, google.com; эти адресаты видят ваш внешний IP. Отчёт остаётся локально.", "The test runs only when started manually. Packets go to Diagnorium's own endpoint (diagnorium.ru/netcheck) and the public addresses 1.5.1.1, 8.8.8.8, 9.9.9.9, ya.ru, google.com; those destinations see your external IP. The report stays local."),
		tr("До ~40 МБ трафика; endpoint не сохраняет тела запросов. Скорость измеряется в пределах лимита и времени, а не как гарантированный максимум тарифа.", "Up to ~40 MB of traffic; the endpoint does not store request bodies. Speed is measured within the limit and time, not as a guaranteed maximum of your plan."),
		tr("ICMP-потери могут быть блокировкой ICMP, а не потерей интернета. Скорость и задержка зависят от Wi-Fi, VPN, фоновых загрузок и тарифа — это ориентир, а не вывод «виноват провайдер». Bufferbloat — рост задержки под нагрузкой на одинаковом probe; оценка A–F не используется, источник ограничения не устанавливается.", "ICMP loss may be ICMP filtering rather than a loss of internet. Speed and latency depend on Wi-Fi, VPN, background downloads and your plan — this is a guide, not a conclusion that “the provider is at fault”. Bufferbloat is the increase in latency under load on the same probe; no A–F grade is used and the source of the limitation is not established."),
	}

	var b strings.Builder
	tpl := netReportTemplate
	if applang.IsEN() {
		tpl = netReportTemplateEN
	}
	if err := tpl.Execute(&b, v); err != nil {
		return nil, err
	}
	return []byte(b.String()), nil
}

var netReportTemplate = template.Must(template.New("netcheck-report").Parse(strings.Replace(`<!doctype html>
<html lang="ru">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Diagnorium — проверка сети</title>
<style>
/*{{REPORT_STYLE}}*/
table.chain td:first-child{width:120px;font-weight:600;color:var(--ink)}
table.chain th:nth-child(2),table.chain td:nth-child(2){width:120px}
.chain-state{font-family:var(--mono);font-size:11px;letter-spacing:.04em;text-transform:uppercase}
.chain-ok{color:var(--accent)}
.chain-partial,.chain-fail{color:var(--signal-ink)}
.chain-unknown,.chain-skipped{color:var(--muted)}
.chain-detail{font-family:var(--sans);font-size:12.5px;color:var(--muted)}
h3.subhead{font-family:var(--sans);font-weight:650;font-size:17px;margin:22px 0 8px;color:var(--ink)}
ol.todo{margin:8px 0 0;padding-left:22px}ol.todo li{margin:0 0 6px}
</style>
</head>
<body><main>
<header>
<div class="kicker">Diagnorium · проверка сети</div>
<h1>Что происходит с интернетом</h1>
<div><span class="badge">NETCHECK</span><span class="small" style="margin-left:8px">только по кнопке · отчёт локальный</span></div>
<div class="meta"><span>Время: {{.When}}</span><span>Длительность: {{.Duration}} с</span><span>Версия: {{.Version}}</span>{{if .BQProtocol}}<span>Probe: {{.BQProtocol}}</span>{{end}}</div>
</header>
{{if .Summary}}<div class="summary"><div class="label">Коротко</div><p>{{.Summary}}</p></div>{{end}}
{{if .Problems}}<div class="warn"><b>Замечания:</b><ul>{{range .Problems}}<li>{{.}}</li>{{end}}</ul></div>{{end}}
<p>Это разовая проверка соединения по вашему запросу. Она не запускается фоном и не входит в другие проверки Diagnorium. Ниже — измеренные факты; причина проблем не назначается.</p>
{{if .ChainRows}}
<h2>Подключение</h2>
<p class="small">Цепочка: Компьютер → Роутер → Внешняя сеть → DNS. Проверка локальная: она показывает, какие звенья ответили, но не доказывает, где именно обрыв.</p>
<table class="chain"><thead><tr><th>Звено</th><th>Статус</th><th>Что видно</th></tr></thead><tbody>{{range .ChainRows}}<tr><td>{{.Title}}</td><td><span class="chain-state chain-{{.State}}">{{.StateLabel}}</span></td><td><b>{{.Summary}}</b>{{if .Detail}}<br><span class="chain-detail">{{.Detail}}</span>{{end}}</td></tr>{{end}}</tbody></table>
{{if .Observation}}<div class="note"><b>Наблюдение:</b> {{.Observation}}</div>{{end}}
{{if .WhatToDo}}<h2>Что делать</h2><ol class="todo">{{range .WhatToDo}}<li>{{.}}</li>{{end}}</ol>{{end}}
{{if .HowToCheck}}<h2>Как проверить результат</h2><p class="small">Повторите проверку в тех же условиях после действий выше. Ориентир — ожидаемый результат, а не гарантия: локальные измерения не назначают виновного.</p><ol class="todo">{{range .HowToCheck}}<li>{{.}}</li>{{end}}</ol>{{end}}
{{if .Facts}}<h3 class="subhead">Факты</h3><ul>{{range .Facts}}<li>{{.}}</li>{{end}}</ul>{{end}}
{{end}}
<h2>Коротко</h2>
<div class="grid">
<div class="card"><div class="label">Пинг / ICMP</div><div class="value">{{.PingCard}}</div><div class="sub">до 3 узлов, по 8 проб; потери и jitter — в таблице</div></div>
<div class="card"><div class="label">DNS</div><div class="value">{{.DNSCard}}</div><div class="sub">системный resolver</div></div>
<div class="card"><div class="label">TCP :443</div><div class="value">{{.TCPCard}}</div><div class="sub">доступность портов</div></div>
<div class="card"><div class="label">Скачивание</div><div class="value">{{.SpeedDown}}</div><div class="sub">{{if .SpeedDownMeta}}{{.SpeedDownMeta}}{{else}}не измерено{{end}}</div></div>
<div class="card"><div class="label">Отдача</div><div class="value">{{.SpeedUp}}</div><div class="sub">{{if .SpeedUpMeta}}{{.SpeedUpMeta}}{{else}}не измерено{{end}}</div></div>
<div class="card"><div class="label">Задержка под нагрузкой</div><div class="value">{{if .BQSufficient}}{{if .BQUploadDelta}}отдача: {{.BQUploadDelta}}{{else}}—{{end}}{{else}}—{{end}}</div><div class="sub">{{if .BQSufficient}}{{.BQUploadLabel}}; источник не установлен{{else}}недостаточно данных{{end}}</div></div>
</div>
{{if .SpeedError}}<div class="warn"><b>Скорость измерена не полностью:</b> {{.SpeedError}}. {{if .SpeedSkipped}}Измерение скорости пропущено.{{end}}</div>{{end}}
<h2>Задержка и потери (ICMP)</h2>
{{if .PingRows}}
<table><thead><tr><th>Узел</th><th>Отправлено</th><th>Ответов</th><th>Потери</th><th>Среднее</th><th>Мин…макс</th><th>Jitter</th><th>Ошибка</th></tr></thead><tbody>{{range .PingRows}}<tr><td class="mono">{{.Host}}</td><td>{{.Sent}}</td><td>{{.Recv}}</td><td>{{.Loss}}</td><td>{{.Avg}}</td><td>{{.MinMax}}</td><td>{{.Jitter}}</td><td>{{.Error}}</td></tr>{{end}}</tbody></table>
{{else}}<div class="note">ICMP-проверка не выполнялась: адаптер не подключён, внешняя сеть недоступна или проверка прервана.</div>{{end}}
{{if .PingNote}}<div class="note">{{.PingNote}}</div>{{end}}
<p class="small">Jitter — среднее абсолютное изменение RTT между соседними успешными пробами без пропуска; при потере серия сбрасывается. ICMP-потери не равны потере интернета.</p>
<h2>DNS и TCP-доступность</h2>
{{if .DNSRows}}
<table><thead><tr><th>Имя</th><th>Время</th><th>Адреса</th><th>Ошибка</th></tr></thead><tbody>{{range .DNSRows}}<tr><td class="mono">{{.Host}}</td><td>{{.Time}}</td><td class="mono">{{.Addresses}}</td><td>{{.Error}}</td></tr>{{end}}</tbody></table>
{{else}}<div class="note">DNS-проверка не выполнялась.</div>{{end}}
{{if .TCPRows}}
<table><thead><tr><th>TCP-цель</th><th>Время</th><th>Результат</th></tr></thead><tbody>{{range .TCPRows}}<tr><td class="mono">{{.Target}}</td><td>{{.Time}}</td><td>{{.Result}}</td></tr>{{end}}</tbody></table>
{{else}}<div class="note">TCP-проверка не выполнялась.</div>{{end}}
<h2>Скорость</h2>
{{if .SpeedSkipped}}<div class="note"><b>Тест скорости и bufferbloat не запускались.</b>{{if .SpeedSkipNote}} Причина: {{.SpeedSkipNote}}.{{end}} Когда подключение не подтверждено, скорость не измеряется.</div>{{end}}
<p class="small">Сервер: {{.SpeedName}} · {{.SpeedEndpoint}}. Объём ограничен; при быстром канале тест останавливается по времени, поэтому это не гарантированный максимум тарифа.</p>
<div class="grid">
<div class="card"><div class="label">Скачивание</div><div class="value">{{.SpeedDown}}</div><div class="sub">{{if .SpeedDownMeta}}{{.SpeedDownMeta}}{{else}}нет данных{{end}}</div></div>
<div class="card"><div class="label">Отдача</div><div class="value">{{.SpeedUp}}</div><div class="sub">{{if .SpeedUpMeta}}{{.SpeedUpMeta}}{{else}}нет данных{{end}}</div></div>
</div>
<h2>Bufferbloat: задержка под нагрузкой</h2>
{{if .SpeedSkipped}}
<div class="note"><b>Bufferbloat не измерялся.</b>{{if .SpeedSkipNote}} {{.SpeedSkipNote}}.{{end}} Задержка под нагрузкой измеряется только вместе со скоростью.</div>
{{else if .BQSufficient}}
<p class="small">Одинаковый probe ({{.BQProtocol}}) в покое, во время скачивания и во время отдачи. Показана медиана, p95 и число валидных проб. Рост задержки под нагрузкой может влиять на звонки и игры; источник ограничения не установлен.</p>
<table><thead><tr><th>Фаза</th><th>Задержка</th></tr></thead><tbody><tr><td>Без нагрузки</td><td>{{.BQIdle}}</td></tr><tr><td>При скачивании</td><td>{{.BQDown}} · изменение <b>{{.BQDownDelta}}</b>{{if .BQDownLabel}} ({{.BQDownLabel}}){{end}}</td></tr><tr><td>При отдаче</td><td>{{.BQUpload}} · изменение <b>{{.BQUploadDelta}}</b>{{if .BQUploadLabel}} ({{.BQUploadLabel}}){{end}}</td></tr></tbody></table>
<p class="small">Шкала только описательная: до 15 мс — небольшой рост, 15–50 — заметный, 50–100 — значительный, более 100 — сильный. Оценка A–F не используется; «виноват провайдер» из этих данных не следует.</p>
{{else}}
<div class="note"><b>Недостаточно данных для оценки bufferbloat.</b> {{.BQNote}}</div>
<table><thead><tr><th>Фаза</th><th>Задержка</th></tr></thead><tbody><tr><td>Без нагрузки</td><td>{{.BQIdle}}</td></tr><tr><td>При скачивании</td><td>{{.BQDown}}</td></tr><tr><td>При отдаче</td><td>{{.BQUpload}}</td></tr></tbody></table>
{{end}}
<h2>Что важно знать</h2>
<ul>{{range .Notes}}<li>{{.}}</li>{{end}}</ul>
<footer>Diagnorium {{.Version}} · сетевой тест · отчёт сохранён только на этом компьютере · не является заключением о качестве услуги связи.</footer>
</main></body></html>`,
	"/*{{REPORT_STYLE}}*/", reportstyle.MonitorCSS, 1)))
