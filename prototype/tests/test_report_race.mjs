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
  // B104: the wheel is gone from the report; the first screen is the same
  // measurement summary as in the app. No Health Score, no "strong side" for
  // a normal CPU snapshot, and no "system SSD + page file on HDD" mixture.
  assert.match(top, /class="passport-details"/, "passport must be a compact <details> row");
  assert.match(html, /<section class="summary" id="report-summary"/);
  assert.match(html, /class="summary-verdict is-alert"/);
  assert.match(html, /Главный сигнал/);
  assert.match(html, /Есть что проверить/);
  assert.match(html, /Находок: 8 · высокий приоритет: 1/);
  for (const id of ["cpu", "memory", "disk", "startup", "stability", "completeness"]) {
    assert.match(html, new RegExp(`id="tile-${id}"`), `summary tile is missing: ${id}`);
  }
  for (const label of ["Процессор", "Память", "Системный диск", "Автозагрузка", "Стабильность", "Полнота проверки"]) {
    assert.ok(html.includes(label), `summary tile label is missing: ${label}`);
  }
  assert.match(html, /id="tile-cpu"[\s\S]*?<b>20%<\/b>/);
  assert.match(html, /id="tile-memory"[\s\S]*?<b>88,4%<\/b>/);
  assert.match(html, /id="tile-memory"[\s\S]*?class="bar-fill"/);
  assert.match(html, /id="tile-disk"[\s\S]*?<b>21,2<\/b>/);
  assert.match(html, /id="tile-startup"[\s\S]*?<b>10<\/b>/);
  assert.match(html, /id="tile-stability"[\s\S]*?<b>2<\/b>/);
  assert.match(html, /id="tile-stability"[\s\S]*?<svg class="timeline"/);
  assert.match(html, /id="tile-completeness"[\s\S]*?<b>15 из 15<\/b>/);
  assert.doesNotMatch(html, /report-balance|Колесо баланса|class="balance\b/, "the wheel must leave the report");
  assert.doesNotMatch(html, /Сильная сторона|Узкое место|запас \d+ из 4/, "no wheel-style verdicts or margin scores");
  const diskTileBlock = (html.match(/<article class="[^"]*" id="tile-disk"[\s\S]*?<\/article>/) || [""])[0];
  assert.doesNotMatch(diskTileBlock, /системный SSD/i, "the system drive tile must not mix media type with page-file state");
  assert.match(html, /id="tile-disk"[\s\S]*?<b>21,2<\/b>[\s\S]*?свободно 17,9% · SSD/);
  assert.match(html, /id="tile-disk"[\s\S]*?Файл подкачки — на HDD\. <a href="#finding-pagefile_on_hdd">/);
  // A warning without a finding still carries an action and a link.
  const diskTile = (html.match(/<article class="tile is-warn" id="tile-disk"[\s\S]*?<\/article>/) || [""])[0];
  assert.match(diskTile, /Повод проверить/);
  assert.match(diskTile, /Свободно меньше 25%/);
  assert.match(diskTile, /href="#report-upgrades"/, "disk warn without a finding must link to the action section");
  // Network is never silently "ok" and is never a seventh wheel sector.
  assert.match(html, /Сеть: в этой проверке не измерялась/);
  assert.match(html, /href="\.\.\/#how">Как проверить интернет в приложении/);
  // B109: a normal link to the official Microsoft guide plus the short steps.
  assert.match(html, /https:\/\/support\.microsoft\.com\/ru-ru\/windows\/experience\/startup-boot\/configure-startup-applications-in-windows/);
  assert.match(html, /Как отключить программы в автозагрузке/);
  assert.match(html, /Ctrl<\/kbd> \+ <kbd>Shift<\/kbd> \+ <kbd>Esc<\/kbd>/);
  assert.match(html, /Автозагрузка приложений/);
  assert.match(html, /Не удаляйте программу/);
  assert.match(html, /Вернуть программу можно там же/);
  // One finding — one explanation, one action, one verification; evidence is collapsed.
  assert.equal((html.match(/class="f-action"/g) || []).length, 8, "each finding needs one action");
  assert.equal((html.match(/class="f-check"/g) || []).length, 8, "each finding needs one way to check");
  assert.equal((html.match(/<details class="evidence-box">/g) || []).length, 8, "evidence must be collapsed");
  // Technical sections are present but collapsed; full report is not poorer than the short one.
  assert.match(html, /<details class="tech-details">/);
  for (const block of ["Запущенные процессы", "Температура (ACPI)", "Накопители и SMART", "Драйверы и защита", "Очистка"]) {
    assert.ok(html.includes(block), `technical block is missing: ${block}`);
  }
  assert.match(html, /ACPI, а не ядра процессора/);
  assert.match(html, /HealthStatus — административный статус Windows Storage, а не пройденный SMART-тест/);
  assert.match(html, /Win32_StartupCommand — неполный список/);
  // The wheel's old position assertions are replaced by the new information order:
  // summary -> findings -> technical details -> limits.
  assert.ok(html.indexOf("Главный сигнал") < html.indexOf("2. Что делать в первую очередь"));
  assert.ok(html.indexOf("3. Обнаруженные проблемы и наблюдения") < html.indexOf("7. Подробные технические измерения"));
  assert.doesNotMatch(html, /\d+\s*\/\s*100/, "report must not show a /100 score");
  assert.doesNotMatch(html, /Health Score/i, "report must not introduce a Health Score");
  const findingsBlock = html.slice(html.indexOf("3. Обнаруженные проблемы и наблюдения"), html.indexOf("4. Что стоит проверить дополнительно"));
  assert.match(html, /class="limits plan-list"/);
  assert.ok(html.includes('href="#finding-bugchecks"'), "plan must link to the first finding");
  assert.equal((html.match(/<div class="rec-box">/g) || []).length, 0, "finding cards must not repeat recommendations");
  assert.ok(findingsBlock.indexOf("<dd>Высокий</dd>") < findingsBlock.indexOf("<dd>Средний</dd>"), "high-priority finding must come before medium findings");
  assert.ok(findingsBlock.indexOf("finding-bugchecks") < findingsBlock.indexOf("finding-update_failures"), "high finding card must precede medium cards");
  assert.match(html, /<dt>Вид вывода:<\/dt><dd>Подтверждённый факт<\/dd>/);
  assert.equal((html.match(/class="f-severity"/g) || []).length, 0, "old severity pill is back");
  assert.equal((html.match(/class="confidence"/g) || []).length, 0, "old confidence line is back");
  const visibleUserText = (markup) => {
    let s = markup.replace(/<script[\s\S]*?<\/script>/gi, " ").replace(/<style[\s\S]*?<\/style>/gi, " ");
    let prev;
    do { prev = s; s = s.replace(/<details\b[\s\S]*?<\/details>/gi, " "); } while (s !== prev);
    s = s.replace(/<svg[\s\S]*?<\/svg>/gi, " ").replace(/<[^>]+>/g, " ").replace(/&[a-z#0-9]+;/gi, " ");
    return s;
  };
  const userWords = (visibleUserText(top + html).match(/\p{L}+(?:[-’']\p{L}+)*/gu) || []).length;
  assert.ok(userWords >= 600 && userWords <= 900, `user-layer word count ${userWords} is outside 600–900`);
  assert.equal(get("result").hidden, false);
  assert.equal(get("loader").hidden, true);
}

{
  // A quiet log is not "healthy": the quick layer says that no signals are
  // visible in the available data, and the stability tile has no false "ok".
  const { api, get } = makeReport();
  const calm = structuredClone(demo);
  calm.events.bugchecks = [];
  calm.events.whea = [];
  calm.events.app_hangs = [];
  calm.events.update_failures = [];
  calm.events.unexpected_shutdown_count = 0;
  calm.events.kernel_power_41_count = 0;
  api.render(calm, analyze(calm), true);
  const calmHtml = get("report").innerHTML;
  const calmStability = (calmHtml.match(/<article class="tile is-ok" id="tile-stability"[\s\S]*?<\/article>/) || [""])[0];
  assert.match(calmStability, /Сигналов не видно по доступным данным/);
  assert.doesNotMatch(calmStability, /здоров|healthy|всё хорошо/i, "no-signal wording must not claim health");
}

{
  // High CPU without a finding is a warn with an action, not a "strong side".
  const { api, get } = makeReport();
  const hot = structuredClone(demo);
  hot.cpu.load_percent = 97;
  api.render(hot, analyze(hot), true);
  const hotHtml = get("report").innerHTML;
  const cpuTile = (hotHtml.match(/<article class="tile is-warn" id="tile-cpu"[\s\S]*?<\/article>/) || [""])[0];
  assert.match(cpuTile, /Повод проверить/);
  assert.match(cpuTile, /<b>97%<\/b>/);
  assert.match(cpuTile, /Диспетчер задач/);
  assert.doesNotMatch(hotHtml, /Сильная сторона/);
}

{
  // A failed CPU module shows "Нет данных", never 0% and never "ok".
  const { api, get } = makeReport();
  const partial = structuredClone(demo);
  const cpuModule = partial.diagnostics.module_results.find((m) => m.id === "cpu.summary");
  cpuModule.ok = false;
  cpuModule.status = "error";
  cpuModule.error = "RuntimeException";
  partial.cpu = null;
  api.render(partial, analyze(partial), true);
  const partialHtml = get("report").innerHTML;
  const cpuTile = (partialHtml.match(/<article class="tile is-unknown" id="tile-cpu"[\s\S]*?<\/article>/) || [""])[0];
  assert.match(cpuTile, /Нет данных/);
  assert.doesNotMatch(cpuTile, /<b>0%<\/b>/);
  assert.doesNotMatch(cpuTile, /Один снимок/);
}

{
  // Partial coverage: the completeness tile becomes a warning with a link,
  // the memory tile says "Нет данных" instead of 0%, and the verdict is not
  // reassuring.
  const { api, get } = makeReport();
  const partial = structuredClone(demo);
  const memoryModule = partial.diagnostics.module_results.find((m) => m.id === "memory.usage");
  memoryModule.ok = false;
  memoryModule.status = "error";
  memoryModule.error = "RuntimeException";
  partial.memory = null;
  const r = analyze(partial);
  api.render(partial, r, true);
  const partialHtml = get("report").innerHTML;
  const memoryTile = (partialHtml.match(/<article class="tile is-unknown" id="tile-memory"[\s\S]*?<\/article>/) || [""])[0];
  assert.match(memoryTile, /Нет данных/);
  assert.doesNotMatch(memoryTile, /<b>0%<\/b>/);
  const completenessTile = (partialHtml.match(/<article class="tile is-warn" id="tile-completeness"[\s\S]*?<\/article>/) || [""])[0];
  assert.match(completenessTile, /Есть пробелы/);
  assert.match(completenessTile, /href="#report-next"/, "coverage warning must link to what was not checked");
  assert.match(get("report").innerHTML, /Проверка неполная/);
  assert.doesNotMatch(get("report").innerHTML, /Сигналов не видно по доступным данным/);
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
assert.doesNotMatch(reportEnSource, /<dt>Confidence:<\/dt>/, "Confidence must not return to the EN report");
assert.doesNotMatch(reportSource, /<dt>Уверенность:<\/dt>/, "RU report keeps no confidence row");
assert.match(reportEnSource, /function summaryHtml\(/);
assert.match(reportEnSource, /id="report-summary"/);
assert.match(reportEnSource, /https:\/\/support\.microsoft\.com\/en-us\/windows\/experience\/startup-boot\/configure-startup-applications-in-windows/);
assert.match(reportSource, /https:\/\/support\.microsoft\.com\/ru-ru\/windows\/experience\/startup-boot\/configure-startup-applications-in-windows/);
assert.doesNotMatch(reportSource, /balanceHtml|report-balance/, "RU report must not render the wheel");
assert.doesNotMatch(reportEnSource, /balanceHtml|report-balance/, "EN report must not render the wheel");
assert.match(reportSource, /beforeprint/);
assert.match(reportEnSource, /beforeprint/);
assert.ok(reportEnSource.includes("Report contents"));

console.log("report document / race / size / validation regression: OK");
