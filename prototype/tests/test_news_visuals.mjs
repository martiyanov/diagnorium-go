// B106 regression: optional editorial fields, deterministic covers, OG PNGs and
// backward compatibility for pre-B106 stories.
import assert from "node:assert/strict";
import crypto from "node:crypto";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import {
  CATEGORIES,
  CLAIM_STATUSES,
  COVER_THEMES,
  VISUAL_TYPES,
  canonicalSourceUrl,
  coverAlt,
  hasEditorialCover,
  normalizeVisualType,
  numericTokens,
  validatePostExtras,
} from "../../scripts/news/news-schema.mjs";
import {
  COVER_HEIGHT,
  COVER_WIDTH,
  OG_HEIGHT,
  OG_WIDTH,
  buildCoverModel,
  ogPathFor,
  ogUrlFor,
  renderCoverSvg,
} from "../../scripts/news/news-covers.mjs";
import { renderPage, renderPostPage } from "../../scripts/news/build-news.mjs";
import { planIngest } from "../../scripts/news/ingest-news.mjs";

const here = path.dirname(fileURLToPath(import.meta.url));
const repo = path.resolve(here, "..", "..");
const site = path.join(repo, "landing", "diagnorium");
const readSite = (rel) => fs.readFileSync(path.join(site, rel), "utf8");
const data = JSON.parse(readSite("news/posts.json"));
const posts = data.posts;
const issues = data.issues;
const clonePost = (slug) => structuredClone(posts.find((post) => post.slug === slug));
const cloneRaw = () => structuredClone(data);
const escHtml = (s) => String(s)
  .replaceAll("&", "&amp;")
  .replaceAll("<", "&lt;")
  .replaceAll(">", "&gt;")
  .replaceAll('"', "&quot;")
  .replaceAll("'", "&#39;");
const sha256 = (value) => crypto.createHash("sha256").update(value).digest("hex");
const readPng = (file) => {
  const buf = fs.readFileSync(file);
  assert.deepEqual([...buf.subarray(0, 8)], [0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a], `${file}: not a PNG`);
  return { buf, width: buf.readUInt32BE(16), height: buf.readUInt32BE(20), hash: sha256(buf) };
};

const enriched = posts.filter(hasEditorialCover);
const legacy = posts.filter((post) => !hasEditorialCover(post));

// --- 1. Data: every post validates; the two 28.12 bot stories stay legacy -----
for (const post of posts) validatePostExtras(post);
assert.ok(posts.length >= 12, `expected at least 12 posts after the 28.12 issue, got ${posts.length}`);
assert.ok(issues.length >= 5, `expected at least 5 archive issues, got ${issues.length}`);
assert.ok(enriched.length >= 10, `expected the 10 original stories to carry B106 fields, got ${enriched.length}`);
assert.ok(legacy.length >= 2, "the 28.12 bot stories must build without B106 fields");
for (const post of legacy) {
  assert.equal(post.visual, undefined, `${post.slug}: unexpected visual on a legacy story`);
  assert.equal(post.cover, undefined, `${post.slug}: unexpected cover on a legacy story`);
  assert.equal(post.claim_status, undefined, `${post.slug}: unexpected claim_status on a legacy story`);
  assert.equal(post.ru.key_facts, undefined, `${post.slug}: unexpected key_facts on a legacy story`);
}

const kinds = new Set();
for (const post of enriched) {
  assert.ok(CATEGORIES.includes(post.category), `${post.slug}: category missing or unknown`);
  assert.ok(typeof post.project === "string" && post.project.trim(), `${post.slug}: project missing`);
  assert.ok(CLAIM_STATUSES.includes(post.claim_status), `${post.slug}: claim_status missing or unknown`);
  assert.ok(post.claim_note?.ru && post.claim_note?.en, `${post.slug}: claim_note must be localized`);
  if (post.claim_status === "claim" || post.claim_status === "measured") {
    assert.ok(post.claim_note.ru.trim() && post.claim_note.en.trim(), `${post.slug}: ${post.claim_status} needs a claim note`);
  }
  const kind = normalizeVisualType(post.visual?.type);
  assert.ok(kind && VISUAL_TYPES.includes(kind), `${post.slug}: visual.type is not in the whitelist`);
  kinds.add(kind);
  assert.ok(post.visual.attribution?.ru && post.visual.attribution?.en, `${post.slug}: visual attribution must be localized`);
  assert.ok(COVER_THEMES.includes(post.cover?.theme), `${post.slug}: cover theme missing or unknown`);
  assert.ok(post.cover?.alt?.ru && post.cover?.alt?.en, `${post.slug}: cover.alt must be localized`);
  assert.ok(post.cover?.caption?.ru && post.cover?.caption?.en, `${post.slug}: cover.caption must be localized`);
  for (const lang of ["ru", "en"]) {
    const v = post[lang];
    assert.ok(typeof v.summary === "string" && v.summary.length > 20, `${post.slug}/${lang}: summary missing`);
    assert.ok(Array.isArray(v.key_facts) && v.key_facts.length >= 3 && v.key_facts.length <= 5, `${post.slug}/${lang}: expected 3–5 key_facts`);
    assert.ok(typeof v.why_it_matters === "string" && v.why_it_matters.length > 20, `${post.slug}/${lang}: why_it_matters missing`);
    assert.ok(typeof v.what_to_do === "string" && v.what_to_do.length > 20, `${post.slug}/${lang}: what_to_do missing`);
  }
  assert.equal(post.ru.key_facts.length, post.en.key_facts.length, `${post.slug}: key_facts count differs between RU and EN`);
  for (let i = 0; i < post.ru.key_facts.length; i++) {
    const a = [...new Set(numericTokens(post.ru.key_facts[i]))].sort();
    const b = [...new Set(numericTokens(post.en.key_facts[i]))].sort();
    assert.deepEqual(a, b, `${post.slug}: key_facts[${i}] numbers differ between RU and EN`);
  }
  assert.deepEqual(
    post.ru.sources.map((s) => canonicalSourceUrl(s.url)).sort(),
    post.en.sources.map((s) => canonicalSourceUrl(s.url)).sort(),
    `${post.slug}: RU/EN sources differ`,
  );
}
assert.deepEqual([...kinds].sort(), [...VISUAL_TYPES].sort(), `expected all five visual types in use, got ${[...kinds]}`);

// --- 2. Validator rejects bad facts, bars, markup and claim gaps --------------
const num = clonePost("2026-12-27-winrust-0-9-0");
const cmp = clonePost("2026-12-24-winrust-windows-rust");
const measured = clonePost("2026-12-25-diagnorium-free-report");
assert.throws(() => validatePostExtras({ ...num, visual: { ...num.visual, type: "svg" } }), /visual\.type/);
assert.throws(() => validatePostExtras({ ...num, visual: { ...num.visual, type: "карта" } }), /visual\.type/);
assert.doesNotThrow(() => validatePostExtras({ ...num, visual: { ...num.visual, type: "цифра" } }), "RU visual alias should be accepted");
assert.throws(() => validatePostExtras({ ...num, visual: { ...num.visual, value: "700" } }), /finite number/);
assert.throws(() => validatePostExtras({ ...num, visual: { ...num.visual, value: Infinity } }), /finite number/);

const negativeBar = structuredClone(cmp);
negativeBar.visual.bars[0].value = -1;
assert.throws(() => validatePostExtras(negativeBar), /must be >= 0/, "negative bars must be rejected, not clipped");
const infiniteBar = structuredClone(cmp);
infiniteBar.visual.bars[0].value = Infinity;
assert.throws(() => validatePostExtras(infiniteBar), /finite number/);
const zeroBars = structuredClone(cmp);
zeroBars.visual.bars.forEach((bar) => { bar.value = 0; });
assert.throws(() => validatePostExtras(zeroBars), /greater than zero/);
const badMax = structuredClone(cmp);
badMax.visual.max = 100;
assert.throws(() => validatePostExtras(badMax), /max: must be >= the largest bar value/);
const badBarKey = structuredClone(cmp);
badBarKey.visual.bars[0].svg = "<svg/>";
assert.throws(() => validatePostExtras(badBarKey), /unsupported field/);

const noClaimNote = clonePost("2026-12-27-winrust-0-9-0");
delete noClaimNote.claim_note;
assert.throws(() => validatePostExtras(noClaimNote), /claim_note: required/);
const noMeasuredNote = clonePost("2026-12-25-diagnorium-free-report");
delete noMeasuredNote.claim_note;
assert.throws(() => validatePostExtras(noMeasuredNote), /claim_note: required/);
const noOfficialNote = clonePost("2026-12-25-aida64-sensors-smart-stress");
delete noOfficialNote.claim_note;
assert.doesNotThrow(() => validatePostExtras(noOfficialNote), "claim_note is mandatory only for claim/measured");
const noAttribution = clonePost("2026-12-27-winrust-0-9-0");
delete noAttribution.visual.attribution;
assert.throws(() => validatePostExtras(noAttribution), /attribution: required/);

const factMismatch = clonePost("2026-12-27-winrust-0-9-0");
factMismatch.en.key_facts[0] = factMismatch.en.key_facts[0].replace("700", "701");
assert.throws(() => validatePostExtras(factMismatch), /numbers in ru and en must match/);
const labelMismatch = clonePost("2026-12-27-winrust-0-9-0");
labelMismatch.visual.label.en = "since 0.9.0";
assert.throws(() => validatePostExtras(labelMismatch), /numbers in ru and en must match/);
const sourceMismatch = clonePost("2026-12-27-winrust-0-9-0");
sourceMismatch.en.sources[0].url = "https://example.com/other";
assert.throws(() => validatePostExtras(sourceMismatch), /sources: ru and en URLs must match/);
const decimalLocale = clonePost("2026-12-26-windows-11-native-nvme");
assert.doesNotThrow(() => validatePostExtras(decimalLocale), "0,203 / 0.152 and 64 000 / 64,000 must compare equal");

const factsTooFew = clonePost("2026-12-27-winrust-0-9-0");
factsTooFew.ru.key_facts = factsTooFew.ru.key_facts.slice(0, 2);
factsTooFew.en.key_facts = factsTooFew.en.key_facts.slice(0, 2);
assert.throws(() => validatePostExtras(factsTooFew), /3–5 facts/);
const factsCountMismatch = clonePost("2026-12-27-winrust-0-9-0");
factsCountMismatch.en.key_facts.pop();
assert.throws(() => validatePostExtras(factsCountMismatch), /same number of facts/);

const noCoverAlt = clonePost("2026-12-27-winrust-0-9-0");
delete noCoverAlt.cover.alt;
assert.throws(() => validatePostExtras(noCoverAlt), /cover\.alt: required/);
const arbitrarySvg = clonePost("2026-12-27-winrust-0-9-0");
arbitrarySvg.visual.svg = "<svg><script>alert(1)</script></svg>";
assert.throws(() => validatePostExtras(arbitrarySvg), /unsupported field/);
const arbitraryCover = clonePost("2026-12-27-winrust-0-9-0");
arbitraryCover.cover.html = "<b>x</b>";
assert.throws(() => validatePostExtras(arbitraryCover), /unsupported field/);
const htmlText = clonePost("2026-12-27-winrust-0-9-0");
htmlText.ru.summary = "<svg onload=alert(1)>x</svg>";
assert.throws(() => validatePostExtras(htmlText), /HTML\/SVG markup/);
const badId = clonePost("2026-12-27-winrust-0-9-0");
badId.id = "Not A Slug";
assert.throws(() => validatePostExtras(badId), /\.id:/);
const timed = clonePost("2026-12-27-winrust-0-9-0");
timed.published_at = `${timed.date}T10:00:00+03:00`;
timed.updated_at = `${timed.date}T12:00:00+03:00`;
assert.doesNotThrow(() => validatePostExtras(timed));
const badPublished = clonePost("2026-12-27-winrust-0-9-0");
badPublished.published_at = "2026-12-26T10:00:00+03:00";
assert.throws(() => validatePostExtras(badPublished), /must match the post date/);
const badUpdated = clonePost("2026-12-27-winrust-0-9-0");
badUpdated.updated_at = "2026-12-27T09:00:00+03:00";
assert.throws(() => validatePostExtras(badUpdated), /earlier than published_at/);

// A post stripped back to the pre-B106 shape still validates and stays legacy.
const stripped = clonePost("2026-12-27-winrust-0-9-0");
for (const key of ["category", "project", "claim_status", "claim_note", "visual", "cover", "og_image", "id", "published_at", "updated_at"]) delete stripped[key];
for (const lang of ["ru", "en"]) for (const key of ["summary", "key_facts", "why_it_matters", "what_to_do"]) delete stripped[lang][key];
assert.doesNotThrow(() => validatePostExtras(stripped));
assert.equal(hasEditorialCover(stripped), false);

// --- 3. Backward compatibility in rendered HTML --------------------------------
const enrichedPost = clonePost("2026-12-27-winrust-0-9-0");
const legacyPost = posts.find((post) => post.slug === "2026-12-28-asahi-linux-7-4");
const stripStyle = (html) => html.replace(/<style>[\s\S]*?<\/style>/g, "");
const legacyRu = renderPostPage("ru", legacyPost, posts, issues);
const legacyRuBody = stripStyle(legacyRu);
for (const marker of ["news-cover-figure", "news-cover-art", "news-facts", "news-blocks", "news-claim-note", "news-claim"]) {
  assert.ok(!legacyRuBody.includes(marker), `legacy story page must not contain ${marker}`);
}
assert.ok(legacyRu.includes(`<article class="news-article" id="post-${legacyPost.slug}"`), "legacy story loses its article container");
assert.ok(legacyRuBody.includes("news-story") && legacyRuBody.includes("Источники:"), "legacy story keeps text and sources");
const legacyIndex = renderPage("ru", [legacyPost], []);
const legacyIndexBody = stripStyle(legacyIndex);
assert.ok(!legacyIndexBody.includes("news-card-cover") && !legacyIndexBody.includes("news-card-facts") && !legacyIndexBody.includes("news-claim"), "legacy card must render as before");
assert.ok(legacyIndex.includes(`id="post-${legacyPost.slug}"`), "legacy card anchor missing");

const enrichedRu = renderPostPage("ru", enrichedPost, posts, issues);
assert.ok(enrichedRu.includes('class="news-cover-figure"'), "article visual figure missing");
assert.ok(enrichedRu.includes('class="news-cover-frame"'), "article visual frame missing");
assert.ok(enrichedRu.includes('class="news-cover-art"'), "article inline SVG cover missing");
assert.ok(enrichedRu.includes('viewBox="0 0 1200 675"'), "cover must be 16:9 (1200×675 viewBox)");
assert.ok(enrichedRu.includes('<figcaption class="news-cover-caption">'), "cover figcaption missing");
assert.ok(enrichedRu.includes('class="news-facts"'), "key facts block missing");
assert.ok(enrichedRu.includes('class="news-blocks"'), "story blocks missing");
for (const heading of ["Что случилось", "Почему важно", "Что делать"]) assert.ok(enrichedRu.includes(`<h2>${heading}</h2>`), `block missing: ${heading}`);
for (const fact of enrichedPost.ru.key_facts) assert.ok(enrichedRu.includes(escHtml(fact)), `key fact missing: ${fact.slice(0, 40)}`);
assert.ok(enrichedRu.includes('class="news-claim-note"'), "claim note missing");
assert.ok(enrichedRu.includes(escHtml(enrichedPost.claim_note.ru)), "claim note text missing");
assert.ok(enrichedRu.includes(escHtml(enrichedPost.ru.text)), "full story text missing");
assert.ok(enrichedRu.includes("Источники:"), "sources missing");
assert.ok(enrichedRu.includes("news-share"), "share block missing");

const enrichedEn = renderPostPage("en", enrichedPost, posts, issues);
assert.ok(enrichedEn.includes("Key facts") && enrichedEn.includes("What happened") && enrichedEn.includes("Why it matters") && enrichedEn.includes("What to do"));
assert.doesNotMatch(enrichedEn.replace(/<details class="lang-switch">[\s\S]*?<\/details>/g, ""), /[А-Яа-яЁё]/, "EN story page contains Cyrillic");
const enrichedIndex = renderPage("ru", [enrichedPost], []);
assert.ok(enrichedIndex.includes("news-card-cover") && enrichedIndex.includes("news-card-facts") && enrichedIndex.includes("news-claim"), "enriched card must show cover, facts and claim badge");

// --- 4. Deterministic covers: model, SVG, local fonts, no external resources --
const coverHashes = new Set();
const coverKinds = new Set();
for (const post of enriched) {
  for (const lang of ["ru", "en"]) {
    const model = buildCoverModel(post, lang);
    assert.equal(model.width, COVER_WIDTH);
    assert.equal(model.height, COVER_HEIGHT);
    assert.equal(COVER_WIDTH * 9, COVER_HEIGHT * 16, "cover must stay 16:9");
    assert.equal(model.kind, normalizeVisualType(post.visual.type));
    coverKinds.add(model.kind);
    assert.ok(COVER_THEMES.includes(model.theme));
    assert.equal(model.alt, coverAlt(post, lang));
    const svg = renderCoverSvg(post, lang);
    assert.equal(renderCoverSvg(post, lang), svg, `${post.slug}/${lang}: SVG cover is not deterministic`);
    assert.match(svg, /^<svg class="news-cover-art"/);
    assert.ok(svg.includes('viewBox="0 0 1200 675"'));
    assert.ok(svg.includes('width="1200"') && svg.includes('height="675"'));
    assert.ok(svg.includes('role="img"') && svg.includes('aria-labelledby='));
    assert.ok(svg.includes(`data-cover-type="${model.kind}"`));
    assert.ok(svg.includes(`id="cover-${post.slug}-${lang}-title"`));
    assert.ok(svg.includes(`<title id="cover-${post.slug}-${lang}-title">${escHtml(model.alt)}</title>`));
    assert.match(svg, new RegExp(`<desc id="cover-${post.slug}-${lang}-desc">[^<]+</desc>`));
    assert.ok(svg.includes("Golos Text") && svg.includes("JetBrains Mono"), "covers must use the local page fonts");
    const withoutNs = svg.replace(/\sxmlns="[^"]*"/g, "");
    assert.doesNotMatch(withoutNs, /https?:\/\//, `${post.slug}/${lang}: external URL in cover SVG`);
    assert.doesNotMatch(svg, /<script|<image|<foreignObject|<iframe|<object|<embed|xlink:href|\bhref=|on[a-z]+\s*=|url\(|@import/i, `${post.slug}/${lang}: forbidden resource/handler in cover SVG`);
    if (lang === "en") assert.doesNotMatch(svg, /[А-Яа-яЁё]/, `${post.slug}: Russian text in the EN cover`);
    coverHashes.add(sha256(svg));
  }
}
assert.equal(coverHashes.size, enriched.length * 2, "every story/language cover SVG must be unique");
assert.deepEqual([...coverKinds].sort(), [...VISUAL_TYPES].sort(), "all five visual templates should be exercised");

// Bars start at zero and are proportional; a zero value draws no fill.
const cmpModel = buildCoverModel(cmp, "ru");
assert.equal(cmpModel.visual.axisMin, 0, "bar axis must start at zero");
assert.equal(cmpModel.visual.axisMax, 366);
assert.ok(Math.abs(cmpModel.visual.bars[0].ratio - 46 / 366) < 1e-9);
assert.equal(cmpModel.visual.bars[1].ratio, 1);
const cmpSvg = renderCoverSvg(cmp, "ru");
const barEls = [...cmpSvg.matchAll(/<rect[^>]*class="news-bar-fill"[^>]*>/g)].map((m) => m[0]);
assert.equal(barEls.length, 2, "comparison must draw one bar per value");
const barWidths = barEls.map((el) => Number((el.match(/width="([\d.]+)"/) || [])[1]));
assert.ok(barWidths[0] > 0 && barWidths[1] > barWidths[0], "larger value must have a longer bar");
assert.ok(Math.abs(barWidths[0] / barWidths[1] - 46 / 366) < 0.02, "bar width must be proportional to value from zero");
const zeroCmp = structuredClone(cmp);
zeroCmp.visual.bars[0].value = 0;
validatePostExtras(zeroCmp);
assert.equal(buildCoverModel(zeroCmp, "ru").visual.bars[0].ratio, 0);
assert.equal((renderCoverSvg(zeroCmp, "ru").match(/class="news-bar-fill"/g) || []).length, 1, "zero bar must not draw a fill");

// A cover-only story (no visual) still gets a valid typography cover.
const coverOnly = clonePost("2026-12-27-winrust-0-9-0");
delete coverOnly.visual;
delete coverOnly.cover.caption;
validatePostExtras(coverOnly);
const coverOnlySvg = renderCoverSvg(coverOnly, "ru");
assert.ok(coverOnlySvg.includes('data-cover-type="typography"'), "cover-only story must fall back to typography");
assert.ok(coverOnlySvg.includes("WinRust 0.9.0"), "cover-only fallback must include the story title");

// --- 5. Per-story OG PNGs (1200×630), unique, with required alt text -----------
const genericFiles = {
  ru: path.join(site, "news", "news-og-ru.png"),
  en: path.join(site, "en", "news", "news-og-en.png"),
};
const genericUrls = {
  ru: "https://diagnorium.ru/news/news-og-ru.png",
  en: "https://diagnorium.com/en/news/news-og-en.png",
};
const genericAlts = {
  ru: "Новости Diagnorium — Windows, Linux и Rust, версия 1.7.3",
  en: "Diagnorium News — Windows, Linux and Rust, version 1.7.3",
};
const genericHashes = new Set();
for (const lang of ["ru", "en"]) {
  const png = readPng(genericFiles[lang]);
  assert.equal(png.width, OG_WIDTH, `generic ${lang} OG width`);
  assert.equal(png.height, OG_HEIGHT, `generic ${lang} OG height`);
  assert.ok(png.buf.length > 10000, `generic ${lang} OG looks empty`);
  genericHashes.add(png.hash);
}
assert.equal(genericHashes.size, 2, "RU and EN generic news cards must differ");

const ogHashes = new Set();
for (const post of enriched) {
  for (const lang of ["ru", "en"]) {
    const file = ogPathFor(lang, post);
    assert.ok(fs.existsSync(file), `${post.slug}/${lang}: per-story OG PNG missing`);
    const png = readPng(file);
    assert.equal(png.width, 1200, `${post.slug}/${lang}: OG width must be 1200`);
    assert.equal(png.height, 630, `${post.slug}/${lang}: OG height must be 630`);
    assert.ok(png.buf.length > 15000, `${post.slug}/${lang}: OG PNG looks empty`);
    assert.ok(!ogHashes.has(png.hash), `duplicate OG PNG for ${post.slug}/${lang}`);
    assert.ok(!genericHashes.has(png.hash), `${post.slug}/${lang}: per-story OG equals the generic card`);
    ogHashes.add(png.hash);
    const rel = lang === "en" ? `en/news/${post.slug}/index.html` : `news/${post.slug}/index.html`;
    const html = readSite(rel);
    const url = ogUrlFor(lang, post);
    const alt = escHtml(coverAlt(post, lang));
    assert.ok(html.includes(`<meta property="og:image" content="${url}">`), `${rel}: per-story og:image missing`);
    assert.ok(html.includes(`<meta property="og:image:type" content="image/png">`), `${rel}: og:image:type missing`);
    assert.ok(html.includes('<meta property="og:image:width" content="1200">'), `${rel}: og:image:width missing`);
    assert.ok(html.includes('<meta property="og:image:height" content="630">'), `${rel}: og:image:height missing`);
    assert.ok(html.includes(`<meta property="og:image:alt" content="${alt}">`), `${rel}: og:image:alt missing`);
    assert.ok(html.includes(`<meta name="twitter:image" content="${url}">`), `${rel}: twitter:image missing`);
    assert.ok(html.includes(`<meta name="twitter:image:alt" content="${alt}">`), `${rel}: twitter:image:alt missing`);
    assert.ok(!html.includes(genericUrls[lang]), `${rel}: generic news OG still used on a story with its own OG`);
    const ld = JSON.parse(html.match(/<script type="application\/ld\+json">\s*([\s\S]*?)\s*<\/script>/)[1]);
    const article = ld["@graph"].find((x) => x["@type"] === "NewsArticle");
    assert.deepEqual(article.image, [url], `${rel}: NewsArticle.image must be the story OG`);
  }
}
assert.equal(ogHashes.size, enriched.length * 2, "all per-story OG PNGs must be unique");

for (const post of legacy) {
  for (const lang of ["ru", "en"]) {
    assert.ok(!fs.existsSync(ogPathFor(lang, post)), `${post.slug}/${lang}: legacy story must not have a stray per-story OG`);
    const rel = lang === "en" ? `en/news/${post.slug}/index.html` : `news/${post.slug}/index.html`;
    const html = readSite(rel);
    assert.ok(html.includes(`<meta property="og:image" content="${genericUrls[lang]}">`), `${rel}: legacy story must keep the language news OG`);
    assert.ok(html.includes(`<meta property="og:image:alt" content="${escHtml(genericAlts[lang])}">`), `${rel}: legacy og:image:alt missing`);
  }
}
// B121: the archive news cards stay on legacy story/archive pages, while the
// single Notes index uses the general site OG card instead of the news banner.
const pageOg = {
  ru: "https://diagnorium.ru/og-image-ru.png",
  en: "https://diagnorium.com/og-image-en.png",
};
for (const rel of ["notes/index.html", "en/notes/index.html"]) {
  const lang = rel.startsWith("en/") ? "en" : "ru";
  const html = readSite(rel);
  assert.ok(html.includes(`<meta property="og:image" content="${pageOg[lang]}">`), `${rel}: Notes index og:image missing`);
  assert.ok(html.includes(`<meta name="twitter:image" content="${pageOg[lang]}">`), `${rel}: Notes index twitter:image missing`);
  assert.ok(!html.includes(genericUrls[lang]), `${rel}: archive news OG banner must not be used for the Notes index`);
}
for (const issue of issues) {
  for (const lang of ["ru", "en"]) {
    const rel = lang === "en" ? `en/news/${issue.slug}/index.html` : `news/${issue.slug}/index.html`;
    const html = readSite(rel);
    assert.ok(html.includes(`<meta property="og:image" content="${genericUrls[lang]}">`), `${rel}: archive og:image missing`);
    assert.ok(html.includes(`<meta property="og:image:alt" content="${escHtml(genericAlts[lang])}">`), `${rel}: archive og:image:alt missing`);
  }
}

// --- 6. Ingest: --replace keeps B106 fields; drafts cannot inject SVG/HTML ----
const replaceRaw = cloneRaw();
const target = replaceRaw.posts.find((post) => post.slug === "2026-12-27-winrust-0-9-0");
target.id = "winrust-0-9-0";
target.published_at = "2026-12-27T10:00:00+03:00";
target.updated_at = "2026-12-27T12:00:00+03:00";
target.og_image = { alt: { ru: "Обложка WinRust 0.9.0", en: "WinRust 0.9.0 cover" } };
const replaceDraft = {
  date: "2026-12-27",
  articles: [{
    slug: "2026-12-27-winrust-0-9-0",
    ru: { title: "WinRust 0.9.0: обновлённый заголовок", lead: target.ru.lead, text: target.ru.text },
    en: { title: "WinRust 0.9.0: updated headline", lead: target.en.lead, text: target.en.text },
  }],
};
const replaced = planIngest({ raw: replaceRaw, draft: replaceDraft, date: "2026-12-27", replace: true });
assert.equal(replaced.conflict, false);
assert.equal(replaced.finalArticles.length, 1);
const kept = replaced.finalArticles[0];
assert.equal(kept.ru.title, "WinRust 0.9.0: обновлённый заголовок");
for (const key of ["id", "published_at", "updated_at", "category", "project", "claim_status", "claim_note", "visual", "cover", "og_image"]) {
  assert.deepEqual(kept[key], target[key], `--replace dropped ${key}`);
}
for (const key of ["summary", "key_facts", "why_it_matters", "what_to_do"]) {
  assert.deepEqual(kept.ru[key], target.ru[key], `--replace dropped ru.${key}`);
  assert.deepEqual(kept.en[key], target.en[key], `--replace dropped en.${key}`);
}
assert.deepEqual(kept.ru.sources, target.ru.sources, "--replace dropped RU sources");
assert.deepEqual(kept.en.sources, target.en.sources, "--replace dropped EN sources");
assert.equal(kept.ru.tag, target.ru.tag, "--replace dropped the tag");
assert.equal(kept.ru.description, target.ru.description, "--replace dropped the description");
const expectedAfterReplace = replaceRaw.posts.length - replaceRaw.posts.filter((post) => post.date === "2026-12-27").length + 1;
assert.equal(replaced.next.posts.length, expectedAfterReplace, "--replace should replace only the stories of that date");

// A new draft may carry the full B106 field set, including shared sources.
const base = clonePost("2026-12-27-winrust-0-9-0");
const newDraft = {
  date: "2026-12-30",
  articles: [{
    slug: "2026-12-30-visual-test",
    category: "diagnostics",
    project: "Diagnorium",
    claim_status: "claim",
    claim_note: { ru: "Тестовые данные; независимой проверки нет.", en: "Test data; no independent verification." },
    visual: {
      type: "number",
      title: { ru: "Тестовая величина", en: "Test value" },
      value: 42,
      suffix: "%",
      unit: { ru: "проверок", en: "checks" },
      label: { ru: "тестовый показатель", en: "test metric" },
      attribution: { ru: "Заявляют авторы теста", en: "Claimed by the test authors" },
    },
    cover: {
      theme: "signal",
      alt: { ru: "Обложка: тестовая величина 42%.", en: "Cover: test value 42%." },
      caption: { ru: "Тестовая обложка 42%.", en: "Test cover 42%." },
    },
    sources: [{ url: "https://example.com/source", label: { ru: "Пример — источник", en: "Example — source" } }],
    ru: {
      title: "Тестовая новость про 42%",
      lead: base.ru.lead,
      text: base.ru.text,
      description: base.ru.description,
      summary: "Коротко о тестовой новости.",
      key_facts: ["Показатель — 42%.", "Второй тестовый факт.", "Третий тестовый факт."],
      why_it_matters: "Проверяем, что новые поля доходят до posts.json.",
      what_to_do: "Ничего не делать: это тест.",
    },
    en: {
      title: "Test story about 42%",
      lead: base.en.lead,
      text: base.en.text,
      description: base.en.description,
      summary: "Short test story summary.",
      key_facts: ["The metric is 42%.", "Second test fact.", "Third test fact."],
      why_it_matters: "Checks that the new fields reach posts.json.",
      what_to_do: "Do nothing: this is a test.",
    },
  }],
};
const planned = planIngest({ raw: cloneRaw(), draft: newDraft, date: "2026-12-30" });
assert.equal(planned.conflict, false);
const newPost = planned.finalArticles[0];
assert.equal(newPost.category, "diagnostics");
assert.equal(newPost.claim_status, "claim");
assert.deepEqual(newPost.visual, newDraft.articles[0].visual);
assert.deepEqual(newPost.cover, newDraft.articles[0].cover);
assert.deepEqual(newPost.ru.sources, [{ label: "Пример — источник", url: "https://example.com/source" }]);
assert.deepEqual(newPost.en.sources, [{ label: "Example — source", url: "https://example.com/source" }]);
assert.equal(newPost.ru.key_facts.length, 3);
validatePostExtras(newPost);
assert.equal(planned.issue, null);
assert.equal(planned.next.posts.length, cloneRaw().posts.length + 1);
assert.ok(planned.next.posts.some((post) => post.slug === "2026-12-30-visual-test"));

assert.equal(planIngest({ raw: cloneRaw(), draft: { date: "2026-12-28", articles: [] }, date: "2026-12-28" }).conflict, true, "date conflict must be reported");

// Draft markup must never be accepted (no arbitrary SVG/HTML from the bot).
const badSvgDraft = structuredClone(newDraft);
badSvgDraft.articles[0].svg = "<svg><script>alert(1)</script></svg>";
assert.throws(() => planIngest({ raw: cloneRaw(), draft: badSvgDraft, date: "2026-12-30" }), /unsupported field/);
const badVisualSvg = structuredClone(newDraft);
badVisualSvg.articles[0].visual.svg = "<svg/>";
assert.throws(() => planIngest({ raw: cloneRaw(), draft: badVisualSvg, date: "2026-12-30" }), /unsupported field/);
const badCoverHtml = structuredClone(newDraft);
badCoverHtml.articles[0].cover.html = "<b>x</b>";
assert.throws(() => planIngest({ raw: cloneRaw(), draft: badCoverHtml, date: "2026-12-30" }), /unsupported field/);
const badSummary = structuredClone(newDraft);
badSummary.articles[0].ru.summary = "<svg onload=alert(1)>x</svg>";
assert.throws(() => planIngest({ raw: cloneRaw(), draft: badSummary, date: "2026-12-30" }), /HTML\/SVG markup/);
const missingNote = structuredClone(newDraft);
delete missingNote.articles[0].claim_note;
assert.throws(() => planIngest({ raw: cloneRaw(), draft: missingNote, date: "2026-12-30" }), /claim_note: required/);
const badFacts = structuredClone(newDraft);
badFacts.articles[0].en.key_facts[0] = "The metric is 43%.";
assert.throws(() => planIngest({ raw: cloneRaw(), draft: badFacts, date: "2026-12-30" }), /numbers in ru and en must match/);

// Legacy digest drafts keep working and create no B106 fields.
const legacyDraft = {
  date: "2026-12-30",
  ru: {
    title: "Тестовый выпуск",
    lead: "Короткий тестовый выпуск для проверки legacy-схемы.",
    items: [{
      slug: "2026-12-30-legacy-test",
      tag: base.ru.tag,
      title: base.ru.title,
      lead: base.ru.lead,
      text: base.ru.text,
      description: base.ru.description,
      sources: base.ru.sources,
    }],
  },
  en: {
    title: "Test issue",
    lead: "A short test issue for the legacy schema.",
    items: [{
      slug: "2026-12-30-legacy-test",
      tag: base.en.tag,
      title: base.en.title,
      lead: base.en.lead,
      text: base.en.text,
      description: base.en.description,
      sources: base.en.sources,
    }],
  },
};
const legacyPlan = planIngest({ raw: cloneRaw(), draft: legacyDraft, date: "2026-12-30" });
assert.equal(legacyPlan.conflict, false);
const legacyNew = legacyPlan.finalArticles[0];
assert.ok(legacyNew.issue, "legacy digest must keep its archive issue");
for (const key of ["category", "project", "claim_status", "claim_note", "visual", "cover", "og_image"]) {
  assert.equal(legacyNew[key], undefined, `legacy draft must not invent ${key}`);
}
for (const key of ["summary", "key_facts", "why_it_matters", "what_to_do"]) {
  assert.equal(legacyNew.ru[key], undefined, `legacy draft must not invent ru.${key}`);
}
validatePostExtras(legacyNew);
assert.equal(legacyPlan.next.posts.length, cloneRaw().posts.length + 1);
assert.equal(legacyPlan.next.issues.length, cloneRaw().issues.length + 1);
assert.ok(legacyPlan.issue && legacyPlan.issue.articles.includes("2026-12-30-legacy-test"));

console.log(`News visuals regression: OK (${enriched.length} enriched stories, ${legacy.length} legacy, ${enriched.length * 2} unique OG PNGs, ${coverHashes.size} unique SVG covers, 5 visual types)`);
