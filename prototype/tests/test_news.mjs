import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const here = path.dirname(fileURLToPath(import.meta.url));
const repo = path.resolve(here, "..", "..");
const site = path.join(repo, "landing", "diagnorium");
const read = (rel) => fs.readFileSync(path.join(repo, rel), "utf8");
const readSite = (rel) => fs.readFileSync(path.join(site, rel), "utf8");

const data = JSON.parse(readSite("news/posts.json"));
assert.ok(Array.isArray(data.posts) && data.posts.length >= 1, "news/posts.json has no posts");
assert.match(data.updated, /^\d{4}-\d{2}-\d{2}$/);

const newsPage = readSite("news/index.html");
const newsPageEn = readSite("en/news/index.html");
const rssRu = readSite("news/rss.xml");
const rssEn = readSite("en/news/rss.xml");
const sitemapRu = readSite("sitemap.xml");
const sitemapEn = readSite("sitemap-en.xml");
const llms = readSite("llms.txt");

const slugRe = /^[a-z0-9]+(?:-[a-z0-9]+)*$/;
const seenSlugs = new Set();
let prev = "9999-99-99";
for (const post of data.posts) {
  assert.match(post.date, /^\d{4}-\d{2}-\d{2}$/, `${post.date}: bad date`);
  assert.ok(post.date <= prev, "posts must be sorted newest first");
  prev = post.date;
  assert.match(post.slug || "", slugRe, `${post.date}: slug missing or invalid`);
  assert.ok(post.slug.length <= 80, `${post.date}: slug too long`);
  assert.ok(!seenSlugs.has(post.slug), `${post.date}: duplicate slug ${post.slug}`);
  seenSlugs.add(post.slug);
  for (const lang of ["ru", "en"]) {
    const v = post[lang];
    assert.ok(v && v.title && v.lead, `${post.date}/${lang}: title/lead missing`);
    if (v.description !== undefined) {
      assert.ok(typeof v.description === "string" && v.description.length >= 80 && v.description.length <= 170, `${post.date}/${lang}: description must be 80–170 chars`);
      assert.doesNotMatch(v.description, /[<>]/, `${post.date}/${lang}: description must be plain text`);
    }
    assert.ok(Array.isArray(v.items) && v.items.length >= 1 && v.items.length <= 3, `${post.date}/${lang}: expected 1–3 items`);
    for (const item of v.items) {
      assert.ok(item.title && item.text, `${post.date}/${lang}: item text missing`);
      assert.ok(item.sources.length >= 1, `${post.date}/${lang}: no sources`);
      for (const src of item.sources) {
        assert.match(src.url, /^https:\/\//, `${post.date}/${lang}: source is not https`);
        assert.ok(src.label, `${post.date}/${lang}: source label missing`);
      }
    }
  }
  // The feed is an index: an anchor for old links, a card and a permanent link.
  assert.ok(newsPage.includes(`id="post-${post.date}"`), `RU page misses post-${post.date}`);
  assert.ok(newsPageEn.includes(`id="post-${post.date}"`), `EN page misses post-${post.date}`);
  assert.ok(newsPage.includes(post.ru.title.replaceAll("&", "&amp;")), `RU page misses title ${post.date}`);
  assert.ok(newsPageEn.includes(post.en.title.replaceAll("&", "&amp;")), `EN page misses title ${post.date}`);

  for (const lang of ["ru", "en"]) {
    const en = lang === "en";
    const v = post[lang];
    const dir = en ? `en/news/${post.slug}` : `news/${post.slug}`;
    const rel = `${dir}/index.html`;
    assert.ok(fs.existsSync(path.join(site, dir, "index.html")), `${rel}: permanent page missing`);
    const s = readSite(rel);
    const canonical = en ? `https://diagnorium.com/en/news/${post.slug}/` : `https://diagnorium.ru/news/${post.slug}/`;
    const ruUrl = `https://diagnorium.ru/news/${post.slug}/`;
    const enUrl = `https://diagnorium.com/en/news/${post.slug}/`;
    const href = en ? `/en/news/${post.slug}/` : `/news/${post.slug}/`;

    // Both language versions of the feed link to this permanent page.
    assert.ok((en ? newsPageEn : newsPage).includes(`href="${href}"`), `${lang}: feed misses permanent link to ${post.slug}`);
    assert.ok((en ? newsPageEn : newsPage).includes(href), `${lang}: feed misses ${href}`);
    assert.ok(s.includes(`<article class="news-article" id="post-${post.date}"`), `${rel}: article container/id missing`);

    // Full text lives on the permanent page, with no data loading.
    assert.ok(s.includes(v.title.replaceAll("&", "&amp;")), `${rel}: title missing`);
    assert.ok(s.includes(v.lead.slice(0, 40).replaceAll("&", "&amp;")), `${rel}: lead missing`);
    for (const item of v.items) {
      assert.ok(s.includes(item.title.replaceAll("&", "&amp;")), `${rel}: item title missing`);
      assert.ok(s.includes(item.text.slice(0, 60).replaceAll("&", "&amp;")), `${rel}: item text missing`);
      for (const src of item.sources) assert.ok(s.includes(src.url.replaceAll("&", "&amp;")), `${rel}: source link missing`);
    }
    assert.ok(s.includes(`<link rel="canonical" href="${canonical}">`), `${rel}: canonical`);
    assert.ok(s.includes(`<meta property="og:type" content="article">`), `${rel}: og:type article`);
    assert.ok(s.includes(`<meta property="og:url" content="${canonical}">`), `${rel}: og:url`);
    assert.ok(s.includes(`<meta property="og:title"`), `${rel}: og:title`);
    assert.ok(s.includes(`<meta property="og:description"`), `${rel}: og:description`);
    assert.ok(s.includes(`<meta property="og:image" content="https://diagnorium.${en ? "com" : "ru"}/og-image-${en ? "en" : "ru"}.png">`), `${rel}: og:image`);
    assert.ok(s.includes(`<meta property="og:image:width" content="1200">`), `${rel}: og:image:width`);
    assert.ok(s.includes(`<meta property="article:published_time" content="${post.date}T10:00:00+03:00">`), `${rel}: published time`);
    assert.ok(s.includes(`<meta name="twitter:card" content="summary_large_image">`), `${rel}: twitter card`);
    assert.ok(s.includes(`hreflang="ru" href="${ruUrl}"`), `${rel}: ru hreflang`);
    assert.ok(s.includes(`hreflang="en" href="${enUrl}"`), `${rel}: en hreflang`);
    assert.ok(s.includes(`hreflang="x-default" href="${enUrl}"`), `${rel}: x-default hreflang`);
    assert.ok((s.match(/rel="alternate" hreflang="x-default"/g) || []).length === 1, `${rel}: one x-default`);
    assert.ok(s.includes(`<link rel="alternate" type="application/rss+xml"`), `${rel}: RSS link`);
    assert.match(s, /href="\/style\.css\?v=[0-9a-f]{12}"/, `${rel}: versioned style.css missing`);
    assert.ok(s.includes(`href="${en ? "/en/news/" : "/news/"}"`), `${rel}: back link to the news index missing`);
    assert.ok(!/fetch\(|XMLHttpRequest/.test(s), `${rel}: unexpected data loading`);

    // Sharing: Telegram + one social network + copy-link button (progressive enhancement).
    assert.ok(s.includes("https://t.me/share/url?url="), `${rel}: Telegram share link missing`);
    assert.ok(s.includes(en ? "https://twitter.com/intent/tweet?url=" : "https://vk.com/share.php?url="), `${rel}: social share link missing`);
    assert.ok(s.includes("data-share-copy"), `${rel}: copy-link button missing`);
    assert.ok(s.includes("data-share-url="), `${rel}: share URL missing`);
    assert.ok(s.includes('class="news-share-status" role="status"'), `${rel}: share status should be announced`);
    assert.match(s, /src="\/assets\/share\.js\?v=[0-9a-f]{12}"/, `${rel}: versioned share.js missing`);
    assert.ok(s.includes("https://t.me/diagnorium"), `${rel}: Telegram channel link missing`);
    assert.match(s, /<script src="\/assets\/metrica\.js" defer><\/script>/, `${rel}: Metrica loader missing`);

    // Structured data: NewsArticle + breadcrumbs in JSON-LD.
    const ldMatch = s.match(/<script type="application\/ld\+json">\s*([\s\S]*?)\s*<\/script>/);
    assert.ok(ldMatch, `${rel}: JSON-LD missing`);
    const ld = JSON.parse(ldMatch[1]);
    assert.equal(ld["@context"], "https://schema.org");
    const article = ld["@graph"].find((x) => x["@type"] === "NewsArticle");
    assert.ok(article, `${rel}: NewsArticle missing`);
    assert.equal(article.url, canonical);
    assert.equal(article.headline, v.title);
    assert.equal(article.inLanguage, en ? "en-US" : "ru-RU");
    assert.equal(article.datePublished, `${post.date}T10:00:00+03:00`);
    assert.equal(article.mainEntityOfPage["@id"], canonical);
    assert.ok(article.publisher && article.publisher.logo, `${rel}: publisher/logo missing`);
    assert.ok(ld["@graph"].some((x) => x["@type"] === "BreadcrumbList"), `${rel}: BreadcrumbList missing`);

    // The index has no full article text; each issue is reachable from it.
    if (en) {
      const withoutLangMenu = s.replace(/<details class="lang-switch">[\s\S]*?<\/details>/g, "");
      assert.doesNotMatch(withoutLangMenu, /[А-Яа-яЁё]/, `${rel}: Russian text left in the English article`);
    }
  }
}

// News index pages: canonical, hreflang, feed link, root stylesheet, no data loading.
for (const [rel, canonical] of [["news/index.html", "https://diagnorium.ru/news/"], ["en/news/index.html", "https://diagnorium.com/en/news/"]]) {
  const s = readSite(rel);
  assert.ok(s.includes(`<link rel="canonical" href="${canonical}">`), `${rel}: canonical`);
  assert.ok(s.includes('hreflang="ru" href="https://diagnorium.ru/news/"'), `${rel}: ru hreflang`);
  assert.ok(s.includes('hreflang="en" href="https://diagnorium.com/en/news/"'), `${rel}: en hreflang`);
  assert.ok(s.includes('hreflang="x-default" href="https://diagnorium.com/en/news/"'), `${rel}: x-default hreflang`);
  assert.match(s, /<link rel="alternate" type="application\/rss\+xml"/, `${rel}: RSS link`);
  assert.match(s, /href="\/style\.css\?v=[0-9a-f]{12}"/, `${rel}: versioned style.css missing`);
  assert.ok(!/fetch\(|XMLHttpRequest/.test(s), `${rel}: unexpected data loading`);
  assert.ok(s.includes('class="news-materials" id="news-materials"'), `${rel}: materials block missing`);
  assert.ok(s.includes('id="news-materials-title"'), `${rel}: materials heading missing`);
}
assert.ok(newsPage.includes('href="/#scope-title"'), "RU news index: capabilities link missing");
assert.ok(newsPage.includes('href="/report/?demo=1"'), "RU news index: example report link missing");
assert.ok(newsPage.includes('href="/beyond-windows/"'), "RU news index: Beyond Windows link missing");
assert.ok(newsPage.includes("https://github.com/martiyanov/diagnorium-go"), "RU news index: source link missing");
assert.ok(newsPageEn.includes('href="/en/#scope-title"'), "EN news index: capabilities link missing");
assert.ok(newsPageEn.includes('href="/en/report/?demo=1"'), "EN news index: example report link missing");
assert.ok(newsPageEn.includes('href="/en/beyond-windows/"'), "EN news index: Beyond Windows link missing");
assert.doesNotMatch(newsPageEn.replace(/<details class="lang-switch">[\s\S]*?<\/details>/g, ""), /[А-Яа-яЁё]/, "EN news index: Russian text left");

// RSS must point to permanent pages, not fragments.
assert.match(rssRu, /<rss version="2\.0"/);
assert.match(rssEn, /<rss version="2\.0"/);
for (const post of data.posts) {
  for (const [rss, lang] of [[rssRu, "ru"], [rssEn, "en"]]) {
    const link = lang === "en" ? `https://diagnorium.com/en/news/${post.slug}/` : `https://diagnorium.ru/news/${post.slug}/`;
    assert.ok(rss.includes(`<link>${link}</link>`), `RSS ${lang}: permanent link missing for ${post.slug}`);
    assert.ok(rss.includes(`<guid isPermaLink="true">${link}</guid>`), `RSS ${lang}: guid missing for ${post.slug}`);
  }
}
assert.doesNotMatch(rssRu + rssEn, /#post-\d{4}-\d{2}-\d{2}/, "RSS still uses fragment links");

// Sitemaps: every article has its own URL, lastmod and ru/en/x-default alternates.
for (const post of data.posts) {
  const ruUrl = `https://diagnorium.ru/news/${post.slug}/`;
  const enUrl = `https://diagnorium.com/en/news/${post.slug}/`;
  for (const [sitemap, rel, own, other] of [[sitemapRu, "sitemap.xml", ruUrl, enUrl], [sitemapEn, "sitemap-en.xml", enUrl, ruUrl]]) {
    assert.ok(sitemap.includes(`<loc>${own}</loc>`), `${rel}: article ${own} missing`);
    const at = sitemap.indexOf(`<loc>${own}</loc>`);
    assert.ok(at >= 0, `${rel}: loc ${own} missing`);
    const chunk = sitemap.slice(at, sitemap.indexOf("</url>", at) + 6);
    assert.ok(chunk.includes(`<lastmod>${post.date}</lastmod>`), `${rel}: article lastmod for ${post.slug}`);
    assert.ok(chunk.includes(`hreflang="ru" href="${ruUrl}"`), `${rel}: article ru alternate for ${post.slug}`);
    assert.ok(chunk.includes(`hreflang="en" href="${enUrl}"`), `${rel}: article en alternate for ${post.slug}`);
    assert.ok(chunk.includes(`hreflang="x-default" href="${enUrl}"`), `${rel}: article x-default for ${post.slug}`);
    assert.ok(chunk.includes(other), `${rel}: article other-language link for ${post.slug}`);
  }
}
for (const [rel, loc] of [["sitemap.xml", "https://diagnorium.ru/news/"], ["sitemap-en.xml", "https://diagnorium.com/en/news/"]]) {
  const s = readSite(rel);
  const at = s.indexOf(`<loc>${loc}</loc>`);
  assert.ok(at >= 0, `${rel}: news loc missing`);
  const lastmod = (s.slice(at).match(/<lastmod>([^<]+)<\/lastmod>/) || [])[1];
  assert.equal(lastmod, data.posts[0].date, `${rel}: news lastmod must match the latest issue`);
}

// Discoverability: news must be in the top nav of all nine home locales (not only
// the footer), and the latest issue must be reflected in both sitemaps and llms.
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

const comparePost = data.posts.find((post) => post.ru.title === "Чем Diagnorium отличается от AIDA64");
assert.ok(comparePost, "AIDA64 comparison issue missing from posts.json");
const compareRu = `https://diagnorium.ru/news/${comparePost.slug}/`;
const compareEn = `https://diagnorium.com/en/news/${comparePost.slug}/`;
assert.ok(llms.includes(compareRu), "llms.txt: RU AIDA64 permanent link missing");
assert.ok(llms.includes(compareEn), "llms.txt: EN AIDA64 permanent link missing");
assert.ok(!llms.includes("news/#post-"), "llms.txt: old news anchor link is back");

// The share script is tiny, local and does not touch the network.
const share = readSite("assets/share.js");
assert.match(share, /data-share-copy/);
assert.doesNotMatch(share, /fetch\(|XMLHttpRequest|sendBeacon/);
const homeShare = readSite("index.html");
assert.doesNotMatch(homeShare, /data-share-copy/, "copy-link widget is news-only");

console.log(`News regression: OK (${data.posts.length} issue(s), ${data.posts.length * 2} permanent pages, latest ${data.posts[0].date})`);
