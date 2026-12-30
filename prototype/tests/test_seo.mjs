import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const here = path.dirname(fileURLToPath(import.meta.url));
const site = path.resolve(here, "..", "..", "landing", "diagnorium");
const read = (rel) => fs.readFileSync(path.join(site, rel), "utf8");

const pages = [
  { rel: "index.html", canonical: "https://diagnorium.ru/", lang: "ru-RU", locale: "ru_RU", alt: "en_US", image: "https://diagnorium.ru/og-image-ru.png", archive: "https://diagnorium.ru/download/Diagnorium.exe" },
  { rel: "en/index.html", canonical: "https://diagnorium.com/en/", lang: "en-US", locale: "en_US", alt: "ru_RU", image: "https://diagnorium.com/og-image-en.png", archive: "https://diagnorium.com/download/Diagnorium.exe" },
];
for (const p of pages) {
  const s = read(p.rel);
  assert.match(s, new RegExp(`<link rel="canonical" href="${p.canonical.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")}">`));
  assert.match(s, /<meta name="robots" content="index, follow, max-image-preview:large/);
  assert.match(s, new RegExp(`<meta property="og:locale" content="${p.locale}">`));
  assert.match(s, new RegExp(`<meta property="og:locale:alternate" content="${p.alt}">`));
  assert.match(s, new RegExp(`<meta property="og:image" content="${p.image}">`));
  assert.match(s, /<meta property="og:image:width" content="1200">/);
  assert.match(s, /<meta property="og:image:height" content="630">/);
  assert.match(s, /<meta name="twitter:card" content="summary_large_image">/);
  assert.match(s, /<meta name="twitter:image" content="https:\/\/diagnorium/);
  const titles = [...s.matchAll(/<title>(.*?)<\/title>/g)];
  assert.equal(titles.length, 1);
  assert.ok(titles[0][1].length <= 72, `title too long: ${titles[0][1]}`);
  const desc = s.match(/<meta name="description" content="([^"]+)">/);
  assert.ok(desc && desc[1].length >= 90 && desc[1].length <= 170, "description length out of range");

  const ldMatch = s.match(/<script type="application\/ld\+json">\s*([\s\S]*?)\s*<\/script>/);
  assert.ok(ldMatch, "JSON-LD is missing");
  const ld = JSON.parse(ldMatch[1]);
  const graph = ld["@graph"];
  assert.equal(ld["@context"], "https://schema.org");
  for (const type of ["WebPage", "SoftwareApplication", "FAQPage"]) assert.ok(graph.some((x) => x["@type"] === type));
  const page = graph.find((x) => x["@type"] === "WebPage");
  const app = graph.find((x) => x["@type"] === "SoftwareApplication");
  const faq = graph.find((x) => x["@type"] === "FAQPage");
  assert.equal(page.url, p.canonical);
  assert.equal(page.inLanguage, p.lang);
  assert.equal(app.operatingSystem, "Windows 10, Windows 11");
  assert.equal(app.softwareVersion, "1.8.0");
  assert.equal(app.isAccessibleForFree, true);
  assert.equal(app.offers.price, "0");
  assert.equal(app.downloadUrl, p.archive);
  assert.ok(faq.mainEntity.length === (p.lang === "ru-RU" ? 6 : 4), `FAQ count for ${p.rel}: ${faq.mainEntity.length}`);
  for (const q of faq.mainEntity) {
    assert.ok(q.name && q.acceptedAnswer.text.length > 20);
  }
  assert.equal((s.match(/rel="alternate" hreflang="x-default"/g) || []).length, 1);
  assert.match(s, /hreflang="x-default" href="https:\/\/diagnorium\.com\/en\/"/);
}

for (const rel of ["report/index.html", "en/report/index.html"]) {
  assert.match(read(rel), /<meta name="robots" content="noindex,follow">/);
  assert.match(read(rel), /hreflang="x-default" href="https:\/\/diagnorium\.com\/en\/report\/"/);
  assert.match(read(rel), /<meta name="theme-color" content="#f2f5ef">/);
}

assert.match(read("robots-ru.txt"), /Sitemap: https:\/\/diagnorium\.ru\/sitemap\.xml/);
assert.match(read("robots-com.txt"), /Sitemap: https:\/\/diagnorium\.com\/sitemap-en\.xml/);
assert.match(read("sitemap.xml"), /<loc>https:\/\/diagnorium\.ru\/<\/loc>/);
assert.match(read("sitemap.xml"), /hreflang="en" href="https:\/\/diagnorium\.com\/en\/"/);
assert.match(read("sitemap-en.xml"), /<loc>https:\/\/diagnorium\.com\/en\/<\/loc>/);
assert.match(read("sitemap-en.xml"), /hreflang="ru" href="https:\/\/diagnorium\.ru\/"/);
assert.match(read("sitemap.xml"), /<lastmod>2026-12-23<\/lastmod>/);
assert.match(read("llms.txt"), /https:\/\/diagnorium\.ru\//);
assert.match(read("llms.txt"), /https:\/\/diagnorium\.com\/en\//);

const keyFile = fs.readdirSync(site).find((f) => /^[0-9a-f]{32}\.txt$/.test(f));
assert.ok(keyFile, "IndexNow key file is missing");
assert.equal(read(keyFile).trim(), keyFile.slice(0, -4));
for (const rel of ["og-image-ru.png", "og-image-en.png"]) {
  const buf = fs.readFileSync(path.join(site, rel));
  assert.equal(buf.readUInt32BE(16), 1200);
  assert.equal(buf.readUInt32BE(20), 630);
}


const beyondPages = [
  { rel: "beyond-windows/index.html", canonical: "https://diagnorium.ru/beyond-windows/", ru: "https://diagnorium.ru/beyond-windows/", en: "https://diagnorium.com/en/beyond-windows/" },
  { rel: "en/beyond-windows/index.html", canonical: "https://diagnorium.com/en/beyond-windows/", ru: "https://diagnorium.ru/beyond-windows/", en: "https://diagnorium.com/en/beyond-windows/" },
];
for (const p of beyondPages) {
  const s = read(p.rel);
  assert.match(s, new RegExp(`<link rel="canonical" href="${p.canonical.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")}">`));
  assert.match(s, new RegExp(`hreflang="ru" href="${p.ru.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")}"`));
  assert.match(s, new RegExp(`hreflang="en" href="${p.en.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")}"`));
  assert.match(s, new RegExp(`hreflang="x-default" href="${p.en.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")}"`));
  assert.match(s, /<meta name="theme-color" content="#f2f5ef">/);
  const titles = [...s.matchAll(/<title>(.*?)<\/title>/g)];
  assert.equal(titles.length, 1);
  assert.ok(titles[0][1].length <= 72);
  const desc = s.match(/<meta name="description" content="([^"]+)">/);
  assert.ok(desc && desc[1].length >= 90 && desc[1].length <= 170, "beyond description length out of range");
  const ldMatch = s.match(/<script type="application\/ld\+json">\s*([\s\S]*?)\s*<\/script>/);
  assert.ok(ldMatch, "beyond JSON-LD is missing");
  const ld = JSON.parse(ldMatch[1]);
  const page = ld["@graph"].find((x) => x["@type"] === "WebPage");
  assert.ok(page && page.url === p.canonical);
  assert.match(s, /https:\/\/omarchy\.org\//);
  assert.match(s, /LibreOffice/);
  assert.match(s, /Windows VM/);
  assert.doesNotMatch(s, /style="/, "inline style is blocked by CSP");
}

assert.match(read("sitemap.xml"), /<loc>https:\/\/diagnorium\.ru\/beyond-windows\/<\/loc>/);
assert.match(read("sitemap.xml"), /hreflang="en" href="https:\/\/diagnorium\.com\/en\/beyond-windows\/"/);
assert.match(read("sitemap-en.xml"), /<loc>https:\/\/diagnorium\.com\/en\/beyond-windows\/<\/loc>/);
assert.match(read("sitemap-en.xml"), /hreflang="ru" href="https:\/\/diagnorium\.ru\/beyond-windows\/"/);
assert.match(read("style.css"), /--bg: #f2f5ef/);
assert.match(read("report/report.css"), /--bg: #f2f5ef/);
assert.match(read("report/report.css"), /--sans: "Golos Text"/);
assert.match(read("report/report.css"), /--mono: "JetBrains Mono"/);
assert.doesNotMatch(read("report/report.css"), /#d8f45b|Literata|Georgia/i);
assert.doesNotMatch(read("style.css") + read("report/report.css"), /#0b0e12/);
for (const rel of ["index.html", "en/index.html"]) {
  const s = read(rel);
  assert.match(s, /Windows must die\?/);
  assert.match(s, /assets\/easter\.js/);
  assert.doesNotMatch(s, /style="/, "inline style is blocked by CSP");
}
const notFound = read("404.html");
assert.match(notFound, /Windows is innocent this time/);
assert.match(notFound, /Windows ни при чём/);
assert.match(notFound, /noindex/);
assert.doesNotMatch(notFound, /style="/, "inline style is blocked by CSP");


const logo = read("assets/logo.svg");
assert.match(logo, /viewBox="0 0 128 128"/);
assert.match(logo, /#E26038/i);
assert.doesNotMatch(logo, /<text\b/i);
const htmlPages = [];
for (const dir of ["", "en/", "es/", "zh-cn/", "hi/", "ar/", "pt-br/", "de/", "ja/"]) {
  htmlPages.push(dir + "index.html", dir + "beyond-windows/index.html");
}
htmlPages.push("report/index.html", "en/report/index.html", "404.html");
for (const rel of htmlPages) {
  const s = read(rel);
  assert.match(s, /assets\/logo\.svg/, `logo is not referenced in ${rel}`);
  assert.match(s, /rel="icon"[^>]*favicon\.ico/);
  assert.match(s, /rel="apple-touch-icon"[^>]*apple-touch-icon\.png/);
  assert.match(s, /rel="manifest"[^>]*site\.webmanifest/);
  assert.match(s, /<meta name="application-name" content="Diagnorium">/);
  for (const [size, file] of [["16x16", "logo-16.png"], ["32x32", "logo-32.png"], ["48x48", "favicon-48.png"], ["96x96", "favicon-96.png"], ["144x144", "favicon-144.png"], ["192x192", "logo-192.png"]]) {
    assert.ok(s.includes(`<link rel="icon" type="image/png" sizes="${size}" href="/assets/${file}">`), `${rel}: favicon ${size} is missing`);
  }
}
for (const rel of ["index.html", "en/index.html", "beyond-windows/index.html", "en/beyond-windows/index.html", "report/index.html", "en/report/index.html"]) {
  assert.match(read(rel), /<img class="brand-mark"[^>]+assets\/logo\.svg[^>]+alt=""/, `brand mark img missing in ${rel}`);
}
const manifest = JSON.parse(read("site.webmanifest"));
assert.equal(manifest.id, "/");
assert.equal(manifest.scope, "/");
assert.equal(manifest.icons.some((icon) => icon.src === "/assets/logo-192.png" && icon.purpose === "any"), true);
assert.equal(manifest.icons.some((icon) => icon.src === "/assets/logo-maskable-192.png" && icon.purpose === "maskable"), true);
assert.equal(manifest.icons.some((icon) => icon.src === "/assets/logo-maskable-512.png" && icon.purpose === "maskable"), true);
assert.equal(fs.existsSync(path.join(site, "favicon.ico")), true);
assert.equal(fs.existsSync(path.join(site, "assets", "logo-512.png")), true);
assert.equal(fs.existsSync(path.join(site, "assets", "logo-192.png")), true);

const pngSize = (rel) => {
  const b = fs.readFileSync(path.join(site, rel));
  assert.equal(b.toString("ascii", 1, 4), "PNG", `${rel}: not a PNG`);
  return [b.readUInt32BE(16), b.readUInt32BE(20)];
};
for (const [rel, w, h] of [
  ["assets/favicon-48.png", 48, 48], ["assets/favicon-96.png", 96, 96], ["assets/favicon-144.png", 144, 144],
  ["assets/apple-touch-icon.png", 180, 180], ["assets/logo-maskable-192.png", 192, 192], ["assets/logo-maskable-512.png", 512, 512],
  ["assets/logo-512.png", 512, 512],
]) assert.deepEqual(pngSize(rel), [w, h], `${rel}: wrong dimensions`);
assert.equal(fs.readFileSync(path.join(site, "assets", "apple-touch-icon.png"))[25], 2, "Apple Touch icon must be opaque RGB");
const ico = fs.readFileSync(path.join(site, "favicon.ico"));
const icoSizes = new Set();
for (let i = 0; i < ico.readUInt16LE(4); i++) icoSizes.add(ico[6 + i * 16] || 256);
for (const size of [16, 32, 48, 96, 144, 192]) {
  // 96/144/192 are exposed as PNG links; browsers may prefer those over .ico.
  if (size <= 48 || size === 256) assert.equal(icoSizes.has(size), true, `favicon.ico is missing ${size}px`);
}
let organizationPages = 0;
for (const rel of htmlPages) {
  const m = read(rel).match(/<script type="application\/ld\+json">([\s\S]*?)<\/script>/);
  if (!m) continue;
  const graph = JSON.parse(m[1])["@graph"];
  const org = graph.find((x) => x["@type"] === "Organization");
  assert.ok(org, `${rel}: Organization JSON-LD is missing`);
  assert.equal(org["@id"], "https://diagnorium.ru/#organization");
  assert.equal(org.logo["@type"], "ImageObject");
  assert.equal(org.logo.contentUrl, "https://diagnorium.ru/assets/logo-512.png");
  assert.equal(org.logo.width, 512);
  assert.equal(org.logo.height, 512);
  assert.equal(graph.find((x) => x["@type"] === "WebPage").publisher["@id"], org["@id"]);
  const app = graph.find((x) => x["@type"] === "SoftwareApplication");
  if (app) assert.equal(app.publisher["@id"], org["@id"]);
  organizationPages++;
}
assert.equal(organizationPages, 18);

for (const rel of htmlPages) {
  const s = read(rel);
  if (s.includes('property="og:image"')) {
    assert.match(s, /<meta property="og:image:type" content="image\/png">/, `${rel}: og:image:type is missing`);
  }
}

assert.match(read("beyond-windows/index.html"), /id="ram-or-omarchy"/);
assert.match(read("en/beyond-windows/index.html"), /id="ram-or-omarchy"/);
assert.match(read("index.html"), /href="beyond-windows\/"/);
assert.match(read("en/index.html"), /href="beyond-windows\/"/);
assert.doesNotMatch(read("index.html"), /Купить память — или попробовать Omarchy\?/);
assert.doesNotMatch(read("en/index.html"), /Buy more RAM — or try Omarchy\?/);
assert.match(read("report/index.html"), /class="report-alt"/);
assert.match(read("en/report/index.html"), /class="report-alt"/);
assert.match(read("index.html"), /Windows опять тормозит и глючит\./);
assert.match(read("index.html"), /Выясним, почему и что с этим делать\./);
assert.match(read("en/index.html"), /Windows is slow and glitchy again\./);

for (const rel of ["index.html", "en/index.html"]) {
  const s = read(rel);
  assert.match(s, /https:\/\/github\.com\/martiyanov\/diagnorium-go/);
  assert.doesNotMatch(s, /id="open-source"/);
  assert.doesNotMatch(s, /class="beyond-teaser"/);
}

for (const rel of ["index.html", "en/index.html"]) {
  const withoutInstallerBlock = read(rel)
    .replace(/<section id="quick-install"[\s\S]*?<\/section>/g, "")
    .replace(/<section id="how"[\s\S]*?<\/section>/g, "");
  assert.doesNotMatch(withoutInstallerBlock, /powershell|\.ps1/i, `PowerShell is only allowed in the quick-install block: ${rel}`);
}
const llmsWithoutInstallerBlock = read("llms.txt").replace(/Quick install[\s\S]*?To run it again[^\n]*\n/i, "");
assert.doesNotMatch(llmsWithoutInstallerBlock, /powershell|\.ps1/i, "PowerShell is only allowed in the llms quick-install block");
for (const rel of ["index.html", "en/index.html", "llms.txt", "download/README.txt", "download/README.en.txt"]) {
  assert.doesNotMatch(read(rel), /diagnose-windows\.ps1|diagnorium-test(?:-0\.2)?\.zip|Windows PowerShell 5\.1|START-HERE/i, `legacy PowerShell 0.2 material is back in ${rel}`);
}
assert.match(read("index.html"), /href="download\/Diagnorium-1\.8\.0-win-x64\.zip"/);
assert.match(read("en/index.html"), /href="\.\.\/download\/Diagnorium-1\.8\.0-win-x64\.zip"/);
assert.equal(fs.existsSync(path.join(site, "download", "Diagnorium-1.8.0-win-x64.zip")), true);
assert.equal(fs.existsSync(path.join(site, "download", "Diagnorium.exe")), true);
assert.equal(fs.existsSync(path.join(site, "download", "START-HERE.cmd")), false);
assert.equal(fs.existsSync(path.join(site, "download", "START-HERE-EN.cmd")), false);
assert.equal(fs.existsSync(path.join(site, "archive", "0.2", "diagnose-windows.ps1")), true);
assert.match(read("llms.txt"), /1\.7\.3/);

const metrica = read("assets/metrica.js");
assert.match(metrica, /115186874/);
assert.match(metrica, /115186892/);
assert.match(metrica, /webvisor:\s*false/);
assert.match(metrica, /clickmap:\s*false/);
assert.match(metrica, /mc\.yandex\.ru\/metrika\/tag\.js/);
assert.doesNotMatch(read("llms.txt"), /No accounts, payments or tracking/);
assert.match(read("llms.txt"), /Yandex Metrica/);
const comDirs = new Set(["en", "es", "zh-cn", "hi", "ar", "pt-br", "de", "ja"]);
let metricaScripts = 0;
let metricaPixels = 0;
for (const rel of htmlPages) {
  const s = read(rel);
  assert.equal((s.match(/<script src="\/assets\/metrica\.js" defer><\/script>/g) || []).length, 1, `${rel}: Metrica loader is missing or duplicated`);
  metricaScripts++;
  const pixel = s.match(/<noscript><div class="metrika-pixel" aria-hidden="true"><img src="https:\/\/mc\.yandex\.ru\/watch\/(\d+)"/);
  if (rel === "404.html") {
    assert.equal(pixel, null, "shared 404 must not hard-code one domain's noscript pixel");
    continue;
  }
  assert.ok(pixel, `${rel}: Metrica noscript pixel is missing`);
  assert.equal(pixel[1], comDirs.has(rel.split("/")[0]) ? "115186892" : "115186874", `${rel}: wrong Metrica counter`);
  metricaPixels++;
}
assert.equal(metricaScripts, 21);
assert.equal(metricaPixels, 20);
assert.match(read("style.css"), /\.metrika-pixel \{/);
assert.match(read("report/report.css"), /\.metrika-pixel \{/);

// --- B121: the single Notes section replaces the News and Guides indexes -----
for (const rel of ["news/index.html", "en/news/index.html", "guides/index.html", "en/guides/index.html"]) {
  assert.equal(fs.existsSync(path.join(site, rel)), false, `${rel}: legacy section index must be removed (redirect to /notes/)`);
}
const notesData = JSON.parse(read("notes/notes.json"));
const newsData = JSON.parse(read("news/posts.json"));
function existingNotePages(lang) {
  const out = [];
  for (const note of notesData.notes || []) {
    const body = lang === "en" ? note.body_en : note.body_ru;
    const dir = lang === "en" ? path.join("en", "notes") : "notes";
    if (body && fs.existsSync(path.join(site, "notes", body)) && fs.existsSync(path.join(site, dir, note.slug, "index.html"))) out.push(note);
  }
  return out;
}
const notesIndexes = [
  {
    rel: "notes/index.html", lang: "ru-RU", canonical: "https://diagnorium.ru/notes/",
    ru: "https://diagnorium.ru/notes/", en: "https://diagnorium.com/en/notes/",
    title: "Заметки — Diagnorium", image: "https://diagnorium.ru/og-image-ru.png",
    rss: "/news/rss.xml", notesUrl: "https://diagnorium.ru/notes/",
    home: "https://diagnorium.ru/", notePrefix: "https://diagnorium.ru/notes/",
  },
  {
    rel: "en/notes/index.html", lang: "en-US", canonical: "https://diagnorium.com/en/notes/",
    ru: "https://diagnorium.ru/notes/", en: "https://diagnorium.com/en/notes/",
    title: "Notes — Diagnorium", image: "https://diagnorium.com/og-image-en.png",
    rss: "/en/news/rss.xml", notesUrl: "https://diagnorium.com/en/notes/",
    home: "https://diagnorium.com/en/", notePrefix: "https://diagnorium.com/en/notes/",
  },
];
for (const idx of notesIndexes) {
  const s = read(idx.rel);
  const en = idx.lang === "en-US";
  assert.equal(fs.existsSync(path.join(site, idx.rel)), true, `${idx.rel}: Notes index is missing`);
  assert.ok(s.includes(`<title>${idx.title}</title>`), `${idx.rel}: title`);
  assert.ok(s.includes(`<link rel="canonical" href="${idx.canonical}">`), `${idx.rel}: canonical`);
  assert.ok(s.includes(`<link rel="alternate" hreflang="ru" href="${idx.ru}">`), `${idx.rel}: ru hreflang`);
  assert.ok(s.includes(`<link rel="alternate" hreflang="en" href="${idx.en}">`), `${idx.rel}: en hreflang`);
  assert.ok(s.includes(`<link rel="alternate" hreflang="x-default" href="${idx.en}">`), `${idx.rel}: x-default hreflang`);
  assert.ok(s.includes(`<meta property="og:type" content="website">`), `${idx.rel}: og:type`);
  assert.ok(s.includes(`<meta property="og:url" content="${idx.canonical}">`), `${idx.rel}: og:url`);
  assert.ok(s.includes(`<meta property="og:image" content="${idx.image}">`), `${idx.rel}: og:image must be the general OG card`);
  assert.ok(s.includes(`<meta name="twitter:image" content="${idx.image}">`), `${idx.rel}: twitter:image must be the general OG card`);
  assert.ok(s.includes(`<link rel="alternate" type="application/rss+xml" title="Diagnorium — ${en ? "news archive" : "архив новостей"}" href="${idx.rss}">`), `${idx.rel}: RSS link`);
  assert.ok(s.includes(`<h1>${en ? "Notes" : "Заметки"}</h1>`), `${idx.rel}: H1`);
  const desc = s.match(/<meta name="description" content="([^"]+)">/)?.[1] || "";
  const ld = JSON.parse(s.match(/<script type="application\/ld\+json">([\s\S]*?)<\/script>/)[1]);
  const graph = ld["@graph"];
  const collection = graph.find((x) => x["@type"] === "CollectionPage");
  assert.ok(collection, `${idx.rel}: CollectionPage JSON-LD missing`);
  assert.equal(collection.url, idx.canonical, `${idx.rel}: CollectionPage url`);
  assert.equal(collection.name, idx.title, `${idx.rel}: CollectionPage name`);
  assert.equal(collection.inLanguage, idx.lang, `${idx.rel}: CollectionPage inLanguage`);
  assert.equal(collection.description, desc, `${idx.rel}: CollectionPage description`);
  const list = graph.find((x) => x["@type"] === "ItemList");
  assert.ok(list, `${idx.rel}: ItemList JSON-LD missing`);
  const expectedCount = notesData.guides.length + newsData.posts.length + existingNotePages(en ? "en" : "ru").length;
  assert.equal(list.itemListElement.length, expectedCount, `${idx.rel}: ItemList item count`);
  assert.deepEqual(list.itemListElement.map((x) => x.position), list.itemListElement.map((_, i) => i + 1), `${idx.rel}: ItemList positions`);
  const urls = list.itemListElement.map((x) => x.url);
  const origin = en ? "https://diagnorium.com" : "https://diagnorium.ru";
  for (const g of notesData.guides) {
    assert.ok(urls.includes(`${origin}${en ? g.url_en : g.url_ru}`), `${idx.rel}: guide ${g.slug} is missing from ItemList`);
  }
  for (const post of newsData.posts) {
    assert.ok(urls.includes(`${origin}${en ? "/en" : ""}/news/${post.slug}/`), `${idx.rel}: archived story ${post.slug} is missing from ItemList`);
  }
  for (const note of existingNotePages(en ? "en" : "ru")) {
    assert.ok(urls.includes(`${idx.notePrefix}${note.slug}/`), `${idx.rel}: note ${note.slug} is missing from ItemList`);
  }
  const crumbs = graph.find((x) => x["@type"] === "BreadcrumbList");
  assert.ok(crumbs, `${idx.rel}: BreadcrumbList missing`);
  assert.deepEqual(crumbs.itemListElement.map((x) => [x.name, x.item]), [[en ? "Home" : "Главная", idx.home], [en ? "Notes" : "Заметки", idx.canonical]], `${idx.rel}: breadcrumbs`);
  const nav = (s.match(/<nav class="top-nav"[\s\S]*?<\/nav>/) || [""])[0];
  assert.ok(nav.includes(en ? '<a href="/en/notes/" aria-current="page">Notes</a>' : '<a href="/notes/" aria-current="page">Заметки</a>'), `${idx.rel}: Notes nav link must be current`);
  assert.ok(!nav.includes('href="/en/news/"') && !nav.includes('href="/en/guides/"') && !nav.includes('href="/news/"') && !nav.includes('href="/guides/"'), `${idx.rel}: old News/Guides nav links are back`);
}

// Authored note pages: canonical, Article JSON-LD, Notes collection and breadcrumbs.
for (const lang of ["ru", "en"]) {
  const en = lang === "en";
  for (const note of existingNotePages(lang)) {
    const rel = en ? `en/notes/${note.slug}/index.html` : `notes/${note.slug}/index.html`;
    const s = read(rel);
    const title = en ? note.title_en : note.title_ru;
    const description = en ? note.desc_en : note.desc_ru;
    const updated = note.updated_at || note.date;
    const canonical = `https://diagnorium.${en ? "com/en" : "ru"}/notes/${note.slug}/`;
    const ruUrl = `https://diagnorium.ru/notes/${note.slug}/`;
    const enUrl = `https://diagnorium.com/en/notes/${note.slug}/`;
    assert.ok(s.includes(`<title>${title.replaceAll("&", "&amp;").replaceAll("<", "&lt;")} — Diagnorium</title>`), `${rel}: title`);
    assert.ok(s.includes(`<link rel="canonical" href="${canonical}">`), `${rel}: canonical`);
    if (fs.existsSync(path.join(site, "notes", note.slug, "index.html"))) assert.ok(s.includes(`<link rel="alternate" hreflang="ru" href="${ruUrl}">`), `${rel}: ru hreflang`);
    if (fs.existsSync(path.join(site, "en", "notes", note.slug, "index.html"))) assert.ok(s.includes(`<link rel="alternate" hreflang="en" href="${enUrl}">`), `${rel}: en hreflang`);
    assert.ok(s.includes(`<link rel="alternate" hreflang="x-default" href="${fs.existsSync(path.join(site, "en", "notes", note.slug, "index.html")) ? enUrl : ruUrl}">`), `${rel}: x-default hreflang`);
    assert.ok(s.includes(`<meta property="og:image" content="${en ? "https://diagnorium.com/og-image-en.png" : "https://diagnorium.ru/og-image-ru.png"}">`), `${rel}: og:image must be the general OG card`);
    const ld = JSON.parse(s.match(/<script type="application\/ld\+json">([\s\S]*?)<\/script>/)[1]);
    const graph = ld["@graph"];
    const article = graph.find((x) => x["@type"] === "Article");
    assert.ok(article, `${rel}: Article JSON-LD missing`);
    assert.equal(article.headline, title, `${rel}: Article headline`);
    assert.equal(article.description, description, `${rel}: Article description`);
    assert.equal(article.url, canonical, `${rel}: Article url`);
    assert.equal(article.inLanguage, en ? "en-US" : "ru-RU", `${rel}: Article inLanguage`);
    assert.equal(article.datePublished, `${note.date}T10:00:00+03:00`, `${rel}: datePublished`);
    assert.equal(article.dateModified, `${updated}T10:00:00+03:00`, `${rel}: dateModified`);
    assert.equal(article.articleSection, en ? note.tag_en : note.tag_ru, `${rel}: articleSection`);
    assert.equal(article.isPartOf?.["@id"], en ? "https://diagnorium.com/en/notes/" : "https://diagnorium.ru/notes/", `${rel}: isPartOf must point at Notes`);
    assert.equal(article.mainEntityOfPage?.["@id"], canonical, `${rel}: mainEntityOfPage`);
    const crumbs = graph.find((x) => x["@type"] === "BreadcrumbList");
    assert.ok(crumbs, `${rel}: BreadcrumbList missing`);
    assert.deepEqual(crumbs.itemListElement.map((x) => x.name), [en ? "Home" : "Главная", en ? "Notes" : "Заметки", title], `${rel}: breadcrumb names`);
    assert.equal(crumbs.itemListElement[1].item, en ? "https://diagnorium.com/en/notes/" : "https://diagnorium.ru/notes/", `${rel}: breadcrumb Notes URL`);
    assert.ok(s.includes(`<h1 id="note-title">${title.replaceAll("&", "&amp;").replaceAll("<", "&lt;")}</h1>`), `${rel}: H1`);
    assert.ok(!s.includes('href="/en/guides/"') && !s.includes('href="/guides/"'), `${rel}: old Guides index link is back`);
  }
}

// Sitemaps and llms.txt: Notes index, authored note pages, no retired section indexes.
const notePagesRu = existingNotePages("ru");
const notePagesEn = existingNotePages("en");
for (const [file, loc, prefix, notes] of [
  ["sitemap.xml", "https://diagnorium.ru/notes/", "https://diagnorium.ru/notes/", notePagesRu],
  ["sitemap-en.xml", "https://diagnorium.com/en/notes/", "https://diagnorium.com/en/notes/", notePagesEn],
]) {
  const s = read(file);
  const at = s.indexOf(`<loc>${loc}</loc>`);
  assert.ok(at >= 0, `${file}: Notes index URL missing`);
  const chunk = s.slice(at, s.indexOf("</url>", at) + 6);
  assert.ok(chunk.includes(`<lastmod>${newsData.posts[0].date}</lastmod>`), `${file}: Notes index lastmod must match the newest story`);
  assert.doesNotMatch(s, /<loc>https:\/\/(?:diagnorium\.ru\/(?:news|guides)\/|diagnorium\.com\/en\/(?:news|guides)\/)<\/loc>/, `${file}: retired News/Guides index URL is back`);
  assert.ok(s.includes("<!-- notes:pages:start -->") && s.includes("<!-- notes:pages:end -->"), `${file}: notes:pages sitemap block missing`);
  for (const note of notes) {
    const own = `${prefix}${note.slug}/`;
    const a = s.indexOf(`<loc>${own}</loc>`);
    assert.ok(a >= 0, `${file}: note page ${own} missing from sitemap`);
    const noteChunk = s.slice(a, s.indexOf("</url>", a) + 6);
    assert.ok(noteChunk.includes(`<lastmod>${note.updated_at || note.date}</lastmod>`), `${file}: lastmod for ${note.slug}`);
    assert.ok(noteChunk.includes('hreflang="x-default"'), `${file}: x-default for ${note.slug}`);
  }
}
const llmsNotes = read("llms.txt");
assert.ok(llmsNotes.includes("https://diagnorium.ru/notes/"), "llms.txt: RU Notes index missing");
assert.ok(llmsNotes.includes("https://diagnorium.com/en/notes/"), "llms.txt: EN Notes index missing");
assert.ok(llmsNotes.includes("Notes (RU): https://diagnorium.ru/notes/"), "llms.txt: Notes (RU) section missing");
assert.ok(llmsNotes.includes("Notes (EN): https://diagnorium.com/en/notes/"), "llms.txt: Notes (EN) section missing");
assert.ok(llmsNotes.includes("Archived news stories"), "llms.txt: archived news stories section missing");
assert.ok(llmsNotes.includes("News archive"), "llms.txt: news archive section missing");
for (const note of notePagesRu) assert.ok(llmsNotes.includes(`https://diagnorium.ru/notes/${note.slug}/`), `llms.txt: RU note ${note.slug} missing`);
for (const note of notePagesEn) assert.ok(llmsNotes.includes(`https://diagnorium.com/en/notes/${note.slug}/`), `llms.txt: EN note ${note.slug} missing`);

// --- Release 1.8.0 note: data, both languages, sitemaps and llms.txt --------
// The generic loops above only visit note pages that already exist, so the new
// note is pinned explicitly: a missing body/page/sitemap entry cannot slip by.
const releaseNoteSlug = "2026-12-30-diagnorium-1-8-0";
assert.equal(notesData.notes.length, 4, "expected 4 authored notes (1.8.0, 1.7.3, 1.7.2 and the Habr copy)");
const releaseNote = notesData.notes.find((note) => note.slug === releaseNoteSlug);
assert.ok(releaseNote, `notes.json: release note ${releaseNoteSlug} is missing`);
assert.equal(releaseNote.kind, "release", "1.8.0 note kind must be release");
assert.equal(releaseNote.date, "2026-12-30", "1.8.0 note date");
assert.equal(releaseNote.updated_at, "2026-12-30", "1.8.0 note updated_at");
assert.match(releaseNote.title_ru, /^Diagnorium 1\.8\.0:/, "1.8.0 note RU title");
assert.match(releaseNote.title_en, /^Diagnorium 1\.8\.0:/, "1.8.0 note EN title");
for (const lang of ["ru", "en"]) {
  const body = lang === "en" ? releaseNote.body_en : releaseNote.body_ru;
  assert.ok(body && fs.existsSync(path.join(site, "notes", body)), `1.8.0 note ${lang} body is missing (run node scripts/build-notes.mjs)`);
  const pageRel = lang === "en" ? `en/notes/${releaseNoteSlug}/index.html` : `notes/${releaseNoteSlug}/index.html`;
  assert.ok(fs.existsSync(path.join(site, pageRel)), `${pageRel}: 1.8.0 note page is missing (run node scripts/build-notes.mjs)`);
  const escapedTitle = releaseNote[`title_${lang}`].replaceAll("&", "&amp;").replaceAll("<", "&lt;");
  assert.ok(read(pageRel).includes(escapedTitle), `${pageRel}: 1.8.0 note title is missing`);
}
for (const [file, own, other] of [
  ["sitemap.xml", `https://diagnorium.ru/notes/${releaseNoteSlug}/`, `https://diagnorium.com/en/notes/${releaseNoteSlug}/`],
  ["sitemap-en.xml", `https://diagnorium.com/en/notes/${releaseNoteSlug}/`, `https://diagnorium.ru/notes/${releaseNoteSlug}/`],
]) {
  const s = read(file);
  const at = s.indexOf(`<loc>${own}</loc>`);
  assert.ok(at >= 0, `${file}: 1.8.0 note page is missing`);
  const chunk = s.slice(at, s.indexOf("</url>", at) + 6);
  assert.ok(chunk.includes("<lastmod>2026-12-30</lastmod>"), `${file}: 1.8.0 note lastmod must be 2026-12-30`);
  assert.ok(chunk.includes(`hreflang="ru" href="https://diagnorium.ru/notes/${releaseNoteSlug}/"`), `${file}: 1.8.0 note ru alternate is missing`);
  assert.ok(chunk.includes(`hreflang="en" href="https://diagnorium.com/en/notes/${releaseNoteSlug}/"`), `${file}: 1.8.0 note en alternate is missing`);
  assert.ok(chunk.includes(`hreflang="x-default" href="https://diagnorium.com/en/notes/${releaseNoteSlug}/"`), `${file}: 1.8.0 note x-default is missing`);
  assert.ok(chunk.includes(other), `${file}: 1.8.0 note other-language link is missing`);
}
assert.ok(read("llms.txt").includes(`https://diagnorium.ru/notes/${releaseNoteSlug}/`), "llms.txt: RU 1.8.0 note is missing");
assert.ok(read("llms.txt").includes(`https://diagnorium.com/en/notes/${releaseNoteSlug}/`), "llms.txt: EN 1.8.0 note is missing");
// The 1.7.2 note stays historical: same slug, kind, date and title.
const previousNote = notesData.notes.find((note) => note.slug === "2026-12-29-diagnorium-1-7-2");
assert.ok(previousNote && previousNote.kind === "release" && previousNote.date === "2026-12-29", "1.7.2 release note must remain in notes.json as historical");
assert.equal(previousNote.title_ru, "Diagnorium 1.7.2: убран раздел «Термины простыми словами»", "1.7.2 note RU title must stay unchanged");
for (const file of ["sitemap.xml", "sitemap-en.xml"]) {
  assert.ok(read(file).includes(`2026-12-29-diagnorium-1-7-2/`), `${file}: historical 1.7.2 note is missing`);
}

console.log("SEO metadata, structured data, sitemaps, robots and IndexNow key: OK");
