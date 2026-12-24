import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const here = path.dirname(fileURLToPath(import.meta.url));
const site = path.resolve(here, "..", "..", "landing", "diagnorium");
const read = (rel) => fs.readFileSync(path.join(site, rel), "utf8");

// Russian public copy, including generated report strings and JS dictionaries.
const ruFiles = [
  "index.html", "beyond-windows/index.html", "report/index.html", "report/report.js",
  "assets/analyzer.js", "assets/audit-form.js", "privacy/index.html", "remote-help/index.html",
  "download/README.txt", "download/README.en.txt", "llms.txt",
];
const informal = /(?<![А-Яа-яЁёA-Za-z])(ты|тебя|тебе|тобой|твой|твоя|твоё|твое|твои|твоих|твоим|твою|твоего|твоей|твоём|твоем|давай|попробуй|скачай|нажми|выбери|открой|запусти|проверь|напиши|посмотри|расскажи|сохрани|возьми|выполни|запиши|остановись|загрузись|устанавливай|перезагрузись|дождись|выключи)(?![А-Яа-яЁёA-Za-z])/i;
const banned = [
  [/не верить на слово/i, "клише «Не верить на слово»"],
  [/что показывает diagnost?ium[^<]*и чего/i, "канцелярский блок «что показывает и чего не показывает»"],
  [/без удалённого доступа/i, "лишний блок «Без удалённого доступа» на главной"],
  [/купить память\s*[—–-]\s*или попробовать omarchy/i, "старая рамка «купить память или Omarchy»"],
  [/тип вывода:/i, "калька «Тип вывода»"],
  [/какие проверки сработали/i, "разговорное «проверки сработали»"],
  [/["'>]модули["'<]/i, "термин «Модули» в пользовательском отчёте"],
  [/какие апгрейды имеют смысл/i, "калька «апгрейды» в заголовке"],
  [/[\"']?Тома и место[\"']?/i, "калька «Тома и место»"],
  [/Память <small>занято<\/small>/, "несогласованное «Память занято»"],
  [/8 наблюдений/, "8 результатов — это находки; «наблюдение» — только тип вывода"],
  [/а не догадка/, "лишнее противопоставление «а не догадка»"],
  [/направление наберёт спрос/, "канцелярит «направление наберёт спрос»"],
  [/ничего никуда не отправляет/, "двусмысленное «ничего никуда не отправляет»"],
];
let hits = 0;
for (const rel of ruFiles) {
  const s = read(rel);
  for (const m of s.matchAll(new RegExp(informal.source, "gi"))) {
    // Skip English-only files where a word can accidentally match.
    if (rel === "download/README.en.txt" || rel === "llms.txt") continue;
    console.error(`${rel}: informal Russian "${m[0]}" in: ...${s.slice(Math.max(0,m.index-55), m.index+m[0].length+60).replace(/\s+/g," ")}...`);
    hits++;
  }
  for (const [re, label] of banned) {
    if (re.test(s)) { console.error(`${rel}: ${label}`); hits++; }
  }
}
assert.equal(hits, 0, `${hits} Russian style issue(s) found`);

const ruIndex = read("index.html");
const ruVisible = ruIndex.replace(/<script[\s\S]*?<\/script>/g, " ").replace(/<[^>]+>/g, " ");
for (const [re, label] of [
  [/\bPATH\b|PATH-/, "переменная PATH"],
  [/\bJSON\b|JSON-файл|JSON-отчёт/, "JSON в пользовательском тексте"],
  [/\bHTML\b|HTML-файл|HTML-отчёт/, "HTML в пользовательском тексте"],
  [/\bHTTPS\b/, "аббревиатура HTTPS"],
  [/SHA-256/, "SHA-256"],
  [/ACPI|WHEA|bugcheck|TEMP/i, "технические сокращения ACPI/WHEA/bugcheck/TEMP"],
  [/include-cleanup-sizes/, "флаг командной строки"],
  [/\bEXE\b|\bZIP\b/, "аббревиатуры EXE/ZIP"],
  [/\bSSD\b|\bHDD\b/, "аббревиатуры SSD/HDD"],
  [/[A-Z]:\\|>C:/, "путь или буква диска в пользовательском тексте"],
]) {
  assert.doesNotMatch(ruVisible, re, `main page: ${label} must be explained or replaced with plain Russian`);
}
assert.match(ruIndex, /Windows опять тормозит и глючит\.<br><em class="hero-question">Выясним, из-за чего и что с этим делать\.<\/em><\/h1>/);
assert.match(ruIndex, /<div class="pill"><span class="dot"><\/span> Бесплатная диагностика Windows<\/div>/);
const pill = (ruIndex.match(/<div class="pill">[\s\S]*?<\/div>/) || [""])[0];
assert.doesNotMatch(pill, /0\.3\.0-go-preview/, "version should not be in the hero pill");
const footer = (ruIndex.match(/<footer class="footer">[\s\S]*?<\/footer>/) || [""])[0];
assert.match(footer, /0\.3\.0-go-preview/, "version must be shown in the footer");
const nav = (ruIndex.match(/<nav class="top-nav"[\s\S]*?<\/nav>/) || [""])[0];
assert.doesNotMatch(nav, /links\.martiyanov\.com/, "all-projects link must be moved from the top nav to the footer");
assert.match(footer, /links\.martiyanov\.com/, "all-projects link must remain in the footer");
const beyond = read("beyond-windows/index.html");
assert.match(beyond, /Может быть, сначала попробовать Omarchy\?/);
assert.doesNotMatch(beyond, /Купить память или попробовать Omarchy/);

console.log("Russian style and tone regression: OK");
