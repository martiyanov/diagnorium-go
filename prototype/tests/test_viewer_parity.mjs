import assert from "node:assert/strict";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { analyze, RULES_VERSION } from "../../landing/diagnorium/assets/analyzer.js";

const here = path.dirname(fileURLToPath(import.meta.url));
const demo = JSON.parse(fs.readFileSync(path.join(here, "..", "examples", "demo-laptop.json"), "utf8"));
const result = analyze(demo);
const ids = result.findings.map((f) => f.id);
const expected = [
  "bugchecks", "update_failures", "memory_pressure", "app_hangs", "pagefile_on_hdd",
  "livekernel_dumps", "old_gpu_drivers", "old_bios",
];
assert.deepEqual(ids, expected);
assert.equal(RULES_VERSION, "0.2.1");
assert.equal(result.omarchyOffer, false);
assert.equal(result.coverage.level, "good");
assert.equal(result.coverage.ok, 15);
assert.equal(result.findings.filter((f) => f.severity === "high").length, 1);
assert.deepEqual(result.upgrades.map((u) => u.id), ["manual_ram_check", "manual_disk_cleanup", "manual_driver_check"]);
assert.ok(result.positives.some((p) => p.includes("SSD")));
assert.ok(result.limits.some((p) => p.includes("Температуру под нагрузкой")));
assert.ok(!JSON.stringify(result).includes("HP"));
assert.ok(!JSON.stringify(result).includes("DDR4-2400"));

// Balance wheel: a qualitative index over the same evidence, never a score.
assert.equal(result.balance.items.length, 6);
assert.equal(result.balance.top, "stability");
assert.deepEqual(result.balance.items.map((item) => [item.id, item.status]), [
  ["cpu", "ok"], ["memory", "warn"], ["disk", "warn"], ["space", "warn"], ["startup", "ok"], ["stability", "alert"],
]);
assert.deepEqual(result.balance.counts, { alert: 1, warn: 3, ok: 2, unknown: 0 });
assert.equal(result.balance.items.find((item) => item.id === "stability").findingId, "bugchecks");
assert.deepEqual(Object.fromEntries(result.balance.items.map((item) => [item.id, item.level])), { cpu: 1, memory: 3, disk: 3, space: 2, startup: 1, stability: 4 }, "balance priority levels");
assert.match(result.balance.items.find((item) => item.id === "cpu").hint, /мощность процессора не измерялась/);
assert.ok(!JSON.stringify(result.balance).includes("слаб"), "wheel must not call a CPU weak from a load snapshot");
assert.ok(!JSON.stringify(result.balance).match(/\d+\s*\/\s*100|балл/i), "wheel must not invent a score");

const hotCpu = structuredClone(demo);
hotCpu.cpu.load_percent = 97;
const hotBalance = analyze(hotCpu).balance;
assert.equal(hotBalance.items.find((item) => item.id === "cpu").status, "warn");
assert.match(hotBalance.items.find((item) => item.id === "cpu").hint, /рабочая нагрузка/);
assert.match(hotBalance.items.find((item) => item.id === "cpu").value, /97%/);

// Windows 10 is out of consumer support and 4 GB of RAM is low: offer Omarchy first.
const win10low = structuredClone(demo);
win10low.os = { ...demo.os, caption: "Windows 10 Home Single Language", version: "10.0.19045", build: "19045" };
win10low.memory = { ...demo.memory, total_mb: 3460.2578125, available_mb: 666.56640625, load_percent: 80.7 };
const offered = analyze(win10low);
assert.equal(offered.omarchyOffer, true);
assert.ok(offered.limits.some((p) => p.includes("Omarchy")));

// Enough RAM, an LTSC edition or a pre-support-end snapshot must not trigger it.
const win10enough = structuredClone(win10low);
win10enough.memory = { ...win10low.memory, total_mb: 16384, available_mb: 12288, load_percent: 25 };
assert.equal(analyze(win10enough).omarchyOffer, false);
const ltsc = structuredClone(win10low);
ltsc.os.caption = "Windows 10 Enterprise LTSC 2021";
assert.equal(analyze(ltsc).omarchyOffer, false);
const beforeEnd = structuredClone(win10low);
beforeEnd.collected_at_utc = "2025-01-01T00:00:00Z";
assert.equal(analyze(beforeEnd).omarchyOffer, false);

// Missing fields must not throw, but must not become a reassuring verdict either.
const tiny = { schema_version: "0.1", diagnostics: {}, collected_at_utc: "2026-12-17T09:00:00Z" };
const minimal = analyze(tiny);
assert.match(minimal.verdict, /Недостаточно данных/);
assert.equal(minimal.coverage.level, "insufficient");
assert.ok(minimal.balance.items.every((item) => item.status === "unknown"));
assert.equal(minimal.balance.top, null);
assert.equal(minimal.balance.counts.unknown, 6);

// A one-element disk object must be normalized, not dropped.
const single = analyze({
  schema_version: "0.2", os: { system_drive: "C:" },
  disks: { friendly_name: "only", health_status: "Warning", operational_status: "OK", read_errors_uncorrected: 5 },
});
assert.ok(single.findings.some((f) => f.id === "disk_health"));
assert.ok(single.limits.some((x) => /ключевых проверок/i.test(x)));

// Non-numeric strings/arrays are not zeroes.
const invalidNumber = analyze({ schema_version: "0.2", volumes: { drive_letter: "C:", free_gb: "", free_percent: [] } });
assert.ok(!invalidNumber.findings.some((f) => f.id === "low_disk_space"));

console.log("viewer analyzer 0.2 regression: OK (" + ids.length + " findings)");
