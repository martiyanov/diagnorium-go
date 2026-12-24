import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const here = path.dirname(fileURLToPath(import.meta.url));
const site = path.resolve(here, "..", "..", "landing", "diagnorium");
const read = (rel) => fs.readFileSync(path.join(site, rel), "utf8");
const count = (s, re) => (s.match(re) || []).length;
const homes = [
  "index.html", "en/index.html", "es/index.html", "zh-cn/index.html", "hi/index.html",
  "ar/index.html", "pt-br/index.html", "de/index.html", "ja/index.html",
];

for (const rel of homes) {
  const s = read(rel);
  const hero = (s.match(/<section class="hero">[\s\S]*?<\/section>/) || [""])[0];
  assert.ok(hero, `${rel}: hero section is missing`);
  assert.equal(count(s, /data-hero-report/g), 1, `${rel}: expected one hero report excerpt`);
  assert.equal(count(s, /data-hero-slider/g), 1, `${rel}: expected one hero slider`);
  assert.equal(count(s, /data-hs-slide/g), 5, `${rel}: expected five report slides`);
  assert.equal(count(s, /data-hs-page/g), 5, `${rel}: expected five page controls`);
  assert.equal(count(s, /class="hs-slide(?: is-active)?"/g), 5, `${rel}: slide classes are wrong`);
  assert.equal(count(s, /class="hs-slide is-active"/g), 1, `${rel}: exactly one slide must start active`);
  assert.equal(count(s, /data-hs-slide[^>]*aria-hidden="true"/g), 4, `${rel}: inactive slides must be hidden from AT`);
  assert.equal(count(s, /data-hs-page[^>]*aria-current="true"/g), 1, `${rel}: exactly one page must start current`);
  assert.equal(count(s, /<progress class="hr-bar/g), 2, `${rel}: expected two diagnostic gauges`);
  assert.equal(count(s, /<span class="scope-num">/g), 8, `${rel}: expected eight scope rows`);
  assert.ok(s.includes("data-scope-list"), `${rel}: scope table is missing`);
  assert.ok(s.includes('value="88.4"') && s.includes('value="17.9"'), `${rel}: demo values are missing`);
  assert.ok(s.includes("15 / 15"), `${rel}: completeness counter is missing`);
  assert.ok(s.includes("HP Pavilion Laptop 15-ck0xx"), `${rel}: demo device is missing`);
  assert.ok(s.includes("data-hs-track"), `${rel}: slider track is missing`);
  assert.ok(s.includes("data-hs-controls"), `${rel}: slider controls are missing`);
  assert.ok(s.includes("data-hs-prev") && s.includes("data-hs-next"), `${rel}: slider arrows are missing`);
  assert.ok(s.includes("data-hs-status") && s.includes('aria-live="polite"'), `${rel}: slider status region is missing`);
  assert.ok(s.includes('class="hs-bluescreen"'), `${rel}: blue-screen fragment is missing`);
  assert.ok(hero.includes("data-hero-report"), `${rel}: report block must be inside the hero`);
  assert.ok(hero.includes("data-hs-slide"), `${rel}: slider must be inside the hero`);
  assert.ok(hero.includes("https://github.com/martiyanov/diagnorium-go"), `${rel}: unsigned-file warning link is missing in the hero`);
  const finalSlideCta = (hero.match(/<a class="hs-cta"[^>]*>/) || [""])[0];
  assert.match(finalSlideCta, /href="#how"/, `${rel}: final slide CTA must lead to the download instructions`);
  assert.ok(!hero.includes("support@diagnorium.com"), `${rel}: AI-audit contact must not be in the hero`);
  assert.ok(!s.includes("data-pain-slider"), `${rel}: old pain slider is back`);
  assert.ok(!s.includes("pain-slider.js"), `${rel}: old slider script is back`);
  assert.ok(!s.includes("hero-audit"), `${rel}: old hero audit callout is back`);
  assert.ok(s.includes('href="#business"'), `${rel}: business link must remain, now in the AI-audit section`);
  assert.ok(/hero-slider\.js/.test(s), `${rel}: hero slider script is missing`);
  assert.doesNotMatch(s, /style=/, `${rel}: inline style is blocked by CSP`);
}

assert.ok(read("index.html").includes("2 аварийных завершения"), "RU blue-screen lead is missing");
assert.ok(read("index.html").includes("с высоким приоритетом"), "RU priority boundary is missing");
assert.ok(read("index.html").includes("8 находок"), "RU findings count must use «находок»");
assert.ok(!read("index.html").includes("8 наблюдений"), "RU findings count must not call all results observations");
assert.ok(read("index.html").includes("Память <small>занята на</small>"), "RU memory label must agree in gender");
assert.match(read("de/index.html"), /Arbeitsspeicher/);
assert.doesNotMatch(read("de/index.html"), />Erinnerung</, "German memory translation must be fixed");
assert.match(read("es/index.html"), /controladores/i);
assert.match(read("zh-cn/index.html"), /驱动程序/);
assert.match(read("ja/index.html"), /ページファイル/);
assert.match(read("ar/index.html"), /ملف الصفحة/);

const slider = read("assets/hero-slider.js");
assert.match(slider, /data-hero-slider/);
assert.match(slider, /scrollTo\(/);
assert.match(slider, /prefers-reduced-motion/);
assert.match(slider, /ArrowLeft/);
assert.match(slider, /scroll-snap/);
assert.match(slider, /No autoplay|Manual only/);
assert.doesNotMatch(slider, /setInterval/, "hero slider must not autoplay");

const css = read("style.css");
assert.match(css, /@import url\("assets\/fonts\/fonts\.css"\);/);
assert.match(css, /--sans: "IBM Plex Sans Variable"/);
assert.match(css, /--serif: "Literata Variable"/);
assert.match(css, /\.hero-report \{/);
assert.match(css, /\.hs-track \{/);
assert.match(css, /\.hs-slide \{/);
assert.match(css, /\.hs-bluescreen \{/);
assert.match(css, /\.hs-controls \{/);
assert.match(css, /\.hr-bar \{/);
assert.match(css, /\.scope-list \{/);
assert.match(css, /\.eyebrow::before \{/);
assert.doesNotMatch(css, /h1 em \{[^}]*rotate\(/, "the highlighter H1 sticker should be gone");
for (const file of ["fonts.css", "ibm-plex-sans-cyrillic-wght-normal.woff2", "ibm-plex-sans-latin-wght-normal.woff2", "literata-cyrillic-wght-normal.woff2", "literata-latin-wght-normal.woff2", "ibm-plex-mono-latin-500-normal.woff2"]) {
  assert.ok(fs.statSync(path.join(site, "assets", "fonts", file)).size > 1000, `font asset missing: ${file}`);
}
assert.equal(fs.existsSync(path.join(site, "assets", "pain-slider.js")), false, "unused old slider script should be removed");

console.log("Hero report slider regression: OK (9 locales, 5 slides)");
