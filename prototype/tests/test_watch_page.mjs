import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const here = path.dirname(fileURLToPath(import.meta.url));
const site = path.resolve(here, "..", "..", "landing", "diagnorium");
const read = (rel) => fs.readFileSync(path.join(site, rel), "utf8");

// The dedicated RU/EN "How Watch works" pages: what the user gets, a clearly
// labelled fictional result, thresholds, limits and an honest FAQ.
const pages = [
  {
    rel: "watch/index.html",
    lang: "ru",
    canonical: "https://diagnorium.ru/watch/",
    alt: "https://diagnorium.com/en/watch/",
    inlang: "ru-RU",
    locale: "ru_RU",
    image: "https://diagnorium.ru/og-image-ru.png",
    metrika: "115186874",
  },
  {
    rel: "en/watch/index.html",
    lang: "en",
    canonical: "https://diagnorium.com/en/watch/",
    alt: "https://diagnorium.ru/watch/",
    inlang: "en-US",
    locale: "en_US",
    image: "https://diagnorium.com/og-image-en.png",
    metrika: "115186892",
  },
];
for (const p of pages) assert.ok(fs.existsSync(path.join(site, p.rel)), `${p.rel}: Watch guide page is missing`);

for (const p of pages) {
  const s = read(p.rel);
  const h = s.slice(0, s.indexOf("</head>"));
  assert.match(s, new RegExp(`<html lang="${p.lang}">`), `${p.rel}: html lang`);
  assert.ok(h.includes(`<link rel="canonical" href="${p.canonical}">`), `${p.rel}: canonical`);
  assert.ok(h.includes(`<meta property="og:url" content="${p.canonical}">`), `${p.rel}: og:url`);
  assert.ok(h.includes(`<meta property="og:locale" content="${p.locale}">`), `${p.rel}: og:locale`);
  assert.ok(h.includes(`<meta property="og:image" content="${p.image}">`), `${p.rel}: og:image`);
  assert.ok(h.includes(`<meta property="og:image:width" content="1200">`), `${p.rel}: og:image:width`);
  assert.ok(h.includes(`<meta property="og:image:height" content="630">`), `${p.rel}: og:image:height`);
  assert.ok(h.includes('<meta name="twitter:card" content="summary_large_image">'), `${p.rel}: twitter card`);
  assert.ok(h.includes('<meta name="theme-color" content="#f2f5ef">'), `${p.rel}: theme-color`);
  assert.ok(h.includes('<meta name="application-name" content="Diagnorium">'), `${p.rel}: application-name`);
  assert.ok(h.includes('<link rel="manifest" href="/site.webmanifest">'), `${p.rel}: manifest`);
  assert.ok(s.includes('class="brand-mark"'), `${p.rel}: brand mark`);

  // hreflang: RU + EN + x-default pointing to EN.
  assert.equal((s.match(/<link rel="alternate" hreflang=/g) || []).length, 3, `${p.rel}: expected ru + en + x-default`);
  assert.ok(h.includes('<link rel="alternate" hreflang="ru" href="https://diagnorium.ru/watch/">'), `${p.rel}: hreflang ru`);
  assert.ok(h.includes('<link rel="alternate" hreflang="en" href="https://diagnorium.com/en/watch/">'), `${p.rel}: hreflang en`);
  assert.ok(h.includes('<link rel="alternate" hreflang="x-default" href="https://diagnorium.com/en/watch/">'), `${p.rel}: hreflang x-default`);
  assert.ok(s.includes(`hreflang="${p.lang}"`) && s.includes(p.alt.replace("https://", "https://")), `${p.rel}: language switch / alternate link`);

  // Meta lengths stay in the same corridor as the other landing pages.
  const titles = [...s.matchAll(/<title>(.*?)<\/title>/g)];
  assert.equal(titles.length, 1, `${p.rel}: one title`);
  assert.ok(titles[0][1].length <= 72, `${p.rel}: title too long`);
  const desc = s.match(/<meta name="description" content="([^"]+)">/);
  assert.ok(desc && desc[1].length >= 90 && desc[1].length <= 170, `${p.rel}: description length out of range`);

  // JSON-LD: WebPage + HowTo + FAQPage + SoftwareApplication + Organization.
  const ldMatch = s.match(/<script type="application\/ld\+json">\s*([\s\S]*?)\s*<\/script>/);
  assert.ok(ldMatch, `${p.rel}: JSON-LD is missing`);
  const ld = JSON.parse(ldMatch[1]);
  assert.equal(ld["@context"], "https://schema.org", `${p.rel}: JSON-LD context`);
  const graph = ld["@graph"];
  for (const type of ["WebPage", "HowTo", "FAQPage", "SoftwareApplication", "Organization"]) {
    assert.ok(graph.some((x) => x["@type"] === type), `${p.rel}: JSON-LD ${type} block`);
  }
  const page = graph.find((x) => x["@type"] === "WebPage");
  assert.equal(page.url, p.canonical, `${p.rel}: WebPage url`);
  assert.equal(page.inLanguage, p.inlang, `${p.rel}: WebPage inLanguage`);
  const howto = graph.find((x) => x["@type"] === "HowTo");
  assert.equal(howto.step.length, 3, `${p.rel}: HowTo has three steps`);
  assert.equal(howto.tool["@id"], p.lang === "ru" ? "https://diagnorium.ru/#software" : "https://diagnorium.com/en/#software", `${p.rel}: HowTo tool`);
  const faq = graph.find((x) => x["@type"] === "FAQPage");
  assert.equal(faq.mainEntity.length, 5, `${p.rel}: FAQ JSON-LD has five questions`);
  for (const q of faq.mainEntity) assert.ok(q.name && q.acceptedAnswer.text.length > 20, `${p.rel}: FAQ answer is too short`);
  const app = graph.find((x) => x["@type"] === "SoftwareApplication");
  assert.equal(app.softwareVersion, "1.8.0", `${p.rel}: app version`);
  assert.equal(app.isAccessibleForFree, true, `${p.rel}: app is free`);
  assert.equal(app.operatingSystem, "Windows 10, Windows 11", `${p.rel}: app OS`);
  const org = graph.find((x) => x["@type"] === "Organization");
  assert.equal(org["@id"], "https://diagnorium.ru/#organization", `${p.rel}: organization id`);
  assert.equal(page.publisher["@id"], org["@id"], `${p.rel}: page publisher`);
  assert.equal(app.publisher["@id"], org["@id"], `${p.rel}: app publisher`);

  // Analytics and CSP: same external style + metrics, no inline styles.
  assert.equal((s.match(/<script src="\/assets\/metrica\.js" defer><\/script>/g) || []).length, 1, `${p.rel}: Metrica loader`);
  const pixel = s.match(/<noscript><div class="metrika-pixel" aria-hidden="true"><img src="https:\/\/mc\.yandex\.ru\/watch\/(\d+)"/);
  assert.ok(pixel && pixel[1] === p.metrika, `${p.rel}: Metrica pixel`);
  assert.doesNotMatch(s, /style=/, `${p.rel}: inline style attribute is blocked by CSP`);
  assert.doesNotMatch(s, /<style[\s>]/, `${p.rel}: page styles belong to style.css`);
  assert.match(s, /href="\/style\.css\?v=[0-9a-f]{12}"/, `${p.rel}: versioned style.css`);

  // Back / home / download links.
  assert.ok(s.includes(`<a class="brand" href="${p.lang === "ru" ? "/" : "/en/"}"`), `${p.rel}: brand links home`);
  assert.ok(s.includes('href="/download/Diagnorium.exe" download'), `${p.rel}: EXE download`);
  assert.ok(s.includes("/download/SHA256SUMS.txt") || s.includes("download/Diagnorium.exe"), `${p.rel}: download area`);
  assert.ok(s.includes("watch") && s.includes('aria-current="page"'), `${p.rel}: current page is marked`);
  assert.ok(s.includes(p.lang === "ru" ? "← На главную" : "← Back to home"), `${p.rel}: back-to-home link`);
  // The page itself names the current product version and footer build.
  assert.ok(s.includes(p.lang === "ru" ? "версия 1.8.0" : "version 1.8.0"), `${p.rel}: current product version is missing`);
  assert.doesNotMatch(s, /1\.7\.3(?![0-9])/, `${p.rel}: stale 1.7.3 version is back`);
  const footer = (s.match(/<footer class="footer">[\s\S]*?<\/footer>/) || [""])[0];
  assert.match(footer, /1\.8\.0(?![0-9])/, `${p.rel}: current version must be in the footer`);

  // All local anchors / references must exist (same rule as test_coherence).
  const ids = new Set([...s.matchAll(/\bid="([^"]+)"/g)].map((m) => m[1]));
  for (const m of s.matchAll(/\b(?:href|src)="([^"]+)"/g)) {
    const u = m[1];
    if (/^(?:[a-z][a-z0-9+.-]*:)?\/\//i.test(u) || /^(?:mailto:|tel:|data:|javascript:)/i.test(u)) continue;
    if (u.startsWith("?")) continue;
    if (u.startsWith("#")) {
      if (u.length > 1) assert.ok(ids.has(u.slice(1)), `${p.rel}: missing anchor ${u}`);
      continue;
    }
    const rawPath = u.split("#")[0].split("?")[0];
    if (!rawPath) continue;
    let target = rawPath.startsWith("/") ? path.join(site, rawPath) : path.resolve(path.dirname(path.join(site, p.rel)), rawPath);
    if (rawPath.endsWith("/") || (fs.existsSync(target) && fs.statSync(target).isDirectory())) target = path.join(target, "index.html");
    assert.ok(fs.existsSync(target), `${p.rel}: broken local reference ${u}`);
  }
}

const ru = read("watch/index.html");
const en = read("en/watch/index.html");
const ruMain = (ru.match(/<main[\s\S]*?<\/main>/) || [""])[0];
const enMain = (en.match(/<main[\s\S]*?<\/main>/) || [""])[0];

// RU: new scenario, first screen, sparklines, honest results and the demo link.
for (const phrase of [
  "Поймать торможение", "Включается вручную", "Включается вручную", "в системном трее",
  "Начать наблюдение", "Сейчас тормозит", "Включите запись заранее", "Подождите ещё минуту",
  "Проверить компьютер", "Тормозит постоянно?", "Пример отчёта", 'href="example/"',
  "локальный отчёт", "лежит локально", "не отправляет его в сеть", "Данные не уходят в сеть",
  "Права администратора", "−60…+60 с", "−60…−15", "−15…+15", "+15…+60",
  "До отметки", "Около отметки", "После", "не «во время»",
  "Условный пример", "Крупные числа — средние по окну", "максимум около отметки — вторичным текстом",
  "commit", "файл подкачки", "Задержка диска", "Очередь диска", "Обмен страниц",
  "Шесть спарклайнов", "Вертикальная линия", "пропуски показаны разрывами", "не сглаживается", "Шкала каждого графика подписана",
  "Заметных изменений не обнаружено", "Что измерено", "Не измерялись", "Что проверить дальше",
  "GPU, FPS, температура, сеть и дисковая активность отдельных процессов",
  "Высокая нагрузка около отметки", "Недостаточно данных для сравнения",
  "Причину замедления установить не удалось", "существенно не изменились",
  "Что видно", "Что это может означать", "Что сделать", "Как проверить результат",
  "Отметка", "Ограничения", "Пример · вымышленные данные", "вымышленный",
  "Имена процессов вымышленные", "example-app.exe", "42,4 %", "24 %", "87 %", "31 %",
  "3 → 31 мс", "0,2 → 1,6",
  "Сводка в приложении", "Открыть подробный отчёт", "Записать ещё эпизод",
  "20 эпизодов", "50 МБ", "не ускоряет компьютер", "не ставит диагноз",
  "не заменяет разовую проверку", "Это запись измерений, а не диагноз",
]) assert.ok(ruMain.includes(phrase), `RU Watch page: missing key explanation "${phrase}"`);

// EN: the same content in English, with the current UI labels.
for (const phrase of [
  "Capture a slowdown", "You start it yourself", "system tray",
  "Start Watch", "It’s slow now", "Start recording in advance", "Wait one more minute",
  "Check the computer", "Slow all the time?", "Example report", 'href="example/"',
  "local report", "stored locally", "does not send it to the network", "Data stays with you",
  "administrator rights", "−60…+60 s", "−60…−15", "−15…+15", "+15…+60",
  "Before the mark", "Around the mark", "After", "is not “during”",
  "Large numbers are the averages for the windows", "maximum around the mark is secondary text",
  "commit", "page file", "Disk latency", "Disk queue", "Page swapping",
  "Six sparklines", "vertical line is your mark", "gaps are shown as breaks", "is not smoothed", "Every chart's scale is labelled",
  "No notable changes found", "What was measured", "What was not measured", "What to check next",
  "GPU, FPS, temperature, network and per-process disk activity",
  "High load around the mark", "Not enough data to compare",
  "The measured values did not change substantially around your mark", "cause of the slowdown was not established",
  "What is visible", "What it may mean", "What to do", "How to check the result",
  "Mark", "Limitations", "Example · fictional data", "fictional",
  "Process names are fictional", "example-app.exe", "42.4%", "24%", "87%", "31%",
  "3 → 31 ms", "0.2 → 1.6",
  "In-app summary", "Open the detailed report", "Record another episode",
  "last 20 episodes", "50 MB", "does not speed up your PC", "Does not diagnose",
  "not a replacement for the one-off check", "This is a record of measurements, not a diagnosis",
]) assert.ok(enMain.includes(phrase), `EN Watch page: missing key explanation "${phrase}"`);

// P0: the retired "nothing to change" wording is gone from Watch pages.
for (const [rel, text] of [["watch/index.html", ru], ["en/watch/index.html", en]]) {
  assert.ok(!text.includes("Ничего менять не нужно"), `${rel}: retired "Ничего менять не нужно" wording is back`);
  assert.ok(!text.includes("No changes needed"), `${rel}: retired "No changes needed" wording is back`);
  assert.ok(!/Во время/.test(text), `${rel}: "Во время" is not allowed for the mark windows`);
  assert.ok(!/During the mark/.test(text), `${rel}: "During the mark" is not allowed for the mark windows`);
}
// The four outcomes must be distinguishable, not collapsed into "no changes".
assert.ok(ruMain.includes("четыре результата"), "RU: four report outcomes must be described");
assert.ok(enMain.includes("four outcomes"), "EN: four report outcomes must be described");

// Honest boundaries: no "cure"/"diagnose for you"/"guaranteed speed-up" promises.
assert.ok(ruMain.includes("Это меня ускорит?"), "RU FAQ: speed-up question is missing");
assert.ok(ruMain.includes("Нет. «Поймать торможение» только записывает измерения"), "RU FAQ: the speed-up answer must start with no");
assert.ok(enMain.includes("Will this speed up my PC?"), "EN FAQ: speed-up question is missing");
assert.ok(enMain.includes("No. Capture a slowdown only records measurements"), "EN FAQ: the speed-up answer must start with no");
assert.doesNotMatch(ruMain, /вылечит|излечит|исцелит/i, "RU Watch page: cure promises are not allowed");
assert.doesNotMatch(enMain, /\b(?:cure|heal|fix)\s+(?:your\s+)?(?:pc|computer)\b/i, "EN Watch page: cure promises are not allowed");
assert.doesNotMatch(ruMain, /(?:^|[^н]е\s+)ускорит\s+(?:компьютер|ПК|Windows|ваш\s+ПК)/i, "RU Watch page: speed-up promise");
assert.doesNotMatch(enMain, /will speed (?:up )?(?:your|the) (?:pc|computer)|guaranteed speed-?up/i, "EN Watch page: speed-up promise");
assert.doesNotMatch(ruMain, /поставит (?:точный )?диагноз|поставим диагноз|даст (?:точный )?диагноз/i, "RU Watch page: diagnosis promise");
assert.doesNotMatch(enMain, /will (?:give|provide|make) (?:you )?(?:a |the )?diagnosis|will diagnose/i, "EN Watch page: diagnosis promise");
assert.ok(ruMain.includes("Это запись измерений, а не диагноз"), "RU: report is not a diagnosis");
assert.ok(enMain.includes("This is a record of measurements, not a diagnosis"), "EN: report is not a diagnosis");

// The fictional example must be labelled as an example, not presented as real data.
assert.ok(ruMain.includes("Пример · вымышленные данные"), "RU: the fictional example label is missing");
assert.ok(ruMain.includes("Вымышленный пример, не данные с вашего компьютера"), "RU: hero demo must be labelled");
assert.ok(ruMain.includes("Имена процессов вымышленные"), "RU: process names must be labelled fictional");
assert.ok(enMain.includes("Example · fictional data"), "EN: the fictional example label is missing");
assert.ok(enMain.includes("A fictional example, not data from your PC"), "EN: hero demo must be labelled");
assert.ok(enMain.includes("Process names are fictional"), "EN: process names must be labelled fictional");

// Deterministic demo reports: standalone, explicitly demo, with fictional names
// and the same values as the app's "Example report" link.
const demoPages = [
  { rel: "watch/example/index.html", lang: "ru", asciiOnly: false },
  { rel: "en/watch/example/index.html", lang: "en", asciiOnly: true },
];
for (const d of demoPages) {
  assert.ok(fs.existsSync(path.join(site, d.rel)), `${d.rel}: demo report is missing`);
  const demo = read(d.rel);
  assert.match(demo, new RegExp(`<html lang="${d.lang}">`), `${d.rel}: html lang`);
  assert.ok(demo.includes("<!doctype html>"), `${d.rel}: doctype`);
  assert.ok(demo.includes("noindex"), `${d.rel}: demo report must not be indexed`);
  assert.ok(demo.includes('<link rel="stylesheet" href="/assets/watch-demo.css">'), `${d.rel}: external CSS fallback for CSP`);
  assert.ok(demo.includes("<style>"), `${d.rel}: standalone inline CSS for offline use`);
  assert.ok(demo.includes("spark-line"), `${d.rel}: sparklines are missing`);
  assert.ok(demo.includes("spark-mark"), `${d.rel}: user mark on the charts is missing`);
  assert.ok(demo.includes("table-wrap"), `${d.rel}: tables must scroll on mobile`);
  assert.ok(demo.includes("До отметки") || demo.includes("Before the mark"), `${d.rel}: first screen labels are missing`);
  assert.ok(demo.includes("Около отметки") || demo.includes("Around the mark"), `${d.rel}: around-window label is missing`);
  assert.ok(demo.includes("24%") && demo.includes("87%") && demo.includes("31%"), `${d.rel}: demo CPU values are missing`);
  assert.ok(demo.includes("3 → 31 мс") || demo.includes("3 → 31 ms"), `${d.rel}: demo disk latency is missing`);
  assert.ok(demo.includes("0,2 → 1,6") || demo.includes("0.2 → 1.6"), `${d.rel}: demo disk queue is missing`);
  assert.ok(demo.includes("example-app.exe"), `${d.rel}: fictional top process is missing`);
  assert.ok(demo.includes("Выросла нагрузка на процессор и диск") || demo.includes("Higher load around the mark: processor and disk"), `${d.rel}: demo conclusion is missing`);
  assert.ok(demo.includes("Что измерено") || demo.includes("What was measured"), `${d.rel}: measured block is missing`);
  assert.ok(demo.includes("Не измерялись") || demo.includes("What was not measured"), `${d.rel}: not-measured block is missing`);
  assert.ok(!demo.includes("Ничего менять не нужно") && !demo.includes("No changes needed"), `${d.rel}: retired wording is back`);
  if (d.lang === "ru") {
    assert.ok(demo.includes("ДЕМО-ДАННЫЕ"), `${d.rel}: demo banner is missing`);
    assert.ok(demo.includes("имена процессов вымышлены"), `${d.rel}: fictional process names note is missing`);
    assert.ok(demo.includes("не сохраняется в историю реальных записей"), `${d.rel}: history disclaimer is missing`);
  } else {
    assert.ok(demo.includes("DEMO DATA"), `${d.rel}: demo banner is missing`);
    assert.ok(demo.includes("process names are fictional"), `${d.rel}: fictional process names note is missing`);
    assert.ok(demo.includes("not saved to the real recording history"), `${d.rel}: history disclaimer is missing`);
    assert.doesNotMatch(demo, /[А-Яа-яЁё]/, `${d.rel}: Russian text left in the English demo report`);
  }
}
assert.ok(fs.existsSync(path.join(site, "assets/watch-demo.css")), "Watch demo CSS for the hosted report is missing");
assert.ok(read("assets/watch-demo.css").includes(".spark-line"), "Watch demo CSS has no sparkline styles");

// The homepage Watch cards must say what the user gets and link to this page.
for (const [rel, phrases] of [
  ["index.html", ["«До / Около / После»", "графики", "топ процессов", "«Заметных изменений не обнаружено»", "Как это работает", 'href="watch/"']],
  ["en/index.html", ["Before / Around / After", "charts", "top processes", "“No notable changes found”", "How it works", 'href="watch/"']],
]) {
  const home = read(rel);
  const card = (home.match(/<article class="cap cap-watch">[\s\S]*?<\/article>/) || [""])[0];
  assert.ok(card, `${rel}: Watch card is missing`);
  for (const phrase of phrases) assert.ok(card.includes(phrase), `${rel}: Watch card must include "${phrase}"`);
  assert.ok(card.includes('class="cap-more"'), `${rel}: Watch card needs a styled "how it works" link`);
  assert.ok(card.includes("Поймать торможение") || card.includes("Capture a slowdown"), `${rel}: Watch card must use the new name`);
  const footer = (home.match(/<footer class="footer">[\s\S]*?<\/footer>/) || [""])[0];
  assert.ok(footer.includes('href="watch/"'), `${rel}: footer must link to the Watch guide`);
  assert.ok(footer.includes("Поймать торможение") || footer.includes("Capture a slowdown"), `${rel}: footer must use the new name`);
}

// Homepage word budget is owned by test_hero_report.mjs. RU already has a known
// pre-existing overage (673 at 450–650), so this test only guards that the Watch
// card edit does not make the main page worse than that baseline.
const visibleWords = (html) => {
  const main = (html.match(/<main>[\s\S]*?<\/main>/) || [""])[0];
  const text = main
    .replace(/<script[\s\S]*?<\/script>/gi, " ")
    .replace(/<style[\s\S]*?<\/style>/gi, " ")
    .replace(/<noscript[\s\S]*?<\/noscript>/gi, " ")
    .replace(/<[^>]+>/g, " ")
    .replace(/&[a-z#0-9]+;/gi, " ");
  return (text.match(/\p{L}+(?:[-’']\p{L}+)*/gu) || []).length;
};
for (const rel of ["index.html", "en/index.html"]) {
  const words = visibleWords(read(rel));
  assert.ok(words >= 450, `${rel}: visible word count ${words} is below 450`);
  assert.ok(words <= 673, `${rel}: visible word count ${words} became worse than the known baseline 673`);
}

// New pages are linked from the sitemaps and llms.txt.
assert.ok(read("sitemap.xml").includes("<loc>https://diagnorium.ru/watch/</loc>"), "RU sitemap: watch page missing");
assert.ok(read("sitemap-en.xml").includes("<loc>https://diagnorium.com/en/watch/</loc>"), "EN sitemap: watch page missing");
assert.ok(read("llms.txt").includes("https://diagnorium.ru/watch/"), "llms.txt: RU watch page missing");
assert.ok(read("llms.txt").includes("https://diagnorium.com/en/watch/"), "llms.txt: EN watch page missing");
assert.match(read("style.css"), /\.watch-hero \{/, "style.css: Watch guide styles missing");
assert.match(read("style.css"), /\.watch-table \{/, "style.css: Watch table styles missing");
assert.match(read("style.css"), /\.watch-steps \{/, "style.css: Watch steps styles missing");
assert.match(read("style.css"), /\.cap-watch \.cap-more \{/, "style.css: Watch card link style missing");

console.log(`Watch guide regression: OK (RU/EN pages, demo reports, sparklines, four outcomes, thresholds, links; home words RU ${visibleWords(read("index.html"))} / EN ${visibleWords(read("en/index.html"))})`);
