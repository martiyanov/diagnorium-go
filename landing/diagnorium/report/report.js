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
const FREE_UPGRADE_IDS = new Set(["manual_disk_cleanup", "manual_driver_check"]);
const HYPOTHESIS_FINDING_IDS = new Set(["memory_pressure", "pagefile_on_hdd", "many_startup"]);
const OBSERVATION_FINDING_IDS = new Set(["old_gpu_drivers", "old_bios"]);

function claimLabel(f) {
  if (HYPOTHESIS_FINDING_IDS.has(f.id)) return "Вероятная причина";
  if (OBSERVATION_FINDING_IDS.has(f.id)) return "Наблюдение";
  return "Подтверждённый факт";
}

function findingHtml(f, i) {
  const sev = esc(f.severity || "info");
  const evidence = list(f.evidence).length ? list(f.evidence).map((e) => `<li>${esc(typeof e === "string" ? e : JSON.stringify(e))}</li>`).join("") : "<li>—</li>";
  const priority = esc(String(f.severity_label || "").replace(/\s+(?:приоритет|priority)$/i, ""));
  const confidence = esc(f.confidence || "—");
  return `<article class="finding ${sev}" id="finding-${esc(f.id)}">
    <div class="f-head"><span class="f-num">Находка ${String(i + 1).padStart(2, "0")}</span></div>
    <h3>${esc(f.title)}</h3>
    <dl class="f-meta">
      <div class="f-priority"><dt>Приоритет:</dt><dd>${priority}</dd></div>
      <div><dt>Вид вывода:</dt><dd>${esc(claimLabel(f))}</dd></div>
      <div class="f-confidence"><dt>Уверенность:</dt><dd>${confidence}</dd></div>
    </dl>
    <p>${esc(f.summary)}</p>
    <div class="evidence-box"><b>Что это подтверждает</b><ul>${evidence}</ul></div>
  </article>`;
}

function upgradeHtml(u) {
  return `<article class="upgrade">
    <div class="prio">${esc(u.priority || "Проверить вручную")}</div>
    <h3>${esc(u.title || "")}</h3>
    <p>${esc(u.action || "")}</p>
    <p class="why">${esc(u.why || "")}</p>
    <p class="price">${esc(u.price_hint || "")}</p>
  </article>`;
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
  return `<section class="passport" id="passport" aria-labelledby="passport-title">
    <div class="passport-head"><h3 id="passport-title">Паспорт устройства</h3><span class="passport-note">снимок на момент проверки</span></div>
    <dl class="passport-grid">${fields.map(([k, v]) => `<div><dt>${esc(k)}</dt><dd>${esc(v)}</dd></div>`).join("")}</dl>
  </section>`;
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

const BALANCE_STATE_LABELS = {
  alert: "Узкое место",
  warn: "Повод проверить",
  ok: "Сильная сторона",
  unknown: "Нет данных",
};

const BALANCE_GROUPS = [
  { key: "alert", title: "Узкие места", note: "сначала снять ограничение", mark: "!" },
  { key: "warn", title: "Повод проверить", note: "следующий приоритет", mark: "!" },
  { key: "ok", title: "Сильные стороны", note: "не трогать — запаса достаточно", mark: "✓" },
  { key: "unknown", title: "Нет данных", note: "измерение не удалось", mark: "?" },
];

function balanceMark(status) {
  return status === "ok" ? "✓" : status === "unknown" ? "?" : "!";
}

function balanceLevel(item) {
  const n = Number(item && item.level);
  if (Number.isFinite(n)) return Math.max(0, Math.min(4, n));
  if (!item || item.status === "unknown") return 0;
  if (item.status === "ok") return 1;
  if (item.status === "alert") return 4;
  return 2;
}

// The visual volume is strength ("margin"), the inverse of attention priority:
// 4 = strong side (longest green), 3 = some margin, 2 = thin, 1 = constraint
// (shortest red), 0 = no data (short dashed placeholder).
function balanceStrength(item) {
  const lvl = balanceLevel(item);
  if (!lvl) return 0;
  return Math.max(1, Math.min(4, 5 - lvl));
}

function balancePoint(radius, degrees) {
  const a = (degrees * Math.PI) / 180;
  return [120 + radius * Math.sin(a), 120 - radius * Math.cos(a)];
}

// A radial column: inner radius 72, four 10-unit steps to 112. The height is
// the priority of attention (1 = strong side, 4 = constraint), never a score.
function balanceWedgePath(index, level) {
  const pad = 3.2;
  const start = index * 60 - 30 + pad;
  const end = index * 60 + 30 - pad;
  const r0 = 72;
  const r1 = 72 + Math.max(1, Math.min(4, level || 0)) * 10;
  const [x1, y1] = balancePoint(r1, start);
  const [x2, y2] = balancePoint(r1, end);
  const [x3, y3] = balancePoint(r0, end);
  const [x4, y4] = balancePoint(r0, start);
  return `M ${x1.toFixed(1)} ${y1.toFixed(1)} A ${r1} ${r1} 0 0 1 ${x2.toFixed(1)} ${y2.toFixed(1)} L ${x3.toFixed(1)} ${y3.toFixed(1)} A ${r0} ${r0} 0 0 0 ${x4.toFixed(1)} ${y4.toFixed(1)} Z`;
}

function balanceArrowPath(index) {
  const mid = index * 60;
  const [bx1, by1] = balancePoint(119, mid - 4.5);
  const [bx2, by2] = balancePoint(119, mid + 4.5);
  const [tx, ty] = balancePoint(112.2, mid);
  return `M ${bx1.toFixed(1)} ${by1.toFixed(1)} L ${bx2.toFixed(1)} ${by2.toFixed(1)} L ${tx.toFixed(1)} ${ty.toFixed(1)} Z`;
}

function balanceHtml(balance) {
  if (!balance || !Array.isArray(balance.items) || !balance.items.length) return "";
  const items = balance.items;
  const top = items.find((item) => item.id === balance.top) || null;
  const counts = { alert: 0, warn: 0, ok: 0, unknown: 0 };
  items.forEach((item) => { counts[item.status] = (counts[item.status] || 0) + 1; });
  const topIndex = top ? items.findIndex((item) => item.id === top.id) : -1;
  const guides = [82, 92, 102, 112].map((r) => `<circle class="balance-guide" cx="120" cy="120" r="${r}"></circle>`).join("");
  const wedges = items.map((item, index) => {
    const lvl = balanceStrength(item);
    const [ix, iy] = balancePoint(72 + Math.max(1, lvl) * 5, index * 60);
    return `<path class="balance-wedge is-${esc(item.status)}" d="${balanceWedgePath(index, lvl)}"></path><text class="balance-wedge-icon is-${esc(item.status)}" x="${ix.toFixed(1)}" y="${iy.toFixed(1)}" text-anchor="middle" dominant-baseline="central" aria-hidden="true">${balanceMark(item.status)}</text>`;
  }).join("");
  const topOverlay = topIndex >= 0
    ? `<path class="balance-top-outline" d="${balanceWedgePath(topIndex, balanceStrength(top))}"></path><path class="balance-top-pointer" d="${balanceArrowPath(topIndex)}"></path>`
    : "";
  const palette = [
    ["alert", "!", "узкое место"],
    ["warn", "!", "проверить"],
    ["ok", "✓", "сильная"],
    ["unknown", "?", "нет данных"],
  ];
  const legend = palette.map(([status, mark, label]) => `<span class="balance-legend-item is-${status}"><i class="balance-chip" aria-hidden="true">${mark}</i>${label}</span>`).join("");
  const groups = BALANCE_GROUPS.map((group) => {
    const gi = items.filter((item) => item.status === group.key);
    if (!gi.length) return "";
    const groupRows = gi.map((item) => {
      const lvl = balanceStrength(item);
      const pips = [1, 2, 3, 4].map((n) => `<i class="${n <= lvl ? "on" : ""}"></i>`).join("");
      return `<li class="balance-item is-${esc(item.status)}${top && item.id === top.id ? " is-top" : ""}">
        <span class="balance-dot" aria-hidden="true"></span>
        <div class="balance-copy">
          <span class="balance-label">${esc(item.label)}</span><span class="balance-value">${esc(item.value)}</span>
          <span class="balance-hint">${esc(item.hint)}</span>
          ${item.findingId ? `<a class="balance-more" href="#finding-${esc(item.findingId)}">Подробнее →</a>` : ""}
        </div>
        <span class="balance-state"><span class="balance-level" aria-hidden="true">${pips}</span>${esc(BALANCE_STATE_LABELS[item.status] || BALANCE_STATE_LABELS.unknown)}</span>
      </li>`;
    }).join("");
    return `<div class="balance-group is-${group.key}">
      <div class="balance-group-head"><span class="balance-group-mark" aria-hidden="true">${group.mark}</span><h4>${group.title}</h4><span class="balance-group-count">${gi.length}</span><span class="balance-group-note">${group.note}</span></div>
      <ul class="balance-list">${groupRows}</ul>
    </div>`;
  }).join("");
  const topLvl = top ? balanceLevel(top) : 0;
  const topStrength = top ? balanceStrength(top) : 0;
  const centerKicker = top ? (topLvl >= 4 ? "Узкое место" : "Главный сигнал") : (counts.unknown ? "Картина неполная" : "Узких мест нет");
  const centerTitle = top ? top.label : (counts.unknown ? "Мало данных" : "Сильные стороны");
  const centerSub = top ? `запас ${topStrength} из 4` : (counts.ok ? `сильных: ${counts.ok}` : "—");
  let focusHtml;
  if (top && topLvl >= 4) {
    focusHtml = `<p class="balance-focus"><b>Сначала — узкое место.</b> Пока ограничение не снято, остальные сектора не требуют работы. Это приоритет по данным снимка, а не доказанная причина.</p>`;
  } else if (top) {
    focusHtml = `<p class="balance-focus is-soft"><b>Главный сигнал — ${esc(top.label)}.</b> Начните с него; сильные стороны пока не трогайте. Это приоритет по данным снимка.</p>`;
  } else if (counts.unknown) {
    focusHtml = `<p class="balance-focus is-soft"><b>Картина неполная.</b> Сначала соберите недостающие данные; выводов об узких местах нет.</p>`;
  } else {
    focusHtml = `<p class="balance-focus is-soft"><b>Узких мест не видно.</b> Сильные стороны можно не трогать.</p>`;
  }
  return `<section class="balance" id="report-balance" aria-labelledby="report-balance-title">
    <div class="balance-head">
      <div>
        <div class="balance-kicker">Коротко о главном</div>
        <h3 id="report-balance-title">Колесо баланса</h3>
      </div>
      <p class="balance-lead">Длина столбика — запас устойчивости: 4 — сильная сторона, 3 — запас есть, 2 — тонко, 1 — узкое место. Чем короче, тем раньше разбирать. Это приоритет внимания, не оценка мощности.</p>
    </div>
    ${focusHtml}
    <div class="balance-body">
      <div class="balance-visual" aria-hidden="true">
        <svg class="balance-wheel" viewBox="0 0 240 240" focusable="false">
          ${guides}
          ${wedges}
          ${topOverlay}
        </svg>
        <div class="balance-center">
          <span class="balance-center-kicker">${esc(centerKicker)}</span>
          <strong>${esc(centerTitle)}</strong>
          <span class="balance-center-sub">${esc(centerSub)}</span>
        </div>
      </div>
      <div class="balance-side">
        <div class="balance-legend" aria-hidden="true">${legend}</div>
        ${groups}
      </div>
    </div>
    <p class="balance-note"><b>Как читать:</b> высота столбика — запас устойчивости по доступным данным (0–4), а не балл мощности и не доказанная причина. Сначала снимите ограничение; «Сильные стороны» не трогайте, пока оно не снято. Колесо не оценивает процессор и видеокарту, скорость в играх и температуру под нагрузкой; HDD/SSD — тип носителя, а не замер скорости.</p>
  </section>`;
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
  const orderedFindings = [...findings].sort((a, b) => (SEVERITY_RANK[a.severity] ?? 9) - (SEVERITY_RANK[b.severity] ?? 9));
  const positives = list(result.positives);
  const upgrades = rows(result.upgrades);
  const limits = list(result.limits);
  const stillToCheck = modules.filter((m) => moduleState(m) !== "ok");
  const checklist = Array.from(new Set(findings.map((f) => f.recommendation).filter((x) => typeof x === "string" && x.trim())));
  const freeUpgrades = upgrades.filter((u) => FREE_UPGRADE_IDS.has(u.id));
  const valuableUpgrades = upgrades.filter((u) => !FREE_UPGRADE_IDS.has(u.id));
  const coverageText = cov.level === "good" ? "ключевые проверки выполнены" : cov.level === "good_with_gaps" ? "есть непроверенные или частичные пункты" : cov.level === "partial" ? "часть ключевых проверок неполная" : "недостаточно данных для общей оценки";
  const missing = list(cov.missing_expected).map(esc).join(", ");

  report.innerHTML = `<div class="report-layout">
    ${reportTocHtml()}
    <div class="report-doc">
    <h2 id="report-summary">1. Краткое заключение</h2>
    <div class="verdict">${esc(result.verdict || "")}</div>
    <div class="coverage"><b>Сколько удалось проверить:</b> ${esc(coverageText)}.
      ${missing ? `Нет модулей: ${missing}.` : ""}
      ${cov.level && cov.level !== "good" ? "Отрицательный вывод об исправности не делается." : ""}
    </div>
    ${result.omarchyOffer ? omarchyFirstHtml(data) : ""}
    ${balanceHtml(result.balance)}
    <p class="section-note">Как читать: <b>подтверждённый факт</b> опирается на измерения или события; <b>вероятная причина</b> может влиять на скорость, но её связь с симптомом ещё нужно проверить; <b>наблюдение</b> — повод присмотреться, а не диагноз.</p>
    <h3>Что выглядит нормально</h3>
    <div class="positives"><ul>${positives.length ? positives.map((p) => `<li>${esc(typeof p === "string" ? p : JSON.stringify(p))}</li>`).join("") : "<li>—</li>"}</ul></div>

    <h2 id="report-free">2. Что делать в первую очередь</h2>
    ${orderedFindings.length || freeUpgrades.length ? `<div class="limits plan-list"><ol>${orderedFindings.map((f) => `<li><a href="#finding-${esc(f.id)}">${esc(f.title)}</a> — ${esc(f.recommendation)}</li>`).join("")}</ol></div>${freeUpgrades.map(upgradeHtml).join("")}` : `<p class="section-note">Автоматических действий по этим данным нет.</p>`}

    <h2 id="report-causes">3. Обнаруженные проблемы и наблюдения</h2>
    ${findingsHtml(orderedFindings, "Явных проблем по доступным измерениям не найдено. Это не гарантия: смотрите раздел ограничений.")}

    <h2 id="report-next">4. Что стоит проверить дополнительно</h2>
    ${stillToCheck.length ? `<div class="limits"><ul>${stillToCheck.map((m) => `<li>${esc(moduleLabel(m.id))} — ${esc(moduleWord(m))}${m.notes && m.notes.length ? `: ${esc(m.notes.join(", "))}` : ""}</li>`).join("")}</ul></div>` : `<p class="section-note">Все проверки выполнены. Для более точных выводов повторите проверку под привычной нагрузкой.</p>`}
    ${list(cov.missing_critical).length ? `<p class="section-note">Ключевые проверки не завершены: ${list(cov.missing_critical).map((id) => esc(moduleLabel(id))).join(", ")}.</p>` : ""}

    <h2 id="report-upgrades">5. Что имеет смысл обновить</h2>
    ${valuableUpgrades.length ? valuableUpgrades.map(upgradeHtml).join("") : `<p class="section-note">Автоматических рекомендаций по апгрейду по этим данным нет. Сначала устраните бесплатные причины и подтвердите узкое место.</p>`}

    <h2 id="report-purchases">6. Что покупать не стоит</h2>
    <div class="limits"><ul>
      <li>Конкретная память, накопитель или видеокарта без подтверждённого узкого места и проверки совместимости не подбираются.</li>
      <li>Если выше нет раздела «Что имеет смысл обновить», покупать комплектующие по одному этому снимку не стоит.</li>
    </ul></div>

    <h2 id="report-metrics">7. Подробные технические измерения</h2>
    <div class="metrics">${metricsHtml(data)}</div>
    <h3>Состояние проверок</h3>
    <ul class="modules">${modules.map((m) => `<li><span class="${m.ok === true && moduleState(m) === "ok" ? "ok" : "bad"}">${m.ok === true && moduleState(m) === "ok" ? "✓" : "!"}</span> ${esc(moduleLabel(m.id))} <small>${esc(moduleWord(m))}${num(m.duration_ms) !== null ? ` · ${fmt(m.duration_ms)} мс` : ""}</small></li>`).join("")}</ul>

    <h2 id="report-limits">8. Ограничения и непроверенные гипотезы</h2>
    <div class="limits"><ul>${limits.map((p) => `<li>${esc(typeof p === "string" ? p : JSON.stringify(p))}</li>`).join("")}</ul></div>
    <p class="disclaimer">Это снимок на момент проверки. Отчёт не заменяет осмотр и не гарантирует точный диагноз. Скрипт не запрашивает документы, пароли и историю браузера; технические поля могут содержать имена приложений, устройств и путей — проверяйте текст перед отправкой.</p>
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
    return '<!doctype html>\n<html lang="' + esc(document.documentElement.lang || "ru") + '">\n<head>\n<meta charset="utf-8">\n<meta name="viewport" content="width=device-width, initial-scale=1">\n<meta name="referrer" content="no-referrer">\n<link rel="icon" href="data:,">\n<title>' + esc(title) + ' — Diagnorium</title>\n<base href="' + esc(new URL("./", location.href).href) + '">\n<style>' + screenCss + '</style>\n</head>\n<body>\n<div class="wrap">\n' + root.outerHTML + '\n<footer class="footer"><span>Diagnorium</span><span>' + esc(copy.footer) + '</span></footer>\n</div>\n<script type="application/json" id="diagnorium-data">' + serialized + '</script>\n</body>\n</html>\n';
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
  const ink = "#20211E", lime = "#D8F45B", paper = "#F7F4EA", muted = "#5F6458";
  ctx.fillStyle = paper; ctx.fillRect(0, 0, W, H);
  ctx.fillStyle = lime; ctx.fillRect(0, 0, W, 18);
  ctx.strokeStyle = "rgba(32,33,30,.28)"; ctx.lineWidth = 2; ctx.strokeRect(26, 26, W - 52, H - 52);
  ctx.fillStyle = ink; ctx.fillRect(M, 58, 52, 52);
  ctx.fillStyle = lime; ctx.font = "700 39px Arial, Helvetica, sans-serif"; ctx.textBaseline = "middle"; ctx.textAlign = "center"; ctx.fillText("D", M + 26, 85);
  ctx.fillStyle = ink; ctx.textAlign = "left"; ctx.textBaseline = "alphabetic"; ctx.font = "700 30px Arial, Helvetica, sans-serif"; ctx.fillText("Diagnorium", M + 72, 94);
  ctx.textAlign = "right"; ctx.font = "700 19px Arial, Helvetica, sans-serif"; ctx.fillText(model.kicker, W - M, 91);
  ctx.strokeStyle = "rgba(32,33,30,.28)"; ctx.lineWidth = 1.5; ctx.beginPath(); ctx.moveTo(M, 132); ctx.lineTo(W - M, 132); ctx.stroke();
  ctx.textAlign = "left"; ctx.fillStyle = ink;
  let hs = 86;
  for (; hs >= 46; hs -= 2) {
    ctx.font = `700 ${hs}px Georgia, "Times New Roman", serif`;
    if (ctx.measureText(model.headline).width <= W - 2 * M) break;
  }
  ctx.fillText(model.headline, M, 258);
  ctx.fillStyle = lime; ctx.fillRect(M, 286, 280, 12);
  const cols = [[M, model.checksValue, model.checksLabel], [M + 330, model.findingsValue, model.findingsLabel], [M + 650, model.highValue, model.highLabel]];
  for (const [x, value, label] of cols) {
    ctx.fillStyle = ink; ctx.textAlign = "left"; ctx.font = "700 54px Arial, Helvetica, sans-serif"; ctx.fillText(value, x, 405);
    ctx.fillStyle = muted; ctx.font = "400 20px Arial, Helvetica, sans-serif"; ctx.fillText(label, x, 436);
  }
  ctx.strokeStyle = "rgba(32,33,30,.28)"; ctx.beginPath(); ctx.moveTo(M, 478); ctx.lineTo(W - M, 478); ctx.stroke();
  ctx.fillStyle = ink; ctx.font = '700 34px Georgia, "Times New Roman", serif'; ctx.textAlign = "left"; ctx.fillText(model.tagline, M, 541);
  ctx.font = "700 25px Arial, Helvetica, sans-serif"; ctx.textAlign = "right"; ctx.fillText(model.site, W - M, 541);
  ctx.fillStyle = muted; ctx.font = "400 17px Arial, Helvetica, sans-serif"; ctx.textAlign = "left"; ctx.fillText(model.note, M, 585);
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
$("print").addEventListener("click", () => window.print());
$("download-html").addEventListener("click", downloadStandaloneReport);
$("share-result").addEventListener("click", openSharePanel);
$("share-close").addEventListener("click", closeSharePanel);
$("share-copy").addEventListener("click", copyShareText);
$("share-native").addEventListener("click", nativeShareResult);
$("share-card").addEventListener("click", downloadShareCard);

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
