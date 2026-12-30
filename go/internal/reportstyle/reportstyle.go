// Package reportstyle holds the shared visual system for Diagnorium's
// standalone, script-free HTML reports: visual direction A «Протокол».
//
// Cool paper (#F2F5EF), white surfaces, ink #13211C, jade actions #125E52,
// coral only for attention #E26038 and grey for missing data. Headings and
// body text use Golos Text; indices and measurements use JetBrains Mono. The
// font stacks fall back to the system UI/mono fonts: these reports are opened
// locally on Windows and the concise report keeps a strict size budget. The
// full browser report (internal/reporthtml) embeds the same two fonts.
package reportstyle

// Tokens is the shared Protocol palette and type stack. It is prepended to the
// component CSS of every standalone report, so all of them use the same values.
const Tokens = `:root{--bg:#f2f5ef;--surface:#fff;--ink:#13211c;--text:#22332c;--muted:#52635a;--dim:#5c6c63;--line:#cfd9d2;--line-strong:#9fb0a6;--accent:#125e52;--accent-dark:#0f4e44;--wash:#ddebe3;--highlight:#ddebe3;--signal:#e26038;--signal-ink:#a83c1b;--signal-wash:#fbe7df;--amber:#7a5b00;--amber-wash:#f2e8cc;--red:#be3e2b;--green:#2e7055;--dark:#10241f;--on-accent:#fff;--sans:"Golos Text",-apple-system,BlinkMacSystemFont,"Segoe UI",Roboto,"Helvetica Neue",Arial,sans-serif;--mono:"JetBrains Mono",ui-monospace,SFMono-Regular,Menlo,Consolas,"Liberation Mono",monospace}`

// ConciseCSS is shared by the quick-check report (internal/concisehtml) and
// the concise services/connections report (internal/securityscan). Both use
// the same .page/.top/.issue/.ok vocabulary; security-only .items rules are
// included here too so the two families cannot drift apart.
var ConciseCSS = Tokens + `
*{box-sizing:border-box}
html{min-height:100%}
body{margin:0;background:var(--bg);color:var(--text);font-family:var(--sans);font-size:16px;line-height:1.55;-webkit-font-smoothing:antialiased}
body::before{content:"";display:block;height:4px;background:var(--accent)}
a{color:var(--accent);text-decoration:underline;text-decoration-thickness:1px;text-underline-offset:3px}
a:hover{text-decoration-thickness:2px}
::selection{background:var(--wash);color:var(--ink)}
:focus-visible{outline:2px solid var(--ink);outline-offset:3px}
.page{max-width:880px;margin:0 auto;padding:30px 36px 44px}
.top{display:flex;justify-content:space-between;align-items:baseline;gap:16px;border-bottom:1px solid var(--line);padding-bottom:14px;margin-bottom:26px}
.brand{display:flex;align-items:center;font-family:var(--sans);font-weight:700;font-size:22px;color:var(--ink);letter-spacing:-.02em}
.brand i{display:inline-flex;align-items:center;justify-content:center;width:26px;height:26px;background:var(--ink);color:#fff;font-style:normal;font-size:14px;line-height:1;margin-right:9px}
.meta{font-family:var(--mono);font-size:10.5px;line-height:1.6;letter-spacing:.08em;text-transform:uppercase;color:var(--muted);text-align:right}
h1{font-family:var(--sans);font-weight:700;font-size:38px;line-height:1.08;letter-spacing:-.03em;margin:0 0 12px;color:var(--ink);text-wrap:balance}
.lead{font-size:18px;line-height:1.5;margin:0 0 16px;max-width:680px;color:var(--text)}
.passport{font-family:var(--mono);font-size:11.5px;line-height:1.6;color:var(--muted);border-top:1px solid var(--line);border-bottom:1px solid var(--line);padding:11px 0;margin:0 0 30px}
h2{font-family:var(--sans);font-weight:650;font-size:27px;line-height:1.14;letter-spacing:-.025em;margin:36px 0 13px;color:var(--ink)}
.summary-box{border:1px solid var(--line);border-top:2px solid var(--ink);background:var(--surface);padding:17px 20px 6px;margin:0 0 28px}
.summary-box h2{font-size:21px;margin:0 0 8px}
.summary-list{list-style:none;margin:0;padding:0;display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:1px 24px}
.summary-item{padding:12px 0 13px;border-top:1px solid var(--line)}
.summary-item h3{font-size:16px;line-height:1.35;margin:0 0 4px;font-weight:650;color:var(--ink)}
.summary-item p{margin:0 0 4px;font-size:14px}
.summary-item .tag{display:block;margin-bottom:5px;font-family:var(--mono);font-size:10px;letter-spacing:.08em;text-transform:uppercase;color:var(--muted)}
.summary-item.important .tag{color:var(--signal-ink)}
.summary-item.assumption .tag{color:var(--amber)}
.summary-item.ok .tag{color:var(--green)}
.summary-item.limit .tag{color:var(--muted)}
.summary-action{font-size:13px;color:var(--muted)}
.summary-action b{font-family:var(--mono);font-weight:500;text-transform:uppercase;font-size:10px;letter-spacing:.05em;color:var(--accent)}
.issue{background:var(--surface);border:1px solid var(--line);border-left:4px solid var(--line-strong);padding:18px 20px;margin:0 0 14px}
.issue.medium{border-left-color:var(--amber)}
.issue.high{border-left-color:var(--signal)}
.issue.info,.issue.low{border-left-color:var(--line-strong)}
.tag{font-family:var(--mono);font-size:10px;letter-spacing:.09em;text-transform:uppercase;color:var(--muted);margin:0 0 6px}
.issue.high .tag{color:var(--signal-ink)}
.issue.medium .tag{color:var(--amber)}
.issue h3{font-size:19px;line-height:1.35;margin:0 0 7px;font-weight:650;color:var(--ink)}
.issue p{margin:0 0 9px}
.issue .detail{font-size:13px;color:var(--dim)}
.action{background:var(--wash);border:1px solid var(--line);border-left:3px solid var(--accent);padding:11px 14px;margin-top:11px}
.action b{display:block;font-family:var(--mono);font-weight:500;font-size:10.5px;letter-spacing:.06em;text-transform:uppercase;margin-bottom:4px;color:var(--accent)}
.action p{margin:0;color:var(--ink)}
.ok{background:var(--surface);border:1px solid var(--line);border-left:4px solid var(--accent);padding:15px 18px;margin:12px 0 0}
.ok h2{font-size:21px;margin:0 0 5px}
.ok p{margin:0}
ul{margin:8px 0 0;padding-left:20px}
li{margin:0 0 5px}
.small{font-size:13px;color:var(--muted)}
.glossary .route{margin:8px 0 0;padding-left:22px}
.glossary .route li{margin:0 0 8px}
.items{border-top:1px solid var(--line);margin-top:12px}
.item{display:flex;justify-content:space-between;gap:16px;border-bottom:1px solid var(--line);padding:8px 0;font-size:14px}
.item .name{font-weight:600;min-width:180px;color:var(--ink)}
.item .path{color:var(--muted);font-family:var(--mono);font-size:11.5px;word-break:break-all;text-align:right}
details{margin-top:30px;border-top:1px solid var(--line);padding-top:14px}
summary{cursor:pointer;font-family:var(--mono);font-size:10.5px;letter-spacing:.07em;text-transform:uppercase;color:var(--accent)}
summary:hover{color:var(--ink)}
table{border-collapse:collapse;width:100%;margin-top:12px;font-size:14px}
td{border-top:1px solid var(--line);padding:8px 8px 8px 0;vertical-align:top}
td:first-child{width:180px;color:var(--muted)}
td:last-child{font-family:var(--mono);font-size:12.5px}
footer{margin-top:32px;padding-top:14px;border-top:1px solid var(--line);font-size:12px;line-height:1.6;color:var(--dim)}
footer a{color:var(--accent)}
.battery{border:1px solid var(--line);border-top:2px solid var(--ink);background:var(--surface);padding:17px 20px 10px;margin:0 0 28px}
.battery h2{font-size:21px;margin:0 0 8px}
.battery-head{display:flex;align-items:baseline;gap:12px;flex-wrap:wrap;margin:2px 0 0}
.battery-score{font-family:var(--mono);font-size:34px;font-weight:600;line-height:1;letter-spacing:-.03em;color:var(--ink)}
.battery-score-note{font-family:var(--mono);font-size:10px;line-height:1.4;letter-spacing:.07em;text-transform:uppercase;color:var(--muted)}
.battery-bar{height:8px;background:var(--line);margin:10px 0 12px;overflow:hidden}
.battery-bar i{display:block;height:100%;background:var(--accent)}
.battery p{margin:0 0 8px}
.battery table{margin-top:8px}
.battery .note{font-size:13px;color:var(--muted);margin:8px 0 0}
.ai-export{border:1px solid var(--line);background:var(--surface);padding:17px 20px 12px;margin:30px 0 0}
.ai-export h2{font-size:21px;margin:0 0 8px}
.ai-export p{margin:0 0 8px}
.ai-export .small{font-size:13px;color:var(--muted)}
.ai-steps{margin:8px 0 8px;padding-left:20px}
.ai-text{display:block;width:100%;min-height:220px;margin:6px 0 6px;padding:10px 12px;border:1px solid var(--line);background:var(--bg);color:var(--ink);font-family:var(--mono);font-size:12px;line-height:1.5;resize:vertical}
@media(max-width:640px){.page{padding:20px 18px 32px}.top{display:block}.meta{text-align:left;margin-top:7px}h1{font-size:31px}h2{font-size:23px}.summary-list{grid-template-columns:1fr}.item{display:block}.item .path{text-align:left}.battery-score{font-size:29px}}
@media print{body{background:#fff}.page{max-width:none;padding:0}.issue,.ok,.battery{break-inside:avoid}details{display:none}.ai-export{display:none}}
`

// MonitorCSS is shared by the Observation episode report (internal/watch) and
// the network-test report (internal/netcheck). Both are measurement documents:
// white metric cards, monospaced values and tables with thin paper lines.
var MonitorCSS = Tokens + `
*{box-sizing:border-box}
html{min-height:100%}
body{margin:0;background:var(--bg);color:var(--text);font-family:var(--sans);font-size:15px;line-height:1.55;-webkit-font-smoothing:antialiased}
body::before{content:"";display:block;height:4px;background:var(--accent)}
a{color:var(--accent);text-underline-offset:3px}
::selection{background:var(--wash);color:var(--ink)}
:focus-visible{outline:2px solid var(--ink);outline-offset:3px}
main{max-width:980px;margin:0 auto;padding:34px 24px 60px}
header{border-bottom:1px solid var(--line);padding-bottom:18px;margin-bottom:22px}
.kicker{font-family:var(--mono);font-size:10.5px;font-weight:500;letter-spacing:.1em;text-transform:uppercase;color:var(--accent);margin:0 0 4px}
h1{font-family:var(--sans);font-weight:700;font-size:36px;line-height:1.08;letter-spacing:-.03em;margin:8px 0 10px;color:var(--ink);text-wrap:balance}
h2{font-family:var(--sans);font-weight:650;font-size:23px;line-height:1.15;letter-spacing:-.02em;margin:34px 0 10px;color:var(--ink)}
.badge{display:inline-block;background:var(--dark);color:#fff;padding:4px 9px;font-family:var(--mono);font-size:11px;font-weight:500;line-height:1.3;letter-spacing:.06em;text-transform:uppercase}
.status{display:inline-block;margin-left:8px;font-size:13px;color:var(--muted)}.bad{color:var(--red)}
.meta{display:flex;gap:6px 18px;flex-wrap:wrap;margin-top:12px;color:var(--muted);font-family:var(--mono);font-size:11px;letter-spacing:.02em}
.grid{display:grid;grid-template-columns:repeat(auto-fit,minmax(200px,1fr));gap:10px}
.card{border:1px solid var(--line);border-radius:4px;background:var(--surface);padding:13px 14px}
.card .label{font-family:var(--mono);font-size:10px;font-weight:500;line-height:1.3;letter-spacing:.07em;text-transform:uppercase;color:var(--muted);margin-bottom:6px}
.card .value{font-family:var(--mono);font-size:19px;font-weight:500;line-height:1.25;color:var(--ink);letter-spacing:-.01em}
.card .sub{font-size:12px;line-height:1.45;color:var(--muted);margin-top:4px}
.chart{border:1px solid var(--line);border-radius:4px;background:var(--surface);padding:10px 12px;margin-top:8px}
.chart svg{width:100%;height:100px;display:block}
.chart .cap{font-family:var(--mono);font-size:10.5px;letter-spacing:.05em;text-transform:uppercase;color:var(--muted);margin-bottom:4px}
table{border-collapse:collapse;width:100%;font-size:13px;background:var(--surface);margin-top:10px;border:1px solid var(--line)}
th,td{border-bottom:1px solid var(--line);padding:8px 9px;text-align:left;vertical-align:top}
th{font-family:var(--mono);font-size:10px;text-transform:uppercase;letter-spacing:.05em;color:var(--muted);font-weight:500;background:var(--bg)}
tr:last-child td{border-bottom:0}
td.num{font-family:var(--mono);font-variant-numeric:tabular-nums;white-space:nowrap}
tr.after td:first-child{border-left:3px solid var(--accent);padding-left:6px;font-weight:600}
.note{border:1px solid var(--line);border-left:4px solid var(--line-strong);border-radius:4px;background:var(--surface);padding:12px 14px;margin:16px 0;font-size:14px;color:var(--text)}
.note.warn,.warn{border:1px solid var(--line);border-left:4px solid var(--signal);border-radius:4px;background:var(--surface);padding:12px 14px;margin:16px 0;font-size:14px;color:var(--text)}
.summary{border:1px solid var(--line);border-left:4px solid var(--accent);border-radius:4px;background:var(--surface);padding:14px 18px 15px;margin:0 0 18px}
.summary .label{font-family:var(--mono);font-size:10px;font-weight:500;letter-spacing:.08em;text-transform:uppercase;color:var(--accent);margin-bottom:5px}
.summary p{margin:0;font-size:16px;line-height:1.5;color:var(--ink)}
ul{margin:6px 0;padding-left:20px}li{margin:4px 0}
.small{font-size:12.5px;color:var(--muted)}
.mono{font-family:var(--mono)}
footer{margin-top:32px;border-top:1px solid var(--line);padding-top:14px;font-size:12px;line-height:1.6;color:var(--muted)}
@media(max-width:640px){main{padding:24px 16px 40px}h1{font-size:30px}h2{font-size:21px}.card .value{font-size:18px}}
@media print{body{background:#fff}main{max-width:none;padding:0}.card,.chart,table{break-inside:avoid}}
`
