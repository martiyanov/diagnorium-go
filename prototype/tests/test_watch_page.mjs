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
  assert.equal(app.softwareVersion, "1.5.4", `${p.rel}: app version`);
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

// RU: what it is, the three steps and what the user gets in the report.
for (const phrase of [
  "фоновый режим", "Включается вручную", "в системном трее", "Начать наблюдение", "Сейчас тормозит",
  "локальный отчёт", "лежит локально", "не отправляет его в сеть", "Права администратора",
  "−60…+60 с", "−60…−15", "−15…+15", "+15…+60",
  "commit", "файл подкачки", "Задержка диска", "Очередь диска", "Обмен страниц",
  "Графики CPU и памяти", "Топ процессов по средней загрузке CPU",
  "Что видно", "Что это может означать", "Что сделать", "Как проверить результат",
  "Отметка", "Ограничения", "Ничего менять не нужно", "Недостаточно данных",
  "Пример", "вымышленный", "20 эпизодов", "50 МБ",
  "не ускоряет компьютер", "не ставит диагноз", "не заменяет разовую проверку",
]) assert.ok(ruMain.includes(phrase), `RU Watch page: missing key explanation "${phrase}"`);

// EN: the same content in English, with the current UI labels.
for (const phrase of [
  "background mode", "You start it yourself", "system tray", "Start Watch", "It’s slow now",
  "local report", "stored locally", "does not send it to the network", "administrator rights",
  "−60…+60 s", "−60…−15", "−15…+15", "+15…+60",
  "commit", "page file", "Disk latency", "Disk queue", "Page swapping",
  "CPU and memory charts", "Top processes by average CPU load",
  "What is visible", "What it may mean", "What to do", "How to check the result",
  "Mark", "Limitations", "No changes needed", "Not enough data",
  "Example", "fictional", "last 20 episodes", "50 MB",
  "does not speed up your PC", "does not diagnose", "not a replacement for the one-off check",
]) assert.ok(enMain.includes(phrase), `EN Watch page: missing key explanation "${phrase}"`);

// Honest boundaries: no "cure"/"diagnose for you"/"guaranteed speed-up" promises.
assert.ok(ruMain.includes("Это меня ускорит?"), "RU FAQ: speed-up question is missing");
assert.ok(ruMain.includes("Нет. «Наблюдение» только записывает измерения"), "RU FAQ: the speed-up answer must start with no");
assert.ok(enMain.includes("Will this speed up my PC?"), "EN FAQ: speed-up question is missing");
assert.ok(enMain.includes("No. Watch only records measurements"), "EN FAQ: the speed-up answer must start with no");
assert.doesNotMatch(ruMain, /вылечит|излечит|исцелит/i, "RU Watch page: cure promises are not allowed");
assert.doesNotMatch(enMain, /\b(?:cure|heal|fix)\s+(?:your\s+)?(?:pc|computer)\b/i, "EN Watch page: cure promises are not allowed");
assert.doesNotMatch(ruMain, /(?:^|[^н]е\s+)ускорит\s+(?:компьютер|ПК|Windows|ваш\s+ПК)/i, "RU Watch page: speed-up promise");
assert.doesNotMatch(enMain, /will speed (?:up )?(?:your|the) (?:pc|computer)|guaranteed speed-?up/i, "EN Watch page: speed-up promise");
assert.doesNotMatch(ruMain, /поставит (?:точный )?диагноз|поставим диагноз|даст (?:точный )?диагноз/i, "RU Watch page: diagnosis promise");
assert.doesNotMatch(enMain, /will (?:give|provide|make) (?:you )?(?:a |the )?diagnosis|will diagnose/i, "EN Watch page: diagnosis promise");
assert.ok(ru.includes("Отчёт — описание измерений<br>") || ruMain.includes("запись измерений, а не диагноз"), "RU: report is not a diagnosis");
assert.ok(enMain.includes("record of measurements, not a diagnosis"), "EN: report is not a diagnosis");

// The fictional example must be labelled as an example, not presented as real data.
assert.ok(ruMain.includes("Пример · вымышленные данные"), "RU: the fictional example label is missing");
assert.ok(ruMain.includes("Вымышленный пример, не данные с вашего компьютера"), "RU: hero demo must be labelled");
assert.ok(ruMain.includes("Имена процессов вымышленные"), "RU: process names must be labelled fictional");
assert.ok(enMain.includes("Example · fictional data"), "EN: the fictional example label is missing");
assert.ok(enMain.includes("A fictional example, not data from your PC"), "EN: hero demo must be labelled");
assert.ok(enMain.includes("Process names are fictional"), "EN: process names must be labelled fictional");

// The homepage Watch card must say what the user gets and link to this page.
for (const [rel, phrases] of [
  ["index.html", ["графики процессора и памяти", "сравнение показателей за минуту до и после замедления", "самых ресурсоёмких программ", "Как это работает", 'href="watch/"']],
  ["en/index.html", ["CPU and memory charts", "“earlier / around / later” comparison", "top processes", "How Watch works", 'href="watch/"']],
]) {
  const home = read(rel);
  const card = (home.match(/<article class="cap cap-watch">[\s\S]*?<\/article>/) || [""])[0];
  assert.ok(card, `${rel}: Watch card is missing`);
  for (const phrase of phrases) assert.ok(card.includes(phrase), `${rel}: Watch card must include "${phrase}"`);
  assert.ok(card.includes('class="cap-more"'), `${rel}: Watch card needs a styled "how it works" link`);
  const footer = (home.match(/<footer class="footer">[\s\S]*?<\/footer>/) || [""])[0];
  assert.ok(footer.includes('href="watch/"'), `${rel}: footer must link to the Watch guide`);
}

// Homepage word budget (the same rule as test_hero_report.mjs) still holds.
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
  assert.ok(words >= 450 && words <= 650, `${rel}: visible word count ${words} is outside 450–650`);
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

console.log(`Watch guide regression: OK (RU/EN pages, example, thresholds, links; home words RU ${visibleWords(read("index.html"))} / EN ${visibleWords(read("en/index.html"))})`);
