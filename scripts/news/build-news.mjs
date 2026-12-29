#!/usr/bin/env node
// Build the Diagnorium news section from landing/diagnorium/news/posts.json.
//
// posts.json has two lists:
//   posts  — separate news stories, each with its own permanent page
//            (/news/<slug>/ RU, /en/news/<slug>/ EN);
//   issues — archived daily digests from before the split. Their old URLs
//            (/news/<old-digest-slug>/) stay alive as archive pages that list
//            the separate stories the digest was split into.
// The pages are plain static HTML; no client-side data loading, no external JS.
import fs from "node:fs";
import path from "node:path";
import crypto from "node:crypto";
import { fileURLToPath } from "node:url";
import { formatDate, escapeXml } from "./news-format.mjs";
import {
  CLAIM_LABELS,
  coverAlt,
  hasEditorialCover,
  publishedAt,
  updatedAt,
  validatePostExtras,
} from "./news-schema.mjs";
import { generateNewsOg, ogPathFor, ogUrlFor, renderCoverSvg } from "./news-covers.mjs";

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

const SLUG_RE = /^[a-z0-9]+(?:-[a-z0-9]+)*$/;

export function escapeHtml(value) {
  return String(value)
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;")
    .replaceAll("'", "&#39;");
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
  if (post.issue !== undefined && (typeof post.issue !== "string" || !SLUG_RE.test(post.issue) || post.issue.length > 80)) {
    throw new Error(`${post.date}/${post.slug}: issue is not a valid archive slug`);
  }
  for (const lang of ["ru", "en"]) {
    const v = post[lang];
    if (!v || typeof v !== "object") throw new Error(`${post.date}/${lang}: object missing`);
    if (typeof v.title !== "string" || !v.title.trim()) throw new Error(`${post.date}/${lang}: title missing`);
    if (typeof v.lead !== "string" || !v.lead.trim()) throw new Error(`${post.date}/${lang}: lead missing`);
    if (typeof v.text !== "string" || !v.text.trim()) throw new Error(`${post.date}/${lang}: text missing`);
    if (v.title.length > 160) throw new Error(`${post.date}/${lang}: title is longer than 160 chars`);
    if (v.lead.length > 600) throw new Error(`${post.date}/${lang}: lead is longer than 600 chars`);
    if (v.text.length > 3000) throw new Error(`${post.date}/${lang}: text is longer than 3000 chars`);
    if (v.tag !== undefined && (typeof v.tag !== "string" || !v.tag.trim() || v.tag.length > 60)) {
      throw new Error(`${post.date}/${lang}: tag must be plain text, 1–60 chars`);
    }
    if (v.description !== undefined) {
      if (typeof v.description !== "string" || /[<>]/.test(v.description) || v.description.trim().length < 80 || v.description.trim().length > 170) {
        throw new Error(`${post.date}/${lang}: description must be plain text, 80–170 chars`);
      }
    }
    if (!Array.isArray(v.sources) || v.sources.length < 1 || v.sources.length > 4) {
      throw new Error(`${post.date}/${lang}: expected 1–4 sources`);
    }
    for (const s of v.sources) {
      if (!s.label || !/^https:\/\//.test(s.url || "")) throw new Error(`${post.date}/${lang}: source must be https with label`);
    }
  }
  return post;
}

function validateIssue(issue, postBySlug, seen = new Set()) {
  if (!/^\d{4}-\d{2}-\d{2}$/.test(issue?.date || "")) throw new Error("issue: invalid date");
  if (typeof issue.slug !== "string" || !SLUG_RE.test(issue.slug) || issue.slug.length > 80) {
    throw new Error(`${issue.date}: issue slug is missing or invalid`);
  }
  if (seen.has(issue.slug)) throw new Error(`${issue.date}: duplicate slug ${issue.slug}`);
  seen.add(issue.slug);
  for (const lang of ["ru", "en"]) {
    const v = issue[lang];
    if (!v || typeof v !== "object") throw new Error(`${issue.date}/${lang}: issue object missing`);
    if (typeof v.title !== "string" || !v.title.trim()) throw new Error(`${issue.date}/${lang}: issue title missing`);
    if (typeof v.lead !== "string" || !v.lead.trim()) throw new Error(`${issue.date}/${lang}: issue lead missing`);
  }
  if (!Array.isArray(issue.articles) || issue.articles.length < 1) {
    throw new Error(`${issue.date}: archive issue must list at least one article`);
  }
  for (const slug of issue.articles) {
    const post = postBySlug.get(slug);
    if (!post) throw new Error(`${issue.date}: archive issue references unknown article ${slug}`);
    if (post.date !== issue.date) throw new Error(`${issue.date}: archive issue article ${slug} has another date`);
    if (post.issue !== issue.slug) throw new Error(`${issue.date}: archive issue article ${slug} does not point back to ${issue.slug}`);
  }
  for (const post of postBySlug.values()) {
    if (post.issue === issue.slug && !issue.articles.includes(post.slug)) {
      throw new Error(`${issue.date}: article ${post.slug} points to the issue but is not listed in issue.articles`);
    }
  }
  return issue;
}

export function loadNews() {
  const raw = loadPosts();
  const posts = Array.isArray(raw.posts) ? raw.posts : [];
  const issues = Array.isArray(raw.issues) ? raw.issues : [];
  const seen = new Set();
  for (const post of posts) validatePost(post, seen);
  const seenIds = new Set();
  for (const post of posts) {
    // Optional B106 fields: validated only when present, so pre-B106 posts pass.
    validatePostExtras(post);
    const id = post.id || post.slug;
    if (seenIds.has(id)) throw new Error(`news/posts.json: duplicate post id ${id}`);
    seenIds.add(id);
  }
  const postBySlug = new Map(posts.map((p) => [p.slug, p]));
  for (const issue of issues) validateIssue(issue, postBySlug, seen);
  posts.sort((a, b) => b.date.localeCompare(a.date));
  issues.sort((a, b) => b.date.localeCompare(a.date));
  return { raw, posts, issues };
}

export function newsPath(lang) {
  return lang === "en" ? "/en/news/" : "/news/";
}
export function newsUrl(lang) {
  return lang === "en" ? "https://diagnorium.com/en/news/" : "https://diagnorium.ru/news/";
}

// The site now has a single Notes section. Legacy /news/ index URLs redirect
// to /notes/, while individual news pages keep their old URLs as archive.
export function notesPath(lang) {
  return lang === "en" ? "/en/notes/" : "/notes/";
}
function notesUrl(lang) {
  return lang === "en" ? "https://diagnorium.com/en/notes/" : "https://diagnorium.ru/notes/";
}
export function postPath(lang, post) {
  return `${newsPath(lang)}${post.slug}/`;
}
export function postUrl(lang, post) {
  return `${lang === "en" ? "https://diagnorium.com" : "https://diagnorium.ru"}${postPath(lang, post)}`;
}
export function issuePath(lang, issue) {
  return `${newsPath(lang)}${issue.slug}/`;
}
export function issueUrl(lang, issue) {
  return `${lang === "en" ? "https://diagnorium.com" : "https://diagnorium.ru"}${issuePath(lang, issue)}`;
}

function ogImage(lang) {
  // Stored inside news/ and en/news/ (owned by openclaw on the VDS and rsynced by publish-vds.sh);
  // /assets is root-owned there, so news assets must not live there.
  return lang === "en" ? "https://diagnorium.com/en/news/news-og-en.png" : "https://diagnorium.ru/news/news-og-ru.png";
}

function ogImageAlt(lang) {
  return lang === "en"
    ? "Diagnorium News — Windows, Linux and Rust, version 1.7.3"
    : "Новости Diagnorium — Windows, Linux и Rust, версия 1.7.3";
}

// Per-story OG: a generated 1200×630 PNG under /news/<slug>/og.png (or the EN
// mirror) when the story has a cover/visual spec. Pre-B106 posts keep the
// language news card. If a generated file is missing, the generic card is used
// so no page ever points at a 404 image.
export function ogForPost(post, lang) {
  if (hasEditorialCover(post) && fs.existsSync(ogPathFor(lang, post))) {
    return { image: ogUrlFor(lang, post), alt: coverAlt(post, lang) };
  }
  return { image: ogImage(lang), alt: ogImageAlt(lang) };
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
  return clipText(v.lead || v.text || v.title, 158);
}

function indexTitle(lang) {
  return lang === "en" ? "Notes — Diagnorium" : "Заметки — Diagnorium";
}
function indexDescription(lang) {
  return lang === "en"
    ? "Separate Diagnorium news stories about Windows performance, moving to Linux and open-source Rust rewrites of paid Windows software — with primary sources."
    : "Отдельные новости Diagnorium: ускорение Windows, переезд на Linux и открытые переписывания платных программ на Rust — со ссылками на первоисточники.";
}

function editorialNote(lang) {
  return lang === "en"
    ? "Selection and wording are Diagnorium’s editorial opinion. Benchmarks and performance claims belong to the projects named; check the linked sources before installing anything."
    : "Выбор тем и формулировки — редакционное мнение Diagnorium. Бенчмарки и заявления о скорости принадлежат названным проектам; перед установкой проверьте связанные источники.";
}

const newsStyles = `  .news-hero{padding:44px 0 24px;max-width:840px}
  .news-hero h1{font-size:clamp(38px,4.5vw,60px);margin:16px 0 14px}
  .news-hero .lead{font-size:18px;max-width:720px}
  .news-meta{font-family:var(--mono);font-size:11.5px;color:var(--dim);margin:16px 0 0}
  .news-feed{display:flex;flex-direction:column;gap:34px;margin-top:22px}
  .news-day{display:flex;flex-direction:column;gap:14px;scroll-margin-top:24px}
  .news-day-head{display:flex;justify-content:space-between;gap:8px 16px;flex-wrap:wrap;align-items:baseline;border-top:2px solid var(--text);padding-top:10px}
  .news-day-archive{font-family:var(--mono);font-size:11.5px;letter-spacing:.03em;text-decoration:none;border-bottom:1px solid var(--accent);padding-bottom:2px;white-space:nowrap}
  .news-day-archive:hover,.news-day-archive:focus-visible{border-bottom-width:2px}
  .news-grid{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:14px 18px;align-items:stretch}
  .news-post{border-top:2px solid var(--text);padding-top:16px;max-width:880px;scroll-margin-top:24px}
  .news-grid .news-post{max-width:none;border:1px solid var(--line);border-radius:var(--radius);background:var(--card);padding:13px 15px 12px;display:flex;flex-direction:column}
  .news-grid .news-featured{grid-column:1/-1;border-top:2px solid var(--text);padding:18px 20px 14px;display:grid;grid-template-columns:minmax(0,1.02fr) minmax(0,0.98fr);gap:4px 24px;align-items:center}
  .news-card-cover{margin:0 0 12px;overflow:hidden;border-radius:var(--radius);background:var(--bg)}
  .news-card-cover .news-cover-art{display:block;width:100%;height:auto;aspect-ratio:16/9}
  .news-grid .news-post:not(.news-featured) .news-card-cover{margin:-13px -15px 12px;border-radius:var(--radius) var(--radius) 0 0}
  .news-grid .news-featured .news-card-cover{grid-column:2;grid-row:1;margin:0;border-radius:var(--radius)}
  .news-grid .news-featured .news-card-body{grid-column:1;grid-row:1}
  .news-card-body{display:flex;flex-direction:column;flex:1;min-width:0}
  .news-archive .news-card-cover{max-width:560px}
  .news-featured-label{font-family:var(--mono);font-size:10px;font-weight:600;letter-spacing:.1em;text-transform:uppercase;color:var(--signal);margin:0 0 6px}
  .news-post-head{display:flex;justify-content:space-between;gap:8px 16px;flex-wrap:wrap;align-items:baseline}
  .news-date{font-family:var(--mono);font-size:12px;letter-spacing:.04em;text-transform:uppercase;color:var(--muted)}
  .news-post h2{font-family:var(--serif);font-size:clamp(28px,3vw,40px);line-height:1.15;letter-spacing:-.015em;margin:7px 0 10px}
  .news-grid .news-post h2{font-size:clamp(20px,1.9vw,25px);line-height:1.16;margin:6px 0 7px}
  .news-grid .news-featured h2{font-size:clamp(26px,3.1vw,38px);line-height:1.1;margin:8px 0 10px}
  .news-post h2 a{color:inherit;text-decoration:none}
  .news-post h2 a:hover,.news-post h2 a:focus-visible{text-decoration:underline;text-decoration-thickness:2px}
  .news-post-lead{font-size:17px;color:var(--ink-soft);max-width:760px;margin:0}
  .news-grid .news-post-lead{font-size:14.5px;line-height:1.5}
  .news-grid .news-featured .news-post-lead{font-size:16px;line-height:1.55;max-width:820px}
  .news-card-foot{display:flex;justify-content:space-between;align-items:center;gap:10px;flex-wrap:wrap;margin:14px 0 0}
  .news-grid .news-card-foot{margin-top:auto;padding-top:12px}
  .news-card-facts{list-style:none;padding:0;margin:10px 0 0;display:flex;flex-direction:column;gap:4px;font-family:var(--mono);font-size:11px;line-height:1.45;color:var(--muted)}
  .news-card-facts li{overflow:hidden;text-overflow:ellipsis;white-space:nowrap;padding-left:11px;position:relative}
  .news-card-facts li::before{content:"";position:absolute;left:0;top:.55em;width:5px;height:5px;background:var(--accent);border-radius:50%}
  .news-claim{display:inline-flex;align-items:center;gap:5px;font-family:var(--mono);font-size:10px;font-weight:600;letter-spacing:.06em;text-transform:uppercase;color:var(--signal);border:1px solid currentColor;border-radius:2px;padding:1px 6px;white-space:nowrap}
  .news-reading-time{font-family:var(--mono);font-size:10.5px;letter-spacing:.04em;text-transform:uppercase;color:var(--muted)}
  .news-read{font-family:var(--mono);font-size:12px;letter-spacing:.03em;text-decoration:none;border-bottom:1px solid var(--accent);padding-bottom:2px;white-space:nowrap}
  .news-read:hover,.news-read:focus-visible{border-bottom-width:2px}
  .news-tag{font-family:var(--mono);font-size:10.5px;letter-spacing:.07em;text-transform:uppercase;color:var(--accent);margin:0 0 4px}
  .news-card-tag,.news-article-tag{margin:0}
  .news-sources{font-family:var(--mono);font-size:11.5px;color:var(--dim);line-height:1.7;overflow-wrap:anywhere}
  .news-sources a{overflow-wrap:anywhere}
  .news-empty{border:1px dashed var(--line);border-radius:8px;padding:18px;color:var(--muted)}
  .news-note{max-width:760px;margin:28px 0 0;font-size:12.5px;color:var(--dim)}
  .news-back{font-family:var(--mono);font-size:11.5px;letter-spacing:.03em;margin:0 0 18px}
  .news-article{max-width:880px;padding:34px 0 8px;scroll-margin-top:24px}
  .news-article h1{font-size:clamp(34px,4.2vw,54px);line-height:1.08;letter-spacing:-.03em;margin:12px 0 14px}
  .news-article .lead{font-size:19px;max-width:760px}
  .news-article-meta{display:flex;gap:10px 14px;align-items:baseline;flex-wrap:wrap;margin:14px 0 0}
  .news-article-meta .news-meta{margin:0}
  .news-cover-figure{margin:24px 0 0;max-width:880px}
  .news-cover-frame{border:1px solid var(--line);border-radius:var(--radius);overflow:hidden;background:var(--bg)}
  .news-cover-frame .news-cover-art{display:block;width:100%;height:auto;aspect-ratio:16/9}
  .news-cover-caption{margin:10px 0 0;font-family:var(--mono);font-size:11.5px;line-height:1.6;color:var(--muted)}
  .news-claim-note{margin:16px 0 0;max-width:820px;font-size:13px;line-height:1.55;color:var(--muted);display:flex;gap:8px;align-items:baseline;flex-wrap:wrap}
  .news-claim-note .news-claim{flex:none}
  .news-facts{margin:26px 0 0;max-width:880px;border-top:2px solid var(--text);padding-top:14px}
  .news-facts h2{font-family:var(--mono);font-size:11.5px;font-weight:600;letter-spacing:.08em;text-transform:uppercase;color:var(--accent);margin:0 0 10px}
  .news-facts ol{list-style:none;padding:0;margin:0;display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:10px 24px}
  .news-facts li{display:flex;gap:10px;align-items:baseline;border-top:1px solid var(--line);padding-top:9px;font-size:15.5px;line-height:1.45;color:var(--ink-soft)}
  .news-fact-num{font-family:var(--mono);font-size:11px;color:var(--accent);flex:none}
  .news-blocks{margin:26px 0 0;max-width:880px;display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:12px 18px}
  .news-block{border-top:2px solid var(--text);padding-top:12px}
  .news-block h2{font-family:var(--mono);font-size:11px;font-weight:600;letter-spacing:.08em;text-transform:uppercase;color:var(--accent);margin:0 0 7px}
  .news-block p{font-size:14.5px;line-height:1.55;margin:0;color:var(--ink-soft)}
  .news-story{margin-top:24px;padding-top:18px;border-top:1px solid var(--line);max-width:820px}
  .news-story p{font-size:17px;line-height:1.65;margin:0 0 12px}
  .news-story .news-sources{font-size:11.5px;line-height:1.7;margin:15px 0 0}
  .news-archive-note{border-left:3px solid var(--accent);padding:8px 0 8px 14px;margin:20px 0 0;max-width:760px;font-size:15.5px;line-height:1.55;color:var(--ink-soft)}
  .news-archive .news-feed{margin-top:26px}
  .news-archives{border-top:2px solid var(--text);margin-top:38px;padding-top:16px;max-width:880px}
  .news-archives h2{font-size:clamp(24px,2.4vw,30px);line-height:1.15;letter-spacing:-.02em;margin:0 0 6px}
  .news-archives-lead{font-size:14px;color:var(--muted);margin:0 0 14px}
  .news-archive-list{list-style:none;padding:0;margin:0;display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:12px 18px}
  .news-archive-item{border-top:1px solid var(--line);padding-top:10px;display:flex;flex-direction:column;gap:4px}
  .news-archive-title{font-size:16px;line-height:1.3;letter-spacing:-.01em;margin:0;font-weight:650}
  .news-archive-title a{color:inherit;text-decoration:none}
  .news-archive-title a:hover,.news-archive-title a:focus-visible{text-decoration:underline;text-decoration-thickness:2px}
  .news-archive-meta{display:flex;justify-content:space-between;align-items:center;gap:8px;flex-wrap:wrap;margin:2px 0 0;font-size:13px;color:var(--muted)}
  .news-archive-count{font-family:var(--mono);font-size:10.5px;letter-spacing:.04em;text-transform:uppercase;color:var(--muted)}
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
  @media(max-width:700px){.news-hero{padding-top:30px}.news-post h2{font-size:26px}.news-grid .news-post h2{font-size:20px}.news-grid .news-featured h2{font-size:27px}.news-grid{grid-template-columns:1fr}.news-grid .news-featured{grid-template-columns:1fr;gap:14px}.news-grid .news-featured .news-card-cover{grid-column:1;grid-row:1;margin:0}.news-grid .news-featured .news-card-body{grid-column:1;grid-row:2}.news-archive .news-card-cover{max-width:none}.news-facts ol,.news-blocks{grid-template-columns:1fr}.news-archive-list{grid-template-columns:1fr}.news-story p{font-size:16px}.news-materials ul{grid-template-columns:1fr}}`;

function indexLd(lang, posts) {
  const en = lang === "en";
  const title = indexTitle(lang);
  const description = indexDescription(lang);
  return {
    "@context": "https://schema.org",
    "@type": "CollectionPage",
    name: title,
    url: notesUrl(lang),
    description,
    inLanguage: en ? "en-US" : "ru-RU",
    isPartOf: { "@type": "WebSite", url: en ? "https://diagnorium.com/en/" : "https://diagnorium.ru/", name: "Diagnorium" },
    hasPart: posts.map((p) => ({
      "@type": "NewsArticle",
      headline: p[lang].title,
      url: postUrl(lang, p),
      datePublished: publishedAt(p),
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
        datePublished: publishedAt(post),
        dateModified: updatedAt(post),
        image: [ogForPost(post, lang).image],
        articleSection: post[lang].tag || (en ? "Notes" : "Заметки"),
        author: { "@type": "Organization", name: "Diagnorium", url: home },
        publisher: {
          "@type": "Organization",
          "@id": "https://diagnorium.ru/#organization",
          name: "Diagnorium",
          logo: { "@type": "ImageObject", url: "https://diagnorium.ru/assets/logo-512.png", width: 512, height: 512 },
        },
        isPartOf: { "@type": "CollectionPage", "@id": notesUrl(lang), name: indexTitle(lang) },
      },
      {
        "@type": "BreadcrumbList",
        "@id": `${url}#breadcrumbs`,
        itemListElement: [
          { "@type": "ListItem", position: 1, name: en ? "Home" : "Главная", item: home },
          { "@type": "ListItem", position: 2, name: en ? "Notes" : "Заметки", item: notesUrl(lang) },
          { "@type": "ListItem", position: 3, name: post[lang].title, item: url },
        ],
      },
    ],
  };
}

function archiveLd(lang, issue, articles) {
  const en = lang === "en";
  const url = issueUrl(lang, issue);
  const home = en ? "https://diagnorium.com/en/" : "https://diagnorium.ru/";
  return {
    "@context": "https://schema.org",
    "@graph": [
      {
        "@type": "CollectionPage",
        "@id": `${url}#archive`,
        name: issue[lang].title,
        description: issue[lang].lead,
        url,
        inLanguage: en ? "en-US" : "ru-RU",
        isPartOf: { "@type": "CollectionPage", "@id": notesUrl(lang), name: indexTitle(lang) },
        hasPart: articles.map((post) => ({
          "@type": "NewsArticle",
          headline: post[lang].title,
          url: postUrl(lang, post),
          datePublished: publishedAt(post),
        })),
      },
      {
        "@type": "BreadcrumbList",
        "@id": `${url}#breadcrumbs`,
        itemListElement: [
          { "@type": "ListItem", position: 1, name: en ? "Home" : "Главная", item: home },
          { "@type": "ListItem", position: 2, name: en ? "Notes" : "Заметки", item: notesUrl(lang) },
          { "@type": "ListItem", position: 3, name: issue[lang].title, item: url },
        ],
      },
    ],
  };
}

function pageHead(lang, posts) {
  const en = lang === "en";
  const url = newsUrl(lang);
  const title = indexTitle(lang);
  const description = indexDescription(lang);
  const image = ogImage(lang);
  const imageAlt = ogImageAlt(lang);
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
<meta property="og:image:alt" content="${escapeHtml(imageAlt)}">
<meta name="twitter:card" content="summary_large_image">
<meta name="twitter:title" content="${escapeHtml(title)}">
<meta name="twitter:description" content="${escapeHtml(description)}">
<meta name="twitter:image" content="${image}">
<meta name="twitter:image:alt" content="${escapeHtml(imageAlt)}">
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
<link rel="alternate" hreflang="ru" href="https://diagnorium.ru/notes/">
<link rel="alternate" hreflang="en" href="https://diagnorium.com/en/notes/">
<link rel="alternate" hreflang="x-default" href="https://diagnorium.com/en/notes/">
<link rel="alternate" type="application/rss+xml" title="Diagnorium — ${en ? "news archive" : "архив новостей"}" href="${newsPath(lang)}rss.xml">
<script src="/assets/metrica.js" defer></script>`;
}

function articleHead(lang, post) {
  const en = lang === "en";
  const url = postUrl(lang, post);
  const ruUrl = postUrl("ru", post);
  const enUrl = postUrl("en", post);
  const title = `${post[lang].title} — Diagnorium`;
  const description = metaDescription(post, lang);
  const { image, alt: imageAlt } = ogForPost(post, lang);
  const modifiedMeta = post.updated_at ? `\n<meta property="article:modified_time" content="${escapeHtml(updatedAt(post))}">` : "";
  const tagMeta = post[lang].tag ? `\n<meta property="article:tag" content="${escapeHtml(post[lang].tag)}">` : "";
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
<meta property="og:image:alt" content="${escapeHtml(imageAlt)}">
<meta property="article:published_time" content="${escapeHtml(publishedAt(post))}">${modifiedMeta}
<meta property="article:section" content="${en ? "Notes" : "Заметки"}">${tagMeta}
<meta name="twitter:card" content="summary_large_image">
<meta name="twitter:title" content="${escapeHtml(title)}">
<meta name="twitter:description" content="${escapeHtml(description)}">
<meta name="twitter:image" content="${image}">
<meta name="twitter:image:alt" content="${escapeHtml(imageAlt)}">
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
<link rel="alternate" type="application/rss+xml" title="Diagnorium — ${en ? "news archive" : "архив новостей"}" href="${newsPath(lang)}rss.xml">
<script src="/assets/metrica.js" defer></script>`;
}

function archiveHead(lang, issue, articles) {
  const en = lang === "en";
  const url = issueUrl(lang, issue);
  const ruUrl = issueUrl("ru", issue);
  const enUrl = issueUrl("en", issue);
  const title = `${issue[lang].title} — ${en ? "archive" : "архив"} — Diagnorium`;
  const description = clipText(issue[lang].lead, 158);
  const image = ogImage(lang);
  const imageAlt = ogImageAlt(lang);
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
<meta property="og:type" content="website">
<meta property="og:url" content="${url}">
<meta property="og:locale" content="${en ? "en_US" : "ru_RU"}">
<meta property="og:image" content="${image}">
<meta property="og:image:type" content="image/png">
<meta property="og:image:width" content="1200">
<meta property="og:image:height" content="630">
<meta property="og:image:alt" content="${escapeHtml(imageAlt)}">
<meta name="twitter:card" content="summary_large_image">
<meta name="twitter:title" content="${escapeHtml(title)}">
<meta name="twitter:description" content="${escapeHtml(description)}">
<meta name="twitter:image" content="${image}">
<meta name="twitter:image:alt" content="${escapeHtml(imageAlt)}">
<link rel="icon" href="/favicon.ico" sizes="any">
<link rel="icon" type="image/png" sizes="32x32" href="/assets/logo-32.png">
<link rel="icon" type="image/svg+xml" sizes="any" href="/assets/logo.svg">
<link rel="apple-touch-icon" sizes="180x180" href="/assets/apple-touch-icon.png">
<link rel="manifest" href="/site.webmanifest">
<link rel="stylesheet" href="/style.css?v=${styleVersion}">
<style>
${newsStyles}
</style>
<script type="application/ld+json">${JSON.stringify(archiveLd(lang, issue, articles))}</script>
<link rel="alternate" hreflang="ru" href="${ruUrl}">
<link rel="alternate" hreflang="en" href="${enUrl}">
<link rel="alternate" hreflang="x-default" href="${enUrl}">
<link rel="alternate" type="application/rss+xml" title="Diagnorium — ${en ? "news archive" : "архив новостей"}" href="${newsPath(lang)}rss.xml">
<script src="/assets/metrica.js" defer></script>`;
}

function nav(lang, alternates) {
  const en = lang === "en";
  const home = en ? "/en/" : "/";
  const ruNews = alternates?.ru || "https://diagnorium.ru/notes/";
  const enNews = alternates?.en || "https://diagnorium.com/en/notes/";
  return `<header class="top">
    <a class="brand" href="${home}" aria-label="Diagnorium — ${en ? "home" : "на главную"}">
      <img class="brand-mark" src="/assets/logo.svg" width="36" height="36" alt=""><span>Diagnorium</span>
    </a>
    <nav class="top-nav" aria-label="${en ? "Navigation" : "Навигация"}">
      <a href="${home}#how">${en ? "How it works" : "Как это работает"}</a>
      <a href="${notesPath(lang)}" aria-current="page">${en ? "Notes" : "Заметки"}</a>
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
        <a href="${notesPath(lang)}">${en ? "Notes" : "Заметки"}</a>
        <a href="https://t.me/diagnorium" target="_blank" rel="noopener">${en ? "Telegram channel" : "Telegram-канал"}</a>
        <a href="${en ? "/en/beyond-windows/" : "/beyond-windows/"}">${en ? "Life after Windows" : "Жизнь после Windows"}</a>
        <a href="https://links.martiyanov.com/">${en ? "All projects" : "Все проекты"}</a>
      </nav>
    </div>
    <p class="footer-note">${en
      ? "Notes: guides, explainers, releases and archived news. Every material has a date and links to its sources."
      : "Заметки: инструкции, разборы, релизы и архив новостей. У каждого материала есть дата и ссылки на источники."}</p>
  </footer>`;
}

function metrikaPixel(lang) {
  const id = lang === "en" ? "115186892" : "115186874";
  return `<noscript><div class="metrika-pixel" aria-hidden="true"><img src="https://mc.yandex.ru/watch/${id}" alt="" width="1" height="1"></div></noscript>`;
}

function sourceLinks(item, lang) {
  return item.sources
    .map((s) => `<a href="${escapeHtml(s.url)}" target="_blank" rel="noopener">${escapeHtml(s.label)}</a>`)
    .join(" · ");
}

function renderStory(post, lang) {
  const en = lang === "en";
  const v = post[lang];
  return `<div class="news-story">
        <p>${escapeHtml(v.text)}</p>
        <p class="news-sources">${en ? "Sources" : "Источники"}: ${sourceLinks(v, lang)}</p>
      </div>`;
}

function readingMinutes(post, lang) {
  const v = post[lang];
  const words = `${v.title || ""} ${v.lead || ""} ${v.text || ""}`.trim().split(/\s+/u).filter(Boolean).length;
  const wordsPerMinute = lang === "en" ? 200 : 160;
  return Math.max(1, Math.round(words / wordsPerMinute));
}

function claimBadge(post, lang) {
  if (!post.claim_status) return "";
  const label = CLAIM_LABELS[post.claim_status]?.[lang];
  return label ? `<span class="news-claim">${escapeHtml(label)}</span>` : "";
}

function coverFigure(post, lang) {
  if (!hasEditorialCover(post)) return "";
  const en = lang === "en";
  const visual = post.visual || {};
  const caption = post.cover?.caption?.[lang] || "";
  const attribution = visual.attribution?.[lang] || post.claim_note?.[lang] || "";
  const captionText = caption || attribution || (en ? "Infographic for the story" : "Инфографика к новости");
  return `<figure class="news-cover-figure">
        <div class="news-cover-frame">${renderCoverSvg(post, lang)}</div>
        <figcaption class="news-cover-caption">${escapeHtml(captionText)}</figcaption>
      </figure>`;
}

function claimNoteHtml(post, lang) {
  if (!post.claim_note) return "";
  return `<p class="news-claim-note">${claimBadge(post, lang)}<span>${escapeHtml(post.claim_note[lang])}</span></p>`;
}

function factsBlock(post, lang) {
  const facts = post[lang].key_facts;
  if (!Array.isArray(facts) || !facts.length) return "";
  const en = lang === "en";
  const titleId = `news-facts-title-${post.slug}-${lang}`;
  return `<section class="news-facts" aria-labelledby="${escapeHtml(titleId)}">
        <h2 id="${escapeHtml(titleId)}">${en ? "Key facts" : "Ключевые факты"}</h2>
        <ol>
          ${facts.map((fact, i) => `<li><span class="news-fact-num">${String(i + 1).padStart(2, "0")}</span><span>${escapeHtml(fact)}</span></li>`).join("\n          ")}
        </ol>
      </section>`;
}

function storyBlocks(post, lang) {
  const en = lang === "en";
  const v = post[lang];
  const blocks = [
    ["what", en ? "What happened" : "Что случилось", v.summary],
    ["why", en ? "Why it matters" : "Почему важно", v.why_it_matters],
    ["todo", en ? "What to do" : "Что делать", v.what_to_do],
  ].filter(([, , text]) => typeof text === "string" && text.trim());
  if (!blocks.length) return "";
  return `<section class="news-blocks" aria-label="${en ? "What happened, why it matters, what to do" : "Что случилось, почему важно, что делать"}">
        ${blocks.map(([key, title, text]) => `<div class="news-block news-block-${key}"><h2>${title}</h2><p>${escapeHtml(text.trim())}</p></div>`).join("\n        ")}
      </section>`;
}

function renderCard(post, lang, { featured = false } = {}) {
  const en = lang === "en";
  const v = post[lang];
  const href = postPath(lang, post);
  const tag = v.tag ? `<span class="news-tag news-card-tag">${escapeHtml(v.tag)}</span>` : "";
  const readMinutes = readingMinutes(post, lang);
  const readingTime = en ? `${readMinutes} min read` : `${readMinutes} мин чтения`;
  const featuredLabel = featured ? `<p class="news-featured-label">${en ? "Top story" : "Главное"}</p>` : "";
  const cover = hasEditorialCover(post) ? `<div class="news-card-cover">${renderCoverSvg(post, lang)}</div>` : "";
  const facts = Array.isArray(v.key_facts) && v.key_facts.length
    ? `<ul class="news-card-facts">${v.key_facts.slice(0, featured ? 3 : 2).map((fact) => `<li>${escapeHtml(fact)}</li>`).join("")}</ul>`
    : "";
  return `<article class="news-post news-post-card${featured ? " news-featured" : ""}" id="post-${post.slug}" aria-labelledby="post-${post.slug}-title"${featured ? ' data-featured="true"' : ""}>
        ${cover}<div class="news-card-body">
        ${featuredLabel}<div class="news-post-head">
          <time class="news-date" datetime="${post.date}">${formatDate(post.date, lang)}</time>
          ${tag}${claimBadge(post, lang)}
        </div>
        <h2 id="post-${post.slug}-title"><a href="${href}">${escapeHtml(v.title)}</a></h2>
        <p class="news-post-lead">${escapeHtml(v.lead || "")}</p>
        ${facts}
        <p class="news-card-foot"><span class="news-reading-time">${readingTime}</span><a class="news-read" href="${href}">${en ? "Read" : "Читать"} <span aria-hidden="true">→</span></a></p>
        </div>
      </article>`;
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

function archiveBlock(lang, issues) {
  if (!issues.length) return "";
  const en = lang === "en";
  const sortedIssues = [...issues].sort((a, b) => b.date.localeCompare(a.date));
  const items = sortedIssues.map((issue) => {
    const href = issuePath(lang, issue);
    return `<li class="news-archive-item">
        <time class="news-date" datetime="${issue.date}">${formatDate(issue.date, lang)}</time>
        <h3 class="news-archive-title"><a href="${href}">${escapeHtml(issue[lang].title)}</a></h3>
        <p class="news-archive-meta"><span class="news-archive-count">${storyCountLabel(issue.articles.length, lang)}</span><a class="news-read" href="${href}">${en ? "Open issue" : "Открыть выпуск"} <span aria-hidden="true">→</span></a></p>
      </li>`;
  }).join("\n      ");
  return `<section class="news-archives" id="news-archive" aria-labelledby="news-archive-title">
      <h2 id="news-archive-title">${en ? "Issue archive" : "Архив выпусков"}</h2>
      <p class="news-archives-lead">${en ? "Every daily issue keeps its own page and links to the stories it was split into." : "У каждого ежедневного выпуска осталась своя страница со ссылками на новости, на которые он разделён."}</p>
      <ol class="news-archive-list">
      ${items}
      </ol>
    </section>`;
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

function dateGroups(posts) {
  const groups = [];
  for (const post of posts) {
    const last = groups[groups.length - 1];
    if (last && last.date === post.date) last.posts.push(post);
    else groups.push({ date: post.date, posts: [post] });
  }
  return groups;
}

function materials(lang, posts, issues) {
  const en = lang === "en";
  const compare = posts.find((p) => p.slug === "2026-12-25-aida64-vs-diagnorium")
    || posts.find((p) => /aida64/i.test(`${p.ru.title} ${p.en.title}`) && /(vs|или|or)/i.test(`${p.ru.title} ${p.en.title}`))
    || posts.find((p) => /aida64/i.test(`${p.ru.title} ${p.en.title}`));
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

export function renderPage(lang, posts, issues = []) {
  const en = lang === "en";
  const sorted = [...posts].sort((a, b) => b.date.localeCompare(a.date));
  const issueByDate = new Map(issues.map((issue) => [issue.date, issue]));
  const newestSlug = sorted[0]?.slug;
  const feed = sorted.length
    ? dateGroups(sorted).map((group) => {
      const issue = issueByDate.get(group.date);
      const archiveLink = issue
        ? `<a class="news-day-archive" href="${issuePath(lang, issue)}">${en ? "Issue archive" : "Выпуск-архив"} <span aria-hidden="true">→</span></a>`
        : "";
      const cards = group.posts.map((p) => renderCard(p, lang, { featured: p.slug === newestSlug })).join("\n      ");
      return `<section class="news-day" id="post-${group.date}" aria-label="${en ? "News for" : "Новости за"} ${formatDate(group.date, lang)}">
      <div class="news-day-head">
        <time class="news-date" datetime="${group.date}">${formatDate(group.date, lang)}</time>
        ${archiveLink}
      </div>
      <div class="news-grid">
      ${cards}
      </div>
    </section>`;
    }).join("\n    ")
    : `<p class="news-empty">${en ? "The first news story is coming soon." : "Первая новость скоро появится."}</p>`;
  const hero = en
    ? { kicker: "Notes · Diagnorium", title: "Notes", lead: "Guides, explainers, releases and notes about Diagnorium and Windows. One section instead of a daily news feed; every item has a date.", meta: `Updated as new notes are ready · <a href="/en/news/rss.xml">RSS</a> · <a href="https://t.me/diagnorium" target="_blank" rel="noopener">Telegram channel</a>` }
    : { kicker: "Заметки · Diagnorium", title: "Заметки", lead: "Инструкции, разборы, релизы и заметки о Diagnorium и Windows. Один раздел вместо ежедневной новостной ленты; у каждого материала есть дата.", meta: `Обновляется по мере выхода заметок · <a href="/news/rss.xml">RSS</a> · <a href="https://t.me/diagnorium" target="_blank" rel="noopener">Telegram-канал</a>` };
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
    <section class="news-feed" aria-label="${en ? "News" : "Новости"}">
    ${feed}
    </section>
    ${archiveBlock(lang, issues)}
    ${materials(lang, sorted, issues)}
    <p class="news-note">${editorialNote(lang)}</p>
  </main>
  ${footer(lang)}
</div>
${metrikaPixel(lang)}
</body>
</html>
`;
}

export function renderPostPage(lang, post, posts, issues = []) {
  const en = lang === "en";
  const v = post[lang];
  const sorted = [...posts].sort((a, b) => b.date.localeCompare(a.date));
  const at = sorted.findIndex((p) => p.slug === post.slug);
  const newer = at > 0 ? sorted[at - 1] : null;
  const older = at >= 0 && at < sorted.length - 1 ? sorted[at + 1] : null;
  const issue = post.issue ? issues.find((i) => i.slug === post.issue) : null;
  const ruUrl = postUrl("ru", post);
  const enUrl = postUrl("en", post);
  const share = shareLinks(lang, post);
  const related = [
    newer ? `<a href="${postPath(lang, newer)}">← ${en ? "Newer" : "Новее"}: ${escapeHtml(newer[lang].title)}</a>` : "",
    older ? `<a href="${postPath(lang, older)}">${en ? "Older" : "Раньше"}: ${escapeHtml(older[lang].title)} →</a>` : "",
    issue ? `<a href="${issuePath(lang, issue)}">${en ? "Archive" : "Архив"} · ${formatDate(issue.date, lang)}</a>` : "",
    `<a href="${notesPath(lang)}">${en ? "All notes" : "Все заметки"}</a>`,
  ].filter(Boolean).join("\n        ");
  const tag = v.tag ? ` <span class="news-tag news-article-tag">${escapeHtml(v.tag)}</span>` : "";
  return `<!doctype html>
<html lang="${en ? "en" : "ru"}">
<head>
${articleHead(lang, post)}
</head>
<body>
<div class="wrap">
  ${nav(lang, { ru: ruUrl, en: enUrl })}
  <main>
    <article class="news-article" id="post-${post.slug}" aria-labelledby="article-title">
      <p class="news-back"><a href="${notesPath(lang)}">← ${en ? "All notes" : "Все заметки"}</a></p>
      <header>
        <div class="pill"><span class="dot"></span> ${en ? "Notes · Diagnorium" : "Заметки · Diagnorium"}</div>
        <p class="news-article-meta"><time class="news-date" datetime="${post.date}">${formatDate(post.date, lang)}</time>${tag}${claimBadge(post, lang)}</p>
        <h1 id="article-title">${escapeHtml(v.title)}</h1>
        <p class="lead">${escapeHtml(v.lead || "")}</p>
      </header>
      ${coverFigure(post, lang)}
      ${claimNoteHtml(post, lang)}
      ${factsBlock(post, lang)}
      ${storyBlocks(post, lang)}
      ${renderStory(post, lang)}
      <div class="news-share" aria-label="${en ? "Share this note" : "Поделиться заметкой"}">
        <span class="news-share-label">${en ? "Share" : "Поделиться"}:</span>
        <a href="${escapeHtml(share.tg)}" target="_blank" rel="noopener">Telegram</a>
        <a href="${escapeHtml(share.social.href)}" target="_blank" rel="noopener">${escapeHtml(share.social.label)}</a>
        <button type="button" data-share-copy data-share-url="${escapeHtml(postUrl(lang, post))}" data-copied="${en ? "Link copied" : "Ссылка скопирована"}" data-failed="${en ? "Could not copy — select the address in the browser bar" : "Не удалось скопировать — скопируйте адрес из строки браузера"}">${en ? "Copy link" : "Скопировать ссылку"}</button>
        <span class="news-share-status" role="status" aria-live="polite"></span>
      </div>
      <footer class="news-article-foot">
        <p class="news-note">${editorialNote(lang)}</p>
        <nav class="news-related" aria-label="${en ? "Other notes" : "Другие материалы"}">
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

export function renderIssuePage(lang, issue, posts, issues = []) {
  const en = lang === "en";
  const bySlug = new Map(posts.map((p) => [p.slug, p]));
  const articles = issue.articles.map((slug) => bySlug.get(slug)).filter(Boolean);
  const others = issues.filter((i) => i.slug !== issue.slug);
  const ruUrl = issueUrl("ru", issue);
  const enUrl = issueUrl("en", issue);
  const cards = articles.map((p) => renderCard(p, lang)).join("\n      ");
  const related = [
    ...others.map((i) => `<a href="${issuePath(lang, i)}">${en ? "Issue" : "Выпуск"} · ${formatDate(i.date, lang)}: ${escapeHtml(i[lang].title)}</a>`),
    `<a href="${notesPath(lang)}">${en ? "All notes" : "Все заметки"}</a>`,
  ].join("\n        ");
  return `<!doctype html>
<html lang="${en ? "en" : "ru"}">
<head>
${archiveHead(lang, issue, articles)}
</head>
<body>
<div class="wrap">
  ${nav(lang, { ru: ruUrl, en: enUrl })}
  <main>
    <div class="news-article news-archive" id="post-${issue.date}">
      <p class="news-back"><a href="${notesPath(lang)}">← ${en ? "All notes" : "Все заметки"}</a></p>
      <header>
        <div class="pill"><span class="dot"></span> ${en ? "Issue archive · Diagnorium" : "Архив выпуска · Diagnorium"}</div>
        <p class="news-article-meta"><time class="news-date" datetime="${issue.date}">${formatDate(issue.date, lang)}</time></p>
        <h1 id="archive-title">${escapeHtml(issue[lang].title)}</h1>
        <p class="lead">${escapeHtml(issue[lang].lead || "")}</p>
        <p class="news-archive-note">${en
          ? "This issue has been split into separate news stories. Open the one you need — each has its own URL, sources and share buttons."
          : "Этот выпуск разделён на отдельные новости. Откройте нужную — у неё свой адрес, источники и кнопки «Поделиться»."}</p>
      </header>
      <section class="news-feed" aria-label="${en ? "Stories from this issue" : "Материалы этого выпуска"}">
      ${cards}
      </section>
      <footer class="news-article-foot">
        <p class="news-note">${editorialNote(lang)}</p>
        <nav class="news-related" aria-label="${en ? "Other issues" : "Другие выпуски"}">
        ${related}
        </nav>
      </footer>
    </div>
  </main>
  ${footer(lang)}
</div>
${metrikaPixel(lang)}
</body>
</html>
`;
}

export function renderRss(lang, posts) {
  const en = lang === "en";
  const url = newsUrl(lang);
  const notesLink = notesUrl(lang);
  const sorted = [...posts].sort((a, b) => b.date.localeCompare(a.date)).slice(0, 50);
  const items = sorted.map((p) => {
    const v = p[lang];
    const link = postUrl(lang, p);
    const desc = v.description || v.lead;
    const pub = new Date(`${p.date}T10:00:00+03:00`).toUTCString();
    return `    <item>
      <title>${escapeXml(v.title)}</title>
      <link>${escapeXml(link)}</link>
      <guid isPermaLink="true">${escapeXml(link)}</guid>
      <pubDate>${escapeXml(pub)}</pubDate>
      <category>${escapeXml(v.tag || (en ? "Note" : "Заметка"))}</category>
      <description>${escapeXml(desc)}</description>
    </item>`;
  }).join("\n");
  return `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0" xmlns:atom="http://www.w3.org/2005/Atom">
  <channel>
    <title>${escapeXml(en ? "Diagnorium — Notes" : "Diagnorium — Заметки")}</title>
    <link>${notesLink}</link>
    <atom:link href="${url}rss.xml" rel="self" type="application/rss+xml"/>
    <description>${escapeXml(en
      ? "Diagnorium Notes: guides, explainers, releases and archived news about Windows performance, Linux migration and open-source Rust rewrites."
      : "Заметки Diagnorium: инструкции, разборы, релизы и архив новостей об ускорении Windows, переезде на Linux и открытых переписываниях платных программ на Rust.")}</description>
    <language>${en ? "en-US" : "ru-RU"}</language>
    <lastBuildDate>${new Date(`${sorted[0]?.date || "2026-12-24"}T10:00:00+03:00`).toUTCString()}</lastBuildDate>
${items}
  </channel>
</rss>
`;
}

function sitemapEntry(lang, ownUrl, otherLangUrl, lastmod, priority) {
  const ru = lang === "en" ? otherLangUrl : ownUrl;
  const en = lang === "en" ? ownUrl : otherLangUrl;
  return `  <url>
    <loc>${escapeXml(ownUrl)}</loc>
    <lastmod>${lastmod}</lastmod>
    <changefreq>monthly</changefreq>
    <priority>${priority}</priority>
    <xhtml:link rel="alternate" hreflang="ru" href="${escapeXml(ru)}"/>
    <xhtml:link rel="alternate" hreflang="en" href="${escapeXml(en)}"/>
    <xhtml:link rel="alternate" hreflang="x-default" href="${escapeXml(en)}"/>
  </url>`;
}

function sitemapArticleEntries(lang, posts) {
  return posts.map((p) => sitemapEntry(lang, postUrl(lang, p), postUrl(lang === "en" ? "ru" : "en", p), p.date, "0.6")).join("\n");
}

function sitemapIssueEntries(lang, issues) {
  return issues.map((i) => sitemapEntry(lang, issueUrl(lang, i), issueUrl(lang === "en" ? "ru" : "en", i), i.date, "0.4")).join("\n");
}

export function updateSitemap(file, lang, posts, updated, issues = []) {
  const filePath = path.join(site, file);
  if (!fs.existsSync(filePath)) return;
  let s = fs.readFileSync(filePath, "utf8");
  if (updated) {
    const loc = notesUrl(lang);
    const at = s.indexOf(`<loc>${loc}</loc>`);
    if (at >= 0) {
      const before = s.slice(0, at);
      const after = s.slice(at).replace(/<lastmod>[^<]*<\/lastmod>/, `<lastmod>${updated}</lastmod>`);
      s = before + after;
    }
  }
  const entries = [sitemapArticleEntries(lang, posts), sitemapIssueEntries(lang, issues)].filter(Boolean).join("\n");
  const block = `  <!-- news:articles:start -->\n${entries}\n  <!-- news:articles:end -->`;
  const re = /  <!-- news:articles:start -->[\s\S]*?  <!-- news:articles:end -->/;
  if (re.test(s)) s = s.replace(re, block);
  else s = s.replace(/<\/urlset>\s*$/, `${block}\n</urlset>\n`);
  fs.writeFileSync(filePath, s);
}

// Only generated slug directories live beside index.html, rss.xml and posts.json.
// Remove the ones that no longer have an article or an archive page.
function pruneStaleDirs(rootDir, keep) {
  if (!fs.existsSync(rootDir)) return [];
  const removed = [];
  for (const entry of fs.readdirSync(rootDir, { withFileTypes: true })) {
    if (!entry.isDirectory() || !SLUG_RE.test(entry.name) || keep.has(entry.name)) continue;
    const full = path.join(rootDir, entry.name);
    if (!fs.existsSync(path.join(full, "index.html"))) continue;
    fs.rmSync(full, { recursive: true, force: true });
    removed.push(entry.name);
  }
  return removed;
}

export function buildNews() {
  const { raw, posts, issues } = loadNews();
  const updated = posts[0]?.date || issues[0]?.date || raw.updated || "";
  fs.mkdirSync(path.join(site, "news"), { recursive: true });
  fs.mkdirSync(path.join(site, "en", "news"), { recursive: true });
  // Remove per-story OG files from stories that no longer have a cover/visual
  // spec; generate the deterministic OG PNGs before writing HTML so ogForPost()
  // sees the files and every story page points at an existing 1200×630 image.
  for (const post of posts) {
    if (hasEditorialCover(post)) continue;
    for (const lang of ["ru", "en"]) {
      const stale = ogPathFor(lang, post);
      if (fs.existsSync(stale)) fs.rmSync(stale, { force: true });
    }
  }
  const og = generateNewsOg(posts);
  for (const post of posts) {
    for (const lang of ["ru", "en"]) {
      const dir = path.join(site, lang === "en" ? "en/news" : "news", post.slug);
      fs.mkdirSync(dir, { recursive: true });
      fs.writeFileSync(path.join(dir, "index.html"), renderPostPage(lang, post, posts, issues));
    }
  }
  for (const issue of issues) {
    for (const lang of ["ru", "en"]) {
      const dir = path.join(site, lang === "en" ? "en/news" : "news", issue.slug);
      fs.mkdirSync(dir, { recursive: true });
      fs.writeFileSync(path.join(dir, "index.html"), renderIssuePage(lang, issue, posts, issues));
    }
  }
  // The single /notes/ index replaces the former /news/ section index.
  // Legacy /news/ and /en/news/ URLs redirect to /notes/ in nginx.
  for (const staleIndex of [path.join(site, "news", "index.html"), path.join(site, "en", "news", "index.html")]) {
    if (fs.existsSync(staleIndex)) fs.rmSync(staleIndex);
  }
  fs.writeFileSync(path.join(site, "news", "rss.xml"), renderRss("ru", posts));
  fs.writeFileSync(path.join(site, "en", "news", "rss.xml"), renderRss("en", posts));
  const publicPosts = { updated, posts, issues };
  fs.writeFileSync(postsPath, JSON.stringify(publicPosts, null, 2) + "\n");
  const keep = new Set([...posts.map((p) => p.slug), ...issues.map((i) => i.slug)]);
  const pruned = [
    ...pruneStaleDirs(path.join(site, "news"), keep),
    ...pruneStaleDirs(path.join(site, "en", "news"), keep),
  ];
  updateSitemap("sitemap.xml", "ru", posts, updated, issues);
  updateSitemap("sitemap-en.xml", "en", posts, updated, issues);
  return { posts: posts.length, issues: issues.length, updated, pruned, og };
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  const out = buildNews();
  const ogInfo = out.og.rendered.length
    ? `, OG ${out.og.rendered.length} rendered`
    : out.og.fallback.length || out.og.failed.length
      ? `, OG fallback ${out.og.fallback.length}, failed ${out.og.failed.length}`
      : "";
  console.log(`News built: ${out.posts} article(s), ${out.issues} archive issue(s), updated ${out.updated}${out.pruned.length ? `, pruned ${out.pruned.join(", ")}` : ""}${ogInfo}`);
}
