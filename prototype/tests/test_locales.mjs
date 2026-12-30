import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const here = path.dirname(fileURLToPath(import.meta.url));
const site = path.resolve(here, "..", "..", "landing", "diagnorium");
const read = (rel) => fs.readFileSync(path.join(site, rel), "utf8");

// slug is the URL directory, hreflang is the BCP 47 code used in <link>.
const locales = [
  { key: "ru", slug: "", lang: "ru", hreflang: "ru", inlang: "ru-RU", og: "ru_RU", native: "Русский", menu: "Язык" },
  { key: "en", slug: "en", lang: "en", hreflang: "en", inlang: "en-US", og: "en_US", native: "English", menu: "Language" },
  { key: "es", slug: "es", lang: "es", hreflang: "es", inlang: "es-ES", og: "es_ES", native: "Español", menu: "Idioma" },
  { key: "zh-cn", slug: "zh-cn", lang: "zh-CN", hreflang: "zh-CN", inlang: "zh-CN", og: "zh_CN", native: "简体中文", menu: "语言" },
  { key: "hi", slug: "hi", lang: "hi", hreflang: "hi", inlang: "hi-IN", og: "hi_IN", native: "हिन्दी", menu: "भाषा" },
  { key: "ar", slug: "ar", lang: "ar", hreflang: "ar", inlang: "ar", og: "ar_AR", native: "العربية", menu: "اللغة" },
  { key: "pt-br", slug: "pt-br", lang: "pt-BR", hreflang: "pt-BR", inlang: "pt-BR", og: "pt_BR", native: "Português (Brasil)", menu: "Idioma" },
  { key: "de", slug: "de", lang: "de", hreflang: "de", inlang: "de-DE", og: "de_DE", native: "Deutsch", menu: "Sprache" },
  { key: "ja", slug: "ja", lang: "ja", hreflang: "ja", inlang: "ja-JP", og: "ja_JP", native: "日本語", menu: "言語" },
];

// Official localized Omarchy "Getting Started" pages (they contain the Rufus install steps).
const omarchyGuide = {
  ru: "https://ru.omarchy.org/manual/getting-started/",
  en: "https://omarchy.org/manual/getting-started/",
  es: "https://omarchy.mx/manual/getting-started/",
  "zh-cn": "https://zh.omarchy.org/manual/getting-started/",
  hi: "https://omarchy.in/manual/getting-started/",
  ar: "https://omarchy.ae/manual/getting-started/",
  "pt-br": "https://pt-br.omarchy.org/manual/getting-started/",
  de: "https://de.omarchy.org/manual/getting-started/",
  ja: "https://omarchy.jp/manual/getting-started/",
};

const url = (locale, page) =>
  locale.key === "ru"
    ? `https://diagnorium.ru/${page}`
    : `https://diagnorium.com/${locale.slug}/${page}`;

function pageFile(locale, page) {
  const dir = locale.key === "ru" ? "" : locale.slug + "/";
  return dir + page + "index.html";
}

function head(s) {
  return s.slice(0, s.indexOf("</head>"));
}

function jsonLd(s) {
  const m = s.match(/<script type="application\/ld\+json">([\s\S]*?)<\/script>/);
  assert.ok(m, "JSON-LD block is missing");
  return JSON.parse(m[1]);
}

function hasPathInLd(obj, expected) {
  return JSON.stringify(obj).includes(JSON.stringify(expected));
}

const pages = ["", "beyond-windows/"];
for (const page of pages) {
  for (const locale of locales) {
    const rel = pageFile(locale, page);
    const s = read(rel);
    const h = head(s);
    const expectedCanonical = url(locale, page);

    assert.match(s, new RegExp(`<html lang="${locale.lang}"`), `${rel}: html lang`);
    if (locale.key === "ar") assert.match(s, /<html lang="ar" dir="rtl">/, `${rel}: Arabic must be RTL`);
    else assert.doesNotMatch(s, /<html[^>]*\sdir="rtl"/, `${rel}: unexpected RTL`);

    assert.ok(
      h.includes(`<link rel="canonical" href="${expectedCanonical}">`),
      `${rel}: canonical`,
    );
    assert.ok(
      h.includes(`<meta property="og:url" content="${expectedCanonical}">`),
      `${rel}: og:url`,
    );
    assert.equal((s.match(/<link rel="alternate" hreflang=/g) || []).length, 10, `${rel}: 9 locales + x-default`);
    assert.equal((s.match(/rel="alternate" hreflang="x-default"/g) || []).length, 1, `${rel}: one x-default`);

    for (const other of locales) {
      assert.ok(
        h.includes(`hreflang="${other.hreflang}" href="${url(other, page)}"`),
        `${rel}: hreflang for ${other.key}`,
      );
    }
    assert.ok(h.includes(`hreflang="x-default" href="${url(locales[1], page)}"`), `${rel}: x-default points to English`);

    assert.ok(h.includes(`<meta property="og:locale" content="${locale.og}">`), `${rel}: og:locale`);
    assert.equal((h.match(/property="og:locale:alternate"/g) || []).length, 8, `${rel}: og locale alternates`);
    for (const other of locales) {
      if (other.key !== locale.key) {
        assert.ok(h.includes(`<meta property="og:locale:alternate" content="${other.og}">`), `${rel}: alternate ${other.key}`);
      }
    }

    const ld = jsonLd(s);
    assert.ok(ld["@graph"], `${rel}: @graph is missing`);
    assert.equal(ld["@graph"][0].inLanguage, locale.inlang, `${rel}: WebPage inLanguage`);
    if (page === "") {
      const app = ld["@graph"].find((x) => x["@type"] === "SoftwareApplication");
      assert.ok(app, `${rel}: SoftwareApplication block`);
      assert.equal(app.name, "Diagnorium", `${rel}: app name brand`);
      const org = ld["@graph"].find((x) => x["@type"] === "Organization");
      assert.ok(org, `${rel}: Organization block`);
      assert.equal(org.name, "Diagnorium", `${rel}: publisher brand`);
      assert.equal(app.publisher["@id"], org["@id"], `${rel}: app publisher reference`);
      assert.equal(app.softwareVersion, "1.8.0", `${rel}: software version`);
      assert.equal(app.inLanguage, locale.inlang, `${rel}: app inLanguage`);
    }
    assert.ok(hasPathInLd(ld, expectedCanonical), `${rel}: JSON-LD page URL`);

    const menu = s.match(/<details class="lang-switch">([\s\S]*?)<\/details>/);
    assert.ok(menu, `${rel}: language menu missing`);
    assert.ok(menu[1].includes('aria-current="page"'), `${rel}: current language is marked in the menu`);
    for (const other of locales) {
      assert.ok(menu[1].includes(`href="${url(other, page)}"`), `${rel}: link to ${other.key}`);
      assert.ok(menu[1].includes(`>${other.native}</a>`), `${rel}: native language label ${other.key}`);
    }
    assert.ok(menu[1].includes(`<summary aria-label="${locale.menu}">`), `${rel}: menu summary must be labelled`);

    if (page === "") {
      assert.equal((s.match(/data-hero-report/g) || []).length, 1, `${rel}: expected one hero report excerpt`);
      assert.equal((s.match(/data-scope-list/g) || []).length, 1, `${rel}: expected one scope table`);
      assert.equal((s.match(/<span class="scope-num">/g) || []).length, 8, `${rel}: expected eight scope rows`);
      const howHref = (s.match(/<section id="how"[\s\S]*?<a class="btn ghost" href="([^"]+)"/) || [])[1];
      const expectedHowHref = locale.key === "ru" || locale.key === "en" ? "report/" : "/en/report/";
      assert.equal(howHref, expectedHowHref, `${rel}: how-to report link must lead to the report in the right language`);
    }

    if (page === "beyond-windows/") {
      const guideLinks = [...s.matchAll(/href="(https:\/\/[^"]*\/manual\/getting-started\/)"/g)].map((m) => m[1]);
      assert.equal(guideLinks.length, 2, `${rel}: expected two Omarchy Getting Started links`);
      for (const href of guideLinks) {
        assert.equal(href, omarchyGuide[locale.key], `${rel}: Omarchy install guide must be in the page language`);
      }
    }

    if (locale.key !== "ru" && locale.key !== "en") {
      assert.doesNotMatch(s, /Windows is slow and glitchy again\./, `${rel}: English headline left untranslated`);
      assert.equal((s.match(/href="\/en\/report\//g) || []).length > 0, true, `${rel}: report link`);
      assert.doesNotMatch(s, /href="\/(?:es|zh-cn|hi|ar|pt-br|de|ja)\/report\//, `${rel}: report must not point to an absent locale report`);
      if (page === "") assert.ok(s.includes("1.8.0"), `${rel}: exact product version is missing`);
    }
  }
}

// B121: one Notes link replaces the old “Новости” + “Статьи” pair in every
// locale navigation; non-RU locales point at /en/notes/ with a translation.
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
  assert.ok(!nav.includes('href="/en/news/"') && !nav.includes('href="/en/guides/"'), `${rel}: old News/Guides nav links are back`);
  assert.ok(!nav.includes('href="news/"') && !nav.includes('href="guides/"'), `${rel}: old news/guides nav links are back`);
  if (rel === "index.html" || rel === "en/index.html") {
    assert.doesNotMatch(nav, />\s*(?:Новости|Статьи|News|Guides)\s*</, `${rel}: old section labels are back in the nav`);
  }
}

// Regression checks for mistakes found during translation QA.
const stale = {
  "es/index.html": ["Los programas se acabaron", "Se necesitan años para arrancar", "sin animaciones"],
  "zh-cn/index.html": ["节目不见了", "Windows 后的生活", "无啦啦队", "收藏家"],
  "hi/index.html": ["विंडोज़ फिर से धीमी और गड़बड़ है", "इसे बूट करने और जागने में उम्र लग जाती है", "डायग्नोरियम"],
  "ar/index.html": ["بقايا الطعام", "الأسئلة المتداولة"],
  "pt-br/index.html": ["As sobras permanecem", "panacéia"],
  "ja/index.html": [
    "Windows 後の生活", "I use Windows 7/8 or a 32-bit system", "The collector is not digitally signed",
    "Source code, tests and the import graph", "Windows is slow and glitchy again", "アパッチ", "電報",
  ],
  "ja/beyond-windows/index.html": [
    "Windows with a different wallpaper", "Microsoft Office was rewritten in Rust", "Keyboard navigation,",
    "It also depends on hardware", "Games: many work", "It needs updates, free space",
  ],
};
for (const [rel, values] of Object.entries(stale)) {
  const s = read(rel);
  for (const v of values) assert.ok(!s.includes(v), `${rel}: stale translation still present: ${v}`);
}

for (const rel of ["ja/index.html", "ja/beyond-windows/index.html"]) {
  assert.ok(read(rel).includes("Diagnorium"), `${rel}: brand name was lost`);
}

assert.match(read("style.css"), /\.lang-switch \{/);
assert.match(read("style.css"), /\.lang-list \{/);
assert.match(read("style.css"), /\.hero-report \{/);
assert.match(read("style.css"), /\.scope-list \{/);
assert.match(read("assets/fonts/fonts.css"), /Golos Text/);

const sitemap = read("sitemap-en.xml");
for (const locale of locales) {
  if (locale.key === "ru") continue;
  for (const page of pages) assert.ok(sitemap.includes(`<loc>${url(locale, page)}</loc>`), `sitemap: ${locale.key} ${page}`);
}
const newsData = JSON.parse(read("news/posts.json"));
const newsPosts = newsData.posts;
const newsIssues = newsData.issues || [];
const notesData = JSON.parse(read("notes/notes.json"));
function notePages(lang) {
  let count = 0;
  for (const note of notesData.notes || []) {
    const body = lang === "en" ? note.body_en : note.body_ru;
    const dir = lang === "en" ? path.join("en", "notes") : "notes";
    if (body && fs.existsSync(path.join(site, "notes", body)) && fs.existsSync(path.join(site, dir, note.slug, "index.html"))) count++;
  }
  return count;
}
// B121/B85/B93: 23 static EN URLs (8 locales + 8 Beyond + Watch + 3 guides + Notes index + download + About)
// and 9 static RU URLs (home, Beyond, Watch, 3 guides, Notes index, download, About), plus one
// page per authored note/language, one page per story and per archived digest.
assert.equal((read("sitemap-en.xml").match(/<loc>/g) || []).length, 23 + notePages("en") + newsPosts.length + newsIssues.length);
assert.match(read("sitemap-en.xml"), /<image:loc>https:\/\/diagnorium\.com\/og-image-en\.png<\/image:loc>/);
assert.doesNotMatch(read("sitemap-en.xml"), /https:\/\/diagnorium\.com\/en\/og-image-en\.png/);
assert.equal((read("sitemap.xml").match(/<loc>/g) || []).length, 9 + notePages("ru") + newsPosts.length + newsIssues.length);
// B93: one substantive About page in both languages, linked from the sitemaps.
assert.ok(read("sitemap.xml").includes(`<loc>https://diagnorium.ru/about/</loc>`), "sitemap.xml: /about/ missing");
assert.ok(read("sitemap-en.xml").includes(`<loc>https://diagnorium.com/en/about/</loc>`), "sitemap-en.xml: /en/about/ missing");
assert.ok(read("sitemap.xml").includes(`hreflang="x-default" href="https://diagnorium.com/en/about/"`), "sitemap.xml: about x-default missing");
assert.ok(read("sitemap-en.xml").includes(`hreflang="ru" href="https://diagnorium.ru/about/"`), "sitemap-en.xml: about ru alternate missing");
// B85: download pages are included in both maps with their language alternates.
assert.ok(read("sitemap.xml").includes(`<loc>https://diagnorium.ru/download/</loc>`), "sitemap.xml: /download/ missing");
assert.ok(read("sitemap-en.xml").includes(`<loc>https://diagnorium.com/en/download/</loc>`), "sitemap-en.xml: /en/download/ missing");
for (const file of ["sitemap.xml", "sitemap-en.xml"]) {
  const s = read(file);
  assert.ok(s.includes(`hreflang="ru" href="https://diagnorium.ru/download/"`), `${file}: download ru alternate missing`);
  assert.ok(s.includes(`hreflang="en" href="https://diagnorium.com/en/download/"`), `${file}: download en alternate missing`);
  assert.ok(s.includes(`hreflang="x-default" href="https://diagnorium.com/en/download/"`), `${file}: download x-default missing`);
}
for (const [file, loc, other] of [
  ["sitemap.xml", "https://diagnorium.ru/notes/", "https://diagnorium.com/en/notes/"],
  ["sitemap-en.xml", "https://diagnorium.com/en/notes/", "https://diagnorium.ru/notes/"],
]) {
  const s = read(file);
  assert.ok(s.includes(`<loc>${loc}</loc>`), `${file}: Notes index URL is missing`);
  assert.ok(s.includes(`hreflang="x-default" href="${other}"`) || s.includes(`hreflang="x-default" href="${loc}"`), `${file}: Notes index x-default is missing`);
  assert.doesNotMatch(s, /<loc>https:\/\/(?:diagnorium\.ru\/(?:news|guides)\/|diagnorium\.com\/en\/(?:news|guides)\/)<\/loc>/, `${file}: retired News/Guides index URL is back`);
}
for (const slug of ["2026-12-30-diagnorium-1-8-0", "2026-12-29-diagnorium-1-7-3", "2026-12-29-diagnorium-1-7-2"]) {
  assert.ok(read("sitemap.xml").includes(`<loc>https://diagnorium.ru/notes/${slug}/</loc>`), `sitemap.xml: authored note page ${slug} is missing`);
  assert.ok(read("sitemap-en.xml").includes(`<loc>https://diagnorium.com/en/notes/${slug}/</loc>`), `sitemap-en.xml: authored note page ${slug} is missing`);
}
assert.ok(read("sitemap-en.xml").includes("<loc>https://diagnorium.com/en/watch/</loc>"), "sitemap: EN Watch guide");
assert.ok(read("sitemap.xml").includes("<loc>https://diagnorium.ru/watch/</loc>"), "sitemap: RU Watch guide");

console.log("Localization regression: OK (9 locales, home + Beyond)");
