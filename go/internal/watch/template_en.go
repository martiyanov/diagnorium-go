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
<title>Diagnorium Capture a slowdown — episode {{.Episode.ID}}</title>{{if .Demo}}
<meta name="robots" content="noindex,follow">{{end}}{{if .Demo}}
<link rel="stylesheet" href="/assets/watch-demo.css">{{end}}
<style>
/*{{REPORT_STYLE}}*/
</style>
</head>
<body><main>
{{if .Demo}}<div class="demo-banner"><b>DEMO DATA.</b> This is a fictional example for the site and the app: process names are fictional, the episode is not saved to the real recording history and is not data from your PC.</div>{{end}}
<header>
<div class="kicker">Diagnorium Capture a slowdown · episode recording</div>
<h1>What was happening when it started to slow down</h1>
<div><span class="badge">EPISODE {{.Episode.ID}}</span><span class="status{{if not .Episode.Complete}} bad{{end}}">{{.Status}}</span></div>
<div class="meta"><span>Mark: {{.When}}</span><span>Before: {{.Episode.PreSeconds}} s · around: −15…+15 s · after: {{.Episode.PostSeconds}} s</span><span>{{.Coverage}}</span></div>
</header>
{{if .Problems}}<div class="note warn"><b>Collection issues:</b><ul>{{range .Problems}}<li>{{.}}</li>{{end}}</ul></div>{{end}}
<p>A local record of measurements before, around and after your mark. <b>This is not a diagnosis and not an automatic bottleneck analysis.</b> Capture a slowdown 1.7.0 saves facts and shows what changed around the mark; conclusions about the cause are a separate stage.</p>
{{if .Takeaway}}<div class="note{{if eq .TakeawayKind "warn"}} warn{{end}}"><b>Key point:</b> {{.Takeaway}}{{if .Advice}} <span class="small">The report describes measurements, not a diagnosis; verify the result after the action.</span>{{end}}</div>{{end}}
<section class="verdict" aria-labelledby="verdict-title">
<h2 id="verdict-title">Before the mark · Around the mark · After</h2>
<p class="verdict-summary"><b>{{.Digest.Title}}.</b>{{if .Digest.Summary}} {{.Digest.Summary}}{{end}}</p>
{{if .Demo}}<p class="small demo-note">Conditional visualisation example. The load rise coincided with the mark but does not prove the cause of the slowdown.</p>{{end}}
<p class="lead">Averages in three windows relative to your mark. The large number is the average for the window; the maximum around the mark is shown as secondary text. “Around the mark” is the window −15…+15 s: the program does not know the exact duration of the slowdown, the mark is placed when you press the button. The change is the difference between the averages “around the mark” and “before the mark”.</p>
<div class="metrics">{{range .Metrics}}
<article class="metric">
  <div class="metric-head"><h3>{{.Label}}</h3><span class="delta trend-{{.Trend}}">{{if eq .Trend "up"}}↑{{else if eq .Trend "down"}}↓{{else if eq .Trend "flat"}}→{{else}}—{{end}} {{.Delta}}</span></div>
  <div class="metric-cells">
    <div class="cell"><span class="cell-label">Before the mark</span><b class="cell-value">{{.Before}}</b></div>
    <div class="cell is-around"><span class="cell-label">Around the mark</span><b class="cell-value">{{.Around}}</b></div>
    <div class="cell"><span class="cell-label">After</span><b class="cell-value">{{.After}}</b></div>
  </div>
  <div class="metric-foot"><span>change of the average: <b>{{.Change}}</b></span><span>maximum around the mark: <b>{{.MaxAround}}</b></span></div>
</article>
{{end}}</div>
{{if .Summary.DiskFree}}<p class="facts-line">Free space on the system drive: {{.Summary.DiskFree}}.</p>{{end}}
</section>
<h2>How the values changed</h2>
<p class="small">Sampling interval — {{.Episode.IntervalSeconds}} s. The vertical line is your mark. Gaps are shown as breaks: the line does not connect missing measurements and is not smoothed. Every chart's scale is labelled; values come from the episode's measurements.</p>
<div class="spark-grid">{{range .Sparklines}}
<figure class="spark">
  <figcaption><span class="spark-label">{{.Label}}</span><span class="spark-scale">{{if .ScaleText}}{{.ScaleText}}{{else}}—{{end}}</span></figcaption>
  {{if .HasData}}<svg viewBox="0 0 600 90" preserveAspectRatio="none" role="img" aria-label="{{.Aria}}">
    <line class="spark-top" x1="6" y1="8" x2="594" y2="8"/>
    <line class="spark-base" x1="6" y1="82" x2="594" y2="82"/>
    <line class="spark-mark" x1="{{.MarkX}}" y1="4" x2="{{.MarkX}}" y2="86"/>
    {{range .Paths}}<path class="spark-line" d="{{.}}"/>{{end}}
  </svg>
  <div class="spark-foot"><span>{{.MaxText}}</span><span>{{.GapsText}}</span></div>{{else}}<div class="spark-empty">— no measurements</div>{{end}}
</figure>
{{end}}</div>
<h2>What changed around the mark</h2>
{{if .Comparison.Comparable}}
<p class="small">Averages and maxima in three windows relative to your mark: “before the mark” — from −60 to −15 s, “around the mark” — from −15 to +15 s, “after” — from +15 to +60 s. The user's mark does not necessarily coincide with the start of the slowdown. This describes measurements, not a conclusion about the cause.</p>
<div class="table-wrap"><table><thead><tr><th>Metric</th><th>Before the mark<br>−60…−15 s</th><th>Around the mark<br>−15…+15 s</th><th>After<br>+15…+60 s</th><th>Change of the average<br>around vs “before”</th></tr></thead><tbody>{{range .Comparison.Rows}}<tr><td>{{.Label}}</td><td>{{.Earlier}}</td><td>{{.Around}}</td><td>{{.Later}}</td><td>{{.Change}}</td></tr>{{end}}</tbody></table></div>
<p class="small">“avg.” is the arithmetic mean of valid measurements in the window; “max.” is the maximum; n is the number of valid measurements. The change is the difference of means; the sign “higher/lower” only indicates the direction of the metric. The causes of the slowdown are not established.</p>
{{else}}<div class="note"><b>Comparison not built.</b> {{.Comparison.Note}}</div>{{end}}
<h2>What to do</h2>
{{if .AdviceNote}}<p class="advice-note">{{.AdviceNote}}</p>{{end}}
{{if eq .Digest.Kind "high_load"}}<div class="note warn load-callout"><b>{{.Digest.Title}}.</b> {{.Digest.Summary}}</div>{{end}}
{{if .Advice}}{{range .Advice}}
<article class="advice">
  <h3>{{.Title}}</h3>
  <p><b>What is visible</b> {{.Observed}}</p>
  <p><b>What it may mean</b> {{.Meaning}}</p>
  {{if .Action}}<p><b>What to do</b> {{.Action}}</p>{{end}}
  {{if .Check}}<p class="check"><b>How to check the result</b> {{.Check}}</p>{{end}}
</article>
{{end}}{{else if eq .Digest.Kind "no_changes"}}
<section class="nochange" aria-labelledby="nochange-title">
  <h3 id="nochange-title">{{.Digest.Title}}</h3>
  <p>{{.Digest.Summary}}</p>
  <div class="nc-grid">
    <div><h4>What was measured</h4><ul>{{range .Digest.Measured}}<li>{{.}}</li>{{end}}</ul></div>
    <div><h4>What was not measured</h4><p>{{.Digest.NotMeasured}}</p></div>
  </div>
  <h4>What to check next</h4>
  <ol>{{range .Digest.NextSteps}}<li>{{.}}</li>{{end}}</ol>
</section>
{{end}}
<h2>Processes with the highest average CPU load</h2>
{{if .Top}}<div class="table-wrap"><table><thead><tr><th>Process</th><th>Average share of all CPUs</th><th>Maximum</th></tr></thead><tbody>{{range .Top}}<tr><td>{{.Name}}</td><td class="num">{{.Avg}} %</td><td class="num">{{.Max}} %</td></tr>{{end}}</tbody></table></div>{{if .Demo}}<p class="small">Process names are fictional: this is a demonstration example, not data from your PC.</p>{{end}}{{else}}<p class="small">Top processes unavailable: process snapshots were not collected or there was not enough time.</p>{{end}}
<h2>Measurements</h2>
{{if .Rows}}<div class="table-wrap"><table><thead><tr><th>Time</th><th>Phase</th><th>CPU</th><th>Free RAM</th><th>RAM in use</th><th>Commit</th><th>Disk, ms</th><th>Queue</th><th>Top process</th></tr></thead><tbody>{{range .Rows}}<tr class="{{.Class}}"><td class="mono">{{.Time}}</td><td>{{.Phase}}</td><td class="num">{{.CPU}}</td><td class="num">{{.Available}}</td><td class="num">{{.Load}}</td><td class="num">{{.Commit}}</td><td class="num">{{.DiskMs}}</td><td class="num">{{.DiskQueue}}</td><td>{{.Top}}</td></tr>{{end}}</tbody></table></div>{{else}}<p>No measurements.</p>{{end}}
<h2>What was measured and what was not</h2>
<div class="nc-grid">
  <div><h4>What was measured</h4><ul>{{range .Digest.Measured}}<li>{{.}}</li>{{end}}</ul></div>
  <div><h4>What was not measured</h4><p>{{.Digest.NotMeasured}}</p></div>
</div>
<h2>If the slowdown happens again</h2>
<ol class="next-steps">{{range .Digest.NextSteps}}<li>{{.}}</li>{{end}}</ol>
<h2>Limitations</h2>
<ul>{{range .Limitations}}<li>{{.}}</li>{{end}}</ul>
<footer>Diagnorium Capture a slowdown · local file, no network · not a conclusion; check the data before making decisions.</footer>
</main></body></html>`,
	"/*{{REPORT_STYLE}}*/", reportstyle.MonitorCSS+watchReportCSS, 1)))
