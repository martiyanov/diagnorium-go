import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const here = path.dirname(fileURLToPath(import.meta.url));
const repo = path.resolve(here, "..", "..");
const read = (rel) => fs.readFileSync(path.join(repo, rel), "utf8");

// The app must say that the code is open and that the SmartScreen prompt is
// optional: an unsigned EXE can be checked/built from the public repository.
const ui = read("go/cmd/diagnorium-gui/ui.html");
const fb = read("go/cmd/diagnorium-gui/fallback_windows.go");
const links = read("go/cmd/diagnorium-gui/links_windows.go");
assert.match(ui, /id="open-source"/, "WebView2 Useful tab: open-source block missing");
assert.match(ui, /Открытый код и проверка/, "WebView2: open-source heading missing");
assert.match(ui, /data-tool="repo"/, "WebView2: repository button missing");
assert.match(ui, /SmartScreen[^<]*не обязательно/i, "WebView2: SmartScreen is not presented as optional");
assert.match(ui, /diagnorium-go/, "WebView2: repository name missing");
assert.match(ui, /Apache-2\.0/, "WebView2: license not stated");

assert.match(fb, /link\.repo/, "fallback: repository button missing");
assert.match(fb, /Открытый код и проверка/, "fallback: open-source heading missing");
assert.match(fb, /SmartScreen[^"`]*не обязательно/i, "fallback: SmartScreen is not presented as optional");
assert.match(fb, /diagnorium-go/, "fallback: repository name missing");
assert.match(fb, /link\.repo"[^\n]*externalURL|"link\.repo",/, "fallback: repo link not dispatched");

assert.match(links, /"repo":\s*"https:\/\/github\.com\/martiyanov\/diagnorium-go"/, "allowlist: repo URL missing");

// The public download page must keep the honest unsigned-build warning and
// point to the same repository.
const site = read("landing/diagnorium/index.html");
assert.match(site, /github\.com\/martiyanov\/diagnorium-go/, "site: open-source link missing");
assert.match(site, /не имеет цифровой подписи|не подписан/i, "site: unsigned-build warning missing");

console.log("Open-source note regression: OK");
