// Generates the static update manifest landing/diagnorium/updates/stable.json
// from the final release artifacts. Run it only after the release files are
// built and verified, and publish the manifest last.
//
// The manifest is deterministic: pretty JSON (2 spaces) with a trailing "\n",
// fixed field order, lowercase SHA-256 sums and byte sizes.
//
// Defaults:
//   --version  detected from go/cmd/diagnorium/main.go (const version), then
//              go/internal/quickrun/quickrun.go (const Version)
//   --date     today's local date
//   --dist     go/dist (relative to the repository root)
//   --out      landing/diagnorium/updates/stable.json
//
// Explicit relative paths passed on the command line are resolved against the
// current working directory. Artifact files must have the published names:
// Diagnorium.exe, Diagnorium-<version>-win-x64.zip and
// diagnorium-cli-<version>-win-x64.exe; the manifest URLs point to those names.
import crypto from "node:crypto";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const DEFAULT_DIST = path.join(root, "go", "dist");
const DEFAULT_OUT = path.join(root, "landing", "diagnorium", "updates", "stable.json");

const SCHEMA_VERSION = 1;
const MIN_OS_BUILD = 19045;
const DOWNLOAD_BASE = "https://diagnorium.ru/download";
const GITHUB_REPO = "https://github.com/martiyanov/diagnorium-go";
const SEMVER_RE = /^(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)$/;
const DATE_RE = /^(\d{4})-(\d{2})-(\d{2})$/;

const USAGE = `Usage: node scripts/update-manifest.mjs [options]

Generates landing/diagnorium/updates/stable.json from the release artifacts.

Options:
  --version <X.Y.Z>    Release version (default: detected from Go sources)
  --date <YYYY-MM-DD>  Release date (default: today, local time)
  --dist <dir>         Directory with the artifacts (default: go/dist)
  --out <file>         Output manifest path
                       (default: landing/diagnorium/updates/stable.json)
  --exe <file>         Override Diagnorium.exe path
  --zip <file>         Override Diagnorium-<version>-win-x64.zip path
  --cli <file>         Override diagnorium-cli-<version>-win-x64.exe path
  --revoked <list>     Comma-separated revoked versions (default: keep the
                       revoked_versions already present in --out, if any)
  -h, --help           Show this help

Both "--flag value" and "--flag=value" forms are accepted. The manifest is
written atomically; on any error the output file is left untouched.
`;

const OPTIONS = new Map([
  ["--version", "version"],
  ["--date", "date"],
  ["--dist", "dist"],
  ["--out", "out"],
  ["--exe", "exe"],
  ["--zip", "zip"],
  ["--cli", "cli"],
  ["--revoked", "revoked"],
]);

function parseArgs(argv) {
  const opts = {};
  for (let i = 0; i < argv.length; i++) {
    const arg = argv[i];
    if (arg === "-h" || arg === "--help") {
      opts.help = true;
      continue;
    }
    let name = arg;
    let value;
    const eq = arg.indexOf("=");
    if (arg.startsWith("--") && eq !== -1) {
      name = arg.slice(0, eq);
      value = arg.slice(eq + 1);
    }
    const key = OPTIONS.get(name);
    if (!key) {
      if (arg.startsWith("-")) throw new Error(`unknown option: ${name}`);
      throw new Error(`unexpected argument: ${arg}`);
    }
    if (value === undefined) {
      i += 1;
      if (i >= argv.length || argv[i].startsWith("--")) {
        throw new Error(`option ${name} requires a value`);
      }
      value = argv[i];
    }
    if (value === "") throw new Error(`option ${name} requires a non-empty value`);
    opts[key] = value;
  }
  return opts;
}

// detectVersion reads the product version from the Go sources so the default
// stays in step with the release build. Use --version to override explicitly.
function detectVersion() {
  const sources = [
    ["go/cmd/diagnorium/main.go", /^const version\s*=\s*"([^"]+)"/m],
    ["go/internal/quickrun/quickrun.go", /^const Version\s*=\s*"([^"]+)"/m],
  ];
  for (const [rel, re] of sources) {
    try {
      const match = fs.readFileSync(path.join(root, rel), "utf8").match(re);
      if (match) return match[1];
    } catch {
      // Try the next source.
    }
  }
  throw new Error("could not detect the version from Go sources; pass --version");
}

function validateVersion(value, label) {
  const version = String(value);
  if (!SEMVER_RE.test(version)) {
    throw new Error(`${label} must be a stable X.Y.Z release (for example 1.7.0), got ${JSON.stringify(version)}`);
  }
  return version;
}

function validateDate(value, label) {
  const match = DATE_RE.exec(value);
  if (!match) {
    throw new Error(`${label} must be YYYY-MM-DD, got ${JSON.stringify(value)}`);
  }
  const year = Number(match[1]);
  const month = Number(match[2]);
  const day = Number(match[3]);
  const date = new Date(Date.UTC(year, month - 1, day));
  if (
    year < 2000 ||
    year > 2999 ||
    date.getUTCFullYear() !== year ||
    date.getUTCMonth() !== month - 1 ||
    date.getUTCDate() !== day
  ) {
    throw new Error(`${label} must be a real calendar date in YYYY-MM-DD form, got ${JSON.stringify(value)}`);
  }
  return value;
}

function todayISODate() {
  const now = new Date();
  const pad = (n) => String(n).padStart(2, "0");
  return `${String(now.getFullYear()).padStart(4, "0")}-${pad(now.getMonth() + 1)}-${pad(now.getDate())}`;
}

// artifactInfo hashes one artifact and verifies that it exists, is a regular
// non-empty file and has the published file name used in the manifest URL.
function artifactInfo({ label, file, expectedBase }) {
  let stat;
  try {
    stat = fs.statSync(file);
  } catch (err) {
    if (err && err.code === "ENOENT") {
      throw new Error(`${label} artifact not found: ${file}`);
    }
    throw new Error(`cannot read ${label} artifact ${file}: ${err.message}`);
  }
  if (!stat.isFile()) {
    throw new Error(`${label} artifact is not a regular file: ${file}`);
  }
  const actualBase = path.basename(file);
  if (actualBase !== expectedBase) {
    throw new Error(
      `${label} artifact must be named ${expectedBase} (got ${actualBase}); the manifest URL points to the published file name`,
    );
  }
  if (stat.size <= 0) {
    throw new Error(`${label} artifact is empty: ${file}`);
  }
  const data = fs.readFileSync(file);
  if (data.length === 0) {
    throw new Error(`${label} artifact is empty: ${file}`);
  }
  return {
    size: data.length,
    sha256: crypto.createHash("sha256").update(data).digest("hex"),
  };
}

// readExistingRevoked returns revoked_versions from the manifest being
// replaced, so regeneration never silently drops a revocation (1.7.0).
function readExistingRevoked(outPath) {
  try {
    const parsed = JSON.parse(fs.readFileSync(outPath, "utf8"));
    if (!Array.isArray(parsed.revoked_versions)) return [];
    return parsed.revoked_versions.filter((v) => typeof v === "string" && SEMVER_RE.test(v));
  } catch {
    return [];
  }
}

function parseRevoked(value, label) {
  const versions = String(value)
    .split(",")
    .map((v) => v.trim())
    .filter(Boolean);
  if (versions.length === 0) throw new Error(`${label} must list at least one X.Y.Z version`);
  for (const v of versions) validateVersion(v, label);
  return [...new Set(versions)];
}

function buildManifest({ version, date, exePath, zipPath, cliPath, revoked }) {
  const exeBase = "Diagnorium.exe";
  const zipBase = `Diagnorium-${version}-win-x64.zip`;
  const cliBase = `diagnorium-cli-${version}-win-x64.exe`;

  const exe = artifactInfo({ label: "exe", file: exePath, expectedBase: exeBase });
  const zip = artifactInfo({ label: "zip", file: zipPath, expectedBase: zipBase });
  const cli = artifactInfo({ label: "cli", file: cliPath, expectedBase: cliBase });

  return {
    schema_version: SCHEMA_VERSION,
    version,
    release_date: date,
    channel: "stable",
    status: "active",
    min_os_build: MIN_OS_BUILD,
    architecture: "amd64",
    download_page: `${DOWNLOAD_BASE}/`,
    notes_url: `${GITHUB_REPO}/releases/tag/v${version}`,
    artifacts: {
      exe: {
        url: `${DOWNLOAD_BASE}/${exeBase}`,
        size: exe.size,
        sha256: exe.sha256,
      },
      zip: {
        url: `${DOWNLOAD_BASE}/${zipBase}`,
        size: zip.size,
        sha256: zip.sha256,
      },
      cli: {
        url: `${GITHUB_REPO}/releases/download/v${version}/${cliBase}`,
        size: cli.size,
        sha256: cli.sha256,
      },
    },
    revoked_versions: [...new Set(revoked)].filter((v) => v !== version).sort(),
  };
}

function main(argv) {
  const opts = parseArgs(argv);
  if (opts.help) {
    process.stdout.write(USAGE);
    return 0;
  }

  const version = validateVersion(
    opts.version ?? detectVersion(),
    opts.version === undefined ? "detected source version" : "--version",
  );
  const date = validateDate(opts.date ?? todayISODate(), "--date");

  const dist = opts.dist ? path.resolve(opts.dist) : DEFAULT_DIST;
  const needsDist = !opts.exe || !opts.zip || !opts.cli;
  if (needsDist) {
    let stat;
    try {
      stat = fs.statSync(dist);
    } catch (err) {
      if (err && err.code === "ENOENT") {
        throw new Error(`artifact directory not found: ${dist}`);
      }
      throw new Error(`cannot read artifact directory ${dist}: ${err.message}`);
    }
    if (!stat.isDirectory()) {
      throw new Error(`artifact path is not a directory: ${dist}`);
    }
  }

  const exePath = opts.exe ? path.resolve(opts.exe) : path.join(dist, "Diagnorium.exe");
  const zipPath = opts.zip
    ? path.resolve(opts.zip)
    : path.join(dist, `Diagnorium-${version}-win-x64.zip`);
  const cliPath = opts.cli
    ? path.resolve(opts.cli)
    : path.join(dist, `diagnorium-cli-${version}-win-x64.exe`);
  const out = opts.out ? path.resolve(opts.out) : DEFAULT_OUT;
  const revoked = opts.revoked !== undefined
    ? parseRevoked(opts.revoked, "--revoked")
    : readExistingRevoked(out);
  if (revoked.includes(version)) {
    throw new Error(`current version ${version} cannot be listed as revoked`);
  }

  const manifest = buildManifest({ version, date, exePath, zipPath, cliPath, revoked });
  const text = `${JSON.stringify(manifest, null, 2)}\n`;

  const tmp = `${out}.tmp-${process.pid}`;
  try {
    fs.mkdirSync(path.dirname(out), { recursive: true });
    fs.writeFileSync(tmp, text, { encoding: "utf8", mode: 0o644 });
    fs.renameSync(tmp, out);
  } catch (err) {
    try {
      fs.rmSync(tmp, { force: true });
    } catch {
      // Best-effort cleanup of the temporary file.
    }
    throw new Error(`cannot write ${out}: ${err.message}`);
  }

  process.stdout.write(`update-manifest: wrote ${out} (version ${version})\n`);
  return 0;
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  try {
    process.exitCode = main(process.argv.slice(2));
  } catch (err) {
    process.stderr.write(`update-manifest: ${err.message}\n`);
    process.exitCode = 1;
  }
}
