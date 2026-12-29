import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

// Local file checks for the HWiNFO cooling guide. The pages are checked before
// deployment, so HTTP 200 for the live URLs cannot be verified here; live
// status is checked separately after the site is published.
const here = path.dirname(fileURLToPath(import.meta.url));
const repo = path.resolve(here, "..", "..");
const site = path.join(repo, "landing", "diagnorium");
const readSite = (rel) => fs.readFileSync(path.join(site, rel), "utf8");
const readRepo = (rel) => fs.readFileSync(path.join(repo, rel), "utf8");

const officialHwinfo = [
  "https://www.hwinfo.com/download/",
  "https://www.hwinfo.com/licenses/",
  "https://www.hwinfo.com/about-software/",
];

const pages = {
  ru: {
    rel: "guides/hwinfo-cooling/index.html",
    lang: "ru",
    inLanguage: "ru-RU",
    canonical: "https://diagnorium.ru/guides/hwinfo-cooling/",
    author: "Степан Мартьянов",
    index: "notes/index.html",
    download: 'href="/download/"',
    report: 'href="/report/?demo=1"',
    watch: 'href="/watch/"',
    notes: 'href="/notes/"',
    related: ['href="/guides/disk-100/"', 'href="/guides/startup/"'],
    microsoft: "https://support.microsoft.com/ru-ru/windows/security/user-account-control-settings",
  },
  en: {
    rel: "en/guides/hwinfo-cooling/index.html",
    lang: "en",
    inLanguage: "en-US",
    canonical: "https://diagnorium.com/en/guides/hwinfo-cooling/",
    author: "Stepan Martyanov",
    index: "en/notes/index.html",
    download: 'href="/en/download/"',
    report: 'href="/en/report/?demo=1"',
    watch: 'href="/en/watch/"',
    notes: 'href="/en/notes/"',
    related: ['href="/en/guides/disk-100/"', 'href="/en/guides/startup/"'],
    microsoft: "https://support.microsoft.com/en-us/windows/security/user-account-control-settings",
  },
};

// The same facts must be present in both languages: how to get the CSV, how to
// pick it in Diagnorium, and what the report honestly is and is not.
const keyPoints = [
  { name: "HWiNFO is a separate program and is not installed by Diagnorium", ru: [/не устанавливает, не скачивает и не запускает HWiNFO/], en: [/does not install, download or run HWiNFO/] },
  { name: "official hwinfo.com site", ru: [/hwinfo\.com/, /официальн[а-яё]* сайт/i], en: [/hwinfo\.com/, /official (?:HWiNFO )?website/i] },
  { name: "Sensors-only mode", ru: [/Sensors-only/], en: [/Sensors-only/] },
  { name: "Logging to CSV, log all values, ~1000 ms", ru: [/Logging/, /«Log all values»/, /CSV/, /1000 мс/], en: [/Logging/, /“Log all values”/, /CSV/, /1000 ms/] },
  { name: "idle, load and cooldown phases", ru: [/20–60 секунд покоя/, /1–2 минуты/, /30–60 секунд остывания/], en: [/20–60 seconds at idle/, /1–2 minutes/, /30–60 seconds of cooldown/] },
  { name: "Diagnorium path: Computer → check cooling → choose CSV", ru: [/«Проверить охлаждение по логу HWiNFO…»/, /«Как получить CSV»/, /«Выбрать CSV…»/, /Выберите CSV-лог датчиков HWiNFO/], en: [/“Check cooling from an HWiNFO log…”/, /“How to get a CSV”/, /“Choose CSV…”/, /Choose an HWiNFO sensor CSV log/] },
  { name: "only HWiNFO sensor CSV logs are accepted", ru: [/только CSV-лог датчиков HWiNFO/, /AIDA64/, /HTML\/JSON/, /произвольный CSV/], en: [/Only an HWiNFO sensor CSV log is supported/, /AIDA64/, /HTML\/JSON/, /arbitrary CSV/] },
  { name: "passive analysis, no load test from the GUI", ru: [/пассивный анализ/, /не запускает нагрузочный тест/], en: [/passive analysis/, /does not run a load test/] },
  { name: "do not overheat on purpose", ru: [/Не нужно специально доводить компьютер до перегрева/], en: [/You do not need to push the computer to overheating on purpose/] },
  { name: "not a thermal paste diagnosis", ru: [/не диагноз «термопаста»/], en: [/not a diagnosis of thermal paste/] },
  { name: "no load phases is a limitation, not an import error", ru: [/ограничение, а не ошибка импорта/], en: [/limitation, not an import error/] },
  { name: "VM may have no temperature sensors", ru: [/В виртуальной машине/], en: [/In a virtual machine/] },
  { name: "local import, the CSV is not sent anywhere", ru: [/локальный импорт/, /не отправляет CSV в сеть/], en: [/local import/, /does not send the CSV anywhere/] },
  { name: "Diagnorium works without administrator rights", ru: [/Diagnorium работает без прав администратора/], en: [/Diagnorium works without administrator rights/] },
  { name: "do not disable UAC, Defender or SmartScreen", ru: [/Не отключайте UAC, Defender и SmartScreen/], en: [/Do not turn off UAC, Defender or SmartScreen/] },
  { name: "licence: free for personal use, Pro for commercial use", ru: [/бесплатн[а-яё]* для личного/, /Pro/, /14-дневный пробный период/], en: [/free for personal/, /Pro licence/, /14-day evaluation period/] },
];

// Positive instructions to overheat or overpromise results must never appear.
const forbidden = [
  /нагрейте[^<.]{0,40}до предела/i,
  /доведите[^<.]{0,40}до (?:предела|перегрева)/i,
  /(?:^|[.!?]\s+)(?:Heat|Warm|Push|Bring|Run)\b[^<.]{0,40}to (?:the )?(?:limit|overheating)/i,
  /(?:вылечит|ускорит в два раза|точно определит причину|заменит AIDA64|полностью восстановит данные|всё покажет)/i,
  /(?:will cure|twice as fast|will identify the exact cause|replaces AIDA64|fully recover your data|everything will be shown)/i,
];

function jsonLd(s, rel) {
  const m = s.match(/<script type="application\/ld\+json">\s*([\s\S]*?)\s*<\/script>/);
  assert.ok(m, `${rel}: JSON-LD is missing`);
  return JSON.parse(m[1])["@graph"];
}

const tocByLang = {};
for (const [lang, p] of Object.entries(pages)) {
  assert.ok(fs.existsSync(path.join(site, p.rel)), `${lang}: HWiNFO guide page is missing`);
  const s = readSite(p.rel);
  assert.match(s, new RegExp(`<html lang="${p.lang}">`), `${lang}: html lang`);
  assert.ok(s.includes(`<link rel="canonical" href="${p.canonical}">`), `${lang}: canonical`);
  assert.ok(s.includes(`href="${p.canonical}" hreflang="${lang}"`), `${lang}: language switcher`);
  assert.ok(s.includes('hreflang="ru"') && s.includes('hreflang="en"') && s.includes('hreflang="x-default"'), `${lang}: hreflang set`);
  assert.equal((s.match(/<h1[\s>]/g) || []).length, 1, `${lang}: expected one H1`);

  // Metadata and author/date must match between the two versions.
  const title = s.match(/<title>(.*?)<\/title>/)[1];
  const desc = s.match(/<meta name="description" content="([^"]+)">/)[1];
  assert.ok(title.length <= 72, `${lang}: title is longer than 72 characters`);
  assert.ok(desc.length >= 90 && desc.length <= 170, `${lang}: description length ${desc.length}`);
  assert.ok(s.includes(p.author), `${lang}: author is missing`);
  assert.ok(s.includes('<time datetime="2026-12-28">'), `${lang}: publication date is missing`);

  const graph = jsonLd(s, p.rel);
  const article = graph.find((x) => x["@type"] === "Article");
  const faq = graph.find((x) => x["@type"] === "FAQPage");
  const crumbs = graph.find((x) => x["@type"] === "BreadcrumbList");
  assert.ok(article && faq && crumbs, `${lang}: Article/FAQPage/BreadcrumbList is missing`);
  assert.equal(article.inLanguage, p.inLanguage, `${lang}: inLanguage`);
  assert.equal(article.author?.name, p.author, `${lang}: author`);
  assert.equal(article.datePublished, "2026-12-28", `${lang}: datePublished`);
  assert.equal(article.dateModified, "2026-12-28", `${lang}: dateModified`);
  assert.equal(crumbs.itemListElement.length, 3, `${lang}: breadcrumb length`);
  assert.equal(crumbs.itemListElement.at(-1).item, p.canonical, `${lang}: last breadcrumb item`);
  assert.equal(faq.mainEntity.length, 6, `${lang}: expected six FAQ entries`);
  assert.equal((s.match(/<details>/g) || []).length, 6, `${lang}: expected six visible FAQ entries`);

  // Sources: three official HWiNFO pages and the official Microsoft UAC page.
  for (const url of [...officialHwinfo, p.microsoft]) {
    assert.ok(article.citation?.includes(url), `${lang}: citation ${url} is missing`);
    assert.ok(s.includes(`href="${url}" target="_blank" rel="noopener"`), `${lang}: source link ${url} must open safely`);
  }
  assert.equal(article.citation.length, 4, `${lang}: expected four official sources`);
  // Only the official hwinfo.com domain may be linked; no mirrors/resellers.
  assert.doesNotMatch(s, /hwinfo\.(?:dev|cc|net|ru|org|info|biz|site|shop|store)\b/i, `${lang}: a mirror instead of hwinfo.com`);
  for (const m of s.matchAll(/https?:\/\/(?:www\.)?hwinfo[^"'\s<)]*/g)) {
    assert.ok(m[0].startsWith("https://"), `${lang}: HWiNFO link must be HTTPS: ${m[0]}`);
    assert.match(m[0], /^https:\/\/(?:www\.)?hwinfo\.com(?:\/|$)/, `${lang}: HWiNFO link must use hwinfo.com: ${m[0]}`);
  }

  // Links to product pages, the example report, Watch, Notes and the related articles.
  for (const href of [p.download, p.report, p.watch, p.notes, ...p.related]) {
    assert.ok(s.includes(href), `${lang}: link ${href} is missing`);
  }
  // B121: the guide belongs to the single Notes section; the old Guides index is gone.
  assert.ok(!s.includes('href="/guides/"'), `${lang}: old Guides index link is back`);
  assert.ok(!s.includes('href="/en/guides/"'), `${lang}: old Guides index link is back`);
  const toc = (s.match(/<nav class="guide-toc"[\s\S]*?<\/nav>/) || [""])[0];
  tocByLang[lang] = [...toc.matchAll(/href="#([^"]+)"/g)].map((m) => m[1]);
  const ids = new Set([...s.matchAll(/\bid="([^"]+)"/g)].map((m) => m[1]));
  for (const anchor of tocByLang[lang]) assert.ok(ids.has(anchor), `${lang}: TOC anchor #${anchor} is missing`);

  for (const point of keyPoints) {
    for (const re of point[lang]) assert.match(s, re, `${lang}: ${point.name} is missing (${re})`);
  }
  for (const re of forbidden) {
    assert.doesNotMatch(s, re, `${lang}: forbidden overheat/overpromise wording (${re})`);
  }
}

// RU/EN parity: same structure (TOC anchors), same number of FAQ and sources,
// same key facts and links; every table still exposes mobile labels.
assert.deepEqual(tocByLang.ru, tocByLang.en, "RU and EN table of contents must match");
for (const [lang, p] of Object.entries(pages)) {
  const s = readSite(p.rel);
  for (const body of s.matchAll(/<tbody>[\s\S]*?<\/tbody>/g)) {
    assert.equal((body[0].match(/<td\b[^>]*data-label="/g) || []).length, (body[0].match(/<td\b/g) || []).length, `${lang}: every table cell needs a data-label`);
  }
  assert.ok(s.includes("https://www.hwinfo.com/"), `${lang}: link to the official HWiNFO home page is missing`);
}

// B121: the guide is a card in the RU/EN Notes index (the old Guides indexes are gone).
for (const p of Object.values(pages)) {
  const cardHref = new URL(p.canonical).pathname;
  assert.ok(readSite(p.index).includes(`href="${cardHref}"`), `${p.index}: HWiNFO guide card is missing`);
}

// The app's HWiNFO step links to both guide versions (WebView2 bridge allowlist
// and the shared button labels). This file is owned by the GUI part, so the
// test reads it but does not edit it.
const links = readRepo("go/cmd/diagnorium-gui/links_windows.go");
for (const url of [pages.ru.canonical, pages.en.canonical]) {
  assert.ok(links.includes(`"${url}"`), `links_windows.go: cooling guide URL ${url} is missing`);
}
const ui = readRepo("go/cmd/diagnorium-gui/ui.html");
assert.ok(ui.includes('win.openExternal("coolingGuide")'), "ui.html: the HWiNFO step does not open the guide");
for (const label of ["Проверить охлаждение по логу HWiNFO…", "Check cooling from an HWiNFO log…", "Как получить CSV", "How to get a CSV", "Выбрать CSV…", "Choose CSV…"]) {
  assert.ok(ui.includes(label), `ui.html: HWiNFO step label is missing: ${label}`);
}

console.log("HWiNFO cooling guide: OK (RU/EN pages, official sources, steps, limits, app and index links)");
