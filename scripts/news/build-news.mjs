#!/usr/bin/env node
// Build the Diagnorium news section from landing/diagnorium/news/posts.json.
// Every issue gets a permanent page: /news/<slug>/ (RU) and /en/news/<slug>/ (EN).
// The pages are plain static HTML; no client-side data loading, no external JS.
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
const shareFile = path.join(site, "assets", "share.js");
const shareVersion = fs.existsSync(shareFile)
  ? crypto.createHash("sha256").update(fs.readFileSync(shareFile)).digest("hex").slice(0, 12)
  : "";

const RU_MONTHS = ["января", "февраля", "марта", "апреля", "мая", "июня", "июля", "августа", "сентября", "октября", "ноября", "декабря"];
const EN_MONTHS = ["January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"];
const SLUG_RE = /^[a-z0-9]+(?:-[a-z0-9]+)*$/;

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

function validatePost(post, seen = new Set()) {
  if (!/^\d{4}-\d{2}-\d{2}$/.test(post?.date || "")) throw new Error("post: invalid date");
  if (typeof post.slug !== "string" || !SLUG_RE.test(post.slug) || post.slug.length > 80) {
    throw new Error(`${post.date}: slug is missing or invalid (use a-z, 0-9 and hyphens, max 80 chars)`);
  }
  if (seen.has(post.slug)) throw new Error(`${post.date}: duplicate slug ${post.slug}`);
  seen.add(post.slug);
  for (const lang of ["ru", "en"]) {
    const v = post[lang];
    if (!v || typeof v.title !== "string" || !v.title.trim()) throw new Error(`${post.date}/${lang}: title missing`);
    if (!Array.isArray(v.items) || v.items.length < 1 || v.items.length > 3) throw new Error(`${post.date}/${lang}: expected 1–3 items`);
    if (v.description !== undefined) {
      if (typeof v.description !== "string" || /[<>]/.test(v.description) || v.description.trim().length < 80 || v.description.trim().length > 170) {
        throw new Error(`${post.date}/${lang}: description must be plain text, 80–170 chars`);
      }
    }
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

export function newsPath(lang) {
  return lang === "en" ? "/en/news/" : "/news/";
}
export function newsUrl(lang) {
  return lang === "en" ? "https://diagnorium.com/en/news/" : "https://diagnorium.ru/news/";
}
export function postPath(lang, post) {
  return `${newsPath(lang)}${post.slug}/`;
}
export function postUrl(lang, post) {
  return `${lang === "en" ? "https://diagnorium.com" : "https://diagnorium.ru"}${postPath(lang, post)}`;
}

function ogImage(lang) {
  return lang === "en" ? "https://diagnorium.com/og-image-en.png" : "https://diagnorium.ru/og-image-ru.png";
}

function clipText(value, max) {
  const s = String(value || "").replace(/\s+/g, " ").trim();
  if (s.length <= max) return s;
  const cut = s.slice(0, max - 1);
  const at = cut.lastIndexOf(" ");
  const base = at > max * 0.55 ? cut.slice(0, at) : cut;
  return `${base.replace(/[\s,;:—–-]+$/u, "")}…`;
}

export function metaDescription(post, lang) {
  const v = post[lang];
  if (typeof v.description === "string" && v.description.trim()) return v.description.trim();
  return clipText(v.lead || v.title, 158);
}

function editorialNote(lang) {
  return lang === "en"
    ? "Selection and wording are Diagnorium’s editorial opinion. Benchmarks and performance claims belong to the projects named; check the linked sources before installing anything. An unsigned EXE that changes the Windows shell deserves a virtual machine first."
    : "Выбор тем и формулировки — редакционное мнение Diagnorium. Бенчмарки и заявления о скорости принадлежат названным проектам; перед установкой проверьте связанные источники. Неподписанный EXE, который меняет оболочку Windows, стоит сначала проверить в виртуальной машине.";
}

const newsStyles = `  .news-hero{padding:44px 0 24px;max-width:840px}
  .news-hero h1{font-size:clamp(38px,4.5vw,60px);margin:16px 0 14px}
  .news-hero .lead{font-size:18px;max-width:720px}
  .news-meta{font-family:var(--mono);font-size:11.5px;color:var(--dim);margin:16px 0 0}
  .news-feed{display:flex;flex-direction:column;gap:34px;margin-top:22px}
  .news-post{border-top:2px solid var(--text);padding-top:16px;max-width:880px}
  .news-post-head{display:flex;justify-content:space-between;gap:16px;flex-wrap:wrap;align-items:baseline}
  .news-date{font-family:var(--mono);font-size:12px;letter-spacing:.04em;text-transform:uppercase;color:var(--muted)}
  .news-post h2{font-family:var(--serif);font-size:clamp(28px,3vw,40px);line-height:1.15;letter-spacing:-.015em;margin:7px 0 10px}
  .news-post h2 a{color:inherit;text-decoration:none}
  .news-post h2 a:hover,.news-post h2 a:focus-visible{text-decoration:underline;text-decoration-thickness:2px}
  .news-post-lead{font-size:17px;color:var(--ink-soft);max-width:760px;margin:0}
  .news-card-foot{margin:14px 0 0}
  .news-read{font-family:var(--mono);font-size:12px;letter-spacing:.03em;text-decoration:none;border-bottom:1px solid var(--accent);padding-bottom:2px}
  .news-read:hover,.news-read:focus-visible{border-bottom-width:2px}
  .news-item{border-top:1px solid var(--line);margin-top:20px;padding-top:15px}
  .news-tag{font-family:var(--mono);font-size:10.5px;letter-spacing:.07em;text-transform:uppercase;color:var(--accent);margin:0 0 4px}
  .news-item h2,.news-item h3{font-size:22px;line-height:1.25;letter-spacing:-.01em;margin:0 0 8px}
  .news-item p{font-size:15.5px;line-height:1.62;max-width:800px;margin:0 0 10px}
  .news-sources{font-family:var(--mono);font-size:11.5px;color:var(--dim);line-height:1.7;overflow-wrap:anywhere}
  .news-sources a{overflow-wrap:anywhere}
  .news-empty{border:1px dashed var(--line);border-radius:8px;padding:18px;color:var(--muted)}
  .news-note{max-width:760px;margin:28px 0 0;font-size:12.5px;color:var(--dim)}
  .news-back{font-family:var(--mono);font-size:11.5px;letter-spacing:.03em;margin:0 0 18px}
  .news-article{max-width:880px;padding:34px 0 8px}
  .news-article h1{font-size:clamp(34px,4.2vw,54px);line-height:1.08;letter-spacing:-.03em;margin:12px 0 14px}
  .news-article .lead{font-size:19px;max-width:760px}
  .news-article-meta{display:flex;gap:10px;align-items:baseline;flex-wrap:wrap;margin:14px 0 0}
  .news-article-meta .news-meta{margin:0}
  .news-article .news-item h2{font-size:clamp(24px,2.5vw,30px);line-height:1.18;letter-spacing:-.015em;margin:0 0 10px}
  .news-share{display:flex;flex-wrap:wrap;align-items:center;gap:8px 14px;margin:20px 0 0;font-family:var(--mono);font-size:11.5px;color:var(--muted)}
  .news-share-label{text-transform:uppercase;letter-spacing:.06em}
  .news-share a{text-decoration:none;border-bottom:1px solid var(--accent);padding-bottom:2px}
  .news-share button{background:transparent;border:1px solid var(--line);border-radius:var(--radius);padding:4px 10px;color:var(--accent);font:inherit;letter-spacing:inherit;cursor:pointer}
  .news-share button:hover,.news-share button:focus-visible{border-color:var(--text)}
  .news-share-status{color:var(--muted)}
  .news-article-foot{border-top:2px solid var(--text);margin-top:32px;padding-top:16px}
  .news-related{display:flex;flex-wrap:wrap;gap:10px 24px;margin:18px 0 0;font-family:var(--mono);font-size:11.5px;line-height:1.6}
  .news-materials{border-top:2px solid var(--text);margin-top:34px;padding-top:16px;max-width:880px}
  .news-materials h2{font-size:clamp(24px,2.4vw,30px);line-height:1.15;letter-spacing:-.02em;margin:0 0 6px}
  .news-materials .news-materials-lead{font-size:14px;color:var(--muted);margin:0 0 16px}
  .news-materials ul{list-style:none;padding:0;margin:0;display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:12px 24px}
  .news-materials li{border-top:1px solid var(--line);padding-top:10px}
  .news-materials a{font-weight:650}
  .news-materials p{font-size:13.5px;line-height:1.5;margin:4px 0 0;color:var(--muted)}
  @media(max-width:700px){.news-hero{padding-top:30px}.news-item h2,.news-item h3{font-size:20px}.news-materials ul{grid-template-columns:1fr}}`;

function indexLd(lang, posts) {
  const en = lang === "en";
  const title = en ? "News — Diagnorium" : "Новости — Diagnorium";
  const description = en
    ? "Short Diagnorium news about Windows performance, moving to Linux and open-source Rust rewrites of paid Windows software — with primary sources."
    : "Короткие новости Diagnorium: ускорение Windows, переезд на Linux и открытые переписывания платных программ на Rust — со ссылками на первоисточники.";
  return {
    "@context": "https://schema.org",
    "@type": "CollectionPage",
    name: title,
    url: newsUrl(lang),
    description,
    inLanguage: en ? "en-US" : "ru-RU",
    isPartOf: { "@type": "WebSite", url: en ? "https://diagnorium.com/en/" : "https://diagnorium.ru/", name: "Diagnorium" },
    hasPart: posts.map((p) => ({
      "@type": "NewsArticle",
      headline: p[lang].title,
      url: postUrl(lang, p),
      datePublished: `${p.date}T10:00:00+03:00`,
    })),
  };
}

function articleLd(lang, post) {
  const en = lang === "en";
  const url = postUrl(lang, post);
  const home = en ? "https://diagnorium.com/en/" : "https://diagnorium.ru/";
  return {
    "@context": "https://schema.org",
    "@graph": [
      {
        "@type": "NewsArticle",
        "@id": `${url}#article`,
        headline: post[lang].title,
        description: metaDescription(post, lang),
        url,
        mainEntityOfPage: { "@type": "WebPage", "@id": url },
        inLanguage: en ? "en-US" : "ru-RU",
        datePublished: `${post.date}T10:00:00+03:00`,
        dateModified: `${post.date}T10:00:00+03:00`,
        image: [ogImage(lang)],
        author: { "@type": "Organization", name: "Diagnorium", url: home },
        publisher: {
          "@type": "Organization",
          "@id": "https://diagnorium.ru/#organization",
          name: "Diagnorium",
          logo: { "@type": "ImageObject", url: "https://diagnorium.ru/assets/logo-512.png", width: 512, height: 512 },
        },
        isPartOf: { "@type": "CollectionPage", "@id": newsUrl(lang), name: en ? "News — Diagnorium" : "Новости — Diagnorium" },
      },
      {
        "@type": "BreadcrumbList",
        "@id": `${url}#breadcrumbs`,
        itemListElement: [
          { "@type": "ListItem", position: 1, name: en ? "Home" : "Главная", item: home },
          { "@type": "ListItem", position: 2, name: en ? "News" : "Новости", item: newsUrl(lang) },
          { "@type": "ListItem", position: 3, name: post[lang].title, item: url },
        ],
      },
    ],
  };
}

function pageHead(lang, posts) {
  const en = lang === "en";
  const url = newsUrl(lang);
  const title = en ? "News — Diagnorium" : "Новости — Diagnorium";
  const description = en
    ? "Short Diagnorium news about Windows performance, moving to Linux and open-source Rust rewrites of paid Windows software — with primary sources."
    : "Короткие новости Diagnorium: ускорение Windows, переезд на Linux и открытые переписывания платных программ на Rust — со ссылками на первоисточники.";
  const image = ogImage(lang);
  return `<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>${title}</title>
<meta name="description" content="${escapeHtml(description)}">
<meta name="robots" content="index, follow, max-image-preview:large">
<meta name="theme-color" content="#f2f5ef">
<meta name="application-name" content="Diagnorium">
<link rel="canonical" href="${url}">
<meta property="og:title" content="${escapeHtml(title)}">
<meta property="og:description" content="${escapeHtml(description)}">
<meta property="og:site_name" content="Diagnorium">
<meta property="og:type" content="website">
<meta property="og:url" content="${url}">
<meta property="og:locale" content="${en ? "en_US" : "ru_RU"}">
<meta property="og:image" content="${image}">
<meta property="og:image:type" content="image/png">
<meta property="og:image:width" content="1200">
<meta property="og:image:height" content="630">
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
${newsStyles}
</style>
<script type="application/ld+json">${JSON.stringify(indexLd(lang, posts))}</script>
<link rel="alternate" hreflang="ru" href="https://diagnorium.ru/news/">
<link rel="alternate" hreflang="en" href="https://diagnorium.com/en/news/">
<link rel="alternate" hreflang="x-default" href="https://diagnorium.com/en/news/">
<link rel="alternate" type="application/rss+xml" title="Diagnorium — ${en ? "News" : "Новости"}" href="${newsPath(lang)}rss.xml">
<script src="/assets/metrica.js" defer></script>`;
}

function articleHead(lang, post) {
  const en = lang === "en";
  const url = postUrl(lang, post);
  const ruUrl = postUrl("ru", post);
  const enUrl = postUrl("en", post);
  const title = `${post[lang].title} — Diagnorium`;
  const description = metaDescription(post, lang);
  const image = ogImage(lang);
  return `<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>${escapeHtml(title)}</title>
<meta name="description" content="${escapeHtml(description)}">
<meta name="robots" content="index, follow, max-image-preview:large">
<meta name="theme-color" content="#f2f5ef">
<meta name="application-name" content="Diagnorium">
<link rel="canonical" href="${url}">
<meta property="og:title" content="${escapeHtml(title)}">
<meta property="og:description" content="${escapeHtml(description)}">
<meta property="og:site_name" content="Diagnorium">
<meta property="og:type" content="article">
<meta property="og:url" content="${url}">
<meta property="og:locale" content="${en ? "en_US" : "ru_RU"}">
<meta property="og:image" content="${image}">
<meta property="og:image:type" content="image/png">
<meta property="og:image:width" content="1200">
<meta property="og:image:height" content="630">
<meta property="article:published_time" content="${post.date}T10:00:00+03:00">
<meta property="article:section" content="${en ? "News" : "Новости"}">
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
${newsStyles}
</style>
<script type="application/ld+json">${JSON.stringify(articleLd(lang, post))}</script>
<link rel="alternate" hreflang="ru" href="${ruUrl}">
<link rel="alternate" hreflang="en" href="${enUrl}">
<link rel="alternate" hreflang="x-default" href="${enUrl}">
<link rel="alternate" type="application/rss+xml" title="Diagnorium — ${en ? "News" : "Новости"}" href="${newsPath(lang)}rss.xml">
<script src="/assets/metrica.js" defer></script>`;
}

function nav(lang, alternates) {
  const en = lang === "en";
  const home = en ? "/en/" : "/";
  const ruNews = alternates?.ru || "https://diagnorium.ru/news/";
  const enNews = alternates?.en || "https://diagnorium.com/en/news/";
  return `<header class="top">
    <a class="brand" href="${home}" aria-label="Diagnorium — ${en ? "home" : "на главную"}">
      <img class="brand-mark" src="/assets/logo.svg" width="36" height="36" alt=""><span>Diagnorium</span>
    </a>
    <nav class="top-nav" aria-label="${en ? "Navigation" : "Навигация"}">
      <a href="${home}#how">${en ? "How it works" : "Как это работает"}</a>
      <a href="${newsPath(lang)}" aria-current="page">${en ? "News" : "Новости"}</a>
      <a href="${en ? "/en/report/?demo=1" : "/report/?demo=1"}">${en ? "Example report" : "Пример отчёта"}</a>
      <a href="${en ? "/en/beyond-windows/" : "/beyond-windows/"}">${en ? "Life after Windows" : "Жизнь после Windows"}</a>
      <a href="https://github.com/martiyanov/diagnorium-go" target="_blank" rel="noopener">${en ? "Open source" : "Открытый код"}</a>
      <a href="https://t.me/diagnorium" target="_blank" rel="noopener">${en ? "Telegram channel" : "Telegram-канал"}</a>
      <details class="lang-switch"><summary aria-label="${en ? "Language" : "Язык"}">${en ? "EN" : "RU"}</summary><ul class="lang-list"><li><a href="${ruNews}" hreflang="ru" lang="ru"${en ? "" : ' aria-current="page"'}>Русский</a></li><li><a href="${enNews}" hreflang="en" lang="en"${en ? ' aria-current="page"' : ""}>English</a></li></ul></details>
    </nav>
  </header>`;
}

function footer(lang) {
  const en = lang === "en";
  return `<footer class="footer">
    <div class="footer-main">
      <span>© 2026 · ${en ? "Stepan Martyanov" : "Степан Мартьянов"} · Diagnorium</span>
      <nav class="footer-links" aria-label="${en ? "Footer links" : "Ссылки в подвале"}">
        <a href="${newsPath(lang)}">${en ? "News" : "Новости"}</a>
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

function metrikaPixel(lang) {
  const id = lang === "en" ? "115186892" : "115186874";
  return `<noscript><div class="metrika-pixel" aria-hidden="true"><img src="https://mc.yandex.ru/watch/${id}" alt="" width="1" height="1"></div></noscript>`;
}

function renderItem(item, lang, level = 3) {
  const en = lang === "en";
  const heading = `h${level}`;
  const sources = item.sources
    .map((s) => `<a href="${escapeHtml(s.url)}" target="_blank" rel="noopener">${escapeHtml(s.label)}</a>`)
    .join(" · ");
  return `<div class="news-item">
        ${item.tag ? `<p class="news-tag">${escapeHtml(item.tag)}</p>` : ""}
        <${heading}>${escapeHtml(item.title)}</${heading}>
        <p>${escapeHtml(item.text)}</p>
        <p class="news-sources">${en ? "Sources" : "Источники"}: ${sources}</p>
      </div>`;
}

function countLabel(count, lang) {
  if (lang === "en") return `${count} ${count === 1 ? "item" : "items"}`;
  return `${count} ${count === 1 ? "новость" : "новости"}`;
}

function renderCard(post, lang) {
  const en = lang === "en";
  const v = post[lang];
  const href = postPath(lang, post);
  return `<article class="news-post news-post-card" id="post-${post.date}" aria-labelledby="post-${post.date}-title">
      <div class="news-post-head">
        <time class="news-date" datetime="${post.date}">${formatDate(post.date, lang)}</time>
        <span class="news-meta">${countLabel(v.items.length, lang)}</span>
      </div>
      <h2 id="post-${post.date}-title"><a href="${href}">${escapeHtml(v.title)}</a></h2>
      <p class="news-post-lead">${escapeHtml(v.lead || "")}</p>
      <p class="news-card-foot"><a class="news-read" href="${href}">${en ? "Read the issue" : "Читать выпуск"} <span aria-hidden="true">→</span></a></p>
    </article>`;
}

function shareLinks(lang, post) {
  const url = postUrl(lang, post);
  const title = post[lang].title;
  const tg = `https://t.me/share/url?url=${encodeURIComponent(url)}&text=${encodeURIComponent(title)}`;
  const social = lang === "en"
    ? { label: "X", href: `https://twitter.com/intent/tweet?url=${encodeURIComponent(url)}&text=${encodeURIComponent(title)}` }
    : { label: "ВКонтакте", href: `https://vk.com/share.php?url=${encodeURIComponent(url)}&title=${encodeURIComponent(title)}` };
  return { tg, social };
}

function materials(lang, posts) {
  const en = lang === "en";
  const compare = posts.find((p) => /aida64/i.test(`${p.ru.title} ${p.en.title}`));
  const items = [
    {
      href: en ? "/en/#scope-title" : "/#scope-title",
      title: en ? "What Diagnorium checks" : "Что проверяет Diagnorium",
      text: en ? "Eight areas of the computer check and what stays out of scope." : "Восемь направлений проверки компьютера и что остаётся за рамками.",
    },
    {
      href: en ? "/en/report/?demo=1" : "/report/?demo=1",
      title: en ? "Example report" : "Пример отчёта",
      text: en ? "Open the demo report in a browser; the page is marked noindex." : "Открыть демонстрационный отчёт в браузере; страница закрыта от индексации.",
    },
    {
      href: en ? "/en/beyond-windows/" : "/beyond-windows/",
      title: en ? "Life after Windows" : "Жизнь после Windows",
      text: en ? "When repair is not enough and whether changing the system is worth it." : "Когда ремонта недостаточно и стоит ли менять систему.",
    },
  ];
  if (compare) {
    items.push({
      href: postPath(lang, compare),
      title: en ? "Diagnorium vs AIDA64" : "Чем Diagnorium отличается от AIDA64",
      text: en ? "A feature comparison as of 25 December 2026: different scenarios, not a replacement." : "Сравнение возможностей на 25.12.2026: разные сценарии, не замена.",
    });
  }
  items.push({
    href: "https://github.com/martiyanov/diagnorium-go",
    title: en ? "Source code" : "Исходный код",
    text: en ? "Source, tests and releases; Apache-2.0." : "Исходники, тесты и релизы; Apache-2.0.",
  });
  return `<section class="news-materials" id="news-materials" aria-labelledby="news-materials-title">
      <h2 id="news-materials-title">${en ? "Materials about Diagnorium" : "Материалы о Diagnorium"}</h2>
      <p class="news-materials-lead">${en ? "Permanent pages about what the tool does and does not do." : "Постоянные страницы о том, что инструмент делает и чего не делает."}</p>
      <ul>
        ${items.map((i) => `<li><a href="${escapeHtml(i.href)}"${i.href.startsWith("https://") ? ' target="_blank" rel="noopener"' : ""}>${escapeHtml(i.title)}</a><p>${escapeHtml(i.text)}</p></li>`).join("\n        ")}
      </ul>
    </section>`;
}

export function renderPage(lang, posts) {
  const en = lang === "en";
  const sorted = [...posts].sort((a, b) => b.date.localeCompare(a.date));
  const feed = sorted.length
    ? sorted.map((p) => renderCard(p, lang)).join("\n    ")
    : `<p class="news-empty">${en ? "The first issue is coming soon." : "Первый выпуск скоро появится."}</p>`;
  const hero = en
    ? { kicker: "News · Diagnorium", title: 'What’s happening <em>around Windows</em>', lead: "Once a day — one or two fresh stories: how people speed up Windows, who moves to Linux, and which paid Windows programs are being rewritten in Rust. With primary sources and no press releases taken at face value.", meta: `Updated daily · 10:00 MSK · <a href="/en/news/rss.xml">RSS</a> · <a href="https://t.me/diagnorium" target="_blank" rel="noopener">Telegram channel</a>` }
    : { kicker: "Новости · Diagnorium", title: 'Что происходит <em>вокруг Windows</em>', lead: "Раз в день — одна-две свежие истории: как ускоряют Windows, кто переезжает на Linux и какие платные программы переписывают на Rust. Со ссылками на первоисточники и без пересказа пресс-релизов за истину.", meta: `Обновляется ежедневно · 10:00 МСК · <a href="/news/rss.xml">RSS</a> · <a href="https://t.me/diagnorium" target="_blank" rel="noopener">Telegram-канал</a>` };
  return `<!doctype html>
<html lang="${en ? "en" : "ru"}">
<head>
${pageHead(lang, sorted)}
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
    ${materials(lang, sorted)}
    <p class="news-note">${editorialNote(lang)}</p>
  </main>
  ${footer(lang)}
</div>
${metrikaPixel(lang)}
</body>
</html>
`;
}

export function renderPostPage(lang, post, posts) {
  const en = lang === "en";
  const v = post[lang];
  const sorted = [...posts].sort((a, b) => b.date.localeCompare(a.date));
  const at = sorted.findIndex((p) => p.slug === post.slug);
  const newer = at > 0 ? sorted[at - 1] : null;
  const older = at >= 0 && at < sorted.length - 1 ? sorted[at + 1] : null;
  const ruUrl = postUrl("ru", post);
  const enUrl = postUrl("en", post);
  const share = shareLinks(lang, post);
  const items = v.items.map((i) => renderItem(i, lang, 2)).join("\n      ");
  const related = [
    newer ? `<a href="${postPath(lang, newer)}">← ${en ? "Newer" : "Новее"}: ${escapeHtml(newer[lang].title)}</a>` : "",
    older ? `<a href="${postPath(lang, older)}">${en ? "Older" : "Раньше"}: ${escapeHtml(older[lang].title)} →</a>` : "",
    `<a href="${newsPath(lang)}">${en ? "All news" : "Все новости"}</a>`,
  ].filter(Boolean).join("\n        ");
  return `<!doctype html>
<html lang="${en ? "en" : "ru"}">
<head>
${articleHead(lang, post)}
</head>
<body>
<div class="wrap">
  ${nav(lang, { ru: ruUrl, en: enUrl })}
  <main>
    <article class="news-article" id="post-${post.date}" aria-labelledby="article-title">
      <p class="news-back"><a href="${newsPath(lang)}">← ${en ? "All news" : "Все новости"}</a></p>
      <header>
        <div class="pill"><span class="dot"></span> ${en ? "News · Diagnorium" : "Новости · Diagnorium"}</div>
        <p class="news-article-meta"><time class="news-date" datetime="${post.date}">${formatDate(post.date, lang)}</time> <span class="news-meta">· ${countLabel(v.items.length, lang)}</span></p>
        <h1 id="article-title">${escapeHtml(v.title)}</h1>
        <p class="lead">${escapeHtml(v.lead || "")}</p>
        <div class="news-share" aria-label="${en ? "Share this issue" : "Поделиться выпуском"}">
          <span class="news-share-label">${en ? "Share" : "Поделиться"}:</span>
          <a href="${escapeHtml(share.tg)}" target="_blank" rel="noopener">Telegram</a>
          <a href="${escapeHtml(share.social.href)}" target="_blank" rel="noopener">${escapeHtml(share.social.label)}</a>
          <button type="button" data-share-copy data-share-url="${escapeHtml(postUrl(lang, post))}" data-copied="${en ? "Link copied" : "Ссылка скопирована"}" data-failed="${en ? "Could not copy — select the address in the browser bar" : "Не удалось скопировать — скопируйте адрес из строки браузера"}">${en ? "Copy link" : "Скопировать ссылку"}</button>
          <span class="news-share-status" role="status" aria-live="polite"></span>
        </div>
      </header>
      ${items}
      <footer class="news-article-foot">
        <p class="news-note">${editorialNote(lang)}</p>
        <nav class="news-related" aria-label="${en ? "Other issues" : "Другие выпуски"}">
        ${related}
        </nav>
      </footer>
    </article>
  </main>
  ${footer(lang)}
</div>
${metrikaPixel(lang)}
<script src="/assets/share.js?v=${shareVersion}" defer></script>
</body>
</html>
`;
}

export function renderRss(lang, posts) {
  const en = lang === "en";
  const url = newsUrl(lang);
  const sorted = [...posts].sort((a, b) => b.date.localeCompare(a.date)).slice(0, 30);
  const items = sorted.map((p) => {
    const v = p[lang];
    const link = postUrl(lang, p);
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

function sitemapArticleEntries(lang, posts) {
  return posts.map((p) => {
    const ru = postUrl("ru", p);
    const en = postUrl("en", p);
    return `  <url>
    <loc>${escapeXml(postUrl(lang, p))}</loc>
    <lastmod>${p.date}</lastmod>
    <changefreq>monthly</changefreq>
    <priority>0.6</priority>
    <xhtml:link rel="alternate" hreflang="ru" href="${escapeXml(ru)}"/>
    <xhtml:link rel="alternate" hreflang="en" href="${escapeXml(en)}"/>
    <xhtml:link rel="alternate" hreflang="x-default" href="${escapeXml(en)}"/>
  </url>`;
  }).join("\n");
}

export function updateSitemap(file, lang, posts, updated) {
  const filePath = path.join(site, file);
  if (!fs.existsSync(filePath)) return;
  let s = fs.readFileSync(filePath, "utf8");
  if (updated) {
    const loc = newsUrl(lang);
    const at = s.indexOf(`<loc>${loc}</loc>`);
    if (at >= 0) {
      const before = s.slice(0, at);
      const after = s.slice(at).replace(/<lastmod>[^<]*<\/lastmod>/, `<lastmod>${updated}</lastmod>`);
      s = before + after;
    }
  }
  const block = `  <!-- news:articles:start -->\n${sitemapArticleEntries(lang, posts)}\n  <!-- news:articles:end -->`;
  const re = /  <!-- news:articles:start -->[\s\S]*?  <!-- news:articles:end -->/;
  if (re.test(s)) s = s.replace(re, block);
  else s = s.replace(/<\/urlset>\s*$/, `${block}\n</urlset>\n`);
  fs.writeFileSync(filePath, s);
}

export function buildNews() {
  const raw = loadPosts();
  const seen = new Set();
  const posts = raw.posts.map((p) => validatePost(p, seen)).sort((a, b) => b.date.localeCompare(a.date));
  const updated = posts[0]?.date || raw.updated || "";
  fs.mkdirSync(path.join(site, "news"), { recursive: true });
  fs.mkdirSync(path.join(site, "en", "news"), { recursive: true });
  for (const post of posts) {
    for (const lang of ["ru", "en"]) {
      const dir = path.join(site, lang === "en" ? "en/news" : "news", post.slug);
      fs.mkdirSync(dir, { recursive: true });
      fs.writeFileSync(path.join(dir, "index.html"), renderPostPage(lang, post, posts));
    }
  }
  fs.writeFileSync(path.join(site, "news", "index.html"), renderPage("ru", posts));
  fs.writeFileSync(path.join(site, "en", "news", "index.html"), renderPage("en", posts));
  fs.writeFileSync(path.join(site, "news", "rss.xml"), renderRss("ru", posts));
  fs.writeFileSync(path.join(site, "en", "news", "rss.xml"), renderRss("en", posts));
  // Keep a machine-readable copy beside the pages for debugging and reuse.
  const publicPosts = { updated, posts };
  fs.writeFileSync(path.join(site, "news", "posts.json"), JSON.stringify(publicPosts, null, 2) + "\n");
  fs.writeFileSync(postsPath, JSON.stringify(publicPosts, null, 2) + "\n");
  updateSitemap("sitemap.xml", "ru", posts, updated);
  updateSitemap("sitemap-en.xml", "en", posts, updated);
  return { posts: posts.length, updated };
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  const out = buildNews();
  console.log(`News built: ${out.posts} post(s), updated ${out.updated}`);
}
