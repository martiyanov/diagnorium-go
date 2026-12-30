import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const here = path.dirname(fileURLToPath(import.meta.url));
const repo = path.resolve(here, "..", "..");
const site = path.join(repo, "landing", "diagnorium");
const newsRoot = path.join(site, "news");
const read = (rel) => fs.readFileSync(path.join(repo, rel), "utf8");
const readSite = (rel) => fs.readFileSync(path.join(site, rel), "utf8");
const esc = (s) => String(s)
  .replaceAll("&", "&amp;")
  .replaceAll("<", "&lt;")
  .replaceAll(">", "&gt;")
  .replaceAll('"', "&quot;")
  .replaceAll("'", "&#39;");

// --- Data: separate news stories + archived daily digests -------------------
const data = JSON.parse(readSite("news/posts.json"));
assert.ok(Array.isArray(data.posts) && data.posts.length >= 5, "news/posts.json has no separate news stories");
assert.ok(Array.isArray(data.issues) && data.issues.length >= 2, "news/posts.json has no archived daily issues");
assert.match(data.updated, /^\d{4}-\d{2}-\d{2}$/);

const newsOg = {
  ru: "https://diagnorium.ru/news/news-og-ru.png",
  en: "https://diagnorium.com/en/news/news-og-en.png",
};
const oldOg = {
  ru: "https://diagnorium.ru/og-image-ru.png",
  en: "https://diagnorium.com/og-image-en.png",
};
const newsOgAlt = {
  ru: "Новости Diagnorium — Windows, Linux и Rust, версия 1.8.0",
  en: "Diagnorium News — Windows, Linux and Rust, version 1.8.0",
};
const claimAltLabels = {
  claim: { ru: "Заявленные данные", en: "Claimed figures" },
  measured: { ru: "Измерено Diagnorium", en: "Measured by Diagnorium" },
  official: { ru: "Официальные данные", en: "Official data" },
  reported: { ru: "По данным издания", en: "Reported by media" },
};
const hasCustomOg = (post) => Boolean(post.cover || post.visual || post.og_image);
function expectedOg(post, lang) {
  if (!hasCustomOg(post)) return { image: newsOg[lang], alt: newsOgAlt[lang] };
  const image = lang === "en"
    ? `https://diagnorium.com/en/news/${post.slug}/og.png`
    : `https://diagnorium.ru/news/${post.slug}/og.png`;
  const alt = post.og_image?.alt?.[lang]
    || post.cover?.alt?.[lang]
    || `${post[lang].title} — ${post.claim_status ? claimAltLabels[post.claim_status][lang] : (lang === "en" ? "Diagnorium News" : "Новости Diagnorium")}`;
  return { image, alt };
}
function storyCountLabel(count, lang) {
  if (lang === "en") return `${count} ${count === 1 ? "story" : "stories"}`;
  const mod10 = count % 10;
  const mod100 = count % 100;
  const word = mod10 === 1 && mod100 !== 11
    ? "история"
    : mod10 >= 2 && mod10 <= 4 && (mod100 < 12 || mod100 > 14)
      ? "истории"
      : "историй";
  return `${count} ${word}`;
}

const notesPage = readSite("notes/index.html");
const notesPageEn = readSite("en/notes/index.html");
const notesData = JSON.parse(readSite("notes/notes.json"));
const rssRu = readSite("news/rss.xml");
const rssEn = readSite("en/news/rss.xml");
const sitemapRu = readSite("sitemap.xml");
const sitemapEn = readSite("sitemap-en.xml");
const llms = readSite("llms.txt");

// --- Release 1.8.0 note: authored, published in RU/EN; earlier notes stay
// as history. The generic loops below only visit pages that already exist, so
// the new material is pinned explicitly here.
const releaseNoteSlug = "2026-12-30-diagnorium-1-8-0";
assert.equal(notesData.notes.length, 4, "expected 4 authored notes (1.8.0, 1.7.3, 1.7.2 and the Habr copy)");
const releaseNote = notesData.notes.find((note) => note.slug === releaseNoteSlug);
assert.ok(releaseNote, "notes.json: the 1.8.0 release note is missing");
assert.equal(releaseNote.kind, "release", "1.8.0 note kind");
assert.equal(releaseNote.date, "2026-12-30", "1.8.0 note date");
assert.equal(releaseNote.updated_at, "2026-12-30", "1.8.0 note updated_at");
assert.match(releaseNote.title_ru, /^Diagnorium 1\.8\.0:/, "1.8.0 note RU title");
assert.match(releaseNote.title_en, /^Diagnorium 1\.8\.0:/, "1.8.0 note EN title");
assert.match(releaseNote.desc_ru, /1\.8\.0/, "1.8.0 note RU description");
assert.match(releaseNote.desc_en, /1\.8\.0/, "1.8.0 note EN description");
for (const lang of ["ru", "en"]) {
  const body = lang === "en" ? releaseNote.body_en : releaseNote.body_ru;
  assert.ok(body && fs.existsSync(path.join(site, "notes", body)), `1.8.0 note ${lang} body is missing (run node scripts/build-notes.mjs)`);
  const pageRel = lang === "en" ? `en/notes/${releaseNoteSlug}/index.html` : `notes/${releaseNoteSlug}/index.html`;
  assert.ok(fs.existsSync(path.join(site, pageRel)), `${pageRel}: 1.8.0 note page is missing (run node scripts/build-notes.mjs)`);
  const s = readSite(pageRel);
  const title = (lang === "en" ? releaseNote.title_en : releaseNote.title_ru).replaceAll("&", "&amp;").replaceAll("<", "&lt;");
  assert.ok(s.includes(`<title>${title} — Diagnorium</title>`), `${pageRel}: 1.8.0 note title is missing`);
  assert.ok(s.includes(`<h1 id="note-title">${title}</h1>`), `${pageRel}: 1.8.0 note H1 is missing`);
  assert.ok(s.includes(`<link rel="canonical" href="https://diagnorium.${lang === "en" ? "com/en" : "ru"}/notes/${releaseNoteSlug}/">`), `${pageRel}: 1.8.0 note canonical is missing`);
}
for (const [page, rel, href] of [
  [notesPage, "notes/index.html", `/notes/${releaseNoteSlug}/`],
  [notesPageEn, "en/notes/index.html", `/en/notes/${releaseNoteSlug}/`],
]) {
  assert.ok(page.includes(`<h2><a href="${href}">`), `${rel}: 1.8.0 note card is missing`);
}
const previousReleaseNote = notesData.notes.find((note) => note.slug === "2026-12-29-diagnorium-1-7-2");
assert.ok(previousReleaseNote && previousReleaseNote.kind === "release" && previousReleaseNote.date === "2026-12-29", "1.7.2 release note must remain historical");
assert.equal(previousReleaseNote.title_ru, "Diagnorium 1.7.2: убран раздел «Термины простыми словами»", "1.7.2 note RU text must stay unchanged");
assert.ok(fs.existsSync(path.join(site, "notes/2026-12-29-diagnorium-1-7-2/index.html")) && fs.existsSync(path.join(site, "en/notes/2026-12-29-diagnorium-1-7-2/index.html")), "1.7.2 note pages must remain available");

const slugRe = /^[a-z0-9]+(?:-[a-z0-9]+)*$/;
const postBySlug = new Map(data.posts.map((p) => [p.slug, p]));
const issueBySlug = new Map(data.issues.map((i) => [i.slug, i]));
const seenSlugs = new Set();
let prev = "9999-99-99";
for (const post of data.posts) {
  assert.match(post.date, /^\d{4}-\d{2}-\d{2}$/, `${post.date}: bad date`);
  assert.ok(post.date <= prev, "news stories must be sorted newest first");
  prev = post.date;
  assert.match(post.slug || "", slugRe, `${post.date}: slug missing or invalid`);
  assert.ok(post.slug.length <= 80, `${post.date}: slug too long`);
  assert.ok(!seenSlugs.has(post.slug), `${post.date}: duplicate slug ${post.slug}`);
  seenSlugs.add(post.slug);
  assert.equal(post.items, undefined, `${post.slug}: a story must not be a daily digest (items)`);
  if (post.issue !== undefined) {
    assert.match(post.issue, slugRe, `${post.slug}: bad issue slug`);
    assert.ok(issueBySlug.has(post.issue), `${post.slug}: archive issue ${post.issue} missing`);
    assert.ok(issueBySlug.get(post.issue).articles.includes(post.slug), `${post.slug}: not listed in its archive issue`);
  }
  for (const lang of ["ru", "en"]) {
    const v = post[lang];
    assert.ok(v && v.title && v.lead && v.text, `${post.slug}/${lang}: title/lead/text missing`);
    assert.ok(typeof v.tag === "string" && v.tag.trim(), `${post.slug}/${lang}: tag missing`);
    assert.ok(!Array.isArray(v.items), `${post.slug}/${lang}: nested daily-digest items are not allowed`);
    assert.ok(typeof v.description === "string" && v.description.length >= 80 && v.description.length <= 170, `${post.slug}/${lang}: description must be 80–170 chars`);
    assert.doesNotMatch(v.description, /[<>]/, `${post.slug}/${lang}: description must be plain text`);
    assert.ok(v.title.length <= 160, `${post.slug}/${lang}: title too long`);
    assert.ok(v.lead.length <= 600, `${post.slug}/${lang}: lead too long`);
    assert.ok(v.text.length <= 3000, `${post.slug}/${lang}: text too long`);
    assert.ok(Array.isArray(v.sources) && v.sources.length >= 1 && v.sources.length <= 4, `${post.slug}/${lang}: expected 1–4 sources`);
    for (const src of v.sources) {
      assert.match(src.url, /^https:\/\//, `${post.slug}/${lang}: source is not https`);
      assert.ok(src.label, `${post.slug}/${lang}: source label missing`);
    }
  }
  // One story per page: no story carries the full text of another story of the same day.
  for (const other of data.posts) {
    if (other === post) continue;
    for (const lang of ["ru", "en"]) {
      assert.ok(!post[lang].text.includes(other[lang].text.slice(0, 60)), `${post.slug}/${lang}: text contains another story (${other.slug})`);
    }
  }
  // B121: every story is a card in the single Notes index; its permanent URL is unchanged.
  for (const [page, lang] of [[notesPage, "ru"], [notesPageEn, "en"]]) {
    const rel = lang === "en" ? "en/notes/index.html" : "notes/index.html";
    const href = lang === "en" ? `/en/news/${post.slug}/` : `/news/${post.slug}/`;
    const linkAt = page.indexOf(`<h2><a href="${href}">`);
    assert.ok(linkAt >= 0, `${rel}: card for ${post.slug} is missing`);
    const cardStart = page.lastIndexOf('<article class="note-card note-card--news">', linkAt);
    assert.ok(cardStart >= 0, `${rel}: card ${post.slug} is not a news card`);
    const card = page.slice(cardStart, page.indexOf("</article>", linkAt));
    assert.ok(card.includes(`datetime="${post.date}"`), `${rel}: card ${post.slug} misses date`);
    assert.ok(card.includes(`<p class="note-card-tag">${esc(post[lang].tag)}</p>`), `${rel}: card ${post.slug} misses tag`);
    assert.ok(card.includes(`<h2><a href="${href}">${esc(post[lang].title)}</a></h2>`), `${rel}: card ${post.slug} misses title`);
    assert.ok(card.includes(`<p class="note-card-desc">${esc(post[lang].description || post[lang].lead)}</p>`), `${rel}: card ${post.slug} misses description`);
    assert.ok(card.includes(`<a href="${href}">${lang === "en" ? "Read →" : "Читать →"}</a>`), `${rel}: card ${post.slug} misses permanent read link`);
  }
}

for (const issue of data.issues) {
  assert.match(issue.date, /^\d{4}-\d{2}-\d{2}$/, `${issue.slug}: bad issue date`);
  assert.match(issue.slug || "", slugRe, `${issue.date}: issue slug missing or invalid`);
  assert.ok(!seenSlugs.has(issue.slug), `${issue.date}: issue slug collides with an article slug: ${issue.slug}`);
  seenSlugs.add(issue.slug);
  assert.ok(Array.isArray(issue.articles) && issue.articles.length >= 1, `${issue.slug}: archive has no articles`);
  for (const lang of ["ru", "en"]) {
    assert.ok(issue[lang] && issue[lang].title && issue[lang].lead, `${issue.slug}/${lang}: archive title/lead missing`);
  }
  for (const slug of issue.articles) {
    const post = postBySlug.get(slug);
    assert.ok(post, `${issue.slug}: archive references unknown article ${slug}`);
    assert.equal(post.date, issue.date, `${issue.slug}: article ${slug} has another date`);
    assert.equal(post.issue, issue.slug, `${issue.slug}: article ${slug} does not point back to the archive`);
  }
}
for (const oldDigest of ["2026-12-25-diagnorium-vs-aida64", "2026-12-24-winrust-wordcraft-rust"]) {
  assert.ok(issueBySlug.has(oldDigest), `old daily digest ${oldDigest} was not preserved as an archive issue`);
}
assert.equal(issueBySlug.get("2026-12-25-diagnorium-vs-aida64").articles.length, 3, "25.12 digest must split into 3 stories");
assert.equal(issueBySlug.get("2026-12-24-winrust-wordcraft-rust").articles.length, 2, "24.12 digest must split into 2 stories");

// --- Every story has its own RU/EN page with its own metadata, text and links
const sorted = [...data.posts].sort((a, b) => b.date.localeCompare(a.date));
for (const post of sorted) {
  for (const lang of ["ru", "en"]) {
    const en = lang === "en";
    const v = post[lang];
    const rel = en ? `en/news/${post.slug}/index.html` : `news/${post.slug}/index.html`;
    assert.ok(fs.existsSync(path.join(site, rel)), `${rel}: permanent page missing`);
    const s = readSite(rel);
    const canonical = en ? `https://diagnorium.com/en/news/${post.slug}/` : `https://diagnorium.ru/news/${post.slug}/`;
    const ruUrl = `https://diagnorium.ru/news/${post.slug}/`;
    const enUrl = `https://diagnorium.com/en/news/${post.slug}/`;
    const href = en ? `/en/news/${post.slug}/` : `/news/${post.slug}/`;

    assert.ok(s.includes(`<article class="news-article" id="post-${post.slug}"`), `${rel}: article container/id missing`);

    // Full text of this story only, with no data loading and no digest leftovers.
    assert.ok(s.includes(esc(v.title)), `${rel}: title missing`);
    assert.ok(s.includes(esc(v.lead)), `${rel}: lead missing`);
    assert.ok(s.includes(esc(v.text)), `${rel}: full story text missing`);
    assert.ok(s.includes(esc(v.tag)), `${rel}: tag missing`);
    for (const other of data.posts) {
      if (other === post) continue;
      assert.ok(!s.includes(esc(other[lang].text)), `${rel}: contains another story (${other.slug})`);
    }
    for (const src of v.sources) {
      assert.ok(s.includes(esc(src.url)), `${rel}: source URL missing`);
      assert.ok(s.includes(esc(src.label)), `${rel}: source label missing`);
    }
    assert.ok(s.includes(en ? "Sources:" : "Источники:"), `${rel}: sources label missing`);
    assert.ok(!/Читать выпуск|Read the issue/.test(s), `${rel}: digest wording is back`);
    if (en) {
      const withoutLangMenu = s.replace(/<details class="lang-switch">[\s\S]*?<\/details>/g, "");
      assert.doesNotMatch(withoutLangMenu, /[А-Яа-яЁё]/, `${rel}: Russian text left in the English story`);
      assert.doesNotMatch(withoutLangMenu, /\bissue\b/i, `${rel}: digest wording ("issue") left in the English story`);
    } else {
      assert.doesNotMatch(s.replace(/<style>[\s\S]*?<\/style>/g, ""), /выпуск/i, `${rel}: digest wording ("выпуск") left in the Russian story`);
    }

    // Head: title/description/OG/Twitter on the story itself.
    assert.ok(s.includes(`<title>${esc(v.title)} — Diagnorium</title>`), `${rel}: <title>`);
    assert.ok(s.includes(`<meta name="description" content="${esc(v.description)}">`), `${rel}: meta description`);
    assert.ok(s.includes(`<link rel="canonical" href="${canonical}">`), `${rel}: canonical`);
    assert.ok(s.includes(`<meta property="og:type" content="article">`), `${rel}: og:type article`);
    assert.ok(s.includes(`<meta property="og:url" content="${canonical}">`), `${rel}: og:url`);
    assert.ok(s.includes(`<meta property="og:title" content="${esc(v.title)} — Diagnorium">`), `${rel}: og:title`);
    assert.ok(s.includes(`<meta property="og:description" content="${esc(v.description)}">`), `${rel}: og:description`);
    const og = expectedOg(post, lang);
    assert.ok(s.includes(`<meta property="og:image" content="${og.image}">`), `${rel}: og:image must be the story/news card`);
    assert.ok(s.includes(`<meta property="og:image:alt" content="${esc(og.alt)}">`), `${rel}: og:image:alt`);
    assert.ok(s.includes(`<meta property="og:image:width" content="1200">`), `${rel}: og:image:width`);
    assert.ok(s.includes(`<meta property="og:image:height" content="630">`), `${rel}: og:image:height`);
    assert.ok(!s.includes(oldOg[lang]), `${rel}: old general OG image is back`);
    if (hasCustomOg(post)) {
      assert.ok(s.includes(`<meta name="twitter:image" content="${og.image}">`), `${rel}: twitter:image must be the story OG`);
      assert.ok(s.includes(`<meta name="twitter:image:alt" content="${esc(og.alt)}">`), `${rel}: twitter:image:alt`);
      const ogFile = en ? `en/news/${post.slug}/og.png` : `news/${post.slug}/og.png`;
      assert.ok(fs.existsSync(path.join(site, ogFile)), `${rel}: per-story OG PNG missing (${ogFile})`);
    }
    assert.ok(s.includes(`<meta property="article:published_time" content="${post.date}T10:00:00+03:00">`), `${rel}: published time`);
    assert.ok(s.includes(`<meta property="article:section" content="${en ? "Notes" : "Заметки"}">`), `${rel}: article section must be Notes`);
    assert.ok(s.includes(`<div class="pill"><span class="dot"></span> ${en ? "Notes" : "Заметки"} · Diagnorium</div>`), `${rel}: Notes pill is missing`);
    assert.ok(s.includes(en ? 'aria-label="Other notes"' : 'aria-label="Другие материалы"'), `${rel}: related Notes nav label is wrong`);
    const storyNav = (s.match(/<nav class="top-nav"[\s\S]*?<\/nav>/) || [""])[0];
    assert.ok(storyNav.includes(en ? '<a href="/en/notes/" aria-current="page">Notes</a>' : '<a href="/notes/" aria-current="page">Заметки</a>'), `${rel}: Notes nav link is missing or not current`);
    assert.ok(!storyNav.includes('href="/en/news/"') && !storyNav.includes('href="/en/guides/"') && !storyNav.includes('href="/news/"') && !storyNav.includes('href="/guides/"'), `${rel}: old News/Guides nav links are back`);
    assert.ok(s.includes(`<meta property="article:tag" content="${esc(v.tag)}">`), `${rel}: article tag`);
    assert.ok(s.includes(`<meta name="twitter:card" content="summary_large_image">`), `${rel}: twitter card`);
    assert.ok(s.includes(`<meta name="twitter:title" content="${esc(v.title)} — Diagnorium">`), `${rel}: twitter:title`);
    assert.ok(s.includes(`<meta name="twitter:description" content="${esc(v.description)}">`), `${rel}: twitter:description`);
    if (!hasCustomOg(post)) {
      assert.ok(s.includes(`<meta name="twitter:image" content="${newsOg[lang]}">`), `${rel}: twitter:image must be the news card`);
      assert.ok(s.includes(`<meta name="twitter:image:alt" content="${esc(newsOgAlt[lang])}">`), `${rel}: twitter:image:alt`);
    }

    // Hreflang, RSS and local assets.
    assert.ok(s.includes(`hreflang="ru" href="${ruUrl}"`), `${rel}: ru hreflang`);
    assert.ok(s.includes(`hreflang="en" href="${enUrl}"`), `${rel}: en hreflang`);
    assert.ok(s.includes(`hreflang="x-default" href="${enUrl}"`), `${rel}: x-default hreflang`);
    assert.ok((s.match(/rel="alternate" hreflang="x-default"/g) || []).length === 1, `${rel}: one x-default`);
    assert.ok(s.includes(`<link rel="alternate" type="application/rss+xml" title="Diagnorium — ${en ? "news archive" : "архив новостей"}" href="${en ? "/en/news/rss.xml" : "/news/rss.xml"}">`), `${rel}: RSS link title/target is wrong`);
    assert.match(s, /href="\/style\.css\?v=[0-9a-f]{12}"/, `${rel}: versioned style.css missing`);
    assert.ok(s.includes(`<p class="news-back"><a href="${en ? "/en/notes/" : "/notes/"}">← ${en ? "All notes" : "Все заметки"}</a></p>`), `${rel}: back link to Notes is missing`);
    assert.ok(s.includes(`<a href="${en ? "/en/notes/" : "/notes/"}">${en ? "All notes" : "Все заметки"}</a>`), `${rel}: All notes link is missing`);
    assert.ok(!s.includes(`href="${en ? "/en/news/" : "/news/"}"`), `${rel}: old News index link is back`);
    assert.ok(!/fetch\(|XMLHttpRequest/.test(s), `${rel}: unexpected data loading`);

    // Sharing: Telegram + one social network + copy-link button on this story's URL.
    assert.ok(s.includes("https://t.me/share/url?url="), `${rel}: Telegram share link missing`);
    assert.ok(s.includes(encodeURIComponent(canonical)), `${rel}: share links do not point at this story`);
    assert.ok(s.includes(en ? "https://twitter.com/intent/tweet?url=" : "https://vk.com/share.php?url="), `${rel}: social share link missing`);
    assert.ok(s.includes("data-share-copy"), `${rel}: copy-link button missing`);
    assert.ok(s.includes(`data-share-url="${canonical}"`), `${rel}: share URL missing/incorrect`);
    assert.ok(s.includes('class="news-share-status" role="status"'), `${rel}: share status should be announced`);
    assert.match(s, /src="\/assets\/share\.js\?v=[0-9a-f]{12}"/, `${rel}: versioned share.js missing`);
    assert.ok(s.includes("https://t.me/diagnorium"), `${rel}: Telegram channel link missing`);
    assert.match(s, /<script src="\/assets\/metrica\.js" defer><\/script>/, `${rel}: Metrica loader missing`);

    // Structured data: NewsArticle with this story's own headline/description + breadcrumbs.
    const ldMatch = s.match(/<script type="application\/ld\+json">\s*([\s\S]*?)\s*<\/script>/);
    assert.ok(ldMatch, `${rel}: JSON-LD missing`);
    const ld = JSON.parse(ldMatch[1]);
    assert.equal(ld["@context"], "https://schema.org");
    const article = ld["@graph"].find((x) => x["@type"] === "NewsArticle");
    assert.ok(article, `${rel}: NewsArticle missing`);
    assert.equal(article.url, canonical);
    assert.equal(article.headline, v.title);
    assert.equal(article.description, v.description);
    assert.equal(article.inLanguage, en ? "en-US" : "ru-RU");
    assert.equal(article.datePublished, `${post.date}T10:00:00+03:00`);
    assert.equal(article.mainEntityOfPage["@id"], canonical);
    assert.equal(article.articleSection, v.tag);
    assert.deepEqual(article.image, [expectedOg(post, lang).image], `${rel}: NewsArticle.image must be the story/news card`);
    assert.ok(article.publisher && article.publisher.logo, `${rel}: publisher/logo missing`);
    assert.equal(article.isPartOf?.["@id"], en ? "https://diagnorium.com/en/notes/" : "https://diagnorium.ru/notes/", `${rel}: NewsArticle.isPartOf must point at Notes`);
    assert.equal(article.isPartOf?.name, en ? "Notes — Diagnorium" : "Заметки — Diagnorium", `${rel}: NewsArticle.isPartOf name`);
    const storyBreadcrumb = ld["@graph"].find((x) => x["@type"] === "BreadcrumbList");
    assert.ok(storyBreadcrumb, `${rel}: BreadcrumbList missing`);
    assert.equal(storyBreadcrumb.itemListElement[1]?.name, en ? "Notes" : "Заметки", `${rel}: breadcrumb section name`);
    assert.equal(storyBreadcrumb.itemListElement[1]?.item, en ? "https://diagnorium.com/en/notes/" : "https://diagnorium.ru/notes/", `${rel}: breadcrumb section URL`);

    // Neighbour links: newer/older stories, the day archive and the index.
    const at = sorted.findIndex((p) => p.slug === post.slug);
    const newer = at > 0 ? sorted[at - 1] : null;
    const older = at >= 0 && at < sorted.length - 1 ? sorted[at + 1] : null;
    if (newer) assert.ok(s.includes(`href="${en ? "/en/news/" : "/news/"}${newer.slug}/"`), `${rel}: link to newer story ${newer.slug} missing`);
    if (older) assert.ok(s.includes(`href="${en ? "/en/news/" : "/news/"}${older.slug}/"`), `${rel}: link to older story ${older.slug} missing`);
    if (post.issue) assert.ok(s.includes(`href="${en ? "/en/news/" : "/news/"}${post.issue}/"`), `${rel}: link to archive ${post.issue} missing`);
  }
}

// --- Archive pages: old daily URLs stay alive and point to the split stories
for (const issue of data.issues) {
  for (const lang of ["ru", "en"]) {
    const en = lang === "en";
    const rel = en ? `en/news/${issue.slug}/index.html` : `news/${issue.slug}/index.html`;
    assert.ok(fs.existsSync(path.join(site, rel)), `${rel}: old daily URL is gone (404)`);
    const s = readSite(rel);
    const canonical = en ? `https://diagnorium.com/en/news/${issue.slug}/` : `https://diagnorium.ru/news/${issue.slug}/`;
    const ruUrl = `https://diagnorium.ru/news/${issue.slug}/`;
    const enUrl = `https://diagnorium.com/en/news/${issue.slug}/`;
    assert.ok(s.includes(`<link rel="canonical" href="${canonical}">`), `${rel}: canonical`);
    assert.ok(s.includes(`hreflang="ru" href="${ruUrl}"`), `${rel}: ru hreflang`);
    assert.ok(s.includes(`hreflang="en" href="${enUrl}"`), `${rel}: en hreflang`);
    assert.ok(s.includes(`hreflang="x-default" href="${enUrl}"`), `${rel}: x-default hreflang`);
    assert.ok(s.includes(`<meta property="og:type" content="website">`), `${rel}: og:type website`);
    assert.ok(s.includes(`<meta property="og:url" content="${canonical}">`), `${rel}: og:url`);
    assert.ok(s.includes(`<meta name="twitter:card" content="summary_large_image">`), `${rel}: twitter card`);
    assert.ok(s.includes(`<meta property="og:image" content="${newsOg[lang]}">`), `${rel}: og:image must be the news card`);
    assert.ok(s.includes(`<meta property="og:image:alt" content="${esc(newsOgAlt[lang])}">`), `${rel}: og:image:alt`);
    assert.ok(s.includes(`<meta property="og:image:width" content="1200">`), `${rel}: og:image:width`);
    assert.ok(s.includes(`<meta property="og:image:height" content="630">`), `${rel}: og:image:height`);
    assert.ok(s.includes(`<meta name="twitter:image" content="${newsOg[lang]}">`), `${rel}: twitter:image must be the news card`);
    assert.ok(s.includes(`<meta name="twitter:image:alt" content="${esc(newsOgAlt[lang])}">`), `${rel}: twitter:image:alt`);
    assert.ok(!s.includes(oldOg[lang]), `${rel}: old general OG image is back`);
    assert.ok(s.includes(`<link rel="alternate" type="application/rss+xml"`), `${rel}: RSS link`);
    assert.match(s, /href="\/style\.css\?v=[0-9a-f]{12}"/, `${rel}: versioned style.css missing`);
    assert.ok(!/fetch\(|XMLHttpRequest/.test(s), `${rel}: unexpected data loading`);
    // Old anchor #post-YYYY-MM-DD still resolves on the archive page.
    assert.ok(s.includes(`id="post-${issue.date}"`), `${rel}: old anchor post-${issue.date} missing`);
    assert.ok(s.includes(esc(issue[lang].title)), `${rel}: archive title missing`);
    assert.ok(s.includes(esc(issue[lang].lead)), `${rel}: archive lead missing`);
    assert.ok(s.includes(en ? "split into separate news stories" : "разделён на отдельные новости"), `${rel}: split notice missing`);
    for (const slug of issue.articles) {
      const post = postBySlug.get(slug);
      const href = en ? `/en/news/${slug}/` : `/news/${slug}/`;
      assert.ok(s.includes(`href="${href}"`), `${rel}: link to split story ${slug} missing`);
      assert.ok(s.includes(esc(post[lang].title)), `${rel}: split story title ${slug} missing`);
      assert.ok(s.includes(esc(post[lang].lead)), `${rel}: split story lead ${slug} missing`);
    }
    // The archive is a hub, not the old full digest: full story texts are not repeated here.
    for (const slug of issue.articles) {
      const post = postBySlug.get(slug);
      assert.ok(!s.includes(esc(post[lang].text)), `${rel}: full text of ${slug} is duplicated on the archive page`);
    }
    const ldMatch = s.match(/<script type="application\/ld\+json">\s*([\s\S]*?)\s*<\/script>/);
    assert.ok(ldMatch, `${rel}: JSON-LD missing`);
    const ld = JSON.parse(ldMatch[1]);
    const collection = ld["@graph"].find((x) => x["@type"] === "CollectionPage");
    assert.ok(collection, `${rel}: CollectionPage missing`);
    assert.equal(collection.url, canonical);
    assert.deepEqual((collection.hasPart || []).map((x) => x.url).sort(), issue.articles.map((slug) => (en ? "https://diagnorium.com/en/news/" : "https://diagnorium.ru/news/") + slug + "/").sort(), `${rel}: CollectionPage.hasPart mismatch`);
    const archiveBreadcrumb = ld["@graph"].find((x) => x["@type"] === "BreadcrumbList");
    assert.ok(archiveBreadcrumb, `${rel}: BreadcrumbList missing`);
    assert.equal(archiveBreadcrumb.itemListElement[1]?.name, en ? "Notes" : "Заметки", `${rel}: archive breadcrumb section name`);
    assert.equal(archiveBreadcrumb.itemListElement[1]?.item, en ? "https://diagnorium.com/en/notes/" : "https://diagnorium.ru/notes/", `${rel}: archive breadcrumb section URL`);
    assert.equal(collection.isPartOf?.["@id"], en ? "https://diagnorium.com/en/notes/" : "https://diagnorium.ru/notes/", `${rel}: archive CollectionPage.isPartOf must point at Notes`);
    assert.ok(s.includes(`<p class="news-back"><a href="${en ? "/en/notes/" : "/notes/"}">← ${en ? "All notes" : "Все заметки"}</a></p>`), `${rel}: archive back link to Notes is missing`);
    assert.ok(s.includes(`<a href="${en ? "/en/notes/" : "/notes/"}">${en ? "All notes" : "Все заметки"}</a>`), `${rel}: archive All notes link is missing`);
    assert.ok(s.includes(en ? "Diagnorium — news archive" : "Diagnorium — архив новостей"), `${rel}: archive RSS title is missing`);
    assert.ok(!s.includes(`href="${en ? "/en/news/" : "/news/"}"`), `${rel}: old News index link is back on an archive page`);
    if (en) {
      const withoutLangMenu = s.replace(/<details class="lang-switch">[\s\S]*?<\/details>/g, "");
      assert.doesNotMatch(withoutLangMenu, /[А-Яа-яЁё]/, `${rel}: Russian text left in the English archive`);
    }
  }
}

// --- Generated HTML files: exactly index + stories + archives, both languages
function walk(dir) {
  return fs.readdirSync(dir, { withFileTypes: true }).flatMap((entry) => {
    const full = path.join(dir, entry.name);
    return entry.isDirectory() ? walk(full) : [full];
  });
}
const generated = [...walk(newsRoot), ...walk(path.join(site, "en/news"))].filter((f) => f.endsWith("index.html"));
// B121: build-news writes only story pages, archive pages and RSS; the old
// /news/ and /guides/ indexes are removed and redirect to /notes/.
assert.equal(generated.length, data.posts.length * 2 + data.issues.length * 2, "unexpected/stale HTML pages under news/ (run node scripts/news/build-news.mjs)");
for (const rel of ["news/index.html", "en/news/index.html", "guides/index.html", "en/guides/index.html"]) {
  assert.equal(fs.existsSync(path.join(site, rel)), false, `${rel}: legacy section index must be removed (redirect to /notes/)`);
}

// --- B121: the single Notes index replaces the old News/Guides indexes ------
function notePagesFor(lang) {
  const out = [];
  for (const note of notesData.notes || []) {
    const body = lang === "en" ? note.body_en : note.body_ru;
    const dir = lang === "en" ? path.join("en", "notes") : "notes";
    if (body && fs.existsSync(path.join(site, "notes", body)) && fs.existsSync(path.join(site, dir, note.slug, "index.html"))) out.push(note);
  }
  return out;
}
for (const idx of [
  { rel: "notes/index.html", lang: "ru", title: "Заметки — Diagnorium", canonical: "https://diagnorium.ru/notes/", rss: "/news/rss.xml", allLabel: "Все заметки", og: "https://diagnorium.ru/og-image-ru.png", origin: "https://diagnorium.ru", prefix: "" },
  { rel: "en/notes/index.html", lang: "en", title: "Notes — Diagnorium", canonical: "https://diagnorium.com/en/notes/", rss: "/en/news/rss.xml", allLabel: "All notes", og: "https://diagnorium.com/og-image-en.png", origin: "https://diagnorium.com", prefix: "/en" },
]) {
  const en = idx.lang === "en";
  const s = readSite(idx.rel);
  assert.ok(s.includes(`<title>${idx.title}</title>`), `${idx.rel}: title`);
  assert.ok(s.includes(`<link rel="canonical" href="${idx.canonical}">`), `${idx.rel}: canonical`);
  assert.ok(s.includes('hreflang="ru" href="https://diagnorium.ru/notes/"'), `${idx.rel}: ru hreflang`);
  assert.ok(s.includes('hreflang="en" href="https://diagnorium.com/en/notes/"'), `${idx.rel}: en hreflang`);
  assert.ok(s.includes('hreflang="x-default" href="https://diagnorium.com/en/notes/"'), `${idx.rel}: x-default hreflang`);
  assert.ok(s.includes(`<h1>${en ? "Notes" : "Заметки"}</h1>`), `${idx.rel}: H1`);
  assert.ok(s.includes(`<p class="pill"><span class="dot"></span> ${en ? "Notes" : "Заметки"} · Diagnorium</p>`), `${idx.rel}: Notes pill`);
  assert.ok(s.includes(idx.allLabel), `${idx.rel}: all-notes heading missing`);
  assert.ok(s.includes(`<a href="${idx.rss}">RSS</a>`), `${idx.rel}: RSS anchor missing`);
  assert.ok(s.includes(`<link rel="alternate" type="application/rss+xml" title="Diagnorium — ${en ? "news archive" : "архив новостей"}" href="${idx.rss}">`), `${idx.rel}: RSS link title/target is wrong`);
  assert.ok(s.includes(`<meta property="og:image" content="${idx.og}">`), `${idx.rel}: og:image must be the general OG card`);
  assert.ok(s.includes(`<meta name="twitter:image" content="${idx.og}">`), `${idx.rel}: twitter:image must be the general OG card`);
  assert.ok(!s.includes("news-og-"), `${idx.rel}: old news-banner OG must not be used`);
  assert.ok(!s.includes('class="news-feed"') && !s.includes('class="news-day"') && !s.includes('class="news-materials"'), `${idx.rel}: old news feed markup is back`);
  assert.ok(!/Читать выпуск|Read the issue/.test(s), `${idx.rel}: old digest read label is back`);
  assert.ok(!/fetch\(|XMLHttpRequest/.test(s), `${idx.rel}: unexpected data loading`);
  const nav = (s.match(/<nav class="top-nav"[\s\S]*?<\/nav>/) || [""])[0];
  assert.ok(nav.includes(en ? '<a href="/en/notes/" aria-current="page">Notes</a>' : '<a href="/notes/" aria-current="page">Заметки</a>'), `${idx.rel}: Notes nav link must be current`);
  assert.ok(!/href="\/(?:en\/)?(?:news|guides)\/"/.test(nav), `${idx.rel}: old News/Guides nav links are back`);
  assert.doesNotMatch(nav, />\s*(?:Новости|Статьи|News|Guides)\s*</, `${idx.rel}: old section labels are back in the nav`);
  // Every archived story keeps its URL and appears as a news card.
  for (const post of data.posts) {
    const href = `${idx.prefix}/news/${post.slug}/`;
    const at = s.indexOf(`<h2><a href="${href}">`);
    assert.ok(at >= 0, `${idx.rel}: story card ${post.slug} is missing`);
    const cardStart = s.lastIndexOf('<article class="note-card note-card--news">', at);
    const card = s.slice(cardStart, s.indexOf("</article>", at));
    assert.ok(card.includes(`<h2><a href="${href}">${esc(post[idx.lang].title)}</a></h2>`), `${idx.rel}: story card ${post.slug} misses title`);
    assert.ok(card.includes(`datetime="${post.date}"`), `${idx.rel}: story card ${post.slug} misses date`);
    assert.ok(card.includes(esc(post[idx.lang].tag)), `${idx.rel}: story card ${post.slug} misses tag`);
    assert.ok(card.includes(esc(post[idx.lang].description || post[idx.lang].lead)), `${idx.rel}: story card ${post.slug} misses description`);
  }
  // Guides and authored notes are cards too (the Habr article is RU-only for now).
  for (const g of notesData.guides) {
    const href = en ? g.url_en : g.url_ru;
    assert.ok(s.includes(`<h2><a href="${href}">`), `${idx.rel}: guide card ${g.slug} is missing`);
  }
  const notePages = notePagesFor(idx.lang);
  for (const note of notePages) {
    assert.ok(s.includes(`<h2><a href="${idx.prefix}/notes/${note.slug}/">`), `${idx.rel}: note card ${note.slug} is missing`);
  }
  // Old daily issues stay reachable inside the archive <details>.
  const archiveStart = s.indexOf('class="notes-archive"');
  assert.ok(archiveStart >= 0, `${idx.rel}: issue archive details block is missing`);
  const archive = s.slice(archiveStart, s.indexOf("</details>", archiveStart));
  assert.ok(archive.includes(`<summary>${en ? "News archive — old daily issues" : "Архив новостей — старые выпуски"} · ${data.issues.length}</summary>`), `${idx.rel}: archive summary is wrong`);
  for (const issue of data.issues) {
    assert.ok(archive.includes(`href="${idx.prefix}/news/${issue.slug}/"`), `${idx.rel}: archive issue ${issue.slug} is missing`);
    assert.ok(archive.includes(`datetime="${issue.date}"`), `${idx.rel}: archive issue ${issue.slug} misses date`);
    assert.ok(archive.includes(esc(issue[idx.lang].title)), `${idx.rel}: archive issue ${issue.slug} misses title`);
  }
  // Card counts and ItemList cover every material of the Notes section.
  const expectedCount = notesData.guides.length + data.posts.length + notePages.length;
  assert.equal((s.match(/<article class="note-card note-card--/g) || []).length, expectedCount, `${idx.rel}: card count`);
  assert.equal((s.match(/<article class="note-card note-card--news">/g) || []).length, data.posts.length, `${idx.rel}: news card count`);
  assert.equal((s.match(/<article class="note-card note-card--guide">/g) || []).length, notesData.guides.length, `${idx.rel}: guide card count`);
  assert.equal((s.match(/<article class="note-card note-card--note">/g) || []).length, notePages.length, `${idx.rel}: authored note card count`);
  const ldMatch = s.match(/<script type="application\/ld\+json">\s*([\s\S]*?)\s*<\/script>/);
  assert.ok(ldMatch, `${idx.rel}: JSON-LD missing`);
  const graph = JSON.parse(ldMatch[1])["@graph"];
  const collection = graph.find((x) => x["@type"] === "CollectionPage");
  assert.ok(collection && collection.url === idx.canonical, `${idx.rel}: CollectionPage URL`);
  const list = graph.find((x) => x["@type"] === "ItemList");
  assert.ok(list, `${idx.rel}: ItemList JSON-LD is missing`);
  assert.equal(list.itemListElement.length, expectedCount, `${idx.rel}: ItemList count`);
  assert.deepEqual(list.itemListElement.map((x) => x.position), list.itemListElement.map((_, i) => i + 1), `${idx.rel}: ItemList positions`);
  const noteUrls = list.itemListElement.map((x) => x.url);
  for (const post of data.posts) assert.ok(noteUrls.includes(`${idx.origin}${idx.prefix}/news/${post.slug}/`), `${idx.rel}: ItemList misses story ${post.slug}`);
  for (const g of notesData.guides) assert.ok(noteUrls.includes(`${idx.origin}${en ? g.url_en : g.url_ru}`), `${idx.rel}: ItemList misses guide ${g.slug}`);
  for (const note of notePages) assert.ok(noteUrls.includes(`${idx.origin}${idx.prefix}/notes/${note.slug}/`), `${idx.rel}: ItemList misses note ${note.slug}`);
  // Old index files are gone and no retired index is linked here.
  for (const old of ["news/index.html", "en/news/index.html", "guides/index.html", "en/guides/index.html"]) {
    assert.equal(fs.existsSync(path.join(site, old)), false, `${old}: legacy section index must be removed`);
  }
  assert.ok(!s.includes('href="/news/"') && !s.includes('href="/guides/"') && !s.includes('href="/en/news/"') && !s.includes('href="/en/guides/"'), `${idx.rel}: link to a retired section index is back`);
}
assert.doesNotMatch(notesPageEn.replace(/<details class="lang-switch">[\s\S]*?<\/details>/g, ""), /[А-Яа-яЁё]/, "EN Notes index: Russian text left");

// --- RSS: one item per story, pointing at the story page (not a digest or fragment)
assert.match(rssRu, /<rss version="2\.0"/);
assert.match(rssEn, /<rss version="2\.0"/);
// B121: the RSS feeds remain the archived news feed, now presented as Notes.
assert.ok(rssRu.includes("<title>Diagnorium — Заметки</title>"), "RU RSS: channel title must be Notes");
assert.ok(rssEn.includes("<title>Diagnorium — Notes</title>"), "EN RSS: channel title must be Notes");
assert.ok(rssRu.includes("<link>https://diagnorium.ru/notes/</link>"), "RU RSS: channel link must point at /notes/");
assert.ok(rssEn.includes("<link>https://diagnorium.com/en/notes/</link>"), "EN RSS: channel link must point at /en/notes/");
assert.ok(rssRu.includes('<atom:link href="https://diagnorium.ru/news/rss.xml" rel="self" type="application/rss+xml"/>'), "RU RSS: self link must stay /news/rss.xml");
assert.ok(rssEn.includes('<atom:link href="https://diagnorium.com/en/news/rss.xml" rel="self" type="application/rss+xml"/>'), "EN RSS: self link must stay /en/news/rss.xml");
assert.ok(rssRu.includes("Заметки Diagnorium: инструкции, разборы, релизы и архив новостей"), "RU RSS: channel description must describe Notes");
assert.ok(rssEn.includes("Diagnorium Notes: guides, explainers, releases and archived news"), "EN RSS: channel description must describe Notes");
assert.doesNotMatch(rssRu, /<title>Diagnorium — Новости<\/title>/, "RU RSS: old News title is back");
assert.doesNotMatch(rssEn, /<title>Diagnorium — News<\/title>/, "EN RSS: old News title is back");
for (const [rss, lang] of [[rssRu, "ru"], [rssEn, "en"]]) {
  const items = (rss.match(/<item>/g) || []).length;
  assert.equal(items, data.posts.length, `RSS ${lang}: expected one item per story`);
  for (const post of data.posts) {
    const v = post[lang];
    const link = lang === "en" ? `https://diagnorium.com/en/news/${post.slug}/` : `https://diagnorium.ru/news/${post.slug}/`;
    const title = `<title>${esc(v.title).replaceAll("'", "&#39;")}</title>`;
    assert.ok(rss.includes(title), `RSS ${lang}: story title missing for ${post.slug}`);
    assert.ok(rss.includes(`<link>${link}</link>`), `RSS ${lang}: permanent link missing for ${post.slug}`);
    assert.ok(rss.includes(`<guid isPermaLink="true">${link}</guid>`), `RSS ${lang}: guid missing for ${post.slug}`);
    const decodedDesc = v.description.replaceAll("&", "&amp;").replaceAll("<", "&lt;").replaceAll(">", "&gt;").replaceAll('"', "&quot;").replaceAll("'", "&#39;");
    assert.ok(rss.includes(`<description>${decodedDesc}</description>`), `RSS ${lang}: own description missing for ${post.slug}`);
    assert.ok(rss.includes(`<category>${v.tag.replaceAll("&", "&amp;")}</category>`), `RSS ${lang}: tag missing for ${post.slug}`);
  }
  for (const issue of data.issues) {
    assert.ok(!rss.includes(`/news/${issue.slug}/</link>`), `RSS ${lang}: digest archive ${issue.slug} must not be an RSS item`);
  }
}
assert.doesNotMatch(rssRu + rssEn, /#post-\d{4}-\d{2}-\d{2}/, "RSS still uses fragment links");

// --- Sitemaps: every story AND every archive has its own URL, lastmod and alternates
for (const post of data.posts) {
  const ruUrl = `https://diagnorium.ru/news/${post.slug}/`;
  const enUrl = `https://diagnorium.com/en/news/${post.slug}/`;
  for (const [sitemap, rel, own, other] of [[sitemapRu, "sitemap.xml", ruUrl, enUrl], [sitemapEn, "sitemap-en.xml", enUrl, ruUrl]]) {
    const at = sitemap.indexOf(`<loc>${own}</loc>`);
    assert.ok(at >= 0, `${rel}: story ${own} missing`);
    const chunk = sitemap.slice(at, sitemap.indexOf("</url>", at) + 6);
    assert.ok(chunk.includes(`<lastmod>${post.date}</lastmod>`), `${rel}: story lastmod for ${post.slug}`);
    assert.ok(chunk.includes(`hreflang="ru" href="${ruUrl}"`), `${rel}: story ru alternate for ${post.slug}`);
    assert.ok(chunk.includes(`hreflang="en" href="${enUrl}"`), `${rel}: story en alternate for ${post.slug}`);
    assert.ok(chunk.includes(`hreflang="x-default" href="${enUrl}"`), `${rel}: story x-default for ${post.slug}`);
    assert.ok(chunk.includes(other), `${rel}: story other-language link for ${post.slug}`);
  }
}
for (const issue of data.issues) {
  const ruUrl = `https://diagnorium.ru/news/${issue.slug}/`;
  const enUrl = `https://diagnorium.com/en/news/${issue.slug}/`;
  for (const [sitemap, rel, own] of [[sitemapRu, "sitemap.xml", ruUrl], [sitemapEn, "sitemap-en.xml", enUrl]]) {
    const at = sitemap.indexOf(`<loc>${own}</loc>`);
    assert.ok(at >= 0, `${rel}: archive ${own} missing`);
    const chunk = sitemap.slice(at, sitemap.indexOf("</url>", at) + 6);
    assert.ok(chunk.includes(`<lastmod>${issue.date}</lastmod>`), `${rel}: archive lastmod for ${issue.slug}`);
    assert.ok(chunk.includes('hreflang="x-default"'), `${rel}: archive x-default for ${issue.slug}`);
  }
}
// B121: the News index loc is replaced by the Notes index, while every story
// and archive keeps its url.
for (const [rel, loc] of [["sitemap.xml", "https://diagnorium.ru/notes/"], ["sitemap-en.xml", "https://diagnorium.com/en/notes/"]]) {
  const s = readSite(rel);
  const at = s.indexOf(`<loc>${loc}</loc>`);
  assert.ok(at >= 0, `${rel}: Notes index loc missing`);
  const chunk = s.slice(at, s.indexOf("</url>", at) + 6);
  assert.ok(chunk.includes(`<lastmod>${data.posts[0].date}</lastmod>`), `${rel}: Notes index lastmod must match the latest story`);
  assert.ok(chunk.includes('hreflang="ru" href="https://diagnorium.ru/notes/"'), `${rel}: Notes ru alternate is missing`);
  assert.ok(chunk.includes('hreflang="en" href="https://diagnorium.com/en/notes/"'), `${rel}: Notes en alternate is missing`);
  assert.ok(chunk.includes('hreflang="x-default" href="https://diagnorium.com/en/notes/"'), `${rel}: Notes x-default is missing`);
  assert.doesNotMatch(s, /<loc>https:\/\/(?:diagnorium\.ru\/(?:news|guides)\/|diagnorium\.com\/en\/(?:news|guides)\/)<\/loc>/, `${rel}: retired News/Guides index loc is back`);
  assert.ok(s.includes("<!-- notes:pages:start -->") && s.includes("<!-- notes:pages:end -->"), `${rel}: notes:pages sitemap block is missing`);
}
// Authored note pages are listed in the sitemap of their language (RU-only notes only in sitemap.xml).
for (const note of notesData.notes || []) {
  for (const lang of ["ru", "en"]) {
    const body = lang === "en" ? note.body_en : note.body_ru;
    const pageRel = lang === "en" ? `en/notes/${note.slug}/index.html` : `notes/${note.slug}/index.html`;
    if (!body || !fs.existsSync(path.join(site, "notes", body)) || !fs.existsSync(path.join(site, pageRel))) continue;
    const sitemap = lang === "en" ? sitemapEn : sitemapRu;
    const own = lang === "en" ? `https://diagnorium.com/en/notes/${note.slug}/` : `https://diagnorium.ru/notes/${note.slug}/`;
    const at = sitemap.indexOf(`<loc>${own}</loc>`);
    assert.ok(at >= 0, `${lang}: note ${note.slug} is missing from the sitemap`);
    const chunk = sitemap.slice(at, sitemap.indexOf("</url>", at) + 6);
    assert.ok(chunk.includes(`<lastmod>${note.updated_at || note.date}</lastmod>`), `${lang}: note ${note.slug} lastmod`);
    assert.ok(chunk.includes('hreflang="ru"'), `${lang}: note ${note.slug} ru alternate`);
    assert.ok(chunk.includes('hreflang="x-default"'), `${lang}: note ${note.slug} x-default`);
  }
}
// The 1.8.0 release note is listed in both sitemaps with its own date and in
// llms.txt in both languages; earlier release notes remain alongside it.
for (const [file, sitemap, own] of [
  ["sitemap.xml", sitemapRu, `https://diagnorium.ru/notes/${releaseNoteSlug}/`],
  ["sitemap-en.xml", sitemapEn, `https://diagnorium.com/en/notes/${releaseNoteSlug}/`],
]) {
  const at = sitemap.indexOf(`<loc>${own}</loc>`);
  assert.ok(at >= 0, `${file}: 1.8.0 note is missing from the sitemap`);
  const chunk = sitemap.slice(at, sitemap.indexOf("</url>", at) + 6);
  assert.ok(chunk.includes("<lastmod>2026-12-30</lastmod>"), `${file}: 1.8.0 note lastmod must be 2026-12-30`);
  assert.ok(chunk.includes('hreflang="ru"'), `${file}: 1.8.0 note ru alternate`);
  assert.ok(chunk.includes('hreflang="en"'), `${file}: 1.8.0 note en alternate`);
  assert.ok(chunk.includes('hreflang="x-default"'), `${file}: 1.8.0 note x-default`);
}
for (const url of [`https://diagnorium.ru/notes/${releaseNoteSlug}/`, `https://diagnorium.com/en/notes/${releaseNoteSlug}/`]) {
  assert.ok(llms.includes(url), `llms.txt: 1.8.0 note ${url} is missing`);
}
assert.ok(sitemapRu.includes("2026-12-29-diagnorium-1-7-2/") && sitemapEn.includes("2026-12-29-diagnorium-1-7-2/"), "1.7.2 note must stay in both sitemaps");
assert.doesNotMatch(sitemapRu + sitemapEn, /news\/#post-|news\/[^<]*#post-/, "sitemap still uses fragment links");

// --- B121: the single Notes section replaces News/Guides in every locale nav --
const navNotes = [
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
for (const [rel, href, label] of navNotes) {
  const s = readSite(rel);
  const nav = (s.match(/<nav class="top-nav"[\s\S]*?<\/nav>/) || [""])[0];
  assert.ok(nav.includes(`<a href="${href}">${label}</a>`), `${rel}: top nav Notes link is missing`);
  assert.ok(!nav.includes('href="/en/news/"') && !nav.includes('href="/en/guides/"') && !nav.includes('href="news/"') && !nav.includes('href="guides/"'), `${rel}: old News/Guides nav links are back`);
  if (rel === "index.html" || rel === "en/index.html") {
    assert.doesNotMatch(nav, />\s*(?:Новости|Статьи|News|Guides)\s*</, `${rel}: old section labels are back in the nav`);
  }
}
for (const rel of ["news/index.html", "en/news/index.html", "guides/index.html", "en/guides/index.html"]) {
  assert.equal(fs.existsSync(path.join(site, rel)), false, `${rel}: legacy section index must be removed`);
}
for (const rel of ["notes/index.html", "en/notes/index.html"]) {
  assert.equal(fs.existsSync(path.join(site, rel)), true, `${rel}: Notes index is missing`);
}
assert.ok(sitemapRu.includes("<loc>https://diagnorium.ru/notes/</loc>"), "RU sitemap: Notes missing");
assert.ok(sitemapEn.includes("<loc>https://diagnorium.com/en/notes/</loc>"), "EN sitemap: Notes missing");
assert.ok(!sitemapRu.includes("<loc>https://diagnorium.ru/news/</loc>") && !sitemapRu.includes("<loc>https://diagnorium.ru/guides/</loc>"), "RU sitemap: retired News/Guides index is back");
assert.ok(!sitemapEn.includes("<loc>https://diagnorium.com/en/news/</loc>") && !sitemapEn.includes("<loc>https://diagnorium.com/en/guides/</loc>"), "EN sitemap: retired News/Guides index is back");
assert.ok(llms.includes("Notes (RU): https://diagnorium.ru/notes/"), "llms.txt: Notes (RU) section missing");
assert.ok(llms.includes("Notes (EN): https://diagnorium.com/en/notes/"), "llms.txt: Notes (EN) section missing");
assert.ok(llms.includes("News archive"), "llms.txt: news archive section missing");
assert.ok(llms.includes("Archived news stories"), "llms.txt: archived news stories section missing");

// --- llms.txt: all split stories, archives, no anchor links
for (const post of data.posts) {
  assert.ok(llms.includes(`https://diagnorium.ru/news/${post.slug}/`), `llms.txt: RU story ${post.slug} missing`);
  assert.ok(llms.includes(`https://diagnorium.com/en/news/${post.slug}/`), `llms.txt: EN story ${post.slug} missing`);
}
for (const issue of data.issues) {
  assert.ok(llms.includes(`https://diagnorium.ru/news/${issue.slug}/`), `llms.txt: RU archive ${issue.slug} missing`);
  assert.ok(llms.includes(`https://diagnorium.com/en/news/${issue.slug}/`), `llms.txt: EN archive ${issue.slug} missing`);
}
assert.ok(!llms.includes("news/#post-"), "llms.txt: old news anchor link is back");
assert.ok(!/Every news issue has a permanent page/.test(llms), "llms.txt: old digest-only wording is back");
// B121: every existing authored note page (including the RU-only Habr copy) is listed.
for (const note of notesData.notes || []) {
  for (const lang of ["ru", "en"]) {
    const body = lang === "en" ? note.body_en : note.body_ru;
    const pageRel = lang === "en" ? `en/notes/${note.slug}/index.html` : `notes/${note.slug}/index.html`;
    if (!body || !fs.existsSync(path.join(site, "notes", body)) || !fs.existsSync(path.join(site, pageRel))) continue;
    const url = lang === "en" ? `https://diagnorium.com/en/notes/${note.slug}/` : `https://diagnorium.ru/notes/${note.slug}/`;
    assert.ok(llms.includes(url), `llms.txt: note ${note.slug} (${lang}) is missing`);
  }
}

// --- The share script is tiny, local and does not touch the network.
const share = readSite("assets/share.js");
assert.match(share, /data-share-copy/);
assert.doesNotMatch(share, /fetch\(|XMLHttpRequest|sendBeacon/);
const homeShare = readSite("index.html");
assert.doesNotMatch(homeShare, /data-share-copy/, "copy-link widget is news-only");

// --- Internal link check for every generated news page (and old anchors)
const newsFiles = generated.map((f) => path.relative(site, f).replaceAll(path.sep, "/"));
const pages = new Map(newsFiles.map((rel) => [rel, readSite(rel)]));

// --- News OG cards: local 1200×630 PNGs, never the old general banner
for (const rel of ["news/news-og-ru.png", "en/news/news-og-en.png"]) {
  const buf = fs.readFileSync(path.join(site, rel));
  assert.equal(buf.readUInt32BE(16), 1200, `${rel}: OG width must be 1200`);
  assert.equal(buf.readUInt32BE(20), 630, `${rel}: OG height must be 630`);
  assert.ok(buf.length > 10000, `${rel}: OG card looks empty`);
}
for (const rel of newsFiles) {
  const s = pages.get(rel);
  assert.ok(!s.includes(oldOg.ru) && !s.includes(oldOg.en), `${rel}: old general OG image is back`);
  assert.ok(!s.includes("GO 0.3.0 PREVIEW"), `${rel}: old preview wording is back`);
}

function resolveInternal(href, fromRel) {
  let raw = href.replaceAll("&amp;", "&");
  const url = new URL(raw, `https://diagnorium.ru/${fromRel}`);
  if (url.origin !== "https://diagnorium.ru") return null;
  let rel = decodeURIComponent(url.pathname).replace(/^\/+/, "");
  if (rel === "") rel = "index.html";
  else if (rel.endsWith("/")) rel += "index.html";
  else {
    const asFile = path.join(site, rel);
    if (!fs.existsSync(asFile)) rel += "/index.html";
  }
  return { rel, hash: url.hash.slice(1) };
}
let checkedLinks = 0;
for (const rel of newsFiles) {
  const s = pages.get(rel);
  for (const m of s.matchAll(/\bhref="([^"]+)"/g)) {
    const href = m[1];
    if (/^(?:https?:|mailto:|tel:|javascript:)/.test(href) || href.startsWith("//")) continue;
    const target = resolveInternal(href, rel);
    assert.ok(target, `${rel}: could not resolve link ${href}`);
    const file = path.join(site, target.rel);
    assert.ok(fs.existsSync(file), `${rel}: broken internal link ${href} -> ${target.rel}`);
    if (target.hash) {
      const targetHtml = pages.get(target.rel) ?? fs.readFileSync(file, "utf8");
      const needle = `id="${target.hash}"`;
      assert.ok(targetHtml.includes(needle), `${rel}: broken anchor ${href} (${needle} not in ${target.rel})`);
      checkedLinks += 1;
    }
    checkedLinks += 1;
  }
}
// Old daily links from the split: /news/<digest>/#post-YYYY-MM-DD must resolve to the archive anchor.
for (const issue of data.issues) {
  for (const rel of [`news/${issue.slug}/index.html`, `en/news/${issue.slug}/index.html`]) {
    assert.ok(readSite(rel).includes(`id="post-${issue.date}"`), `${rel}: old anchor #post-${issue.date} missing`);
  }
}

console.log(`Notes/news archive regression: OK (${data.posts.length} archived stories, ${data.issues.length} archive issue(s), ${newsFiles.length} news pages, ${checkedLinks} internal links/anchors, Notes index RU/EN, latest ${data.posts[0].date})`);
