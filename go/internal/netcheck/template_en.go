package netcheck

import (
	"html/template"
	"strings"

	"github.com/martiyanov/diagnorium-go/internal/reportstyle"
)

// netReportTemplateEN is the English counterpart of netReportTemplate. Both
// keep the same markup and CSS; only the human-facing text and lang differ.
var netReportTemplateEN = template.Must(template.New("netcheck-report-en").Parse(strings.Replace(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Diagnorium — network check</title>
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
<div class="kicker">Diagnorium · network check</div>
<h1>What is going on with the internet</h1>
<div><span class="badge">NETCHECK</span><span class="small" style="margin-left:8px">manual only · local report</span></div>
<div class="meta"><span>Time: {{.When}}</span><span>Duration: {{.Duration}} s</span><span>Version: {{.Version}}</span>{{if .BQProtocol}}<span>Probe: {{.BQProtocol}}</span>{{end}}</div>
</header>
{{if .Summary}}<div class="summary"><div class="label">Summary</div><p>{{.Summary}}</p></div>{{end}}
{{if .Problems}}<div class="warn"><b>Issues:</b><ul>{{range .Problems}}<li>{{.}}</li>{{end}}</ul></div>{{end}}
<p>This is a one-off connection check started at your request. It does not run in the background and is not part of other Diagnorium checks. Below are the measured facts; no cause is assigned.</p>
{{if .ChainRows}}
<h2>Connection</h2>
<p class="small">Chain: Computer → Router → External network → DNS. The check is local: it shows which links answered but does not prove exactly where the break is.</p>
<table class="chain"><thead><tr><th>Link</th><th>Status</th><th>What is visible</th></tr></thead><tbody>{{range .ChainRows}}<tr><td>{{.Title}}</td><td><span class="chain-state chain-{{.State}}">{{.StateLabel}}</span></td><td><b>{{.Summary}}</b>{{if .Detail}}<br><span class="chain-detail">{{.Detail}}</span>{{end}}</td></tr>{{end}}</tbody></table>
{{if .Observation}}<div class="note"><b>Observation:</b> {{.Observation}}</div>{{end}}
{{if .WhatToDo}}<h2>What to do</h2><ol class="todo">{{range .WhatToDo}}<li>{{.}}</li>{{end}}</ol>{{end}}
{{if .HowToCheck}}<h2>How to check the result</h2><p class="small">Repeat the check under the same conditions after the actions above. The expected outcome is a guide, not a guarantee: local measurements do not assign a culprit.</p><ol class="todo">{{range .HowToCheck}}<li>{{.}}</li>{{end}}</ol>{{end}}
{{if .Facts}}<h3 class="subhead">Facts</h3><ul>{{range .Facts}}<li>{{.}}</li>{{end}}</ul>{{end}}
{{end}}
<h2>Summary</h2>
<div class="grid">
<div class="card"><div class="label">Ping / ICMP</div><div class="value">{{.PingCard}}</div><div class="sub">up to 3 hosts, 8 probes each; loss and jitter are in the table</div></div>
<div class="card"><div class="label">DNS</div><div class="value">{{.DNSCard}}</div><div class="sub">system resolver</div></div>
<div class="card"><div class="label">TCP :443</div><div class="value">{{.TCPCard}}</div><div class="sub">port availability</div></div>
<div class="card"><div class="label">Download</div><div class="value">{{.SpeedDown}}</div><div class="sub">{{if .SpeedDownMeta}}{{.SpeedDownMeta}}{{else}}not measured{{end}}</div></div>
<div class="card"><div class="label">Upload</div><div class="value">{{.SpeedUp}}</div><div class="sub">{{if .SpeedUpMeta}}{{.SpeedUpMeta}}{{else}}not measured{{end}}</div></div>
<div class="card"><div class="label">Latency under load</div><div class="value">{{if .BQSufficient}}{{if .BQUploadDelta}}upload: {{.BQUploadDelta}}{{else}}—{{end}}{{else}}—{{end}}</div><div class="sub">{{if .BQSufficient}}{{.BQUploadLabel}}; source not established{{else}}not enough data{{end}}</div></div>
</div>
{{if .SpeedError}}<div class="warn"><b>Speed was not fully measured:</b> {{.SpeedError}}. {{if .SpeedSkipped}}Speed measurement was skipped.{{end}}</div>{{end}}
<h2>Latency and loss (ICMP)</h2>
{{if .PingRows}}
<table><thead><tr><th>Host</th><th>Sent</th><th>Replies</th><th>Loss</th><th>Average</th><th>Min…max</th><th>Jitter</th><th>Error</th></tr></thead><tbody>{{range .PingRows}}<tr><td class="mono">{{.Host}}</td><td>{{.Sent}}</td><td>{{.Recv}}</td><td>{{.Loss}}</td><td>{{.Avg}}</td><td>{{.MinMax}}</td><td>{{.Jitter}}</td><td>{{.Error}}</td></tr>{{end}}</tbody></table>
{{else}}<div class="note">The ICMP check did not run: the adapter is not connected, the external network is unreachable or the check was interrupted.</div>{{end}}
{{if .PingNote}}<div class="note">{{.PingNote}}</div>{{end}}
<p class="small">Jitter is the average absolute RTT change between adjacent successful probes without a gap; after a loss the series restarts. ICMP loss does not equal a loss of internet.</p>
<h2>DNS and TCP availability</h2>
{{if .DNSRows}}
<table><thead><tr><th>Name</th><th>Time</th><th>Addresses</th><th>Error</th></tr></thead><tbody>{{range .DNSRows}}<tr><td class="mono">{{.Host}}</td><td>{{.Time}}</td><td class="mono">{{.Addresses}}</td><td>{{.Error}}</td></tr>{{end}}</tbody></table>
{{else}}<div class="note">The DNS check did not run.</div>{{end}}
{{if .TCPRows}}
<table><thead><tr><th>TCP target</th><th>Time</th><th>Result</th></tr></thead><tbody>{{range .TCPRows}}<tr><td class="mono">{{.Target}}</td><td>{{.Time}}</td><td>{{.Result}}</td></tr>{{end}}</tbody></table>
{{else}}<div class="note">The TCP check did not run.</div>{{end}}
<h2>Speed</h2>
{{if .SpeedSkipped}}<div class="note"><b>Speed and bufferbloat tests did not run.</b>{{if .SpeedSkipNote}} Reason: {{.SpeedSkipNote}}.{{end}} When the connection is not confirmed, speed is not measured.</div>{{end}}
<p class="small">Server: {{.SpeedName}} · {{.SpeedEndpoint}}. Volume is limited; on a fast connection the test stops by time, so this is not a guaranteed maximum of your plan.</p>
<div class="grid">
<div class="card"><div class="label">Download</div><div class="value">{{.SpeedDown}}</div><div class="sub">{{if .SpeedDownMeta}}{{.SpeedDownMeta}}{{else}}no data{{end}}</div></div>
<div class="card"><div class="label">Upload</div><div class="value">{{.SpeedUp}}</div><div class="sub">{{if .SpeedUpMeta}}{{.SpeedUpMeta}}{{else}}no data{{end}}</div></div>
</div>
<h2>Bufferbloat: latency under load</h2>
{{if .SpeedSkipped}}
<div class="note"><b>Bufferbloat was not measured.</b>{{if .SpeedSkipNote}} {{.SpeedSkipNote}}.{{end}} Latency under load is measured only together with speed.</div>
{{else if .BQSufficient}}
<p class="small">Same probe ({{.BQProtocol}}) at idle, during download and during upload. Median, p95 and the valid probe count are shown. The rise in latency under load can affect calls and games; the source of the limitation is not established.</p>
<table><thead><tr><th>Phase</th><th>Latency</th></tr></thead><tbody><tr><td>Idle</td><td>{{.BQIdle}}</td></tr><tr><td>During download</td><td>{{.BQDown}} · change <b>{{.BQDownDelta}}</b>{{if .BQDownLabel}} ({{.BQDownLabel}}){{end}}</td></tr><tr><td>During upload</td><td>{{.BQUpload}} · change <b>{{.BQUploadDelta}}</b>{{if .BQUploadLabel}} ({{.BQUploadLabel}}){{end}}</td></tr></tbody></table>
<p class="small">The scale is descriptive only: up to 15 ms — small increase, 15–50 — noticeable, 50–100 — significant, over 100 — large. No A–F grade is used; “the provider is at fault” does not follow from this data.</p>
{{else}}
<div class="note"><b>Not enough data to assess bufferbloat.</b> {{.BQNote}}</div>
<table><thead><tr><th>Phase</th><th>Latency</th></tr></thead><tbody><tr><td>Idle</td><td>{{.BQIdle}}</td></tr><tr><td>During download</td><td>{{.BQDown}}</td></tr><tr><td>During upload</td><td>{{.BQUpload}}</td></tr></tbody></table>
{{end}}
<h2>What is important to know</h2>
<ul>{{range .Notes}}<li>{{.}}</li>{{end}}</ul>
<footer>Diagnorium {{.Version}} · network test · the report is saved only on this computer · not a conclusion about the quality of your connection service.</footer>
</main></body></html>`,
	"/*{{REPORT_STYLE}}*/", reportstyle.MonitorCSS, 1)))
