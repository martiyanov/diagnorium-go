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
// 35 base pages (incl. the RU/EN Watch and HWiNFO guides, download/privacy/404 pages, both
// news indexes and the six RU/EN Guides pages)
// + two permanent pages per separate story + two pages per archived old digest.
const stylePages = 35 + posts.length * 2 + issues.length * 2;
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
console.log("Asset cache-busting versions: OK");
