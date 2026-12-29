import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const here = path.dirname(fileURLToPath(import.meta.url));
const site = path.resolve(here, "..", "..", "landing", "diagnorium");
const read = (rel) => fs.readFileSync(path.join(site, rel), "utf8");

// Russian public copy, including generated report strings and JS dictionaries.
const ruFiles = [
  "index.html", "watch/index.html", "beyond-windows/index.html", "report/index.html", "report/report.js",
  "assets/analyzer.js", "privacy/index.html", "404.html",
  "download/README.txt", "download/README.en.txt", "llms.txt",
  "guides/disk-100/index.html", "guides/startup/index.html",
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

// B121: /guides/ index is gone. The Notes index and note pages are checked
// with the same banned phrases, except that the release note legitimately
// quotes the removed “Термины простыми словами” heading: it announces the
// removal, it does not bring the block back. The informal-address rule still
// applies in full.
const notesIndexRu = read("notes/index.html");
for (const m of notesIndexRu.matchAll(new RegExp(informal.source, "gi"))) {
  assert.fail(`notes/index.html: informal Russian "${m[0]}" in: ...${notesIndexRu.slice(Math.max(0, m.index - 55), m.index + m[0].length + 60).replace(/\s+/g, " ")}...`);
}
for (const [re, label] of banned) {
  if (/термины простыми словами/i.test(re.source)) continue;
  assert.doesNotMatch(notesIndexRu, re, `notes/index.html: ${label}`);
}
assert.ok(notesIndexRu.includes("Все заметки"), "notes/index.html: the “Все заметки” section heading is missing");
assert.ok(notesIndexRu.includes("Заметки · Diagnorium"), "notes/index.html: the Notes section heading is missing");

// New plain-language rules for the pages edited in this pass. The main page,
// report.js/analyzer.js and llms.txt are handled by other edits, so the new
// stamps are checked only on the files owned here. Old phrases are still
// banned above, but those regexes never require the old copy to exist.
const ownRuFiles = [
  "watch/index.html", "beyond-windows/index.html", "report/index.html",
  "privacy/index.html", "404.html", "download/README.txt",
];
const newStamps = [
  [/файлы остаются у вас/i, "штамп «Файлы остаются у вас»"],
  [/данные остаются у вас/i, "штамп «Данные остаются у вас»"],
  [/отчёт оста(?:ётся|нется) у вас/i, "штамп «Отчёт остаётся у вас»"],
  [/интерфейс и отчёты\s*[—–-]\s*на русском/i, "штамп «Интерфейс и отчёты — на русском»"],
  [/в отчёте\s*[—–-]\s*находки/i, "штамп «В отчёте — находки»"],
  [/термины простыми словами/i, "лишний блок «Термины простыми словами»"],
  [/что делать дальше/i, "штамп «Что делать дальше»"],
  [/получить отчёт/i, "штамп «Получить отчёт»"],
  [/выявленн\w*\s+находк/i, "«Выявленные находки»"],
  [/осуществля\w*\s+сбор/i, "канцелярит «Осуществляет сбор»"],
  [/рекомендации по улучшению производительности/i, "штамп «Рекомендации по улучшению производительности»"],
  [/выполнить диагностику системы/i, "штамп «Выполнить диагностику системы»"],
  [/апгрейд/i, "англицизм «апгрейд»"],
  [/[\"']?Тома и место[\"']?/i, "калька «Тома и место»"],
];
let ownHits = 0;
// 1.7.3: download/README.txt quotes the real app/report section title verbatim:
// «Что делать дальше». Only that exact quoted title is allowed, and only in
// the README; the bare stamp is still banned there and everywhere else.
const README_SECTION_QUOTE = "«Что делать дальше»";
for (const rel of ownRuFiles) {
  const s = read(rel);
  for (const [re, label] of newStamps) {
    const scannable = rel === "download/README.txt" && label === "штамп «Что делать дальше»"
      ? s.replaceAll(README_SECTION_QUOTE, "")
      : s;
    if (re.test(scannable)) { console.error(`${rel}: ${label}`); ownHits++; }
  }
}
assert.equal(ownHits, 0, `${ownHits} new Russian stamp(s) found`);
assert.ok(read("download/README.txt").includes(README_SECTION_QUOTE), "README: the quoted app section title «Что делать дальше» is missing or misspelled");
assert.match(read("download/README.txt"), /Доступны русский и английский языки/, "README: plain wording about available languages is missing");
assert.match(read("watch/index.html"), /Данные не уходят в сеть/, "Watch page: plain wording about local data is missing");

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
assert.match(ruIndex, /Windows опять тормозит и глючит\.<br><em class="hero-question">Выясним, почему и что с этим делать\.<\/em><\/h1>/);
assert.match(ruIndex, /<div class="pill"><span class="dot"><\/span> Бесплатная диагностика Windows<\/div>/);
const pill = (ruIndex.match(/<div class="pill">[\s\S]*?<\/div>/) || [""])[0];
assert.doesNotMatch(pill, /1\.7\.\d+/, "version should not be in the hero pill");
// The startup guide keeps the same plain-language rule: no bare tech acronyms
// or drive paths in visible copy.
const startupRu = read("guides/startup/index.html")
  .replace(/<script[\s\S]*?<\/script>/g, " ")
  .replace(/<[^>]+>/g, " ");
for (const [re, label] of [
  [/\bPATH\b/, "переменная PATH"],
  [/\bJSON\b/, "JSON"],
  [/\bHTML\b/, "HTML"],
  [/\bACPI\b|\bWHEA\b|bugcheck/i, "ACPI/WHEA/bugcheck"],
  [/\bEXE\b|\bZIP\b/, "EXE/ZIP"],
  [/\bSSD\b|\bHDD\b/, "SSD/HDD"],
  [/[A-Z]:\\|>C:/, "путь или буква диска"],
]) {
  assert.doesNotMatch(startupRu, re, `startup guide: ${label} must be explained or avoided in public copy`);
}
const footer = (ruIndex.match(/<footer class="footer">[\s\S]*?<\/footer>/) || [""])[0];
assert.match(footer, /1\.7\.3(?![0-9])/, "version must be shown in the footer");
assert.doesNotMatch(footer, /1\.7\.2(?![0-9])/, "stale 1.7.2 version must not remain in the footer");
assert.doesNotMatch(ruIndex, /Diagnorium-1\.7\.2-win-x64\.zip/, "main page: stale 1.7.2 ZIP link is back");
const nav = (ruIndex.match(/<nav class="top-nav"[\s\S]*?<\/nav>/) || [""])[0];
assert.doesNotMatch(nav, /links\.martiyanov\.com/, "all-projects link must be moved from the top nav to the footer");
// B121: one Notes link replaces the old “Новости” + “Статьи” pair.
assert.ok(nav.includes('<a href="notes/">Заметки</a>'), "main nav: Notes link is missing");
assert.doesNotMatch(nav, /href="(?:\.\/)?(?:news|guides)\/"/, "main nav: old News/Guides links are back");
assert.doesNotMatch(nav, />\s*(?:Новости|Статьи)\s*</, "main nav: old «Новости»/«Статьи» labels are back");
assert.match(footer, /<a href="notes\/">Заметки<\/a>/, "footer: Notes link is missing");
assert.doesNotMatch(footer, />\s*(?:Новости|Статьи)\s*</, "footer: old «Новости»/«Статьи» labels are back");
assert.match(footer, /href="https:\/\/martiyanov\.com\/"/, "all-projects link must remain in the footer");
const beyond = read("beyond-windows/index.html");
assert.match(beyond, /Может быть, сначала попробовать Omarchy\?/);
assert.doesNotMatch(beyond, /Купить память или попробовать Omarchy/);

console.log("Russian style and tone regression: OK");
