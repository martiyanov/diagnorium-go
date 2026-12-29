import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const here = path.dirname(fileURLToPath(import.meta.url));
const site = path.resolve(here, "..", "..", "landing", "diagnorium");
const read = (rel) => fs.readFileSync(path.join(site, rel), "utf8");

const pages = [
  {
    rel: "guides/disk-100/index.html",
    lang: "ru",
    inLanguage: "ru-RU",
    canonical: "https://diagnorium.ru/guides/disk-100/",
    ru: "https://diagnorium.ru/guides/disk-100/",
    en: "https://diagnorium.com/en/guides/disk-100/",
    type: "Article",
    title: "Диск загружен на 100%: что это значит и что проверить — Diagnorium",
  },
  {
    rel: "en/guides/disk-100/index.html",
    lang: "en",
    inLanguage: "en-US",
    canonical: "https://diagnorium.com/en/guides/disk-100/",
    ru: "https://diagnorium.ru/guides/disk-100/",
    en: "https://diagnorium.com/en/guides/disk-100/",
    type: "Article",
    title: "Disk at 100%: what it means and what to check — Diagnorium",
  },
  {
    rel: "guides/startup/index.html",
    lang: "ru",
    inLanguage: "ru-RU",
    canonical: "https://diagnorium.ru/guides/startup/",
    ru: "https://diagnorium.ru/guides/startup/",
    en: "https://diagnorium.com/en/guides/startup/",
    type: "Article",
    title: "Windows долго запускается: как отключить автозагрузку — Diagnorium",
  },
  {
    rel: "en/guides/startup/index.html",
    lang: "en",
    inLanguage: "en-US",
    canonical: "https://diagnorium.com/en/guides/startup/",
    ru: "https://diagnorium.ru/guides/startup/",
    en: "https://diagnorium.com/en/guides/startup/",
    type: "Article",
    title: "Windows takes long to start: how to disable startup apps — Diagnorium",
  },
  {
    rel: "guides/hwinfo-cooling/index.html",
    lang: "ru",
    inLanguage: "ru-RU",
    canonical: "https://diagnorium.ru/guides/hwinfo-cooling/",
    ru: "https://diagnorium.ru/guides/hwinfo-cooling/",
    en: "https://diagnorium.com/en/guides/hwinfo-cooling/",
    type: "Article",
    title: "Как записать CSV-лог датчиков HWiNFO: пошаговая инструкция — Diagnorium",
  },
  {
    rel: "en/guides/hwinfo-cooling/index.html",
    lang: "en",
    inLanguage: "en-US",
    canonical: "https://diagnorium.com/en/guides/hwinfo-cooling/",
    ru: "https://diagnorium.ru/guides/hwinfo-cooling/",
    en: "https://diagnorium.com/en/guides/hwinfo-cooling/",
    type: "Article",
    title: "HWiNFO CSV log: how to record sensors and check cooling — Diagnorium",
  },
];

const decode = (s) =>
  s
    .replace(/<[^>]+>/g, " ")
    .replace(/&amp;/g, "&")
    .replace(/&lt;/g, "<")
    .replace(/&gt;/g, ">")
    .replace(/&quot;/g, '"')
    .replace(/&#39;|&apos;/g, "'")
    .replace(/&nbsp;/g, " ")
    .replace(/&laquo;/g, "«")
    .replace(/&raquo;/g, "»")
    .replace(/&mdash;/g, "—")
    .replace(/&ndash;/g, "–");
const norm = (s) => decode(s).replace(/\s+/g, " ").trim();

function jsonLd(s, rel) {
  const m = s.match(/<script type="application\/ld\+json">\s*([\s\S]*?)\s*<\/script>/);
  assert.ok(m, `${rel}: JSON-LD is missing`);
  const data = JSON.parse(m[1]);
  assert.ok(Array.isArray(data["@graph"]), `${rel}: JSON-LD @graph is missing`);
  return data["@graph"];
}

for (const p of pages) {
  const s = read(p.rel);
  const rel = p.rel;

  assert.match(s, new RegExp(`<html lang="${p.lang}">`), `${rel}: html lang`);
  assert.match(s, /<meta name="robots" content="index, follow, max-image-preview:large/);
  assert.match(s, /<meta name="theme-color" content="#f2f5ef">/);
  assert.match(s, /<meta name="application-name" content="Diagnorium">/);
  assert.match(s, /<link rel="manifest" href="\/site\.webmanifest">/);
  assert.match(s, /<link rel="icon"[^>]*favicon\.ico/);

  const titles = [...s.matchAll(/<title>(.*?)<\/title>/g)];
  assert.equal(titles.length, 1, `${rel}: expected one title`);
  assert.equal(titles[0][1], p.title, `${rel}: title`);
  assert.ok(titles[0][1].length <= 72, `${rel}: title is longer than 72 characters`);

  const descMatch = s.match(/<meta name="description" content="([^"]+)">/);
  assert.ok(descMatch, `${rel}: meta description is missing`);
  assert.ok(descMatch[1].length >= 90 && descMatch[1].length <= 170, `${rel}: description length ${descMatch[1].length}`);

  assert.match(s, new RegExp(`<link rel="canonical" href="${p.canonical.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")}">`), `${rel}: canonical`);
  assert.match(s, new RegExp(`hreflang="ru" href="${p.ru.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")}"`), `${rel}: hreflang ru`);
  assert.match(s, new RegExp(`hreflang="en" href="${p.en.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")}"`), `${rel}: hreflang en`);
  assert.match(s, new RegExp(`hreflang="x-default" href="${p.en.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")}"`), `${rel}: hreflang x-default`);

  const expectedLocale = p.lang === "ru" ? "ru_RU" : "en_US";
  const alternateLocale = p.lang === "ru" ? "en_US" : "ru_RU";
  assert.match(s, new RegExp(`<meta property="og:locale" content="${expectedLocale}">`), `${rel}: og:locale`);
  assert.match(s, new RegExp(`<meta property="og:locale:alternate" content="${alternateLocale}">`), `${rel}: og:locale:alternate`);
  assert.match(s, new RegExp(`<meta property="og:url" content="${p.canonical.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")}">`), `${rel}: og:url`);
  assert.match(s, /<meta property="og:type" content="(?:article|website)">/);
  assert.match(s, /<meta name="twitter:card" content="summary_large_image">/);
  assert.match(s, /<meta name="twitter:title"/);
  assert.match(s, /<meta name="twitter:description"/);
  assert.match(s, /<link rel="alternate" hreflang="ru"/);
  assert.match(s, /<link rel="alternate" hreflang="en"/);
  assert.match(s, /<link rel="alternate" hreflang="x-default"/);

  assert.match(s, /href="\/style\.css\?v=[0-9a-f]{12}"/, `${rel}: style.css must be versioned`);
  assert.doesNotMatch(s, /<style[\s>]/, `${rel}: inline <style> is not expected; shared CSS lives in style.css`);
  assert.doesNotMatch(s, /\sstyle="/, `${rel}: inline style attributes are blocked by CSP`);

  // Header and footer carry the section links and the public channels.
  const nav = (s.match(/<nav class="top-nav"[\s\S]*?<\/nav>/) || [""])[0];
  assert.ok(nav, `${rel}: top nav is missing`);
  assert.ok(nav.includes('aria-current="page"'), `${rel}: current section is not marked`);
  assert.match(nav, /rel="noopener"/);
  assert.ok(s.includes('class="footer-links"'), `${rel}: footer links are missing`);
  assert.match(s, /<a[^>]+href="https:\/\/t\.me\/diagnorium"[^>]*>/);
  assert.match(s, /href="https:\/\/martiyanov\.com\/"/);
  assert.ok(s.includes("assets/logo.svg"), `${rel}: brand logo is missing`);
  assert.ok(s.includes("/assets/metrica.js"), `${rel}: Metrica loader is missing`);

  // One H1, breadcrumbs, and a working language switcher.
  assert.equal((s.match(/<h1[\s>]/g) || []).length, 1, `${rel}: expected one H1`);
  assert.ok(s.includes('class="watch-crumbs guide-crumbs"'), `${rel}: breadcrumbs are missing`);
  assert.ok(s.includes('class="lang-switch"'), `${rel}: language switcher is missing`);
  assert.ok(s.includes(`href="${p.ru}" hreflang="ru"`), `${rel}: RU language link`);
  assert.ok(s.includes(`href="${p.en}" hreflang="en"`), `${rel}: EN language link`);

  const graph = jsonLd(s, rel);
  const expectedTypes = p.type === "Article"
    ? ["Article", "BreadcrumbList", "FAQPage", "WebPage", "WebSite", "Organization"]
    : ["CollectionPage", "ItemList", "BreadcrumbList", "WebSite", "Organization"];
  for (const type of expectedTypes) {
    assert.ok(graph.some((x) => x["@type"] === type), `${rel}: ${type} JSON-LD is missing`);
  }
  const page = graph.find((x) => x["@type"] === p.type);
  assert.ok(page, `${rel}: ${p.type} JSON-LD is missing`);
  assert.equal(page.url, p.canonical, `${rel}: JSON-LD page URL`);
  assert.equal(page.inLanguage, p.inLanguage, `${rel}: JSON-LD inLanguage`);
  if (p.type === "Article") {
    const h1 = (s.match(/<h1[^>]*>([\s\S]*?)<\/h1>/) || [])[1];
    assert.ok(h1, `${rel}: H1 is missing`);
    assert.equal(page.headline, norm(h1), `${rel}: Article headline must match the H1`);
  } else {
    assert.equal(page.name, p.title, `${rel}: CollectionPage name`);
  }
  assert.equal(page.description, descMatch[1], `${rel}: JSON-LD description`);
  assert.ok(page.publisher?.["@id"], `${rel}: JSON-LD publisher`);
  const org = graph.find((x) => x["@type"] === "Organization");
  assert.ok(org, `${rel}: Organization JSON-LD is missing`);
  assert.equal(org["@id"], "https://diagnorium.ru/#organization");
  assert.equal(org.logo?.contentUrl, "https://diagnorium.ru/assets/logo-512.png");
  assert.equal(org.logo?.width, 512);
  assert.equal(org.logo?.height, 512);
  assert.ok(org.sameAs?.includes("https://t.me/diagnorium"));
  assert.ok(org.sameAs?.includes("https://github.com/martiyanov/diagnorium-go"));
  const crumb = graph.find((x) => x["@type"] === "BreadcrumbList");
  assert.ok(crumb, `${rel}: BreadcrumbList is missing`);
  assert.ok(crumb.itemListElement.length === (p.type === "Article" ? 3 : 2), `${rel}: breadcrumb length`);
  assert.equal(crumb.itemListElement.at(-1).item, p.canonical, `${rel}: last breadcrumb item`);

  if (p.type === "Article") {
    const sectionName = p.lang === "ru" ? "Заметки" : "Notes";
    const sectionPath = p.lang === "ru" ? "/notes/" : "/en/notes/";
    const sectionUrl = p.lang === "ru" ? "https://diagnorium.ru/notes/" : "https://diagnorium.com/en/notes/";
    // B121: guides live inside the single Notes section.
    assert.equal(page.articleSection, sectionName, `${rel}: JSON-LD articleSection must be ${sectionName}`);
    assert.ok(s.includes(`<meta property="article:section" content="${sectionName}">`), `${rel}: article:section must be ${sectionName}`);
    assert.ok(crumb.itemListElement[1], `${rel}: breadcrumb section entry is missing`);
    assert.equal(crumb.itemListElement[1].name, sectionName, `${rel}: breadcrumb section name`);
    assert.equal(crumb.itemListElement[1].item, sectionUrl, `${rel}: breadcrumb section URL`);
    assert.ok(nav.includes(`<a href="${sectionPath}" aria-current="page">${sectionName}</a>`), `${rel}: top nav must mark ${sectionName} as current`);
    assert.ok(!nav.includes(`href="${sectionPath.replace("notes/", "news/")}"`) && !nav.includes(`href="${sectionPath.replace("notes/", "guides/")}"`), `${rel}: old News/Guides nav links are back`);
    assert.doesNotMatch(nav, />\s*(?:Новости|Статьи|News|Guides)\s*</, `${rel}: old section labels are back in the nav`);
    assert.ok(s.includes(`<a href="${sectionPath}">${sectionName}</a>`), `${rel}: visible breadcrumb Notes link is missing`);
    const foot = (s.match(/<footer class="footer">[\s\S]*?<\/footer>/) || [""])[0];
    assert.ok(foot.includes(`<a href="${sectionPath}">${sectionName}</a>`), `${rel}: footer Notes link is missing`);
    assert.doesNotMatch(foot, />\s*(?:Новости|Статьи|News|Guides)\s*</, `${rel}: old section labels are back in the footer`);
  }
}

// B121: every home navigation has one Notes link; the old News/Guides items are gone.
const notesNav = [
  ["index.html", "notes/", "Заметки"],
  ["en/index.html", "notes/", "Notes"],
  ["es/index.html", "/en/notes/", "Notas"],
  ["zh-cn/index.html", "/en/notes/", "笔记"],
  ["hi/index.html", "/en/notes/", "नोट्स"],
  ["ar/index.html", "/en/notes/", "ملاحظات"],
  ["pt-br/index.html", "/en/notes/", "Notas"],
  ["de/index.html", "/en/notes/", "Notizen"],
  ["ja/index.html", "/en/notes/", "ノート"],
];
for (const [rel, href, label] of notesNav) {
  const nav = (read(rel).match(/<nav class="top-nav"[\s\S]*?<\/nav>/) || [""])[0];
  assert.ok(nav.includes(`<a href="${href}">${label}</a>`), `${rel}: top nav Notes link is missing`);
  assert.ok(!nav.includes('href="/en/news/"') && !nav.includes('href="/en/guides/"') && !nav.includes('href="news/"') && !nav.includes('href="guides/"'), `${rel}: old News/Guides nav links are back`);
  if (rel === "index.html" || rel === "en/index.html") {
    assert.doesNotMatch(nav, />\s*(?:Новости|Статьи|News|Guides)\s*</, `${rel}: old section labels are back in the nav`);
  }
}
for (const [rel, href] of [["watch/index.html", "/notes/"], ["en/watch/index.html", "/en/notes/"]]) {
  const nav = (read(rel).match(/<nav class="top-nav"[\s\S]*?<\/nav>/) || [""])[0];
  assert.ok(nav.includes(`href="${href}"`), `${rel}: top nav Notes link is missing`);
}

// B121: one Notes index lists every guide, archived story and authored note.
const notesData = JSON.parse(read("notes/notes.json"));
const newsData = JSON.parse(read("news/posts.json"));
function notePagesFor(lang) {
  const out = [];
  for (const note of notesData.notes || []) {
    const body = lang === "en" ? note.body_en : note.body_ru;
    const dir = lang === "en" ? path.join("en", "notes") : "notes";
    if (body && fs.existsSync(path.join(site, "notes", body)) && fs.existsSync(path.join(site, dir, note.slug, "index.html"))) out.push(note);
  }
  return out;
}
function cardTitle(s, href, rel) {
  const at = s.indexOf(`<h2><a href="${href}">`);
  assert.ok(at >= 0, `${rel}: card link ${href} is missing`);
  const m = s.slice(at).match(/^<h2><a href="[^"]+">([\s\S]*?)<\/a><\/h2>/);
  assert.ok(m, `${rel}: card title for ${href} is malformed`);
  return decode(m[1]).replace(/\s+/g, " ").trim();
}
for (const [rel, lang, title, canonical, allLabel, rss] of [
  ["notes/index.html", "ru", "Заметки — Diagnorium", "https://diagnorium.ru/notes/", "Все заметки", "/news/rss.xml"],
  ["en/notes/index.html", "en", "Notes — Diagnorium", "https://diagnorium.com/en/notes/", "All notes", "/en/news/rss.xml"],
]) {
  const s = read(rel);
  const en = lang === "en";
  assert.ok(s.includes(`<title>${title}</title>`), `${rel}: title`);
  assert.ok(s.includes(`<link rel="canonical" href="${canonical}">`), `${rel}: canonical`);
  assert.ok(s.includes(`<h1>${en ? "Notes" : "Заметки"}</h1>`), `${rel}: H1`);
  assert.ok(s.includes(allLabel), `${rel}: section heading`);
  assert.ok(s.includes(`<a href="${rss}">RSS</a>`), `${rel}: RSS anchor`);
  assert.ok(s.includes('class="notes-grid"'), `${rel}: cards grid missing`);
  assert.ok(s.includes('class="notes-archive"'), `${rel}: issue archive details missing`);
  assert.ok(s.includes(`<summary>${en ? "News archive — old daily issues" : "Архив новостей — старые выпуски"} · ${newsData.issues.length}</summary>`), `${rel}: archive summary`);
  for (const g of notesData.guides) {
    const url = en ? g.url_en : g.url_ru;
    assert.ok(s.includes(`<h2><a href="${url}">`), `${rel}: guide card ${g.slug} is missing`);
    assert.equal(cardTitle(s, url, rel), decode(en ? g.title_en : g.title_ru).replace(/\s+/g, " ").trim(), `${rel}: guide card title ${g.slug}`);
    assert.ok(s.includes(`<p class="note-card-tag">${en ? "Guide" : "Инструкция"} · `), `${rel}: guide tag is missing`);
  }
  for (const post of newsData.posts) {
    const url = `${en ? "/en" : ""}/news/${post.slug}/`;
    assert.equal(cardTitle(s, url, rel), decode(post[lang].title).replace(/\s+/g, " ").trim(), `${rel}: news card title ${post.slug}`);
  }
  const notePages = notePagesFor(lang);
  for (const note of notePages) {
    const url = `${en ? "/en" : ""}/notes/${note.slug}/`;
    assert.equal(cardTitle(s, url, rel), decode(en ? note.title_en : note.title_ru).replace(/\s+/g, " ").trim(), `${rel}: note card title ${note.slug}`);
  }
  for (const issue of newsData.issues) {
    const url = `${en ? "/en" : ""}/news/${issue.slug}/`;
    assert.ok(s.includes(`<li><a href="${url}">`), `${rel}: archive issue ${issue.slug} is missing`);
    assert.ok(s.includes(`datetime="${issue.date}"`), `${rel}: archive issue date ${issue.date} is missing`);
  }
  const expectedCount = notesData.guides.length + newsData.posts.length + notePages.length;
  assert.equal((s.match(/<article class="note-card note-card--/g) || []).length, expectedCount, `${rel}: card count`);
  assert.equal((s.match(/<article class="note-card note-card--news">/g) || []).length, newsData.posts.length, `${rel}: news card count`);
  assert.equal((s.match(/<article class="note-card note-card--guide">/g) || []).length, notesData.guides.length, `${rel}: guide card count`);
  assert.equal((s.match(/<article class="note-card note-card--note">/g) || []).length, notePages.length, `${rel}: authored note card count`);
  // ItemList exposes the same set, positions are sequential.
  const graph = jsonLd(s, rel);
  const list = graph.find((x) => x["@type"] === "ItemList");
  assert.ok(list, `${rel}: ItemList missing`);
  assert.equal(list.itemListElement.length, expectedCount, `${rel}: ItemList count`);
  assert.deepEqual(list.itemListElement.map((x) => x.position), list.itemListElement.map((_, i) => i + 1), `${rel}: ItemList positions`);
  const urls = list.itemListElement.map((x) => x.url);
  const origin = en ? "https://diagnorium.com" : "https://diagnorium.ru";
  for (const g of notesData.guides) assert.ok(urls.includes(`${origin}${en ? g.url_en : g.url_ru}`), `${rel}: ItemList misses guide ${g.slug}`);
  for (const post of newsData.posts) assert.ok(urls.includes(`${origin}${en ? "/en" : ""}/news/${post.slug}/`), `${rel}: ItemList misses story ${post.slug}`);
  for (const note of notePages) assert.ok(urls.includes(`${origin}${en ? "/en" : ""}/notes/${note.slug}/`), `${rel}: ItemList misses note ${note.slug}`);
  // Old section indexes are gone and are not linked from the Notes index.
  for (const old of ["news/index.html", "en/news/index.html", "guides/index.html", "en/guides/index.html"]) {
    assert.equal(fs.existsSync(path.join(site, old)), false, `${old}: legacy section index must be removed`);
  }
  assert.ok(!s.includes('href="/news/"') && !s.includes('href="/guides/"') && !s.includes('href="/en/news/"') && !s.includes('href="/en/guides/"'), `${rel}: link to a retired section index is back`);
}

// B121: sitewide navigation/footer audit: no old section labels or links, and
// every main page that carried News + Guides now carries the single Notes link.
const noOldSectionLabel = />\s*(?:Новости|Статьи|News|Guides)\s*</;
const mainNavPages = [
  ...notesNav.map(([rel]) => rel),
  "watch/index.html", "en/watch/index.html",
  ...["disk-100", "startup", "hwinfo-cooling"].flatMap((slug) => [`guides/${slug}/index.html`, `en/guides/${slug}/index.html`]),
  ...fs.readdirSync(path.join(site, "news"), { withFileTypes: true }).filter((e) => e.isDirectory()).flatMap((e) => [`news/${e.name}/index.html`, `en/news/${e.name}/index.html`]),
  ...fs.readdirSync(path.join(site, "notes"), { withFileTypes: true }).filter((e) => e.isDirectory()).flatMap((e) => [`notes/${e.name}/index.html`, `en/notes/${e.name}/index.html`]),
  "notes/index.html", "en/notes/index.html",
];
for (const rel of mainNavPages) {
  if (!fs.existsSync(path.join(site, rel))) continue;
  const s = read(rel);
  const nav = (s.match(/<nav class="top-nav"[\s\S]*?<\/nav>/) || [""])[0];
  assert.ok(nav, `${rel}: top nav is missing`);
  assert.ok(!/href="(?:\.\.\/)?(?:news|guides)\/"/.test(nav), `${rel}: old News/Guides nav links are back`);
  assert.ok(!/href="\/(?:en\/)?(?:news|guides)\/"/.test(nav), `${rel}: old News/Guides nav links are back`);
  assert.doesNotMatch(nav, noOldSectionLabel, `${rel}: old section labels are back in the nav`);
  // Non-RU locales keep the single /en/notes/ link with a localized label
  // (Notas, Notizen, ノート, ملاحظات, नोट्स, Notas, 笔记).
  assert.ok(/(?:Заметки|Notes|Notas|Notizen|ノート|ملاحظات|नोट्स|笔记)/.test(nav), `${rel}: Notes nav link is missing`);
  assert.ok(!/links\.martiyanov\.com/.test(nav), `${rel}: all-projects link is back in the nav`);
}
const footerAuditPages = [
  "index.html", "en/index.html", "beyond-windows/index.html", "en/beyond-windows/index.html",
  "watch/index.html", "en/watch/index.html",
  ...["disk-100", "startup", "hwinfo-cooling"].flatMap((slug) => [`guides/${slug}/index.html`, `en/guides/${slug}/index.html`]),
  ...fs.readdirSync(path.join(site, "news"), { withFileTypes: true }).filter((e) => e.isDirectory()).map((e) => `news/${e.name}/index.html`),
  ...fs.readdirSync(path.join(site, "en", "news"), { withFileTypes: true }).filter((e) => e.isDirectory()).map((e) => `en/news/${e.name}/index.html`),
  "notes/index.html", "en/notes/index.html",
];
for (const rel of footerAuditPages) {
  if (!fs.existsSync(path.join(site, rel))) continue;
  const s = read(rel);
  const foot = (s.match(/<nav class="footer-links"[\s\S]*?<\/nav>/) || [""])[0];
  assert.ok(foot, `${rel}: footer links are missing`);
  assert.doesNotMatch(foot, noOldSectionLabel, `${rel}: old News/Guides labels are back in the footer`);
  assert.ok(foot.includes(">Заметки</a>") || foot.includes(">Notes</a>"), `${rel}: footer Notes link is missing`);
  assert.ok(!/href="(?:\.\.\/|\/)?(?:en\/)?(?:news|guides)\/"/.test(foot), `${rel}: old News/Guides footer links are back`);
}

// Article-only checks: structured data, visible FAQ, sources, honest limits.
const articles = [
  {
    rel: "guides/disk-100/index.html",
    canonical: "https://diagnorium.ru/guides/disk-100/",
    headline: "Диск загружен на 100%: что это значит и что проверить",
    author: "Степан Мартьянов",
    date: "2026-12-27",
    indexHref: "/notes/",
    downloadHref: "/download/",
    reportHref: "/report/?demo=1",
    watchHref: "/watch/",
    sources: [
      "https://support.microsoft.com/en-us/windows/tips-to-improve-pc-performance-in-windows-b3b3ef5b-5953-fb6a-2528-4bbed82fba96",
      "https://learn.microsoft.com/en-us/windows-server/administration/windows-commands/chkdsk",
      "https://crystalmark.info/en/software/crystaldiskinfo/",
    ],
    limits: ["не называет виновника автоматически", "не читает полный SMART", "не проводит стресс-тесты", "не лечит и не настраивает Windows"],
    honest: ["нулевое значение не доказывает, что диск здоров", "«Healthy» от Windows Storage — не пройденный SMART-тест", "не окончательный диагноз"],
  },
  {
    rel: "en/guides/disk-100/index.html",
    canonical: "https://diagnorium.com/en/guides/disk-100/",
    headline: "Disk at 100%: what it means and what to check",
    author: "Stepan Martyanov",
    date: "2026-12-27",
    indexHref: "/en/notes/",
    downloadHref: "/en/download/",
    reportHref: "/en/report/?demo=1",
    watchHref: "/en/watch/",
    sources: [
      "https://support.microsoft.com/en-us/windows/tips-to-improve-pc-performance-in-windows-b3b3ef5b-5953-fb6a-2528-4bbed82fba96",
      "https://learn.microsoft.com/en-us/windows-server/administration/windows-commands/chkdsk",
      "https://crystalmark.info/en/software/crystaldiskinfo/",
    ],
    limits: ["does not name the culprit automatically", "does not read full SMART", "does not run stress tests", "does not repair or tune Windows"],
    honest: ["zero does not prove the drive is healthy", "“Healthy” from Windows Storage is not a passed SMART test", "It is not a final diagnosis"],
  },
  {
    rel: "guides/startup/index.html",
    canonical: "https://diagnorium.ru/guides/startup/",
    headline: "Windows долго запускается: как отключить программы в автозагрузке",
    author: "Степан Мартьянов",
    date: "2026-12-28",
    indexHref: "/notes/",
    downloadHref: "/download/",
    reportHref: "/report/?demo=1",
    watchHref: "/watch/",
    sources: [
      "https://support.microsoft.com/ru-ru/windows/experience/startup-boot/configure-startup-applications-in-windows",
      "https://support.microsoft.com/ru-ru/windows/experience/performance-optimization/tips-to-improve-pc-performance-in-windows",
      "https://learn.microsoft.com/ru-ru/windows/apps/develop/launch/launch-settings",
      "https://learn.microsoft.com/en-us/answers/questions/4239645/startup-impact-not-measured-in-windows-10",
    ],
    limits: [
      "не отключает и не удаляет записи",
      "не меняет настройки",
      "не заменяет проверку диска, памяти и журналов событий",
      "не даёт обещанного «ускорения в разы»",
    ],
    honest: [
      "Список автозагрузки в отчёте неполный",
      "Много записей — повод посмотреть список, а не доказанная причина",
      "«Не измерено» — Windows ещё не собрала статистику",
      "не называет виновника автоматически",
    ],
    // The step-by-step must stay: how to open Task Manager, which tab, Disable,
    // how to find the culprit, how to return, and what not to disable.
    required: [
      "Ctrl+Shift+Esc",
      "«Автозагрузка»",
      "«Автозагрузка приложений»",
      "«Отключить»",
      "«Включить»",
      "«Влияние на запуск»",
      "«Последнее влияние на запуск»",
      "«Время запуска»",
      "«Параметры» → «Приложения» → «Автозагрузка»",
      "ms-settings:startupapps",
      "не нужно удалять",
      "Не удаляйте программы",
      "Не отключайте всё подряд",
      "службы",
      "драйверы",
      "защит",
      "Не отключать вручную: могут быть нужны системе или защите",
      "Не отключать: оборудование может перестать работать",
      "Оставлять включённой: экономия секунд не стоит потери защиты",
      "неизвестные записи",
      "Не трогать, пока не выясните, что это и кто издатель",
      "официальную инструкцию Microsoft",
      "Перезагрузите компьютер",
      "Нажмите «Включить» и перезагрузитесь",
      "«Издатель»",
      "цифровую подпись",
      "«оптимизаторы»",
      "чистильщики реестра",
    ],
  },
  {
    rel: "en/guides/startup/index.html",
    canonical: "https://diagnorium.com/en/guides/startup/",
    headline: "Windows takes long to start: how to disable startup apps",
    author: "Stepan Martyanov",
    date: "2026-12-28",
    indexHref: "/en/notes/",
    downloadHref: "/en/download/",
    reportHref: "/en/report/?demo=1",
    watchHref: "/en/watch/",
    sources: [
      "https://support.microsoft.com/en-us/windows/experience/startup-boot/configure-startup-applications-in-windows",
      "https://support.microsoft.com/en-us/windows/experience/performance-optimization/tips-to-improve-pc-performance-in-windows",
      "https://learn.microsoft.com/en-us/windows/apps/develop/launch/launch-settings",
      "https://learn.microsoft.com/en-us/answers/questions/4239645/startup-impact-not-measured-in-windows-10",
    ],
    limits: [
      "does not disable or delete entries",
      "does not change settings",
      "does not replace checking the drive, memory and event logs",
      "does not promise a speed-up",
    ],
    honest: [
      "The startup list in the report is partial",
      "Many entries mean it is worth a look, not a proven cause",
      "Not measured means Windows has no statistics yet",
      "does not name the culprit automatically",
    ],
    required: [
      "Ctrl+Shift+Esc",
      "Startup tab",
      "Startup apps",
      "Disable",
      "Enable",
      "Startup impact",
      "Startup time",
      "Last impact",
      "Settings → Apps → Startup",
      "ms-settings:startupapps",
      "do not need to uninstall",
      "Do not uninstall apps",
      "Do not turn everything off",
      "services",
      "drivers",
      "security",
      "Do not disable by hand",
      "Do not disable: hardware may stop working",
      "Leave it on: a few seconds are not worth losing protection",
      "unknown entries",
      "Leave it until you know what it is and who publishes it",
      "Microsoft's official instructions",
      "Restart and check",
      "Publisher",
      "digital signature",
      "optimizers",
      "registry cleaners",
    ],
  },
  {
    rel: "guides/hwinfo-cooling/index.html",
    canonical: "https://diagnorium.ru/guides/hwinfo-cooling/",
    headline: "Как записать CSV-лог датчиков HWiNFO и проверить охлаждение в Diagnorium",
    author: "Степан Мартьянов",
    date: "2026-12-28",
    indexHref: "/notes/",
    downloadHref: "/download/",
    reportHref: "/report/?demo=1",
    watchHref: "/watch/",
    sources: [
      "https://www.hwinfo.com/download/",
      "https://www.hwinfo.com/licenses/",
      "https://www.hwinfo.com/about-software/",
      "https://support.microsoft.com/ru-ru/windows/security/user-account-control-settings",
    ],
    limits: [
      "не устанавливает, не скачивает и не запускает HWiNFO",
      "не измеряет температуру ядра процессора",
      "не запускает нагрузочный тест",
      "не диагноз «термопаста»",
      "не отправляет CSV в сеть",
    ],
    honest: [
      "Поддерживается только CSV-лог датчиков HWiNFO",
      "Отчёт AIDA64",
      "HTML/JSON других программ",
      "произвольный CSV",
      "пассивный анализ",
      "ограничение, а не ошибка импорта",
      "В виртуальной машине",
      "Diagnorium работает без прав администратора",
      "Не отключайте UAC, Defender и SmartScreen",
      "Не нужно специально доводить компьютер до перегрева",
    ],
    // The HWiNFO path must stay: official download, Sensors-only, Logging to
    // CSV with phases, choosing the file in Diagnorium and the app's labels.
    required: [
      "hwinfo.com",
      "официального сайта",
      "лицензия Pro",
      "14-дневный пробный период",
      "Sensors-only",
      "Logging",
      "«Log all values»",
      "CSV",
      "интервал опроса — около 1000 мс",
      "20–60 секунд покоя",
      "1–2 минуты",
      "30–60 секунд остывания",
      "локальный импорт",
      "«Проверить охлаждение по логу HWiNFO…»",
      "«Как получить CSV»",
      "«Выбрать CSV…»",
      "Выберите CSV-лог датчиков HWiNFO",
      "HTML-отчёт",
    ],
  },
  {
    rel: "en/guides/hwinfo-cooling/index.html",
    canonical: "https://diagnorium.com/en/guides/hwinfo-cooling/",
    headline: "How to record an HWiNFO sensor CSV log and check cooling in Diagnorium",
    author: "Stepan Martyanov",
    date: "2026-12-28",
    indexHref: "/en/notes/",
    downloadHref: "/en/download/",
    reportHref: "/en/report/?demo=1",
    watchHref: "/en/watch/",
    sources: [
      "https://www.hwinfo.com/download/",
      "https://www.hwinfo.com/licenses/",
      "https://www.hwinfo.com/about-software/",
      "https://support.microsoft.com/en-us/windows/security/user-account-control-settings",
    ],
    limits: [
      "does not install, download or run HWiNFO",
      "does not measure CPU core temperature",
      "does not run a load test",
      "not a diagnosis of thermal paste",
      "does not send the CSV anywhere",
    ],
    honest: [
      "Only an HWiNFO sensor CSV log is supported",
      "An AIDA64 report",
      "HTML/JSON from other programs",
      "arbitrary CSV",
      "passive analysis",
      "limitation, not an import error",
      "In a virtual machine",
      "Diagnorium works without administrator rights",
      "Do not turn off UAC, Defender or SmartScreen",
      "You do not need to push the computer to overheating on purpose",
    ],
    required: [
      "hwinfo.com",
      "official website",
      "Pro licence",
      "14-day evaluation period",
      "Sensors-only",
      "Logging",
      "“Log all values”",
      "CSV",
      "about 1000 ms",
      "20–60 seconds at idle",
      "1–2 minutes",
      "30–60 seconds of cooldown",
      "local import",
      "“Check cooling from an HWiNFO log…”",
      "“How to get a CSV”",
      "“Choose CSV…”",
      "Choose an HWiNFO sensor CSV log",
      "HTML thermal profile report",
    ],
  },
];

for (const a of articles) {
  const s = read(a.rel);
  const graph = jsonLd(s, a.rel);
  const article = graph.find((x) => x["@type"] === "Article");
  assert.ok(article, `${a.rel}: Article JSON-LD is missing`);
  assert.equal(article.headline, a.headline, `${a.rel}: Article headline`);
  assert.equal(article.inLanguage, a.rel.startsWith("en/") ? "en-US" : "ru-RU", `${a.rel}: Article inLanguage`);
  assert.equal(article.author?.name, a.author, `${a.rel}: Article author`);
  assert.equal(article.publisher?.["@id"], "https://diagnorium.ru/#organization", `${a.rel}: Article publisher`);
  assert.equal(article.mainEntityOfPage?.["@id"], `${a.canonical}#webpage`, `${a.rel}: Article mainEntityOfPage`);
  assert.equal(article.datePublished, a.date, `${a.rel}: datePublished`);
  assert.equal(article.dateModified, a.date, `${a.rel}: dateModified`);
  for (const url of a.sources) assert.ok(article.citation?.includes(url), `${a.rel}: citation ${url} is missing`);
  assert.ok(a.sources.length >= 3, `${a.rel}: at least three official sources are expected`);
  for (const url of a.sources) assert.match(url, /^https:\/\//, `${a.rel}: source must be an https URL: ${url}`);

  const webPage = graph.find((x) => x["@type"] === "WebPage");
  assert.ok(webPage, `${a.rel}: WebPage JSON-LD is missing`);
  assert.equal(webPage.mainEntity?.["@id"], `${a.canonical}#article`, `${a.rel}: WebPage mainEntity`);
  assert.equal(webPage.breadcrumb?.["@id"], `${a.canonical}#breadcrumb`, `${a.rel}: WebPage breadcrumb`);
  assert.equal(webPage.datePublished, a.date, `${a.rel}: WebPage datePublished`);
  assert.equal(webPage.dateModified, a.date, `${a.rel}: WebPage dateModified`);

  const faq = graph.find((x) => x["@type"] === "FAQPage");
  assert.ok(faq, `${a.rel}: FAQPage JSON-LD is missing`);
  assert.equal(faq.mainEntity.length, 6, `${a.rel}: expected six FAQ entries`);
  const visible = [...s.matchAll(/<details>\s*<summary>([\s\S]*?)<\/summary>\s*<p>([\s\S]*?)<\/p>\s*<\/details>/g)].map((m) => ({ q: norm(m[1]), a: norm(m[2]) }));
  assert.equal(visible.length, 6, `${a.rel}: expected six visible FAQ entries`);
  for (let i = 0; i < faq.mainEntity.length; i++) {
    const item = faq.mainEntity[i];
    assert.equal(item["@type"], "Question");
    assert.equal(item.name, visible[i].q, `${a.rel}: FAQ question ${i + 1} differs from JSON-LD`);
    assert.equal(item.acceptedAnswer.text, visible[i].a, `${a.rel}: FAQ answer ${i + 1} differs from JSON-LD`);
  }

  // Article body must link to product pages and back to the section.
  assert.ok(s.includes(`href="${a.indexHref}"`), `${a.rel}: link back to Notes is missing`);
  assert.ok(!s.includes('href="/guides/"') && !s.includes('href="/en/guides/"'), `${a.rel}: old Guides index link is back`);
  assert.ok(s.includes(a.downloadHref), `${a.rel}: download link is missing`);
  assert.ok(s.includes(a.reportHref), `${a.rel}: demo report link is missing`);
  assert.ok(s.includes(a.watchHref), `${a.rel}: Watch link is missing`);
  for (const source of a.sources) {
    assert.ok(s.includes(`href="${source}"`), `${a.rel}: source link ${source} is missing`);
    assert.ok(s.includes(`href="${source}" target="_blank" rel="noopener"`), `${a.rel}: source link ${source} must open safely`);
  }
  for (const phrase of [...a.limits, ...a.honest, ...(a.required || [])]) {
    assert.ok(s.includes(phrase), `${a.rel}: honest-limits phrase is missing: ${phrase}`);
  }
  assert.doesNotMatch(s, /(?:вылечит|ускорит в два раза|точно определит причину|заменит AIDA64|полностью восстановит данные)/i, `${a.rel}: overpromise`);
  assert.doesNotMatch(s, /(?:will cure|twice as fast|will identify the exact cause|replaces AIDA64|fully recover your data)/i, `${a.rel}: overpromise`);

  // Every table must expose labels for its stacked mobile layout.
  const tbodies = [...s.matchAll(/<tbody>[\s\S]*?<\/tbody>/g)].map((m) => m[0]);
  assert.ok(tbodies.length >= 1, `${a.rel}: table body is missing`);
  for (const tbody of tbodies) {
    assert.equal((tbody.match(/<td\b[^>]*data-label="/g) || []).length, (tbody.match(/<td\b/g) || []).length, `${a.rel}: every table cell needs a data-label`);
  }

  // Table of contents anchors resolve inside the same page.
  const ids = new Set([...s.matchAll(/\bid="([^"]+)"/g)].map((m) => m[1]));
  for (const m of s.matchAll(/<nav class="guide-toc"[\s\S]*?<\/nav>/g)) {
    for (const link of m[0].matchAll(/href="#([^"]+)"/g)) {
      assert.ok(ids.has(link[1]), `${a.rel}: TOC anchor #${link[1]} is missing`);
    }
  }
}

// B121: sitemaps and llms.txt list the Notes indexes, the guide articles and
// the authored note pages; the retired News/Guides indexes are absent.
const latestStory = newsData.posts[0].date;
for (const [file, entries] of [
  ["sitemap.xml", [
    { url: "https://diagnorium.ru/guides/disk-100/", lastmod: "2026-12-27", ru: "https://diagnorium.ru/guides/disk-100/", en: "https://diagnorium.com/en/guides/disk-100/" },
    { url: "https://diagnorium.ru/guides/startup/", lastmod: "2026-12-28", ru: "https://diagnorium.ru/guides/startup/", en: "https://diagnorium.com/en/guides/startup/" },
    { url: "https://diagnorium.ru/guides/hwinfo-cooling/", lastmod: "2026-12-28", ru: "https://diagnorium.ru/guides/hwinfo-cooling/", en: "https://diagnorium.com/en/guides/hwinfo-cooling/" },
    { url: "https://diagnorium.ru/notes/", lastmod: latestStory, ru: "https://diagnorium.ru/notes/", en: "https://diagnorium.com/en/notes/" },
  ]],
  ["sitemap-en.xml", [
    { url: "https://diagnorium.com/en/guides/disk-100/", lastmod: "2026-12-27", ru: "https://diagnorium.ru/guides/disk-100/", en: "https://diagnorium.com/en/guides/disk-100/" },
    { url: "https://diagnorium.com/en/guides/startup/", lastmod: "2026-12-28", ru: "https://diagnorium.ru/guides/startup/", en: "https://diagnorium.com/en/guides/startup/" },
    { url: "https://diagnorium.com/en/guides/hwinfo-cooling/", lastmod: "2026-12-28", ru: "https://diagnorium.ru/guides/hwinfo-cooling/", en: "https://diagnorium.com/en/guides/hwinfo-cooling/" },
    { url: "https://diagnorium.com/en/notes/", lastmod: latestStory, ru: "https://diagnorium.ru/notes/", en: "https://diagnorium.com/en/notes/" },
  ]],
]) {
  const s = read(file);
  const newsStart = s.indexOf("<!-- news:articles:start -->");
  assert.ok(newsStart > 0, `${file}: news marker is missing`);
  for (const entry of entries) {
    const at = s.indexOf(`<loc>${entry.url}</loc>`);
    assert.ok(at >= 0, `${file}: ${entry.url} is missing`);
    const chunk = s.slice(at, s.indexOf("</url>", at) + 6);
    assert.ok(chunk.includes(`<lastmod>${entry.lastmod}</lastmod>`), `${file}: lastmod for ${entry.url}`);
    assert.ok(chunk.includes(`hreflang="ru" href="${entry.ru}"`), `${file}: RU alternate for ${entry.url}`);
    assert.ok(chunk.includes(`hreflang="en" href="${entry.en}"`), `${file}: EN alternate for ${entry.url}`);
    assert.ok(chunk.includes('hreflang="x-default"'), `${file}: x-default for ${entry.url}`);
    assert.ok(newsStart > at, `${file}: ${entry.url} must stay in the static part outside the news block`);
  }
  assert.doesNotMatch(s, /<loc>https:\/\/(?:diagnorium\.ru\/(?:news|guides)\/|diagnorium\.com\/en\/(?:news|guides)\/)<\/loc>/, `${file}: retired News/Guides index URL is back`);
  assert.ok(s.includes("<!-- notes:pages:start -->") && s.includes("<!-- notes:pages:end -->"), `${file}: notes:pages sitemap block is missing`);
}
const llms = read("llms.txt");
for (const url of [
  "https://diagnorium.ru/notes/",
  "https://diagnorium.com/en/notes/",
  "https://diagnorium.ru/guides/disk-100/",
  "https://diagnorium.com/en/guides/disk-100/",
  "https://diagnorium.ru/guides/startup/",
  "https://diagnorium.com/en/guides/startup/",
  "https://diagnorium.ru/guides/hwinfo-cooling/",
  "https://diagnorium.com/en/guides/hwinfo-cooling/",
]) {
  assert.ok(llms.includes(url), `llms.txt: ${url} is missing`);
}
assert.ok(!llms.includes("https://diagnorium.ru/guides/ "), "llms.txt: retired RU Guides index is back");
assert.ok(!llms.includes("https://diagnorium.com/en/guides/ "), "llms.txt: retired EN Guides index is back");
assert.ok(llms.includes("Windows takes long to start: how to disable startup apps"), "llms.txt: startup guide description is missing");
assert.ok(llms.includes("HWiNFO CSV log: how to record sensors and check cooling"), "llms.txt: HWiNFO guide description is missing");

console.log(`Guides regression: OK (${pages.length} article pages, 6 FAQ each, Notes indexes, locale nav links, sitemaps and llms)`);
