#!/usr/bin/env node
// Build the single Diagnorium Notes section: /notes/ and /en/notes/.
// Sources:
//   landing/diagnorium/notes/notes.json  — guides (existing static pages) and authored notes
//   landing/diagnorium/news/posts.json   — legacy news stories, shown as archived notes
// Output: notes/index.html, en/notes/index.html and notes/<slug>/index.html for
// authored notes with body_ru/body_en files. Existing guide and news article
// URLs are kept, so old links and search results stay valid.
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const site = path.join(root, "landing", "diagnorium");
const NOTES = path.join(site, "notes");
const EN_NOTES = path.join(site, "en", "notes");

const MONTHS = {
  ru: ["января", "февраля", "марта", "апреля", "мая", "июня", "июля", "августа", "сентября", "октября", "ноября", "декабря"],
  en: ["January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"],
};

const esc = (value) => String(value ?? "").replace(/[&<>"']/g, (ch) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[ch]));

function readJson(file) {
  return JSON.parse(fs.readFileSync(file, "utf8"));
}

function fmtDate(iso, lang) {
  const [year, month, day] = String(iso).split("-").map(Number);
  if (!year || !month || !day) return iso;
  return `${day} ${MONTHS[lang][month - 1]} ${year}`;
}

function notesUrl(lang) {
  return lang === "en" ? "/en/notes/" : "/notes/";
}

function homeUrl(lang) {
  return lang === "en" ? "/en/" : "/";
}

function siteOrigin(lang) {
  return lang === "en" ? "https://diagnorium.com" : "https://diagnorium.ru";
}

function absolute(lang, url) {
  return `${siteOrigin(lang)}${url}`;
}

const CSS = `
.notes-main{max-width:1040px;margin:0 auto;padding:0 0 10px}
.notes-hero{padding:30px 0 18px;border-bottom:2px solid var(--text)}
.notes-hero .pill{margin:0}
.notes-hero h1{font-size:clamp(40px,5vw,64px);line-height:1.02;letter-spacing:-.035em;margin:14px 0 12px}
.notes-hero .lead{font-size:18px;line-height:1.55;max-width:760px;color:var(--ink-soft)}
.notes-hero-meta{display:flex;flex-wrap:wrap;gap:6px 14px;align-items:baseline;margin:14px 0 0;font-family:var(--mono);font-size:11.5px;letter-spacing:.02em;color:var(--muted)}
.notes-hero-meta a{color:var(--accent)}
.notes-section-title{display:flex;align-items:baseline;gap:10px;margin:24px 0 0;font-size:14px;font-family:var(--mono);font-weight:500;letter-spacing:.06em;text-transform:uppercase;color:var(--muted)}
.notes-section-title span{color:var(--accent)}
.notes-grid{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:14px 18px;margin-top:16px}
.note-card{display:flex;flex-direction:column;border:1px solid var(--line);border-radius:var(--radius);background:var(--card);padding:15px 17px 14px}
.note-card--guide{border-left:3px solid var(--accent)}
.note-card--note{border-left:3px solid var(--text)}
.note-card-tag{margin:0;font-family:var(--mono);font-size:10.5px;font-weight:500;letter-spacing:.06em;text-transform:uppercase;color:var(--accent)}
.note-card h2{font-size:clamp(19px,1.8vw,24px);line-height:1.2;letter-spacing:-.015em;margin:8px 0 8px}
.note-card h2 a{color:var(--text);text-decoration:none}
.note-card h2 a:hover,.note-card h2 a:focus-visible{text-decoration:underline;text-underline-offset:3px}
.note-card-desc{margin:0 0 12px;font-size:14.5px;line-height:1.5;color:var(--muted)}
.note-card-foot{margin-top:auto;display:flex;justify-content:space-between;align-items:baseline;gap:10px;flex-wrap:wrap;font-family:var(--mono);font-size:11px;line-height:1.5;color:var(--muted)}
.note-card-foot a{color:var(--accent);text-decoration:none;white-space:nowrap}
.note-card-foot a:hover{text-decoration:underline}
.notes-archive{margin:28px 0 0;padding:14px 16px;border:1px solid var(--line);border-radius:var(--radius);background:var(--card)}
.notes-archive summary{cursor:pointer;font-family:var(--mono);font-size:11.5px;letter-spacing:.04em;text-transform:uppercase;color:var(--muted)}
.notes-archive ul{margin:12px 0 0;padding-left:20px}
.notes-archive li{margin:0 0 7px;font-size:14px;line-height:1.45}
.notes-archive a{color:var(--text)}
.notes-crumbs{display:flex;flex-wrap:wrap;gap:8px;align-items:center;margin:22px 0 0;font-family:var(--mono);font-size:10.5px;letter-spacing:.04em;text-transform:uppercase;color:var(--muted)}
.notes-crumbs a{color:var(--muted);text-decoration:none;border-bottom:1px solid transparent;padding-bottom:2px}
.notes-crumbs a:hover,.notes-crumbs a:focus-visible{color:var(--text);border-bottom-color:var(--text)}
.note-article{max-width:880px;margin:0 auto;padding:22px 0 8px}
.note-head .pill{margin:0}
.note-head h1{font-size:clamp(34px,4.2vw,54px);line-height:1.08;letter-spacing:-.03em;margin:12px 0 14px}
.note-head .lead{font-size:19px;line-height:1.55;max-width:780px}
.note-meta{display:flex;flex-wrap:wrap;gap:6px 14px;align-items:baseline;margin:14px 0 0;font-family:var(--mono);font-size:11.5px;letter-spacing:.02em;color:var(--muted)}
.note-source{margin:8px 0 0;font-size:13.5px;line-height:1.5;color:var(--muted)}
.note-source a{color:var(--accent)}
.note-body{margin:30px 0 0;font-size:17px;line-height:1.68;color:var(--text)}
.note-body h2{font-size:clamp(25px,2.6vw,33px);line-height:1.15;letter-spacing:-.02em;margin:34px 0 12px;padding-top:16px;border-top:1px solid var(--line)}
.note-body h3{font-size:21px;line-height:1.25;letter-spacing:-.01em;margin:24px 0 10px}
.note-body h2+h3{margin-top:14px;padding-top:0;border-top:0}
.note-body p{margin:0 0 14px}
.note-body a{color:var(--accent)}
.note-body ul,.note-body ol{margin:0 0 16px;padding-left:24px}
.note-body li{margin:0 0 7px}
.note-body li p{margin:0 0 6px}
.note-body figure{margin:22px 0;padding:0}
.note-body img{display:block;max-width:100%;height:auto;border:1px solid var(--line);border-radius:var(--radius);background:var(--card)}
.note-body figcaption{margin-top:7px;font-size:13px;line-height:1.45;color:var(--muted)}
.note-body blockquote{margin:18px 0;padding:10px 14px;border-left:3px solid var(--accent);background:var(--card);color:var(--muted)}
.note-body blockquote p{margin:0 0 8px}
.note-body blockquote p:last-child{margin:0}
.note-body code{font-family:var(--mono);font-size:.9em;background:var(--bg);border:1px solid var(--line);border-radius:3px;padding:1px 5px;word-break:break-word}
.note-body pre{overflow:auto;background:var(--card);border:1px solid var(--line);border-radius:var(--radius);padding:12px 14px;font-family:var(--mono);font-size:12.5px;line-height:1.5}
.note-body pre code{background:none;border:0;padding:0}
.note-body table{width:100%;border-collapse:collapse;margin:16px 0;font-size:14.5px;line-height:1.45}
.note-body th,.note-body td{border:1px solid var(--line);padding:8px 10px;text-align:left;vertical-align:top}
.note-body th{background:var(--bg);font-weight:600}
.note-foot{margin:34px 0 0;padding-top:16px;border-top:2px solid var(--text)}
.note-foot h2{font-size:18px;margin:0 0 10px}
.note-foot ul{margin:0;padding-left:20px}
.note-foot li{margin:0 0 6px}
@media(max-width:820px){.notes-grid{grid-template-columns:1fr}.note-body{font-size:16px}}
`;

function head({ lang, title, description, canonical, alternates = [], jsonLd, ogImage, rss }) {
  const en = lang === "en";
  const altLinks = alternates.map(({ hreflang, href }) => `<link rel="alternate" hreflang="${hreflang}" href="${esc(href)}">`).join("\n");
  const rssLink = rss ? `\n<link rel="alternate" type="application/rss+xml" title="${en ? "Diagnorium — news archive" : "Diagnorium — архив новостей"}" href="${esc(rss)}">` : "";
  const json = `<script type="application/ld+json">${JSON.stringify(jsonLd)}</script>`;
  return `<!doctype html>
<html lang="${en ? "en" : "ru"}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>${esc(title)} — Diagnorium</title>
<meta name="description" content="${esc(description)}">
<link rel="canonical" href="${esc(canonical)}">
${altLinks}
<meta property="og:type" content="${ogImage ? "article" : "website"}">
<meta property="og:site_name" content="Diagnorium">
<meta property="og:title" content="${esc(title)} — Diagnorium">
<meta property="og:description" content="${esc(description)}">
<meta property="og:url" content="${esc(canonical)}">
<meta property="og:image" content="${esc(ogImage || (en ? "https://diagnorium.com/og-image-en.png" : "https://diagnorium.ru/og-image-ru.png"))}">
<meta name="twitter:card" content="summary_large_image">
<meta name="twitter:title" content="${esc(title)} — Diagnorium">
<meta name="twitter:description" content="${esc(description)}">
<meta name="twitter:image" content="${esc(ogImage || (en ? "https://diagnorium.com/og-image-en.png" : "https://diagnorium.ru/og-image-ru.png"))}">
<link rel="icon" href="/favicon.ico" sizes="any">
<link rel="icon" type="image/png" sizes="32x32" href="/assets/logo-32.png">
<link rel="icon" type="image/svg+xml" sizes="any" href="/assets/logo.svg">
<link rel="apple-touch-icon" sizes="180x180" href="/assets/apple-touch-icon.png">
<link rel="manifest" href="/site.webmanifest">
<link rel="stylesheet" href="/style.css?v=0">
<style>
${CSS}
</style>
${json}${rssLink}
<script src="/assets/metrica.js" defer></script>
</head>`;
}

function header(lang, { ruUrl, enUrl, current = "notes" }) {
  const en = lang === "en";
  const home = homeUrl(lang);
  const notes = notesUrl(lang);
  const ruCurrent = !en ? ' aria-current="page"' : "";
  const enCurrent = en ? ' aria-current="page"' : "";
  return `<body>
<noscript><div class="metrika-pixel" aria-hidden="true"><img src="https://mc.yandex.ru/watch/${en ? "115186892" : "115186874"}" alt="" width="1" height="1"></div></noscript>
<div class="wrap">
  <header class="top">
    <a class="brand" href="${home}" aria-label="Diagnorium — ${en ? "home" : "на главную"}">
      <img class="brand-mark" src="/assets/logo.svg" width="36" height="36" alt=""><span>Diagnorium</span>
    </a>
    <nav class="top-nav" aria-label="${en ? "Navigation" : "Навигация"}">
      <a href="${home}">${en ? "Home" : "Главная"}</a>
      <a href="${en ? "/en/download/" : "/download/"}">${en ? "Download" : "Загрузка"}</a>
      <a href="${notes}"${current === "notes" ? ' aria-current="page"' : ""}>${en ? "Notes" : "Заметки"}</a>
      <a href="${en ? "/en/report/?demo=1" : "/report/?demo=1"}">${en ? "Example report" : "Пример отчёта"}</a>
      <a href="https://github.com/martiyanov/diagnorium-go" target="_blank" rel="noopener">${en ? "Open source" : "Открытый код"}</a>
      <a href="https://t.me/diagnorium" target="_blank" rel="noopener">${en ? "Telegram channel" : "Telegram-канал"}</a>
      <details class="lang-switch"><summary aria-label="${en ? "Language" : "Язык"}">${en ? "EN" : "RU"}</summary><ul class="lang-list"><li><a href="${esc(ruUrl)}" hreflang="ru" lang="ru"${ruCurrent}>Русский</a></li><li><a href="${esc(enUrl)}" hreflang="en" lang="en"${enCurrent}>English</a></li></ul></details>
    </nav>
  </header>`;
}

function footer(lang) {
  const en = lang === "en";
  return `  <footer class="footer">
    <div class="footer-main">
      <span>© 2026 · ${en ? "Stepan Martyanov" : "Степан Мартьянов"} · Diagnorium</span>
      <nav class="footer-links" aria-label="${en ? "Footer links" : "Ссылки в подвале"}">
        <a href="https://t.me/diagnorium" target="_blank" rel="noopener">${en ? "Telegram channel" : "Telegram-канал"}</a>
        <a href="${notesUrl(lang)}">${en ? "Notes" : "Заметки"}</a>
        <a href="${en ? "/en/download/" : "/download/"}">${en ? "Verify download" : "Проверка файла"}</a>
        <a href="${en ? "/en/about/" : "/about/"}">${en ? "About" : "О проекте"}</a>
        <a href="${en ? "/en/watch/" : "/watch/"}">${en ? "Capture a slowdown" : "Наблюдение"}</a>
        <a href="${en ? "/en/beyond-windows/" : "/beyond-windows/"}">${en ? "Life after Windows" : "Жизнь после Windows"}</a>
        <a href="mailto:support@diagnorium.com?subject=Diagnorium%20feedback">${en ? "Feedback" : "Обратная связь"}</a>
      </nav>
    </div>
    <p class="footer-egg"><span class="egg-mark">${en ? "Satire" : "Сатира"}</span> · ${en ? "Windows must die? First let’s find out what is wrong with it. Then we’ll decide: fix or replace." : "Windows must die? Сначала выясним, что с ним не так. Потом решим — чинить или менять."}</p>
    <p class="footer-note">${en ? "Diagnorium is an independent project. Not affiliated with Microsoft or Omarchy." : "Diagnorium — независимый проект. Не связан с Microsoft или Omarchy."}</p>
  </footer>
</div>
</body>
</html>
`;
}

function loadData() {
  const notes = readJson(path.join(NOTES, "notes.json"));
  const news = readJson(path.join(site, "news", "posts.json"));
  return { notes, news };
}

function collectItems(data, lang) {
  const en = lang === "en";
  const items = [];
  for (const g of data.notes.guides || []) {
    items.push({
      kind: "guide",
      date: g.date,
      updated_at: g.updated_at || null,
      tag: (en ? "Guide · " : "Инструкция · ") + (en ? g.tag_en : g.tag_ru),
      title: en ? g.title_en : g.title_ru,
      desc: en ? g.desc_en : g.desc_ru,
      url: en ? g.url_en : g.url_ru,
      readMin: en ? (g.read_min_en || g.read_min) : g.read_min,
    });
  }
  for (const n of data.notes.notes || []) {
    const bodyRel = en ? n.body_en : n.body_ru;
    if (!bodyRel) continue;
    const bodyPath = path.join(NOTES, bodyRel);
    if (!fs.existsSync(bodyPath)) {
      console.warn(`build-notes: missing body ${bodyRel} for ${n.slug} (${lang}), skipped`);
      continue;
    }
    items.push({
      kind: "note",
      slug: n.slug,
      date: n.date,
      updated_at: n.updated_at || null,
      tag: en ? n.tag_en : n.tag_ru,
      title: en ? n.title_en : n.title_ru,
      desc: en ? n.desc_en : n.desc_ru,
      url: `${notesUrl(lang)}${n.slug}/`,
      bodyPath,
      sourceUrl: n.source_url || null,
      sourceLabel: en ? (n.source_label_en || "First published") : (n.source_label_ru || "Впервые опубликовано"),
      meta: n,
    });
  }
  for (const p of data.news.posts || []) {
    const v = p[lang] || p.ru || p.en;
    items.push({
      kind: "news",
      date: p.date,
      updated_at: p.updated_at || null,
      tag: v.tag || p.category || (en ? "Note" : "Заметка"),
      title: v.title,
      desc: v.description || v.lead || "",
      url: `${en ? "/en/news/" : "/news/"}${p.slug}/`,
    });
  }
  const order = { note: 0, guide: 1, news: 2 };
  // Authored notes on the same day are ordered by slug descending: a newer
  // release (…-1-7-3) must stay above the previous one (…-1-7-2).
  items.sort((a, b) => {
    const byDate = b.date.localeCompare(a.date);
    if (byDate) return byDate;
    const byKind = order[a.kind] - order[b.kind];
    if (byKind) return byKind;
    if (a.kind === "note" && b.kind === "note") return String(b.slug).localeCompare(String(a.slug));
    return a.title.localeCompare(b.title);
  });
  return items;
}

function dateLine(item, lang) {
  const en = lang === "en";
  let s = `<time datetime="${esc(item.date)}">${esc(fmtDate(item.date, lang))}</time>`;
  if (item.updated_at && item.updated_at !== item.date) {
    s += ` · ${en ? "updated" : "обновлено"} <time datetime="${esc(item.updated_at)}">${esc(fmtDate(item.updated_at, lang))}</time>`;
  }
  if (item.readMin) s += ` · ${item.readMin} ${en ? "min read" : "мин чтения"}`;
  return s;
}

function card(item, lang) {
  const en = lang === "en";
  return `<article class="note-card note-card--${item.kind}">
      <p class="note-card-tag">${esc(item.tag)}</p>
      <h2><a href="${esc(item.url)}">${esc(item.title)}</a></h2>
      <p class="note-card-desc">${esc(item.desc)}</p>
      <p class="note-card-foot"><span>${dateLine(item, lang)}</span><a href="${esc(item.url)}">${en ? "Read →" : "Читать →"}</a></p>
    </article>`;
}

function renderIndex(lang, data) {
  const en = lang === "en";
  const items = collectItems(data, lang);
  const issues = (data.news.issues || []).map((issue) => ({
    date: issue.date,
    title: (issue[lang] || issue.ru || issue.en || {}).title || issue.slug,
    url: `${en ? "/en/news/" : "/news/"}${issue.slug}/`,
  }));
  const latest = items[0]?.updated_at || items[0]?.date || "2026-12-29";
  const canonical = absolute(lang, notesUrl(lang));
  const ruUrl = absolute("ru", "/notes/");
  const enUrl = absolute("en", "/en/notes/");
  const title = en ? "Notes" : "Заметки";
  const description = en
    ? "Notes on Diagnorium and Windows: guides, explainers, releases and app notes. One section instead of a daily news feed; articles are updated and dated."
    : "Заметки о Diagnorium и Windows: инструкции, разборы, релизы и заметки о приложениях. Один раздел вместо ежедневной новостной ленты: статьи обновляются, у каждой есть дата.";
  const jsonLd = {
    "@context": "https://schema.org",
    "@graph": [
      {
        "@type": "CollectionPage",
        "@id": `${canonical}#webpage`,
        url: canonical,
        name: `${title} — Diagnorium`,
        description,
        inLanguage: en ? "en-US" : "ru-RU",
        isPartOf: { "@id": en ? "https://diagnorium.com/en/#website" : "https://diagnorium.ru/#website" },
        mainEntity: { "@id": `${canonical}#itemlist` },
        dateModified: latest,
        primaryImageOfPage: { "@type": "ImageObject", url: en ? "https://diagnorium.com/og-image-en.png" : "https://diagnorium.ru/og-image-ru.png", width: 1200, height: 630 },
        publisher: { "@id": "https://diagnorium.ru/#organization" },
      },
      {
        "@type": "ItemList",
        "@id": `${canonical}#itemlist`,
        name: en ? "Diagnorium notes" : "Заметки Diagnorium",
        itemListElement: items.map((item, index) => ({ "@type": "ListItem", position: index + 1, url: absolute(lang, item.url), name: item.title })),
      },
      {
        "@type": "BreadcrumbList",
        "@id": `${canonical}#breadcrumbs`,
        itemListElement: [
          { "@type": "ListItem", position: 1, name: en ? "Home" : "Главная", item: en ? "https://diagnorium.com/en/" : "https://diagnorium.ru/" },
          { "@type": "ListItem", position: 2, name: title, item: canonical },
        ],
      },
    ],
  };
  const archive = issues.length
    ? `\n    <details class="notes-archive">
      <summary>${en ? "News archive — old daily issues" : "Архив новостей — старые выпуски"} · ${issues.length}</summary>
      <ul>
        ${issues.map((issue) => `<li><a href="${esc(issue.url)}">${esc(issue.title)}</a> — <time datetime="${esc(issue.date)}">${esc(fmtDate(issue.date, lang))}</time></li>`).join("\n        ")}
      </ul>
    </details>`
    : "";
  return `${head({ lang, title, description, canonical, alternates: [{ hreflang: "ru", href: ruUrl }, { hreflang: "en", href: enUrl }, { hreflang: "x-default", href: enUrl }], jsonLd, rss: en ? "/en/news/rss.xml" : "/news/rss.xml" })}
${header(lang, { ruUrl, enUrl })}
  <main class="notes-main">
    <header class="notes-hero">
      <p class="pill"><span class="dot"></span> ${en ? "Notes · Diagnorium" : "Заметки · Diagnorium"}</p>
      <h1>${title}</h1>
      <p class="lead">${en
        ? "Guides, explainers, releases and notes about Diagnorium and Windows. One section instead of a daily news feed: articles can be updated and every item has a date."
        : "Инструкции, разборы, релизы и заметки о Diagnorium и Windows. Один раздел вместо ежедневной новостной ленты: статьи можно обновлять, у каждого материала есть дата."}</p>
      <p class="notes-hero-meta"><span>${items.length} ${en ? "items" : "материалов"}</span><span>${en ? "Updated as new notes are ready" : "Обновляется по мере выхода заметок"}</span><a href="${en ? "/en/news/rss.xml" : "/news/rss.xml"}">RSS</a></p>
    </header>
    <h2 class="notes-section-title">${en ? "All notes" : "Все заметки"} <span>${items.length}</span></h2>
    <div class="notes-grid">
    ${items.map((item) => card(item, lang)).join("\n    ")}
    </div>${archive}
  </main>
${footer(lang)}`;
}

function renderNotePage(lang, item) {
  const en = lang === "en";
  const note = item.meta;
  const canonical = absolute(lang, item.url);
  const hasEn = Boolean(note.body_en && fs.existsSync(path.join(NOTES, note.body_en)));
  const hasRu = Boolean(note.body_ru && fs.existsSync(path.join(NOTES, note.body_ru)));
  const ruUrl = hasRu ? absolute("ru", `${notesUrl("ru")}${note.slug}/`) : absolute("ru", "/notes/");
  const enUrl = hasEn ? absolute("en", `${notesUrl("en")}${note.slug}/`) : absolute("en", "/en/notes/");
  const alternates = [];
  if (hasRu) alternates.push({ hreflang: "ru", href: ruUrl });
  if (hasEn) alternates.push({ hreflang: "en", href: enUrl });
  alternates.push({ hreflang: "x-default", href: hasEn ? enUrl : ruUrl });
  const title = en ? note.title_en : note.title_ru;
  const description = en ? note.desc_en : note.desc_ru;
  const date = note.date;
  const updated = note.updated_at || note.date;
  const body = fs.readFileSync(item.bodyPath, "utf8").trim();
  const pageTitle = `${title}`;
  const jsonLd = {
    "@context": "https://schema.org",
    "@graph": [
      {
        "@type": "Article",
        "@id": `${canonical}#article`,
        headline: title,
        description,
        url: canonical,
        mainEntityOfPage: { "@type": "WebPage", "@id": canonical },
        inLanguage: en ? "en-US" : "ru-RU",
        datePublished: `${date}T10:00:00+03:00`,
        dateModified: `${updated}T10:00:00+03:00`,
        author: { "@type": "Person", name: en ? "Stepan Martyanov" : "Степан Мартьянов", url: "https://martiyanov.com/" },
        publisher: { "@type": "Organization", "@id": "https://diagnorium.ru/#organization", name: "Diagnorium", logo: { "@type": "ImageObject", url: "https://diagnorium.ru/assets/logo-512.png", width: 512, height: 512 } },
        isPartOf: { "@type": "CollectionPage", "@id": absolute(lang, notesUrl(lang)), name: en ? "Notes — Diagnorium" : "Заметки — Diagnorium" },
        ...(note.source_url ? { isBasedOn: note.source_url } : {}),
        articleSection: en ? note.tag_en : note.tag_ru,
      },
      {
        "@type": "BreadcrumbList",
        "@id": `${canonical}#breadcrumbs`,
        itemListElement: [
          { "@type": "ListItem", position: 1, name: en ? "Home" : "Главная", item: en ? "https://diagnorium.com/en/" : "https://diagnorium.ru/" },
          { "@type": "ListItem", position: 2, name: en ? "Notes" : "Заметки", item: absolute(lang, notesUrl(lang)) },
          { "@type": "ListItem", position: 3, name: title, item: canonical },
        ],
      },
    ],
  };
  const updatedLine = updated !== date ? ` <span>${en ? "updated" : "обновлено"} <time datetime="${esc(updated)}">${esc(fmtDate(updated, lang))}</time></span>` : "";
  const sourceLine = note.source_url
    ? `<p class="note-source">${esc(en ? (note.source_label_en || "First published") : (note.source_label_ru || "Впервые опубликовано"))}: <a href="${esc(note.source_url)}" target="_blank" rel="noopener">${esc(note.source_url.replace(/^https?:\/\//, "").replace(/\/$/, ""))}</a>${en ? ". The copy is updated as the original changes." : ". Копия обновляется по мере изменений оригинала."}</p>`
    : "";
  return `${head({ lang, title: pageTitle, description, canonical, alternates, jsonLd, ogImage: en ? "https://diagnorium.com/og-image-en.png" : "https://diagnorium.ru/og-image-ru.png" })}
${header(lang, { ruUrl, enUrl })}
  <main class="notes-main">
    <nav class="notes-crumbs" aria-label="${en ? "Breadcrumbs" : "Хлебные крошки"}">
      <a href="${homeUrl(lang)}">${en ? "Home" : "Главная"}</a><span aria-hidden="true">/</span><a href="${notesUrl(lang)}">${en ? "Notes" : "Заметки"}</a><span aria-hidden="true">/</span><span>${esc(title)}</span>
    </nav>
    <article class="note-article" aria-labelledby="note-title">
      <header class="note-head">
        <div class="pill"><span class="dot"></span> ${esc(en ? note.tag_en : note.tag_ru)} · Diagnorium</div>
        <h1 id="note-title">${esc(title)}</h1>
        <p class="note-meta"><time datetime="${esc(date)}">${esc(fmtDate(date, lang))}</time>${updatedLine} <span>${en ? "Stepan Martyanov" : "Степан Мартьянов"}</span></p>
        ${sourceLine}
      </header>
      <div class="note-body">
${body}
      </div>
      <footer class="note-foot">
        <h2>${en ? "Read next" : "Что почитать дальше"}</h2>
        <ul>
          <li><a href="${notesUrl(lang)}">${en ? "All notes" : "Все заметки"}</a></li>
          <li><a href="${en ? "/en/download/" : "/download/"}">${en ? "Download and verify Diagnorium" : "Скачать и проверить Diagnorium"}</a></li>
        </ul>
      </footer>
    </article>
  </main>
${footer(lang)}`;
}

function updateSitemaps(data) {
  for (const lang of ["ru", "en"]) {
    const file = path.join(site, lang === "en" ? "sitemap-en.xml" : "sitemap.xml");
    if (!fs.existsSync(file)) continue;
    let s = fs.readFileSync(file, "utf8");
    const entries = [];
    for (const note of data.notes.notes || []) {
      const hasRu = Boolean(note.body_ru && fs.existsSync(path.join(NOTES, note.body_ru)));
      const hasEn = Boolean(note.body_en && fs.existsSync(path.join(NOTES, note.body_en)));
      if (!(lang === "en" ? hasEn : hasRu)) continue;
      const ru = `https://diagnorium.ru/notes/${note.slug}/`;
      const en = `https://diagnorium.com/en/notes/${note.slug}/`;
      const own = lang === "en" ? en : ru;
      const alts = [];
      if (hasRu) alts.push(`    <xhtml:link rel="alternate" hreflang="ru" href="${ru}"/>`);
      if (hasEn) alts.push(`    <xhtml:link rel="alternate" hreflang="en" href="${en}"/>`);
      alts.push(`    <xhtml:link rel="alternate" hreflang="x-default" href="${hasEn ? en : ru}"/>`);
      entries.push(`  <url>\n    <loc>${own}</loc>\n    <lastmod>${note.updated_at || note.date}</lastmod>\n    <changefreq>monthly</changefreq>\n    <priority>0.7</priority>\n${alts.join("\n")}\n  </url>`);
    }
    const block = `  <!-- notes:pages:start -->\n${entries.length ? entries.join("\n") + "\n" : ""}  <!-- notes:pages:end -->\n`;
    if (s.includes("<!-- notes:pages:start -->")) s = s.replace(/  <!-- notes:pages:start -->[\s\S]*?  <!-- notes:pages:end -->\n?/, block);
    else s = s.replace("</urlset>", block + "</urlset>");
    fs.writeFileSync(file, s);
  }
}

export function buildNotes() {
  const data = loadData();
  fs.mkdirSync(NOTES, { recursive: true });
  fs.mkdirSync(EN_NOTES, { recursive: true });
  const ruIndex = renderIndex("ru", data);
  const enIndex = renderIndex("en", data);
  fs.writeFileSync(path.join(NOTES, "index.html"), ruIndex);
  fs.writeFileSync(path.join(EN_NOTES, "index.html"), enIndex);
  let pages = 0;
  for (const note of data.notes.notes || []) {
    for (const lang of ["ru", "en"]) {
      const bodyRel = lang === "en" ? note.body_en : note.body_ru;
      if (!bodyRel) continue;
      const bodyPath = path.join(NOTES, bodyRel);
      if (!fs.existsSync(bodyPath)) continue;
      const items = collectItems(data, lang);
      const item = items.find((it) => it.kind === "note" && it.slug === note.slug);
      if (!item) continue;
      const dir = path.join(lang === "en" ? EN_NOTES : NOTES, note.slug);
      fs.mkdirSync(dir, { recursive: true });
      fs.writeFileSync(path.join(dir, "index.html"), renderNotePage(lang, item));
      pages += 1;
    }
  }
  updateSitemaps(data);
  console.log(`Notes built: ${data.notes.guides?.length || 0} guides, ${(data.notes.notes || []).length} authored notes, ${data.news.posts?.length || 0} archived news stories, ${pages} note pages`);
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  buildNotes();
}
