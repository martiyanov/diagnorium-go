package netcheck

import (
	"fmt"
	"html/template"
	"math"
	"strings"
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
}

func fmtN(v float64, digits int) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return "—"
	}
	s := fmt.Sprintf("%.*f", digits, v)
	if digits > 0 {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	return strings.ReplaceAll(s, ".", ",")
}

func bqStat(s LatencyStats) string {
	if s.Count == 0 {
		return "—"
	}
	return fmtN(s.MedianMs, 1) + " мс (медиана) · p95 " + fmtN(s.P95Ms, 1) + " мс · n=" + fmt.Sprintf("%d", s.Count)
}

func deltaString(delta *float64) string {
	if delta == nil {
		return "—"
	}
	v := *delta
	if v > 0 {
		return "+" + fmtN(v, 1) + " мс"
	}
	if v < 0 {
		return "−" + fmtN(math.Abs(v), 1) + " мс"
	}
	return "0 мс"
}

// RenderHTML produces a standalone, script-free network-test report. No
// external resources are referenced; the file can be opened offline.
func RenderHTML(res Result, version string) ([]byte, error) {
	if version == "" {
		version = res.Version
	}
	v := reportView{Version: version, When: res.StartedAt.Local().Format("02.01.2006 15:04:05"), Duration: fmtN(res.DurationSeconds, 1), Summary: Summary(res)}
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

	pingOK, pingTotal := 0, len(res.Ping)
	for _, p := range res.Ping {
		row := pingRow{Host: p.Host, Sent: fmt.Sprintf("%d", p.Sent), Recv: fmt.Sprintf("%d", p.Received), Loss: fmtN(p.LossPercent, 0) + "%", Avg: "—", MinMax: "—", Jitter: "—", Error: p.Error}
		if p.Received > 0 {
			pingOK++
			row.Avg = fmtN(p.AvgMs, 1) + " мс"
			row.MinMax = fmtN(p.MinMs, 1) + "…" + fmtN(p.MaxMs, 1) + " мс"
			row.Jitter = fmtN(p.JitterMs, 1) + " мс"
		}
		v.PingRows = append(v.PingRows, row)
	}
	v.PingCard = fmt.Sprintf("%d из %d узлов ответили", pingOK, pingTotal)
	if pingTotal > 0 && pingOK == 0 {
		v.PingNote = "ICMP не получил ответов. Провайдер или сеть может блокировать ICMP; это не обязательно потеря интернета — смотрите DNS и TCP."
	}
	if len(res.Ping) > 0 && res.Ping[0].Received > 0 {
		v.PingCard = res.Ping[0].Host + ": " + fmtN(res.Ping[0].AvgMs, 1) + " мс, потери " + fmtN(res.Ping[0].LossPercent, 0) + "%"
	}

	dnsOK := 0
	for _, d := range res.DNS {
		if d.Error == "" {
			dnsOK++
		}
		v.DNSRows = append(v.DNSRows, dnsRow{Host: d.Host, Time: fmtN(d.DurationMs, 0) + " мс", Addresses: strings.Join(d.Addresses, ", "), Error: d.Error})
	}
	v.DNSCard = fmt.Sprintf("%d из %d имён разрешились", dnsOK, len(res.DNS))

	tcpOK := 0
	for _, t := range res.TCP {
		if t.OK {
			tcpOK++
		}
		v.TCPRows = append(v.TCPRows, tcpRow{Target: t.Target, Time: fmtN(t.DurationMs, 0) + " мс", Result: map[bool]string{true: "подключение OK", false: "ошибка: " + t.Error}[t.OK]})
	}
	v.TCPCard = fmt.Sprintf("%d из %d TCP:443 доступны", tcpOK, len(res.TCP))

	if res.Speed.Skipped {
		v.SpeedDown, v.SpeedUp = "—", "—"
	} else {
		if res.Speed.DownloadBytes > 0 {
			v.SpeedDown = fmtN(res.Speed.DownloadMbps, 1) + " Мбит/с"
			v.SpeedDownMeta = fmt.Sprintf("скачано %.1f МБ за %.1f с", float64(res.Speed.DownloadBytes)/(1<<20), res.Speed.DownloadSeconds)
		} else {
			v.SpeedDown = "—"
		}
		if res.Speed.UploadBytes > 0 {
			v.SpeedUp = fmtN(res.Speed.UploadMbps, 1) + " Мбит/с"
			v.SpeedUpMeta = fmt.Sprintf("отправлено %.1f МБ за %.1f с", float64(res.Speed.UploadBytes)/(1<<20), res.Speed.UploadSeconds)
		} else {
			v.SpeedUp = "—"
		}
		var errs []string
		if res.Speed.DownloadError != "" {
			errs = append(errs, "скачивание: "+res.Speed.DownloadError)
		}
		if res.Speed.UploadError != "" {
			errs = append(errs, "отправка: "+res.Speed.UploadError)
		}
		v.SpeedError = strings.Join(errs, "; ")
	}

	v.Problems = res.Problems
	v.Notes = []string{
		"Тест запускается только вручную. Пакеты идут на собственный endpoint Diagnorium (diagnorium.ru/netcheck) и публичные адреса 1.1.1.1, 8.8.8.8, 9.9.9.9, ya.ru, google.com; эти адресаты видят ваш внешний IP. Отчёт остаётся локально.",
		"До ~40 МБ трафика; endpoint не сохраняет тела запросов. Скорость измеряется в пределах лимита и времени, а не как гарантированный максимум тарифа.",
		"ICMP-потери могут быть блокировкой ICMP, а не потерей интернета. Скорость и задержка зависят от Wi-Fi, VPN, фоновых загрузок и тарифа — это ориентир, а не вывод «виноват провайдер». Bufferbloat — рост задержки под нагрузкой на одинаковом probe; оценка A–F не используется, источник ограничения не устанавливается.",
	}

	var b strings.Builder
	if err := netReportTemplate.Execute(&b, v); err != nil {
		return nil, err
	}
	return []byte(b.String()), nil
}

var netReportTemplate = template.Must(template.New("netcheck-report").Parse(`<!doctype html>
<html lang="ru">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Diagnorium — проверка сети</title>
<style>
:root{--paper:#F7F4EA;--ink:#20211E;--muted:#64655f;--line:#d9d5c8;--lime:#D8F45B;--card:#fffdf6;--red:#b42318}
*{box-sizing:border-box}body{margin:0;background:var(--paper);color:var(--ink);font:15px/1.5 -apple-system,BlinkMacSystemFont,"Segoe UI",Arial,sans-serif}
main{max-width:980px;margin:0 auto;padding:36px 22px 60px}
header{border-bottom:2px solid var(--ink);padding-bottom:18px;margin-bottom:22px}
.kicker{font:700 11px/1.2 ui-monospace,SFMono-Regular,Consolas,monospace;letter-spacing:.08em;text-transform:uppercase;color:var(--muted)}
h1{font-size:32px;line-height:1.15;margin:8px 0}h2{font-size:18px;margin:26px 0 10px}
.badge{display:inline-block;background:var(--lime);border:1px solid var(--ink);padding:3px 8px;font:600 12px/1.3 ui-monospace,Consolas,monospace}
.meta{display:flex;gap:18px;flex-wrap:wrap;margin-top:12px;color:var(--muted);font-size:13px}
.grid{display:grid;grid-template-columns:repeat(auto-fit,minmax(190px,1fr));gap:10px}
.card{border:1px solid var(--line);background:var(--card);padding:12px 14px}
.card .label{font:700 10px/1.2 ui-monospace,Consolas,monospace;letter-spacing:.06em;text-transform:uppercase;color:var(--muted);margin-bottom:5px}
.card .value{font-size:21px;font-weight:650;line-height:1.25}.card .sub{font-size:12px;color:var(--muted);margin-top:3px}
table{border-collapse:collapse;width:100%;font-size:13px;background:var(--card);margin-top:8px}th,td{border-bottom:1px solid var(--line);padding:6px 7px;text-align:left;vertical-align:top}
th{font-size:11px;text-transform:uppercase;letter-spacing:.04em;color:var(--muted);font-weight:700}
.note{border-left:4px solid var(--lime);background:#fffbe7;padding:12px 14px;margin:16px 0;font-size:14px}
.summary{border:1px solid var(--ink);background:#fffbe7;padding:14px 18px 15px;margin:0 0 18px}
.summary .label{font:700 10px/1.2 ui-monospace,Consolas,monospace;letter-spacing:.08em;text-transform:uppercase;color:var(--muted);margin-bottom:5px}
.summary p{margin:0;font-size:16px;line-height:1.5}
.warn{border-left:4px solid var(--red);background:#fff4f0;padding:12px 14px;margin:16px 0;font-size:14px}
ul{margin:6px 0;padding-left:20px}li{margin:4px 0}.small{font-size:12px;color:var(--muted)}
.mono{font-family:ui-monospace,SFMono-Regular,Consolas,monospace}footer{margin-top:30px;border-top:1px solid var(--line);padding-top:14px;font-size:12px;color:var(--muted)}
@media print{body{background:#fff}main{max-width:none}.card,table{break-inside:avoid}}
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
<table><thead><tr><th>Узел</th><th>Отправлено</th><th>Ответов</th><th>Потери</th><th>Среднее</th><th>Мин…макс</th><th>Jitter</th><th>Ошибка</th></tr></thead><tbody>{{range .PingRows}}<tr><td class="mono">{{.Host}}</td><td>{{.Sent}}</td><td>{{.Recv}}</td><td>{{.Loss}}</td><td>{{.Avg}}</td><td>{{.MinMax}}</td><td>{{.Jitter}}</td><td>{{.Error}}</td></tr>{{end}}</tbody></table>
{{if .PingNote}}<div class="note">{{.PingNote}}</div>{{end}}
<p class="small">Jitter — среднее абсолютное изменение RTT между соседними успешными пробами без пропуска; при потере серия сбрасывается. ICMP-потери не равны потере интернета.</p>
<h2>DNS и TCP-доступность</h2>
<table><thead><tr><th>Имя</th><th>Время</th><th>Адреса</th><th>Ошибка</th></tr></thead><tbody>{{range .DNSRows}}<tr><td class="mono">{{.Host}}</td><td>{{.Time}}</td><td class="mono">{{.Addresses}}</td><td>{{.Error}}</td></tr>{{end}}</tbody></table>
<table><thead><tr><th>TCP-цель</th><th>Время</th><th>Результат</th></tr></thead><tbody>{{range .TCPRows}}<tr><td class="mono">{{.Target}}</td><td>{{.Time}}</td><td>{{.Result}}</td></tr>{{end}}</tbody></table>
<h2>Скорость</h2>
<p class="small">Сервер: {{.SpeedName}} · {{.SpeedEndpoint}}. Объём ограничен; при быстром канале тест останавливается по времени, поэтому это не гарантированный максимум тарифа.</p>
<div class="grid">
<div class="card"><div class="label">Скачивание</div><div class="value">{{.SpeedDown}}</div><div class="sub">{{if .SpeedDownMeta}}{{.SpeedDownMeta}}{{else}}нет данных{{end}}</div></div>
<div class="card"><div class="label">Отдача</div><div class="value">{{.SpeedUp}}</div><div class="sub">{{if .SpeedUpMeta}}{{.SpeedUpMeta}}{{else}}нет данных{{end}}</div></div>
</div>
<h2>Bufferbloat: задержка под нагрузкой</h2>
{{if .BQSufficient}}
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
</main></body></html>
`))
