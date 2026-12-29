// Shared schema for the optional B106 editorial fields in news/posts.json.
//
// Backward compatibility: every field validated here is optional. A post with
// only the pre-B106 fields (date/slug/issue/ru/en) passes unchanged and is
// rendered exactly as before. The validators are used by ingest-news.mjs for
// bot drafts and by build-news.mjs for posts.json, so hand edits cannot sneak
// malformed facts or arbitrary SVG/HTML into the static pages.
//
// Shared measurable facts (numbers, sources, visual values) live at the post
// level; labels are localized objects `{ru, en}` and every localized pair must
// contain the same numbers.

export const VISUAL_TYPES = ["number", "comparison", "schema", "timeline", "typography"];
export const VISUAL_TYPE_ALIASES = {
  "цифра": "number",
  "сравнение": "comparison",
  "схема": "schema",
  "хронология": "timeline",
  "типографика": "typography",
};
export const CLAIM_STATUSES = ["official", "claim", "measured", "reported"];
export const CATEGORIES = ["windows", "linux", "rust", "diagnostics"];
export const COVER_THEMES = ["jade", "signal", "ink"];
export const DEFAULT_CATEGORY_THEME = { windows: "jade", linux: "ink", rust: "signal", diagnostics: "jade" };
export const NEW_LANG_FIELDS = ["summary", "key_facts", "why_it_matters", "what_to_do"];
export const NEW_SHARED_FIELDS = ["id", "published_at", "updated_at", "category", "project", "claim_status", "claim_note", "visual", "cover", "og_image"];

export const CLAIM_LABELS = {
  claim: { ru: "Заявленные данные", en: "Claimed figures" },
  measured: { ru: "Измерено Diagnorium", en: "Measured by Diagnorium" },
  official: { ru: "Официальные данные", en: "Official data" },
  reported: { ru: "По данным издания", en: "Reported by media" },
};

export const CATEGORY_LABELS = {
  windows: { ru: "Windows", en: "Windows" },
  linux: { ru: "Linux", en: "Linux" },
  rust: { ru: "Rust", en: "Rust" },
  diagnostics: { ru: "Диагностика", en: "Diagnostics" },
};

const SLUG_RE = /^[a-z0-9]+(?:-[a-z0-9]+)*$/;
const ISO_RE = /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d+)?(?:Z|[+-]\d{2}:\d{2})$/;
// Numbers (with optional grouped thousands or decimal groups), e.g. 700, 38,6,
// 3 600, 3,600, 0.8.9, 19.6, 2026, 64 000. Used only for RU/EN parity checks.
const NUMBER_RE = /\d+(?:[ \u00A0]\d{3})*(?:[.,]\d+)*/gu;

function fail(message) {
  throw new Error(message);
}

export function isPlainObject(value) {
  return Boolean(value) && typeof value === "object" && !Array.isArray(value);
}

export function normalizeVisualType(type) {
  if (typeof type !== "string") return null;
  const value = type.trim();
  if (VISUAL_TYPES.includes(value)) return value;
  return VISUAL_TYPE_ALIASES[value] || null;
}

export function categoryLabel(post, lang) {
  const cat = post?.category;
  return cat && CATEGORY_LABELS[cat] ? CATEGORY_LABELS[cat][lang] : "";
}

export function hasEditorialCover(post) {
  return Boolean(post && (post.cover || post.visual || post.og_image));
}

export function coverAlt(post, lang) {
  const en = lang === "en";
  const fallback = en ? "Diagnorium News — Windows, Linux and Rust, version 1.7.3" : "Новости Diagnorium — Windows, Linux и Rust, версия 1.7.3";
  if (!post) return fallback;
  if (post.og_image?.alt?.[lang]) return post.og_image.alt[lang];
  if (post.cover?.alt?.[lang]) return post.cover.alt[lang];
  const title = post[lang]?.title;
  if (!title) return fallback;
  const label = post.claim_status ? CLAIM_LABELS[post.claim_status]?.[lang] : "";
  return `${title}${label ? ` — ${label}` : en ? " — Diagnorium News" : " — Новости Diagnorium"}`;
}

export function numericTokens(text) {
  const tokens = [];
  for (const match of String(text ?? "").matchAll(NUMBER_RE)) {
    let token = match[0].replace(/\u00A0/g, " ");
    // Grouped thousands never start with 0, so "0,203" stays a decimal (0.203).
    if (/^[1-9]\d{0,2}(?: \d{3})+$/.test(token)) token = token.replace(/ /g, "");
    else if (/^[1-9]\d{0,2}(?:,\d{3})+$/.test(token)) token = token.replaceAll(",", "");
    else token = token.replaceAll(",", ".");
    tokens.push(token);
  }
  return tokens;
}

export function assertNumberParity(ru, en, field) {
  const a = [...new Set(numericTokens(ru))].sort();
  const b = [...new Set(numericTokens(en))].sort();
  if (a.length !== b.length || a.some((value, i) => value !== b[i])) {
    fail(`${field}: numbers in ru and en must match (ru: ${a.join(", ") || "none"}; en: ${b.join(", ") || "none"})`);
  }
}

// URLs of Diagnorium's own RU/EN pages are mirrors; compare them as one source.
export function canonicalSourceUrl(url) {
  const u = new URL(url);
  if (u.hostname === "diagnorium.ru" || u.hostname === "diagnorium.com") {
    let p = u.pathname;
    if (u.hostname === "diagnorium.com") p = p.replace(/^\/en(?=\/|$)/, "") || "/";
    return `diagnorium://${p}${u.search}`;
  }
  return u.toString();
}

export function cleanPlain(value, field, { max = 400, min = 1 } = {}) {
  if (typeof value !== "string") fail(`${field}: expected string`);
  const s = value.replace(/\s+/g, " ").trim();
  if (s.length < min) fail(`${field}: empty`);
  if (s.length > max) fail(`${field}: too long (${s.length} > ${max})`);
  if (/[<>]/.test(s)) fail(`${field}: HTML/SVG markup is not allowed`);
  if (/[\u0000-\u0008\u000B\u000C\u000E-\u001F]/.test(s)) fail(`${field}: control characters are not allowed`);
  return s;
}

export function cleanLocalized(value, field, { max = 400 } = {}) {
  if (!isPlainObject(value)) fail(`${field}: expected {ru, en}`);
  for (const key of Object.keys(value)) {
    if (key !== "ru" && key !== "en") fail(`${field}.${key}: unsupported field (only ru/en allowed)`);
  }
  const ru = cleanPlain(value.ru, `${field}.ru`, { max });
  const en = cleanPlain(value.en, `${field}.en`, { max });
  assertNumberParity(ru, en, field);
  return { ru, en };
}

// Shared sources in a draft: [{ url, label: {ru, en} }] -> per-language lists.
// posts.json keeps ru.sources/en.sources (backward compatible); the ingest step
// expands the shared list so the bot does not repeat sources for both languages.
export function sharedSourcesToLang(sources, field) {
  if (!Array.isArray(sources) || sources.length < 1 || sources.length > 4) fail(`${field}: expected 1–4 links`);
  const out = { ru: [], en: [] };
  sources.forEach((s, j) => {
    if (!isPlainObject(s)) fail(`${field}[${j}]: object missing`);
    assertKnownKeys(s, ["label", "url"], `${field}[${j}]`);
    let u;
    try { u = new URL(s.url); } catch { fail(`${field}[${j}]: invalid URL`); }
    if (u.protocol !== "https:") fail(`${field}[${j}]: only https URLs`);
    const label = cleanLocalized(s.label, `${field}[${j}].label`, { max: 100 });
    out.ru.push({ label: label.ru, url: u.toString() });
    out.en.push({ label: label.en, url: u.toString() });
  });
  return out;
}

export function validateSourceList(sources, field) {
  if (!Array.isArray(sources) || sources.length < 1 || sources.length > 4) fail(`${field}: expected 1–4 links`);
  return sources.map((s, j) => {
    if (!isPlainObject(s)) fail(`${field}[${j}]: object missing`);
    for (const key of Object.keys(s)) {
      if (key !== "label" && key !== "url") fail(`${field}[${j}].${key}: unsupported field`);
    }
    const label = cleanPlain(s.label, `${field}[${j}].label`, { max: 100 });
    let u;
    try { u = new URL(s.url); } catch { fail(`${field}[${j}]: invalid URL`); }
    if (u.protocol !== "https:") fail(`${field}[${j}]: only https URLs`);
    return { label, url: u.toString() };
  });
}

function cleanFinite(value, field, { min, max } = {}) {
  if (typeof value !== "number" || !Number.isFinite(value)) fail(`${field}: expected a finite number`);
  if (min !== undefined && value < min) fail(`${field}: must be >= ${min}`);
  if (max !== undefined && value > max) fail(`${field}: must be <= ${max}`);
  return value;
}

function cleanShortString(value, field, max) {
  return cleanPlain(value, field, { max });
}

export function assertKnownKeys(obj, allowed, field) {
  for (const key of Object.keys(obj)) {
    if (!allowed.includes(key)) fail(`${field}.${key}: unsupported field`);
  }
}

function validateVisual(visual, claimStatus, field = "visual") {
  if (!isPlainObject(visual)) fail(`${field}: expected object`);
  const type = normalizeVisualType(visual.type);
  if (!type) {
    fail(`${field}.type: expected one of ${VISUAL_TYPES.join(", ")} (ru: цифра, сравнение, схема, хронология, типографика)`);
  }
  const common = ["type", "title", "attribution"];
  const allowedByType = {
    number: ["value", "prefix", "suffix", "unit", "label", "decimals"],
    comparison: ["unit", "bars", "decimals", "max"],
    schema: ["steps"],
    timeline: ["items"],
    typography: ["kicker", "headline", "label"],
  };
  assertKnownKeys(visual, [...common, ...allowedByType[type]], field);
  if (visual.title !== undefined) cleanLocalized(visual.title, `${field}.title`, { max: 100 });
  if (visual.attribution !== undefined) {
    cleanLocalized(visual.attribution, `${field}.attribution`, { max: 180 });
  } else if (claimStatus === "claim" || claimStatus === "measured") {
    fail(`${field}.attribution: required for claim/measured (who made the claim or measurement)`);
  }

  if (type === "number") {
    cleanFinite(visual.value, `${field}.value`);
    if (visual.prefix !== undefined) cleanShortString(visual.prefix, `${field}.prefix`, 8);
    if (visual.suffix !== undefined) cleanShortString(visual.suffix, `${field}.suffix`, 8);
    if (visual.unit === undefined) fail(`${field}.unit: required {ru, en} for a number visual`);
    cleanLocalized(visual.unit, `${field}.unit`, { max: 50 });
    if (visual.label !== undefined) cleanLocalized(visual.label, `${field}.label`, { max: 140 });
    if (visual.decimals !== undefined && (!Number.isInteger(visual.decimals) || visual.decimals < 0 || visual.decimals > 4)) {
      fail(`${field}.decimals: expected an integer 0–4`);
    }
  } else if (type === "comparison") {
    if (!Array.isArray(visual.bars) || visual.bars.length < 2 || visual.bars.length > 4) {
      fail(`${field}.bars: expected 2–4 bars`);
    }
    let largest = 0;
    let positive = 0;
    visual.bars.forEach((bar, i) => {
      const barField = `${field}.bars[${i}]`;
      if (!isPlainObject(bar)) fail(`${barField}: expected object`);
      assertKnownKeys(bar, ["value", "label", "note"], barField);
      // Bars always start at zero: negative values are rejected, not clipped.
      const value = cleanFinite(bar.value, `${barField}.value`, { min: 0 });
      if (value > 0) positive += 1;
      largest = Math.max(largest, value);
      if (bar.label === undefined) fail(`${barField}.label: required {ru, en}`);
      cleanLocalized(bar.label, `${barField}.label`, { max: 80 });
      if (bar.note !== undefined) cleanLocalized(bar.note, `${barField}.note`, { max: 120 });
    });
    if (!positive) fail(`${field}.bars: at least one bar value must be greater than zero`);
    if (visual.unit !== undefined) cleanLocalized(visual.unit, `${field}.unit`, { max: 30 });
    if (visual.max !== undefined) {
      const max = cleanFinite(visual.max, `${field}.max`, { min: 0 });
      if (max < largest) fail(`${field}.max: must be >= the largest bar value (${largest})`);
      if (max <= 0) fail(`${field}.max: must be greater than zero`);
    }
    if (visual.decimals !== undefined && (!Number.isInteger(visual.decimals) || visual.decimals < 0 || visual.decimals > 4)) {
      fail(`${field}.decimals: expected an integer 0–4`);
    }
  } else if (type === "schema") {
    if (!Array.isArray(visual.steps) || visual.steps.length < 2 || visual.steps.length > 5) {
      fail(`${field}.steps: expected 2–5 steps`);
    }
    visual.steps.forEach((step, i) => {
      const stepField = `${field}.steps[${i}]`;
      if (!isPlainObject(step)) fail(`${stepField}: expected object`);
      assertKnownKeys(step, ["label", "note"], stepField);
      if (step.label === undefined) fail(`${stepField}.label: required {ru, en}`);
      cleanLocalized(step.label, `${stepField}.label`, { max: 90 });
      if (step.note !== undefined) cleanLocalized(step.note, `${stepField}.note`, { max: 140 });
    });
  } else if (type === "timeline") {
    if (!Array.isArray(visual.items) || visual.items.length < 2 || visual.items.length > 5) {
      fail(`${field}.items: expected 2–5 timeline items`);
    }
    visual.items.forEach((item, i) => {
      const itemField = `${field}.items[${i}]`;
      if (!isPlainObject(item)) fail(`${itemField}: expected object`);
      assertKnownKeys(item, ["when", "label", "note"], itemField);
      if (item.when === undefined) fail(`${itemField}.when: required {ru, en}`);
      cleanLocalized(item.when, `${itemField}.when`, { max: 70 });
      if (item.label === undefined) fail(`${itemField}.label: required {ru, en}`);
      cleanLocalized(item.label, `${itemField}.label`, { max: 120 });
      if (item.note !== undefined) cleanLocalized(item.note, `${itemField}.note`, { max: 140 });
    });
  } else if (type === "typography") {
    if (visual.headline === undefined) fail(`${field}.headline: required {ru, en}`);
    cleanLocalized(visual.headline, `${field}.headline`, { max: 140 });
    if (visual.kicker !== undefined) cleanLocalized(visual.kicker, `${field}.kicker`, { max: 90 });
    if (visual.label !== undefined) cleanLocalized(visual.label, `${field}.label`, { max: 180 });
  }
  return { type };
}

function validateCover(cover, field = "cover") {
  if (!isPlainObject(cover)) fail(`${field}: expected object`);
  assertKnownKeys(cover, ["theme", "alt", "caption"], field);
  if (cover.theme !== undefined && !COVER_THEMES.includes(cover.theme)) {
    fail(`${field}.theme: expected one of ${COVER_THEMES.join(", ")}`);
  }
  if (cover.alt === undefined) fail(`${field}.alt: required {ru, en} (used for alt text)`);
  cleanLocalized(cover.alt, `${field}.alt`, { max: 240 });
  if (cover.caption !== undefined) cleanLocalized(cover.caption, `${field}.caption`, { max: 240 });
}

function validateOgImage(og, cover, field = "og_image") {
  if (!isPlainObject(og)) fail(`${field}: expected object`);
  assertKnownKeys(og, ["alt", "theme"], field);
  if (og.alt !== undefined) cleanLocalized(og.alt, `${field}.alt`, { max: 240 });
  else if (!cover?.alt) fail(`${field}.alt: required when cover.alt is not set`);
  if (og.theme !== undefined && !COVER_THEMES.includes(og.theme)) {
    fail(`${field}.theme: expected one of ${COVER_THEMES.join(", ")}`);
  }
}

function validateIso(value, field, date) {
  if (typeof value !== "string" || !ISO_RE.test(value) || Number.isNaN(Date.parse(value))) {
    fail(`${field}: expected ISO 8601 date-time, e.g. ${date}T10:00:00+03:00`);
  }
  if (value.slice(0, 10) !== date) fail(`${field}: date must match the post date ${date}`);
}

export function publishedAt(post) {
  return post?.published_at || `${post.date}T10:00:00+03:00`;
}

export function updatedAt(post) {
  return post?.updated_at || publishedAt(post);
}

// Validate the optional B106 fields on a final post object. Throws on the
// first problem; returns the post unchanged so it can be chained.
export function validatePostExtras(post, field = "post") {
  if (!isPlainObject(post)) fail(`${field}: expected object`);
  if (typeof post.date !== "string" || !/^\d{4}-\d{2}-\d{2}$/.test(post.date)) fail(`${field}.date: invalid date`);

  for (const key of ["summary", "why_it_matters", "what_to_do"]) {
    const ru = post.ru?.[key];
    const en = post.en?.[key];
    if (ru === undefined && en === undefined) continue;
    if (typeof ru !== "string" || typeof en !== "string") fail(`${field}.${key}: ru and en must both be present`);
    const max = key === "summary" ? 320 : 600;
    const a = cleanPlain(ru, `${field}.ru.${key}`, { max });
    const b = cleanPlain(en, `${field}.en.${key}`, { max });
    assertNumberParity(a, b, `${field}.${key}`);
  }

  {
    const ru = post.ru?.key_facts;
    const en = post.en?.key_facts;
    if (ru !== undefined || en !== undefined) {
      if (!Array.isArray(ru) || !Array.isArray(en)) fail(`${field}.key_facts: ru and en arrays must both be present`);
      if (ru.length < 3 || ru.length > 5 || en.length < 3 || en.length > 5) fail(`${field}.key_facts: expected 3–5 facts per language`);
      if (ru.length !== en.length) fail(`${field}.key_facts: ru and en must list the same number of facts`);
      for (let i = 0; i < ru.length; i++) {
        const a = cleanPlain(ru[i], `${field}.ru.key_facts[${i}]`, { max: 220 });
        const b = cleanPlain(en[i], `${field}.en.key_facts[${i}]`, { max: 220 });
        assertNumberParity(a, b, `${field}.key_facts[${i}]`);
      }
    }
  }

  if (post.id !== undefined) {
    if (typeof post.id !== "string" || !SLUG_RE.test(post.id) || post.id.length > 80) {
      fail(`${field}.id: use a-z, 0-9 and hyphens, max 80 chars`);
    }
  }
  if (post.published_at !== undefined) validateIso(post.published_at, `${field}.published_at`, post.date);
  if (post.updated_at !== undefined) {
    validateIso(post.updated_at, `${field}.updated_at`, post.date);
    if (Date.parse(post.updated_at) < Date.parse(publishedAt(post))) {
      fail(`${field}.updated_at: must not be earlier than published_at`);
    }
  }
  if (post.category !== undefined && !CATEGORIES.includes(post.category)) {
    fail(`${field}.category: expected one of ${CATEGORIES.join(", ")}`);
  }
  if (post.project !== undefined) cleanPlain(post.project, `${field}.project`, { max: 60 });
  if (post.claim_status !== undefined && !CLAIM_STATUSES.includes(post.claim_status)) {
    fail(`${field}.claim_status: expected one of ${CLAIM_STATUSES.join(", ")}`);
  }
  let claimNote;
  if (post.claim_note !== undefined) cleanLocalized(post.claim_note, `${field}.claim_note`, { max: 420 });
  if ((post.claim_status === "claim" || post.claim_status === "measured") && post.claim_note === undefined) {
    fail(`${field}.claim_note: required for claim/measured (state who claims or measured the numbers)`);
  }
  if (post.visual !== undefined) validateVisual(post.visual, post.claim_status, `${field}.visual`);
  if (post.cover !== undefined) validateCover(post.cover, `${field}.cover`);
  if (post.og_image !== undefined) validateOgImage(post.og_image, post.cover, `${field}.og_image`);

  const ruSources = post.ru?.sources;
  const enSources = post.en?.sources;
  if (Array.isArray(ruSources) && Array.isArray(enSources)) {
    validateSourceList(ruSources, `${field}.ru.sources`);
    validateSourceList(enSources, `${field}.en.sources`);
    const a = ruSources.map((s) => canonicalSourceUrl(s.url)).sort();
    const b = enSources.map((s) => canonicalSourceUrl(s.url)).sort();
    if (a.length !== b.length || a.some((url, i) => url !== b[i])) {
      fail(`${field}: sources: ru and en URLs must match (${a.join(", ")} vs ${b.join(", ")})`);
    }
  }
  return post;
}
