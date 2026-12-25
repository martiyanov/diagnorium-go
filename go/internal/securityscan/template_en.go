package securityscan

import (
	"strings"

	"github.com/martiyanov/diagnorium-go/internal/reportstyle"
)

// secPageTemplateEN is the English counterpart of secPageTemplate. Both keep
// the same markup and CSS; only the human-facing text and lang differ.
var secPageTemplateEN = strings.Replace(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'; font-src data:; base-uri 'none'; form-action 'none'">
<title>Services and connections check — Diagnorium</title>
<style>
/*{{REPORT_STYLE}}*/
</style>
</head>
<body>
<div class="page">
<header class="top">
  <div class="brand"><i>D</i>Diagnorium</div>
  <div class="meta">Services and network report<br>{{.Meta}}</div>
</header>
<main>
<h1>{{.Headline}}</h1>
<p class="lead">{{.Lead}}</p>
<p class="passport">{{.Counts}}</p>

{{if .Notes}}
<section>
<h2>What is worth checking</h2>
{{range .Notes}}
<article class="issue">
  <p class="tag">{{.Tag}}</p>
  <h3>{{.Title}}</h3>
  <p>{{.What}}</p>
  {{if .Items}}<div class="items">{{range .Items}}<div class="item"><span class="name">{{.Title}}</span><span class="path">{{.Detail}}</span></div>{{end}}</div>{{end}}
  {{if .More}}<p class="detail">{{.More}}</p>{{end}}
  {{if .Action}}<div class="action"><b>What to do</b><p>{{.Action}}</p></div>{{end}}
  {{if .Check}}<div class="action check"><b>How to check the result</b><p>{{.Check}}</p></div>{{end}}
</article>
{{end}}
</section>
{{end}}

{{if .OKLine}}
<section class="ok">
  <h2>No other problems found</h2>
  <p>{{.OKLine}}</p>
</section>
{{end}}

{{if .NotChecked}}
<section>
<h2>What could not be determined</h2>
<ul class="small">
{{range .NotChecked}}<li>{{.}}</li>{{end}}
</ul>
</section>
{{end}}

{{if .Tech}}
<details>
<summary>Details for a specialist</summary>
<table>
{{range .Tech}}<tr><td>{{.Label}}</td><td>{{.Value}}</td></tr>{{end}}
</table>
</details>
{{end}}

<footer>
This is a snapshot at the time of the check, not a security assessment. Diagnorium only reads data and changes nothing. The report contains paths and network addresses — do not publish it unless necessary. Version {{.Version}}.
</footer>
</main>
</div>
</body>
</html>`,
	"/*{{REPORT_STYLE}}*/", reportstyle.ConciseCSS, 1)

// securityTemplateEN is the English counterpart of securityTemplate.
var securityTemplateEN = `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="referrer" content="no-referrer">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'; img-src data:; base-uri 'none'; form-action 'none'; object-src 'none'">
<title>Services and connections check — Diagnorium</title>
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
  <div class="kicker">Diagnorium · services and connections check</div>
  <h1>Security status and network activity</h1>
  <p class="lead">A snapshot of services, drivers, root certificates and network connections. This is not an antivirus check: Diagnorium shows facts worth checking and does not determine whether programs are malicious.</p>
  <div class="meta"><span>Snapshot: {{.GeneratedAtLocal}}</span><span>Duration: {{printf "%.2f" .DurationSec}} s</span><span>Rights: {{if .Elevated}}administrator{{else}}standard{{end}}</span><span>Schema: {{.SchemaVersion}}</span></div>

  <div class="notice"><strong>Not a verdict and not “the system is safe”.</strong> An open port does not necessarily mean access from the internet; a self-signed or long-lived root certificate does not prove interception; an unfamiliar service or driver may be legitimate. The report does not replace antivirus, a specialist's review or checking network settings.</div>

  <div class="stats">
    <div class="stat"><b>{{if .HasData "security.services"}}{{.Summary.Services}}{{else}}—{{end}}</b><span>{{if .HasData "security.services"}}Windows services<br>running: {{.Summary.RunningServices}}{{else}}services: no data{{end}}</span></div>
    <div class="stat"><b>{{if .HasData "security.drivers"}}{{.Summary.Drivers}}{{else}}—{{end}}</b><span>{{if .HasData "security.drivers"}}system drivers<br>running: {{.Summary.RunningDrivers}}{{else}}drivers: no data{{end}}</span></div>
    <div class="stat"><b>{{if .HasData "security.certificates"}}{{.Summary.RootCertificates}}{{else}}—{{end}}</b><span>{{if .HasData "security.certificates"}}root certificate entries<br>user: {{.Summary.UserRootCertificates}}, computer: {{.Summary.MachineRootCertificates}}; unique: {{.Summary.UniqueRootCertificates}}{{else}}certificates: no data{{end}}</span></div>
    <div class="stat"><b>{{if .HasData "security.endpoints"}}{{.Summary.TCPListeners}}{{else}}—{{end}}</b><span>{{if .HasData "security.endpoints"}}TCP listeners{{else}}network: no data{{end}}</span></div>
    <div class="stat"><b>{{if .HasData "security.endpoints"}}{{.Summary.TCPConnections}}{{else}}—{{end}}</b><span>{{if .HasData "security.endpoints"}}TCP connections (ESTABLISHED){{else}}network: no data{{end}}</span></div>
    <div class="stat"><b>{{if .HasData "security.endpoints"}}{{.Summary.UDPEndpoints}}{{else}}—{{end}}</b><span>{{if .HasData "security.endpoints"}}UDP endpoints{{else}}network: no data{{end}}</span></div>
  </div>

  <h2>What was checked</h2>
  <div class="tablewrap"><table>
    <thead><tr><th>Check</th><th>Status</th><th>Entries</th><th>Time</th><th>Note</th></tr></thead>
    <tbody>{{range .Modules}}<tr><td>{{.Title}}</td><td><span class="tag {{if eq .Status "ok"}}ok{{else if eq .Status "partial"}}warn{{else}}bad{{end}}">{{status .Status}}</span></td><td>{{if or (eq .Status "ok") (eq .Status "partial")}}{{.Count}}{{else}}—{{end}}</td><td class="mono">{{.DurationMS}} ms</td><td>{{if .Error}}<strong>Error:</strong> {{.Error}}<br>{{end}}{{range .Notes}}{{.}} {{end}}</td></tr>{{end}}</tbody>
  </table></div>
  <p class="small">This slice does not include: executable signatures, antivirus and firewall state, proxy settings, tasks and extended startup, WFP/NDIS filters and Performance Scan. That is the next stage. Administrator rights are not required; some process paths may be unavailable and are then marked as “access denied”.</p>

  {{if or .Summary.ServicesOutsideWindows .Summary.DriversOutsideWindows .Summary.LongLivedRootCertificates .Summary.UnknownProcessPaths}}
  <h2>Facts usually looked at first</h2>
  <p class="small">These are simply facts for manual review, not a risk assessment.</p>
  <div class="facts">
    <div class="fact"><b>{{.Summary.ServicesOutsideWindows}}</b><span>services with a path outside the Windows folder</span></div>
    <div class="fact"><b>{{.Summary.DriversOutsideWindows}}</b><span>drivers with a path outside the Windows folder</span></div>
    <div class="fact"><b>{{.Summary.LongLivedRootCertificates}}</b><span>root certificates valid until 2050 or later</span></div>
    <div class="fact"><b>{{.Summary.UnknownProcessPaths}}</b><span>network entries without a determined process path</span></div>
  </div>
  {{end}}

  <h2>Windows services <small>{{.Summary.Services}} entries</small></h2>
  <p class="small">Name, state, start mode, account and executable path from WMI. Launch arguments are not saved: the path is extracted up to .exe/.sys; if it cannot be extracted reliably, the path is not shown. This is not a signature check.</p>
  <div class="tablewrap"><table>
    <thead><tr><th>Name</th><th>Display name</th><th>State</th><th>Start</th><th>Account</th><th>Executable path</th></tr></thead>
    <tbody>{{range .Services}}<tr><td class="mono">{{.Name}}</td><td>{{orDash .DisplayName}}</td><td>{{svcState .State}}</td><td>{{orDash .StartMode}}</td><td class="mono">{{orDash .StartName}}</td><td class="path mono">{{orDash .PathName}}{{if .PathUnconfirmed}} <span class="tag warn">path not recognised</span>{{end}}</td></tr>{{end}}</tbody>
  </table></div>

  <h2>System drivers <small>{{.Summary.Drivers}} entries</small></h2>
  <p class="small">System drivers from Win32_SystemDriver. Signature and publisher are not checked in this slice.</p>
  <div class="tablewrap"><table>
    <thead><tr><th>Name</th><th>Display name</th><th>State</th><th>Start</th><th>Type</th><th>Driver path</th></tr></thead>
    <tbody>{{range .Drivers}}<tr><td class="mono">{{.Name}}</td><td>{{orDash .DisplayName}}</td><td>{{svcState .State}}</td><td>{{orDash .StartMode}}</td><td class="mono">{{orDash .ServiceType}}</td><td class="path mono">{{orDash .PathName}}{{if .PathUnconfirmed}} <span class="tag warn">path not recognised</span>{{end}}</td></tr>{{end}}</tbody>
  </table></div>

  <h2>Root certificates <small>{{.Summary.RootCertificates}} entries</small></h2>
  <p class="small">Trusted root stores CurrentUser\Root and LocalMachine\Root only. Private keys are not read. “Subject equals Issuer” is a fact about the certificate, not a sign of an attack; the same name does not prove it is self-signed.</p>
  <details><summary>Show certificate table</summary><div class="tablewrap"><table>
    <thead><tr><th>Store</th><th>Subject</th><th>Issuer</th><th>Valid until</th><th>Thumbprint</th><th>Subject equals Issuer</th></tr></thead>
    <tbody>{{range .Certificates}}<tr><td>{{store .Store}}</td><td>{{.Subject}}</td><td>{{.Issuer}}</td><td class="mono">{{orDash .NotAfter}}</td><td class="mono">{{.Thumbprint}}</td><td>{{yesNo .SubjectIssuerMatch}}</td></tr>{{end}}</tbody>
  </table></div></details>

  <h2>TCP and UDP <small>{{.Summary.TCPListeners}} listeners · {{.Summary.TCPConnections}} established · {{.Summary.TCPOtherStates}} other TCP · {{.Summary.UDPEndpoints}} UDP</small></h2>
  <p class="small">GetExtendedTcpTable / GetExtendedUdpTable tables (IPv4 and IPv6) and PID-to-process mapping. No reverse DNS was done and no connections were made. A PID may have been reused between reading the table and the process path.</p>
  <details open><summary>Show network entries</summary><div class="tablewrap"><table>
    <thead><tr><th>Protocol</th><th>State</th><th>Local address</th><th>Remote address</th><th>PID</th><th>Process</th><th>Process path</th></tr></thead>
    <tbody>{{range .Endpoints}}<tr><td class="mono">{{.Protocol}} {{.Family}}</td><td>{{state .State}}</td><td class="mono">{{addr .LocalAddress .LocalPort}}</td><td class="mono">{{if .RemoteAddress}}{{addr .RemoteAddress .RemotePort}}{{else}}—{{end}}</td><td class="mono">{{.PID}}</td><td>{{orDash .ProcessName}}</td><td class="path mono">{{orDash .ProcessPath}}{{if .PathStatus}} <span class="tag warn">{{pathStatus .PathStatus}}</span>{{end}}</td></tr>{{end}}</tbody>
  </table></div></details>

  <section class="next">
    <h2>What to do about it</h2>
    <p>If there are services, drivers, certificates or listeners you do not recognise, do not draw conclusions from a single name or open port. Check the purpose and publisher; if in doubt, run an antivirus scan through Windows Security or another official scanner, and contact a specialist if needed; at a work computer — your security team.</p>
    <p>If you have reason to suspect surveillance, do not work with sensitive data on this computer; disconnect the network if necessary. Diagnorium does not delete anything, stop services or change the system.</p>
    {{if .NoFindings}}<p><b>No changes needed.</b> The checks completed with no findings. This is not an antivirus check or a security assessment.</p>{{end}}
    <p><b>How to check the result.</b> After updating, removing or configuring an unfamiliar program, run the check again: the number of unfamiliar services, drivers, certificates and network entries should go down. If you checked a file signature, the signer name should match the program's publisher. An entry in the list does not prove maliciousness and is not a verdict.</p>
    <p class="small">{{range .Notes}}{{.}}<br>{{end}}</p>
  </section>
  <div class="footer"><span>Diagnorium · services and connections check · local file</span><span>no server upload · no external requests</span></div>
</div>
</body>
</html>`
