#!/usr/bin/env node
// Build the Diagnorium news section from landing/diagnorium/news/posts.json.
// The page is plain static HTML; no client-side data loading, no external JS.
import fs from "node:fs";
import path from "node:path";
import crypto from "node:crypto";
import { fileURLToPath } from "node:url";

const here = path.dirname(fileURLToPath(import.meta.url));
export const repo = path.resolve(here, "..", "..");
export const site = path.join(repo, "landing", "diagnorium");
export const newsDir = path.join(site, "news");
const postsPath = path.join(newsDir, "posts.json");
const styleVersion = crypto.createHash("sha256").update(fs.readFileSync(path.join(site, "style.css"))).digest("hex").slice(0, 12);

const RU_MONTHS = ["января", "февраля", "марта", "апреля", "мая", "июня", "июля", "августа", "сентября", "октября", "ноября", "декабря"];
const EN_MONTHS = ["January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"];

export function escapeHtml(value) {
  return String(value)
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;")
    .replaceAll("'", "&#39;");
}

function escapeXml(value) {
  return String(value)
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;")
    .replaceAll("'", "&apos;");
}

function formatDate(date, lang) {
  const [y, m, d] = date.split("-").map(Number);
  if (!y || !m || !d) return date;
  if (lang === "en") return `${EN_MONTHS[m - 1]} ${d}, ${y}`;
  return `${d} ${RU_MONTHS[m - 1]} ${y}`;
}

export function loadPosts() {
  const raw = JSON.parse(fs.readFileSync(postsPath, "utf8"));
  if (!raw || !Array.isArray(raw.posts)) throw new Error("news/posts.json: posts[] is missing");
  return raw;
}

function validatePost(post) {
  if (!/^\d{4}-\d{2}-\d{2}$/.test(post?.date || "")) throw new Error("post: invalid date");
  for (const lang of ["ru", "en"]) {
    const v = post[lang];
    if (!v || typeof v.title !== "string" || !v.title.trim()) throw new Error(`${post.date}/${lang}: title missing`);
    if (!Array.isArray(v.items) || v.items.length < 1 || v.items.length > 3) throw new Error(`${post.date}/${lang}: expected 1–3 items`);
    for (const [i, item] of v.items.entries()) {
      if (!item.title || !item.text) throw new Error(`${post.date}/${lang}/item ${i + 1}: title/text missing`);
      if (!Array.isArray(item.sources) || item.sources.length < 1) throw new Error(`${post.date}/${lang}/item ${i + 1}: sources missing`);
      for (const s of item.sources) {
        if (!s.label || !/^https:\/\//.test(s.url || "")) throw new Error(`${post.date}/${lang}/item ${i + 1}: source must be https with label`);
      }
    }
  }
  return post;
}

function pageHead(lang, posts) {
  const en = lang === "en";
  const url = en ? "https://diagnorium.com/en/news/" : "https://diagnorium.ru/news/";
  const title = en ? "News — Diagnorium" : "Новости — Diagnorium";
  const description = en
    ? "Short Diagnorium news about Windows performance, moving to Linux and open-source Rust rewrites of paid Windows software — with primary sources."
    : "Короткие новости Diagnorium: ускорение Windows, переезд на Linux и открытые переписывания платных программ на Rust — со ссылками на первоисточники.";
  const image = en ? "https://diagnorium.com/og-image-en.png" : "https://diagnorium.ru/og-image-ru.png";
  return `<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>${title}</title>
<meta name="description" content="${escapeHtml(description)}">
<meta name="theme-color" content="#f7f4ea">
<meta name="application-name" content="Diagnorium">
<link rel="canonical" href="${url}">
<meta property="og:title" content="${escapeHtml(title)}">
<meta property="og:description" content="${escapeHtml(description)}">
<meta property="og:site_name" content="Diagnorium">
<meta property="og:type" content="website">
<meta property="og:url" content="${url}">
<meta property="og:locale" content="${en ? "en_US" : "ru_RU"}">
<meta property="og:image" content="${image}">
<meta name="twitter:card" content="summary_large_image">
<meta name="twitter:title" content="${escapeHtml(title)}">
<meta name="twitter:description" content="${escapeHtml(description)}">
<meta name="twitter:image" content="${image}">
<link rel="icon" href="/favicon.ico" sizes="any">
<link rel="icon" type="image/png" sizes="32x32" href="/assets/logo-32.png">
<link rel="icon" type="image/svg+xml" sizes="any" href="/assets/logo.svg">
<link rel="apple-touch-icon" sizes="180x180" href="/assets/apple-touch-icon.png">
<link rel="manifest" href="/site.webmanifest">
<link rel="stylesheet" href="/style.css?v=${styleVersion}">
<style>
  .news-hero{padding:44px 0 24px;max-width:840px}
  .news-hero h1{font-size:clamp(38px,4.5vw,60px);margin:16px 0 14px}
  .news-hero .lead{font-size:18px;max-width:720px}
  .news-meta{font-family:var(--mono);font-size:11.5px;color:var(--dim);margin:16px 0 0}
  .news-feed{display:flex;flex-direction:column;gap:34px;margin-top:22px}
  .news-post{border-top:2px solid var(--text);padding-top:16px;max-width:880px}
  .news-post-head{display:flex;justify-content:space-between;gap:16px;flex-wrap:wrap;align-items:baseline}
  .news-date{font-family:var(--mono);font-size:12px;letter-spacing:.04em;text-transform:uppercase;color:var(--muted)}
  .news-post h2{font-family:var(--serif);font-size:clamp(28px,3vw,40px);line-height:1.15;letter-spacing:-.015em;margin:7px 0 10px}
  .news-post-lead{font-size:17px;color:var(--ink-soft);max-width:760px;margin:0}
  .news-item{border-top:1px solid var(--line);margin-top:20px;padding-top:15px}
  .news-tag{font-family:var(--mono);font-size:10.5px;letter-spacing:.07em;text-transform:uppercase;color:var(--accent);margin:0 0 4px}
  .news-item h3{font-size:22px;line-height:1.25;letter-spacing:-.01em;margin:0 0 8px}
  .news-item p{font-size:15.5px;line-height:1.62;max-width:800px;margin:0 0 10px}
  .news-sources{font-family:var(--mono);font-size:11.5px;color:var(--dim);line-height:1.7;overflow-wrap:anywhere}
  .news-sources a{overflow-wrap:anywhere}
  .news-empty{border:1px dashed var(--line);border-radius:8px;padding:18px;color:var(--muted)}
  .news-note{max-width:760px;margin:28px 0 0;font-size:12.5px;color:var(--dim)}
  @media(max-width:700px){.news-hero{padding-top:30px}.news-item h3{font-size:20px}}
</style>
<script type="application/ld+json">${JSON.stringify({
    "@context": "https://schema.org",
    "@type": "CollectionPage",
    name: title,
    url,
    description,
    inLanguage: en ? "en-US" : "ru-RU",
    isPartOf: { "@type": "WebSite", url: en ? "https://diagnorium.com/en/" : "https://diagnorium.ru/", name: "Diagnorium" },
  })}</script>
<link rel="alternate" hreflang="ru" href="https://diagnorium.ru/news/">
<link rel="alternate" hreflang="en" href="https://diagnorium.com/en/news/">
<link rel="alternate" hreflang="x-default" href="https://diagnorium.com/en/news/">
<link rel="alternate" type="application/rss+xml" title="Diagnorium — ${en ? "News" : "Новости"}" href="${en ? "/en/news/rss.xml" : "/news/rss.xml"}">
<script src="/assets/metrica.js" defer></script>`;
}

function nav(lang) {
  const en = lang === "en";
  const home = en ? "/en/" : "/";
  return `<header class="top">
    <a class="brand" href="${home}" aria-label="Diagnorium — ${en ? "home" : "на главную"}">
      <img class="brand-mark" src="/assets/logo.svg" width="36" height="36" alt=""><span>Diagnorium</span>
    </a>
    <nav class="top-nav" aria-label="${en ? "Navigation" : "Навигация"}">
      <a href="${home}#how">${en ? "How it works" : "Как это работает"}</a>
      <a href="${en ? "/en/news/" : "/news/"}" aria-current="page">${en ? "News" : "Новости"}</a>
      <a href="${en ? "/en/report/?demo=1" : "/report/?demo=1"}">${en ? "Example report" : "Пример отчёта"}</a>
      <a href="${en ? "/en/beyond-windows/" : "/beyond-windows/"}">${en ? "Life after Windows" : "Жизнь после Windows"}</a>
      <a href="https://github.com/martiyanov/diagnorium-go" target="_blank" rel="noopener">${en ? "Open source" : "Открытый код"}</a>
      <a href="https://t.me/diagnorium" target="_blank" rel="noopener">${en ? "Telegram channel" : "Telegram-канал"}</a>
      <details class="lang-switch"><summary aria-label="${en ? "Language" : "Язык"}">${en ? "EN" : "RU"}</summary><ul class="lang-list"><li><a href="https://diagnorium.ru/news/" hreflang="ru" lang="ru"${en ? "" : ' aria-current="page"'}>Русский</a></li><li><a href="https://diagnorium.com/en/news/" hreflang="en" lang="en"${en ? ' aria-current="page"' : ""}>English</a></li></ul></details>
    </nav>
  </header>`;
}

function footer(lang) {
  const en = lang === "en";
  return `<footer class="footer">
    <div class="footer-main">
      <span>© 2026 · ${en ? "Stepan Martyanov" : "Степан Мартьянов"} · Diagnorium</span>
      <nav class="footer-links" aria-label="${en ? "Footer links" : "Ссылки в подвале"}">
        <a href="${en ? "/en/news/" : "/news/"}">${en ? "News" : "Новости"}</a>
        <a href="https://t.me/diagnorium" target="_blank" rel="noopener">${en ? "Telegram channel" : "Telegram-канал"}</a>
        <a href="${en ? "/en/beyond-windows/" : "/beyond-windows/"}">${en ? "Life after Windows" : "Жизнь после Windows"}</a>
        <a href="https://links.martiyanov.com/">${en ? "All projects" : "Все проекты"}</a>
      </nav>
    </div>
    <p class="footer-note">${en
      ? "News is an editorial digest. Each item links to its sources; project benchmarks are labelled as the authors’ claims."
      : "Новости — редакционный обзор. У каждого пункта есть ссылки на источники; бенчмарки проектов помечены как заявления авторов."}</p>
  </footer>`;
}

function renderItem(item, lang) {
  const en = lang === "en";
  const sources = item.sources
    .map((s) => `<a href="${escapeHtml(s.url)}" target="_blank" rel="noopener">${escapeHtml(s.label)}</a>`)
    .join(" · ");
  return `<div class="news-item">
        ${item.tag ? `<p class="news-tag">${escapeHtml(item.tag)}</p>` : ""}
        <h3>${escapeHtml(item.title)}</h3>
        <p>${escapeHtml(item.text)}</p>
        <p class="news-sources">${en ? "Sources" : "Источники"}: ${sources}</p>
      </div>`;
}

function renderPost(post, lang) {
  const en = lang === "en";
  const v = post[lang];
  const count = v.items.length;
  return `<article class="news-post" id="post-${post.date}" aria-labelledby="post-${post.date}-title">
      <div class="news-post-head">
        <time class="news-date" datetime="${post.date}">${formatDate(post.date, lang)}</time>
        <span class="news-meta">${en ? `${count} ${count === 1 ? "item" : "items"}` : `${count} ${count === 1 ? "новость" : "новости"}`}</span>
      </div>
      <h2 id="post-${post.date}-title">${escapeHtml(v.title)}</h2>
      <p class="news-post-lead">${escapeHtml(v.lead || "")}</p>
      ${v.items.map((i) => renderItem(i, lang)).join("\n      ")}
    </article>`;
}

export function renderPage(lang, posts) {
  const en = lang === "en";
  const sorted = [...posts].sort((a, b) => b.date.localeCompare(a.date));
  const feed = sorted.length
    ? sorted.map((p) => renderPost(p, lang)).join("\n    ")
    : `<p class="news-empty">${en ? "The first issue is coming soon." : "Первый выпуск скоро появится."}</p>`;
  const hero = en
    ? { kicker: "News · Diagnorium", title: 'What’s happening <em>around Windows</em>', lead: "Once a day — one or two fresh stories: how people speed up Windows, who moves to Linux, and which paid Windows programs are being rewritten in Rust. With primary sources and no press releases taken at face value.", meta: `Updated daily · 10:00 MSK · <a href="/en/news/rss.xml">RSS</a> · <a href="https://t.me/diagnorium" target="_blank" rel="noopener">Telegram channel</a>` }
    : { kicker: "Новости · Diagnorium", title: 'Что происходит <em>вокруг Windows</em>', lead: "Раз в день — одна-две свежие истории: как ускоряют Windows, кто переезжает на Linux и какие платные программы переписывают на Rust. Со ссылками на первоисточники и без пересказа пресс-релизов за истину.", meta: `Обновляется ежедневно · 10:00 МСК · <a href="/news/rss.xml">RSS</a> · <a href="https://t.me/diagnorium" target="_blank" rel="noopener">Telegram-канал</a>` };
  return `<!doctype html>
<html lang="${en ? "en" : "ru"}">
<head>
${pageHead(lang, posts)}
</head>
<body>
<div class="wrap">
  ${nav(lang)}
  <main>
    <section class="news-hero">
      <div class="pill"><span class="dot"></span> ${escapeHtml(hero.kicker)}</div>
      <h1>${hero.title}</h1>
      <p class="lead">${escapeHtml(hero.lead)}</p>
      <p class="news-meta">${hero.meta}</p>
    </section>
    <section class="news-feed" aria-label="${en ? "News issues" : "Выпуски новостей"}">
    ${feed}
    </section>
    <p class="news-note">${en
      ? "Selection and wording are Diagnorium’s editorial opinion. Benchmarks and performance claims belong to the projects named; check the linked sources before installing anything. An unsigned EXE that changes the Windows shell deserves a virtual machine first."
      : "Выбор тем и формулировки — редакционное мнение Diagnorium. Бенчмарки и заявления о скорости принадлежат названным проектам; перед установкой проверьте связанные источники. Неподписанный EXE, который меняет оболочку Windows, стоит сначала проверить в виртуальной машине."}</p>
  </main>
  ${footer(lang)}
</div>
</body>
</html>
`;
}

export function renderRss(lang, posts) {
  const en = lang === "en";
  const url = en ? "https://diagnorium.com/en/news/" : "https://diagnorium.ru/news/";
  const sorted = [...posts].sort((a, b) => b.date.localeCompare(a.date)).slice(0, 30);
  const items = sorted.map((p) => {
    const v = p[lang];
    const link = `${url}#post-${p.date}`;
    const desc = [v.lead, ...v.items.map((i) => i.title)].filter(Boolean).join(" ");
    const pub = new Date(`${p.date}T10:00:00+03:00`).toUTCString();
    return `    <item>
      <title>${escapeXml(`${p.date}: ${v.title}`)}</title>
      <link>${escapeXml(link)}</link>
      <guid isPermaLink="true">${escapeXml(link)}</guid>
      <pubDate>${escapeXml(pub)}</pubDate>
      <description>${escapeXml(desc)}</description>
    </item>`;
  }).join("\n");
  return `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0" xmlns:atom="http://www.w3.org/2005/Atom">
  <channel>
    <title>${escapeXml(en ? "Diagnorium — News" : "Diagnorium — Новости")}</title>
    <link>${url}</link>
    <atom:link href="${url}rss.xml" rel="self" type="application/rss+xml"/>
    <description>${escapeXml(en
      ? "Short news about Windows performance, Linux migration and open-source Rust rewrites of paid Windows software."
      : "Короткие новости об ускорении Windows, переезде на Linux и открытых переписываниях платных программ на Rust.")}</description>
    <language>${en ? "en-US" : "ru-RU"}</language>
    <lastBuildDate>${new Date(`${sorted[0]?.date || "2026-12-24"}T10:00:00+03:00`).toUTCString()}</lastBuildDate>
${items}
  </channel>
</rss>
`;
}

export function buildNews() {
  const raw = loadPosts();
  const posts = raw.posts.map(validatePost).sort((a, b) => b.date.localeCompare(a.date));
  fs.mkdirSync(path.join(site, "news"), { recursive: true });
  fs.mkdirSync(path.join(site, "en", "news"), { recursive: true });
  fs.writeFileSync(path.join(site, "news", "index.html"), renderPage("ru", posts));
  fs.writeFileSync(path.join(site, "en", "news", "index.html"), renderPage("en", posts));
  fs.writeFileSync(path.join(site, "news", "rss.xml"), renderRss("ru", posts));
  fs.writeFileSync(path.join(site, "en", "news", "rss.xml"), renderRss("en", posts));
  // Keep a machine-readable copy beside the pages for debugging and reuse.
  const publicPosts = { updated: posts[0]?.date || raw.updated || "", posts };
  fs.writeFileSync(path.join(site, "news", "posts.json"), JSON.stringify(publicPosts, null, 2) + "\n");
  fs.writeFileSync(postsPath, JSON.stringify(publicPosts, null, 2) + "\n");
  // Keep the news URL's <lastmod> in both sitemaps equal to the latest issue.
  for (const [file, loc] of [["sitemap.xml", "https://diagnorium.ru/news/"], ["sitemap-en.xml", "https://diagnorium.com/en/news/"]]) {
    const filePath = path.join(site, file);
    if (!fs.existsSync(filePath) || !publicPosts.updated) continue;
    const s = fs.readFileSync(filePath, "utf8");
    const at = s.indexOf(`<loc>${loc}</loc>`);
    if (at < 0) continue;
    const before = s.slice(0, at);
    const after = s.slice(at).replace(/<lastmod>[^<]*<\/lastmod>/, `<lastmod>${publicPosts.updated}</lastmod>`);
    fs.writeFileSync(filePath, before + after);
  }
  return { posts: posts.length, updated: publicPosts.updated };
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  const out = buildNews();
  console.log(`News built: ${out.posts} post(s), updated ${out.updated}`);
}
