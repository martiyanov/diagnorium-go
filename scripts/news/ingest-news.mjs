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
//       // Optional B106 fact/visual fields (see scripts/news/news-schema.mjs):
//       "category": "windows", "project": "WinRust", "claim_status": "claim",
//       "claim_note": {"ru": "...", "en": "..."},
//       "visual": { "type": "number", "value": 700, "suffix": "+",
//                   "unit": {"ru": "коммитов", "en": "commits"},
//                   "attribution": {"ru": "...", "en": "..."} },
//       "cover": { "theme": "jade",
//                  "alt": {"ru": "...", "en": "..."},
//                  "caption": {"ru": "...", "en": "..."} },
//       "sources": [ {"url": "https://...", "label": {"ru": "...", "en": "..."}} ], // shared or per-language
//       "ru": {"tag": "...", "title": "...", "lead": "...", "description": "80-170 chars",
//              "text": "...", "sources": [{"label": "...", "url": "https://..."}],
//              "summary": "...", "key_facts": ["...", "...", "..."],
//              "why_it_matters": "...", "what_to_do": "..."},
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
// With --replace, all stories and archive entries for that date are replaced;
// optional editorial fields that the new draft omits are preserved from the
// previous story with the same slug (tags, sources, description and all B106
// fields). Arbitrary SVG/HTML is never accepted: only the documented fields
// below are copied into posts.json.
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { repo, newsDir, buildNews } from "./build-news.mjs";
import {
  NEW_LANG_FIELDS,
  assertKnownKeys,
  canonicalSourceUrl,
  isPlainObject,
  sharedSourcesToLang,
  validatePostExtras,
  validateSourceList,
} from "./news-schema.mjs";

export const SLUG_RE = /^[a-z0-9]+(?:-[a-z0-9]+)*$/;
export const MAX_ARTICLES = 5;

const LANG_KEYS = ["slug", "tag", "title", "lead", "text", "description", "sources", ...NEW_LANG_FIELDS];
const EXTRA_ORDER = ["id", "published_at", "updated_at", "category", "project", "claim_status", "claim_note", "visual", "cover", "og_image"];
const ARTICLE_KEYS = ["slug", ...EXTRA_ORDER, "sources", "ru", "en"];
const ISSUE_KEYS = ["slug", "ru", "en"];
const ISSUE_LANG_KEYS = ["title", "lead"];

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
  return validateSourceList(value, field);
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

function mergeLangExtras(target, prevLang) {
  if (!prevLang) return;
  for (const key of NEW_LANG_FIELDS) {
    if (target[key] === undefined && prevLang[key] !== undefined) target[key] = prevLang[key];
  }
}

function validateLang(v, lang, field, { allowMissingLead = false } = {}) {
  if (!isPlainObject(v)) fail(`${field}: object missing`);
  assertKnownKeys(v, LANG_KEYS, field);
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
  // Editorial fields are validated together with their RU/EN counterpart by
  // validatePostExtras() once the whole post object is assembled.
  for (const key of NEW_LANG_FIELDS) {
    if (v[key] !== undefined) out[key] = v[key];
  }
  return out;
}

function isNewSchema(draft) {
  return Array.isArray(draft?.articles);
}

export function validateNewDraft(draft, { date, previousBySlug }) {
  if (!Array.isArray(draft.articles) || draft.articles.length < 1 || draft.articles.length > MAX_ARTICLES) {
    fail(`articles: expected 1–${MAX_ARTICLES} separate news stories`);
  }
  return draft.articles.map((a, i) => {
    const field = `articles[${i}]`;
    if (!isPlainObject(a)) fail(`${field}: object missing`);
    assertKnownKeys(a, ARTICLE_KEYS, field);
    const slug = cleanSlug(a.slug, `${field}.slug`);
    const prev = previousBySlug.get(slug);
    if (!isPlainObject(a.ru)) fail(`${field}.ru: object missing`);
    if (!isPlainObject(a.en)) fail(`${field}.en: object missing`);

    let sharedSources = null;
    if (a.sources !== undefined) sharedSources = sharedSourcesToLang(a.sources, `${field}.sources`);
    if (sharedSources) {
      for (const lang of ["ru", "en"]) {
        if (a[lang].sources !== undefined) {
          const own = cleanSources(a[lang].sources, `${field}.${lang}.sources`).map((s) => canonicalSourceUrl(s.url)).sort();
          const shared = sharedSources[lang].map((s) => canonicalSourceUrl(s.url)).sort();
          if (JSON.stringify(own) !== JSON.stringify(shared)) {
            fail(`${field}.sources: shared sources do not match ${lang}.sources`);
          }
        }
      }
    }

    const ruMerged = { ...a.ru };
    const enMerged = { ...a.en };
    mergeLangExtras(ruMerged, prev?.ru);
    mergeLangExtras(enMerged, prev?.en);

    const ruInput = {
      ...ruMerged,
      sources: ruMerged.sources ?? sharedSources?.ru ?? prev?.ru?.sources,
      description: ruMerged.description ?? prev?.ru?.description,
      lead: ruMerged.lead ?? prev?.ru?.lead,
      tag: ruMerged.tag ?? prev?.ru?.tag,
    };
    const enInput = {
      ...enMerged,
      sources: enMerged.sources ?? sharedSources?.en ?? prev?.en?.sources,
      description: enMerged.description ?? prev?.en?.description,
      lead: enMerged.lead ?? prev?.en?.lead,
      tag: enMerged.tag ?? prev?.en?.tag,
    };
    // Previous description/lead/tag are merged only when the draft omitted them.
    if (ruInput.description === undefined) delete ruInput.description;
    if (ruInput.lead === undefined) delete ruInput.lead;
    if (ruInput.tag === undefined) delete ruInput.tag;
    if (enInput.description === undefined) delete enInput.description;
    if (enInput.lead === undefined) delete enInput.lead;
    if (enInput.tag === undefined) delete enInput.tag;

    const ru = validateLang(ruInput, "ru", `${field}.ru`);
    const en = validateLang(enInput, "en", `${field}.en`);
    const extras = {};
    for (const key of EXTRA_ORDER) {
      const value = a[key] !== undefined ? a[key] : prev?.[key];
      if (value !== undefined) extras[key] = value;
    }
    validatePostExtras({ date, slug, ...extras, ru, en }, field);
    return { slug, ru, en, extras, explicitSlug: true };
  });
}

export function validateLegacyDraft(draft, { date, previousBySlug }) {
  if (!draft.ru || !draft.en || !Array.isArray(draft.ru.items) || !Array.isArray(draft.en.items)) {
    fail("draft: expected either articles[] (new format) or ru/en with items[] (legacy digest format)");
  }
  const n = draft.ru.items.length;
  if (n < 1 || n > MAX_ARTICLES || draft.en.items.length !== n) {
    fail(`items: expected 1–${MAX_ARTICLES} matching RU and EN items`);
  }
  return draft.ru.items.map((itemRu, i) => {
    const itemEn = draft.en.items[i];
    const field = `items[${i}]`;
    if (!isPlainObject(itemRu) || !isPlainObject(itemEn)) fail(`${field}: object missing`);
    assertKnownKeys(itemRu, LANG_KEYS, `${field}.ru`);
    assertKnownKeys(itemEn, LANG_KEYS, `${field}.en`);
    const explicitSlug = itemRu.slug !== undefined || itemEn.slug !== undefined;
    let slug;
    if (explicitSlug) {
      slug = cleanSlug(itemRu.slug ?? itemEn.slug, `${field}.slug`);
    } else {
      const base = slugify(itemEn.title || itemRu.title || "") || "news";
      slug = `${date}-${base}`.slice(0, 80).replace(/-+$/g, "");
    }
    const prev = previousBySlug.get(slug);
    const ruMerged = { ...itemRu };
    const enMerged = { ...itemEn };
    mergeLangExtras(ruMerged, prev?.ru);
    mergeLangExtras(enMerged, prev?.en);
    const ruInput = {
      ...ruMerged,
      description: ruMerged.description ?? prev?.ru?.description,
      lead: ruMerged.lead ?? prev?.ru?.lead,
      tag: ruMerged.tag ?? prev?.ru?.tag,
      sources: ruMerged.sources ?? prev?.ru?.sources,
    };
    const enInput = {
      ...enMerged,
      description: enMerged.description ?? prev?.en?.description,
      lead: enMerged.lead ?? prev?.en?.lead,
      tag: enMerged.tag ?? prev?.en?.tag,
      sources: enMerged.sources ?? prev?.en?.sources,
    };
    for (const key of ["description", "lead", "tag"]) {
      if (ruInput[key] === undefined) delete ruInput[key];
      if (enInput[key] === undefined) delete enInput[key];
    }
    const ru = validateLang(ruInput, "ru", `${field}.ru`, { allowMissingLead: !ruMerged.lead && !prev?.ru?.lead });
    const en = validateLang(enInput, "en", `${field}.en`, { allowMissingLead: !enMerged.lead && !prev?.en?.lead });
    // Shared B106 extras are not part of the legacy digest format; on --replace
    // they are carried over from the previous story with the same slug below.
    validatePostExtras({ date, slug, ru, en }, field);
    return { slug, ru, en, extras: {}, explicitSlug };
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

// Pure planning step: validate the draft, merge it with posts.json and return
// the next data object. Exported so tests can cover --replace preservation
// without touching files or running a build.
export function planIngest({ raw, draft, date, slug = "", replace = false }) {
  if (!/^\d{4}-\d{2}-\d{2}$/.test(date || "")) fail("date: expected YYYY-MM-DD");
  if (!isPlainObject(draft)) fail("draft: expected object");
  if (draft.date !== date) fail(`draft.date ${draft?.date} does not equal --date ${date}`);
  const newSchema = isNewSchema(draft);
  if (newSchema) assertKnownKeys(draft, ["date", "articles", "issue"], "draft");
  else assertKnownKeys(draft, ["date", "ru", "en", "slug"], "draft");
  if (isPlainObject(draft.issue)) assertKnownKeys(draft.issue, ISSUE_KEYS, "issue");
  if (draft.issue && isPlainObject(draft.issue.ru)) assertKnownKeys(draft.issue.ru, ISSUE_LANG_KEYS, "issue.ru");
  if (draft.issue && isPlainObject(draft.issue.en)) assertKnownKeys(draft.issue.en, ISSUE_LANG_KEYS, "issue.en");
  if (!newSchema && isPlainObject(draft.ru)) assertKnownKeys(draft.ru, ["title", "lead", "items"], "draft.ru");
  if (!newSchema && isPlainObject(draft.en)) assertKnownKeys(draft.en, ["title", "lead", "items"], "draft.en");

  const allPosts = Array.isArray(raw?.posts) ? raw.posts : [];
  const allIssues = Array.isArray(raw?.issues) ? raw.issues : [];
  const previousPosts = allPosts.filter((p) => p.date === date);
  const previousIssue = allIssues.find((i) => i.date === date) || null;
  if (previousPosts.length && !replace) return { conflict: true, date };
  const previousBySlug = new Map(previousPosts.map((p) => [p.slug, p]));
  const remainingPosts = allPosts.filter((p) => p.date !== date);
  const remainingIssues = allIssues.filter((i) => i.date !== date);

  const articles = newSchema
    ? validateNewDraft(draft, { date, previousBySlug })
    : validateLegacyDraft(draft, { date, previousBySlug });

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
    const issueSlug = cleanSlug(slug || issueDraft.slug || previousIssue?.slug || date, "issue.slug");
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
    let articleSlug = a.slug;
    if (usedNow.has(articleSlug) || taken.has(articleSlug) || (issue && articleSlug === issue.slug)) {
      // Explicit slugs must be unique; auto-generated legacy slugs get a deterministic suffix.
      if (a.explicitSlug) fail(`slug ${articleSlug} is already used by another news story or archive issue`);
      articleSlug = makeUniqueSlug(articleSlug, new Set([...taken, ...usedNow]));
    }
    usedNow.add(articleSlug);
    const prev = previousBySlug.get(articleSlug) || previousBySlug.get(a.slug);
    const extras = {};
    for (const key of EXTRA_ORDER) {
      const value = a.extras?.[key] !== undefined ? a.extras[key] : prev?.[key];
      if (value !== undefined) extras[key] = value;
    }
    const post = {
      date,
      slug: articleSlug,
      ...(issue ? { issue: issue.slug } : {}),
      ...extras,
      ru: a.ru,
      en: a.en,
    };
    validatePostExtras(post, `post ${articleSlug}`);
    return post;
  });
  if (issue) issue.articles = finalArticles.map((a) => a.slug);

  const posts = [...remainingPosts, ...finalArticles].sort((a, b) => b.date.localeCompare(a.date));
  const ids = new Set();
  for (const post of posts) {
    const id = post.id || post.slug;
    if (ids.has(id)) fail(`id ${id}: duplicate (id defaults to slug; keep ids unique)`);
    ids.add(id);
  }
  const issues = [...remainingIssues, ...(issue ? [issue] : [])].sort((a, b) => b.date.localeCompare(a.date));
  const updated = posts[0]?.date || issues[0]?.date || raw?.updated || date;
  const next = { updated, posts, issues };
  return { conflict: false, next, finalArticles, issue };
}

function main() {
  const args = process.argv.slice(2);
  const arg = (name, fallback = "") => {
    const i = args.indexOf(name);
    return i >= 0 && args[i + 1] ? args[i + 1] : fallback;
  };
  const date = arg("--date");
  if (!/^\d{4}-\d{2}-\d{2}$/.test(date)) {
    console.error("Usage: node scripts/news/ingest-news.mjs --date YYYY-MM-DD [--slug ISSUE-SLUG] [--incoming PATH] [--replace]");
    process.exit(2);
  }
  const incoming = arg("--incoming") || path.join(repo, "..", "incoming", `${date}.json`);
  const replace = args.includes("--replace");
  const postsFile = path.join(newsDir, "posts.json");
  const draft = JSON.parse(fs.readFileSync(incoming, "utf8"));
  const raw = JSON.parse(fs.readFileSync(postsFile, "utf8"));
  const plan = planIngest({ raw, draft, date, slug: arg("--slug"), replace });
  if (plan.conflict) {
    console.error(`News for ${date} already exists in posts.json (use --replace to overwrite deliberately).`);
    process.exit(3);
  }
  const backup = fs.readFileSync(postsFile, "utf8");
  fs.writeFileSync(postsFile, JSON.stringify(plan.next, null, 2) + "\n");
  try {
    const out = buildNews();
    console.log(`Ingested ${date}: ${plan.finalArticles.length} separate news story(ies)${plan.issue ? `, archive /news/${plan.issue.slug}/` : ""}; total ${out.posts} article(s), ${out.issues} archive(s)`);
    for (const a of plan.finalArticles) console.log(`  - /news/${a.slug}/`);
  } catch (err) {
    fs.writeFileSync(postsFile, backup);
    throw err;
  }
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  try {
    main();
  } catch (err) {
    console.error(`ingest-news: ${err.message}`);
    process.exit(1);
  }
}
