import assert from "node:assert/strict";
import crypto from "node:crypto";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const here = path.dirname(fileURLToPath(import.meta.url));
const site = path.resolve(here, "..", "..", "landing", "diagnorium");

const hash = (rel) => crypto.createHash("sha256").update(fs.readFileSync(path.join(site, rel))).digest("hex").slice(0, 12);
const newsData = JSON.parse(fs.readFileSync(path.join(site, "news", "posts.json"), "utf8"));
const posts = newsData.posts;
const issues = newsData.issues || [];
const notesData = JSON.parse(fs.readFileSync(path.join(site, "notes", "notes.json"), "utf8"));
// B121: one Notes section. The former /news/ and /guides/ indexes are gone;
// /notes/ and /en/notes/ replace them, and every authored note has one page per
// language with a body file. These are the base pages that link style.css:
// 9 homepages + 9 Beyond Windows + 2 Watch + 2 Privacy + 2 Download + 404
// + 6 guide articles + 2 Notes indexes = 33, plus authored note pages.
function notePageCount() {
  let count = 0;
  for (const note of notesData.notes || []) {
    for (const lang of ["ru", "en"]) {
      const body = lang === "en" ? note.body_en : note.body_ru;
      const dir = lang === "en" ? path.join("en", "notes") : "notes";
      if (body && fs.existsSync(path.join(site, "notes", body)) && fs.existsSync(path.join(site, dir, note.slug, "index.html"))) count++;
    }
  }
  return count;
}
const notePages = notePageCount();
const stylePages = 33 + notePages + posts.length * 2 + issues.length * 2;
const assets = [
  ["style.css", hash("style.css"), stylePages],
  ["report.css", hash("report/report.css"), 2],
  ["report.js", hash("report/report.js"), 1],
  ["report.en.js", hash("en/report/report.en.js"), 1],
  ["hero-slider.js", hash("assets/hero-slider.js"), 9],
  ["assets/share.js", hash("assets/share.js"), posts.length * 2],
];

function walk(dir) {
  return fs.readdirSync(dir, { withFileTypes: true }).flatMap((entry) => {
    const full = path.join(dir, entry.name);
    return entry.isDirectory() ? walk(full) : [full];
  });
}

const files = walk(site).filter((file) => file.endsWith(".html"));
const totals = Object.fromEntries(assets.map(([name]) => [name, 0]));
for (const file of files) {
  const html = fs.readFileSync(file, "utf8");
  for (const [name, version] of assets) {
    const escape = name.replaceAll(".", "\\.");
    const matched = [...html.matchAll(new RegExp(`(?:href|src)="[^"]*${escape}(?:\\?v=([0-9a-f]+))?"`, "g"))];
    for (const m of matched) {
      assert.equal(m[1], version, `${path.relative(site, file)}: stale or missing ?v= on ${name} (run node scripts/stamp-assets.mjs)`);
      totals[name] += 1;
    }
  }
}
for (const [name, , expected] of assets) {
  assert.equal(totals[name], expected, `unexpected number of ${name} references (run node scripts/stamp-assets.mjs)`);
}

// B121: the single Notes section replaces the former News and Guides indexes.
for (const rel of ["news/index.html", "en/news/index.html", "guides/index.html", "en/guides/index.html"]) {
  assert.equal(fs.existsSync(path.join(site, rel)), false, `${rel}: legacy section index must be removed (redirect to /notes/)`);
}
for (const rel of ["notes/index.html", "en/notes/index.html"]) {
  assert.equal(fs.existsSync(path.join(site, rel)), true, `${rel}: Notes index is missing`);
}
console.log("Asset cache-busting versions: OK");
