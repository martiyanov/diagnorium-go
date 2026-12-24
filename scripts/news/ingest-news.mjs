#!/usr/bin/env node
// Validate a daily news draft, add it to landing/diagnorium/news/posts.json and
// rebuild the static pages. The draft schema:
// {
//   "date": "YYYY-MM-DD",
//   "ru": {"title": "...", "lead": "...", "items": [
//     {"tag": "...", "title": "...", "text": "...", "sources": [{"label": "...", "url": "https://..."}]}
//   ]},
//   "en": { ... same shape ... }
// }
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { repo, newsDir, buildNews } from "./build-news.mjs";

const args = process.argv.slice(2);
function arg(name, fallback = "") {
  const i = args.indexOf(name);
  return i >= 0 && args[i + 1] ? args[i + 1] : fallback;
}
const date = arg("--date");
if (!/^\d{4}-\d{2}-\d{2}$/.test(date)) {
  console.error("Usage: node scripts/news/ingest-news.mjs --date YYYY-MM-DD [--incoming PATH] [--replace]");
  process.exit(2);
}
const incoming = arg("--incoming") || path.join(repo, "..", "incoming", `${date}.json`);
const replace = args.includes("--replace");
const postsFile = path.join(newsDir, "posts.json");

function cleanText(value, field, max) {
  if (typeof value !== "string") throw new Error(`${field}: expected string`);
  const s = value.trim();
  if (!s) throw new Error(`${field}: empty`);
  if (s.length > max) throw new Error(`${field}: too long (${s.length} > ${max})`);
  if (/[<>]/.test(s)) throw new Error(`${field}: HTML tags are not allowed`);
  return s;
}

function validate(draft) {
  if (draft?.date !== date) throw new Error(`draft.date ${draft?.date} does not equal --date ${date}`);
  for (const lang of ["ru", "en"]) {
    const v = draft[lang];
    if (!v || typeof v !== "object") throw new Error(`${lang}: object missing`);
    v.title = cleanText(v.title, `${lang}.title`, 160);
    v.lead = cleanText(v.lead, `${lang}.lead`, 600);
    if (!Array.isArray(v.items) || v.items.length < 1 || v.items.length > 3) throw new Error(`${lang}.items: expected 1–3 items`);
    v.items = v.items.map((item, i) => {
      if (!item || typeof item !== "object") throw new Error(`${lang}.items[${i}]: object missing`);
      const out = {
        title: cleanText(item.title, `${lang}.items[${i}].title`, 160),
        text: cleanText(item.text, `${lang}.items[${i}].text`, 1300),
        sources: [],
      };
      if (item.tag) out.tag = cleanText(item.tag, `${lang}.items[${i}].tag`, 60);
      if (!Array.isArray(item.sources) || item.sources.length < 1 || item.sources.length > 4) throw new Error(`${lang}.items[${i}].sources: expected 1–4 links`);
      out.sources = item.sources.map((s, j) => {
        const label = cleanText(s?.label, `${lang}.items[${i}].sources[${j}].label`, 100);
        let u;
        try { u = new URL(s?.url); } catch { throw new Error(`${lang}.items[${i}].sources[${j}]: invalid URL`); }
        if (u.protocol !== "https:") throw new Error(`${lang}.items[${i}].sources[${j}]: only https URLs`);
        return { label, url: u.toString() };
      });
      return out;
    });
  }
  return { date, ru: draft.ru, en: draft.en };
}

const draft = JSON.parse(fs.readFileSync(incoming, "utf8"));
const entry = validate(draft);
const raw = JSON.parse(fs.readFileSync(postsFile, "utf8"));
const posts = Array.isArray(raw.posts) ? raw.posts : [];
const existing = posts.findIndex((p) => p.date === date);
if (existing >= 0 && !replace) {
  console.error(`News for ${date} already exists in posts.json (use --replace to overwrite deliberately).`);
  process.exit(3);
}
if (existing >= 0) posts.splice(existing, 1);
posts.push(entry);
posts.sort((a, b) => b.date.localeCompare(a.date));
fs.writeFileSync(postsFile, JSON.stringify({ updated: posts[0].date, posts }, null, 2) + "\n");
const out = buildNews();
console.log(`Ingested ${date}: ${entry.ru.items.length} item(s); total ${out.posts} post(s)`);
