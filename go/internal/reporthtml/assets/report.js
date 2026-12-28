import { analyze } from "../assets/analyzer.js";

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
  let [a, b] = Math.abs(n).toFixed(digits).split(".");
  a = a.replace(/\B(?=(\d{3})+(?!\d))/g, " ");
  let s = digits ? a + "," + b : a;
  return n < 0 ? "−" + s : s;
};
const dateRu = (iso) => {
  if (!iso) return "—";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return String(iso);
  return d.toLocaleString("ru-RU", { timeZone: "Europe/Moscow", day: "2-digit", month: "2-digit", year: "numeric", hour: "2-digit", minute: "2-digit" }) + " МСК";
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
  return (maker + " " + model).trim() || "Компьютер";
};
const moduleLabel = (id) => ({
  "system.model": "Модель компьютера", "bios.summary": "BIOS", "os.summary": "Операционная система",
  "cpu.summary": "Процессор", "memory.usage": "Память и файл подкачки", "gpu.summary": "Видеокарты",
  "volumes.summary": "Диски и место", "storage.health": "Состояние дисков", "startup.inventory": "Автозагрузка",
  "processes.snapshot": "Запущенные процессы", "events.summary": "Журнал событий", "drivers.display_net": "Драйверы видеокарты и сети",
  "security.antivirus": "Защита от вирусов", "thermal.acpi": "Датчики температуры", "cleanup.sizes": "Размер временных файлов",
}[id] || id);
const moduleState = (m) => {
  if (typeof m.status === "string" && m.status) return m.status;
  return m.ok === true ? "ok" : "error";
};
const moduleWord = (m) => ({ ok: "выполнена", partial: "выполнена частично", error: "ошибка", timeout: "не уложилась в лимит", skipped: "пропущена", invalid: "некорректный статус" }[moduleState(m)] || moduleState(m));
const plural = (n, one, few, many) => {
  const mod100 = Math.abs(n) % 100;
  const mod10 = mod100 % 10;
  if (mod100 >= 11 && mod100 <= 14) return many;
  if (mod10 === 1) return one;
  if (mod10 >= 2 && mod10 <= 4) return few;
  return many;
};
const moduleOk = (modules, id) => modules.some((m) => m.id === id && m.ok === true && moduleState(m) === "ok");
const findFinding = (items, id) => (Array.isArray(items) ? items.find((f) => f && f.id === id) : null) || null;
const dateDay = (iso) => {
  if (!iso) return "—";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return String(iso);
  return d.toLocaleDateString("ru-RU", { timeZone: "Europe/Moscow", day: "2-digit", month: "2-digit" });
};

function metricsHtml(data) {
  const out = [];
  const add = (label, value) => out.push(`<div class="metric"><span>${esc(label)}</span><strong>${esc(value)}</strong></div>`);
  const os = obj(data.os), cpu = obj(data.cpu), mem = obj(data.memory), vols = rows(data.volumes);
  if (os.caption) add("Система", `${os.caption}${os.build ? ` (build ${os.build})` : ""}`);
  if (cpu.name) add("Процессор", `${cpu.name}; ядер: ${cpu.cores ?? "—"}, потоков: ${cpu.logical_processors ?? "—"}${num(cpu.load_percent) !== null ? `, загрузка ${fmt(cpu.load_percent)}%` : ""}`);
  if (num(mem.total_mb) !== null) add("Оперативная память", `${fmt(num(mem.total_mb) / 1024, 1)} ГБ; свободно ${fmt(mem.available_mb)} МБ; занято ${fmt(mem.load_percent, 1)}%`);
  const sysDrive = normDrive(os.system_drive);
  if (sysDrive) {
    const sv = vols.find((v) => normDrive(v.drive_letter) === sysDrive);
    if (sv) add(`Системный диск ${sysDrive}`, `${sv.media_type || "тип неизвестен"}; свободно ${fmt(sv.free_gb, 1)} ГБ (${fmt(sv.free_percent, 1)}%)`);
  }
  const pfs = rows(mem.pagefiles);
  if (pfs[0]) add("Файл подкачки", `${pfs[0].name || "—"}; ${fmt(pfs[0].allocated_mb)} МБ`);
  const gpus = rows(data.gpus);
  if (gpus.length) add("Видеокарты", gpus.map((g) => g.name).filter(Boolean).join("; "));
  if (typeof data.elevated === "boolean") add("Права доступа", data.elevated ? "администратор" : "без администратора");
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
  if (HYPOTHESIS_FINDING_IDS.has(f.id)) return "Предположение";
  if (OBSERVATION_FINDING_IDS.has(f.id)) return "Наблюдение";
  return "Подтверждённый факт";
}

// One finding — one explanation, one action, one way to check it. Technical
// evidence moves into a <details> block so the quick layer stays readable.
const FINDING_CHECKS = {
  disk_health: "Сначала сделайте резервную копию важных файлов; затем проверьте накопитель в «Управлении дисками» Windows или отдельной утилитой.",
  memory_pressure: "Диспетчер задач → «Производительность» → «Память»; повторите проверку под нагрузкой.",
  pagefile_on_hdd: "Параметры → Система → О системе → «Дополнительные параметры системы» → «Виртуальная память».",
  low_disk_space: "Проводник → «Этот компьютер»: посмотрите, какие папки занимают место на системном диске.",
  bugchecks: "Просмотр событий → «Система»: проверьте, повторяется ли код после обновления драйверов.",
  whea: "Просмотр событий → «Система» → WHEA-Logger: проверьте код и дату; повторяются ли события после обновлений.",
  unexpected_shutdowns: "Просмотр событий → «Система» → EventLog 6008 и Kernel-Power 41: проверьте даты и питание.",
  app_hangs: "Просмотр событий → «Журналы приложений» → Application Hang 1002: какая программа зависает.",
  update_failures: "Параметры → Центр обновления Windows → «Проверить наличие обновлений».",
  old_gpu_drivers: "Сайт производителя: сравните версию драйвера видеокарты с установленной.",
  old_bios: "Сайт производителя: точная модель и список исправлений BIOS.",
  many_startup: "Диспетчер задач → «Автозагрузка»: отключите понятные ненужные программы; инструкция выше.",
  livekernel_dumps: "Проводник → C:\\Windows\\LiveKernelReports: размер и дата файлов.",
};
const CHECK_FALLBACK = "Повторите проверку и сравните результат с этим отчётом.";

function findingHtml(f, i) {
  const sev = esc(f.severity || "info");
  const evidence = list(f.evidence).length ? list(f.evidence).map((e) => `<li>${esc(typeof e === "string" ? e : JSON.stringify(e))}</li>`).join("") : "<li>—</li>";
  const priority = esc(String(f.severity_label || "").replace(/\s+(?:приоритет|priority)$/i, ""));
  const check = FINDING_CHECKS[f.id] || CHECK_FALLBACK;
  return `<article class="finding ${sev}" id="finding-${esc(f.id)}">
    <div class="f-head"><span class="f-num">Находка ${String(i + 1).padStart(2, "0")}</span></div>
    <h3>${esc(f.title)}</h3>
    <dl class="f-meta">
      <div class="f-priority"><dt>Приоритет:</dt><dd>${priority}</dd></div>
      <div><dt>Вид вывода:</dt><dd>${esc(claimLabel(f))}</dd></div>
    </dl>
    <p class="f-explain">${esc(f.summary)}</p>
    <div class="f-action"><b>Что сделать:</b> ${esc(f.recommendation)}</div>
    <p class="f-check"><b>Как проверить:</b> ${esc(check)}</p>
    <details class="evidence-box"><summary>Что это подтверждает</summary><ul>${evidence}</ul></details>
  </article>`;
}

function upgradeHtml(u) {
  return `<details class="upgrade">
    <summary><span class="prio">${esc(u.priority || "Проверить вручную")}</span><span class="upgrade-title">${esc(u.title || "")}</span></summary>
    <p class="upgrade-action">${esc(u.action || "")}</p>
    <p class="why">${esc(u.why || "")}</p>
    <p class="price">${esc(u.price_hint || "")}</p>
  </details>`;
}

function findingsHtml(items, emptyText) {
  return items.length ? items.map(findingHtml).join("") : `<p class="section-note">${esc(emptyText)}</p>`;
}

const REPORT_TOC = [
  ["passport", "Паспорт устройства"],
  ["report-summary", "Краткое заключение"],
  ["report-free", "Что делать в первую очередь"],
  ["report-causes", "Обнаруженные проблемы и наблюдения"],
  ["report-next", "Что стоит проверить дополнительно"],
  ["report-upgrades", "Что имеет смысл обновить"],
  ["report-purchases", "Что покупать не стоит"],
  ["report-metrics", "Подробные технические измерения"],
  ["report-limits", "Ограничения и непроверенные гипотезы"],
];

function reportTocHtml() {
  return `<nav class="report-toc" aria-label="Содержание отчёта">
    <div class="toc-title">Содержание</div>
    <ul class="toc-list">${REPORT_TOC.map(([id, label], i) => `<li><a href="#${id}"><span class="toc-num">${String(i).padStart(2, "0")}</span><span>${esc(label)}</span></a></li>`).join("")}</ul>
  </nav>`;
}

function passportHtml(data, result, modules, okCount, date, dur) {
  const os = obj(data.os), cpu = obj(data.cpu), mem = obj(data.memory), vols = rows(data.volumes);
  const sysDrive = normDrive(os.system_drive);
  const sysVol = sysDrive ? vols.find((v) => normDrive(v.drive_letter) === sysDrive) : null;
  const osLabel = [os.caption, os.build ? `build ${os.build}` : ""].filter(Boolean).join(" · ") || "—";
  const memLabel = num(mem.total_mb) !== null ? `${fmt(num(mem.total_mb) / 1024, 1)} ГБ · занято ${fmt(mem.load_percent, 1)}%` : "—";
  const diskLabel = sysVol ? `${sysDrive} · ${sysVol.media_type || "тип неизвестен"} · ${fmt(sysVol.free_gb, 1)} ГБ свободно (${fmt(sysVol.free_percent, 1)}%)` : "—";
  const fields = [
    ["Операционная система", osLabel],
    ["Процессор", cpu.name || "—"],
    ["Оперативная память", memLabel],
    ["Системный диск", diskLabel],
    ["Дата проверки", `${date} · ${dur} с`],
    ["Проверки", `${okCount} из ${modules.length}`],
    ["Права доступа", typeof data.elevated === "boolean" ? (data.elevated ? "администратор" : "без администратора") : "—"],
    ["Версия правил", result.rules_version || "—"],
  ];
  const compact = [os.caption || "—", `${okCount} из ${modules.length}`, String(date).split(",")[0]].join(" · ");
  return `<details class="passport-details" id="passport-details">
    <summary class="passport-summary"><span class="passport-summary-title">Паспорт устройства</span><span class="passport-summary-meta">${esc(compact)}</span></summary>
    <section class="passport" id="passport" aria-labelledby="passport-title">
      <div class="passport-head"><h3 id="passport-title">Паспорт устройства</h3><span class="passport-note">снимок на момент проверки</span></div>
      <dl class="passport-grid">${fields.map(([k, v]) => `<div><dt>${esc(k)}</dt><dd>${esc(v)}</dd></div>`).join("")}</dl>
    </section>
  </details>`;
}

function omarchyFirstHtml(data) {
  const sys = obj(data.system), os = obj(data.os), mem = obj(data.memory);
  const memTotal = num(mem.total_mb), memAvail = num(mem.available_mb), memLoad = num(mem.load_percent);
  const id = `${text(sys.manufacturer)} ${text(sys.model)}`.toUpperCase();
  const lenovo81ut = /81UT|S145-15API/.test(id);
  const bootKey = lenovo81ut ? '<kbd>F12</kbd> (или <kbd>Fn+F12</kbd>)' : '<kbd>F12</kbd> или <kbd>Fn+F12</kbd>; на других ноутбуках клавиша зависит от модели';
  const setupKey = lenovo81ut ? '<kbd>F2</kbd> (или <kbd>Fn+F2</kbd>)' : '<kbd>F2</kbd> или <kbd>Fn+F2</kbd>';
  const memory = memTotal !== null
    ? `Установлено ${fmt(memTotal / 1024, 1)} ГБ ОЗУ${memAvail !== null ? `, свободно ${fmt(memAvail)} МБ` : ""}${memLoad !== null ? ` (занято ${fmt(memLoad, 1)}%)` : ""}.`
    : "Свободной памяти на момент проверки мало.";
  const volumes = rows(data.volumes);
  const roomy = volumes.filter((v) => /^[A-Z]:$/.test(String(v.drive_letter || "").toUpperCase()) && num(v.free_gb) !== null && num(v.free_gb) >= 80)
    .sort((a, b) => num(b.free_gb) - num(a.free_gb))[0];
  const spaceHint = roomy ? ` На этом ПК много свободного места на ${esc(String(roomy.drive_letter).toUpperCase())} — можно отдать под Omarchy 80–100 ГБ.` : "";
  return `<section class="omarchy-first" id="omarchy">
    <div class="omarchy-kicker">Первый шаг — бесплатно</div>
    <h2 class="omarchy-title">Сначала попробуйте Omarchy — возможно, апгрейд не понадобится</h2>
    <p>В отчёте: <b>${esc(os.caption || "Windows 10")}</b>${os.build ? ` (build ${esc(os.build)})` : ""}. ${memory} Обычная поддержка Windows 10 завершилась 14.10.2025, а покупка памяти — расходы. <b>Сначала попробуйте бесплатную Omarchy</b>: на таком объёме памяти она может подойти лучше, чем Windows.</p>
    <p>Omarchy — не апгрейд: она не добавит ОЗУ и не ускорит HDD. Это альтернативная ОС. Если нужны программы Windows, поставьте её рядом с Windows (двойная загрузка). <a href="../beyond-windows/#ram-or-omarchy">Сравнение двух путей →</a></p>
    <div class="omarchy-warning"><b>Сначала сохраните всё важное</b> на внешний диск. Запись ISO на флешку удалит всё, что на ней было. <b>Full disk install удалит все данные на выбранном диске.</b> Для установки рядом с Windows выбирай Free space install и заранее оставь 80–100 ГБ неразмеченного места. При сомнении остановитесь.</div>
    <ol class="omarchy-steps">
      <li><b>Возьмите флешку 8–16 ГБ</b> (лучше 16; данные с неё удалятся).</li>
      <li><b>Выполните в PowerShell одну команду:</b>
        <pre><code>irm https://diagnorium.ru/omarchy-usb.ps1 | iex</code></pre>
        Скрипт скачает Omarchy 4.6.1 x86 (6,4 ГБ), проверит SHA-256, скачает Rufus, проверит подпись и откроет его с уже выбранным ISO. Сам он на флешку не пишет. Вручную: <a href="https://rufus.ie/">Rufus</a> и <a href="https://ru.omarchy.org/">сайт Omarchy</a>.</li>
      <li><b>В Rufus выберите свою флешку → «Старт» → подтвердите.</b> Rufus сотрёт всё содержимое флешки. Не выбирайте системный диск и не вынимайте флешку во время записи.</li>
      <li><b>Загрузитесь с флешки.</b> Выключите ноутбук; при включении многократно нажимайте ${bootKey}.${lenovo81ut ? " Для Lenovo IdeaPad S145-15API (81UT) это официальные клавиши." : " Клавиша зависит от модели."} Если меню не открылось: ${setupKey} → UEFI/BIOS → <b>Security → Secure Boot → Disabled</b> → F10 / Exit Saving Changes. TPM 2.0 оставь включённым.</li>
      <li><b>Сначала проверьте без установки.</b> На экране приветствия нажмите <b>Space</b>. Проверьте Wi-Fi, звук, тачпад, яркость и спящий режим. Если что-то не работает — перезагрузитесь, ничего не устанавливая.</li>
      <li><b>Устанавливайте.</b> В установщике выберите <b>Free space install</b> (не Full disk) в заранее освобождённом месте.${spaceHint} Перед этим выключите BitLocker и дождитесь расшифровки. Omarchy всегда шифрует диск: пароль диска запишите в надёжном месте.</li>
      <li><b>После загрузки:</b> <code>Setup → Region → Language → Русский</code>, затем в терминале <code>omarchy update</code> и <code>omarchy rollcall</code>.</li>
    </ol>
    <p class="omarchy-foot"><a href="https://ru.omarchy.org/manual/getting-started/">Официальная инструкция Omarchy</a> · <a href="https://ru.omarchy.org/manual/dual-boot-install/">Dual boot</a>. Автоматическая проверка железа в Windows не гарантирует совместимость Omarchy: это покажет только загрузочная флешка.</p>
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

// Dates of bugchecks, hardware errors and hangs on one 14-day strip. A missing
// event is not a health verdict; this only shows what the event log reported.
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
  return `<svg class="timeline" viewBox="0 0 ${W} ${H}" role="img" aria-label="${esc(`События за ${fmt(days)} дн.: аварийные завершения ${bugs}, ошибки оборудования ${whea}, зависания ${hangs}.`)}"><line class="tl-axis" x1="0" y1="12" x2="${W}" y2="12"></line>${ticks.join("")}${dots}</svg>`;
}

function startupHelpHtml() {
  return `<section class="startup-help" id="startup-disable" aria-labelledby="startup-help-title">
    <h3 id="startup-help-title"><a href="https://support.microsoft.com/ru-ru/windows/experience/startup-boot/configure-startup-applications-in-windows" target="_blank" rel="noopener">Как отключить программы в автозагрузке — официальная инструкция Microsoft ↗</a></h3>
    <p>Нажмите <kbd>Ctrl</kbd> + <kbd>Shift</kbd> + <kbd>Esc</kbd> → вкладка «Автозагрузка» (в Windows 11 22H2 и новее — «Автозагрузка приложений») → выберите программу → «Отключить» → перезагрузитесь и проверьте.</p>
    <p class="startup-help-note">Не удаляйте программу; службы, защиту и драйверы не отключайте; неизвестные записи не трогайте. Вернуть программу можно там же.</p>
  </section>`;
}

function networkNoteHtml() {
  return `<section class="net-note" id="report-network" aria-labelledby="report-network-title">
    <div class="net-note-head"><span class="net-note-mark" aria-hidden="true">⇄</span><h3 id="report-network-title">Сеть: в этой проверке не измерялась</h3></div>
    <p>Проверка компьютера не обращается к сети. Скорость, задержку и потери измеряет отдельная проверка «Интернет» в приложении Diagnorium — только по нажатию, около 40 МБ трафика.</p>
    <a class="net-note-link" href="../#how">Как проверить интернет в приложении →</a>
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
        <div class="tile-head"><span class="tile-label">Процессор</span><span class="tile-chip">Нет данных</span></div>
        <div class="tile-value"><b>—</b></div>
        <p class="tile-sub">Загрузка процессора не измерена.</p>
        <p class="tile-link"><a href="#report-next">Что не проверено →</a></p>
      </article>`);
    } else if (load >= 90) {
      out.push(`<article class="tile is-warn" id="tile-cpu" role="listitem">
        <div class="tile-head"><span class="tile-label">Процессор</span><span class="tile-chip">Повод проверить</span></div>
        <div class="tile-value"><b>${fmt(load)}%</b><span>один снимок</span></div>
        <p class="tile-sub">В момент проверки; нагрузка включает работу Diagnorium. Мощность процессора не измерялась.</p>
        <p class="tile-action">Посмотрите, какие программы загружают процессор: Диспетчер задач (Ctrl+Shift+Esc) → «Производительность».</p>
      </article>`);
    } else {
      out.push(`<article class="tile is-neutral" id="tile-cpu" role="listitem">
        <div class="tile-head"><span class="tile-label">Процессор</span><span class="tile-chip">Один снимок</span></div>
        <div class="tile-value"><b>${fmt(load)}%</b></div>
        <p class="tile-sub">В момент проверки; включает работу Diagnorium. Мощность процессора не измерялась.</p>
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
        <div class="tile-head"><span class="tile-label">Память</span><span class="tile-chip">Нет данных</span></div>
        <div class="tile-value"><b>—</b></div>
        <p class="tile-sub">Загрузка памяти не измерена.</p>
        <p class="tile-link"><a href="#report-next">Что не проверено →</a></p>
      </article>`);
    } else {
      const alert = f && f.severity === "high";
      const status = f ? (alert ? "is-alert" : "is-warn") : "is-ok";
      const chip = f ? (alert ? "Есть находка" : "Повод проверить") : "Измерено";
      const used = Math.max(0, total - avail);
      out.push(`<article class="tile ${status}" id="tile-memory" role="listitem">
        <div class="tile-head"><span class="tile-label">Память</span><span class="tile-chip">${chip}</span></div>
        <div class="tile-value"><b>${fmt(load, 1)}%</b><span>занято</span></div>
        ${barSvg(load)}
        <p class="tile-sub">Занято ${fmt(used / 1024, 1)} из ${fmt(total / 1024, 1)} ГБ · свободно ${fmt(avail)} МБ.</p>
        ${f ? `<p class="tile-link"><a href="#finding-memory_pressure">Подробнее →</a></p>` : ""}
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
        <div class="tile-head"><span class="tile-label">Системный диск</span><span class="tile-chip">Нет данных</span></div>
        <div class="tile-value"><b>—</b></div>
        <p class="tile-sub">Свободное место на системном диске не измерено.</p>
        <p class="tile-link"><a href="#report-next">Что не проверено →</a></p>
      </article>`);
    } else {
      let status = "is-ok", chip = "Измерено", linkHtml = "";
      if (health) { status = "is-alert"; chip = "Есть находка"; linkHtml = `<a href="#finding-disk_health">Подробнее →</a>`; }
      else if (low) { status = "is-alert"; chip = "Есть находка"; linkHtml = `<a href="#finding-low_disk_space">Подробнее →</a>`; }
      else if (freePct < 25) { status = "is-warn"; chip = "Повод проверить"; }
      else if (!storageOk) { status = "is-unknown"; chip = "Здоровье не проверено"; linkHtml = `<a href="#report-next">Что не проверено →</a>`; }
      const cleanup = upgrades.some((u) => u.id === "manual_disk_cleanup");
      const actionHtml = status === "is-warn" && !health && !low
        ? `<p class="tile-action">Свободно меньше 25% — освободите место штатными средствами Windows.${cleanup ? ` <a href="#report-upgrades">Что можно сделать →</a>` : ""}</p>`
        : "";
      const pagefileHtml = pagefile ? `<p class="tile-note">Файл подкачки — на HDD. <a href="#finding-pagefile_on_hdd">См. находку →</a></p>` : "";
      const hddHtml = /hdd|hard/i.test(media) && !health ? `<p class="tile-note">HDD медленнее SSD; скорость не замерялась. <a href="#report-limits">Ограничения →</a></p>` : "";
      out.push(`<article class="tile ${status}" id="tile-disk" role="listitem">
        <div class="tile-head"><span class="tile-label">Системный диск</span><span class="tile-chip">${chip}</span></div>
        <div class="tile-value"><b>${fmt(freeGb, 1)}</b><span>ГБ свободно</span></div>
        ${barSvg(freePct)}
        <p class="tile-sub">${esc(sysDrive)} · свободно ${fmt(freePct, 1)}%${media ? ` · ${esc(media)}` : ""}.</p>
        ${actionHtml}${linkHtml ? `<p class="tile-link">${linkHtml}</p>` : ""}${pagefileHtml}${hddHtml}
      </article>`);
    }
  }

  // Startup
  {
    const count = num(startup.count);
    const ok = moduleOk(modules, "startup.inventory");
    const many = findFinding(findings, "many_startup");
    const help = `<p class="tile-link"><a href="#startup-disable">Как отключить программы в автозагрузке →</a></p>`;
    if (!ok || count === null) {
      out.push(`<article class="tile is-unknown" id="tile-startup" role="listitem">
        <div class="tile-head"><span class="tile-label">Автозагрузка</span><span class="tile-chip">Нет данных</span></div>
        <div class="tile-value"><b>—</b></div>
        <p class="tile-sub">Автозагрузка не проверена.</p>
        <p class="tile-link"><a href="#report-next">Что не проверено →</a></p>
        ${help}
      </article>`);
    } else {
      const status = many ? "is-warn" : "is-neutral";
      const chip = many ? "Повод проверить" : "Измерено";
      out.push(`<article class="tile ${status}" id="tile-startup" role="listitem">
        <div class="tile-head"><span class="tile-label">Автозагрузка</span><span class="tile-chip">${chip}</span></div>
        <div class="tile-value"><b>${fmt(count)}</b><span>${plural(count, "запись", "записи", "записей")}</span></div>
        <p class="tile-sub">задачи и службы не входят — список неполный.</p>
        ${many ? `<p class="tile-link"><a href="#finding-many_startup">Подробнее →</a></p>` : ""}
        ${help}
      </article>`);
    }
  }

  // Stability: event counters and dates from the event log. No events is not
  // "healthy"; it is "no signals visible in the available data".
  {
    const ok = moduleOk(modules, "events.summary");
    const days = num(events.window_days) ?? 14;
    const bugRows = rows(events.bugchecks), wheaRows = rows(events.whea), hangRows = rows(events.app_hangs);
    const bugN = bugRows.length, wheaN = wheaRows.length, hangsN = hangRows.length;
    const unexpN = num(events.unexpected_shutdown_count);
    if (!ok) {
      out.push(`<article class="tile is-unknown" id="tile-stability" role="listitem">
        <div class="tile-head"><span class="tile-label">Стабильность</span><span class="tile-chip">Нет данных</span></div>
        <div class="tile-value"><b>—</b></div>
        <p class="tile-sub">Журнал событий не проверен.</p>
        <p class="tile-link"><a href="#report-next">Что не проверено →</a></p>
      </article>`);
    } else {
      let findingId = null, status = "is-ok", chip = "Сигналов не видно";
      if (bugN) { findingId = "bugchecks"; status = "is-alert"; chip = "Есть находка"; }
      else if (wheaN) { findingId = "whea"; status = "is-warn"; chip = "Повод проверить"; }
      else if (unexpN !== null && unexpN >= 2) { findingId = "unexpected_shutdowns"; status = "is-warn"; chip = "Повод проверить"; }
      else if (hangsN >= 2) { findingId = "app_hangs"; status = "is-warn"; chip = "Повод проверить"; }
      const bits = [];
      if (bugN) bits.push(`Аварийные завершения: ${bugRows.map((b) => dateDay(b.time_utc)).filter((d) => d !== "—").join(", ") || "есть"}`);
      if (wheaN) bits.push(`Ошибки оборудования: ${wheaRows.map((w) => dateDay(w.time_utc)).filter((d) => d !== "—").join(", ") || "есть"}`);
      if (hangsN) bits.push(`Зависания: ${fmt(hangsN)}`);
      if (unexpN !== null) bits.push(`Перезагрузки без завершения: ${fmt(unexpN)}`);
      const noSignal = !bugN && !wheaN && !hangsN && !(unexpN !== null && unexpN > 0);
      const sub = noSignal ? `Сигналов не видно по доступным данным за ${fmt(days)} дн.` : bits.join(" · ");
      out.push(`<article class="tile ${status}" id="tile-stability" role="listitem">
        <div class="tile-head"><span class="tile-label">Стабильность</span><span class="tile-chip">${chip}</span></div>
        <div class="tile-value"><b>${fmt(bugN)}</b><span>аварийных завершений за ${fmt(days)} дн.</span></div>
        ${timelineSvg(events, data)}
        <p class="tile-sub">${esc(sub)}</p>
        ${findingId ? `<p class="tile-link"><a href="#finding-${esc(findingId)}">Подробнее →</a></p>` : ""}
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
    let status = "is-ok", chip = "Выполнено", link = "";
    if (level === "insufficient") { status = "is-warn"; chip = "Мало данных"; link = `<p class="tile-link"><a href="#report-next">Что не проверено →</a></p>`; }
    else if (level === "partial" || level === "good_with_gaps") { status = "is-warn"; chip = "Есть пробелы"; link = `<p class="tile-link"><a href="#report-next">Что не проверено →</a></p>`; }
    out.push(`<article class="tile ${status}" id="tile-completeness" role="listitem">
      <div class="tile-head"><span class="tile-label">Полнота проверки</span><span class="tile-chip">${chip}</span></div>
      <div class="tile-value"><b>${fmt(okN)} из ${fmt(expected)}</b></div>
      ${segmentsSvg(okN, failedN, skippedN, partialN, expected)}
      <p class="tile-sub">ошибок ${fmt(failedN)} · пропущено ${fmt(skippedN)} · не оценка здоровья ПК.</p>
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
  if (incomplete) tag = { cls: "is-warn", mark: "!", text: "Проверка неполная" };
  else if (high.length) tag = { cls: "is-alert", mark: "!", text: "Есть что проверить" };
  else if (findings.length) tag = { cls: "is-warn", mark: "!", text: "Есть поводы присмотреться" };
  else tag = { cls: "is-ok", mark: "✓", text: "Сигналов не видно по доступным данным" };
  const positives = list(result.positives);
  return `<section class="summary" id="report-summary" aria-labelledby="report-summary-title">
    <h2 id="report-summary-title">1. Краткое заключение</h2>
    <div class="summary-verdict ${tag.cls}">
      <div class="summary-verdict-head">
        <span class="summary-kicker">Главный сигнал</span>
        <span class="summary-tag ${tag.cls}"><i aria-hidden="true">${tag.mark}</i>${esc(tag.text)}</span>
      </div>
      <p class="summary-verdict-text">${esc(result.verdict || "")}</p>
      <p class="summary-counts">Находок: ${findings.length}${high.length ? ` · высокий приоритет: ${high.length}` : ""}</p>
    </div>
    <div class="dash" role="list" aria-label="Ключевые измерения">${tilesHtml(data, result, modules, findings, upgrades)}</div>
    ${result.omarchyOffer ? omarchyFirstHtml(data) : ""}
    ${startupHelpHtml()}
    ${networkNoteHtml()}
    <h3 class="summary-subtitle">Что выглядит нормально</h3>
    <div class="positives"><ul>${positives.length ? positives.map((p) => `<li>${esc(typeof p === "string" ? p : JSON.stringify(p))}</li>`).join("") : "<li>—</li>"}</ul></div>
    <details class="reading-help"><summary>Как читать отчёт</summary><p class="section-note">Как читать: <b>подтверждённый факт</b> опирается на измерения или события; <b>предположение</b> — вероятная причина, которую нужно проверить; <b>наблюдение</b> — повод присмотреться, а не диагноз.</p></details>
  </section>`;
}

function priorityPlanHtml(findings) {
  if (!findings.length) return `<div class="limits plan-list"><p class="section-note">Автоматических действий по этим данным нет. Ручные шаги без покупок — в разделе 5.</p></div>`;
  const numOf = (f) => String(findings.indexOf(f) + 1).padStart(2, "0");
  const link = (f) => `<a href="#finding-${esc(f.id)}">${numOf(f)}</a>`;
  const high = findings.filter((f) => f.severity === "high");
  const next = findings.filter((f) => f.severity === "medium" || f.severity === "low");
  const info = findings.filter((f) => f.severity === "info");
  const items = [];
  if (high.length) {
    items.push(`<li>${high.map((f) => `<a href="#finding-${esc(f.id)}">${esc(f.title)}</a>`).join("; ")} — начните с этой находки.</li>`);
  }
  if (next.length) {
    items.push(`<li>${next.length === 1 ? `Находка ${link(next[0])}` : `Находки ${next.map(link).join(", ")}`} — ${high.length ? "следующий приоритет" : "начните с них"}.</li>`);
  }
  if (info.length) {
    items.push(`<li>${info.length === 1 ? `Наблюдение ${link(info[0])}` : `Наблюдения ${info.map(link).join(", ")}`} — к сведению.</li>`);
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
  if (total !== null || threads !== null) parts.push(`<p class="tech-note">Всего процессов: ${fmt(total)}${threads !== null ? ` · потоков: ${fmt(threads)}` : ""}.</p>`);
  if (topCpu.length) {
    parts.push(`<h4>Больше всего процессора</h4><ul class="tech-list">${topCpu.slice(0, 8).map((x) => {
      const raw = num(x.cpu_percent_raw), norm = num(x.cpu_percent_normalized);
      return `<li><b>${esc(text(x.name) || "—")}</b>${x.pid !== undefined ? ` · PID ${esc(String(x.pid))}` : ""} — ${fmt(raw, 1)}%${norm !== null ? ` (нормировано ${fmt(norm, 1)}%)` : ""}</li>`;
    }).join("")}</ul>`);
    parts.push(`<p class="tech-note">«Сырой» счётчик — по всем логическим процессорам, нормированный — с учётом их числа. Это снимок на момент проверки, а не среднее за проверку.</p>`);
  }
  if (topMem.length) {
    parts.push(`<h4>Больше всего памяти</h4><ul class="tech-list">${topMem.slice(0, 8).map((x) => `<li><b>${esc(text(x.name) || "—")}</b>${x.pid !== undefined ? ` · PID ${esc(String(x.pid))}` : ""} — ${fmt(x.ws_mb)} МБ${num(x.private_mb) !== null ? ` (частная ${fmt(x.private_mb)} МБ)` : ""}</li>`).join("")}</ul>`);
  }
  if (!parts.length) parts.push(`<p class="tech-note">Данных о процессах нет.</p>`);
  return techBlock("Запущенные процессы", parts.join(""));
}

function thermalTechHtml(data, modules) {
  const thermal = obj(data.thermal);
  const acpi = (Array.isArray(thermal.acpi_zones_c) ? thermal.acpi_zones_c : []).map(num).filter((v) => v !== null);
  let body;
  if (!moduleOk(modules, "thermal.acpi") || !acpi.length) {
    body = `<p class="tech-note">Датчики ACPI недоступны или не ответили — температура не измерялась.</p>`;
  } else {
    body = `<ul class="tech-list">${acpi.map((v, i) => `<li>Зона ACPI ${i + 1}: <b>${fmt(v, 1)} °C</b></li>`).join("")}</ul>
      <p class="tech-note">Это температура зоны ACPI, а не ядра процессора. Под нагрузкой температура не проверялась: стресс-теста в этом отчёте нет.</p>`;
  }
  return techBlock("Температура (ACPI)", body);
}

function storageTechHtml(data) {
  const disks = rows(data.disks);
  if (!disks.length) return techBlock("Накопители и SMART", `<p class="tech-note">Данных о накопителях нет.</p>`);
  const rowsHtml = disks.map((d) => {
    const bits = [];
    if (text(d.media_type)) bits.push(esc(text(d.media_type)));
    if (text(d.bus_type)) bits.push(esc(text(d.bus_type)));
    if (num(d.size_gb) !== null) bits.push(`${fmt(d.size_gb, 1)} ГБ`);
    const head = `<b>${esc(text(d.friendly_name) || "диск")}</b>${bits.length ? ` — ${bits.join(" · ")}` : ""}`;
    const facts = [];
    if (text(d.health_status)) facts.push(`HealthStatus=${esc(text(d.health_status))}`);
    if (text(d.operational_status)) facts.push(`OperationalStatus=${esc(text(d.operational_status))}`);
    if (typeof d.smart_counters_available === "boolean") facts.push(d.smart_counters_available ? "SMART-счётчики доступны" : "SMART-счётчики недоступны");
    if (num(d.wear) !== null) facts.push(`износ ${fmt(d.wear)}%`);
    if (num(d.power_on_hours) !== null) facts.push(`наработка ${fmt(d.power_on_hours)} ч`);
    if (num(d.temperature_c) !== null) facts.push(`температура ${fmt(d.temperature_c)} °C`);
    if (num(d.read_errors_uncorrected) !== null) facts.push(`неисправленных ошибок чтения: ${fmt(d.read_errors_uncorrected)}`);
    if (num(d.write_errors_uncorrected) !== null) facts.push(`неисправленных ошибок записи: ${fmt(d.write_errors_uncorrected)}`);
    if (num(d.read_errors_total) !== null) facts.push(`всего ошибок чтения: ${fmt(d.read_errors_total)}`);
    if (num(d.write_errors_total) !== null) facts.push(`всего ошибок записи: ${fmt(d.write_errors_total)}`);
    return `<li>${head}. ${facts.length ? facts.join("; ") + "." : "Дополнительных счётчиков нет."}</li>`;
  }).join("");
  return techBlock("Накопители и SMART", `<ul class="tech-list">${rowsHtml}</ul>
    <p class="tech-note">HealthStatus — административный статус Windows Storage, а не пройденный SMART-тест. Износ, наработка и температура — по данным Windows, если доступны. Скорость диска не замерялась; износ не является приговором.</p>`);
}

function startupTechHtml(data) {
  const startup = obj(data.startup);
  const entries = rows(startup.entries);
  const scopeLabel = (scope) => (text(scope) === "common" ? "для всех пользователей" : "текущего пользователя");
  const list = entries.length
    ? `<ul class="tech-list">${entries.map((e) => `<li><b>${esc(text(e.name) || "—")}</b>${text(e.scope) ? ` — ${esc(scopeLabel(e.scope))}` : ""}</li>`).join("")}</ul>`
    : `<p class="tech-note">Записей автозагрузки нет или список не собран.</p>`;
  return techBlock("Автозагрузка", `${list}
    <p class="tech-note">Win32_StartupCommand — неполный список: задачи, службы и приложения из Store в него не входят. Порядок отключения — в разделе <a href="#startup-disable">«Как отключить программы в автозагрузке»</a>.</p>`);
}

function driversTechHtml(data) {
  const drivers = rows(data.drivers), antivirus = rows(data.antivirus);
  const driverList = drivers.length
    ? `<ul class="tech-list">${drivers.map((d) => `<li><b>${esc(text(d.name) || "—")}</b>${text(d.category) ? ` — ${esc(text(d.category))}` : ""}${text(d.version) ? ` · версия ${esc(text(d.version))}` : ""}${text(d.date) ? ` · ${esc(text(d.date))}` : ""}</li>`).join("")}</ul>`
    : `<p class="tech-note">Список драйверов пуст.</p>`;
  const avList = antivirus.length
    ? `<ul class="tech-list">${antivirus.map((a) => `<li><b>${esc(text(a.name) || "—")}</b>${text(a.registration_source) ? ` — ${esc(text(a.registration_source))}` : ""}</li>`).join("")}</ul>`
    : `<p class="tech-note">Зарегистрированных средств защиты не найдено.</p>`;
  return techBlock("Драйверы и защита", `${driverList}
    <h4>Зарегистрированные средства защиты</h4>${avList}
    <p class="tech-note">Список средств, зарегистрированных в Security Center2. Это не проверка защиты и не оценка антивируса; отсутствие записи не означает отсутствие защиты.</p>`);
}

function cleanupTechHtml(data, modules) {
  const cleanup = rows(data.cleanup);
  const skipped = modules.some((m) => m.id === "cleanup.sizes" && moduleState(m) === "skipped");
  if (!cleanup.length) {
    return techBlock("Очистка", `<p class="tech-note">${skipped ? "Размеры временных папок не собирались — это необязательный расширенный режим." : "Данных о временных файлах нет."}</p>`);
  }
  const labels = { user_temp: "Временные файлы пользователя", livekernel_dumps: "Дампы LiveKernelReports" };
  const items = cleanup.map((c) => {
    const id = text(c.id);
    const label = labels[id] || text(c.label) || id || "—";
    const bits = [];
    if (num(c.size_mb) !== null) bits.push(`${fmt(c.size_mb, 1)} МБ`);
    if (num(c.file_count) !== null) bits.push(`файлов: ${fmt(c.file_count)}`);
    if (c.truncated === true) bits.push("обход ограничен");
    return `<li><b>${esc(label)}</b> — ${bits.length ? bits.join(" · ") : "размер не указан"}</li>`;
  }).join("");
  return techBlock("Очистка", `<ul class="tech-list">${items}</ul>
    <p class="tech-note">Размеры логические: это не обещание безопасно освободить столько же места. Автоматической очистки в отчёте нет.</p>`);
}

function techDetailsHtml(data, result, modules) {
  return `<details class="tech-details">
    <summary>Показать технические измерения и состояние проверок</summary>
    <div class="metrics">${metricsHtml(data)}</div>
    ${processesTechHtml(data)}
    ${thermalTechHtml(data, modules)}
    ${storageTechHtml(data)}
    ${startupTechHtml(data)}
    ${driversTechHtml(data)}
    ${cleanupTechHtml(data, modules)}
    <h3>Состояние проверок</h3>
    <ul class="modules">${modules.map((m) => `<li><span class="${m.ok === true && moduleState(m) === "ok" ? "ok" : "bad"}">${m.ok === true && moduleState(m) === "ok" ? "✓" : "!"}</span> ${esc(moduleLabel(m.id))} <small>${esc(moduleWord(m))}${num(m.duration_ms) !== null ? ` · ${fmt(m.duration_ms)} мс` : ""}</small></li>`).join("")}</ul>
  </details>`;
}

function limitsSectionHtml(result) {
  const limits = list(result.limits);
  return `<p class="section-note">Это снимок на момент проверки, а не постоянное наблюдение. Отчёт не заменяет осмотр и не гарантирует точный диагноз; выводы сформированы автоматически по правилам.</p>
    <details class="limits-more">
      <summary>Все ограничения и примечания (${limits.length})</summary>
      <div class="limits"><ul>${limits.map((p) => `<li>${esc(typeof p === "string" ? p : JSON.stringify(p))}</li>`).join("")}</ul></div>
      <p class="disclaimer">Это снимок на момент проверки. Отчёт не заменяет осмотр и не гарантирует точный диагноз. Скрипт не запрашивает документы, пароли и историю браузера; технические поля могут содержать имена приложений, устройств и путей — проверяйте текст перед отправкой.</p>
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
    <div class="report-kicker">Протокол проверки · Diagnorium</div>
    <h2>${esc(model)}</h2>
    <p class="report-meta">${isDemo ? "Пример отчёта" : "Ваш файл"} · данные не отправлены</p>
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

    <h2 id="report-free">2. Что делать в первую очередь</h2>
    ${priorityPlanHtml(orderedFindings)}

    <h2 id="report-causes">3. Обнаруженные проблемы и наблюдения</h2>
    ${findingsHtml(orderedFindings, "Явных проблем по доступным измерениям не найдено. Это не гарантия: смотрите раздел ограничений.")}

    <h2 id="report-next">4. Что стоит проверить дополнительно</h2>
    ${stillToCheck.length ? `<div class="limits"><ul>${stillToCheck.map((m) => `<li>${esc(moduleLabel(m.id))} — ${esc(moduleWord(m))}${m.notes && m.notes.length ? `: ${esc(m.notes.join(", "))}` : ""}</li>`).join("")}</ul></div>` : `<p class="section-note">Все проверки выполнены. Для более точных выводов повторите проверку под привычной нагрузкой.</p>`}
    ${list(cov.missing_critical).length ? `<p class="section-note">Ключевые проверки не завершены: ${list(cov.missing_critical).map((id) => esc(moduleLabel(id))).join(", ")}.</p>` : ""}

    <h2 id="report-upgrades">5. Что имеет смысл обновить</h2>
    ${upgrades.length ? upgrades.map(upgradeHtml).join("") : `<p class="section-note">Автоматических рекомендаций по обновлению по этим данным нет. Сначала устраните бесплатные причины и подтвердите узкое место.</p>`}

    <h2 id="report-purchases">6. Что покупать не стоит</h2>
    <div class="limits"><ul>
      <li>Конкретная память, накопитель или видеокарта без подтверждённого узкого места и проверки совместимости не подбираются.</li>
      <li>Если выше нет раздела «Что имеет смысл обновить», покупать комплектующие по одному этому снимку не стоит.</li>
    </ul></div>

    <h2 id="report-metrics">7. Подробные технические измерения</h2>
    ${techDetailsHtml(data, result, modules)}

    <h2 id="report-limits">8. Ограничения и непроверенные гипотезы</h2>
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
    : { tech: "Технические данные для специалиста или ИИ", raw: "Исходные данные", footer: "Сохранено из локальной страницы отчёта Diagnorium" };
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
  parts.push(f.expected ? (english ? `${f.ok} of ${f.expected} checks` : `${f.ok} из ${f.expected} проверок`) : (english ? `${f.ok} checks` : `${f.ok} проверок`));
  parts.push(english ? `findings: ${f.findings}` : `находок: ${f.findings}`);
  if (f.high) parts.push(english ? `high priority: ${f.high}` : `из них с высоким приоритетом: ${f.high}`);
  const intro = isDemo
    ? (english ? "Diagnorium example report" : "Пример отчёта Diagnorium")
    : (english ? "A computer check with Diagnorium" : "Проверка компьютера через Diagnorium");
  const outro = english ? "Check first, buy later. Free, no installation:" : "Сначала проверка — потом покупки. Бесплатно, без установки:";
  return `${intro}: ${parts.join(", ")}. ${outro} ${shareLandingUrl(isDemo, english)}`;
}

function shareCardModel(result, isDemo, english = reportIsEnglish()) {
  const f = shareFacts(result);
  let headline;
  if (f.high > 0) headline = english ? "There is something to check" : "Есть что проверить";
  else if (!f.good) headline = english ? "The check is incomplete" : "Проверка неполная";
  else if (!f.findings) headline = english ? "No obvious problems found" : "Явных проблем не найдено";
  else headline = english ? "Worth a closer look" : "Есть поводы присмотреться";
  return {
    kicker: isDemo ? (english ? "EXAMPLE REPORT" : "ПРИМЕР ОТЧЁТА") : (english ? "COMPUTER CHECK" : "ПРОТОКОЛ ПРОВЕРКИ"),
    headline,
    checksValue: `${f.ok} / ${f.expected || f.ok}`,
    checksLabel: english ? "checks" : "проверок",
    findingsValue: String(f.findings),
    findingsLabel: english ? "findings" : "находок",
    highValue: String(f.high),
    highLabel: english ? "high priority" : "с высоким приоритетом",
    tagline: english ? "Check first. Buy later." : "Сначала проверка. Потом покупки.",
    note: english ? "Free. No installation. One snapshot, not a diagnosis." : "Бесплатно. Без установки. Один снимок — не диагноз.",
    site: english ? "diagnorium.com/en" : "diagnorium.ru",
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
  const en = reportIsEnglish();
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
    setShareStatus(en ? "Text copied. Paste it into a chat or post." : "Текст скопирован. Вставьте его в чат или пост.");
  } catch (e) {
    setShareStatus(en ? "Could not copy automatically. Select the text above and copy it manually." : "Не удалось скопировать автоматически. Выделите текст выше и скопируйте вручную.");
  }
}

async function nativeShareResult() {
  const value = ($("share-text").textContent || "").trim();
  if (!value) return;
  const en = reportIsEnglish();
  if (typeof navigator !== "undefined" && navigator.share) {
    try {
      await navigator.share({ title: currentIsDemo ? (en ? "Diagnorium example report" : "Пример отчёта Diagnorium") : (en ? "Diagnorium computer check" : "Diagnorium — проверка компьютера"), text: value });
      setShareStatus(en ? "The share dialog was opened." : "Окно «Поделиться» открыто.");
      return;
    } catch (e) {
      if (e && e.name === "AbortError") return;
    }
  }
  await copyShareText();
}

async function downloadShareCard() {
  if (!currentData) return;
  const en = reportIsEnglish();
  setShareStatus(en ? "Building the card…" : "Собираю карточку…");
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
    setShareStatus(en ? "Card saved. It contains only aggregate numbers." : "Карточка сохранена. В ней только общие цифры.");
  } catch (e) {
    setShareStatus(en ? "Could not build the card. Try again or share the text." : "Не удалось построить карточку. Попробуйте ещё раз или поделитесь текстом.");
  }
}

function validateData(data) {
  if (!data || typeof data !== "object" || Array.isArray(data)) throw new Error("В файле нет данных отчёта Diagnorium.");
  if (data.schema_version !== "0.2") throw new Error("Не удалось открыть файл: это не отчёт Diagnorium или он создан другой версией программы.");
  if (!data.diagnostics || !Array.isArray(data.diagnostics.module_results) || !data.diagnostics.module_results.length) {
    throw new Error("Это не отчёт Diagnorium: нет результатов проверок.");
  }
  const allowed = new Set(["ok", "partial", "error", "timeout", "skipped"]);
  for (const m of data.diagnostics.module_results) {
    if (!m || typeof m !== "object" || Array.isArray(m) || typeof m.id !== "string" || !m.id || typeof m.ok !== "boolean") {
      throw new Error("В файле отчёта повреждены данные проверок.");
    }
    if (m.status !== undefined && (typeof m.status !== "string" || !allowed.has(m.status))) throw new Error("В отчёте неизвестный статус модуля.");
  }
  const ids = data.diagnostics.module_results.map((m) => m.id);
  if (new Set(ids).size !== ids.length) throw new Error("В отчёте повторяются идентификаторы модулей.");
  if (ids.length !== EXPECTED_MODULE_IDS.length) throw new Error("Ожидается 15 модулей — по одному на каждый обязательный идентификатор.");
  const missingIds = EXPECTED_MODULE_IDS.filter((id) => !ids.includes(id));
  if (missingIds.length) throw new Error("Отчёт неполный: нет результатов модулей " + missingIds.join(", ") + ".");
  if (!Array.isArray(data.diagnostics.errors)) throw new Error("Отчёт неполный: diagnostics.errors должен быть массивом.");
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
      if (ok) throw new Error(`Отчёт неполный: модуль ${id} сообщил «ok», но блока ${key} нет.`);
      continue;
    }
    if (kind === "array") {
      if (!Array.isArray(value)) throw new Error(`Отчёт неполный: ${key} должен быть массивом или null.`);
    } else if (typeof value !== "object" || Array.isArray(value)) {
      throw new Error(`Отчёт неполный: ${key} должен быть объектом или null.`);
    }
  }
  const caps = { gpus: 16, volumes: 64, disks: 64, drivers: 40, antivirus: 32, cleanup: 16 };
  for (const [key, max] of Object.entries(caps)) {
    if (Array.isArray(data[key]) && data[key].length > max) throw new Error(`В отчёте слишком много записей в ${key} (максимум ${max}).`);
  }
  if (data.events && typeof data.events === "object" && !Array.isArray(data.events)) {
    for (const [key, max] of [["bugchecks", 1000], ["whea", 1000], ["app_hangs", 1000], ["update_failures", 1000], ["system_error_groups", 100]]) {
      if (Array.isArray(data.events[key]) && data.events[key].length > max) throw new Error(`В отчёте слишком много записей в events.${key}.`);
    }
  }
  return true;
}

async function loadFromFile(file) {
  const seq = ++loadSequence;
  if (demoController) { try { demoController.abort(); } catch {} demoController = null; }
  showError("");
  fileName.textContent = `Выбран файл: ${file.name}`;
  try {
    if (typeof file.size === "number" && file.size > MAX_FILE_BYTES) throw new Error("Файл больше 5 МБ — такой отчёт не поддерживается.");
    const text = await file.text();
    if (seq !== loadSequence) return;
    let data;
    try { data = JSON.parse(text); } catch {
      const match = text.match(/<script[^>]*id=["']diagnorium-data["'][^>]*>([\s\S]*?)<\/script>/i);
      if (!match) throw new Error("Не получилось открыть файл. Выберите файл отчёта от Diagnorium или готовый отчёт, скачанный с этой страницы.");
      try { data = JSON.parse(match[1]); } catch { throw new Error("Не получилось открыть файл. Выберите файл отчёта от Diagnorium или готовый отчёт, скачанный с этой страницы."); }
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
    const r = await fetch("../demo.json", { cache: "no-store", ...(demoController ? { signal: demoController.signal } : {}) });
    if (!r.ok) throw new Error("Не удалось загрузить пример.");
    const data = await r.json();
    if (seq !== loadSequence) return;
    validateData(data);
    currentReportFile = null;
    fileName.textContent = "Загружен пример отчёта";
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
    fileName.textContent = "Отчёт открыт из локального файла";
    render(data, analyze(data), false);
    history.replaceState(null, "", location.pathname + location.search);
    return true;
  } catch (e) {
    showError("Не удалось открыть отчёт из ссылки. Выберите JSON вручную.");
    return false;
  }
}

function loadEmbeddedReport() {
  const el = document.getElementById("diagnorium-data");
  if (!el) return false;
  showError("");
  try {
    const data = JSON.parse(el.textContent || "");
    validateData(data);
    currentReportFile = new File([JSON.stringify(data)], "diagnorium-report.json", { type: "application/json" });
    fileName.textContent = "Отчёт открыт из локального файла";
    render(data, analyze(data), false);
    if (reportReview) reportReview.hidden = true;
    const auditAside = document.querySelector(".report-audit");
    if (auditAside) auditAside.hidden = true;
    return true;
  } catch (e) {
    showError("Не удалось открыть сохранённый отчёт.");
    return false;
  }
}

// Default: an embedded standalone report, the demo with ?demo=1, or a report
// passed by the local EXE in the URL fragment.
const q = new URLSearchParams(location.search);
if (loadEmbeddedReport()) {
  // The report data is embedded above; nothing else to load.
} else if (q.get("demo") === "1") loadDemo();
else if (/^#reportz?=/.test(location.hash || "")) loadFromHash();
