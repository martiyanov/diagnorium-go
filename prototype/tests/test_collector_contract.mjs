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

// 1.8.0 extends the strict 0.2 contract without breaking old reports:
// battery.health is a valid 16th module id, and the optional battery section
// is allowed by the strict schema (additionalProperties: false everywhere).
const moduleResults = schema.properties.diagnostics.properties.module_results;
const moduleIds = moduleResults.items.properties.id.enum;
assert.equal(schema.additionalProperties, false, "root schema must stay strict");
assert.ok(moduleIds.includes("cleanup.sizes"), "cleanup.sizes id missing from the schema");
assert.ok(moduleIds.includes("battery.health"), "schema must allow the battery.health module id");
assert.ok(moduleIds.includes("storage.health"), "the original 15 ids must stay valid");
assert.equal(moduleResults.minItems, 15, "old 15-module reports must stay valid");
assert.equal(moduleResults.maxItems, 16, "new reports with battery.health must validate");
assert.ok(!schema.required.includes("battery"), "battery must stay optional for old reports");
const batterySchema = schema.properties.battery;
assert.ok(batterySchema, "schema must allow the optional battery field");
assert.equal(batterySchema.type, "object");
assert.equal(batterySchema.additionalProperties, false, "battery section must stay strict");
assert.deepEqual(batterySchema.required, ["present"]);
for (const field of [
  "present", "data_unavailable", "count", "design_wh", "full_charge_wh", "remaining_wh",
  "capacity_retention_percent", "wear_percent", "charge_percent", "cycle_count",
  "power_online", "charging", "discharging", "discharge_rate_w", "runtime_now_minutes",
  "runtime_full_charge_minutes", "runtime_new_battery_minutes", "runtime_source",
]) {
  assert.ok(field in batterySchema.properties, `battery.${field} is missing from the schema`);
}
assert.deepEqual(batterySchema.properties.runtime_source.enum, ["windows", "calculated"]);
assert.equal(batterySchema.properties.data_unavailable.type, "boolean");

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
