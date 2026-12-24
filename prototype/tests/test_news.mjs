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

let prev = "9999-99-99";
for (const post of data.posts) {
  assert.match(post.date, /^\d{4}-\d{2}-\d{2}$/, `${post.date}: bad date`);
  assert.ok(post.date <= prev, "posts must be sorted newest first");
  prev = post.date;
  for (const lang of ["ru", "en"]) {
    const v = post[lang];
    assert.ok(v && v.title && v.lead, `${post.date}/${lang}: title/lead missing`);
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
  // Both generated pages must contain the issue anchor and its title.
  assert.ok(readSite("news/index.html").includes(`id="post-${post.date}"`), `RU page misses post-${post.date}`);
  assert.ok(readSite("en/news/index.html").includes(`id="post-${post.date}"`), `EN page misses post-${post.date}`);
  assert.ok(readSite("news/index.html").includes(post.ru.title.replaceAll("&", "&amp;")), `RU page misses title ${post.date}`);
  assert.ok(readSite("en/news/index.html").includes(post.en.title.replaceAll("&", "&amp;")), `EN page misses title ${post.date}`);
}

// News pages: canonical, hreflang, feed link, root stylesheet and no inline JS
// data loading. The shared CSS must be cache-busted.
for (const [rel, canonical] of [["news/index.html", "https://diagnorium.ru/news/"], ["en/news/index.html", "https://diagnorium.com/en/news/"]]) {
  const s = readSite(rel);
  assert.ok(s.includes(`<link rel="canonical" href="${canonical}">`), `${rel}: canonical`);
  assert.ok(s.includes('hreflang="ru" href="https://diagnorium.ru/news/"'), `${rel}: ru hreflang`);
  assert.ok(s.includes('hreflang="en" href="https://diagnorium.com/en/news/"'), `${rel}: en hreflang`);
  assert.match(s, /<link rel="alternate" type="application\/rss\+xml"/, `${rel}: RSS link`);
  assert.match(s, /href="\/style\.css\?v=[0-9a-f]{12}"/, `${rel}: versioned style.css missing`);
  assert.ok(!/fetch\(|XMLHttpRequest/.test(s), `${rel}: unexpected data loading`);
}
assert.match(readSite("news/rss.xml"), /<rss version="2.0"/);
assert.ok(readSite("news/rss.xml").includes(`#post-${data.posts[0].date}`), "RU RSS misses latest post");
assert.ok(readSite("en/news/rss.xml").includes(`#post-${data.posts[0].date}`), "EN RSS misses latest post");

// Discoverability: links from both home pages, sitemap and llms.
assert.ok(readSite("index.html").includes('<a href="news/">Новости</a>'), "RU home: news link missing");
assert.ok(readSite("en/index.html").includes('<a href="news/">News</a>'), "EN home: news link missing");
assert.ok(readSite("sitemap.xml").includes("<loc>https://diagnorium.ru/news/</loc>"), "RU sitemap: news missing");
assert.ok(readSite("sitemap-en.xml").includes("<loc>https://diagnorium.com/en/news/</loc>"), "EN sitemap: news missing");
assert.ok(readSite("llms.txt").includes("https://diagnorium.ru/news/"), "llms.txt: news missing");

console.log(`News regression: OK (${data.posts.length} issue(s), latest ${data.posts[0].date})`);
