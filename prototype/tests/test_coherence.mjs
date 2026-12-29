import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const here = path.dirname(fileURLToPath(import.meta.url));
const repo = path.resolve(here, "..", "..");
const site = path.join(repo, "landing", "diagnorium");
const read = (rel) => fs.readFileSync(path.join(repo, rel), "utf8");
// B121: the former /news/ and /guides/ indexes are 301 redirects to /notes/
// and /en/notes/ on the VDS. The static index files are gone, so a link to
// one of these legacy section roots is a redirect, not a dead local file.
const legacySectionRedirects = new Set(["/news/", "/en/news/", "/guides/", "/en/guides/"]);

// 1. All local href/src targets and same-page anchors must exist.
function walk(dir) {
  const out = [];
  for (const e of fs.readdirSync(dir, { withFileTypes: true })) {
    if (e.name === "archive") continue;
    const full = path.join(dir, e.name);
    if (e.isDirectory()) out.push(...walk(full));
    else if (e.name.endsWith(".html")) out.push(full);
  }
  return out;
}
let checked = 0;
for (const file of walk(site)) {
  const rel = path.relative(site, file).replace(/\\/g, "/");
  const s = fs.readFileSync(file, "utf8");
  const ids = new Set([...s.matchAll(/\bid="([^"]+)"/g)].map((m) => m[1]));
  for (const m of s.matchAll(/\b(?:href|src)="([^"]+)"/g)) {
    const u = m[1];
    checked++;
    if (/^(?:[a-z][a-z0-9+.-]*:)?\/\//i.test(u) || /^(?:mailto:|tel:|data:|javascript:)/i.test(u)) continue;
    if (u.startsWith("#")) {
      if (u.length > 1) assert.ok(ids.has(u.slice(1)), `${rel}: missing anchor ${u}`);
      continue;
    }
    if (u.startsWith("?")) continue;
    const rawPath = u.split("#")[0].split("?")[0];
    if (!rawPath) continue;
    if (legacySectionRedirects.has(rawPath)) continue;
    let target = rawPath.startsWith("/") ? path.join(site, rawPath) : path.resolve(path.dirname(file), rawPath);
    if (rawPath.endsWith("/") || (fs.existsSync(target) && fs.statSync(target).isDirectory())) target = path.join(target, "index.html");
    assert.ok(fs.existsSync(target), `${rel}: broken local reference ${u}`);
  }
}

// B121: old section indexes are gone, the Notes indexes exist, and no page may
// still link to the retired /news/, /guides/ roots (nav, footer or body).
for (const rel of ["news/index.html", "en/news/index.html", "guides/index.html", "en/guides/index.html"]) {
  assert.equal(fs.existsSync(path.join(site, rel)), false, `${rel}: legacy section index must be removed (redirect to /notes/)`);
}
for (const rel of ["notes/index.html", "en/notes/index.html"]) {
  assert.equal(fs.existsSync(path.join(site, rel)), true, `${rel}: Notes index is missing`);
}
for (const file of walk(site)) {
  const rel = path.relative(site, file).replace(/\\/g, "/");
  const s = fs.readFileSync(file, "utf8");
  for (const m of s.matchAll(/\b(?:href|src)="([^"]+)"/g)) {
    const rawPath = m[1].split("#")[0].split("?")[0];
    assert.ok(!legacySectionRedirects.has(rawPath), `${rel}: links to the retired section index ${rawPath}; link to /notes/ instead`);
  }
}

// 2. Generic localization: resolve EN anchors from the page and never land on Russian home/report.
for (const rel of ["en/index.html", "en/privacy/index.html", "en/beyond-windows/index.html"]) {
  const s = read("landing/diagnorium/" + rel);
  const baseDir = path.posix.dirname(rel);
  for (const m of s.matchAll(/<a\b[^>]*href="([^"]+)"/g)) {
    const href = m[1];
    if (/^(?:[a-z][a-z0-9+.-]*:|\/\/|#)/i.test(href)) continue;
    const raw = href.split("#")[0].split("?")[0];
    if (!raw) continue;
    let target = raw.startsWith("/") ? path.posix.normalize(raw.slice(1)) : path.posix.normalize(path.posix.join(baseDir, raw));
    if (target === ".") target = "";
    // Shared assets/downloads live at the site root; pages and reports must stay in /en/.
    const ruOnly = target === "" || /^(?:report|privacy|beyond-windows)(?:\/|$)/.test(target);
    assert.ok(!ruOnly, `${rel}: anchor ${href} points to a Russian-only page (resolved to ${target || "/"})`);
  }
}
for (const [rel, expected] of [["en/index.html", "report/"], ["es/index.html", "/en/report/"], ["ja/index.html", "/en/report/"]]) {
  const how = (read("landing/diagnorium/" + rel).match(/<section id="how"[\s\S]*?<\/section>/) || [""])[0];
  assert.ok(how.includes(`<a class="btn ghost" href="${expected}">`), `${rel}: how-to report link`);
}
assert.equal(fs.existsSync(path.join(site, "assets", "copy-command.js")), false, "orphaned copy-command.js is back");
assert.doesNotMatch(read("landing/diagnorium/style.css"), /\.copy-command\b/, "dead copy-command CSS is back");

// 3. Public docs must describe the current portable flow, not the retired installer.
const goReadme = read("go/README.md");
assert.doesNotMatch(goReadme, /install\.ps1|%LOCALAPPDATA%|SetEnvironmentVariable|Invoke-WebRequest|irm https?:\/\//i);
assert.match(goReadme, /https:\/\/github\.com\/martiyanov\/diagnorium-go\/releases/);
assert.match(goReadme, /-timeout 90s/);
assert.match(goReadme, /#reportz=/);
const readme = read("README.md");
const readmeEn = read("README.en.md");
assert.match(readme, /правила 0\.2\.1/);
assert.match(readmeEn, /rules 0\.2\.1/);
assert.doesNotMatch(readme, /около 20 секунд/);
assert.doesNotMatch(readmeEn, /about 20 seconds/);
assert.match(readme, /14 \/ 15/);
assert.match(readme, /docs\/ECONOMICS\.md/);
assert.match(readme, /docs\/SOCIAL-CONTENT\.md/);
for (const rel of ["docs/post-diagnorium.md", "docs/post-diagnorium.en.md", "README.md", "README.en.md", "landing/diagnorium/llms.txt"]) {
  const s = typeof rel === "string" ? read(rel) : "";
  assert.doesNotMatch(s, /irm https?:\/\/[^\s`]+\/install\.ps1|Documents\\Diagnorium/i, `${rel}: old installer path/command`);
}
const llms = read("landing/diagnorium/llms.txt");
assert.doesNotMatch(llms, /AI-audit form|optional reply|If an email was provided|portable EXE in the ZIP|#ai-audit/i);
assert.doesNotMatch(llms, /Individual report review|report-request|#ai-audit/i);
assert.match(llms, /#reportz=/);
assert.match(llms, /no installer, no system changes/i);

// 4. Installer is a deprecation stub, not an installer.
const ps = read("landing/diagnorium/install.ps1");
assert.doesNotMatch(ps, /SetEnvironmentVariable|Invoke-WebRequest|Expand-Archive|diagnorium\.cmd|quick -out/i);
assert.match(ps, /no longer uses an installer/i);

// 5. Rules version in emitted JSON and demo must match the active analyzers.
for (const f of ["go/internal/reportmodel/report.go", "landing/diagnorium/assets/analyzer.js", "landing/diagnorium/assets/analyzer.en.js"]) {
  assert.match(read(f), /0\.2\.1/, `${f}: rules version`);
}
for (const f of ["landing/diagnorium/demo.json", "prototype/examples/demo-laptop.json"]) {
  assert.equal(JSON.parse(read(f)).agent?.rules_version, "0.2.1", `${f}: rules_version`);
}

// User-facing pages must use plain folder names, not Windows env-var paths.
for (const rel of ["index.html", "en/index.html", "llms.txt", "report/index.html", "en/report/index.html"]) {
  assert.doesNotMatch(fs.readFileSync(path.join(site, rel), "utf8"), /%LOCALAPPDATA%|%USERPROFILE%|%APPDATA%/i, `${rel}: env-var path in user-facing copy`);
}

console.log(`Coherence regression: OK (${checked} local references)`);
