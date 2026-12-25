/*
 * Diagnorium — client-side diagnostic rules (report schema 0.2).
 * Pure JS, no network calls. Data stays in the browser.
 *
 * Design rules:
 *  - only finite numbers are measurements; strings/arrays are not coerced;
 *  - null / missing / failed collection never becomes "zero" or "healthy";
 *  - a general reassuring verdict needs successful coverage of key modules;
 *  - every recommendation is vendor-neutral and does not invent hardware;
 *  - no external stress-test value is trusted as an automatic result.
 */
export const RULES_VERSION = "0.2.1";

export const EXPECTED_MODULES = [
  "system.model", "bios.summary", "os.summary", "cpu.summary", "memory.usage",
  "gpu.summary", "volumes.summary", "storage.health", "startup.inventory",
  "processes.snapshot", "events.summary", "drivers.display_net",
  "security.antivirus", "thermal.acpi", "cleanup.sizes",
];
export const REQUIRED_COVERAGE = [
  "os.summary", "memory.usage", "volumes.summary", "storage.health", "events.summary",
];
export const SEVERITY_LABEL = {
  high: "High priority",
  medium: "Medium priority",
  low: "Low priority",
  info: "For information",
};
const RANK = { high: 0, medium: 1, low: 2, info: 3 };

const isObject = (v) => v !== null && typeof v === "object" && !Array.isArray(v);
const obj = (v) => (isObject(v) ? v : {});
/*
 * A legacy collector returned a one-item collection as a single object.
 * Accept that older shape instead of silently dropping the only disk or volume.
 * Anything else (null, primitive, malformed array row) is ignored.
 */
const rows = (v) => {
  if (Array.isArray(v)) return v.filter(isObject);
  if (isObject(v)) return [v];
  return [];
};
const of = (v) => rows(v)[0] || {};
const num = (v) => (typeof v === "number" && Number.isFinite(v) ? v : null);
const text = (v) => (typeof v === "string" ? v : "");
const fmt = (v, digits = 0) => {
  const n = num(v);
  if (n === null) return "—";
  return n.toLocaleString("en-US", { minimumFractionDigits: digits, maximumFractionDigits: digits });
};
const dt = (v) => {
  if (typeof v !== "string" || !v) return null;
  const d = new Date(v);
  return Number.isNaN(d.getTime()) ? null : d;
};
const dshort = (v) => {
  const d = dt(v);
  if (!d) return "—";
  return d.toLocaleDateString("en-US", { timeZone: "Europe/Moscow", day: "numeric", month: "short", year: "numeric" });
};
const ageYears = (v, ref) => {
  const d = dt(v);
  if (!d || !ref) return null;
  return (ref.getTime() - d.getTime()) / (86400000 * 365.2425);
};
const normDrive = (v) => {
  const s = text(v).trim().toUpperCase();
  const m = s.match(/^([A-Z]):?$/);
  return m ? `${m[1]}:` : null;
};
const volByLetter = (volumes, letter) => volumes.find((v) => normDrive(v.drive_letter) === normDrive(letter)) || null;
const moduleStatus = (m) => {
  if (typeof m.status === "string" && m.status) return m.status;
  if (typeof m.ok !== "boolean") return "invalid";
  return m.ok ? "ok" : "error";
};
const isOkModule = (m) => m.ok === true && moduleStatus(m) === "ok";

function label(f) {
  return { ...f, severity_label: SEVERITY_LABEL[f.severity] || f.severity };
}

/*
 * The balance wheel is a navigation layer over the same evidence as the
 * findings. It is deliberately qualitative: sectors are equal, there is no
 * score, and a CPU load snapshot never becomes a verdict on CPU power.
 */
function buildBalance(data, findings, okIds) {
  const cpu = obj(data.cpu);
  const mem = obj(data.memory);
  const os = obj(data.os);
  const startup = obj(data.startup);
  const events = obj(data.events);
  const sysDrive = normDrive(os.system_drive) || "C:";
  const sysVol = volByLetter(rows(data.volumes), sysDrive);
  const sysMedia = text(sysVol && sysVol.media_type);
  const mediaLc = sysMedia.toLowerCase();
  const byId = new Map(findings.map((f) => [f.id, f]));
  const sev = (id) => (byId.get(id) || {}).severity || null;
  const modOk = (id) => okIds.has(id);
  const items = [];

  const cpuLoad = num(cpu.load_percent);
  if (!modOk("cpu.summary") || cpuLoad === null) {
    items.push({ id: "cpu", label: "Processor", value: "—", hint: "load was not measured", status: "unknown" });
  } else if (cpuLoad >= 90) {
    items.push({
      id: "cpu", label: "Processor", value: `load ${fmt(cpuLoad)}%`,
      hint: "at check time; this may be workload, not a verdict on CPU power",
      status: "warn",
    });
  } else {
    items.push({
      id: "cpu", label: "Processor", value: `load ${fmt(cpuLoad)}%`,
      hint: "at check time; CPU power was not measured",
      status: "ok",
    });
  }

  const totalMb = num(mem.total_mb);
  const availMb = num(mem.available_mb);
  let memLoad = num(mem.load_percent);
  if (memLoad === null && totalMb !== null && totalMb > 0 && availMb !== null) {
    memLoad = Math.round((1 - availMb / totalMb) * 1000) / 10;
  }
  if (!modOk("memory.usage") || totalMb === null || availMb === null || memLoad === null) {
    items.push({ id: "memory", label: "Memory", value: "—", hint: "memory load was not measured", status: "unknown" });
  } else {
    const f = sev("memory_pressure");
    items.push({
      id: "memory", label: "Memory", value: `used ${fmt(memLoad, 1)}%`,
      hint: `available ${fmt(availMb / 1024, 1)} GB of ${fmt(totalMb / 1024, 1)} GB`,
      status: f === "high" ? "alert" : f ? "warn" : "ok",
      findingId: f ? "memory_pressure" : null,
    });
  }

  const diskHealth = sev("disk_health");
  const pagefileHdd = sev("pagefile_on_hdd");
  let disk = { id: "disk", label: "Disk", value: "—", hint: "media type not determined", status: "unknown", findingId: null };
  if (diskHealth) {
    disk = {
      ...disk,
      value: sysMedia ? `system ${sysMedia}` : "drive problem reported",
      hint: "HealthStatus or errors are in the finding",
      status: "alert",
      findingId: "disk_health",
    };
  } else if (pagefileHdd) {
    disk = {
      ...disk,
      value: `system ${sysMedia || "disk"}`,
      hint: "the pagefile is on an HDD",
      status: "warn",
      findingId: "pagefile_on_hdd",
    };
  } else if (!modOk("storage.health") || !sysVol) {
    disk = { ...disk, value: sysMedia ? `system ${sysMedia}` : "—", hint: "drive health was not checked" };
  } else if (/hdd|hard/i.test(mediaLc)) {
    disk = { ...disk, value: `system ${sysMedia}`, hint: "HDD is slower than SSD; speed was not measured", status: "warn" };
  } else if (/ssd|solid/i.test(mediaLc)) {
    disk = { ...disk, value: `system ${sysMedia}`, hint: "media type reported by Windows; speed was not measured", status: "ok" };
  } else if (sysMedia) {
    disk = { ...disk, value: `system ${sysMedia}`, hint: "media type not determined" };
  }
  items.push(disk);

  const freePct = num(sysVol && sysVol.free_percent);
  const freeGb = num(sysVol && sysVol.free_gb);
  if (!modOk("volumes.summary") || !sysVol || freePct === null) {
    items.push({
      id: "space", label: "Space",
      value: freeGb !== null ? `free ${fmt(freeGb, 1)} GB` : "—",
      hint: "free space on the system drive was not assessed",
      status: "unknown",
    });
  } else {
    const low = sev("low_disk_space");
    items.push({
      id: "space", label: "Space", value: `free ${fmt(freePct, 1)}%`,
      hint: `${sysDrive}${freeGb !== null ? ` · ${fmt(freeGb, 1)} GB` : ""}`,
      status: low ? "alert" : freePct < 25 ? "warn" : "ok",
      findingId: low ? "low_disk_space" : null,
    });
  }

  const startupCount = num(startup.count);
  if (!modOk("startup.inventory") || startupCount === null) {
    items.push({ id: "startup", label: "Startup", value: "—", hint: "startup was not checked", status: "unknown" });
  } else {
    items.push({
      id: "startup", label: "Startup",
      value: `${fmt(startupCount)} ${startupCount === 1 ? "entry" : "entries"}`,
      hint: "Win32_StartupCommand is a partial list",
      status: sev("many_startup") ? "warn" : "ok",
      findingId: sev("many_startup") ? "many_startup" : null,
    });
  }

  const bugN = rows(events.bugchecks).length;
  const wheaN = rows(events.whea).length;
  const hangsN = rows(events.app_hangs).length;
  const unexpN = num(events.unexpected_shutdown_count);
  const days = num(events.window_days);
  if (!modOk("events.summary")) {
    items.push({ id: "stability", label: "Stability", value: "—", hint: "the event log was not checked", status: "unknown" });
  } else {
    let status = "ok";
    let value = "no crashes seen";
    let findingId = null;
    const bits = [];
    if (days !== null) bits.push(`over ${fmt(days)} days`);
    if (bugN) {
      status = "alert"; value = `bugcheck: ${fmt(bugN)}`; findingId = "bugchecks";
      if (wheaN) bits.push(`WHEA: ${fmt(wheaN)}`);
      if (hangsN) bits.push(`hangs: ${fmt(hangsN)}`);
      if (unexpN !== null) bits.push(`restarts: ${fmt(unexpN)}`);
    } else if (wheaN) {
      status = "warn"; value = `WHEA: ${fmt(wheaN)}`; findingId = "whea";
      if (hangsN) bits.push(`hangs: ${fmt(hangsN)}`);
      if (unexpN !== null) bits.push(`restarts: ${fmt(unexpN)}`);
    } else if (unexpN !== null && unexpN >= 2) {
      status = "warn"; value = `restarts: ${fmt(unexpN)}`; findingId = "unexpected_shutdowns";
      if (hangsN) bits.push(`hangs: ${fmt(hangsN)}`);
    } else if (hangsN >= 2) {
      status = "warn"; value = `hangs: ${fmt(hangsN)}`; findingId = "app_hangs";
    } else if (days !== null) {
      bits.push("no crashes seen");
    }
    if (!bits.length) bits.push("no crashes seen");
    items.push({ id: "stability", label: "Stability", value, hint: bits.join(" · "), status, findingId });
  }

  const itemById = new Map(items.map((item) => [item.id, item]));
  const sectorByFinding = {
    memory_pressure: "memory", disk_health: "disk", pagefile_on_hdd: "disk",
    low_disk_space: "space", many_startup: "startup", bugchecks: "stability",
    whea: "stability", unexpected_shutdowns: "stability", app_hangs: "stability",
  };
  for (const item of items) {
    let level = 0;
    if (item.status === "ok") level = 1;
    else if (item.status === "alert") level = 4;
    else if (item.status === "warn") {
      const f = item.findingId ? byId.get(item.findingId) : null;
      level = f && f.severity === "medium" ? 3 : 2;
    }
    item.level = level;
  }
  // The constraint (longest column) is the top priority; ties keep the
  // existing sector order. A level is a priority-of-attention step (0-4),
  // never a score of hardware power or a diagnosis.
  const candidates = items
    .filter((item) => item.status === "alert" || item.status === "warn")
    .sort((a, b) => b.level - a.level);
  const top = candidates.length ? candidates[0].id : null;
  const counts = { alert: 0, warn: 0, ok: 0, unknown: 0 };
  for (const item of items) counts[item.status] += 1;
  return { items, top, counts };
}

export function analyze(data) {
  data = obj(data);
  const findings = [];
  const positives = [];
  const limits = [];
  const upgrades = [];
  const ref = dt(data.collected_at_utc) || new Date();
  const os = obj(data.os);
  const mem = obj(data.memory);
  const diagnostics = obj(data.diagnostics);
  const events = obj(data.events);
  const thermal = obj(data.thermal);
  const volumes = rows(data.volumes);
  const disks = rows(data.disks);
  const modules = rows(diagnostics.module_results);

  let sysDrive = normDrive(os.system_drive);
  if (!sysDrive) {
    sysDrive = "C:";
    limits.push("The report has no system-drive field; drive C: was used by default for the free-space check.");
  }
  const systemVol = volByLetter(volumes, sysDrive);

  // Coverage: a clean verdict is allowed only when the key checks succeeded.
  const presentIds = new Set(modules.map((m) => text(m.id)));
  const okIds = new Set(modules.filter(isOkModule).map((m) => text(m.id)));
  const invalidOk = [];
  const memTotal = num(mem.total_mb), memAvail = num(mem.available_mb), memLoad = num(mem.load_percent);
  if (okIds.has("os.summary") && (!normDrive(os.system_drive) || !text(os.caption))) invalidOk.push("os.summary");
  if (okIds.has("memory.usage") && (memTotal === null || memTotal <= 0 || memAvail === null || memAvail < 0 || memAvail > memTotal || (memLoad !== null && (memLoad < 0 || memLoad > 100)))) invalidOk.push("memory.usage");
  const usableVolumes = volumes.filter((v) => normDrive(v.drive_letter) && num(v.size_gb) !== null && num(v.size_gb) > 0 && num(v.free_gb) !== null && num(v.free_gb) >= 0 && (num(v.free_percent) === null || (num(v.free_percent) >= 0 && num(v.free_percent) <= 100)));
  if (okIds.has("volumes.summary") && (!usableVolumes.length || !usableVolumes.some((v) => normDrive(v.drive_letter) === sysDrive))) invalidOk.push("volumes.summary");
  if (okIds.has("storage.health") && !disks.some((d) => text(d.friendly_name) && text(d.health_status) && text(d.operational_status) && num(d.size_gb) !== null && num(d.size_gb) > 0)) invalidOk.push("storage.health");
  if (okIds.has("events.summary") && (!num(events.window_days) || !Array.isArray(events.bugchecks) || !Array.isArray(events.whea) || !Array.isArray(events.app_hangs) || !Array.isArray(events.update_failures) || !Array.isArray(events.system_error_groups))) invalidOk.push("events.summary");
  for (const id of invalidOk) okIds.delete(id);
  const missingCritical = REQUIRED_COVERAGE.filter((id) => !okIds.has(id));
  const missingExpected = EXPECTED_MODULES.filter((id) => !presentIds.has(id));
  const partialCount = modules.filter((m) => moduleStatus(m) === "partial").length;
  const failedCount = modules.filter((m) => moduleStatus(m) === "error" || moduleStatus(m) === "timeout" || moduleStatus(m) === "invalid").length;
  const skippedCount = modules.filter((m) => moduleStatus(m) === "skipped").length;
  let coverageLevel;
  if (okIds.size === 0) coverageLevel = "insufficient";
  else if (missingCritical.length) coverageLevel = "partial";
  else if (partialCount || failedCount || skippedCount || missingExpected.length) coverageLevel = "good_with_gaps";
  else coverageLevel = "good";
  const coverageSufficient = missingCritical.length === 0 && okIds.size > 0;
  const coverage = {
    level: coverageLevel, expected: EXPECTED_MODULES.length, present: presentIds.size,
    ok: okIds.size, partial: partialCount, failed: failedCount, skipped: skippedCount,
    missing_critical: missingCritical, missing_expected: missingExpected,
  };

  if (!modules.length) {
    limits.push("The report contains no module results: no key checks ran, so an overall assessment is impossible.");
  } else if (missingExpected.length) {
    limits.push("The report has no data for these modules: " + missingExpected.map((id) => id).join(", ") + ". This is a gap in checks, not a normal result.");
  }
  if (missingCritical.length && presentIds.size) {
    limits.push("A general assessment is missing successful results for these key checks: " + missingCritical.join(", ") + ". The report does not confirm the absence of problems.");
  }
  if (partialCount) limits.push(`Some modules returned incomplete data: ${partialCount}. See the module list for details.`);
  if (invalidOk.length) limits.push("Modules reported “ok”, but key fields are missing or have the wrong type: " + invalidOk.join(", ") + ". These checks are counted as incomplete.");

  // Disk assessment first: any confirmed/possible disk problem gates write-heavy advice.
  const diskBad = [];
  const diskUnknown = [];
  const diskNotes = [];
  for (const d of disks) {
    const name = text(d.friendly_name) || text(d.name) || "disk";
    const health = text(d.health_status).trim();
    const healthLc = health.toLowerCase();
    const op = text(d.operational_status).trim();
    const opLc = op.toLowerCase();
    const readU = num(d.read_errors_uncorrected);
    const writeU = num(d.write_errors_uncorrected);
    const readT = num(d.read_errors_total);
    const writeT = num(d.write_errors_total);
    const reasons = [];
    if (health && !["healthy", "ok"].includes(healthLc) && !["unknown", "unknown failure"].includes(healthLc)) reasons.push(`HealthStatus=${health}`);
    if (/(warning|unhealthy|degraded|pred fail|predfail|lost communication|no contact|stressed|error)/i.test(op)) reasons.push(`OperationalStatus=${op || "—"}`);
    if (readU !== null && readU > 0) reasons.push(`uncorrected read errors: ${fmt(readU)}`);
    if (writeU !== null && writeU > 0) reasons.push(`uncorrected write errors: ${fmt(writeU)}`);
    if (reasons.length) {
      diskBad.push({ d, name, reasons, readU, writeU, readT, writeT, health, op });
    } else if (healthLc === "unknown" || !health || opLc === "unknown" || !op) {
      diskUnknown.push({ name, health: health || "no data", op: op || "no data" });
    }
    if (readT !== null && readT > 0) diskNotes.push(`${name}: total read errors — ${fmt(readT)} (a cumulative counter, not proof of a current failure).`);
    if (writeT !== null && writeT > 0) diskNotes.push(`${name}: total write errors — ${fmt(writeT)} (cumulative counter).`);
    if (num(d.smart_counters_available) !== null && !d.smart_counters_available) {
      // handled below as a limitation
    }
  }
  const diskRisk = diskBad.length > 0;
  if (diskBad.length) {
    const evidence = diskBad.slice(0, 5).map(({ d, name, reasons, readU, writeU, readT, writeT, health, op }) => {
      const bits = [`${name}: HealthStatus=${health || "no data"}, OperationalStatus=${op || "no data"}.`];
      if (readU !== null) bits.push(`Uncorrected read errors: ${fmt(readU)}.`);
      if (writeU !== null) bits.push(`Uncorrected write errors: ${fmt(writeU)}.`);
      if (readT !== null) bits.push(`Total read errors: ${fmt(readT)}.`);
      if (writeT !== null) bits.push(`Total write errors: ${fmt(writeT)}.`);
      bits.push("Reasons: " + reasons.join("; ") + ".");
      return bits.join(" ");
    });
    findings.push(label({
      id: "disk_health", severity: "high",
      title: "Signs of a storage-device problem",
      summary: "Windows Storage returned an abnormal status, or available counters report errors. This is a reason to protect your data first.",
      evidence,
      recommendation: "Back up important files to a separate drive and check the storage device first. Do not run system repair, move the page file or perform other write-heavy operations until the data-loss risk is assessed.",
      confidence: "High for the reported counters; Healthy does not mean a passed SMART test, and cumulative counters do not prove a current failure.",
    }));
  }
  for (const d of diskUnknown.slice(0, 5)) {
    limits.push(`Storage device “${d.name}” was not assessed: HealthStatus=${d.health}, OperationalStatus=${d.op}. This is neither a confirmed failure nor confirmed health.`);
  }
  const smartMissing = disks.filter((d) => typeof d.smart_counters_available === "boolean" && !d.smart_counters_available).length;
  if (smartMissing) limits.push(`SMART counters are unavailable for ${smartMissing} drive(s). Windows Storage status is not a substitute for a SMART test.`);
  for (const n of diskNotes.slice(0, 6)) limits.push(n);
  if (disks.some((d) => text(d.health_status).toLowerCase() === "healthy") && !diskBad.length) {
    limits.push("Windows Storage reports HealthStatus=Healthy. It is an administrative status, not a passed SMART test, and it does not guarantee the absence of errors.");
  }

  // Memory: a single snapshot can show pressure, but not prove a permanent root cause.
  const totalMb = num(mem.total_mb);
  const availMb = num(mem.available_mb);
  let load = num(mem.load_percent);
  if (load === null && totalMb !== null && totalMb > 0 && availMb !== null) load = Math.round((1 - availMb / totalMb) * 1000) / 10;
  const pagesOut = num(mem.pages_output_per_sec);
  const pagesIn = num(mem.pages_input_per_sec);
  const pageFaults = num(mem.page_faults_per_sec);
  const memoryPressure = (load !== null && load >= 80) || (totalMb !== null && totalMb > 0 && availMb !== null && availMb / totalMb <= 0.1);
  const winCaption = text(os.caption);
  const isUnsupportedWindows10 = /\bWindows\s*10\b/i.test(winCaption)
    && !/\b(?:LTSC|LTSB)\b/i.test(winCaption)
    && ref.getTime() >= Date.UTC(2025, 9, 14);
  const omarchyOffer = isUnsupportedWindows10
    && (memoryPressure || (totalMb !== null && totalMb <= 4608));
  if (memoryPressure) {
    const evidence = [];
    if (totalMb !== null && availMb !== null && load !== null) evidence.push(`Total ${fmt(totalMb)} MB, free ${fmt(availMb)} MB, ${fmt(load, 1)}% used.`);
    else if (load !== null) evidence.push(`Memory load from the counter: ${fmt(load, 1)}%.`);
    if (availMb !== null && totalMb !== null && totalMb > 0) evidence.push(`Free memory share: ${fmt((availMb / totalMb) * 100, 1)}%.`);
    if (pagesOut !== null) {
      if (pagesOut > 0) evidence.push(`Pagefile writes: ${fmt(pagesOut)} pages/s. This may add disk load, but it does not prove the cause.`);
      else evidence.push("No active pagefile writes were observed at the moment of the snapshot.");
    }
    if (pagesIn !== null) evidence.push(`Pagefile reads: ${fmt(pagesIn)} pages/s.`);
    if (pageFaults !== null) evidence.push(`Page faults: ${fmt(pageFaults)}/s (including soft faults).`);
    const procs = rows(obj(data.processes).top_memory);
    const parts = [];
    for (const p of procs.slice(0, 4)) {
      const ws = num(p.ws_mb);
      if (p.name && ws !== null) parts.push(`${p.name} — ${fmt(ws)} MB`);
    }
    if (parts.length) evidence.push("Largest processes at the moment of the snapshot: " + parts.join("; ") + ".");
    findings.push(label({
      id: "memory_pressure", severity: load !== null && load >= 90 ? "high" : "medium",
      title: "Memory was almost full at the time of this snapshot",
      summary: "Little memory was free and/or the system was actively using the page file. This can affect responsiveness. One snapshot does not prove a lasting cause.",
      evidence,
      recommendation: "Close extra tabs and programs and observe again. Consider adding memory only after checking the exact model, slot count and module compatibility; there is no universal purchase recommendation here.",
      confidence: "Medium: one snapshot of the state. Proving a cause requires repeated measurements and workload.",
    }));
  } else if (totalMb !== null && availMb !== null) {
    const pct = load !== null ? load : (totalMb > 0 ? (1 - availMb / totalMb) * 100 : null);
    positives.push(`At the moment of the check memory was not exhausted: ${fmt(availMb)} MB free of ${fmt(totalMb)} MB${pct !== null ? ` (${fmt(pct, 1)}% used)` : ""}.`);
  }

  for (const pf of rows(mem.pagefiles)) {
    const path = text(pf.name);
    const m = path.match(/^([A-Za-z]):/);
    const vol = m ? volByLetter(volumes, m[1]) : null;
    const media = text(vol && vol.media_type).toLowerCase();
    if (vol && /hdd|hard/i.test(media)) {
      const evidence = [
        `Page file: ${path}${num(pf.allocated_mb) !== null ? `, allocated ${fmt(num(pf.allocated_mb))} MB.` : "."}`,
        `Drive ${normDrive(vol.drive_letter) || "?"} is identified as HDD.`,
      ];
      if (pagesOut !== null && pagesOut > 0) evidence.push(`At the time of the check: pagefile writes ${fmt(pagesOut)} pages/s.`);
      const sysIsSsd = systemVol && /ssd|solid/i.test(text(systemVol.media_type));
      const rec = diskRisk
        ? "Back up your data and assess the drive first. Do not change pagefile settings before that."
        : (sysIsSsd && num(systemVol.free_gb) !== null && num(systemVol.free_gb) >= 20
          ? `After a backup, you can consider moving the page file to the system SSD ${sysDrive}. First check crash-dump requirements and current settings.`
          : "Do not change pagefile settings without a backup and without checking that a suitable SSD exists and has enough free space.");
      findings.push(label({
        id: "pagefile_on_hdd", severity: "medium",
        title: "The page file is on an HDD",
        summary: "Windows can use a page file on a slow disk. This is a configuration fact; its effect on speed must be checked against workload.",
        evidence,
        recommendation: rec,
        confidence: "High for the path and disk type reported by Windows; the effect on a specific symptom is not proven.",
      }));
    } else if (m && !vol) {
      limits.push(`Could not determine the disk type for the page file ${path}.`);
    } else if (m && media && !/ssd|solid|hdd|hard/i.test(media)) {
      limits.push(`The media type for the page file ${path} is unknown (media_type=${text(vol && vol.media_type) || "—"}).`);
    }
  }

  const systemVolName = sysDrive;
  if (systemVol) {
    const freeGb = num(systemVol.free_gb), freePct = num(systemVol.free_percent);
    const lowByGb = freeGb !== null && freeGb < 12;
    const lowByPct = freePct !== null && freePct < 10;
    if (lowByGb || lowByPct) {
      const ev = [];
      if (freeGb !== null) ev.push(`${systemVolName} has ${fmt(freeGb, 1)} GB free${freePct !== null ? ` (${fmt(freePct, 1)}%).` : "."}`);
      else if (freePct !== null) ev.push(`${systemVolName} has ${fmt(freePct, 1)}% of its space free.`);
      findings.push(label({
        id: "low_disk_space", severity: "high",
        title: `The system drive ${systemVolName} has little free space`,
        summary: "When space runs short, Windows Update, temporary files and programs may behave unreliably. This is a snapshot, not a forecast.",
        evidence: ev,
        recommendation: diskRisk
          ? "Back up important data and assess the storage device first. Postpone freeing space and cleanup until then."
          : "Free space using built-in Windows tools. Do not delete Windows or Program Files manually. If space is short, choose a storage device based on the exact device model.",
        confidence: "High for the current free space; the threshold is a heuristic.",
      }));
    }
  } else {
    limits.push(`There is no data for the system drive ${systemVolName} — free space cannot be assessed.`);
  }
  if (systemVol && /ssd|solid/i.test(text(systemVol.media_type))) {
    positives.push(`The system drive ${systemVolName} is an SSD (per Windows Storage).`);
  }

  const bugchecks = rows(events.bugchecks);
  const whea = rows(events.whea);
  if (bugchecks.length) {
    const evidence = bugchecks.slice(0, 5).map((b) => `${dshort(b.time_utc)}: bugcheck ${text(b.code) || "code unknown"}`);
    if (whea.length) evidence.push(`Also found WHEA events: ${whea.length}.`);
    findings.push(label({
      id: "bugchecks", severity: "high",
      title: "Windows crash events (bugcheck) are present in the log",
      summary: "Windows recorded a critical error. The code helps narrow down the class of problem, but it does not prove a specific driver.",
      evidence,
      recommendation: "Save the code and date. Check drivers and updates for the exact model on the manufacturer’s site. If it happens again, a dump analysis or a specialist is needed.",
      confidence: "Medium: the event exists, but no specific cause is established.",
    }));
  } else if (whea.length) {
    findings.push(label({
      id: "whea", severity: "medium",
      title: "WHEA hardware-error events are present in the log",
      summary: "These are hardware-error messages. A single event does not say whether the error is correctable or related to a driver.",
      evidence: whea.slice(0, 3).map((w) => `${dshort(w.time_utc)}: WHEA event ${text(w.id) || "?"}${w.provider ? ` (${text(w.provider)})` : ""}`),
      recommendation: "Check the event code and nearby events, drivers and manufacturer updates. If it repeats, seek a specialist diagnosis.",
      confidence: "Medium: this is a symptom, not a diagnosis.",
    }));
  }

  const kp41 = num(events.kernel_power_41_count);
  const unexpected = num(events.unexpected_shutdown_count);
  if (unexpected !== null && unexpected >= 2 && !bugchecks.length) {
    findings.push(label({
      id: "unexpected_shutdowns", severity: "medium",
      title: "Windows restarted without a clean shutdown",
      summary: "Unexpected-shutdown events (EventLog 6008) are present in the log. This is a symptom, not an established cause.",
      evidence: [`Unexpected shutdowns: ${fmt(unexpected)}${kp41 !== null ? `; Kernel-Power 41: ${fmt(kp41)}` : ""}.`],
      recommendation: "Check power/battery and logs. If there is a bugcheck, its code matters more.",
      confidence: "Medium: the cause is not established.",
    }));
  }

  const hangs = rows(events.app_hangs);
  if (hangs.length >= 2) {
    findings.push(label({
      id: "app_hangs", severity: "medium",
      title: "Applications and the Windows shell periodically stop responding",
      summary: "Application Hang 1002 events are present in the Application log. The log confirms symptoms, not their cause.",
      evidence: [`Hang records: ${hangs.length}. ` + hangs.slice(0, 3).map((h) => `${text(h.app) || "application"} — ${dshort(h.time_utc)}`).join("; ")],
      recommendation: "Check memory, updates and drivers. If a specific app hangs, reinstall it; for the system shell, check Windows updates.",
      confidence: "Medium: the log does not point to a cause.",
    }));
  }

  const updates = rows(events.update_failures);
  if (updates.length) {
    const updRec = diskRisk
      ? "Back up your data and assess the drive first. Check Windows Update after that."
      : "Check the current state of Windows Update: errors in the history do not prove that the problem still exists. For repair, use Microsoft’s built-in tools as documented.";
    const updEvidence = updates.slice(0, 5).map((u) => `${dshort(u.time_utc)}: ${text(u.code) || "no code"}`);
    if (events.update_success_after_last_failure === true) updEvidence.push("After the last failure, the log contains successful installation events (WindowsUpdateClient 19).");
    findings.push(label({
      id: "update_failures", severity: "medium",
      title: "There are errors in Windows Update history",
      summary: "The log shows failed update attempts. This is history for the period; it does not prove that updates are broken now.",
      evidence: updEvidence,
      recommendation: updRec,
      confidence: "Medium: only a past failure is known.",
    }));
  }

  const gpus = rows(data.gpus);
  const oldGpus = gpus.map((g) => ({ g, age: ageYears(g.driver_date, ref) })).filter((x) => x.age !== null && x.age >= 3);
  if (oldGpus.length) {
    findings.push(label({
      id: "old_gpu_drivers", severity: "info",
      title: "The graphics driver has not been updated in a long time — this is an observation",
      summary: "The driver date is only an observation. Age alone does not prove an error or the cause of slowdowns.",
      evidence: oldGpus.map(({ g, age }) => `${text(g.name) || "GPU"}: driver ${text(g.driver_version) || "—"} from ${dshort(g.driver_date)} (≈${fmt(age, 1)} years old).`),
      recommendation: "Check the manufacturer for an official update for your exact model. Do not update just because of the date, and do not use driver packs.",
      confidence: "Observation; impact on a symptom is not proven.",
    }));
  }

  const bios = obj(data.bios);
  const biosAge = ageYears(bios.release_date, ref);
  if (biosAge !== null && biosAge >= 5) {
    findings.push(label({
      id: "old_bios", severity: "info",
      title: "BIOS has not been updated in a long time — an observation",
      summary: "The BIOS date alone does not prove a problem. Firmware updates are a separate risky operation, not an automatic recommendation.",
      evidence: [`BIOS ${text(bios.version) || "—"} from ${dshort(bios.release_date)} (≈${fmt(biosAge, 1)} years old).`],
      recommendation: "Check the manufacturer’s site for fixes for your exact model. Do not update firmware without a need and a backup.",
      confidence: "Observation; the link to a symptom is not established.",
    }));
  }

  // The automatic collector never performs a stress test; imported stress data is not trusted.
  limits.push("This scan did not test temperature under load. ACPI sensors do not always reflect CPU core temperature and do not prove that overheating is absent.");
  const acpi = (Array.isArray(thermal.acpi_zones_c) ? thermal.acpi_zones_c : []).map(num).filter((v) => v !== null);
  if (acpi.length) limits.push("ACPI zones: " + acpi.map((v) => `${fmt(v, 1)} °C`).join(", ") + " — this is not the CPU core temperature and is not a stress test.");

  const startupCount = num(obj(data.startup).count);
  if (startupCount !== null && startupCount >= 15) {
    findings.push(label({
      id: "many_startup", severity: "low",
      title: "Many startup entries",
      summary: "A large number of entries may delay sign-in. The count alone does not prove the cause.",
      evidence: [`Win32_StartupCommand entries found: ${fmt(startupCount)}.`],
      recommendation: "Disable only programs you understand and do not need; keep security software, drivers and remote-access tools.",
      confidence: "Low: this is a partial list, not all autorun mechanisms.",
    }));
  }
  limits.push("Startup: Win32_StartupCommand is not a complete list of scheduled tasks, services and UWP apps; the command field is not collected.");

  for (const item of rows(data.cleanup)) {
    const size = num(item.size_mb);
    if (size === null) continue;
    if (item.id === "livekernel_dumps" && size >= 500) {
      findings.push(label({
        id: "livekernel_dumps", severity: "info",
        title: "Crash dumps take up space (logical size)",
        summary: "These are traces of system crashes. The size is a logical volume, not a promise that the same amount can be safely freed. This is not the main cause of slowdowns.",
        evidence: [`${{user_temp:"User TEMP",windows_temp:"Windows TEMP",update_cache:"Windows Update download cache",livekernel_dumps:"LiveKernelReports"}[item.id] || "LiveKernelReports"}: ${fmt(size, 1)} MB${item.truncated ? " (scan was capped)" : ""}.`],
        recommendation: "Investigate the crash first. Only then delete the dumps or move them for analysis.",
        confidence: "For information.",
      }));
    }
  }
  if (modules.some((m) => m.id === "cleanup.sizes" && moduleStatus(m) === "skipped")) {
    limits.push("Temporary-folder sizes were not collected: this is an optional extended mode.");
  }
  const trunc = obj(events.truncated);
  if (Object.keys(trunc).some((k) => trunc[k] === true)) {
    const capped = Object.keys(trunc).filter((k) => trunc[k] === true);
    limits.push("Event-log samples were capped by the query limit: " + capped.join(", ") + ". Counts may be understated.");
  }

  if (data.elevated === false) limits.push("The agent ran without administrator rights — some data (SMART, drivers) may have been unavailable.");
  const codeErrors = rows(diagnostics.errors);
  if (codeErrors.length) {
    const names = codeErrors.slice(0, 5).map((e) => `${text(e.module) || "?"}${text(e.error_class) ? `: ${text(e.error_class)}` : ""}`);
    limits.push("Some checks failed: " + names.join("; ") + ".");
  }
  limits.push("This is a snapshot at check time, not continuous monitoring. It does not replace a hands-on inspection and does not guarantee that there are no problems at other times.");
  limits.push("The conclusions are generated automatically by fixed rules; reference hardware and component compatibility were not verified.");
  limits.push("Exact RAM or drive purchase advice needs the device model, slot count, memory type and a compatibility check. This report does not provide it.");
  if (omarchyOffer) limits.push("Omarchy compatibility with this exact hardware was not tested in this report: first try the bootable USB without installing.");

  // No concrete RAM/SSD part numbers, prices or vendor-specific updates.
  // A generic next step is allowed only when the observation actually exists.
  if (memoryPressure) {
    upgrades.push({
      id: "manual_ram_check", priority: "Only after verification",
      title: "If repeated observations confirm low memory",
      action: "Look up the exact device model, slot count and installed modules in the manufacturer documentation. Choose memory only with confirmed compatibility.",
      why: "One snapshot does not prove lasting memory shortage; installing a module without checking may be useless.",
      price_hint: "Prices and models are not selected automatically.",
    });
  }
  if (!diskRisk && systemVol && num(systemVol.free_percent) !== null && num(systemVol.free_percent) < 25) {
    upgrades.push({
      id: "manual_disk_cleanup", priority: "Try this before buying",
      title: "If free space is in the way, start with built-in cleanup",
      action: "See what is using the drive and use Windows tools to remove unneeded temporary files. Choose a new drive only after checking the exact model and interface.",
      why: "Less than 25% free space is a reason to watch, but not an automatic reason to buy an SSD.",
      price_hint: "No specific drive or price is selected here.",
    });
  }
  if (oldGpus.length || (biosAge !== null && biosAge >= 5)) {
    upgrades.push({
      id: "manual_driver_check", priority: "Observation",
      title: "Check drivers and BIOS for your exact model",
      action: "Find your device model on the manufacturer’s site and look at the list of fixes. An update is justified only if it addresses your problem or a vulnerability.",
      why: "Driver or BIOS age alone does not prove the cause of slowdowns; there are no personal recommendations or file links here.",
      price_hint: "Free, but requires a backup and care with firmware.",
    });
  }

  findings.sort((a, b) => (RANK[a.severity] ?? 9) - (RANK[b.severity] ?? 9) || a.title.localeCompare(b.title, "en"));
  const high = findings.filter((f) => f.severity === "high");
  let verdict;
  if (!coverageSufficient) {
    verdict = "Not enough data for an overall assessment: some key checks did not complete. You can consider individual observations below, but not conclude that there are no problems.";
  } else if (high.length) {
    verdict = "Main topics: " + high.slice(0, 3).map((f) => f.title).join("; ") + ". These are observations from available data, not a final diagnosis.";
  } else if (findings.length) {
    verdict = "No critical findings, but there are notes below. This is not a guarantee of health.";
  } else {
    verdict = "No critical problems were found by the checked rules. This is not a guarantee: see limitations and check coverage.";
  }
  return {
    verdict, findings, positives, upgrades, limits, coverage, omarchyOffer,
    balance: buildBalance(data, findings, okIds),
    rules_version: RULES_VERSION,
  };
}
