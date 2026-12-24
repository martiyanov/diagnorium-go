// Copies the browser report assets into the Go module so the portable EXE can
// build a self-contained HTML report without reading the website at runtime.
// Run after changing report/index.html, report.js, report.css, analyzer.js,
// logo.svg or fonts.
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const src = path.join(root, "landing", "diagnorium");
const dst = path.join(root, "go", "internal", "reporthtml", "assets");

fs.mkdirSync(path.join(dst, "fonts"), { recursive: true });
const files = [
  ["report/index.html", "report.html"],
  ["report/report.css", "report.css"],
  ["report/report.js", "report.js"],
  ["assets/analyzer.js", "analyzer.js"],
  ["assets/logo.svg", "logo.svg"],
  ["assets/fonts/fonts.css", "fonts/fonts.css"],
];
for (const [from, to] of files) fs.copyFileSync(path.join(src, from), path.join(dst, to));
for (const name of fs.readdirSync(path.join(src, "assets/fonts"))) {
  if (name.endsWith(".woff2")) fs.copyFileSync(path.join(src, "assets/fonts", name), path.join(dst, "fonts", name));
}
console.log("synced report assets ->", path.relative(root, dst));
