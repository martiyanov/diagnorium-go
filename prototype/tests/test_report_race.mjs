import assert from "node:assert/strict";
import fs from "node:fs/promises";
import path from "node:path";
import vm from "node:vm";
import { fileURLToPath } from "node:url";
import { analyze } from "../../landing/diagnorium/assets/analyzer.js";

const here = path.dirname(fileURLToPath(import.meta.url));
const root = path.resolve(here, "..", "..");
const demo = JSON.parse(await fs.readFile(path.join(root, "landing", "diagnorium", "demo.json"), "utf8"));
const reportSource = await fs.readFile(path.join(root, "landing", "diagnorium", "report", "report.js"), "utf8");
const reportCss = await fs.readFile(path.join(root, "landing", "diagnorium", "report", "report.css"), "utf8");
const reportEnSource = await fs.readFile(path.join(root, "landing", "diagnorium", "en", "report", "report.en.js"), "utf8");
const metricaSource = await fs.readFile(path.join(root, "landing", "diagnorium", "assets", "metrica.js"), "utf8");

function makeReport() {
  const nodes = new Map();
  const requests = [];
  const get = (id) => {
    if (!nodes.has(id)) nodes.set(id, { innerHTML: "", textContent: "", hidden: false, value: "", addEventListener() {}, setAttribute() {}, removeAttribute() {}, scrollIntoView() {}, querySelector() { return null; }, classList: { add() {}, remove() {} } });
    return nodes.get(id);
  };
  const ctx = vm.createContext({
    analyze, document: { getElementById: get, querySelector() { return null; } },
    window: { scrollTo() {}, print() {} }, location: { search: "" },
    URLSearchParams, fetch: async (...args) => { requests.push(args); throw new Error("unexpected network request"); },
  });
  const body = reportSource.replace(/^import\s+\{\s*analyze\s*\}\s+from\s+["'][^"']+["'];\s*/, "");
  vm.runInContext(body + "\n;globalThis.auditAPI={validateData,loadFromFile,render,metricsHtml,shareSummaryText,shareCardModel};", ctx, { timeout: 1000 });
  return { api: ctx.auditAPI, get, requests };
}

{
  const { api } = makeReport();
  assert.equal(api.validateData(demo), true);
  assert.throws(() => api.validateData({ schema_version: "0.2", diagnostics: { module_results: [] } }));
}

{
  const { api } = makeReport();
  const result = analyze(demo);
  const ru = api.shareSummaryText(result, false, false);
  assert.match(ru, /15 из 15 проверок/);
  assert.match(ru, /находок: 8/);
  assert.match(ru, /из них с высоким приоритетом: 1/);
  assert.match(ru, /utm_source=share_result/);
  assert.doesNotMatch(ru, /HP|Pavilion|C:|diagnorium-report\.json|диагностика/i, "share text must not include personal or device-specific data");
  const en = api.shareSummaryText(result, false, true);
  assert.match(en, /15 of 15 checks/);
  assert.match(en, /diagnorium\.com\/en\//);
  const card = api.shareCardModel(result, false, false);
  assert.equal(card.headline, "Есть что проверить");
  assert.equal(card.checksValue, "15 / 15");
  assert.equal(card.findingsValue, "8");
  assert.equal(card.highValue, "1");
  assert.doesNotMatch(JSON.stringify(card), /HP|Pavilion|C:/);
  const demoCard = api.shareCardModel(result, true, true);
  assert.equal(demoCard.kicker, "EXAMPLE REPORT");
  assert.equal(demoCard.tagline, "Check first. Buy later.");
}

{
  const { api } = makeReport();
  const partial = structuredClone(demo);
  partial.memory = null;
  const memoryModule = partial.diagnostics.module_results.find((m) => m.id === "memory.usage");
  memoryModule.ok = false;
  memoryModule.status = "error";
  memoryModule.error = "RuntimeException";
  assert.equal(api.validateData(partial), true, "valid partial diagnostics must remain viewable");
  const r = analyze(partial);
  assert.match(r.verdict, /Недостаточно данных/);
  assert.notEqual(r.coverage.level, "good");
}

{
  const { api } = makeReport();
  const zero = structuredClone(demo);
  zero.memory.total_mb = 0;
  zero.memory.available_mb = 0;
  zero.memory.load_percent = 0;
  assert.equal(api.validateData(zero), true);
  assert.notEqual(analyze(zero).coverage.level, "good", "zero total RAM is not valid coverage");
  const emptyRows = structuredClone(demo);
  emptyRows.volumes = [{}];
  emptyRows.disks = [{}];
  assert.notEqual(analyze(emptyRows).coverage.level, "good", "empty rows are not valid coverage");
}

{
  const { api, get } = makeReport();
  get("result").hidden = true;
  get("error").hidden = true;
  let read = false;
  await api.loadFromFile({ name: "huge.json", size: 6 * 1024 * 1024, text: async () => { read = true; return "{}"; } });
  assert.equal(read, false);
  assert.equal(get("result").hidden, true);
  assert.match(get("error").textContent, /5 МБ|больше/i);
}

{
  const { api, get } = makeReport();
  let resolveFirst;
  const first = api.loadFromFile({ name: "slow.json", size: 1, text: () => new Promise((resolve) => { resolveFirst = resolve; }) });
  const fast = structuredClone(demo);
  fast.system.model = "FAST-LATEST";
  await api.loadFromFile({ name: "fast.json", size: 1, text: async () => JSON.stringify(fast) });
  resolveFirst(JSON.stringify({ ...demo, system: { manufacturer: "OLD", model: "OLD-STALE" } }));
  await first;
  assert.match(get("result-top").innerHTML, /FAST-LATEST/);
  assert.doesNotMatch(get("result-top").innerHTML, /OLD-STALE/);
}

{
  const { api, get } = makeReport();
  api.render(demo, analyze(demo), true);
  const html = get("report").innerHTML;
  const headings = [
    "1. Краткое заключение", "2. Что делать в первую очередь",
    "3. Обнаруженные проблемы и наблюдения", "4. Что стоит проверить дополнительно",
    "5. Что имеет смысл обновить", "6. Что покупать не стоит",
    "7. Подробные технические измерения", "8. Ограничения и непроверенные гипотезы",
  ];
  let previous = -1;
  for (const heading of headings) {
    const at = html.indexOf(heading);
    assert.ok(at > previous, `missing or out-of-order report section: ${heading}`);
    previous = at;
  }
  assert.match(html, /class="report-layout"/);
  assert.equal((html.match(/class="toc-num"/g) || []).length, 9, "TOC must contain passport + 8 sections");
  const toc = (html.match(/<nav class="report-toc"[\s\S]*?<\/nav>/) || [""])[0];
  assert.doesNotMatch(toc, /<\/span><span>\d+\.\s/, "TOC must not repeat section numbers");
  const top = get("result-top").innerHTML;
  for (const id of [
    "passport", "report-summary", "report-causes", "report-free",
    "report-next", "report-upgrades", "report-purchases", "report-metrics", "report-limits",
  ]) {
    assert.ok(html.includes(`href="#${id}"`), `TOC link is missing: ${id}`);
    assert.ok((id === "passport" ? top : html).includes(`id="${id}"`), `report anchor is missing: ${id}`);
  }
  assert.match(top, /<section class="passport" id="passport"/);
  assert.match(top, /Паспорт устройства/);
  for (const field of ["Операционная система", "Процессор", "Оперативная память", "Системный диск", "Дата проверки", "Проверки", "Права доступа", "Версия правил"]) {
    assert.ok(top.includes(field), `passport field is missing: ${field}`);
  }
  assert.match(top, /15 из 15/);
  assert.match(top, /build 26300/);
  assert.equal((html.match(/<dl class="f-meta">/g) || []).length, 8, "every finding must have a metadata row");
  assert.equal((html.match(/<dt>Приоритет:<\/dt>/g) || []).length, 8);
  assert.equal((html.match(/<dt>Вид вывода:<\/dt>/g) || []).length, 8);
  assert.equal((html.match(/<dt>Уверенность:<\/dt>/g) || []).length, 0);
  assert.doesNotMatch(html, /уверенност/i, "confidence wording must be gone");
  assert.match(html, /<dt>Вид вывода:<\/dt><dd>Предположение<\/dd>/);
  assert.match(html, /<dt>Приоритет:<\/dt><dd>Высокий<\/dd>/);
  assert.match(html, /class="balance" id="report-balance" aria-labelledby="report-balance-title"/);
  assert.match(html, /id="report-balance-title">Колесо баланса/);
  assert.equal((html.match(/class="balance-wedge is-/g) || []).length, 6, "wheel must have six equal sectors");
  assert.equal((html.match(/class="balance-item is-/g) || []).length, 6, "wheel list must have six rows");
  assert.match(html, /class="balance-visual" aria-hidden="true"/);
  assert.match(html, /<span class="balance-center-kicker">Узкое место<\/span>\s*<strong>Стабильность<\/strong>\s*<span class="balance-center-sub">запас 1 из 4<\/span>/);
  assert.match(html, /<h4>Узкие места<\/h4>/);
  assert.match(html, /<h4>Сильные стороны<\/h4>/);
  assert.match(html, /Сначала — узкое место\./);
  assert.match(html, /class="balance-wedge-icon is-alert"/);
  assert.match(html, /class="balance-legend"/);
  assert.match(html, /class="balance-guide"/);
  assert.equal((html.match(/class="balance-level" aria-hidden="true"><i class="on"><\/i><i class="on"><\/i><i class="on"><\/i><i class="on"><\/i>/g) || []).length, 2, "two strong sides must show four margin pips");
  assert.match(html, /<li class="balance-item is-alert is-top">[\s\S]*?class="balance-level" aria-hidden="true"><i class="on"><\/i><i class=""><\/i><i class=""><\/i><i class=""><\/i><\/span>\s*Узкое место/, "the constraint must show the shortest margin (one pip)");
  assert.match(html, /class="balance-top-outline"/);
  assert.match(html, /class="balance-top-pointer"/);
  assert.match(html, /href="#finding-bugchecks">Подробнее →<\/a>/);
  assert.match(html, /мощность процессора не измерялась/);
  assert.match(html, /приоритет внимания, не оценка мощности/);
  assert.doesNotMatch(html, /\d+\s*\/\s*100/, "wheel must not show a /100 score");
  assert.ok(html.indexOf("Колесо баланса") > html.indexOf("Сколько удалось проверить:"), "wheel must follow the verdict/coverage");
  assert.ok(html.indexOf("Колесо баланса") < html.indexOf("Как читать: <b>подтверждённый факт"), "wheel must precede the general reading note");
  const findingsBlock = html.slice(html.indexOf("3. Обнаруженные проблемы и наблюдения"), html.indexOf("4. Что необходимо дополнительно проверить"));
  assert.match(html, /class="limits plan-list"/);
  assert.ok(html.includes('href="#finding-bugchecks"'), "plan must link to the first finding");
  assert.equal((html.match(/<div class="rec-box">/g) || []).length, 0, "finding cards must not repeat recommendations");
  assert.ok(findingsBlock.indexOf("<dd>Высокий</dd>") < findingsBlock.indexOf("<dd>Средний</dd>"), "high-priority finding must come before medium findings");
  assert.match(html, /<dt>Вид вывода:<\/dt><dd>Подтверждённый факт<\/dd>/);
  assert.equal((html.match(/class="f-severity"/g) || []).length, 0, "old severity pill is back");
  assert.equal((html.match(/class="confidence"/g) || []).length, 0, "old confidence line is back");
  assert.equal(get("result").hidden, false);
  assert.equal(get("loader").hidden, true);
}

assert.match(reportSource, /function standaloneReportHtml\(\)/);
assert.match(reportSource, /id="diagnorium-data"/);
assert.match(reportSource, /\$\("download-html"\)/);
assert.match(reportSource, /diagnorium-data/);
assert.match(reportSource, /reportReview\.hidden = isDemo/);
assert.match(reportSource, /#report=/);
assert.match(reportSource, /#reportz=/);
assert.match(reportSource, /DecompressionStream/);
assert.match(reportSource, /history\.replaceState/);
assert.match(reportEnSource, /#report=/);
assert.match(reportEnSource, /#reportz=/);
assert.match(metricaSource, /#reportz\?=/);
assert.match(metricaSource, /location\.href\.split\("#"\)\[0\]/);
assert.match(metricaSource, /url: cleanUrl/);
assert.match(reportSource, /https:\/\/ru\.omarchy\.org\/manual\/getting-started\//);

{
  const reportPage = await fs.readFile(path.join(root, "landing", "diagnorium", "report", "index.html"), "utf8");
  assert.match(reportPage, /class="report-alt report-monitor"/);
  assert.match(reportPage, /https:\/\/martiyanov\.github\.io\/lmon\//);
  assert.match(reportPage, /lmon не хранит историю и показывает только текущее состояние/);
  assert.match(reportPage, /отдельная открытая утилита того же автора/);
  assert.ok(!reportPage.includes("lmon — часть Diagnorium"), "lmon must stay a separate project");
}
assert.match(reportSource, /https:\/\/ru\.omarchy\.org\/manual\/dual-boot-install\//);
assert.match(reportEnSource, /https:\/\/omarchy\.org\/manual\/getting-started\//);
assert.match(reportEnSource, /https:\/\/omarchy\.org\/manual\/dual-boot-install\//);
assert.match(reportCss, /\.report-review \{/);
assert.match(reportCss, /\.audit-success-title \{/);
assert.match(reportEnSource, /function standaloneReportHtml\(\)/);
assert.match(reportCss, /\.report-layout \{ display: grid;/);
assert.match(reportCss, /\.report-toc \{ position: sticky;/);
assert.match(reportCss, /\.f-meta \{ display: grid;/);
assert.match(reportCss, /@media \(max-width: 900px\) \{[\s\S]*?\.report-toc \{ position: static;/);
assert.match(reportCss, /@media print \{[\s\S]*?\.report-toc \{ position: static;/);
assert.match(reportEnSource, /reportTocHtml/);
assert.match(reportEnSource, /Device passport/);
assert.match(reportEnSource, /<dt>Priority:<\/dt>/);
assert.match(reportEnSource, /<dt>Type of finding:<\/dt>/);
assert.match(reportEnSource, /<dt>Confidence:<\/dt>/);
assert.ok(reportEnSource.includes("Report contents"));

console.log("report document / race / size / validation regression: OK");
