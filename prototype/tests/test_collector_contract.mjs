import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const here = path.dirname(fileURLToPath(import.meta.url));
const root = path.resolve(here, "..", "..");
const ps = fs.readFileSync(path.join(root, "prototype", "agent", "diagnose-windows.ps1"), "utf8");
const demo = JSON.parse(fs.readFileSync(path.join(root, "landing", "diagnorium", "demo.json"), "utf8"));
const schema = JSON.parse(fs.readFileSync(path.join(root, "prototype", "schema", "diagnostic-report.schema.json"), "utf8"));

assert.equal(demo.schema_version, "0.2");
assert.equal(schema.properties.schema_version.const, "0.2");
assert.equal(demo.diagnostics.module_results.length, 15);
assert.equal(new Set(demo.diagnostics.module_results.map((m) => m.id)).size, 15);
assert.ok(demo.diagnostics.module_results.every((m) => typeof m.ok === "boolean"));

for (const name of ["gpus", "volumes", "disks", "drivers", "antivirus", "cleanup"]) {
  assert.match(ps, new RegExp(`^\\s*\\$data\\.${name} = @\\(Invoke-Module`, "m"), `${name} must be explicitly wrapped as array`);
}
assert.match(ps, /Add-Partial/);
assert.match(ps, /ValidateRange\(1, 30\)/);
assert.match(ps, /IncludeCleanupSizes/);
assert.match(ps, /\[switch\]\$Force/);
assert.match(ps, /deadlineUtc/);
assert.match(ps, /Get-DirStats/);
assert.match(ps, /MaxFiles/);
assert.match(ps, /TimeoutMs/);
assert.match(ps, /truncated/);
assert.match(ps, /Microsoft-Windows-WER-SystemErrorReporting/);
assert.match(ps, /Application Hang/);
assert.match(ps, /Microsoft-Windows-WHEA-Logger/);
assert.match(ps, /Microsoft-Windows-WindowsUpdateClient/);
assert.doesNotMatch(ps, /\[System\.IO\.File\]::Replace\(\$tmpPath, \$OutputPath, \$null\)/);
assert.match(ps, /\.bak-'/);
assert.match(ps, /\$os\.SystemDrive/);
assert.match(ps, /system_drive/);
assert.match(ps, /\[System\.IO\.File\]::Replace/);

// Privacy: full commands/locations/messages/labels and external stress fields must not be emitted.
assert.doesNotMatch(ps, /command\s*=\s*\[string\]\$_\.Command/);
assert.doesNotMatch(ps, /\blocation\s*=\s*\$loc/);
assert.doesNotMatch(ps, /\bmessage\s*=\s*Get-ShortText/);
assert.doesNotMatch(ps, /VolumeName/);
assert.doesNotMatch(ps, /stress_test/);
assert.doesNotMatch(ps, /DISM \/Online/);

// Hardcoded HP / memory part numbers must not remain in the generic analyzer.
const analyzer = fs.readFileSync(path.join(root, "landing", "diagnorium", "assets", "analyzer.js"), "utf8");
assert.doesNotMatch(analyzer, /DDR4-2400|DEXP|Flex Mode|сайта HP|HP\/Intel/);
assert.match(analyzer, /coverage\.level|level: coverageLevel/);

console.log("collector contract regression: OK");
