#!/usr/bin/env node
// Validate a news draft, add it to landing/diagnorium/news/posts.json and rebuild
// the static pages. Every story gets its own permanent page at /news/<slug>/ and
// /en/news/<slug>/.
//
// Preferred draft schema — one entry per separate news story:
// {
//   "date": "YYYY-MM-DD",
//   "issue": {                                  // optional archive of the day
//     "slug": "2026-12-26-daily-slug",          // optional, defaults to --slug or the date
//     "ru": {"title": "...", "lead": "..."}, "en": {"title": "...", "lead": "..."}
//   },
//   "articles": [
//     {
//       "slug": "2026-12-26-meaningful-slug",
//       "ru": {"tag": "...", "title": "...", "lead": "...", "description": "80-170 chars",
//              "text": "...", "sources": [{"label": "...", "url": "https://..."}]},
//       "en": { ... same shape ... }
//     }
//   ]
// }
//
// Legacy daily-digest schema is still accepted (ru/en with `items`): each item is
// split into its own story. An item may carry its own `slug`, `lead` and
// `description`; otherwise a slug is derived from the English title, the lead
// from the first sentences of the text and the description from the lead. The
// digest itself is kept as an archive page at /news/<issue slug>/.
// With --replace, all stories and archive entries for that date are replaced.
import fs from "node:fs";
import path from "node:path";
import { repo, newsDir, buildNews } from "./build-news.mjs";

const args = process.argv.slice(2);
function arg(name, fallback = "") {
  const i = args.indexOf(name);
  return i >= 0 && args[i + 1] ? args[i + 1] : fallback;
}
const date = arg("--date");
if (!/^\d{4}-\d{2}-\d{2}$/.test(date)) {
  console.error("Usage: node scripts/news/ingest-news.mjs --date YYYY-MM-DD [--slug ISSUE-SLUG] [--incoming PATH] [--replace]");
  process.exit(2);
}
const incoming = arg("--incoming") || path.join(repo, "..", "incoming", `${date}.json`);
const replace = args.includes("--replace");
const postsFile = path.join(newsDir, "posts.json");
const SLUG_RE = /^[a-z0-9]+(?:-[a-z0-9]+)*$/;
const MAX_ARTICLES = 5;

function fail(message) {
  throw new Error(message);
}

function cleanText(value, field, max) {
  if (typeof value !== "string") fail(`${field}: expected string`);
  const s = value.trim();
  if (!s) fail(`${field}: empty`);
  if (s.length > max) fail(`${field}: too long (${s.length} > ${max})`);
  if (/[<>]/.test(s)) fail(`${field}: HTML tags are not allowed`);
  return s;
}

function cleanSlug(value, field) {
  if (typeof value !== "string" || !SLUG_RE.test(value) || value.length > 80) {
    fail(`${field}: use a-z, 0-9 and hyphens, max 80 chars`);
  }
  return value;
}

function cleanSources(value, field) {
  if (!Array.isArray(value) || value.length < 1 || value.length > 4) fail(`${field}: expected 1–4 links`);
  return value.map((s, j) => {
    const label = cleanText(s?.label, `${field}[${j}].label`, 100);
    let u;
    try { u = new URL(s?.url); } catch { fail(`${field}[${j}]: invalid URL`); }
    if (u.protocol !== "https:") fail(`${field}[${j}]: only https URLs`);
    return { label, url: u.toString() };
  });
}

function clipWords(value, max) {
  const s = String(value || "").replace(/\s+/g, " ").trim();
  if (s.length <= max) return s;
  const cut = s.slice(0, Math.max(1, max - 1));
  const at = cut.lastIndexOf(" ");
  const base = at > max * 0.55 ? cut.slice(0, at) : cut;
  return `${base.replace(/[\s,;:—–-]+$/u, "")}…`;
}

function firstSentences(text, max = 280) {
  const s = String(text).replace(/\s+/g, " ").trim();
  if (s.length <= max) return s;
  const cut = s.slice(0, max);
  const ends = [...cut.matchAll(/[.!?](?=\s|$)/g)];
  if (ends.length) {
    const end = ends[ends.length - 1].index + 1;
    if (end >= 80) return cut.slice(0, end);
  }
  return clipWords(s, max);
}

function bestDescription(lead, text) {
  const l = String(lead || "").replace(/\s+/g, " ").trim();
  const t = String(text || "").replace(/\s+/g, " ").trim();
  if (l.length >= 80 && l.length <= 170) return l;
  let s = l.length >= 80 ? l : `${l} ${t}`.trim();
  if (s.length > 170) s = clipWords(s, 164);
  if (s.length < 80) s = clipWords(`${s} ${t}`.trim(), 164);
  if (s.length < 80 || s.length > 170) fail(`description: cannot compose 80–170 chars from lead/text (got ${s.length})`);
  return s;
}

const TRANSLIT = {
  а: "a", б: "b", в: "v", г: "g", д: "d", е: "e", ё: "e", ж: "zh", з: "z", и: "i", й: "y",
  к: "k", л: "l", м: "m", н: "n", о: "o", п: "p", р: "r", с: "s", т: "t", у: "u", ф: "f",
  х: "h", ц: "ts", ч: "ch", ш: "sh", щ: "sch", ъ: "", ы: "y", ь: "", э: "e", ю: "yu", я: "ya",
};

function slugify(value) {
  return [...String(value).toLowerCase()]
    .map((ch) => (ch in TRANSLIT ? TRANSLIT[ch] : ch))
    .join("")
    .normalize("NFKD")
    .replace(/[\u0300-\u036f]/g, "")
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "")
    .replace(/-{2,}/g, "-")
    .slice(0, 60)
    .replace(/-+$/g, "");
}

function validateLang(v, lang, field, { allowMissingLead = false } = {}) {
  if (!v || typeof v !== "object") fail(`${field}: object missing`);
  const out = {
    title: cleanText(v.title, `${field}.title`, 160),
    lead: v.lead === undefined && allowMissingLead ? firstSentences(v.text, 280) : cleanText(v.lead, `${field}.lead`, 600),
    text: cleanText(v.text, `${field}.text`, 3000),
    sources: cleanSources(v.sources, `${field}.sources`),
  };
  out.tag = v.tag === undefined ? (lang === "en" ? "News" : "Новости") : cleanText(v.tag, `${field}.tag`, 60);
  if (v.description !== undefined) {
    out.description = cleanText(v.description, `${field}.description`, 170);
    if (out.description.length < 80) fail(`${field}.description: expected at least 80 chars`);
  } else {
    out.description = bestDescription(out.lead, out.text);
  }
  return out;
}

function isNewSchema(draft) {
  return Array.isArray(draft?.articles);
}

function validateNewDraft(draft, { previousBySlug }) {
  if (!Array.isArray(draft.articles) || draft.articles.length < 1 || draft.articles.length > MAX_ARTICLES) {
    fail(`articles: expected 1–${MAX_ARTICLES} separate news stories`);
  }
  return draft.articles.map((a, i) => {
    if (!a || typeof a !== "object") fail(`articles[${i}]: object missing`);
    const slug = cleanSlug(a.slug, `articles[${i}].slug`);
    const prev = previousBySlug.get(slug);
    const ruIn = a.ru && typeof a.ru === "object" ? a.ru : {};
    const enIn = a.en && typeof a.en === "object" ? a.en : {};
    const ru = validateLang({ ...ruIn, description: ruIn.description ?? prev?.ru?.description }, "ru", `articles[${i}].ru`);
    const en = validateLang({ ...enIn, description: enIn.description ?? prev?.en?.description }, "en", `articles[${i}].en`);
    return { slug, ru, en, explicitSlug: true };
  });
}

function validateLegacyDraft(draft, { previousBySlug }) {
  if (!draft.ru || !draft.en || !Array.isArray(draft.ru.items) || !Array.isArray(draft.en.items)) {
    fail("draft: expected either articles[] (new format) or ru/en with items[] (legacy digest format)");
  }
  const n = draft.ru.items.length;
  if (n < 1 || n > MAX_ARTICLES || draft.en.items.length !== n) {
    fail(`items: expected 1–${MAX_ARTICLES} matching RU and EN items`);
  }
  return draft.ru.items.map((itemRu, i) => {
    const itemEn = draft.en.items[i];
    if (!itemRu || !itemEn || typeof itemRu !== "object" || typeof itemEn !== "object") fail(`items[${i}]: object missing`);
    const explicitSlug = itemRu.slug !== undefined || itemEn.slug !== undefined;
    let slug;
    if (explicitSlug) {
      slug = cleanSlug(itemRu.slug ?? itemEn.slug, `items[${i}].slug`);
    } else {
      const base = slugify(itemEn.title || itemRu.title || "") || "news";
      slug = `${date}-${base}`.slice(0, 80).replace(/-+$/g, "");
    }
    const prev = previousBySlug.get(slug);
    const ru = validateLang(
      { ...itemRu, description: itemRu.description ?? prev?.ru?.description, lead: itemRu.lead ?? prev?.ru?.lead },
      "ru", `items[${i}].ru`, { allowMissingLead: !itemRu.lead && !prev?.ru?.lead },
    );
    const en = validateLang(
      { ...itemEn, description: itemEn.description ?? prev?.en?.description, lead: itemEn.lead ?? prev?.en?.lead },
      "en", `items[${i}].en`, { allowMissingLead: !itemEn.lead && !prev?.en?.lead },
    );
    return { slug, ru, en, explicitSlug };
  });
}

function makeUniqueSlug(base, taken) {
  let slug = base;
  let n = 2;
  while (taken.has(slug)) {
    const suffix = `-${n}`;
    slug = `${base.slice(0, 80 - suffix.length)}${suffix}`;
    n += 1;
  }
  return slug;
}

function main() {
  const draft = JSON.parse(fs.readFileSync(incoming, "utf8"));
  if (draft?.date !== date) fail(`draft.date ${draft?.date} does not equal --date ${date}`);
  const raw = JSON.parse(fs.readFileSync(postsFile, "utf8"));
  const allPosts = Array.isArray(raw.posts) ? raw.posts : [];
  const allIssues = Array.isArray(raw.issues) ? raw.issues : [];
  const previousPosts = allPosts.filter((p) => p.date === date);
  const previousIssue = allIssues.find((i) => i.date === date) || null;
  if (previousPosts.length && !replace) {
    console.error(`News for ${date} already exists in posts.json (use --replace to overwrite deliberately).`);
    process.exit(3);
  }
  const previousBySlug = new Map(previousPosts.map((p) => [p.slug, p]));
  const remainingPosts = allPosts.filter((p) => p.date !== date);
  const remainingIssues = allIssues.filter((i) => i.date !== date);
  const newSchema = isNewSchema(draft);

  const articles = newSchema
    ? validateNewDraft(draft, { previousBySlug })
    : validateLegacyDraft(draft, { previousBySlug });

  // Archive issue: new drafts opt in with `issue`; legacy digests always keep one.
  let issueDraft = null;
  if (newSchema && draft.issue && typeof draft.issue === "object") issueDraft = draft.issue;
  if (!newSchema && (draft.ru?.title || draft.en?.title)) {
    issueDraft = {
      slug: draft.slug,
      ru: { title: draft.ru.title, lead: draft.ru.lead },
      en: { title: draft.en.title, lead: draft.en.lead },
    };
  }
  let issue = null;
  if (issueDraft) {
    const issueSlug = cleanSlug(
      arg("--slug") || issueDraft.slug || previousIssue?.slug || date,
      "issue.slug",
    );
    issue = {
      date,
      slug: issueSlug,
      articles: [],
      ru: {
        title: cleanText(issueDraft.ru?.title, "issue.ru.title", 160),
        lead: cleanText(issueDraft.ru?.lead, "issue.ru.lead", 800),
      },
      en: {
        title: cleanText(issueDraft.en?.title, "issue.en.title", 160),
        lead: cleanText(issueDraft.en?.lead, "issue.en.lead", 800),
      },
    };
  }

  const taken = new Set([
    ...remainingPosts.map((p) => p.slug),
    ...remainingIssues.map((i) => i.slug),
    ...(issue ? [issue.slug] : []),
  ]);
  const usedNow = new Set();
  const finalArticles = articles.map((a) => {
    let slug = a.slug;
    if (usedNow.has(slug) || taken.has(slug) || (issue && slug === issue.slug)) {
      // Explicit slugs must be unique; auto-generated legacy slugs get a deterministic suffix.
      if (a.explicitSlug) fail(`slug ${slug} is already used by another news story or archive issue`);
      slug = makeUniqueSlug(slug, new Set([...taken, ...usedNow]));
    }
    usedNow.add(slug);
    return {
      date,
      slug,
      ...(issue ? { issue: issue.slug } : {}),
      ru: a.ru,
      en: a.en,
    };
  });
  if (issue) issue.articles = finalArticles.map((a) => a.slug);

  const posts = [...remainingPosts, ...finalArticles].sort((a, b) => b.date.localeCompare(a.date));
  const issues = [...remainingIssues, ...(issue ? [issue] : [])].sort((a, b) => b.date.localeCompare(a.date));
  const updated = posts[0]?.date || issues[0]?.date || raw.updated || date;
  const next = { updated, posts, issues };

  const backup = fs.readFileSync(postsFile, "utf8");
  fs.writeFileSync(postsFile, JSON.stringify(next, null, 2) + "\n");
  try {
    const out = buildNews();
    console.log(`Ingested ${date}: ${finalArticles.length} separate news story(ies)${issue ? `, archive /news/${issue.slug}/` : ""}; total ${out.posts} article(s), ${out.issues} archive(s)`);
    for (const a of finalArticles) console.log(`  - /news/${a.slug}/`);
  } catch (err) {
    fs.writeFileSync(postsFile, backup);
    throw err;
  }
}

try {
  main();
} catch (err) {
  console.error(`ingest-news: ${err.message}`);
  process.exit(1);
}
