import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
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
  "en/index.html", "en/report/index.html", "en/report/report.en.js",
  "en/remote-help/index.html", "en/beyond-windows/index.html",
  "assets/analyzer.en.js", "download/README.en.txt",
];
for (const rel of files) {
  let s = fs.readFileSync(path.join(site, rel), "utf8");
  // The language menu intentionally lists language names in their own scripts.
  s = s.replace(/<details class="lang-switch">[\s\S]*?<\/details>/g, "");
  assert.doesNotMatch(s, /[А-Яа-яЁё]/, `Russian text left in ${rel}`);
}
const enIndex = fs.readFileSync(path.join(site, "en/index.html"), "utf8");
const enReport = fs.readFileSync(path.join(site, "en/report/index.html"), "utf8");
const enReportSource = fs.readFileSync(path.join(site, "en/report/report.en.js"), "utf8");
assert.match(enIndex, /<html lang="en">/);
assert.match(enReportSource, /function balanceHtml\(/, "English report must render the balance wheel");
assert.match(enReportSource, /id="report-balance"/);
assert.match(enReportSource, /Balance wheel/);
assert.match(enReportSource, /Main signal/);
const enRemoteHelp = fs.readFileSync(path.join(site, "en/remote-help/index.html"), "utf8");
assert.match(enReport, /class="report-alt report-monitor"/);
assert.match(enReport, /https:\/\/martiyanov\.github\.io\/lmon\//);
assert.match(enReport, /separate open-source utility by the same author/);
assert.match(enReport, /keeps no history and does not prove that a cleanup helped/);
assert.match(enRemoteHelp, /https:\/\/martiyanov\.github\.io\/lmon\//);
assert.match(enRemoteHelp, /separate open-source utility by the same author/);
assert.ok(!enReport.includes("part of Diagnorium") && !enRemoteHelp.includes("part of Diagnorium") || /not part of Diagnorium/.test(enReport), "lmon must stay a separate project");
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
assert.match(enIndex, /href="\.\.\/download\/Diagnorium-0\.3\.0-go-preview-win-x64\.zip"/);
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

console.log("English site and analyzer regression: OK");
