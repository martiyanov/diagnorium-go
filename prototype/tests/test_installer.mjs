import assert from "node:assert/strict";
import crypto from "node:crypto";
import fs from "node:fs";
import path from "node:path";
import zlib from "node:zlib";
import { fileURLToPath } from "node:url";

const here = path.dirname(fileURLToPath(import.meta.url));
const repo = path.resolve(here, "..", "..");
const site = path.join(repo, "landing", "diagnorium");
const read = (rel) => fs.readFileSync(path.join(site, rel), "utf8");
const sha256 = (buf) => crypto.createHash("sha256").update(buf).digest("hex");

// The published 1.8.0 release. Keeping the expected sizes and SHA-256 values
// here turns a stale artifact, manifest or download page into a hard failure.
const RELEASE = {
  version: "1.8.0",
  date: "2026-12-30",
  exe: { file: "Diagnorium.exe", size: 13717504, sha256: "6b2408d2cc95945a1f1bba68a3618495e6ac5ec7c588c0e91909c7cbc69eae12" },
  zip: { file: "Diagnorium-1.8.0-win-x64.zip", size: 5532813, sha256: "131d21131a051af7367fa462681c87129f344d3ac6766d53fb3230c08469f596" },
  cli: { file: "diagnorium-cli-1.8.0-win-x64.exe", size: 10305536, sha256: "2de2d30a0321596155c72bf568c4267cc708c2b6dd5de4def66e419fb7a2ff21" },
  readme: { file: "README.txt", sha256: "8e46c2f2c4aeea1e94008cda08ef6f202afc149f0255d78dc36d2a9ff514751f" },
  readmeEn: { file: "README.en.txt", sha256: "1f3f29e32b5898fc2ee9aeb2b634a4a54b0fbe096c3d2f8f54b20423ec05c3f3" },
};
const ZIP_DIR = `Diagnorium-${RELEASE.version}-win-x64/`;
const RELEASED_ZIP_PATTERN = /Diagnorium-1\.7\.3-win-x64\.zip/;

const ps = read("install.ps1");
assert.doesNotMatch(ps, /[^\x09\x0a\x0d\x20-\x7e]/, "install.ps1 must stay ASCII-only for Windows PowerShell 5.1");
assert.match(ps, /no longer uses an installer/i, "legacy installer must explain that installation is retired");
assert.match(ps, /does not change system settings/i, "legacy installer must explain that system settings are not changed");
assert.doesNotMatch(ps, /PATH/, "legacy installer must not mention the PATH variable");
assert.doesNotMatch(ps, /Invoke-WebRequest|Expand-Archive|SetEnvironmentVariable\(['"]Path|Set-Clipboard|diagnorium\.cmd|quick -out/i, "install.ps1 must not retain installation or PATH logic");
for (const part of ['Diagnorium.exe', 'diagnorium.ru/download', 'diagnorium.com/download']) {
  assert.ok(ps.includes(part), `install.ps1: missing pointer to portable EXE: ${part}`);
}

// --- Published checksums and artifacts ---------------------------------------
const sums = read("download/SHA256SUMS.txt");
const sumLines = sums.trimEnd().split(/\r?\n/);
function listedSum(name) {
  const escaped = name.replaceAll(".", "\\.");
  return (sums.match(new RegExp(`^([a-f0-9]{64})  ${escaped}$`, "m")) || [])[1];
}
assert.deepEqual(
  sumLines.map((line) => line.slice(66)).sort(),
  [RELEASE.exe.file, RELEASE.zip.file, RELEASE.readme.file, RELEASE.readmeEn.file].sort(),
  "SHA256SUMS.txt must list exactly the EXE, ZIP and both READMEs",
);
assert.match(sums, /^(?:[a-f0-9]{64}  [^\n]+\n)*[a-f0-9]{64}  [^\n]+\n?$/, "SHA256SUMS.txt is not in sha256sum format");
assert.equal(listedSum(RELEASE.exe.file), RELEASE.exe.sha256, "SHA256SUMS EXE checksum is stale");
assert.equal(listedSum(RELEASE.zip.file), RELEASE.zip.sha256, "SHA256SUMS ZIP checksum is stale");
assert.equal(listedSum(RELEASE.readme.file), RELEASE.readme.sha256, "SHA256SUMS README.txt checksum is stale");
assert.equal(listedSum(RELEASE.readmeEn.file), RELEASE.readmeEn.sha256, "SHA256SUMS README.en.txt checksum is stale");

const downloadDir = path.join(site, "download");
const exeBuf = fs.readFileSync(path.join(downloadDir, RELEASE.exe.file));
const zipBuf = fs.readFileSync(path.join(downloadDir, RELEASE.zip.file));
assert.equal(exeBuf.length, RELEASE.exe.size, "download/Diagnorium.exe size drifted from the 1.8.0 release");
assert.equal(sha256(exeBuf), RELEASE.exe.sha256, "download/Diagnorium.exe SHA-256 drifted from the 1.8.0 release");
assert.equal(zipBuf.length, RELEASE.zip.size, "download/" + RELEASE.zip.file + " size drifted from the 1.8.0 release");
assert.equal(sha256(zipBuf), RELEASE.zip.sha256, "download/" + RELEASE.zip.file + " SHA-256 drifted from the 1.8.0 release");
for (const readme of [RELEASE.readme, RELEASE.readmeEn]) {
  const buf = fs.readFileSync(path.join(downloadDir, readme.file));
  assert.equal(sha256(buf), readme.sha256, `${readme.file} SHA-256 drifted from the 1.8.0 release`);
  assert.ok(buf.toString("utf8").startsWith(`Diagnorium ${RELEASE.version} — Windows 10 / 11 x64`), `${readme.file} must open with the 1.8.0 product header`);
}
assert.ok(read("download/README.txt").includes("Что нового в 1.8.0"), "README.txt: the 1.8.0 changelog section is missing");
assert.ok(read("download/README.en.txt").includes("What is new in 1.8.0"), "README.en.txt: the 1.8.0 changelog section is missing");
for (const readme of [RELEASE.readme, RELEASE.readmeEn]) {
  assert.ok(read(`download/${readme.file}`).includes(`SHA-256 Diagnorium.exe: ${RELEASE.exe.sha256}`), `${readme.file}: the bundled EXE checksum is stale`);
}

// When release artifacts are present in go/dist (local release checkout), the
// built GUI EXE, packaged directory and CLI must be byte-identical to the
// published download/manifest. A public source checkout does not track go/dist
// binaries, so those comparisons are conditional; the published files in
// landing/diagnorium/download are always checked above.
const hasDist = (rel) => fs.existsSync(path.join(repo, rel));
for (const builtRel of ["go/dist/Diagnorium.exe", `go/dist/Diagnorium-${RELEASE.version}-win-x64/Diagnorium.exe`]) {
  if (!hasDist(builtRel)) continue;
  const builtExe = fs.readFileSync(path.join(repo, builtRel));
  assert.equal(builtExe.length, RELEASE.exe.size, `${builtRel}: built EXE size differs from download`);
  assert.equal(sha256(builtExe), RELEASE.exe.sha256, `${builtRel}: built EXE must equal the published GUI EXE`);
}
if (hasDist(`go/dist/${RELEASE.zip.file}`)) {
  const builtZip = fs.readFileSync(path.join(repo, "go", "dist", RELEASE.zip.file));
  assert.equal(builtZip.length, RELEASE.zip.size, "go/dist ZIP size differs from download");
  assert.equal(sha256(builtZip), RELEASE.zip.sha256, "go/dist ZIP must equal the published ZIP");
}
if (hasDist(`go/dist/${RELEASE.cli.file}`)) {
  const cliBuf = fs.readFileSync(path.join(repo, "go", "dist", RELEASE.cli.file));
  assert.equal(cliBuf.length, RELEASE.cli.size, "CLI size differs from the 1.8.0 manifest");
  assert.equal(sha256(cliBuf), RELEASE.cli.sha256, "CLI SHA-256 differs from the 1.8.0 manifest");
}

// --- ZIP contents: exact entry list, bundled EXE, README and inner checksums -
function zipEntries(buf) {
  let eocd = -1;
  for (let i = buf.length - 22; i >= Math.max(0, buf.length - 65557); i--) {
    if (buf.readUInt32LE(i) === 0x06054b50) { eocd = i; break; }
  }
  assert.ok(eocd >= 0, "ZIP end-of-central-directory record is missing");
  const count = buf.readUInt16LE(eocd + 10);
  let off = buf.readUInt32LE(eocd + 16);
  const entries = [];
  for (let i = 0; i < count; i++) {
    assert.equal(buf.readUInt32LE(off), 0x02014b50, "ZIP central directory is malformed");
    const method = buf.readUInt16LE(off + 10);
    const compSize = buf.readUInt32LE(off + 20);
    const nameLen = buf.readUInt16LE(off + 28);
    const extraLen = buf.readUInt16LE(off + 30);
    const commentLen = buf.readUInt16LE(off + 32);
    const localOffset = buf.readUInt32LE(off + 42);
    const name = buf.subarray(off + 46, off + 46 + nameLen).toString("utf8");
    entries.push({ name, method, compSize, localOffset });
    off += 46 + nameLen + extraLen + commentLen;
  }
  return entries;
}
function zipRead(buf, entries, name) {
  const entry = entries.find((item) => item.name === name);
  assert.ok(entry, `ZIP entry ${name} is missing`);
  const local = entry.localOffset;
  assert.equal(buf.readUInt32LE(local), 0x04034b50, `ZIP local header for ${name} is malformed`);
  const nameLen = buf.readUInt16LE(local + 26);
  const extraLen = buf.readUInt16LE(local + 28);
  const start = local + 30 + nameLen + extraLen;
  const data = buf.subarray(start, start + entry.compSize);
  if (entry.method === 0) return data;
  assert.equal(entry.method, 8, `ZIP entry ${name} uses unsupported compression method ${entry.method}`);
  return zlib.inflateRawSync(data);
}
const zipEntriesList = zipEntries(zipBuf);
assert.deepEqual(zipEntriesList.map((entry) => entry.name).sort(), [
  ZIP_DIR,
  `${ZIP_DIR}Diagnorium.exe`,
  `${ZIP_DIR}README.txt`,
  `${ZIP_DIR}SHA256SUMS.txt`,
]);
const zippedExe = zipRead(zipBuf, zipEntriesList, `${ZIP_DIR}Diagnorium.exe`);
assert.equal(zippedExe.length, RELEASE.exe.size, "EXE inside the ZIP has the wrong size");
assert.equal(sha256(zippedExe), RELEASE.exe.sha256, "EXE inside the ZIP differs from the published EXE");
const zippedReadme = zipRead(zipBuf, zipEntriesList, `${ZIP_DIR}README.txt`);
assert.equal(sha256(zippedReadme), RELEASE.readme.sha256, "README.txt inside the ZIP differs from the published README.txt");
assert.equal(sha256(zippedReadme), sha256(fs.readFileSync(path.join(downloadDir, RELEASE.readme.file))), "ZIP README.txt and download/README.txt diverged");
const innerSums = zipRead(zipBuf, zipEntriesList, `${ZIP_DIR}SHA256SUMS.txt`).toString("utf8").trimEnd().split(/\r?\n/).sort();
assert.deepEqual(innerSums, [
  `${RELEASE.exe.sha256}  ${RELEASE.exe.file}`,
  `${RELEASE.readme.sha256}  ${RELEASE.readme.file}`,
].sort(), "ZIP SHA256SUMS.txt must list exactly the bundled EXE and README.txt");
assert.equal(zipBuf.includes(Buffer.from("README-project.md")), false, "stale README-project.md must not be in the release ZIP");
assert.equal(zipBuf.includes(Buffer.from("START-HERE")), false, "START-HERE must not return to the active ZIP");
assert.equal(fs.existsSync(path.join(site, "download", "START-HERE.cmd")), false, "START-HERE.cmd must not return to active download/");
assert.equal(fs.existsSync(path.join(site, "download", "START-HERE-EN.cmd")), false, "START-HERE-EN.cmd must not return to active download/");

// --- Download/verify pages: 1.8.0 files, hashes, sizes, no stale ZIP --------
for (const p of [
  { rel: "download/index.html", exe: "Diagnorium.exe", zip: RELEASE.zip.file, readme: "SHA256SUMS.txt" },
  { rel: "en/download/index.html", exe: "../../download/Diagnorium.exe", zip: `../../download/${RELEASE.zip.file}`, readme: "../../download/SHA256SUMS.txt" },
]) {
  const s = read(p.rel);
  assert.ok(s.includes(`href="${p.exe}" download`), `${p.rel}: EXE download link missing`);
  assert.ok(s.includes(`href="${p.zip}" download`), `${p.rel}: ZIP download link missing`);
  assert.ok(s.includes(`href="${p.readme}"`), `${p.rel}: SHA256SUMS link missing`);
  assert.ok(s.includes(RELEASE.version), `${p.rel}: current product version missing`);
  assert.ok(s.includes(RELEASE.exe.sha256), `${p.rel}: EXE checksum missing/stale`);
  assert.ok(s.includes(RELEASE.zip.sha256), `${p.rel}: ZIP checksum missing/stale`);
  assert.ok(s.includes(RELEASE.cli.sha256), `${p.rel}: CLI checksum missing/stale`);
  assert.ok(s.includes(RELEASE.cli.file), `${p.rel}: CLI filename missing/stale`);
  assert.ok(s.includes(p.rel.startsWith("en/") ? "5,532,813 bytes" : "5 532 813 байт"), `${p.rel}: ZIP size missing/stale`);
  assert.doesNotMatch(s, RELEASED_ZIP_PATTERN, `${p.rel}: stale 1.7.3 ZIP link is back`);
}

// --- Nine locale homepages: portable flow, version, footer, no old build ----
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
  assert.ok(block.includes(`href="${prefix}download/${RELEASE.exe.file}" download`), `${base}: direct EXE download button missing`);
  assert.ok(block.includes(`href="${prefix}download/${RELEASE.zip.file}" download`), `${base}: fallback ZIP link missing`);
  assert.ok(block.includes("Diagnorium.exe"), `${base}: portable EXE is not explained`);
  assert.ok(block.includes(`${prefix}download/SHA256SUMS.txt`), `${base}: checksum link missing`);
  assert.ok(block.includes("https://github.com/martiyanov/diagnorium-go"), `${base}: unsigned-file warning is missing from the how block`);
  assert.ok((block.match(/class="quick-install-meta"/g) || []).length >= 2, `${base}: expected warning and file-meta rows in the how block`);
  assert.ok(s.includes('href="#how"'), `${base}: hero link to how-to-run is missing`);
  const hero = (s.match(/<div class="cta">[\s\S]*?<\/div>/) || [""])[0];
  assert.ok(hero.includes(`href="${prefix}download/${RELEASE.exe.file}"`), `${base}: hero must download the EXE directly`);
  const pill = (s.match(/<div class="pill">[\s\S]*?<\/div>/) || [""])[0];
  assert.doesNotMatch(pill, /1\.[78]\.\d+/, `${base}: version must not be in the top hero pill`);
  const footer = (s.match(/<footer class="footer">[\s\S]*?<\/footer>/) || [""])[0];
  assert.match(footer, new RegExp(`1\\.8\\.0(?![0-9])`), `${base}: version must be in the footer`);
  assert.doesNotMatch(footer, /1\.7\.3(?![0-9])/, `${base}: stale 1.7.3 version left in the footer`);
  assert.doesNotMatch(s, RELEASED_ZIP_PATTERN, `${base}: stale 1.7.3 ZIP link is back`);
  const nav = (s.match(/<nav class="top-nav"[\s\S]*?<\/nav>/) || [""])[0];
  assert.doesNotMatch(nav, /links\.martiyanov\.com/, `${base}: all-projects link must be out of the top nav`);
  assert.match(footer, /href="https:\/\/martiyanov\.com\/"/, `${base}: all-projects link must remain in the footer`);
  assert.doesNotMatch(s, /install\.ps1|powershell|data-copy-install|id="install-command"|copy-command\.js/i, `${base}: installer UI is back`);
  assert.doesNotMatch(s, /START-HERE|START_HERE/i, `${base}: obsolete launcher is referenced`);
  assert.doesNotMatch(s, /\bPATH\b|PATH-/, `${base}: the PATH variable must not appear in public copy`);
}

const llms = read("llms.txt");
assert.doesNotMatch(llms, /install\.ps1|powershell|irm https?:\/\/[^\s]+\/install\.ps1/i, "llms still advertises installation");
assert.match(llms, new RegExp(`Diagnorium-${RELEASE.version.replaceAll(".", "\\.")}-win-x64\\.zip`));
assert.match(llms, /version 1\.8\.0/);
assert.ok(!llms.includes("Diagnorium-1.7.2-win-x64.zip"), "llms.txt: stale 1.7.3 ZIP link is back");
assert.match(llms, /no installer, no system changes/i);
assert.doesNotMatch(llms, /PATH/, "public llms.txt must not mention the PATH variable");
assert.doesNotMatch(llms, /Individual report review|report-request|#ai-audit/i);
for (const rel of ["index.html", "en/index.html", "llms.txt", "download/README.txt", "download/README.en.txt"]) {
  assert.doesNotMatch(read(rel), /diagnose-windows\.ps1|diagnorium-test(?:-0\.2)?\.zip|Windows PowerShell 5\.1|START-HERE/i, `legacy PowerShell 0.2 material is back in ${rel}`);
}
assert.match(read("index.html"), new RegExp(`href="download/Diagnorium-${RELEASE.version.replaceAll(".", "\\.")}-win-x64\\.zip"`));
assert.match(read("en/index.html"), new RegExp(`href="\\.\\./download/Diagnorium-${RELEASE.version.replaceAll(".", "\\.")}-win-x64\\.zip"`));
assert.equal(fs.existsSync(path.join(site, "download", RELEASE.zip.file)), true);
assert.equal(fs.existsSync(path.join(site, "download", "Diagnorium.exe")), true);
assert.equal(fs.existsSync(path.join(site, "download", "START-HERE.cmd")), false, "START-HERE.cmd must not return to active download/");
assert.equal(fs.existsSync(path.join(site, "download", "START-HERE-EN.cmd")), false, "START-HERE-EN.cmd must not return to active download/");

console.log(`Portable distribution regression: OK (${RELEASE.version} EXE/ZIP/CLI/README + ZIP content hashes + download pages + 9 locales + retired installer integrity)`);
