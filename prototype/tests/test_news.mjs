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
  ru: "Новости Diagnorium — Windows, Linux и Rust, версия 1.6.0",
  en: "Diagnorium News — Windows, Linux and Rust, version 1.6.0",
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

const newsPage = readSite("news/index.html");
const newsPageEn = readSite("en/news/index.html");
const rssRu = readSite("news/rss.xml");
const rssEn = readSite("en/news/rss.xml");
const sitemapRu = readSite("sitemap.xml");
const sitemapEn = readSite("sitemap-en.xml");
const llms = readSite("llms.txt");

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
  // The feed is an index of separate stories: a day anchor for old links, a card and a permanent link.
  for (const [page, lang] of [[newsPage, "ru"], [newsPageEn, "en"]]) {
    const rel = lang === "en" ? "en/news/index.html" : "news/index.html";
    assert.ok(page.includes(`id="post-${post.date}"`), `${rel}: day anchor post-${post.date} missing`);
    assert.ok(page.includes(`id="post-${post.slug}"`), `${rel}: card anchor post-${post.slug} missing`);
    const start = page.indexOf(`id="post-${post.slug}"`);
    const card = page.slice(start, page.indexOf("</article>", start));
    const href = lang === "en" ? `/en/news/${post.slug}/` : `/news/${post.slug}/`;
    assert.ok(card.includes(`href="${href}"`), `${rel}: card misses permanent link to ${post.slug}`);
    assert.ok(card.includes(`datetime="${post.date}"`), `${rel}: card ${post.slug} misses date`);
    assert.ok(card.includes(esc(post[lang].tag)), `${rel}: card ${post.slug} misses tag`);
    assert.ok(card.includes(esc(post[lang].title)), `${rel}: card ${post.slug} misses title`);
    assert.ok(card.includes(esc(post[lang].lead)), `${rel}: card ${post.slug} misses lead`);
    assert.ok(card.includes(lang === "en" ? "Read" : "Читать"), `${rel}: card ${post.slug} misses read link`);
    assert.ok(card.includes('aria-hidden="true">→</span>'), `${rel}: card ${post.slug} misses arrow`);
    assert.ok(card.includes('class="news-reading-time"'), `${rel}: card ${post.slug} misses reading time`);
    assert.ok(card.includes(lang === "en" ? "min read" : "мин чтения"), `${rel}: card ${post.slug} misses reading time label`);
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
    assert.ok(s.includes(`<meta property="article:section" content="${en ? "News" : "Новости"}">`), `${rel}: article section`);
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
    assert.ok(s.includes(`<link rel="alternate" type="application/rss+xml"`), `${rel}: RSS link`);
    assert.ok(s.includes(`href="${en ? "/en/news/rss.xml" : "/news/rss.xml"}"`), `${rel}: RSS self link`);
    assert.match(s, /href="\/style\.css\?v=[0-9a-f]{12}"/, `${rel}: versioned style.css missing`);
    assert.ok(s.includes(`href="${en ? "/en/news/" : "/news/"}"`), `${rel}: back link to the news index missing`);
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
    assert.ok(ld["@graph"].some((x) => x["@type"] === "BreadcrumbList"), `${rel}: BreadcrumbList missing`);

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
    assert.ok(ld["@graph"].some((x) => x["@type"] === "BreadcrumbList"), `${rel}: BreadcrumbList missing`);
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
assert.equal(generated.length, 2 + data.posts.length * 2 + data.issues.length * 2, "unexpected/stale HTML pages under news/ (run node scripts/news/build-news.mjs)");

// --- News index pages: heading, canonical, hreflang, RSS, materials, no digest wording
for (const [rel, canonical, heading, readLabel] of [
  ["news/index.html", "https://diagnorium.ru/news/", "<h1>Новости</h1>", "Читать"],
  ["en/news/index.html", "https://diagnorium.com/en/news/", "<h1>News</h1>", "Read"],
]) {
  const s = readSite(rel);
  const en = rel.startsWith("en/");
  const lang = en ? "en" : "ru";
  const prefix = en ? "/en/news/" : "/news/";
  assert.ok(s.includes(heading), `${rel}: understandable heading missing`);
  assert.ok(s.includes(`<link rel="canonical" href="${canonical}">`), `${rel}: canonical`);
  assert.ok(s.includes('hreflang="ru" href="https://diagnorium.ru/news/"'), `${rel}: ru hreflang`);
  assert.ok(s.includes('hreflang="en" href="https://diagnorium.com/en/news/"'), `${rel}: en hreflang`);
  assert.ok(s.includes('hreflang="x-default" href="https://diagnorium.com/en/news/"'), `${rel}: x-default hreflang`);
  assert.match(s, /<link rel="alternate" type="application\/rss\+xml"/, `${rel}: RSS link`);
  assert.ok(s.includes('href="/news/rss.xml"') || s.includes('href="/en/news/rss.xml"'), `${rel}: RSS anchor missing`);
  assert.ok(s.includes("https://t.me/diagnorium"), `${rel}: Telegram link missing`);
  assert.match(s, /href="\/style\.css\?v=[0-9a-f]{12}"/, `${rel}: versioned style.css missing`);
  assert.ok(!/fetch\(|XMLHttpRequest/.test(s), `${rel}: unexpected data loading`);
  // News-specific OG card instead of the old general banner.
  assert.ok(s.includes(`<meta property="og:image" content="${newsOg[lang]}">`), `${rel}: og:image must be the news card`);
  assert.ok(s.includes(`<meta property="og:image:alt" content="${esc(newsOgAlt[lang])}">`), `${rel}: og:image:alt`);
  assert.ok(s.includes(`<meta property="og:image:width" content="1200">`), `${rel}: og:image:width`);
  assert.ok(s.includes(`<meta property="og:image:height" content="630">`), `${rel}: og:image:height`);
  assert.ok(s.includes(`<meta name="twitter:image" content="${newsOg[lang]}">`), `${rel}: twitter:image must be the news card`);
  assert.ok(s.includes(`<meta name="twitter:image:alt" content="${esc(newsOgAlt[lang])}">`), `${rel}: twitter:image:alt`);
  assert.ok(!s.includes(oldOg[lang]), `${rel}: old general OG image is back`);
  assert.ok(s.includes('class="news-materials" id="news-materials"'), `${rel}: materials block missing`);
  assert.ok(s.includes('id="news-materials-title"'), `${rel}: materials heading missing`);
  assert.ok(!s.includes("Читать выпуск") && !s.includes("Read the issue"), `${rel}: old digest read label is back`);
  assert.ok(!/news-day[\s\S]*?новостей/.test(s), `${rel}: item-count label is back`);
  // Cards are separate articles, not one digest card per date: one featured story + a 2/1-column grid.
  const cardTags = s.match(/<article class="news-post news-post-card(?:\s+news-featured)?"/g) || [];
  assert.equal(cardTags.length, data.posts.length, `${rel}: card count must match separate stories`);
  const featuredIds = [...s.matchAll(/<article class="news-post news-post-card news-featured" id="post-([^"]+)"/g)].map((m) => m[1]);
  assert.deepEqual(featuredIds, [sorted[0].slug], `${rel}: exactly the newest story must be the full-width featured card`);
  assert.ok(s.includes('data-featured="true"'), `${rel}: featured marker missing`);
  assert.equal((s.match(new RegExp(`>${readLabel} <span aria-hidden="true">→</span>`, "g")) || []).length, data.posts.length, `${rel}: read links must match separate stories`);
  const dates = [...new Set(data.posts.map((p) => p.date))].sort((a, b) => b.localeCompare(a));
  const dayIds = [...s.matchAll(/<section class="news-day" id="post-(\d{4}-\d{2}-\d{2})"/g)].map((m) => m[1]);
  assert.deepEqual(dayIds, dates, `${rel}: day groups changed`);
  assert.equal((s.match(/<div class="news-grid">/g) || []).length, dates.length, `${rel}: every day needs a card grid`);
  assert.match(s, /\.news-grid\{display:grid;grid-template-columns:repeat\(2,minmax\(0,1fr\)\)/, `${rel}: two-column feed grid missing`);
  const mobileCss = s.slice(s.indexOf("@media(max-width:700px){"));
  assert.ok(s.includes("@media(max-width:700px){") && mobileCss.includes(".news-grid{grid-template-columns:1fr}"), `${rel}: one-column mobile grid missing`);
  // Each day heading links to its archive issue.
  const issueByDate = new Map(data.issues.map((i) => [i.date, i]));
  for (const date of dates) {
    const issue = issueByDate.get(date);
    if (!issue) continue;
    assert.ok(
      s.includes(`<a class="news-day-archive" href="${prefix}${issue.slug}/">${en ? "Issue archive" : "Выпуск-архив"} `),
      `${rel}: day ${date} misses the archive link to ${issue.slug}`,
    );
  }
  // Explicit archive block: every daily issue with date, title, story count and archive URL.
  const archiveStart = s.indexOf('class="news-archives" id="news-archive"');
  assert.ok(archiveStart >= 0, `${rel}: issue archive block missing`);
  const archive = s.slice(archiveStart, s.indexOf("</section>", archiveStart));
  assert.ok(archive.includes(`<h2 id="news-archive-title">${en ? "Issue archive" : "Архив выпусков"}</h2>`), `${rel}: archive block heading missing`);
  for (const issue of data.issues) {
    assert.ok(archive.includes(`href="${prefix}${issue.slug}/"`), `${rel}: archive block misses the link to ${issue.slug}`);
    assert.ok(archive.includes(`datetime="${issue.date}"`), `${rel}: archive block misses the date for ${issue.slug}`);
    assert.ok(archive.includes(esc(issue[lang].title)), `${rel}: archive block misses the title for ${issue.slug}`);
    assert.ok(archive.includes(storyCountLabel(issue.articles.length, lang)), `${rel}: archive block misses the story count for ${issue.slug}`);
  }
  for (const post of data.posts) {
    const href = rel.startsWith("en/") ? `/en/news/${post.slug}/` : `/news/${post.slug}/`;
    assert.ok(s.includes(`href="${href}"`), `${rel}: missing story link ${href}`);
  }
}
assert.ok(newsPage.includes('href="/#scope-title"'), "RU news index: capabilities link missing");
assert.ok(newsPage.includes('href="/report/?demo=1"'), "RU news index: example report link missing");
assert.ok(newsPage.includes('href="/beyond-windows/"'), "RU news index: Beyond Windows link missing");
assert.ok(newsPage.includes("https://github.com/martiyanov/diagnorium-go"), "RU news index: source link missing");
assert.ok(newsPage.includes('href="/news/2026-12-25-aida64-vs-diagnorium/"'), "RU news index: comparison material link missing");
assert.ok(newsPageEn.includes('href="/en/#scope-title"'), "EN news index: capabilities link missing");
assert.ok(newsPageEn.includes('href="/en/report/?demo=1"'), "EN news index: example report link missing");
assert.ok(newsPageEn.includes('href="/en/beyond-windows/"'), "EN news index: Beyond Windows link missing");
assert.ok(newsPageEn.includes('href="/en/news/2026-12-25-aida64-vs-diagnorium/"'), "EN news index: comparison material link missing");
assert.doesNotMatch(newsPageEn.replace(/<details class="lang-switch">[\s\S]*?<\/details>/g, ""), /[А-Яа-яЁё]/, "EN news index: Russian text left");

// --- RSS: one item per story, pointing at the story page (not a digest or fragment)
assert.match(rssRu, /<rss version="2\.0"/);
assert.match(rssEn, /<rss version="2\.0"/);
for (const [rss, lang] of [[rssRu, "ru"], [rssEn, "en"]]) {
  const items = (rss.match(/<item>/g) || []).length;
  assert.equal(items, data.posts.length, `RSS ${lang}: expected one item per story`);
  for (const post of data.posts) {
    const v = post[lang];
    const link = lang === "en" ? `https://diagnorium.com/en/news/${post.slug}/` : `https://diagnorium.ru/news/${post.slug}/`;
    const title = `<title>${esc(v.title).replaceAll("'", "&apos;")}</title>`;
    assert.ok(rss.includes(title), `RSS ${lang}: story title missing for ${post.slug}`);
    assert.ok(rss.includes(`<link>${link}</link>`), `RSS ${lang}: permanent link missing for ${post.slug}`);
    assert.ok(rss.includes(`<guid isPermaLink="true">${link}</guid>`), `RSS ${lang}: guid missing for ${post.slug}`);
    const decodedDesc = v.description.replaceAll("&", "&amp;").replaceAll("<", "&lt;").replaceAll(">", "&gt;").replaceAll('"', "&quot;").replaceAll("'", "&apos;");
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
for (const [rel, loc] of [["sitemap.xml", "https://diagnorium.ru/news/"], ["sitemap-en.xml", "https://diagnorium.com/en/news/"]]) {
  const s = readSite(rel);
  const at = s.indexOf(`<loc>${loc}</loc>`);
  assert.ok(at >= 0, `${rel}: news loc missing`);
  const lastmod = (s.slice(at).match(/<lastmod>([^<]+)<\/lastmod>/) || [])[1];
  assert.equal(lastmod, data.posts[0].date, `${rel}: news lastmod must match the latest story`);
}
assert.doesNotMatch(sitemapRu + sitemapEn, /news\/#post-|news\/[^<]*#post-/, "sitemap still uses fragment links");

// --- Discoverability: news stays in the top nav of all nine home locales
const navNews = [
  ["index.html", "news/", "Новости"],
  ["en/index.html", "news/", "News"],
  ["es/index.html", "/en/news/", "Noticias"],
  ["zh-cn/index.html", "/en/news/", "新闻"],
  ["hi/index.html", "/en/news/", "समाचार"],
  ["ar/index.html", "/en/news/", "أخبار"],
  ["pt-br/index.html", "/en/news/", "Notícias"],
  ["de/index.html", "/en/news/", "Nachrichten"],
  ["ja/index.html", "/en/news/", "ニュース"],
];
for (const [rel, href, label] of navNews) {
  const nav = (readSite(rel).match(/<nav class="top-nav"[\s\S]*?<\/nav>/) || [""])[0];
  assert.ok(nav.includes(`<a href="${href}">${label}</a>`), `${rel}: top nav news link missing`);
}
assert.ok(readSite("index.html").includes('<a href="news/">Новости</a>'), "RU home: news link missing");
assert.ok(readSite("en/index.html").includes('<a href="news/">News</a>'), "EN home: news link missing");
assert.ok(sitemapRu.includes("<loc>https://diagnorium.ru/news/</loc>"), "RU sitemap: news missing");
assert.ok(sitemapEn.includes("<loc>https://diagnorium.com/en/news/</loc>"), "EN sitemap: news missing");
assert.ok(llms.includes("https://diagnorium.ru/news/"), "llms.txt: news missing");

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

console.log(`News regression: OK (${data.posts.length} separate stories, ${data.issues.length} archive issue(s), ${newsFiles.length} news pages, ${checkedLinks} internal links/anchors, latest ${data.posts[0].date})`);
