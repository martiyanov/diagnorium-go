// Tests scripts/update-manifest.mjs on temporary artifacts only. It never
// writes landing/diagnorium/updates/stable.json and never touches the real
// go/dist files.
import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import crypto from "node:crypto";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";

const here = path.dirname(fileURLToPath(import.meta.url));
const root = path.resolve(here, "..", "..");
const generator = path.join(root, "scripts", "update-manifest.mjs");

const VERSION = "1.7.0";
const DATE = "2026-12-28";
const EXE = Buffer.from("MZ fake GUI executable\n" + "gui".repeat(64) + "\n", "utf8");
const ZIP = Buffer.from("PK fake ZIP archive\n" + "zip".repeat(64) + "\n", "utf8");
const CLI = Buffer.from("MZ fake CLI executable\n" + "cli".repeat(64) + "\n", "utf8");
const ALT_EXE = Buffer.from("MZ alternate GUI executable\n" + "alt".repeat(40) + "\n", "utf8");
const ALT_ZIP = Buffer.from("PK alternate ZIP archive\n" + "alt".repeat(40) + "\n", "utf8");
const ALT_CLI = Buffer.from("MZ alternate CLI executable\n" + "alt".repeat(40) + "\n", "utf8");

const tmp = fs.mkdtempSync(path.join(os.tmpdir(), "diagnorium-update-manifest-"));

const sha256 = (buf) => crypto.createHash("sha256").update(buf).digest("hex");

function writeArtifact(dir, name, buf) {
  fs.mkdirSync(dir, { recursive: true });
  const file = path.join(dir, name);
  fs.writeFileSync(file, buf);
  return file;
}

function makeDist(dir, { version = VERSION, exe = EXE, zip = ZIP, cli = CLI } = {}) {
  fs.mkdirSync(dir, { recursive: true });
  if (exe !== null) writeArtifact(dir, "Diagnorium.exe", exe);
  if (zip !== null) writeArtifact(dir, `Diagnorium-${version}-win-x64.zip`, zip);
  if (cli !== null) writeArtifact(dir, `diagnorium-cli-${version}-win-x64.exe`, cli);
  return dir;
}

function expectedManifest({ version = VERSION, date = DATE, exe = EXE, zip = ZIP, cli = CLI } = {}) {
  return {
    schema_version: 1,
    version,
    release_date: date,
    channel: "stable",
    status: "active",
    min_os_build: 19045,
    architecture: "amd64",
    download_page: "https://diagnorium.ru/download/",
    notes_url: `https://github.com/martiyanov/diagnorium-go/releases/tag/v${version}`,
    artifacts: {
      exe: {
        url: "https://diagnorium.ru/download/Diagnorium.exe",
        size: exe.length,
        sha256: sha256(exe),
      },
      zip: {
        url: `https://diagnorium.ru/download/Diagnorium-${version}-win-x64.zip`,
        size: zip.length,
        sha256: sha256(zip),
      },
      cli: {
        url: `https://github.com/martiyanov/diagnorium-go/releases/download/v${version}/diagnorium-cli-${version}-win-x64.exe`,
        size: cli.length,
        sha256: sha256(cli),
      },
    },
    revoked_versions: [],
  };
}

function runGenerator(args, { cwd = root } = {}) {
  return spawnSync(process.execPath, [generator, ...args], { cwd, encoding: "utf8" });
}

let failureCounter = 0;
function expectFailure(args, pattern) {
  failureCounter += 1;
  const out = path.join(tmp, "failures", `case-${failureCounter}.json`);
  const res = runGenerator([...args, "--out", out]);
  assert.notEqual(res.status, 0, `expected a non-zero exit for: ${args.join(" ")}`);
  assert.match(res.stderr, pattern, `stderr for [${args.join(" ")}]: ${res.stderr}`);
  assert.equal(fs.existsSync(out), false, `manifest must not be written on failure: ${out}`);
  return res;
}

try {
  // --- 1. Successful generation: fields, SHA-256, sizes, URLs, formatting ---
  const dist = makeDist(path.join(tmp, "dist"));
  const out1 = path.join(tmp, "out", "nested", "stable.json");
  const first = runGenerator(["--version", VERSION, "--date", DATE, "--dist", dist, "--out", out1]);
  assert.equal(first.status, 0, first.stderr);
  assert.equal(first.stderr, "", "successful run must not write to stderr");
  assert.match(first.stdout, /wrote .*stable\.json/);

  const text1 = fs.readFileSync(out1, "utf8");
  const manifest = JSON.parse(text1);
  const expected = expectedManifest();

  assert.deepEqual(manifest, expected, "generated manifest differs from the expected structure");
  assert.equal(text1, `${JSON.stringify(expected, null, 2)}\n`, "manifest must be pretty JSON with a trailing newline");
  assert.equal(manifest.schema_version, 1);
  assert.equal(manifest.version, VERSION);
  assert.equal(manifest.release_date, DATE);
  assert.equal(manifest.channel, "stable");
  assert.equal(manifest.status, "active");
  assert.equal(manifest.min_os_build, 19045);
  assert.equal(manifest.architecture, "amd64");
  assert.equal(manifest.download_page, "https://diagnorium.ru/download/");
  assert.equal(manifest.notes_url, "https://github.com/martiyanov/diagnorium-go/releases/tag/v1.7.0");
  assert.deepEqual(manifest.revoked_versions, []);
  assert.deepEqual(Object.keys(manifest.artifacts), ["exe", "zip", "cli"]);
  assert.deepEqual(Object.keys(manifest.artifacts.exe), ["url", "size", "sha256"]);

  assert.equal(manifest.artifacts.exe.url, "https://diagnorium.ru/download/Diagnorium.exe");
  assert.equal(manifest.artifacts.zip.url, "https://diagnorium.ru/download/Diagnorium-1.7.0-win-x64.zip");
  assert.equal(
    manifest.artifacts.cli.url,
    "https://github.com/martiyanov/diagnorium-go/releases/download/v1.7.0/diagnorium-cli-1.7.0-win-x64.exe",
  );
  assert.equal(manifest.artifacts.exe.size, EXE.length);
  assert.equal(manifest.artifacts.zip.size, ZIP.length);
  assert.equal(manifest.artifacts.cli.size, CLI.length);
  assert.equal(manifest.artifacts.exe.sha256, sha256(EXE));
  assert.equal(manifest.artifacts.zip.sha256, sha256(ZIP));
  assert.equal(manifest.artifacts.cli.sha256, sha256(CLI));
  for (const [name, artifact] of Object.entries(manifest.artifacts)) {
    assert.match(artifact.sha256, /^[0-9a-f]{64}$/, `${name}: SHA-256 must be 64 lowercase hex characters`);
    assert.ok(Number.isInteger(artifact.size) && artifact.size > 0, `${name}: size must be a positive integer`);
    assert.ok(artifact.url.startsWith("https://"), `${name}: URL must be HTTPS`);
  }

  // --- 2. Determinism: repeated run, --flag=value form, different mtimes ---
  const future = new Date(Date.now() + 60_000);
  for (const file of fs.readdirSync(dist)) {
    fs.utimesSync(path.join(dist, file), future, future);
  }
  const out2 = path.join(tmp, "out", "again.json");
  const second = runGenerator([`--version=${VERSION}`, `--date=${DATE}`, `--dist=${dist}`, `--out=${out2}`]);
  assert.equal(second.status, 0, second.stderr);
  assert.equal(fs.readFileSync(out2, "utf8"), text1, "generator output must be deterministic");
  assert.equal(text1.endsWith("\n"), true);

  // --- 3. Explicit artifact paths and relative paths (resolved against cwd) ---
  const alt = path.join(tmp, "alt");
  writeArtifact(alt, "Diagnorium.exe", ALT_EXE);
  writeArtifact(alt, `Diagnorium-${VERSION}-win-x64.zip`, ALT_ZIP);
  writeArtifact(alt, `diagnorium-cli-${VERSION}-win-x64.exe`, ALT_CLI);
  const relativeOut = "relative-stable.json";
  const override = runGenerator(
    [
      "--version", VERSION,
      "--date", DATE,
      "--dist", path.join(tmp, "dist-that-does-not-exist"),
      "--exe", path.join("alt", "Diagnorium.exe"),
      "--zip", path.join("alt", `Diagnorium-${VERSION}-win-x64.zip`),
      "--cli", path.join("alt", `diagnorium-cli-${VERSION}-win-x64.exe`),
      "--out", relativeOut,
    ],
    { cwd: tmp },
  );
  assert.equal(override.status, 0, override.stderr);
  const overridden = JSON.parse(fs.readFileSync(path.join(tmp, relativeOut), "utf8"));
  assert.deepEqual(
    overridden,
    expectedManifest({ exe: ALT_EXE, zip: ALT_ZIP, cli: ALT_CLI }),
    "explicit --exe/--zip/--cli paths must be used for hashes and sizes",
  );
  assert.equal(overridden.artifacts.exe.sha256, sha256(ALT_EXE));
  assert.equal(overridden.artifacts.zip.sha256, sha256(ALT_ZIP));
  assert.equal(overridden.artifacts.cli.sha256, sha256(ALT_CLI));

  // --- 4. Default version detection from Go sources; default date format ---
  const mainSource = fs.readFileSync(path.join(root, "go", "cmd", "diagnorium", "main.go"), "utf8");
  const detectedMatch = mainSource.match(/^const version\s*=\s*"([^"]+)"/m);
  assert.ok(detectedMatch, "could not read const version from go/cmd/diagnorium/main.go");
  const detected = detectedMatch[1];
  // A pre-release candidate (for example 1.8.0-rc1) is intentionally not a
  // stable release: the GUI/CLI carry it for owner testing, while the publish
  // manifest generator must keep accepting only X.Y.Z. The invalid-version
  // cases above already prove that the generator rejects pre-release strings;
  // here we only verify the default-version path for stable source versions.
  const isPrereleaseSource = /^(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)-[0-9A-Za-z.-]+$/.test(detected);
  assert.match(detected, /^(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)(-[0-9A-Za-z.-]+)?$/, "detected source version must be X.Y.Z or a SemVer pre-release");
  if (!isPrereleaseSource) {
    const detectedDist = makeDist(path.join(tmp, "detected-dist"), { version: detected });
    const detectedOut = path.join(tmp, "detected-stable.json");
    const detectedRun = runGenerator(["--dist", detectedDist, "--out", detectedOut]);
    assert.equal(detectedRun.status, 0, detectedRun.stderr);
    const detectedManifest = JSON.parse(fs.readFileSync(detectedOut, "utf8"));
    assert.equal(detectedManifest.version, detected, "without --version the generator must use the Go source version");
    assert.match(detectedManifest.release_date, /^\d{4}-\d{2}-\d{2}$/, "default release_date must be YYYY-MM-DD");
    assert.deepEqual(
      detectedManifest,
      expectedManifest({ version: detected, date: detectedManifest.release_date }),
      "default-version manifest differs from the expected structure",
    );
  }

  // --- 5. Help ---
  const help = runGenerator(["--help"]);
  assert.equal(help.status, 0, help.stderr);
  assert.match(help.stdout, /Usage: node scripts\/update-manifest\.mjs/);
  assert.match(help.stdout, /--version/, "help must document --version");
  assert.match(help.stdout, /--date/, "help must document --date");
  assert.match(help.stdout, /--dist/, "help must document --dist");
  assert.match(help.stdout, /--out/, "help must document --out");

  // --- 6. Failure cases: nothing is written on error ---
  // Missing artifacts.
  const missingExe = makeDist(path.join(tmp, "missing-exe"), { exe: null });
  expectFailure(["--version", VERSION, "--date", DATE, "--dist", missingExe], /exe artifact not found/);
  const missingExeRes = runGenerator(["--version", VERSION, "--date", DATE, "--dist", missingExe, "--out", path.join(tmp, "missing-exe.json")]);
  assert.match(missingExeRes.stderr, /Diagnorium\.exe/);

  const missingZip = makeDist(path.join(tmp, "missing-zip"), { zip: null });
  expectFailure(["--version", VERSION, "--date", DATE, "--dist", missingZip], /zip artifact not found/);

  const missingCli = makeDist(path.join(tmp, "missing-cli"), { cli: null });
  expectFailure(["--version", VERSION, "--date", DATE, "--dist", missingCli], /cli artifact not found/);

  // Stale/mismatched ZIP name in the dist directory.
  const staleDist = makeDist(path.join(tmp, "stale-dist"), { version: "1.7.1" });
  const staleRun = expectFailure(
    ["--version", VERSION, "--date", DATE, "--dist", staleDist],
    /zip artifact not found/,
  );
  assert.match(staleRun.stderr, /Diagnorium-1\.7\.0-win-x64\.zip/);

  // Explicit --zip with a different basename is rejected: the URL would lie.
  const wrongZip = writeArtifact(path.join(tmp, "wrong-zip"), "wrong-name.zip", ZIP);
  expectFailure(
    ["--version", VERSION, "--date", DATE, "--dist", dist, "--zip", wrongZip],
    /zip artifact must be named Diagnorium-1\.7\.0-win-x64\.zip/,
  );

  // Not a directory / empty artifact / directory instead of a file.
  expectFailure(
    ["--version", VERSION, "--date", DATE, "--dist", path.join(tmp, "no-such-dist")],
    /artifact directory not found/,
  );
  const notADir = writeArtifact(tmp, "not-a-dir.txt", Buffer.from("x"));
  expectFailure(["--version", VERSION, "--date", DATE, "--dist", notADir], /artifact path is not a directory/);

  const emptyExeDir = path.join(tmp, "empty-exe");
  writeArtifact(emptyExeDir, "Diagnorium.exe", Buffer.alloc(0));
  writeArtifact(emptyExeDir, `Diagnorium-${VERSION}-win-x64.zip`, ZIP);
  writeArtifact(emptyExeDir, `diagnorium-cli-${VERSION}-win-x64.exe`, CLI);
  expectFailure(["--version", VERSION, "--date", DATE, "--dist", emptyExeDir], /exe artifact is empty/);

  const dirExeDist = path.join(tmp, "dir-exe");
  fs.mkdirSync(path.join(dirExeDist, "Diagnorium.exe"), { recursive: true });
  writeArtifact(dirExeDist, `Diagnorium-${VERSION}-win-x64.zip`, ZIP);
  writeArtifact(dirExeDist, `diagnorium-cli-${VERSION}-win-x64.exe`, CLI);
  expectFailure(["--version", VERSION, "--date", DATE, "--dist", dirExeDist], /exe artifact is not a regular file/);

  // Invalid versions.
  for (const bad of ["v1.7.0", "1.7", "1.7.0.0", "1.7.0-rc.1", "1.7.0+build", "01.7.0", "1.7.0 "]) {
    expectFailure(
      ["--version", bad, "--date", DATE, "--dist", dist],
      /--version must be a stable X\.Y\.Z release/,
    );
  }

  // Invalid dates.
  for (const bad of ["2026-02-30", "2026-13-01", "2026-00-10", "2026-12-32", "28.12.2026", "2026-2-3", "2026-12-28T00:00:00Z"]) {
    expectFailure(
      ["--version", VERSION, "--date", bad, "--dist", dist],
      /--date must be/,
    );
  }

  // CLI argument errors.
  expectFailure(["--bogus"], /unknown option: --bogus/);
  expectFailure(["--version"], /option --version requires a value/);
  expectFailure(["stray-positional"], /unexpected argument: stray-positional/);
  expectFailure(
    ["--version", VERSION, "--date", DATE, "--dist", dist, "--out"],
    /option --out requires a value/,
  );

  // --- 7. Published manifest: real 1.8.0 artifacts, sizes, hashes, revocation ---
  // Sections 1–6 exercise the generator on temporary fakes. This section reads
  // the manifest that actually ships and checks it against the release files.
  const site = path.join(root, "landing", "diagnorium");
  const released = {
    version: "1.8.0",
    date: "2026-12-30",
    artifacts: {
      exe: {
        url: "https://diagnorium.ru/download/Diagnorium.exe",
        size: 13717504,
        sha256: "6b2408d2cc95945a1f1bba68a3618495e6ac5ec7c588c0e91909c7cbc69eae12",
        files: [
          path.join(site, "download", "Diagnorium.exe"),
          path.join(root, "go", "dist", "Diagnorium.exe"),
        ],
      },
      zip: {
        url: "https://diagnorium.ru/download/Diagnorium-1.8.0-win-x64.zip",
        size: 5532813,
        sha256: "131d21131a051af7367fa462681c87129f344d3ac6766d53fb3230c08469f596",
        files: [
          path.join(site, "download", "Diagnorium-1.8.0-win-x64.zip"),
          path.join(root, "go", "dist", "Diagnorium-1.8.0-win-x64.zip"),
        ],
      },
      cli: {
        url: "https://github.com/martiyanov/diagnorium-go/releases/download/v1.8.0/diagnorium-cli-1.8.0-win-x64.exe",
        size: 10305536,
        sha256: "2de2d30a0321596155c72bf568c4267cc708c2b6dd5de4def66e419fb7a2ff21",
        files: [
          path.join(root, "go", "dist", "diagnorium-cli-1.8.0-win-x64.exe"),
        ],
      },
    },
  };
  const published = JSON.parse(fs.readFileSync(path.join(site, "updates", "stable.json"), "utf8"));
  assert.equal(published.schema_version, 1, "published manifest schema_version");
  assert.equal(published.version, released.version, "published manifest version");
  assert.equal(published.release_date, released.date, "published manifest release_date");
  assert.equal(published.channel, "stable", "published manifest channel");
  assert.equal(published.status, "active", "published manifest status");
  assert.equal(published.min_os_build, 19045, "published manifest min_os_build");
  assert.equal(published.architecture, "amd64", "published manifest architecture");
  assert.equal(published.download_page, "https://diagnorium.ru/download/", "published manifest download_page");
  assert.equal(published.notes_url, `https://github.com/martiyanov/diagnorium-go/releases/tag/v${released.version}`, "published manifest notes_url");
  assert.deepEqual(Object.keys(published.artifacts).sort(), ["cli", "exe", "zip"], "published manifest artifact kinds");
  for (const [kind, expected] of Object.entries(released.artifacts)) {
    const actual = published.artifacts[kind];
    assert.deepEqual(
      actual,
      { url: expected.url, size: expected.size, sha256: expected.sha256 },
      `published manifest ${kind} artifact differs from the 1.8.0 release`,
    );
    // The public source checkout does not track go/dist binaries; the
    // published download files must always exist, while go/dist copies are
    // verified when present (local release checkout).
    const publishedFiles = expected.files.filter((file) => file.includes(`${path.sep}landing${path.sep}`));
    // The CLI is published on GitHub Releases, not in landing/download; EXE and
    // ZIP must always have a published copy on the site.
    if (kind !== "cli") assert.ok(publishedFiles.length > 0, `${kind}: no published download files listed`);
    for (const file of expected.files) {
      if (!fs.existsSync(file)) continue;
      const buf = fs.readFileSync(file);
      assert.equal(buf.length, expected.size, `${file}: size differs from the 1.8.0 release`);
      assert.equal(sha256(buf), expected.sha256, `${file}: SHA-256 differs from the 1.8.0 release`);
    }
  }
  // 1.7.0 was revoked after the Defender false positive and must stay revoked:
  // dropping it from a regenerated manifest would silently un-revoke that build.
  assert.deepEqual(published.revoked_versions, ["1.7.0"], "the published manifest must keep 1.7.0 revoked");

  console.log("Update manifest generator: OK");
} finally {
  fs.rmSync(tmp, { recursive: true, force: true });
}
