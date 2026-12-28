import { analyze } from "../../assets/analyzer.en.js";

const $ = (id) => document.getElementById(id);
const loader = $("loader");
const resultSec = $("result");
const resultTop = $("result-top");
const report = $("report");
const reportReview = $("report-review");
const fileInput = $("file");
const drop = $("drop");
const fileName = $("file-name");
const errorBox = $("error");
const MAX_FILE_BYTES = 5 * 1024 * 1024;
let loadSequence = 0;
let demoController = null;
let currentReportFile = null;
let currentData = null;
let currentIsDemo = false;
const EXPECTED_MODULE_IDS = [
  "system.model", "bios.summary", "os.summary", "cpu.summary", "memory.usage",
  "gpu.summary", "volumes.summary", "storage.health", "startup.inventory",
  "processes.snapshot", "events.summary", "drivers.display_net",
  "security.antivirus", "thermal.acpi", "cleanup.sizes",
];

const ESC = { "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" };
const esc = (v) => String(v ?? "").replace(/[&<>"']/g, (c) => ESC[c]);
const obj = (v) => (v && typeof v === "object" && !Array.isArray(v) ? v : {});
const text = (v) => (typeof v === "string" ? v : "");
const rows = (v) => (Array.isArray(v) ? v.filter((x) => x && typeof x === "object" && !Array.isArray(x)) : (v && typeof v === "object" && !Array.isArray(v) ? [v] : []));
const list = (v) => (Array.isArray(v) ? v : (v === null || v === undefined ? [] : [v]));
const num = (v) => (typeof v === "number" && Number.isFinite(v) ? v : null);
const fmt = (v, digits = 0) => {
  const n = num(v);
  if (n === null) return "—";
  return n.toLocaleString("en-US", { minimumFractionDigits: digits, maximumFractionDigits: digits });
};
const dateRu = (iso) => {
  if (!iso) return "—";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return String(iso);
  return d.toLocaleString("en-GB", { timeZone: "Europe/Moscow", day: "2-digit", month: "2-digit", year: "numeric", hour: "2-digit", minute: "2-digit" }) + " MSK";
};
const normDrive = (v) => {
  const m = String(v || "").trim().toUpperCase().match(/^([A-Z]):?$/);
  return m ? m[1] + ":" : null;
};
const modelName = (data) => {
  const s = obj(data.system);
  const maker = String(s.manufacturer || "").trim();
  const model = String(s.model || "").trim();
  if (maker && model.toLowerCase().startsWith(maker.toLowerCase())) return model;
  return (maker + " " + model).trim() || "Computer";
};
const moduleLabel = (id) => ({
  "system.model": "Computer model", "bios.summary": "BIOS", "os.summary": "Operating system",
  "cpu.summary": "Processor", "memory.usage": "Memory and page file", "gpu.summary": "Graphics cards",
  "volumes.summary": "Volumes and space", "storage.health": "Drives and storage", "startup.inventory": "Startup items",
  "processes.snapshot": "Processes", "events.summary": "Event logs", "drivers.display_net": "Display and network drivers",
  "security.antivirus": "Antivirus (registered)", "thermal.acpi": "ACPI sensors", "cleanup.sizes": "Folder sizes",
}[id] || id);
const moduleState = (m) => {
  if (typeof m.status === "string" && m.status) return m.status;
  return m.ok === true ? "ok" : "error";
};
const moduleWord = (m) => ({ ok: "complete", partial: "partial", error: "error", timeout: "timeout", skipped: "not run", invalid: "invalid status" }[moduleState(m)] || moduleState(m));
const moduleOk = (modules, id) => modules.some((m) => m.id === id && m.ok === true && moduleState(m) === "ok");
const findFinding = (items, id) => (Array.isArray(items) ? items.find((f) => f && f.id === id) : null) || null;
const dateDay = (iso) => {
  if (!iso) return "—";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return String(iso);
  return d.toLocaleDateString("en-GB", { timeZone: "Europe/Moscow", day: "2-digit", month: "2-digit" });
};

function metricsHtml(data) {
  const out = [];
  const add = (label, value) => out.push(`<div class="metric"><span>${esc(label)}</span><strong>${esc(value)}</strong></div>`);
  const os = obj(data.os), cpu = obj(data.cpu), mem = obj(data.memory), vols = rows(data.volumes);
  if (os.caption) add("System", `${os.caption}${os.build ? ` (build ${os.build})` : ""}`);
  if (cpu.name) add("Processor", `${cpu.name}; cores: ${cpu.cores ?? "—"}, threads: ${cpu.logical_processors ?? "—"}${num(cpu.load_percent) !== null ? `, load ${fmt(cpu.load_percent)}%` : ""}`);
  if (num(mem.total_mb) !== null) add("Memory", `${fmt(num(mem.total_mb) / 1024, 1)} GB; ${fmt(mem.available_mb)} MB free; ${fmt(mem.load_percent, 1)}% used`);
  const sysDrive = normDrive(os.system_drive);
  if (sysDrive) {
    const sv = vols.find((v) => normDrive(v.drive_letter) === sysDrive);
    if (sv) add(`System drive ${sysDrive}`, `${sv.media_type || "type unknown"}; ${fmt(sv.free_gb, 1)} GB free (${fmt(sv.free_percent, 1)}%)`);
  }
  const pfs = rows(mem.pagefiles);
  if (pfs[0]) add("Page file", `${pfs[0].name || "—"}; ${fmt(pfs[0].allocated_mb)} MB`);
  const gpus = rows(data.gpus);
  if (gpus.length) add("Graphics cards", gpus.map((g) => g.name).filter(Boolean).join("; "));
  if (typeof data.elevated === "boolean") add("Rights", data.elevated ? "administrator" : "non-administrator");
  return out.join("");
}

const SAFETY_FINDING_IDS = new Set(["disk_health", "bugchecks", "whea", "unexpected_shutdowns"]);
const HYPOTHESIS_FINDING_IDS = new Set(["memory_pressure", "pagefile_on_hdd", "many_startup"]);
const OBSERVATION_FINDING_IDS = new Set(["old_gpu_drivers", "old_bios"]);
// Same reading order in RU and EN, independent of the localised title sort in
// the analyzer: severity first, then this priority list.
const FINDING_ORDER = [
  "disk_health", "low_disk_space", "bugchecks", "whea", "unexpected_shutdowns",
  "update_failures", "memory_pressure", "app_hangs", "pagefile_on_hdd",
  "many_startup", "livekernel_dumps", "old_gpu_drivers", "old_bios",
];
const findingRank = (id) => {
  const i = FINDING_ORDER.indexOf(String(id || ""));
  return i < 0 ? FINDING_ORDER.length : i;
};

function claimLabel(f) {
  if (HYPOTHESIS_FINDING_IDS.has(f.id)) return "Assumption";
  if (OBSERVATION_FINDING_IDS.has(f.id)) return "Observation";
  return "Confirmed fact";
}

// One finding — one explanation, one action, one way to check it. Technical
// evidence moves into a <details> block so the quick layer stays readable.
const FINDING_CHECKS = {
  disk_health: "Back up files first; then check the drive in Disk Management.",
  memory_pressure: "Task Manager → Performance → Memory; repeat the check under load.",
  pagefile_on_hdd: "Settings → System → About → Advanced system settings → Virtual memory.",
  low_disk_space: "File Explorer → This PC: what takes up space on the system drive.",
  bugchecks: "Event Viewer → System: does the code repeat after driver updates.",
  whea: "Event Viewer → System → WHEA-Logger: code and date; repeats after updates.",
  unexpected_shutdowns: "Event Viewer → System → EventLog 6008 and Kernel-Power 41: dates and power.",
  app_hangs: "Event Viewer → Application → Application Hang 1002: which app hangs.",
  update_failures: "Settings → Windows Update → Check for updates.",
  old_gpu_drivers: "Manufacturer’s site: compare driver version with the installed one.",
  old_bios: "Manufacturer’s site: exact model and BIOS fixes list.",
  many_startup: "Task Manager → Startup: disable apps you understand; guide above.",
  livekernel_dumps: "File Explorer → C:\\Windows\\LiveKernelReports: size and dates.",
};
const CHECK_FALLBACK = "Repeat the check and compare the result with this report.";

function findingHtml(f, i) {
  const sev = esc(f.severity || "info");
  const evidence = list(f.evidence).length ? list(f.evidence).map((e) => `<li>${esc(typeof e === "string" ? e : JSON.stringify(e))}</li>`).join("") : "<li>—</li>";
  const priority = esc(String(f.severity_label || "").replace(/\s+priority$/i, ""));
  const check = FINDING_CHECKS[f.id] || CHECK_FALLBACK;
  return `<article class="finding ${sev}" id="finding-${esc(f.id)}">
    <div class="f-head"><span class="f-num">Finding ${String(i + 1).padStart(2, "0")}</span></div>
    <h3>${esc(f.title)}</h3>
    <dl class="f-meta">
      <div class="f-priority"><dt>Priority:</dt><dd>${priority}</dd></div>
      <div><dt>Type of finding:</dt><dd>${esc(claimLabel(f))}</dd></div>
    </dl>
    <p class="f-explain">${esc(f.summary)}</p>
    <div class="f-action"><b>What to do:</b> ${esc(f.recommendation)}</div>
    <p class="f-check"><b>How to check:</b> ${esc(check)}</p>
    <details class="evidence-box"><summary>What supports this</summary><ul>${evidence}</ul></details>
  </article>`;
}

function upgradeHtml(u) {
  return `<details class="upgrade">
    <summary><span class="prio">${esc(u.priority || "Check manually")}</span><span class="upgrade-title">${esc(u.title || "")}</span></summary>
    <p class="upgrade-action">${esc(u.action || "")}</p>
    <p class="why">${esc(u.why || "")}</p>
    <p class="price">${esc(u.price_hint || "")}</p>
  </details>`;
}

function findingsHtml(items, emptyText) {
  return items.length ? items.map(findingHtml).join("") : `<p class="section-note">${esc(emptyText)}</p>`;
}

const REPORT_TOC = [
  ["passport", "Device passport"],
  ["report-summary", "Short summary"],
  ["report-free", "What to do first"],
  ["report-causes", "Findings and observations"],
  ["report-next", "What to check next"],
  ["report-upgrades", "Upgrades that make sense"],
  ["report-purchases", "Purchases that are not justified"],
  ["report-metrics", "Detailed technical measurements"],
  ["report-limits", "Limitations and unverified hypotheses"],
];

function reportTocHtml() {
  return `<nav class="report-toc" aria-label="Report contents">
    <div class="toc-title">Contents</div>
    <ul class="toc-list">${REPORT_TOC.map(([id, label], i) => `<li><a href="#${id}"><span class="toc-num">${String(i).padStart(2, "0")}</span><span>${esc(label)}</span></a></li>`).join("")}</ul>
  </nav>`;
}

function passportHtml(data, result, modules, okCount, date, dur) {
  const os = obj(data.os), cpu = obj(data.cpu), mem = obj(data.memory), vols = rows(data.volumes);
  const sysDrive = normDrive(os.system_drive);
  const sysVol = sysDrive ? vols.find((v) => normDrive(v.drive_letter) === sysDrive) : null;
  const osLabel = [os.caption, os.build ? `build ${os.build}` : ""].filter(Boolean).join(" · ") || "—";
  const memLabel = num(mem.total_mb) !== null ? `${fmt(num(mem.total_mb) / 1024, 1)} GB · ${fmt(mem.load_percent, 1)}% used` : "—";
  const diskLabel = sysVol ? `${sysDrive} · ${sysVol.media_type || "type unknown"} · ${fmt(sysVol.free_gb, 1)} GB free (${fmt(sysVol.free_percent, 1)}%)` : "—";
  const fields = [
    ["Operating system", osLabel],
    ["Processor", cpu.name || "—"],
    ["Memory", memLabel],
    ["System drive", diskLabel],
    ["Check", `${date} · ${dur} s`],
    ["Modules", `${okCount} of ${modules.length}`],
    ["Rights", typeof data.elevated === "boolean" ? (data.elevated ? "administrator" : "non-administrator") : "—"],
    ["Rules version", result.rules_version || "—"],
  ];
  const compact = [os.caption || "—", `${okCount} of ${modules.length}`, String(date).split(",")[0]].join(" · ");
  return `<details class="passport-details" id="passport-details">
    <summary class="passport-summary"><span class="passport-summary-title">Device passport</span><span class="passport-summary-meta">${esc(compact)}</span></summary>
    <section class="passport" id="passport" aria-labelledby="passport-title">
      <div class="passport-head"><h3 id="passport-title">Device passport</h3><span class="passport-note">snapshot at the time of the check</span></div>
      <dl class="passport-grid">${fields.map(([k, v]) => `<div><dt>${esc(k)}</dt><dd>${esc(v)}</dd></div>`).join("")}</dl>
    </section>
  </details>`;
}

function omarchyFirstHtml(data) {
  const sys = obj(data.system), os = obj(data.os), mem = obj(data.memory);
  const memTotal = num(mem.total_mb), memAvail = num(mem.available_mb), memLoad = num(mem.load_percent);
  const id = `${text(sys.manufacturer)} ${text(sys.model)}`.toUpperCase();
  const lenovo81ut = /81UT|S145-15API/.test(id);
  const bootKey = lenovo81ut ? '<kbd>F12</kbd> (or <kbd>Fn+F12</kbd>)' : '<kbd>F12</kbd> or <kbd>Fn+F12</kbd>; on other laptops the key depends on the model';
  const setupKey = lenovo81ut ? '<kbd>F2</kbd> (or <kbd>Fn+F2</kbd>)' : '<kbd>F2</kbd> or <kbd>Fn+F2</kbd>';
  const memory = memTotal !== null
    ? `${fmt(memTotal / 1024, 1)} GB of RAM is installed${memAvail !== null ? `, ${fmt(memAvail)} MB free` : ""}${memLoad !== null ? ` (${fmt(memLoad, 1)}% used)` : ""}.`
    : "Free memory was low at the time of the check.";
  const volumes = rows(data.volumes);
  const roomy = volumes.filter((v) => /^[A-Z]:$/.test(String(v.drive_letter || "").toUpperCase()) && num(v.free_gb) !== null && num(v.free_gb) >= 80)
    .sort((a, b) => num(b.free_gb) - num(a.free_gb))[0];
  const spaceHint = roomy ? ` This PC has plenty of free space on ${esc(String(roomy.drive_letter).toUpperCase())} — you can allocate 80–100 GB to Omarchy.` : "";
  return `<section class="omarchy-first" id="omarchy">
    <div class="omarchy-kicker">First step — free</div>
    <h2 class="omarchy-title">Try Omarchy before buying memory</h2>
    <p>This report shows <b>${esc(os.caption || "Windows 10")}</b>${os.build ? ` (build ${esc(os.build)})` : ""}. ${memory} Regular support for Windows 10 ended on 14 October 2025, and a RAM upgrade costs money. <b>First try Omarchy for free</b>: for this amount of RAM it may suit you better than Windows.</p>
    <p>Omarchy is not an upgrade: it will not add RAM or make an HDD faster. It is an alternative OS. If you need Windows programs, install it alongside Windows (dual boot). <a href="../beyond-windows/#ram-or-omarchy">Compare the two paths →</a></p>
    <div class="omarchy-warning"><b>Back up important files first</b> to an external drive. Writing the ISO erases everything on the USB stick. <b>A Full disk install erases all data on the selected disk.</b> To install alongside Windows, choose Free space install and leave 80–100 GB unallocated beforehand. If unsure, stop.</div>
    <ol class="omarchy-steps">
      <li><b>Use an 8–16 GB USB stick</b> (16 GB is better; its data will be erased).</li>
      <li><b>Run one command in PowerShell:</b>
        <pre><code>irm https://diagnorium.com/en/omarchy-usb.ps1 | iex</code></pre>
        The script downloads Omarchy 4.6.1 x86 (6.4 GB), verifies SHA-256, downloads Rufus, verifies its signature and opens it with the ISO already selected. It does not write to the USB drive by itself. Manually: <a href="https://rufus.ie/">Rufus</a> and the <a href="https://omarchy.org/">Omarchy site</a>.</li>
      <li><b>In Rufus choose your USB stick → Start → confirm.</b> Rufus will erase everything on the stick. Do not choose the system disk and do not unplug the stick while writing.</li>
      <li><b>Boot from the stick.</b> Turn the laptop off; as you turn it on, repeatedly press ${bootKey}.${lenovo81ut ? " These are the official keys for the Lenovo IdeaPad S145-15API (81UT)." : " The key depends on the model."} If the menu does not open: ${setupKey} → UEFI/BIOS → <b>Security → Secure Boot → Disabled</b> → F10 / Exit Saving Changes. Leave TPM 2.0 enabled.</li>
      <li><b>Try it before installing.</b> On the welcome screen press <b>Space</b>. Test Wi-Fi, sound, the touchpad, brightness and sleep. If something does not work, reboot without installing anything.</li>
      <li><b>Install.</b> In the installer choose <b>Free space install</b> (not Full disk) in the space you freed earlier.${spaceHint} Disable BitLocker first and wait for decryption to finish. Omarchy always encrypts the disk: store the disk password safely.</li>
      <li><b>After boot:</b> choose your language in <code>Setup → Region → Language</code>, then run <code>omarchy update</code> and <code>omarchy rollcall</code> in a terminal.</li>
    </ol>
    <p class="omarchy-foot"><a href="https://omarchy.org/manual/getting-started/">Official Omarchy guide</a> · <a href="https://omarchy.org/manual/dual-boot-install/">Dual boot</a>. A hardware check in Windows cannot guarantee Omarchy compatibility: only the bootable USB will show that.</p>
  </section>`;
}

function barSvg(fillPercent) {
  const p = Math.max(0, Math.min(100, Number(fillPercent) || 0));
  return `<svg class="tile-bar" viewBox="0 0 100 6" preserveAspectRatio="none" aria-hidden="true" focusable="false"><rect class="bar-track" x="0" y="0" width="100" height="6" rx="1.5"></rect><rect class="bar-fill" x="0" y="0" width="${p.toFixed(1)}" height="6" rx="1.5"></rect></svg>`;
}

function segmentsSvg(ok, failed, skipped, partial, expected) {
  const total = Math.max(1, expected || ok + failed + skipped + partial || 1);
  let x = 0;
  const rects = [["ok", ok], ["err", failed], ["skip", skipped], ["part", partial]].map(([cls, n]) => {
    const w = Math.max(0, Math.min(100 - x, ((Number(n) || 0) / total) * 100));
    if (w <= 0) return "";
    const r = `<rect class="seg is-${cls}" x="${x.toFixed(2)}" y="0" width="${w.toFixed(2)}" height="6" rx="1"></rect>`;
    x += w;
    return r;
  }).join("");
  return `<svg class="tile-bar tile-seg" viewBox="0 0 100 6" preserveAspectRatio="none" aria-hidden="true" focusable="false"><rect class="bar-track" x="0" y="0" width="100" height="6" rx="1.5"></rect>${rects}</svg>`;
}

// Dates of crash events, hardware errors and hangs on one 14-day strip. A
// missing event is not a health verdict; it only shows what the log reported.
function timelineSvg(events, data) {
  const days = num(events.window_days);
  const ref = new Date(data.collected_at_utc || "");
  if (!days || days <= 0 || Number.isNaN(ref.getTime())) return "";
  const end = ref.getTime();
  const start = end - days * 86400000;
  const marks = [];
  const collect = (items, kind) => rows(items).forEach((ev) => {
    const d = new Date(ev.time_utc || "");
    if (!Number.isNaN(d.getTime()) && d.getTime() >= start && d.getTime() <= end) marks.push({ x: (d.getTime() - start) / (end - start), kind });
  });
  collect(events.bugchecks, "bug");
  collect(events.whea, "whea");
  collect(events.app_hangs, "hang");
  if (!marks.length) return "";
  const W = 320, H = 24;
  const lanes = { bug: 12, whea: 5, hang: 19 };
  const ticks = [];
  for (let i = 0; i <= days; i++) {
    const x = (i / days) * W;
    const edge = i === 0 || i === days;
    ticks.push(`<line class="tl-tick" x1="${x.toFixed(1)}" y1="${edge ? 4 : 8}" x2="${x.toFixed(1)}" y2="${edge ? 20 : 16}"></line>`);
  }
  const dots = marks.map((m) => {
    const x = Math.max(2, Math.min(W - 2, m.x * W));
    const y = lanes[m.kind] ?? 12;
    if (m.kind === "bug") return `<circle class="tl-mark is-bug" cx="${x.toFixed(1)}" cy="${y}" r="3.1"></circle>`;
    if (m.kind === "whea") return `<rect class="tl-mark is-whea" x="${(x - 2.4).toFixed(1)}" y="${(y - 2.4).toFixed(1)}" width="4.8" height="4.8" transform="rotate(45 ${x.toFixed(1)} ${y})"></rect>`;
    return `<circle class="tl-mark is-hang" cx="${x.toFixed(1)}" cy="${y}" r="1.9"></circle>`;
  }).join("");
  const bugs = marks.filter((m) => m.kind === "bug").length;
  const whea = marks.filter((m) => m.kind === "whea").length;
  const hangs = marks.filter((m) => m.kind === "hang").length;
  return `<svg class="timeline" viewBox="0 0 ${W} ${H}" role="img" aria-label="${esc(`Events over ${fmt(days)} days: crash events ${bugs}, hardware errors ${whea}, hangs ${hangs}.`)}"><line class="tl-axis" x1="0" y1="12" x2="${W}" y2="12"></line>${ticks.join("")}${dots}</svg>`;
}

function startupHelpHtml() {
  return `<section class="startup-help" id="startup-disable" aria-labelledby="startup-help-title">
    <h3 id="startup-help-title"><a href="https://support.microsoft.com/en-us/windows/experience/startup-boot/configure-startup-applications-in-windows" target="_blank" rel="noopener">How to disable startup apps — official Microsoft guide ↗</a></h3>
    <p>Press <kbd>Ctrl</kbd> + <kbd>Shift</kbd> + <kbd>Esc</kbd> → Startup tab (Windows 11 22H2+ — “Startup apps”) → choose a program → “Disable” → restart and check.</p>
    <p class="startup-help-note">Do not uninstall it; do not disable services, security or drivers; leave unknown entries alone. Re-enable it in the same place.</p>
  </section>`;
}

function networkNoteHtml() {
  return `<section class="net-note" id="report-network" aria-labelledby="report-network-title">
    <div class="net-note-head"><span class="net-note-mark" aria-hidden="true">⇄</span><h3 id="report-network-title">Network: not measured in this check</h3></div>
    <p>The computer check does not use the network. Speed, latency and loss are measured by the separate Internet check in the Diagnorium app — only on demand, about 40 MB.</p>
    <a class="net-note-link" href="../#how">Run the Internet check in the app →</a>
  </section>`;
}

function tilesHtml(data, result, modules, findings, upgrades) {
  const out = [];
  const cpu = obj(data.cpu), mem = obj(data.memory), os = obj(data.os), startup = obj(data.startup), events = obj(data.events);
  const vols = rows(data.volumes);
  const cov = obj(result.coverage);

  // CPU: JSON 0.2 has a single snapshot, not a time series — so no fake sparkline.
  {
    const load = num(cpu.load_percent);
    const ok = moduleOk(modules, "cpu.summary");
    if (!ok || load === null) {
      out.push(`<article class="tile is-unknown" id="tile-cpu" role="listitem">
        <div class="tile-head"><span class="tile-label">Processor</span><span class="tile-chip">No data</span></div>
        <div class="tile-value"><b>—</b></div>
        <p class="tile-sub">CPU load was not measured.</p>
        <p class="tile-link"><a href="#report-next">What was not checked →</a></p>
      </article>`);
    } else if (load >= 90) {
      out.push(`<article class="tile is-warn" id="tile-cpu" role="listitem">
        <div class="tile-head"><span class="tile-label">Processor</span><span class="tile-chip">Worth checking</span></div>
        <div class="tile-value"><b>${fmt(load)}%</b><span>single snapshot</span></div>
        <p class="tile-sub">At check time; the load includes Diagnorium’s own work. CPU power was not measured.</p>
        <p class="tile-action">Look at which programs load the CPU: Task Manager (Ctrl+Shift+Esc) → Performance.</p>
      </article>`);
    } else {
      out.push(`<article class="tile is-neutral" id="tile-cpu" role="listitem">
        <div class="tile-head"><span class="tile-label">Processor</span><span class="tile-chip">Single snapshot</span></div>
        <div class="tile-value"><b>${fmt(load)}%</b></div>
        <p class="tile-sub">At check time; includes Diagnorium’s own work. CPU power not measured.</p>
      </article>`);
    }
  }

  // Memory
  {
    const total = num(mem.total_mb), avail = num(mem.available_mb);
    let load = num(mem.load_percent);
    if (load === null && total !== null && total > 0 && avail !== null) load = Math.round((1 - avail / total) * 1000) / 10;
    const ok = moduleOk(modules, "memory.usage");
    const f = findFinding(findings, "memory_pressure");
    if (!ok || total === null || total <= 0 || avail === null || avail < 0 || avail > total || load === null || load < 0 || load > 100) {
      out.push(`<article class="tile is-unknown" id="tile-memory" role="listitem">
        <div class="tile-head"><span class="tile-label">Memory</span><span class="tile-chip">No data</span></div>
        <div class="tile-value"><b>—</b></div>
        <p class="tile-sub">Memory load was not measured.</p>
        <p class="tile-link"><a href="#report-next">What was not checked →</a></p>
      </article>`);
    } else {
      const alert = f && f.severity === "high";
      const status = f ? (alert ? "is-alert" : "is-warn") : "is-ok";
      const chip = f ? (alert ? "Finding" : "Worth checking") : "Measured";
      const used = Math.max(0, total - avail);
      out.push(`<article class="tile ${status}" id="tile-memory" role="listitem">
        <div class="tile-head"><span class="tile-label">Memory</span><span class="tile-chip">${chip}</span></div>
        <div class="tile-value"><b>${fmt(load, 1)}%</b><span>used</span></div>
        ${barSvg(load)}
        <p class="tile-sub">${fmt(used / 1024, 1)} of ${fmt(total / 1024, 1)} GB used · ${fmt(avail)} MB free.</p>
        ${f ? `<p class="tile-link"><a href="#finding-memory_pressure">Details →</a></p>` : ""}
      </article>`);
    }
  }

  // System drive: free space and media type are separate facts. The page file
  // on an HDD is its own finding and never turns "system SSD" into a warning.
  {
    const sysDrive = normDrive(os.system_drive) || "C:";
    const sysVol = vols.find((v) => normDrive(v.drive_letter) === sysDrive) || null;
    const freeGb = sysVol ? num(sysVol.free_gb) : null;
    const sizeGb = sysVol ? num(sysVol.size_gb) : null;
    let freePct = sysVol ? num(sysVol.free_percent) : null;
    if (freePct === null && freeGb !== null && sizeGb !== null && sizeGb > 0) freePct = Math.round((freeGb / sizeGb) * 1000) / 10;
    const media = sysVol ? text(sysVol.media_type) : "";
    const volsOk = moduleOk(modules, "volumes.summary");
    const storageOk = moduleOk(modules, "storage.health");
    const health = findFinding(findings, "disk_health");
    const low = findFinding(findings, "low_disk_space");
    const pagefile = findFinding(findings, "pagefile_on_hdd");
    if (!volsOk || !sysVol || freeGb === null || freePct === null) {
      out.push(`<article class="tile is-unknown" id="tile-disk" role="listitem">
        <div class="tile-head"><span class="tile-label">System drive</span><span class="tile-chip">No data</span></div>
        <div class="tile-value"><b>—</b></div>
        <p class="tile-sub">Free space on the system drive was not measured.</p>
        <p class="tile-link"><a href="#report-next">What was not checked →</a></p>
      </article>`);
    } else {
      let status = "is-ok", chip = "Measured", linkHtml = "";
      if (health) { status = "is-alert"; chip = "Finding"; linkHtml = `<a href="#finding-disk_health">Details →</a>`; }
      else if (low) { status = "is-alert"; chip = "Finding"; linkHtml = `<a href="#finding-low_disk_space">Details →</a>`; }
      else if (freePct < 25) { status = "is-warn"; chip = "Worth checking"; }
      else if (!storageOk) { status = "is-unknown"; chip = "Health not checked"; linkHtml = `<a href="#report-next">What was not checked →</a>`; }
      const cleanup = upgrades.some((u) => u.id === "manual_disk_cleanup");
      const actionHtml = status === "is-warn" && !health && !low
        ? `<p class="tile-action">Free up space with Windows tools.${cleanup ? ` <a href="#report-upgrades">Options →</a>` : ""}</p>`
        : "";
      const pagefileHtml = pagefile ? `<p class="tile-note">Page file on an HDD. <a href="#finding-pagefile_on_hdd">See finding →</a></p>` : "";
      const hddHtml = /hdd|hard/i.test(media) && !health ? `<p class="tile-note">HDD is slower than SSD; speed was not measured. <a href="#report-limits">Limitations →</a></p>` : "";
      out.push(`<article class="tile ${status}" id="tile-disk" role="listitem">
        <div class="tile-head"><span class="tile-label">System drive</span><span class="tile-chip">${chip}</span></div>
        <div class="tile-value"><b>${fmt(freeGb, 1)}</b><span>GB free</span></div>
        ${barSvg(freePct)}
        <p class="tile-sub">${esc(sysDrive)} · ${fmt(freePct, 1)}% free${media ? ` · ${esc(media)}` : ""}.</p>
        ${actionHtml}${linkHtml ? `<p class="tile-link">${linkHtml}</p>` : ""}${pagefileHtml}${hddHtml}
      </article>`);
    }
  }

  // Startup
  {
    const count = num(startup.count);
    const ok = moduleOk(modules, "startup.inventory");
    const many = findFinding(findings, "many_startup");
    const help = `<p class="tile-link"><a href="#startup-disable">How to disable startup apps →</a></p>`;
    if (!ok || count === null) {
      out.push(`<article class="tile is-unknown" id="tile-startup" role="listitem">
        <div class="tile-head"><span class="tile-label">Startup</span><span class="tile-chip">No data</span></div>
        <div class="tile-value"><b>—</b></div>
        <p class="tile-sub">Startup was not checked.</p>
        <p class="tile-link"><a href="#report-next">What was not checked →</a></p>
        ${help}
      </article>`);
    } else {
      const status = many ? "is-warn" : "is-neutral";
      const chip = many ? "Worth checking" : "Measured";
      out.push(`<article class="tile ${status}" id="tile-startup" role="listitem">
        <div class="tile-head"><span class="tile-label">Startup</span><span class="tile-chip">${chip}</span></div>
        <div class="tile-value"><b>${fmt(count)}</b><span>${count === 1 ? "entry" : "entries"}</span></div>
        <p class="tile-sub">tasks and services not included — partial list.</p>
        ${many ? `<p class="tile-link"><a href="#finding-many_startup">Details →</a></p>` : ""}
        ${help}
      </article>`);
    }
  }

  // Stability: event counters and dates from the event log. No events is not
  // "healthy"; it is "no signals seen in the available data".
  {
    const ok = moduleOk(modules, "events.summary");
    const days = num(events.window_days) ?? 14;
    const bugRows = rows(events.bugchecks), wheaRows = rows(events.whea), hangRows = rows(events.app_hangs);
    const bugN = bugRows.length, wheaN = wheaRows.length, hangsN = hangRows.length;
    const unexpN = num(events.unexpected_shutdown_count);
    if (!ok) {
      out.push(`<article class="tile is-unknown" id="tile-stability" role="listitem">
        <div class="tile-head"><span class="tile-label">Stability</span><span class="tile-chip">No data</span></div>
        <div class="tile-value"><b>—</b></div>
        <p class="tile-sub">The event log was not checked.</p>
        <p class="tile-link"><a href="#report-next">What was not checked →</a></p>
      </article>`);
    } else {
      let findingId = null, status = "is-ok", chip = "No signals seen";
      if (bugN) { findingId = "bugchecks"; status = "is-alert"; chip = "Finding"; }
      else if (wheaN) { findingId = "whea"; status = "is-warn"; chip = "Worth checking"; }
      else if (unexpN !== null && unexpN >= 2) { findingId = "unexpected_shutdowns"; status = "is-warn"; chip = "Worth checking"; }
      else if (hangsN >= 2) { findingId = "app_hangs"; status = "is-warn"; chip = "Worth checking"; }
      const bits = [];
      if (bugN) bits.push(`Crash events: ${bugRows.map((b) => dateDay(b.time_utc)).filter((d) => d !== "—").join(", ") || "yes"}`);
      if (wheaN) bits.push(`Hardware errors: ${wheaRows.map((w) => dateDay(w.time_utc)).filter((d) => d !== "—").join(", ") || "yes"}`);
      if (hangsN) bits.push(`Hangs: ${fmt(hangsN)}`);
      if (unexpN !== null) bits.push(`Unexpected restarts: ${fmt(unexpN)}`);
      const noSignal = !bugN && !wheaN && !hangsN && !(unexpN !== null && unexpN > 0);
      const sub = noSignal ? `No signals seen in the available data for ${fmt(days)} days.` : bits.join(" · ");
      out.push(`<article class="tile ${status}" id="tile-stability" role="listitem">
        <div class="tile-head"><span class="tile-label">Stability</span><span class="tile-chip">${chip}</span></div>
        <div class="tile-value"><b>${fmt(bugN)}</b><span>crash events in ${fmt(days)} days</span></div>
        ${timelineSvg(events, data)}
        <p class="tile-sub">${esc(sub)}</p>
        ${findingId ? `<p class="tile-link"><a href="#finding-${esc(findingId)}">Details →</a></p>` : ""}
      </article>`);
    }
  }

  // Completeness: metadata about the check itself, not a health score.
  {
    const level = cov.level || "insufficient";
    const okN = num(cov.ok) ?? modules.filter((m) => m.ok === true && moduleState(m) === "ok").length;
    const failedN = num(cov.failed) ?? 0;
    const skippedN = num(cov.skipped) ?? 0;
    const partialN = num(cov.partial) ?? 0;
    const expected = num(cov.expected) ?? modules.length ?? EXPECTED_MODULE_IDS.length;
    let status = "is-ok", chip = "Complete", link = "";
    if (level === "insufficient") { status = "is-warn"; chip = "Not enough data"; link = `<p class="tile-link"><a href="#report-next">What was not checked →</a></p>`; }
    else if (level === "partial" || level === "good_with_gaps") { status = "is-warn"; chip = "Gaps"; link = `<p class="tile-link"><a href="#report-next">What was not checked →</a></p>`; }
    out.push(`<article class="tile ${status}" id="tile-completeness" role="listitem">
      <div class="tile-head"><span class="tile-label">Check completeness</span><span class="tile-chip">${chip}</span></div>
      <div class="tile-value"><b>${fmt(okN)} of ${fmt(expected)}</b></div>
      ${segmentsSvg(okN, failedN, skippedN, partialN, expected)}
      <p class="tile-sub">errors ${fmt(failedN)} · skipped ${fmt(skippedN)} · not a health score.</p>
      ${link}
    </article>`);
  }
  return out.join("");
}

function summaryHtml(data, result, modules, findings, upgrades) {
  const cov = obj(result.coverage);
  const high = findings.filter((f) => f.severity === "high");
  const incomplete = cov.level === "insufficient" || cov.level === "partial";
  let tag;
  if (incomplete) tag = { cls: "is-warn", mark: "!", text: "The check is incomplete" };
  else if (high.length) tag = { cls: "is-alert", mark: "!", text: "There is something to check" };
  else if (findings.length) tag = { cls: "is-warn", mark: "!", text: "Worth a closer look" };
  else tag = { cls: "is-ok", mark: "✓", text: "No signals seen in the available data" };
  const positives = list(result.positives);
  return `<section class="summary" id="report-summary" aria-labelledby="report-summary-title">
    <h2 id="report-summary-title">1. Short summary</h2>
    <div class="summary-verdict ${tag.cls}">
      <div class="summary-verdict-head">
        <span class="summary-kicker">Main signal</span>
        <span class="summary-tag ${tag.cls}"><i aria-hidden="true">${tag.mark}</i>${esc(tag.text)}</span>
      </div>
      <p class="summary-verdict-text">${esc(result.verdict || "")}</p>
      <p class="summary-counts">Findings: ${findings.length}${high.length ? ` · high priority: ${high.length}` : ""}</p>
    </div>
    <div class="dash" role="list" aria-label="Key measurements">${tilesHtml(data, result, modules, findings, upgrades)}</div>
    ${result.omarchyOffer ? omarchyFirstHtml(data) : ""}
    ${startupHelpHtml()}
    ${networkNoteHtml()}
    <h3 class="summary-subtitle">What looks normal</h3>
    <div class="positives"><ul>${positives.length ? positives.map((p) => `<li>${esc(typeof p === "string" ? p : JSON.stringify(p))}</li>`).join("") : "<li>—</li>"}</ul></div>
    <details class="reading-help"><summary>How to read this</summary><p class="section-note">How to read this: a <b>confirmed fact</b> rests on measurements or events; an <b>assumption</b> is a probable reason to check; an <b>observation</b> is a reason to look closer, not a diagnosis.</p></details>
  </section>`;
}

function priorityPlanHtml(findings) {
  if (!findings.length) return `<div class="limits plan-list"><p class="section-note">No automatic actions were found for this data. Manual steps without purchases are in section 5.</p></div>`;
  const numOf = (f) => String(findings.indexOf(f) + 1).padStart(2, "0");
  const link = (f) => `<a href="#finding-${esc(f.id)}">${numOf(f)}</a>`;
  const high = findings.filter((f) => f.severity === "high");
  const next = findings.filter((f) => f.severity === "medium" || f.severity === "low");
  const info = findings.filter((f) => f.severity === "info");
  const items = [];
  if (high.length) {
    items.push(`<li>${high.map((f) => `<a href="#finding-${esc(f.id)}">${esc(f.title)}</a>`).join("; ")} — ${high.length > 1 ? "start with these findings" : "start with this finding"}.</li>`);
  }
  if (next.length) {
    items.push(`<li>${next.length === 1 ? `Finding ${link(next[0])}` : `Findings ${next.map(link).join(", ")}`} — ${high.length ? "next priority" : (next.length > 1 ? "start with them" : "start with it")}.</li>`);
  }
  if (info.length) {
    items.push(`<li>${info.length === 1 ? `Observation ${link(info[0])}` : `Observations ${info.map(link).join(", ")}`} — for information.</li>`);
  }
  return `<div class="limits plan-list"><ol>${items.join("")}</ol></div>`;
}

// --- Technical details: everything a specialist may want, collapsed by default ---
function techBlock(title, body) {
  return `<div class="tech-block"><h3>${esc(title)}</h3>${body}</div>`;
}

function processesTechHtml(data) {
  const p = obj(data.processes);
  const topCpu = rows(p.top_cpu), topMem = rows(p.top_memory);
  const total = num(p.count), threads = num(p.thread_count);
  const parts = [];
  if (total !== null || threads !== null) parts.push(`<p class="tech-note">Total processes: ${fmt(total)}${threads !== null ? ` · threads: ${fmt(threads)}` : ""}.</p>`);
  if (topCpu.length) {
    parts.push(`<h4>Most CPU</h4><ul class="tech-list">${topCpu.slice(0, 8).map((x) => {
      const raw = num(x.cpu_percent_raw), norm = num(x.cpu_percent_normalized);
      return `<li><b>${esc(text(x.name) || "—")}</b>${x.pid !== undefined ? ` · PID ${esc(String(x.pid))}` : ""} — ${fmt(raw, 1)}%${norm !== null ? ` (normalised ${fmt(norm, 1)}%)` : ""}</li>`;
    }).join("")}</ul>`);
    parts.push(`<p class="tech-note">The raw counter covers all logical processors; the normalised one divides by their count. This is a snapshot at check time, not an average over the check.</p>`);
  }
  if (topMem.length) {
    parts.push(`<h4>Most memory</h4><ul class="tech-list">${topMem.slice(0, 8).map((x) => `<li><b>${esc(text(x.name) || "—")}</b>${x.pid !== undefined ? ` · PID ${esc(String(x.pid))}` : ""} — ${fmt(x.ws_mb)} MB${num(x.private_mb) !== null ? ` (private ${fmt(x.private_mb)} MB)` : ""}</li>`).join("")}</ul>`);
  }
  if (!parts.length) parts.push(`<p class="tech-note">No process data.</p>`);
  return techBlock("Running processes", parts.join(""));
}

function thermalTechHtml(data, modules) {
  const thermal = obj(data.thermal);
  const acpi = (Array.isArray(thermal.acpi_zones_c) ? thermal.acpi_zones_c : []).map(num).filter((v) => v !== null);
  let body;
  if (!moduleOk(modules, "thermal.acpi") || !acpi.length) {
    body = `<p class="tech-note">ACPI sensors are unavailable or did not respond — temperature was not measured.</p>`;
  } else {
    body = `<ul class="tech-list">${acpi.map((v, i) => `<li>ACPI zone ${i + 1}: <b>${fmt(v, 1)} °C</b></li>`).join("")}</ul>
      <p class="tech-note">This is the ACPI zone temperature, not the CPU core. Temperature under load was not tested: there is no stress test in this report.</p>`;
  }
  return techBlock("Temperature (ACPI)", body);
}

function storageTechHtml(data) {
  const disks = rows(data.disks);
  if (!disks.length) return techBlock("Drives and SMART", `<p class="tech-note">No drive data.</p>`);
  const rowsHtml = disks.map((d) => {
    const bits = [];
    if (text(d.media_type)) bits.push(esc(text(d.media_type)));
    if (text(d.bus_type)) bits.push(esc(text(d.bus_type)));
    if (num(d.size_gb) !== null) bits.push(`${fmt(d.size_gb, 1)} GB`);
    const head = `<b>${esc(text(d.friendly_name) || "drive")}</b>${bits.length ? ` — ${bits.join(" · ")}` : ""}`;
    const facts = [];
    if (text(d.health_status)) facts.push(`HealthStatus=${esc(text(d.health_status))}`);
    if (text(d.operational_status)) facts.push(`OperationalStatus=${esc(text(d.operational_status))}`);
    if (typeof d.smart_counters_available === "boolean") facts.push(d.smart_counters_available ? "SMART counters available" : "SMART counters unavailable");
    if (num(d.wear) !== null) facts.push(`wear ${fmt(d.wear)}%`);
    if (num(d.power_on_hours) !== null) facts.push(`power-on ${fmt(d.power_on_hours)} h`);
    if (num(d.temperature_c) !== null) facts.push(`temperature ${fmt(d.temperature_c)} °C`);
    if (num(d.read_errors_uncorrected) !== null) facts.push(`uncorrected read errors: ${fmt(d.read_errors_uncorrected)}`);
    if (num(d.write_errors_uncorrected) !== null) facts.push(`uncorrected write errors: ${fmt(d.write_errors_uncorrected)}`);
    if (num(d.read_errors_total) !== null) facts.push(`total read errors: ${fmt(d.read_errors_total)}`);
    if (num(d.write_errors_total) !== null) facts.push(`total write errors: ${fmt(d.write_errors_total)}`);
    return `<li>${head}. ${facts.length ? facts.join("; ") + "." : "No additional counters."}</li>`;
  }).join("");
  return techBlock("Drives and SMART", `<ul class="tech-list">${rowsHtml}</ul>
    <p class="tech-note">HealthStatus is an administrative Windows Storage status, not a passed SMART test. Wear, power-on hours and temperature come from Windows when available. Drive speed was not measured; wear is not a verdict.</p>`);
}

function startupTechHtml(data) {
  const startup = obj(data.startup);
  const entries = rows(startup.entries);
  const scopeLabel = (scope) => (text(scope) === "common" ? "all users" : "current user");
  const list = entries.length
    ? `<ul class="tech-list">${entries.map((e) => `<li><b>${esc(text(e.name) || "—")}</b>${text(e.scope) ? ` — ${esc(scopeLabel(e.scope))}` : ""}</li>`).join("")}</ul>`
    : `<p class="tech-note">No startup entries or the list was not collected.</p>`;
  return techBlock("Startup", `${list}
    <p class="tech-note">Win32_StartupCommand is a partial list: scheduled tasks, services and Store apps are not included. How to disable entries is in the <a href="#startup-disable">“How to disable startup apps”</a> block.</p>`);
}

function driversTechHtml(data) {
  const drivers = rows(data.drivers), antivirus = rows(data.antivirus);
  const driverList = drivers.length
    ? `<ul class="tech-list">${drivers.map((d) => `<li><b>${esc(text(d.name) || "—")}</b>${text(d.category) ? ` — ${esc(text(d.category))}` : ""}${text(d.version) ? ` · version ${esc(text(d.version))}` : ""}${text(d.date) ? ` · ${esc(text(d.date))}` : ""}</li>`).join("")}</ul>`
    : `<p class="tech-note">The driver list is empty.</p>`;
  const avList = antivirus.length
    ? `<ul class="tech-list">${antivirus.map((a) => `<li><b>${esc(text(a.name) || "—")}</b>${text(a.registration_source) ? ` — ${esc(text(a.registration_source))}` : ""}</li>`).join("")}</ul>`
    : `<p class="tech-note">No registered security products were found.</p>`;
  return techBlock("Drivers and security", `${driverList}
    <h4>Registered security products</h4>${avList}
    <p class="tech-note">A list of products registered in Security Center2. This is not a security check and not an antivirus rating; a missing record does not mean there is no protection.</p>`);
}

function cleanupTechHtml(data, modules) {
  const cleanup = rows(data.cleanup);
  const skipped = modules.some((m) => m.id === "cleanup.sizes" && moduleState(m) === "skipped");
  if (!cleanup.length) {
    return techBlock("Cleanup", `<p class="tech-note">${skipped ? "Temporary-folder sizes were not collected — this is an optional extended mode." : "No temporary-file data."}</p>`);
  }
  const labels = { user_temp: "User temporary files", livekernel_dumps: "LiveKernelReports dumps" };
  const items = cleanup.map((c) => {
    const id = text(c.id);
    const label = labels[id] || text(c.label) || id || "—";
    const bits = [];
    if (num(c.size_mb) !== null) bits.push(`${fmt(c.size_mb, 1)} MB`);
    if (num(c.file_count) !== null) bits.push(`files: ${fmt(c.file_count)}`);
    if (c.truncated === true) bits.push("scan capped");
    return `<li><b>${esc(label)}</b> — ${bits.length ? bits.join(" · ") : "size not reported"}</li>`;
  }).join("");
  return techBlock("Cleanup", `<ul class="tech-list">${items}</ul>
    <p class="tech-note">Sizes are logical: this is not a promise that the same amount can be safely freed. The report does not clean anything automatically.</p>`);
}

function techDetailsHtml(data, result, modules) {
  return `<details class="tech-details">
    <summary>Show technical measurements and check status</summary>
    <div class="metrics">${metricsHtml(data)}</div>
    ${processesTechHtml(data)}
    ${thermalTechHtml(data, modules)}
    ${storageTechHtml(data)}
    ${startupTechHtml(data)}
    ${driversTechHtml(data)}
    ${cleanupTechHtml(data, modules)}
    <h3>Check status</h3>
    <ul class="modules">${modules.map((m) => `<li><span class="${m.ok === true && moduleState(m) === "ok" ? "ok" : "bad"}">${m.ok === true && moduleState(m) === "ok" ? "✓" : "!"}</span> ${esc(moduleLabel(m.id))} <small>${esc(moduleWord(m))}${num(m.duration_ms) !== null ? ` · ${fmt(m.duration_ms)} ms` : ""}</small></li>`).join("")}</ul>
  </details>`;
}

function limitsSectionHtml(result) {
  const limits = list(result.limits);
  return `<p class="section-note">This is a snapshot at check time, not continuous monitoring. It does not replace a hands-on inspection or guarantee a diagnosis; conclusions follow fixed rules.</p>
    <details class="limits-more">
      <summary>All limitations and notes (${limits.length})</summary>
      <div class="limits"><ul>${limits.map((p) => `<li>${esc(typeof p === "string" ? p : JSON.stringify(p))}</li>`).join("")}</ul></div>
      <p class="disclaimer">This is a snapshot taken during the check. The report does not replace a hands-on inspection and does not guarantee an accurate diagnosis. The collector does not request documents, passwords or browser history; technical fields may contain app names, device names and paths — review the text before sharing it.</p>
    </details>`;
}

function render(data, result, isDemo) {
  currentData = data;
  currentIsDemo = isDemo;
  resetSharePanel();
  const shareTextEl = $("share-text");
  if (shareTextEl) shareTextEl.textContent = shareSummaryText(result, isDemo);
  const model = modelName(data);
  const diag = obj(data.diagnostics);
  const modules = rows(diag.module_results);
  const okCount = modules.filter((m) => m.ok === true && moduleState(m) === "ok").length;
  const date = esc(dateRu(data.collected_at_utc));
  const dur = esc(fmt(data.duration_sec, 1));
  const cov = obj(result.coverage);

  resultTop.innerHTML = `<header class="report-head">
    <div class="report-kicker">Inspection protocol · Diagnorium</div>
    <h2>${esc(model)}</h2>
    <p class="report-meta">${isDemo ? "Example report" : "Your file"} · data was not sent</p>
    ${passportHtml(data, result, modules, okCount, date, dur)}
  </header>`;

  const findings = rows(result.findings);
  const SEVERITY_RANK = { high: 0, medium: 1, low: 2, info: 3 };
  const orderedFindings = [...findings].sort((a, b) => (SEVERITY_RANK[a.severity] ?? 9) - (SEVERITY_RANK[b.severity] ?? 9) || findingRank(a.id) - findingRank(b.id) || String(a.id).localeCompare(String(b.id)));
  const upgrades = rows(result.upgrades);
  const stillToCheck = modules.filter((m) => moduleState(m) !== "ok");

  report.innerHTML = `<div class="report-layout">
    ${reportTocHtml()}
    <div class="report-doc">
    ${summaryHtml(data, result, modules, orderedFindings, upgrades)}

    <h2 id="report-free">2. What to do first</h2>
    ${priorityPlanHtml(orderedFindings)}

    <h2 id="report-causes">3. Findings and observations</h2>
    ${findingsHtml(orderedFindings, "No clear problems were found in the available measurements. This is not a guarantee: see the limitations below.")}

    <h2 id="report-next">4. What to check next</h2>
    ${stillToCheck.length ? `<div class="limits"><ul>${stillToCheck.map((m) => `<li>${esc(moduleLabel(m.id))} — ${esc(moduleWord(m))}${m.notes && m.notes.length ? `: ${esc(m.notes.join(", "))}` : ""}</li>`).join("")}</ul></div>` : `<p class="section-note">All checks completed. Repeat the check under your usual workload for more precise conclusions.</p>`}
    ${list(cov.missing_critical).length ? `<p class="section-note">Key checks are incomplete: ${list(cov.missing_critical).map((id) => esc(moduleLabel(id))).join(", ")}.</p>` : ""}

    <h2 id="report-upgrades">5. Upgrades that make sense</h2>
    ${upgrades.length ? upgrades.map(upgradeHtml).join("") : `<p class="section-note">There are no automatic upgrade recommendations from these data. Fix free issues first and confirm the bottleneck.</p>`}

    <h2 id="report-purchases">6. Purchases that are not justified</h2>
    <div class="limits"><ul>
      <li>No RAM, storage or graphics card is picked without a confirmed bottleneck and compatibility check.</li>
      <li>Without an item under “Upgrades that make sense”, do not buy hardware from this snapshot alone.</li>
    </ul></div>

    <h2 id="report-metrics">7. Detailed technical measurements</h2>
    ${techDetailsHtml(data, result, modules)}

    <h2 id="report-limits">8. Limitations and unverified hypotheses</h2>
    ${limitsSectionHtml(result)}
    </div>
  </div>`;
  loader.hidden = true;
  resultSec.hidden = false;
  if (reportReview) {
    const reviewForm = reportReview.querySelector("[data-audit-form]");
    if (reviewForm) {
      reviewForm._diagnoriumReportFile = isDemo ? null : currentReportFile;
      reviewForm.classList.remove("is-sent");
      reviewForm.reset();
      const reviewStatus = reviewForm.querySelector(".audit-form-status");
      if (reviewStatus) {
        reviewStatus.textContent = "";
        reviewStatus.classList.remove("is-ok", "is-error", "is-success");
      }
    }
    reportReview.hidden = isDemo;
  }
  const auditAside = document.querySelector(".report-audit");
  if (auditAside) auditAside.hidden = isDemo;
  window.scrollTo({ top: 0, behavior: "smooth" });
}

function showError(message) {
  errorBox.textContent = message;
  errorBox.hidden = !message;
  if (message) errorBox.scrollIntoView({ block: "center", behavior: "smooth" });
}

function reset() {
  loadSequence++;
  if (demoController) { try { demoController.abort(); } catch {} demoController = null; }
  report.innerHTML = "";
  resultTop.innerHTML = "";
  currentReportFile = null;
  currentData = null;
  currentIsDemo = false;
  resetSharePanel();
  if (reportReview) reportReview.hidden = true;
  resultSec.hidden = true;
  loader.hidden = false;
  errorBox.hidden = true;
  fileInput.value = "";
  fileName.textContent = "";
  window.scrollTo({ top: 0, behavior: "smooth" });
}

function standaloneReportHtml() {
  if (!currentData) return Promise.resolve("");
  const english = /^en/i.test(document.documentElement.lang || "");
  const copy = english
    ? { tech: "Technical data for a specialist or AI", raw: "Source JSON", footer: "Saved from the local Diagnorium report page" }
    : { tech: "Technical data for a specialist or AI", raw: "Source JSON", footer: "Saved from the local Diagnorium report page" };
  const cssLink = Array.from(document.querySelectorAll('link[rel="stylesheet"]')).find((link) => /report\.css/.test(link.href));
  return fetch(cssLink ? cssLink.href : "report.css").then((response) => response.text()).then((css) => {
    const root = resultSec.cloneNode(true);
    root.hidden = false;
    root.removeAttribute("aria-live");
    ["report-review", "report-audit", "report-alt", "after-report", "share-panel"].forEach((cls) => {
      root.querySelectorAll("." + cls).forEach((node) => node.remove());
    });
    const doc = root.querySelector(".report-doc");
    if (doc) {
      const tech = document.createElement("details");
      tech.className = "share-tech";
      const summary = document.createElement("summary");
      summary.textContent = copy.tech;
      const body = document.createElement("div");
      body.className = "share-tech-body";
      let capture = false;
      for (const node of Array.from(doc.children)) {
        if (node.id === "report-metrics") capture = true;
        if (capture) body.appendChild(node);
      }
      tech.append(summary, body);
      const raw = document.createElement("details");
      raw.className = "share-raw";
      const rawSummary = document.createElement("summary");
      rawSummary.textContent = copy.raw;
      const pre = document.createElement("pre");
      pre.textContent = JSON.stringify(currentData, null, 2);
      raw.append(rawSummary, pre);
      body.appendChild(raw);
      doc.appendChild(tech);
    }
    const serialized = JSON.stringify(currentData).replace(/</g, "\\u003c").replace(/\u2028/g, "\\u2028").replace(/\u2029/g, "\\u2029");
    const title = (root.querySelector(".report-head h2") || {}).textContent || "Diagnorium";
    const screenCss = css.replace(/@import\s+[^;]+;\s*/g, "") + `\n.share-tech{margin:34px 0 0;padding-top:13px;border-top:1px solid var(--line)}\n.share-tech>summary{cursor:pointer;font-size:22px;font-weight:650}\n.share-tech-body{margin-top:14px}\n.share-raw>summary{cursor:pointer;margin-top:20px;font-weight:650}\n.share-raw pre{max-height:55vh;overflow:auto;padding:12px;border:1px solid var(--line);background:var(--card2);font-family:var(--mono);font-size:11px;line-height:1.45;white-space:pre-wrap;overflow-wrap:anywhere}\n@media print{details.share-tech>summary{display:none}.share-tech-body{display:block!important}}\n`;
    const detailsScript = '<script>(function(){function openTarget(id){var el=document.getElementById(id);if(!el)return;var n=el;while(n){if(n.tagName==="DETAILS")n.open=true;n=n.parentElement;}var next=el.nextElementSibling;if(next&&next.tagName==="DETAILS")next.open=true;}document.addEventListener("click",function(e){var a=e.target&&e.target.closest?e.target.closest(\'a[href^="#"]\'):null;if(a)openTarget((a.getAttribute("href")||"").slice(1));});addEventListener("beforeprint",function(){document.querySelectorAll("details").forEach(function(d){d.open=true;});});})();</script>';
    return '<!doctype html>\n<html lang="' + esc(document.documentElement.lang || "ru") + '">\n<head>\n<meta charset="utf-8">\n<meta name="viewport" content="width=device-width, initial-scale=1">\n<meta name="referrer" content="no-referrer">\n<link rel="icon" href="data:,">\n<title>' + esc(title) + ' — Diagnorium</title>\n<base href="' + esc(new URL("./", location.href).href) + '">\n<style>' + screenCss + '</style>\n</head>\n<body>\n<div class="wrap">\n' + root.outerHTML + '\n<footer class="footer"><span>Diagnorium</span><span>' + esc(copy.footer) + '</span></footer>\n</div>\n<script type="application/json" id="diagnorium-data">' + serialized + '</script>\n' + detailsScript + '\n</body>\n</html>\n';
  });
}

async function downloadStandaloneReport() {
  try {
    const html = await standaloneReportHtml();
    if (!html) return;
    const blob = new Blob([html], { type: "text/html;charset=utf-8" });
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = "diagnorium-report.html";
    document.body.appendChild(a);
    a.click();
    a.remove();
    setTimeout(() => URL.revokeObjectURL(url), 1000);
  } catch (err) {
    if (window.console && console.warn) console.warn("Could not prepare the standalone report:", err && err.message);
  }
}

// --- Share result: aggregate facts only (no computer name, paths or process names) ---
function reportIsEnglish() {
  return /^en/i.test((document.documentElement && document.documentElement.lang) || "");
}

function shareFacts(result) {
  const cov = obj(result.coverage);
  const findings = rows(result.findings);
  return {
    ok: num(cov.ok) ?? 0,
    expected: num(cov.expected) ?? 0,
    findings: findings.length,
    high: findings.filter((f) => f.severity === "high").length,
    good: cov.level === "good" || cov.level === "good_with_gaps",
  };
}

function shareLandingUrl(isDemo, english = reportIsEnglish()) {
  const base = english ? "https://diagnorium.com/en/" : "https://diagnorium.ru/";
  const page = isDemo ? "report/?demo=1" : "";
  const sep = page ? "&" : "?";
  return base + page + sep + "utm_source=share_result&utm_medium=referral&utm_campaign=" + (isDemo ? "demo" : "report");
}

function shareSummaryText(result, isDemo, english = reportIsEnglish()) {
  const f = shareFacts(result);
  const parts = [];
  parts.push(f.expected ? `${f.ok} of ${f.expected} checks` : `${f.ok} checks`);
  parts.push(`findings: ${f.findings}`);
  if (f.high) parts.push(`high priority: ${f.high}`);
  const intro = isDemo ? "Diagnorium example report" : "A computer check with Diagnorium";
  return `${intro}: ${parts.join(", ")}. Check first, buy later. Free, no installation: ${shareLandingUrl(isDemo, true)}`;
}

function shareCardModel(result, isDemo, english = reportIsEnglish()) {
  const f = shareFacts(result);
  let headline;
  if (f.high > 0) headline = "There is something to check";
  else if (!f.good) headline = "The check is incomplete";
  else if (!f.findings) headline = "No obvious problems found";
  else headline = "Worth a closer look";
  return {
    kicker: isDemo ? "EXAMPLE REPORT" : "COMPUTER CHECK",
    headline,
    checksValue: `${f.ok} / ${f.expected || f.ok}`,
    checksLabel: "checks",
    findingsValue: String(f.findings),
    findingsLabel: "findings",
    highValue: String(f.high),
    highLabel: "high priority",
    tagline: "Check first. Buy later.",
    note: "Free. No installation. One snapshot, not a diagnosis.",
    site: "diagnorium.com/en",
  };
}

function drawShareCard(model) {
  const canvas = document.createElement("canvas");
  canvas.width = 1200; canvas.height = 630;
  const ctx = canvas.getContext("2d");
  if (!ctx) return canvas;
  const W = 1200, H = 630, M = 72;
  const ink = "#13211C", paper = "#F2F5EF", accent = "#125E52", signalInk = "#A83C1B", muted = "#52635A", line = "#CFD9D2";
  const sans = '"Golos Text", -apple-system, "Segoe UI", Arial, sans-serif';
  const mono = '"JetBrains Mono", ui-monospace, Consolas, monospace';
  ctx.fillStyle = paper; ctx.fillRect(0, 0, W, H);
  ctx.fillStyle = accent; ctx.fillRect(0, 0, W, 18);
  ctx.strokeStyle = line; ctx.lineWidth = 2; ctx.strokeRect(26, 26, W - 52, H - 52);
  ctx.fillStyle = ink; ctx.fillRect(M, 58, 52, 52);
  ctx.fillStyle = "#fff"; ctx.font = `700 39px ${sans}`; ctx.textBaseline = "middle"; ctx.textAlign = "center"; ctx.fillText("D", M + 26, 85);
  ctx.fillStyle = ink; ctx.textAlign = "left"; ctx.textBaseline = "alphabetic"; ctx.font = `700 30px ${sans}`; ctx.fillText("Diagnorium", M + 72, 94);
  ctx.textAlign = "right"; ctx.font = `500 18px ${mono}`; ctx.fillText(model.kicker, W - M, 91);
  ctx.strokeStyle = line; ctx.lineWidth = 1.5; ctx.beginPath(); ctx.moveTo(M, 132); ctx.lineTo(W - M, 132); ctx.stroke();
  ctx.textAlign = "left"; ctx.fillStyle = ink;
  let hs = 86;
  for (; hs >= 46; hs -= 2) {
    ctx.font = `700 ${hs}px ${sans}`;
    if (ctx.measureText(model.headline).width <= W - 2 * M) break;
  }
  ctx.fillText(model.headline, M, 258);
  ctx.fillStyle = accent; ctx.fillRect(M, 286, 280, 12);
  const cols = [[M, model.checksValue, model.checksLabel], [M + 330, model.findingsValue, model.findingsLabel], [M + 650, model.highValue, model.highLabel]];
  const high = parseInt(model.highValue, 10) || 0;
  cols.forEach(([x, value, label], i) => {
    ctx.fillStyle = i === 2 && high > 0 ? signalInk : ink; ctx.textAlign = "left"; ctx.font = `500 54px ${mono}`; ctx.fillText(value, x, 405);
    ctx.fillStyle = muted; ctx.font = `400 20px ${sans}`; ctx.fillText(label, x, 436);
  });
  ctx.strokeStyle = line; ctx.beginPath(); ctx.moveTo(M, 478); ctx.lineTo(W - M, 478); ctx.stroke();
  ctx.fillStyle = ink; ctx.font = `700 34px ${sans}`; ctx.textAlign = "left"; ctx.fillText(model.tagline, M, 541);
  ctx.font = `500 24px ${mono}`; ctx.textAlign = "right"; ctx.fillText(model.site, W - M, 541);
  ctx.fillStyle = muted; ctx.font = `400 17px ${sans}`; ctx.textAlign = "left"; ctx.fillText(model.note, M, 585);
  return canvas;
}
function shareCardBlob() {
  return new Promise((resolve, reject) => {
    try {
      const canvas = drawShareCard(shareCardModel(analyze(currentData), currentIsDemo));
      if (!canvas.toBlob) return reject(new Error("toBlob is unavailable"));
      canvas.toBlob((blob) => blob ? resolve(blob) : reject(new Error("empty card")), "image/png");
    } catch (e) { reject(e); }
  });
}

function setShareStatus(message) {
  const el = $("share-status");
  if (el) el.textContent = message;
}

function openSharePanel() {
  const panel = $("share-panel");
  if (!panel) return;
  panel.hidden = false;
  const btn = $("share-result");
  if (btn) btn.setAttribute("aria-expanded", "true");
  $("share-text").scrollIntoView({ block: "nearest", behavior: "smooth" });
}

function closeSharePanel() {
  const panel = $("share-panel");
  if (panel) panel.hidden = true;
  const btn = $("share-result");
  if (btn) btn.setAttribute("aria-expanded", "false");
}

function resetSharePanel() {
  closeSharePanel();
  const preview = $("share-preview");
  if (preview) { preview.hidden = true; preview.src = ""; }
  setShareStatus("");
}

async function copyShareText() {
  const value = ($("share-text").textContent || "").trim();
  if (!value) return;
  try {
    if (typeof navigator !== "undefined" && navigator.clipboard && navigator.clipboard.writeText) {
      await navigator.clipboard.writeText(value);
    } else {
      const ta = document.createElement("textarea");
      ta.value = value; ta.setAttribute("readonly", ""); ta.style = "position:fixed;left:-9999px;top:0";
      document.body.appendChild(ta); ta.select();
      const ok = document.execCommand && document.execCommand("copy");
      ta.remove();
      if (!ok) throw new Error("copy failed");
    }
    setShareStatus("Text copied. Paste it into a chat or post.");
  } catch (e) {
    setShareStatus("Could not copy automatically. Select the text above and copy it manually.");
  }
}

async function nativeShareResult() {
  const value = ($("share-text").textContent || "").trim();
  if (!value) return;
  if (typeof navigator !== "undefined" && navigator.share) {
    try {
      await navigator.share({ title: currentIsDemo ? "Diagnorium example report" : "Diagnorium computer check", text: value });
      setShareStatus("The share dialog was opened.");
      return;
    } catch (e) {
      if (e && e.name === "AbortError") return;
    }
  }
  await copyShareText();
}

async function downloadShareCard() {
  if (!currentData) return;
  setShareStatus("Building the card…");
  try {
    const blob = await shareCardBlob();
    const preview = $("share-preview");
    if (preview) {
      // CSP allows data: but not blob: in img-src; preview uses a data URL, download uses the blob.
      const dataUrl = await new Promise((resolve) => {
        try {
          const fr = new FileReader();
          fr.onload = () => resolve(typeof fr.result === "string" ? fr.result : "");
          fr.onerror = () => resolve("");
          fr.readAsDataURL(blob);
        } catch (e) { resolve(""); }
      });
      if (dataUrl) { preview.src = dataUrl; preview.hidden = false; }
    }
    const a = document.createElement("a");
    const tmp = URL.createObjectURL(blob);
    a.href = tmp; a.download = currentIsDemo ? "diagnorium-example.png" : "diagnorium-result.png";
    document.body.appendChild(a); a.click(); a.remove();
    setTimeout(() => URL.revokeObjectURL(tmp), 1000);
    setShareStatus("Card saved. It contains only aggregate numbers.");
  } catch (e) {
    setShareStatus("Could not build the card. Try again or share the text.");
  }
}

function validateData(data) {
  if (!data || typeof data !== "object" || Array.isArray(data)) throw new Error("The file does not contain a JSON object.");
  if (data.schema_version !== "0.2") throw new Error("Unknown report version. A Diagnorium report using report schema 0.2 is required.");
  if (!data.diagnostics || !Array.isArray(data.diagnostics.module_results) || !data.diagnostics.module_results.length) {
    throw new Error("This is not a Diagnorium report: no check results found.");
  }
  const allowed = new Set(["ok", "partial", "error", "timeout", "skipped"]);
  for (const m of data.diagnostics.module_results) {
    if (!m || typeof m !== "object" || Array.isArray(m) || typeof m.id !== "string" || !m.id || typeof m.ok !== "boolean") {
      throw new Error("The report has an invalid diagnostics.module_results entry.");
    }
    if (m.status !== undefined && (typeof m.status !== "string" || !allowed.has(m.status))) throw new Error("The report contains an unknown module status.");
  }
  const ids = data.diagnostics.module_results.map((m) => m.id);
  if (new Set(ids).size !== ids.length) throw new Error("The report contains duplicate module identifiers.");
  if (ids.length !== EXPECTED_MODULE_IDS.length) throw new Error("Expected 15 modules — one for each required identifier.");
  const missingIds = EXPECTED_MODULE_IDS.filter((id) => !ids.includes(id));
  if (missingIds.length) throw new Error("Incomplete report: missing module results " + missingIds.join(", ") + ".");
  if (!Array.isArray(data.diagnostics.errors)) throw new Error("Incomplete report: diagnostics.errors must be an array.");
  const stateById = new Map(data.diagnostics.module_results.map((m) => [m.id, m]));
  const blockSpecs = [
    ["system.model", "system", "object"], ["bios.summary", "bios", "object"], ["os.summary", "os", "object"],
    ["cpu.summary", "cpu", "object"], ["memory.usage", "memory", "object"], ["gpu.summary", "gpus", "array"],
    ["volumes.summary", "volumes", "array"], ["storage.health", "disks", "array"], ["startup.inventory", "startup", "object"],
    ["processes.snapshot", "processes", "object"], ["events.summary", "events", "object"],
    ["drivers.display_net", "drivers", "array"], ["security.antivirus", "antivirus", "array"],
    ["thermal.acpi", "thermal", "object"], ["cleanup.sizes", "cleanup", "array"],
  ];
  for (const [id, key, kind] of blockSpecs) {
    const module = stateById.get(id);
    const ok = module && module.ok === true && (module.status === undefined || module.status === "ok");
    const value = data[key];
    if (value === null || value === undefined) {
      // A failed module may produce null/missing data. The report stays viewable
      // with coverage limitations; only a successful module must have its block.
      if (ok) throw new Error(`Incomplete report: module ${id} says “ok” but block ${key} is missing.`);
      continue;
    }
    if (kind === "array") {
      if (!Array.isArray(value)) throw new Error(`Incomplete report: ${key} must be an array or null.`);
    } else if (typeof value !== "object" || Array.isArray(value)) {
      throw new Error(`Incomplete report: ${key} must be an object or null.`);
    }
  }
  const caps = { gpus: 16, volumes: 64, disks: 64, drivers: 40, antivirus: 32, cleanup: 16 };
  for (const [key, max] of Object.entries(caps)) {
    if (Array.isArray(data[key]) && data[key].length > max) throw new Error(`Too many records in ${key} (maximum ${max}).`);
  }
  if (data.events && typeof data.events === "object" && !Array.isArray(data.events)) {
    for (const [key, max] of [["bugchecks", 1000], ["whea", 1000], ["app_hangs", 1000], ["update_failures", 1000], ["system_error_groups", 100]]) {
      if (Array.isArray(data.events[key]) && data.events[key].length > max) throw new Error(`Too many records in events.${key}.`);
    }
  }
  return true;
}

async function loadFromFile(file) {
  const seq = ++loadSequence;
  if (demoController) { try { demoController.abort(); } catch {} demoController = null; }
  showError("");
  fileName.textContent = `Selected file: ${file.name}`;
  try {
    if (typeof file.size === "number" && file.size > MAX_FILE_BYTES) throw new Error("The file is larger than 5 MB — this report is not supported.");
    const text = await file.text();
    if (seq !== loadSequence) return;
    let data;
    try { data = JSON.parse(text); } catch {
      const match = text.match(/<script[^>]*id=["']diagnorium-data["'][^>]*>([\s\S]*?)<\/script>/i);
      if (!match) throw new Error("Could not parse the file. Use the collector JSON or a saved Diagnorium HTML report.");
      try { data = JSON.parse(match[1]); } catch { throw new Error("Could not parse the file. Use the collector JSON or a saved Diagnorium HTML report."); }
    }
    validateData(data);
    currentReportFile = /\.html$/i.test(file.name || "") ? new File([JSON.stringify(data)], "diagnorium-report.json", { type: "application/json" }) : file;
    render(data, analyze(data), false);
  } catch (e) {
    if (seq === loadSequence) showError(e.message || String(e));
  }
}

fileInput.addEventListener("change", () => {
  if (fileInput.files && fileInput.files[0]) loadFromFile(fileInput.files[0]);
});
for (const evt of ["dragenter", "dragover"]) {
  drop.addEventListener(evt, (e) => { e.preventDefault(); drop.classList.add("dragover"); });
}
for (const evt of ["dragleave", "dragend"]) {
  drop.addEventListener(evt, () => drop.classList.remove("dragover"));
}
drop.addEventListener("drop", (e) => {
  e.preventDefault(); drop.classList.remove("dragover");
  const f = e.dataTransfer && e.dataTransfer.files && e.dataTransfer.files[0];
  if (f) loadFromFile(f);
});

$("again").addEventListener("click", reset);
function openDetailsForTarget(id) {
  if (!id || typeof document !== "object" || typeof document.getElementById !== "function") return;
  const el = document.getElementById(id);
  if (!el) return;
  let node = el;
  while (node) {
    if (node.tagName === "DETAILS" && "open" in node) node.open = true;
    node = node.parentElement;
  }
  // Links to section headings open the matching technical/limits block.
  const next = el.nextElementSibling;
  if (next && next.tagName === "DETAILS") next.open = true;
}
function openAllReportDetails() {
  if (typeof document !== "object" || typeof document.querySelectorAll !== "function") return;
  document.querySelectorAll("details").forEach((d) => { d.open = true; });
}
$("print").addEventListener("click", () => { openAllReportDetails(); window.print(); });
$("download-html").addEventListener("click", downloadStandaloneReport);
$("share-result").addEventListener("click", openSharePanel);
$("share-close").addEventListener("click", closeSharePanel);
$("share-copy").addEventListener("click", copyShareText);
$("share-native").addEventListener("click", nativeShareResult);
$("share-card").addEventListener("click", downloadShareCard);

// Open <details> when a TOC or inline link points inside them (passport,
// technical measurements, limits) and before printing the report.
if (typeof document === "object" && typeof document.addEventListener === "function") {
  document.addEventListener("click", (e) => {
    const a = e.target && e.target.closest ? e.target.closest('a[href^="#"]') : null;
    if (!a) return;
    openDetailsForTarget((a.getAttribute("href") || "").slice(1));
  });
}
if (typeof window === "object" && typeof window.addEventListener === "function") {
  window.addEventListener("beforeprint", openAllReportDetails);
  window.addEventListener("hashchange", () => openDetailsForTarget((location.hash || "").slice(1)));
  if (location.hash) openDetailsForTarget(location.hash.slice(1));
}

async function loadDemo() {
  const seq = ++loadSequence;
  showError("");
  demoController = typeof AbortController !== "undefined" ? new AbortController() : null;
  try {
    const r = await fetch("../../demo.json", { cache: "no-store", ...(demoController ? { signal: demoController.signal } : {}) });
    if (!r.ok) throw new Error("Could not load the example.");
    const data = await r.json();
    if (seq !== loadSequence) return;
    validateData(data);
    currentReportFile = null;
    fileName.textContent = "Example report loaded";
    render(data, analyze(data), true);
  } catch (e) {
    if (seq === loadSequence) showError(e.message || String(e));
  }
}


async function loadFromHash() {
  const h = location.hash || "";
  let m = h.match(/^#reportz=([A-Za-z0-9_-]+)$/);
  let compressed = !!m;
  if (!m) m = h.match(/^#report=([A-Za-z0-9_-]+)$/);
  if (!m) return false;
  try {
    let b64 = m[1].replace(/-/g, "+").replace(/_/g, "/");
    b64 += "=".repeat((4 - (b64.length % 4)) % 4);
    let bytes = Uint8Array.from(atob(b64), (c) => c.charCodeAt(0));
    if (compressed) {
      if (typeof DecompressionStream !== "function") throw new Error("Compressed reports are not supported");
      bytes = new Uint8Array(await new Response(new Blob([bytes]).stream().pipeThrough(new DecompressionStream("gzip"))).arrayBuffer());
    }
    const data = JSON.parse(new TextDecoder().decode(bytes));
    validateData(data);
    currentReportFile = new File([JSON.stringify(data)], "diagnorium-report.json", { type: "application/json" });
    fileName.textContent = "Report opened from a local file";
    render(data, analyze(data), false);
    history.replaceState(null, "", location.pathname + location.search);
    return true;
  } catch (e) {
    showError("Could not open the report from the link. Choose the JSON file manually.");
    return false;
  }
}

// Default: the demo with ?demo=1, or a report passed by the local EXE in the URL fragment.
const q = new URLSearchParams(location.search);
if (q.get("demo") === "1") loadDemo();
else if (/^#reportz?=/.test(location.hash || "")) loadFromHash();
