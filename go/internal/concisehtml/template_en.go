package concisehtml

import (
	"strings"

	"github.com/martiyanov/diagnorium-go/internal/reportstyle"
)

// pageTemplateEN is the English counterpart of pageTemplate. Both templates
// keep the same markup and CSS; only the human-facing text and lang differ.
var pageTemplateEN = strings.Replace(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'; font-src data:; base-uri 'none'; form-action 'none'">
<title>{{.Title}}</title>
<style>
/*{{REPORT_STYLE}}*/
</style>
</head>
<body>
<div class="page">
<header class="top">
  <div class="brand"><i>D</i>Diagnorium</div>
  <div class="meta">Check report<br>{{.Date}}{{if .Duration}} · {{.Duration}}{{end}}</div>
</header>
<main>
<h1>{{.Headline}}</h1>
<p class="lead">{{.Lead}}</p>
<p class="passport">{{.Passport}}</p>

{{if .Summary}}
<section class="summary-box" aria-label="Summary">
<h2>Summary</h2>
<ol class="summary-list">
{{range .Summary}}<li class="summary-item {{.Kind}}">
  <span class="tag">{{.Label}}</span>
  <h3>{{.Title}}</h3>
  {{if .Text}}<p>{{.Text}}</p>{{end}}
  {{if .Action}}<p class="summary-action"><b>What to do:</b> {{.Action}}</p>{{end}}
</li>{{end}}
</ol>
</section>
{{end}}

{{if .Battery}}
<section class="battery" id="battery" aria-label="Battery">
<h2>Battery</h2>
{{if .Battery.Unavailable}}
{{if .Battery.Meaning}}<p>{{.Battery.Meaning}}</p>{{end}}
{{else}}
<div class="battery-head">
  <div class="battery-score">{{if .Battery.Retention}}{{.Battery.Retention}}{{else}}—{{end}}</div>
  <div class="battery-score-note">retained capacity vs design capacity</div>
</div>
{{if .Battery.ShowBar}}<div class="battery-bar" aria-hidden="true"><i style="width:{{.Battery.BarPct}}%"></i></div>{{end}}
{{if .Battery.Meaning}}<p>{{.Battery.Meaning}}</p>{{end}}
{{if .Battery.Rows}}<table>
{{range .Battery.Rows}}<tr><td>{{.Label}}</td><td>{{.Value}}</td></tr>{{end}}
</table>{{end}}
{{end}}
{{range .Battery.Notes}}<p class="note">{{.}}</p>{{end}}
</section>
{{end}}

{{if .Serious}}
<section>
<h2>What needs attention</h2>
{{range .Serious}}
<article class="issue {{if eq .Severity 3}}high{{else}}medium{{end}}">
  <p class="tag">{{.Label}}</p>
  <h3>{{.Title}}</h3>
  <p>{{.What}}</p>
  {{if .Detail}}<p class="detail">{{.Detail}}</p>{{end}}
  <div class="action"><b>What to do</b><p>{{.Action}}</p></div>
</article>
{{end}}
</section>
{{end}}

{{if .Notes}}
<section>
<h2>What is worth checking</h2>
{{range .Notes}}
<article class="issue {{if eq .Severity 1}}info{{else}}low{{end}}">
  <p class="tag">{{.Label}}</p>
  <h3>{{.Title}}</h3>
  <p>{{.What}}</p>
  {{if .Detail}}<p class="detail">{{.Detail}}</p>{{end}}
  <div class="action"><b>What to do</b><p>{{.Action}}</p></div>
</article>
{{end}}
</section>
{{end}}

{{if .OKLine}}
<section class="ok">
  <h2>{{if .NotChecked}}No other problems found in the available data{{else}}No other problems found{{end}}</h2>
  <p>{{.OKLine}}</p>
</section>
{{end}}

<section>
<h2>Bottlenecks: what the current data can tell</h2>
<p>{{.BottleneckLead}}</p>
{{if .Bottlenecks}}
<p class="small"><b>These are assumptions, not a diagnosis.</b></p>
<ul>
{{range .Bottlenecks}}<li><b>{{.Title}}</b><br>{{.Evidence}}<br><span class="small"><b>What to check:</b> {{.Action}}</span></li>{{end}}
</ul>
{{end}}
{{if .BottleneckLimits}}
<p class="small"><b>What is missing for a precise conclusion:</b></p>
<ul class="small">
{{range .BottleneckLimits}}<li>{{.}}</li>{{end}}
</ul>
{{end}}
</section>

{{if .NotChecked}}
<section>
<h2>What was not checked</h2>
<ul class="small">
{{range .NotChecked}}<li>{{.}}</li>{{end}}
</ul>
</section>
{{end}}

<section class="glossary">
<h2>What to do next</h2>
<ol class="route">
{{range .NextSteps}}<li><b>{{.Title}}</b><br>{{.Text}}{{if .How}}<br><span class="small"><b>How to check:</b> {{.How}}</span>{{end}}</li>{{end}}
</ol>
</section>

{{if .AIExport}}
<section class="ai-export" id="ai-export" aria-label="Get a second opinion">
<h2>Get a second opinion</h2>
<p>Want to understand the results in more detail? Prepare a short summary and ask an external AI — for example, in Google AI Mode.</p>
<p class="small"><b>Before sending.</b> Diagnorium does not send anything automatically. Check the summary: it contains no computer or user name, serial numbers, program names or personal file paths. Google is an external service with its own data policy. An AI answer may contain mistakes and does not replace a specialist's review.</p>
<ol class="ai-steps">
<li>Copy the text below in full.</li>
<li>Open <a href="https://www.google.com/ai" target="_blank" rel="noopener noreferrer">Google AI Mode</a> and paste the text into the question field or attach the saved TXT file.</li>
<li>Check that the question prompt at the end of the text is still there.</li>
</ol>
<label class="small" for="ai-text">Summary text for AI</label>
<textarea id="ai-text" class="ai-text" readonly rows="16">{{.AIExport}}</textarea>
<p class="small">The same text works in other AI services. Diagnorium is not affiliated with Google and does not use its API.</p>
</section>
{{end}}

{{if .CPUProcLoad}}
<section>
<h2>Why the processor is loaded</h2>
<p>At the time of the check the processor load was {{.CPUProcLoad}}. Average program load over 15 seconds (share of all logical processors, as in Task Manager):</p>
{{if .CPUProcs}}
<ul>
{{range .CPUProcs}}<li><b>{{.Name}}</b> — {{.Percent}}</li>{{end}}
</ul>
{{else}}
<p class="small">{{.CPUProcNote}}</p>
{{end}}
<p class="small">100% is all cores together: a program may show 25% on four cores if it occupies one. If this is not work-related load, close the extra ones and check again.</p>
</section>
{{end}}

{{if .ShowStartupHelp}}
<section>
<h2>Startup: how to disable extra programs</h2>
<p>Visible: {{.StartupCount}}. The number alone does not prove the cause of slowdowns, but extra programs at startup can be disabled. Diagnorium does not disable or delete anything; you do that.</p>
<ol>
<li>Press <b>Ctrl+Shift+Esc</b> and open the <b>Startup</b> tab.</li>
<li>Disable programs you do not need at startup: messengers, game launchers, updaters.</li>
<li>Do not disable antivirus, drivers, system services or sync you need.</li>
<li>Reboot and check that everything works as needed.</li>
</ol>
<p class="small">The same list is in Settings → Apps → Startup. Start with one or two programs; if something stops working, turn it back on.</p>
</section>
{{end}}

{{if .ShowTechLinks}}
<section>
<h2>Temperature and SMART</h2>
<p class="small">Diagnorium does not read SMART attributes or core temperature. For a separate check you can install the official utilities; Diagnorium does not download or run them, and you accept their terms and administrator rights yourself:</p>
<ul>
<li><a href="https://www.hwinfo.com/download/" target="_blank" rel="noopener noreferrer">HWiNFO</a> — temperature, frequency and fan sensors.</li>
<li><a href="https://crystalmark.info/en/software/crystaldiskinfo/" target="_blank" rel="noopener noreferrer">CrystalDiskInfo</a> — SMART attributes and disk health.</li>
</ul>
<p class="small"><a href="https://diagnorium.com/en/guides/hwinfo-cooling/">How to get an HWiNFO sensor CSV log and choose it in Diagnorium →</a></p>
<p class="small">Some sensors require administrator rights or a driver; if Windows blocks it, do not disable protection for a utility. Temperature under load is not a diagnosis of “thermal paste”, but a reason to check cooling.</p>
</section>
{{end}}

{{if .Technical}}
<details>
<summary>Detailed measurements for a specialist</summary>
<table>
{{range .Technical}}<tr><td>{{.Label}}</td><td>{{.Value}}</td></tr>{{end}}
</table>
</details>
{{end}}

<footer>
This is a snapshot at the time of the check, not continuous monitoring. Diagnorium only reads data, changes nothing in the system and is not an antivirus.
{{if .Version}} Version {{.Version}}.{{end}}
Found a bug or have an idea? <a href="mailto:support@diagnorium.com?subject=Diagnorium%20feedback">Leave feedback or a suggestion</a>.
</footer>
</main>
</div>
</body>
</html>`,
	"/*{{REPORT_STYLE}}*/", reportstyle.ConciseCSS, 1)
