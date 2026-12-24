// Cache-busts local styles/scripts by their content hash.
// The site has no asset pipeline, so run this after changing style.css,
// report.css or the report JS bundles and before deploying.
import crypto from "node:crypto";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const site = path.join(root, "landing", "diagnorium");
let changed = 0;
let references = 0;

const hash = (rel) => crypto.createHash("sha256").update(fs.readFileSync(path.join(site, rel))).digest("hex").slice(0, 12);

const assets = [
  ["style.css", "href", hash("style.css")],
  ["report.css", "href", hash("report/report.css")],
  ["report.js", "src", hash("report/report.js")],
  ["report.en.js", "src", hash("en/report/report.en.js")],
  ["audit-form.js", "src", hash("assets/audit-form.js")],
  ["hero-slider.js", "src", hash("assets/hero-slider.js")],
];

function walk(dir) {
  return fs.readdirSync(dir, { withFileTypes: true }).flatMap((entry) => {
    const full = path.join(dir, entry.name);
    return entry.isDirectory() ? walk(full) : [full];
  });
}

for (const file of walk(site).filter((name) => name.endsWith(".html"))) {
  let html = fs.readFileSync(file, "utf8");
  let before = html;
  for (const [name, attr, version] of assets) {
    const escaped = name.replaceAll(".", "\\.");
    const re = new RegExp(`${attr}="([^"]*${escaped})(?:\\?v=[0-9a-f]+)?"`, "g");
    html = html.replace(re, (_, ref) => {
      references += 1;
      return `${attr}="${ref}?v=${version}"`;
    });
  }
  if (html !== before) {
    fs.writeFileSync(file, html);
    changed += 1;
  }
}

console.log(`stamped ${references} references across ${changed} HTML files`);
