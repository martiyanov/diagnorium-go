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
  if (rel === "index.html" || rel === "en/index.html") {
    assert.ok(s.includes('value="92"') && s.includes('value="86"'), `${rel}: demo values are missing`);
  } else {
    assert.ok(s.includes('value="88.4"') && s.includes('value="17.9"'), `${rel}: demo values are missing`);
  }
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
  assert.ok(/hero-slider\.js/.test(s), `${rel}: hero slider script is missing`);
  assert.doesNotMatch(s, /style=/, `${rel}: inline style is blocked by CSP`);
}

assert.ok(read("index.html").includes("дважды завершал работу с ошибкой"), "RU blue-screen lead is missing");
assert.ok(read("index.html").includes("требует внимания"), "RU priority boundary is missing");
assert.ok(read("index.html").includes("8 замечаний"), "RU findings count must use «замечаний»");
assert.ok(!read("index.html").includes("8 наблюдений"), "RU findings count must not call all results observations");
assert.ok(read("index.html").includes("Износ по данным Windows"), "RU disk wear label must be present");
assert.match(read("style.css"), /\.hs-bluescreen \{[^}]*background:\s*#0078d7/i, "BSOD must be recognisably blue, not dark");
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
assert.match(css, /--sans: "Golos Text"/);
assert.match(css, /--serif: "Golos Text"/);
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

// B44: the RU/EN homepages stay inside the 450–650 visible-word budget and
// describe the current feature set: two one-off checks, Watch with its marker
// button and ±1 minute report, RU/EN interface and local reports, the B68
// connection chain, and the report's next-steps block. The plain-language
// glossary was removed from the app/report (1.7.2), so the homepages must not
// advertise it anymore.
const visibleWords = (html) => {
  const main = (html.match(/<main>[\s\S]*?<\/main>/) || [""])[0];
  const text = main
    .replace(/<script[\s\S]*?<\/script>/gi, " ")
    .replace(/<style[\s\S]*?<\/style>/gi, " ")
    .replace(/<noscript[\s\S]*?<\/noscript>/gi, " ")
    .replace(/<[^>]+>/g, " ")
    .replace(/&[a-z#0-9]+;/gi, " ");
  return (text.match(/\p{L}+(?:[-’']\p{L}+)*/gu) || []).length;
};
for (const rel of ["index.html", "en/index.html"]) {
  const s = read(rel);
  const words = visibleWords(s);
  assert.ok(words >= 450 && words <= 650, `${rel}: visible word count ${words} is outside 450–650`);
  const caps = (s.match(/<section class="capabilities"[\s\S]*?<\/section>/) || [""])[0];
  assert.equal(count(caps, /<article class="cap">/g), 2, `${rel}: expected two equal one-off cards`);
  assert.equal(count(caps, /<article class="cap cap-watch">/g), 1, `${rel}: expected one wide Watch card`);
  assert.doesNotMatch(s, /\bSMART\b|temperature|датчик|температур|антивирус|лечит|cleanup|чистк/i, `${rel}: feature promises must not mention SMART, temperature, cleanup or antivirus`);
}
const ruHome = read("index.html");
for (const phrase of ["Сейчас тормозит", "за минуту до и после", "Что делать дальше", "AIDA64", "на русском и английском", "Компьютер → Роутер → Внешняя сеть → DNS", "Наблюдение"]) {
  assert.ok(ruHome.includes(phrase), `RU homepage: missing current feature wording: ${phrase}`);
}
const enHome = read("en/index.html");
for (const phrase of ["It’s slow now", "Before / Around / After", "What to do next", "Russian and English", "Computer → Router → External network → DNS", "Capture a slowdown"]) {
  assert.ok(enHome.includes(phrase), `EN homepage: missing current feature wording: ${phrase}`);
}
assert.doesNotMatch(enHome, /Terms in plain words/i, "EN homepage: the removed plain-language glossary must not be advertised");
assert.doesNotMatch(enHome, /Observation/, "EN homepage: the feature is called Watch, not Observation");
assert.doesNotMatch(enHome, /currently in Russian/i, "EN homepage: Russian-only language note is stale");

console.log("Hero report slider regression: OK (9 locales, 5 slides)");
