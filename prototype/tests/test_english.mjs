import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import vm from "node:vm";
import { fileURLToPath } from "node:url";
import { analyze as analyzeRu } from "../../landing/diagnorium/assets/analyzer.js";
import { analyze as analyzeEn } from "../../landing/diagnorium/assets/analyzer.en.js";

const here = path.dirname(fileURLToPath(import.meta.url));
const root = path.resolve(here, "..", "..");
const site = path.join(root, "landing", "diagnorium");
const demo = JSON.parse(fs.readFileSync(path.join(site, "demo.json"), "utf8"));

const ru = analyzeRu(demo);
const en = analyzeEn(demo);
const ids = (r) => r.findings.map((f) => f.id).sort();
assert.deepEqual(ids(en), ids(ru), "English rules must find the same issues");
assert.deepEqual(en.findings.map((f) => f.severity).sort(), ru.findings.map((f) => f.severity).sort());
assert.deepEqual(en.coverage, ru.coverage);
assert.equal(en.findings.length, ru.findings.length);
assert.equal(en.upgrades.length, ru.upgrades.length);
assert.equal(en.rules_version, ru.rules_version);
assert.equal(en.omarchyOffer, ru.omarchyOffer);
assert.deepEqual(
  en.balance.items.map((item) => [item.id, item.status, item.findingId]),
  ru.balance.items.map((item) => [item.id, item.status, item.findingId]),
  "English balance wheel must classify the same sectors",
);
assert.equal(en.balance.top, ru.balance.top);
assert.deepEqual(en.balance.counts, ru.balance.counts);
assert.match(en.balance.items.find((item) => item.id === "stability").hint, /over 14 days/);

const allEnglish = JSON.stringify(en);
assert.doesNotMatch(allEnglish, /[А-Яа-яЁё]/, "English analyzer must not emit Russian copy");
assert.match(en.verdict, /Main topics|Not enough data|No critical/);
assert.equal(en.findings[0].severity_label, "High priority");
assert.match(en.findings.find((f) => f.id === "memory_pressure").evidence.join(" "), /MB|%/);

const win10low = structuredClone(demo);
win10low.os = { ...demo.os, caption: "Windows 10 Home Single Language", version: "10.0.19045", build: "19045" };
win10low.memory = { ...demo.memory, total_mb: 3460.2578125, available_mb: 666.56640625, load_percent: 80.7 };
const enLow = analyzeEn(win10low);
const ruLow = analyzeRu(win10low);
assert.equal(enLow.omarchyOffer, true);
assert.equal(ruLow.omarchyOffer, true);
assert.equal(enLow.omarchyOffer, ruLow.omarchyOffer);
assert.doesNotMatch(JSON.stringify(enLow), /[А-Яа-яЁё]/);

const files = [
  "en/index.html", "en/watch/index.html", "en/report/index.html", "en/report/report.en.js",
  "en/beyond-windows/index.html",
  "assets/analyzer.en.js", "download/README.en.txt",
];
// B121: the English Notes index and every authored EN note page are public
// English pages too; the language menu is the only place Russian is allowed.
for (const file of fs.readdirSync(path.join(site, "en", "notes"), { recursive: true })) {
  if (String(file).endsWith("index.html")) files.push("en/notes/" + String(file).split(path.sep).join("/"));
}
for (const rel of files) {
  let s = fs.readFileSync(path.join(site, rel), "utf8");
  // The language menu intentionally lists language names in their own scripts.
  s = s.replace(/<details class="lang-switch">[\s\S]*?<\/details>/g, "");
  assert.doesNotMatch(s, /[А-Яа-яЁё]/, `Russian text left in ${rel}`);
}
const enIndex = fs.readFileSync(path.join(site, "en/index.html"), "utf8");
const enReport = fs.readFileSync(path.join(site, "en/report/index.html"), "utf8");
const enReportSource = fs.readFileSync(path.join(site, "en/report/report.en.js"), "utf8");
const ruReportSource = fs.readFileSync(path.join(site, "report/report.js"), "utf8");
assert.match(enIndex, /<html lang="en">/);
// B121: the English top nav and footer have one Notes link, not old News/Guides.
const enHomeNav = (enIndex.match(/<nav class="top-nav"[\s\S]*?<\/nav>/) || [""])[0];
assert.ok(enHomeNav.includes('<a href="notes/">Notes</a>'), "EN home: Notes nav link is missing");
assert.doesNotMatch(enHomeNav, /href="(?:\.\/)?(?:news|guides)\/"/, "EN home: old News/Guides nav links are back");
assert.doesNotMatch(enHomeNav, />\s*(?:News|Guides)\s*</, "EN home: old News/Guides labels are back in the nav");
const enHomeFooter = (enIndex.match(/<footer class="footer">[\s\S]*?<\/footer>/) || [""])[0];
assert.ok(enHomeFooter.includes('<a href="notes/">Notes</a>'), "EN home footer: Notes link is missing");
assert.doesNotMatch(enHomeFooter, />\s*(?:News|Guides)\s*</, "EN home footer: old News/Guides labels are back");
assert.match(enHomeFooter, /1\.8\.0(?![0-9])/, "EN home footer: current product version is missing");
assert.doesNotMatch(enHomeFooter, /1\.7\.3(?![0-9])/, "EN home footer: stale 1.7.3 version");
assert.match(enIndex, /Version 1\.8\.0\./, "EN home: the current version must be named in the download block");
assert.doesNotMatch(enIndex, /Diagnorium-1\.7\.3-win-x64\.zip/, "EN home: stale 1.7.3 ZIP link is back");
for (const rel of ["news/index.html", "en/news/index.html", "guides/index.html", "en/guides/index.html"]) {
  assert.equal(fs.existsSync(path.join(site, rel)), false, `${rel}: legacy section index must be removed`);
}
assert.equal(fs.existsSync(path.join(site, "en/notes/index.html")), true, "EN Notes index is missing");
// B104: the wheel is gone from both reports; the summary dashboard replaced it.
assert.match(enReportSource, /function summaryHtml\(/, "English report must render the summary dashboard");
assert.match(enReportSource, /id="report-summary"/);
assert.match(enReportSource, /Network: not measured in this check/);
assert.match(enReportSource, /How to disable startup apps/);
assert.match(enReportSource, /https:\/\/support\.microsoft\.com\/en-us\/windows\/experience\/startup-boot\/configure-startup-applications-in-windows/);
assert.match(ruReportSource, /https:\/\/support\.microsoft\.com\/ru-ru\/windows\/experience\/startup-boot\/configure-startup-applications-in-windows/);
assert.doesNotMatch(enReportSource, /Confidence:|f-confidence/, "EN confidence row removed for RU/EN parity");
assert.doesNotMatch(enReportSource, /Likely cause/, "EN claim label is aligned with RU «Предположение»");
assert.match(enReportSource, /return "Assumption"/);
assert.doesNotMatch(enReportSource, /balanceHtml|report-balance|Balance wheel/, "wheel must leave the EN report");
assert.doesNotMatch(ruReportSource, /balanceHtml|report-balance|Колесо баланса/, "wheel must leave the RU report");
for (const marker of [
  'id="tile-cpu"', 'id="tile-memory"', 'id="tile-disk"', 'id="tile-startup"',
  'id="tile-stability"', 'id="tile-completeness"', 'id="startup-disable"',
  'id="report-network"', 'class="tech-details"', 'class="limits-more"',
  'class="f-action"', 'class="f-check"', 'class="evidence-box"', "beforeprint",
]) {
  assert.ok(enReportSource.includes(marker), `EN report is missing ${marker}`);
  assert.ok(ruReportSource.includes(marker), `RU report is missing ${marker}`);
}
assert.match(enReport, /class="report-alt report-monitor"/);
assert.match(enReport, /https:\/\/martiyanov\.github\.io\/lmon\//);
assert.match(enReport, /separate open-source utility by the same author/);
assert.match(enReport, /keeps no history and does not prove that a cleanup helped/);
assert.match(enReport, /not part of Diagnorium/);
assert.match(enIndex, /Windows is slow and glitchy again\./);
assert.match(enIndex, /Let’s find out why — and how to fix it\./);
assert.match(fs.readFileSync(path.join(site, "en/beyond-windows/index.html"), "utf8"), /<html lang="en">/);
assert.match(enReport, /<html lang="en">/);
assert.match(enReport, /src="report\.en\.js(?:\?v=[0-9a-f]+)?"/);
assert.match(fs.readFileSync(path.join(site, "en/report/report.en.js"), "utf8"), /fetch\("\.\.\/\.\.\/demo\.json"/);
assert.match(enIndex, /href="https:\/\/diagnorium\.ru\/" hreflang="ru"/);
assert.match(enReport, /href="https:\/\/diagnorium\.ru\/report\/" hreflang="ru"/);
assert.match(enIndex, /rel="canonical" href="https:\/\/diagnorium\.com\/en\/"/);
assert.match(enReport, /rel="canonical" href="https:\/\/diagnorium\.com\/en\/report\/"/);
assert.match(enIndex, /hreflang="en" href="https:\/\/diagnorium\.com\/en\/"/);
assert.match(enIndex, /hreflang="ru" href="https:\/\/diagnorium\.ru\/"/);
assert.match(enIndex, /href="\.\.\/download\/Diagnorium-1\.8\.0-win-x64\.zip"/);
assert.doesNotMatch(enIndex + enReport, /martiyanov\.com\/diagnorium/);

const ruIndex = fs.readFileSync(path.join(site, "index.html"), "utf8");
const ruReport = fs.readFileSync(path.join(site, "report/index.html"), "utf8");
assert.match(ruIndex, /rel="canonical" href="https:\/\/diagnorium\.ru\/"/);
assert.match(ruReport, /rel="canonical" href="https:\/\/diagnorium\.ru\/report\/"/);
assert.match(ruIndex, /href="https:\/\/diagnorium\.com\/en\/" hreflang="en"/);
assert.match(ruReport, /href="https:\/\/diagnorium\.com\/en\/report\/" hreflang="en"/);
assert.match(fs.readFileSync(path.join(site, "download/README.en.txt"), "utf8"), /diagnorium\.com\/en\//);
assert.match(fs.readFileSync(path.join(site, "download/README.txt"), "utf8"), /diagnorium\.ru\//);
assert.match(fs.readFileSync(path.join(site, "download/README.en.txt"), "utf8"), /Diagnorium\.exe/);
assert.match(fs.readFileSync(path.join(site, "download/README.en.txt"), "utf8"), /^Diagnorium 1\.8\.0 — Windows 10 \/ 11 x64/, "EN README: product header/version");
assert.match(fs.readFileSync(path.join(site, "download/README.en.txt"), "utf8"), /What is new in 1\.8\.0/, "EN README: 1.8.0 changelog section");

// Render both demo reports and compare the user layer: the same facts, units
// and statuses, and a 600–900 word budget without closed technical details.
function renderReport(reportPath, analyzeFn, lang) {
  const source = fs.readFileSync(path.join(site, reportPath), "utf8");
  const nodes = new Map();
  const get = (id) => {
    if (!nodes.has(id)) nodes.set(id, { innerHTML: "", textContent: "", hidden: false, addEventListener() {}, setAttribute() {}, removeAttribute() {}, scrollIntoView() {}, querySelector() { return null; }, classList: { add() {}, remove() {} } });
    return nodes.get(id);
  };
  const ctx = vm.createContext({
    analyze: analyzeFn,
    document: { getElementById: get, querySelector() { return null; }, documentElement: { lang } },
    window: { scrollTo() {}, print() {} },
    location: { search: "", hash: "" },
    URLSearchParams,
    fetch: async () => { throw new Error("unexpected network request"); },
  });
  const body = source.replace(/^import\s+\{\s*analyze\s*\}\s+from\s+["'][^"']+["'];\s*/, "");
  vm.runInContext(body + "\n;globalThis.auditAPI={render};", ctx, { timeout: 1000 });
  return { get, render: (data) => ctx.auditAPI.render(data, analyzeFn(data), true) };
}
const visibleUserText = (markup) => {
  let s = markup.replace(/<script[\s\S]*?<\/script>/gi, " ").replace(/<style[\s\S]*?<\/style>/gi, " ");
  let prev;
  do { prev = s; s = s.replace(/<details\b[\s\S]*?<\/details>/gi, " "); } while (s !== prev);
  return s.replace(/<svg[\s\S]*?<\/svg>/gi, " ").replace(/<[^>]+>/g, " ").replace(/&[a-z#0-9]+;/gi, " ");
};
const wordCount = (text) => (text.match(/\p{L}+(?:[-’']\p{L}+)*/gu) || []).length;
const ruRender = renderReport("report/report.js", analyzeRu, "ru");
ruRender.render(demo);
const ruDemoHtml = ruRender.get("result-top").innerHTML + ruRender.get("report").innerHTML;
const enRender = renderReport("en/report/report.en.js", analyzeEn, "en");
enRender.render(demo);
const enDemoHtml = enRender.get("result-top").innerHTML + enRender.get("report").innerHTML;
const ruWords = wordCount(visibleUserText(ruDemoHtml));
const enWords = wordCount(visibleUserText(enDemoHtml));
assert.ok(ruWords >= 600 && ruWords <= 900, `RU user-layer word count ${ruWords} is outside 600–900`);
assert.ok(enWords >= 600 && enWords <= 900, `EN user-layer word count ${enWords} is outside 600–900`);
assert.ok(Math.abs(ruWords - enWords) <= 80, `RU/EN user-layer word counts diverge: ${ruWords} vs ${enWords}`);
for (const marker of ["20%", "88,4%", "21,2", "15 из 15", "Процессор", "Память", "Системный диск", "Автозагрузка", "Стабильность", "Полнота проверки"]) {
  assert.ok(ruDemoHtml.includes(marker), `RU rendered demo is missing ${marker}`);
}
for (const marker of ["20%", "88.4%", "21.2", "15 of 15", "Processor", "Memory", "System drive", "Startup", "Stability", "Check completeness"]) {
  assert.ok(enDemoHtml.includes(marker), `EN rendered demo is missing ${marker}`);
}
const findingOrder = (markup) => [...markup.matchAll(/<article class="finding [^"]+" id="finding-([^"]+)"/g)].map((m) => m[1]);
assert.deepEqual(findingOrder(enDemoHtml), findingOrder(ruDemoHtml), "RU/EN finding order and numbering must match");
const tileStatuses = (markup) => [...markup.matchAll(/<article class="tile ([^"]+)" id="tile-([^"]+)"/g)].map((m) => [m[2], m[1]]);
assert.deepEqual(tileStatuses(enDemoHtml), tileStatuses(ruDemoHtml), "RU/EN summary tile statuses must match");
for (const bad of ["Confidence:", "Likely cause", "Balance wheel", "Strong sides", "Constraint", "Health Score", "Сильная сторона", "Узкое место", "Колесо баланса"]) {
  assert.ok(!enDemoHtml.includes(bad), `EN rendered demo contains forbidden text: ${bad}`);
}
assert.match(enDemoHtml, /Network: not measured in this check/);
assert.match(enDemoHtml, /How to disable startup apps/);
assert.match(enDemoHtml, /Microsoft/);
assert.match(ruDemoHtml, /Сеть: в этой проверке не измерялась/);
assert.match(ruDemoHtml, /Как отключить программы в автозагрузке/);

// Quiet event log: both languages say "no signals in available data", never "healthy".
const calm = structuredClone(demo);
calm.events.bugchecks = [];
calm.events.whea = [];
calm.events.app_hangs = [];
calm.events.update_failures = [];
calm.events.unexpected_shutdown_count = 0;
calm.events.kernel_power_41_count = 0;
ruRender.render(calm);
enRender.render(calm);
const ruCalm = ruRender.get("report").innerHTML;
const enCalm = enRender.get("report").innerHTML;
assert.match(ruCalm, /Сигналов не видно по доступным данным/);
assert.match(enCalm, /No signals seen in the available data/);
const calmVisible = visibleUserText(ruCalm + enCalm);
assert.ok(!/healthy|здоров/i.test(calmVisible.replace(/не оценка здоровья ПК|not a health score/gi, "")), "no-signal copy must not claim health");

console.log("English site and analyzer regression: OK");
