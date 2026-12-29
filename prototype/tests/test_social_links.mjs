import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const here = path.dirname(fileURLToPath(import.meta.url));
const repo = path.resolve(here, "..", "..");
const site = path.join(repo, "landing", "diagnorium");
const CHANNEL = "https://t.me/diagnorium";

function walk(dir) {
  return fs.readdirSync(dir, { withFileTypes: true }).flatMap((e) => {
    const full = path.join(dir, e.name);
    return e.isDirectory() ? walk(full) : [full];
  });
}

const htmlFiles = walk(site).filter((f) => f.endsWith(".html"));
let footers = 0;
let sameAsPages = 0;
for (const file of htmlFiles) {
  const rel = path.relative(site, file).replaceAll("\\", "/");
  const s = fs.readFileSync(file, "utf8");
  if (s.includes('class="footer-links"')) {
    assert.ok(s.includes(CHANNEL), `${rel}: footer has no Telegram channel link`);
    footers++;
  }
  if (s.includes('"sameAs"')) {
    assert.ok(s.includes(CHANNEL), `${rel}: JSON-LD sameAs has no Telegram channel`);
    sameAsPages++;
  }
  // The channel must be a real anchor, never a bare mention.
  if (s.includes(CHANNEL)) assert.match(s, /<a[^>]+href="https:\/\/t\.me\/diagnorium"[^>]*>/);
  // The former personal Telegram contact must not appear anywhere on the public site.
  assert.ok(!s.includes("t.me/step_n_m"), `${rel}: personal Telegram contact is back`);
}
assert.ok(footers >= 20, `expected sitewide footer links, got ${footers}`);
assert.ok(sameAsPages >= 18, `expected JSON-LD sameAs on landing pages, got ${sameAsPages}`);

for (const rel of ["index.html", "en/index.html"]) {
  const head = fs.readFileSync(path.join(site, rel), "utf8").split("</header>")[0];
  assert.ok(head.includes(CHANNEL), `${rel}: Telegram channel is missing from the top navigation`);
}

// B121: the single Notes section (indexes and authored note pages) replaces the
// old News/Guides indexes; every Notes page keeps the public Telegram channel.
const notesFiles = [...walk(path.join(site, "notes")), ...walk(path.join(site, "en", "notes"))]
  .filter((f) => f.endsWith("index.html"))
  .map((f) => path.relative(site, f).replaceAll("\\", "/"))
  .sort();
assert.ok(notesFiles.includes("notes/index.html") && notesFiles.includes("en/notes/index.html"), "Notes indexes are missing");
for (const rel of notesFiles) {
  const s = fs.readFileSync(path.join(site, rel), "utf8");
  assert.ok(s.includes(CHANNEL), `${rel}: Telegram channel link is missing in the Notes section`);
}

assert.match(fs.readFileSync(path.join(site, "llms.txt"), "utf8"), /https:\/\/t\.me\/diagnorium/);
assert.match(fs.readFileSync(path.join(repo, "README.md"), "utf8"), /https:\/\/t\.me\/diagnorium/);
assert.match(fs.readFileSync(path.join(repo, "README.en.md"), "utf8"), /https:\/\/t\.me\/diagnorium/);

console.log(`Social links regression: OK (${footers} footers, ${sameAsPages} JSON-LD pages, ${htmlFiles.length} HTML files)`);
