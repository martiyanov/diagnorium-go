// The Go module embeds a copy of the browser report. It must match the site
// source; otherwise the EXE would ship an old report. Fix: node scripts/sync-go-report-assets.mjs
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..", "..");
const site = path.join(root, "landing", "diagnorium");
const go = path.join(root, "go", "internal", "reporthtml", "assets");
const pairs = [
  ["report/index.html", "report.html"],
  ["report/report.css", "report.css"],
  ["report/report.js", "report.js"],
  ["assets/analyzer.js", "analyzer.js"],
  ["assets/logo.svg", "logo.svg"],
  ["assets/fonts/fonts.css", "fonts/fonts.css"],
];
for (const [from, to] of pairs) {
  const a = fs.readFileSync(path.join(site, from));
  const b = fs.readFileSync(path.join(go, to));
  if (!a.equals(b)) throw new Error(`Go report asset is stale: ${to}. Run node scripts/sync-go-report-assets.mjs`);
}
for (const name of fs.readdirSync(path.join(site, "assets/fonts"))) {
  if (!name.endsWith(".woff2")) continue;
  const a = fs.readFileSync(path.join(site, "assets/fonts", name));
  const b = fs.readFileSync(path.join(go, "fonts", name));
  if (!a.equals(b)) throw new Error(`Go font is stale: ${name}. Run node scripts/sync-go-report-assets.mjs`);
}
if (!fs.readFileSync(path.join(site, "report/report.js"), "utf8").includes("loadEmbeddedReport")) {
  throw new Error("report.js must support embedded standalone reports");
}
console.log("Go report assets copied from site: OK");
