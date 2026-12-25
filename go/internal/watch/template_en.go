package watch

import (
	"html/template"
	"strings"

	"github.com/martiyanov/diagnorium-go/internal/reportstyle"
)

// reportTemplateEN is the English counterpart of reportTemplate. Both keep the
// same markup and CSS; only the human-facing text and lang differ.
var reportTemplateEN = template.Must(template.New("watch-report-en").Parse(strings.Replace(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Diagnorium Watch — episode {{.Episode.ID}}</title>
<style>
/*{{REPORT_STYLE}}*/
.advice{border:1px solid var(--line);border-left:4px solid var(--accent);border-radius:4px;background:var(--surface);padding:12px 15px;margin:10px 0}
.advice h3{font-family:var(--sans);font-size:16px;line-height:1.3;font-weight:650;margin:0 0 6px;color:var(--ink)}
.advice p{margin:0 0 6px;font-size:14px}
.advice p:last-child{margin-bottom:0}
.advice b{font-family:var(--mono);font-size:10.5px;font-weight:500;letter-spacing:.05em;text-transform:uppercase;color:var(--accent)}
.advice p.check b{color:var(--muted)}
.advice-note{font-size:12.5px;color:var(--muted);margin:0 0 8px}
.advice-none{border:1px solid var(--line);border-left:4px solid var(--accent);border-radius:4px;background:var(--surface);padding:12px 15px;margin:10px 0;font-size:14px;color:var(--text)}
</style>
</head>
<body><main>
<header>
<div class="kicker">Diagnorium Watch · episode recording</div>
<h1>What was happening when it started to slow down</h1>
<div><span class="badge">EPISODE {{.Episode.ID}}</span><span class="status{{if not .Episode.Complete}} bad{{end}}">{{.Status}}</span></div>
<div class="meta"><span>Mark: {{.When}}</span><span>Before: {{.Episode.PreSeconds}} s · after: {{.Episode.PostSeconds}} s</span><span>{{.Coverage}}</span></div>
</header>
{{if .Problems}}<div class="note warn"><b>Collection issues:</b><ul>{{range .Problems}}<li>{{.}}</li>{{end}}</ul></div>{{end}}
<p>A local record of measurements before, during and after your mark. <b>This is not a diagnosis and not an automatic bottleneck analysis.</b> Watch 1.5.2 saves facts and shows what changed around the mark; conclusions about the cause are a separate stage.</p>
{{if .Takeaway}}<div class="note{{if eq .TakeawayKind "warn"}} warn{{end}}"><b>Key point:</b> {{.Takeaway}}{{if .Advice}} <span class="small">The report describes measurements, not a diagnosis; verify the result after the action.</span>{{end}}</div>{{end}}
<h2>Summary</h2>
<div class="grid">
<div class="card"><div class="label">Processor</div><div class="value">{{if .Summary.CPU}}{{.Summary.CPU}}{{else}}—{{end}}</div><div class="sub">average/maximum load of all logical CPUs</div></div>
<div class="card"><div class="label">Memory</div><div class="value">{{if .Summary.Memory}}{{.Summary.Memory}}{{else}}—{{end}}</div><div class="sub">physical memory; “in use” is by the Windows counter</div></div>
<div class="card"><div class="label">Disk</div><div class="value">{{if .Summary.Disk}}{{.Summary.Disk}}{{else}}—{{end}}</div><div class="sub">_Total aggregate across disks; latency and queue</div></div>
<div class="card"><div class="label">Commit / page file</div><div class="value">{{if .Summary.Commit}}{{.Summary.Commit}}{{else}}—{{end}}</div><div class="sub">{{if .Summary.Pages}}page swapping: {{.Summary.Pages}}{{else}}page swapping: —{{end}}</div></div>
<div class="card"><div class="label">System drive</div><div class="value">{{if .Summary.DiskFree}}{{.Summary.DiskFree}}{{else}}—{{end}}</div><div class="sub">free space, %</div></div>
</div>
{{if .HasCPU}}<div class="chart"><div class="cap">CPU load, %</div><svg viewBox="0 0 600 100" preserveAspectRatio="none" role="img" aria-label="CPU load chart"><line x1="10" y1="50" x2="590" y2="50" stroke="#cfd9d2" stroke-width="1"/><polyline fill="none" stroke="#125e52" stroke-width="2" points="{{.CPUPoints}}"/></svg></div>{{end}}
{{if .HasMem}}<div class="chart"><div class="cap">Physical memory in use, %</div><svg viewBox="0 0 600 100" preserveAspectRatio="none" role="img" aria-label="Memory usage chart"><line x1="10" y1="50" x2="590" y2="50" stroke="#cfd9d2" stroke-width="1"/><polyline fill="none" stroke="#125e52" stroke-width="2" points="{{.MemPoints}}"/></svg></div>{{end}}
<h2>What changed around the mark</h2>
{{if .Comparison.Comparable}}
<p class="small">Averages and maxima in three windows relative to your mark: “earlier” — from −60 to −15 s, “around the mark” — from −15 to +15 s, “later” — from +15 to +60 s. The user's mark does not necessarily coincide with the start of the slowdown. This describes measurements, not a conclusion about the cause.</p>
<table><thead><tr><th>Metric</th><th>Earlier<br>−60…−15 s</th><th>Around the mark<br>−15…+15 s</th><th>Later<br>+15…+60 s</th><th>Change of the average<br>around vs “earlier”</th></tr></thead><tbody>{{range .Comparison.Rows}}<tr><td>{{.Label}}</td><td>{{.Earlier}}</td><td>{{.Around}}</td><td>{{.Later}}</td><td>{{.Change}}</td></tr>{{end}}</tbody></table>
<p class="small">“avg.” is the arithmetic mean of valid measurements in the window; “max.” is the maximum; n is the number of valid measurements. The change is the difference of means; the sign “higher/lower” only indicates the direction of the metric. The causes of the slowdown are not established.</p>
{{else}}<div class="note"><b>Comparison not built.</b> {{.Comparison.Note}}</div>{{end}}
<h2>What to do</h2>
{{if .AdviceNote}}<p class="advice-note">{{.AdviceNote}}</p>{{end}}
{{if .Advice}}{{range .Advice}}
<article class="advice">
  <h3>{{.Title}}</h3>
  <p><b>What is visible</b> {{.Observed}}</p>
  <p><b>What it may mean</b> {{.Meaning}}</p>
  {{if .Action}}<p><b>What to do</b> {{.Action}}</p>{{end}}
  {{if .Check}}<p class="check"><b>How to check the result</b> {{.Check}}</p>{{end}}
</article>
{{end}}{{else if .NoChanges}}<div class="advice-none">{{.NoChanges}}</div>{{end}}
<h2>Processes with the highest average CPU load</h2>
{{if .Top}}<table><thead><tr><th>Process</th><th>Average share of all CPUs</th><th>Maximum</th></tr></thead><tbody>{{range .Top}}<tr><td>{{.Name}}</td><td class="num">{{.Avg}} %</td><td class="num">{{.Max}} %</td></tr>{{end}}</tbody></table>{{else}}<p class="small">Top processes unavailable: process snapshots were not collected or there was not enough time.</p>{{end}}
<h2>Measurements</h2>
{{if .Rows}}<table><thead><tr><th>Time</th><th>Phase</th><th>CPU</th><th>Free RAM</th><th>RAM in use</th><th>Commit</th><th>Disk, ms</th><th>Queue</th><th>Top process</th></tr></thead><tbody>{{range .Rows}}<tr class="{{if eq .Phase "after"}}after{{end}}"><td class="mono">{{.Time}}</td><td>{{.Phase}}</td><td class="num">{{.CPU}}</td><td class="num">{{.Available}}</td><td class="num">{{.Load}}</td><td class="num">{{.Commit}}</td><td class="num">{{.DiskMs}}</td><td class="num">{{.DiskQueue}}</td><td>{{.Top}}</td></tr>{{end}}</tbody></table>{{else}}<p>No measurements.</p>{{end}}
<h2>Limitations</h2>
<ul>{{range .Limitations}}<li>{{.}}</li>{{end}}</ul>
<footer>Diagnorium Watch · local file, no network · not a conclusion; check the data before making decisions.</footer>
</main></body></html>`,
	"/*{{REPORT_STYLE}}*/", reportstyle.MonitorCSS, 1)))
