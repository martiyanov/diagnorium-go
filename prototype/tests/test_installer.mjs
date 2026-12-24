import assert from "node:assert/strict";
import crypto from "node:crypto";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const here = path.dirname(fileURLToPath(import.meta.url));
const site = path.resolve(here, "..", "..", "landing", "diagnorium");
const read = (rel) => fs.readFileSync(path.join(site, rel), "utf8");

const ps = read("install.ps1");
assert.doesNotMatch(ps, /[^\x09\x0a\x0d\x20-\x7e]/, "install.ps1 must stay ASCII-only for Windows PowerShell 5.1");
assert.match(ps, /no longer uses an installer/i, "legacy installer must explain that installation is retired");
assert.match(ps, /does not change system settings/i, "legacy installer must explain that system settings are not changed");
assert.doesNotMatch(ps, /PATH/, "legacy installer must not mention the PATH variable");
assert.doesNotMatch(ps, /Invoke-WebRequest|Expand-Archive|SetEnvironmentVariable\(['"]Path|Set-Clipboard|diagnorium\.cmd|quick -out/i, "install.ps1 must not retain installation or PATH logic");
for (const part of ['Diagnorium.exe', 'diagnorium.ru/download', 'diagnorium.com/download']) {
  assert.ok(ps.includes(part), `install.ps1: missing pointer to portable EXE: ${part}`);
}

const sums = read("download/SHA256SUMS.txt");
const zipSha = (sums.match(/^([a-f0-9]{64})  Diagnorium-0\.3\.0-go-preview-win-x64\.zip$/m) || [])[1];
const exeSha = (sums.match(/^([a-f0-9]{64})  Diagnorium\.exe$/m) || [])[1];
assert.ok(zipSha && exeSha, "ZIP and EXE checksums are missing");
const builtExe = fs.readFileSync(path.resolve(site, "..", "..", "go", "dist", "diagnorium-gui-preview.exe"));
assert.equal(crypto.createHash("sha256").update(builtExe).digest("hex"), exeSha, "EXE in download must equal the built GUI EXE");

const zipBuf = fs.readFileSync(path.join(site, "download", "Diagnorium-0.3.0-go-preview-win-x64.zip"));
assert.equal(crypto.createHash("sha256").update(zipBuf).digest("hex"), zipSha, "ZIP checksum in SHA256SUMS is stale");
for (const name of ["README.txt", "README.en.txt"]) {
  const listed = (sums.match(new RegExp(`^([a-f0-9]{64})  ${name}$`, "m")) || [])[1];
  assert.equal(listed, crypto.createHash("sha256").update(fs.readFileSync(path.join(site, "download", name))).digest("hex"), `${name} checksum is stale`);
}
function zipEntryNames(buf) {
  let eocd = -1;
  for (let i = buf.length - 22; i >= Math.max(0, buf.length - 65557); i--) {
    if (buf.readUInt32LE(i) === 0x06054b50) { eocd = i; break; }
  }
  assert.ok(eocd >= 0, "ZIP end-of-central-directory record is missing");
  const count = buf.readUInt16LE(eocd + 10);
  let off = buf.readUInt32LE(eocd + 16);
  const names = [];
  for (let i = 0; i < count; i++) {
    assert.equal(buf.readUInt32LE(off), 0x02014b50, "ZIP central directory is malformed");
    const nameLen = buf.readUInt16LE(off + 28);
    const extraLen = buf.readUInt16LE(off + 30);
    const commentLen = buf.readUInt16LE(off + 32);
    names.push(buf.subarray(off + 46, off + 46 + nameLen).toString("utf8"));
    off += 46 + nameLen + extraLen + commentLen;
  }
  return names.sort();
}
assert.deepEqual(zipEntryNames(zipBuf), [
  "Diagnorium-0.3.0-go-preview-win-x64/",
  "Diagnorium-0.3.0-go-preview-win-x64/Diagnorium.exe",
  "Diagnorium-0.3.0-go-preview-win-x64/README.txt",
  "Diagnorium-0.3.0-go-preview-win-x64/SHA256SUMS.txt",
]);
assert.equal(zipBuf.includes(Buffer.from("README-project.md")), false, "stale README-project.md must not be in the release ZIP");
assert.equal(zipBuf.includes(Buffer.from("START-HERE")), false, "START-HERE must not return to the active ZIP");
assert.equal(fs.existsSync(path.join(site, "download", "START-HERE.cmd")), false, "START-HERE.cmd must not return to active download/");
assert.equal(fs.existsSync(path.join(site, "download", "START-HERE-EN.cmd")), false, "START-HERE-EN.cmd must not return to active download/");

const locales = [
  ["", "https://diagnorium.ru"], ["en/", "https://diagnorium.com"], ["es/", "https://diagnorium.com"],
  ["zh-cn/", "https://diagnorium.com"], ["hi/", "https://diagnorium.com"], ["ar/", "https://diagnorium.com"],
  ["pt-br/", "https://diagnorium.com"], ["de/", "https://diagnorium.com"], ["ja/", "https://diagnorium.com"],
];
for (const [base] of locales) {
  const s = read(base + "index.html");
  assert.ok(s.includes('id="how"'), `${base}: how section missing`);
  const block = (s.match(/<section id="how"[\s\S]*?<\/section>/) || [])[0];
  assert.ok(block, `${base}: portable how block missing`);
  const prefix = base === "" ? "" : "../";
  assert.ok(block.includes(`href="${prefix}download/Diagnorium.exe" download`), `${base}: direct EXE download button missing`);
  assert.ok(block.includes(`href="${prefix}download/Diagnorium-0.3.0-go-preview-win-x64.zip" download`), `${base}: fallback ZIP link missing`);
  assert.ok(block.includes("Diagnorium.exe"), `${base}: portable EXE is not explained`);
  assert.ok(block.includes(`${prefix}download/SHA256SUMS.txt`), `${base}: checksum link missing`);
  assert.ok(block.includes("https://github.com/martiyanov/diagnorium-go"), `${base}: unsigned-file warning is missing from the how block`);
  assert.ok((block.match(/class="quick-install-meta"/g) || []).length >= 2, `${base}: expected warning and file-meta rows in the how block`);
  assert.ok(s.includes('href="#how"'), `${base}: hero link to how-to-run is missing`);
  const hero = (s.match(/<div class="cta">[\s\S]*?<\/div>/) || [""])[0];
  assert.ok(hero.includes(`href="${prefix}download/Diagnorium.exe"`), `${base}: hero must download the EXE directly`);
  const pill = (s.match(/<div class="pill">[\s\S]*?<\/div>/) || [""])[0];
  assert.doesNotMatch(pill, /0\.3\.0-go-preview/, `${base}: version must not be in the top hero pill`);
  const footer = (s.match(/<footer class="footer">[\s\S]*?<\/footer>/) || [""])[0];
  assert.match(footer, /0\.3\.0-go-preview/, `${base}: version must be in the footer`);
  const nav = (s.match(/<nav class="top-nav"[\s\S]*?<\/nav>/) || [""])[0];
  assert.doesNotMatch(nav, /links\.martiyanov\.com/, `${base}: all-projects link must be out of the top nav`);
  assert.match(footer, /links\.martiyanov\.com/, `${base}: all-projects link must remain in the footer`);
  assert.doesNotMatch(s, /install\.ps1|powershell|data-copy-install|id="install-command"|copy-command\.js/i, `${base}: installer UI is back`);
  assert.doesNotMatch(s, /START-HERE|START_HERE/i, `${base}: obsolete launcher is referenced`);
  assert.doesNotMatch(s, /\bPATH\b|PATH-/, `${base}: the PATH variable must not appear in public copy`);
}

assert.doesNotMatch(read("llms.txt"), /install\.ps1|powershell|irm https?:\/\/[^\s]+\/install\.ps1/i, "llms still advertises installation");
assert.match(read("llms.txt"), /Diagnorium-0\.3\.0-go-preview-win-x64\.zip/);
assert.match(read("llms.txt"), /no installer, no system changes/i);
assert.doesNotMatch(read("llms.txt"), /PATH/, "public llms.txt must not mention the PATH variable");
assert.match(read("llms.txt"), /Individual report review \(optional, free pilot\)/);
for (const rel of ["index.html", "en/index.html", "llms.txt", "download/README.txt", "download/README.en.txt"]) {
  assert.doesNotMatch(read(rel), /diagnose-windows\.ps1|diagnorium-test(?:-0\.2)?\.zip|Windows PowerShell 5\.1|START-HERE/i, `legacy PowerShell 0.2 material is back in ${rel}`);
}
assert.match(read("index.html"), /href="download\/Diagnorium-0\.3\.0-go-preview-win-x64\.zip"/);
assert.match(read("en/index.html"), /href="\.\.\/download\/Diagnorium-0\.3\.0-go-preview-win-x64\.zip"/);
assert.equal(fs.existsSync(path.join(site, "download", "Diagnorium-0.3.0-go-preview-win-x64.zip")), true);
assert.equal(fs.existsSync(path.join(site, "download", "Diagnorium.exe")), true);
assert.equal(fs.existsSync(path.join(site, "download", "START-HERE.cmd")), false, "START-HERE.cmd must not return to active download/");
assert.equal(fs.existsSync(path.join(site, "download", "START-HERE-EN.cmd")), false, "START-HERE-EN.cmd must not return to active download/");

console.log("Portable distribution regression: OK (9 locales + retired installer integrity)");
