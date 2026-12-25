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
  high: "Высокий приоритет",
  medium: "Средний приоритет",
  low: "Низкий приоритет",
  info: "К сведению",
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
  let [a, b] = Math.abs(n).toFixed(digits).split(".");
  a = a.replace(/\B(?=(\d{3})+(?!\d))/g, " ");
  let s = digits ? a + "," + b : a;
  return n < 0 ? "−" + s : s;
};
const dt = (v) => {
  if (typeof v !== "string" || !v) return null;
  const d = new Date(v);
  return Number.isNaN(d.getTime()) ? null : d;
};
const dshort = (v) => {
  const d = dt(v);
  if (!d) return "—";
  return d.toLocaleDateString("ru-RU", { timeZone: "Europe/Moscow", day: "2-digit", month: "2-digit", year: "numeric" });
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

function ruPlural(n, one, few, many) {
  const mod100 = Math.abs(n) % 100;
  const mod10 = mod100 % 10;
  if (mod100 >= 11 && mod100 <= 14) return many;
  if (mod10 === 1) return one;
  if (mod10 >= 2 && mod10 <= 4) return few;
  return many;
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
    items.push({ id: "cpu", label: "Процессор", value: "—", hint: "загрузка не измерена", status: "unknown" });
  } else if (cpuLoad >= 90) {
    items.push({
      id: "cpu", label: "Процессор", value: `загрузка ${fmt(cpuLoad)}%`,
      hint: "в момент проверки; это может быть рабочая нагрузка, а не вывод о мощности",
      status: "warn",
    });
  } else {
    items.push({
      id: "cpu", label: "Процессор", value: `загрузка ${fmt(cpuLoad)}%`,
      hint: "в момент проверки; мощность процессора не измерялась",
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
    items.push({ id: "memory", label: "Память", value: "—", hint: "загрузка памяти не измерена", status: "unknown" });
  } else {
    const f = sev("memory_pressure");
    items.push({
      id: "memory", label: "Память", value: `занято ${fmt(memLoad, 1)}%`,
      hint: `свободно ${fmt(availMb / 1024, 1)} ГБ из ${fmt(totalMb / 1024, 1)} ГБ`,
      status: f === "high" ? "alert" : f ? "warn" : "ok",
      findingId: f ? "memory_pressure" : null,
    });
  }

  const diskHealth = sev("disk_health");
  const pagefileHdd = sev("pagefile_on_hdd");
  let disk = { id: "disk", label: "Диск", value: "—", hint: "тип носителя не определён", status: "unknown", findingId: null };
  if (diskHealth) {
    disk = {
      ...disk,
      value: sysMedia ? `системный ${sysMedia}` : "есть проблема с накопителем",
      hint: "HealthStatus или ошибки — в находке",
      status: "alert",
      findingId: "disk_health",
    };
  } else if (pagefileHdd) {
    disk = {
      ...disk,
      value: `системный ${sysMedia || "диск"}`,
      hint: "файл подкачки расположен на HDD",
      status: "warn",
      findingId: "pagefile_on_hdd",
    };
  } else if (!modOk("storage.health") || !sysVol) {
    disk = { ...disk, value: sysMedia ? `системный ${sysMedia}` : "—", hint: "состояние накопителя не проверено" };
  } else if (/hdd|hard/i.test(mediaLc)) {
    disk = { ...disk, value: `системный ${sysMedia}`, hint: "HDD медленнее SSD; скорость не замерялась", status: "warn" };
  } else if (/ssd|solid/i.test(mediaLc)) {
    disk = { ...disk, value: `системный ${sysMedia}`, hint: "тип носителя по данным Windows; скорость не замерялась", status: "ok" };
  } else if (sysMedia) {
    disk = { ...disk, value: `системный ${sysMedia}`, hint: "тип носителя не определён" };
  }
  items.push(disk);

  const freePct = num(sysVol && sysVol.free_percent);
  const freeGb = num(sysVol && sysVol.free_gb);
  if (!modOk("volumes.summary") || !sysVol || freePct === null) {
    items.push({
      id: "space", label: "Место",
      value: freeGb !== null ? `свободно ${fmt(freeGb, 1)} ГБ` : "—",
      hint: "свободное место на системном диске не оценено",
      status: "unknown",
    });
  } else {
    const low = sev("low_disk_space");
    items.push({
      id: "space", label: "Место", value: `свободно ${fmt(freePct, 1)}%`,
      hint: `${sysDrive}${freeGb !== null ? ` · ${fmt(freeGb, 1)} ГБ` : ""}`,
      status: low ? "alert" : freePct < 25 ? "warn" : "ok",
      findingId: low ? "low_disk_space" : null,
    });
  }

  const startupCount = num(startup.count);
  if (!modOk("startup.inventory") || startupCount === null) {
    items.push({ id: "startup", label: "Автозагрузка", value: "—", hint: "автозагрузка не проверена", status: "unknown" });
  } else {
    items.push({
      id: "startup", label: "Автозагрузка",
      value: `${fmt(startupCount)} ${ruPlural(startupCount, "запись", "записи", "записей")}`,
      hint: "Win32_StartupCommand — неполный список",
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
    items.push({ id: "stability", label: "Стабильность", value: "—", hint: "журнал событий не проверен", status: "unknown" });
  } else {
    let status = "ok";
    let value = "сбоев не видно";
    let findingId = null;
    const bits = [];
    if (days !== null) bits.push(`за ${fmt(days)} дн.`);
    if (bugN) {
      status = "alert"; value = `bugcheck: ${fmt(bugN)}`; findingId = "bugchecks";
      if (wheaN) bits.push(`WHEA: ${fmt(wheaN)}`);
      if (hangsN) bits.push(`зависаний: ${fmt(hangsN)}`);
      if (unexpN !== null) bits.push(`сбросов: ${fmt(unexpN)}`);
    } else if (wheaN) {
      status = "warn"; value = `WHEA: ${fmt(wheaN)}`; findingId = "whea";
      if (hangsN) bits.push(`зависаний: ${fmt(hangsN)}`);
      if (unexpN !== null) bits.push(`сбросов: ${fmt(unexpN)}`);
    } else if (unexpN !== null && unexpN >= 2) {
      status = "warn"; value = `сбросов: ${fmt(unexpN)}`; findingId = "unexpected_shutdowns";
      if (hangsN) bits.push(`зависаний: ${fmt(hangsN)}`);
    } else if (hangsN >= 2) {
      status = "warn"; value = `зависаний: ${fmt(hangsN)}`; findingId = "app_hangs";
    } else if (days !== null) {
      bits.push("сбоев не видно");
    }
    if (!bits.length) bits.push("сбоев не видно");
    items.push({ id: "stability", label: "Стабильность", value, hint: bits.join(" · "), status, findingId });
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
    limits.push("Поле «системный диск» в отчёте отсутствует; для проверки места принят диск C: по умолчанию.");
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
    limits.push("В отчёте нет результатов модулей: ключевых проверок нет, общая оценка невозможна.");
  } else if (missingExpected.length) {
    limits.push("В отчёте нет данных модулей: " + missingExpected.map((id) => id).join(", ") + ". Это пробел проверки, а не нормальный результат.");
  }
  if (missingCritical.length && presentIds.size) {
    limits.push("Для общей оценки не хватает успешных ключевых проверок: " + missingCritical.join(", ") + ". Отчёт не подтверждает отсутствие проблем.");
  }
  if (partialCount) limits.push(`Часть модулей вернула неполные данные: ${partialCount}. Подробности — в разделе «Как проверялось».`);
  if (invalidOk.length) limits.push("Модули сообщили «ok», но ключевые поля отсутствуют или имеют неверный тип: " + invalidOk.join(", ") + ". Эти проверки засчитаны как неполные.");

  // Disk assessment first: any confirmed/possible disk problem gates write-heavy advice.
  const diskBad = [];
  const diskUnknown = [];
  const diskNotes = [];
  for (const d of disks) {
    const name = text(d.friendly_name) || text(d.name) || "диск";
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
    if (readU !== null && readU > 0) reasons.push(`неисправленные ошибки чтения: ${fmt(readU)}`);
    if (writeU !== null && writeU > 0) reasons.push(`неисправленные ошибки записи: ${fmt(writeU)}`);
    if (reasons.length) {
      diskBad.push({ d, name, reasons, readU, writeU, readT, writeT, health, op });
    } else if (healthLc === "unknown" || !health || opLc === "unknown" || !op) {
      diskUnknown.push({ name, health: health || "нет данных", op: op || "нет данных" });
    }
    if (readT !== null && readT > 0) diskNotes.push(`${name}: всего ошибок чтения — ${fmt(readT)} (это накопленный счётчик, не доказательство текущей аварии).`);
    if (writeT !== null && writeT > 0) diskNotes.push(`${name}: всего ошибок записи — ${fmt(writeT)} (накопленный счётчик).`);
    if (num(d.smart_counters_available) !== null && !d.smart_counters_available) {
      // handled below as a limitation
    }
  }
  const diskRisk = diskBad.length > 0;
  if (diskBad.length) {
    const evidence = diskBad.slice(0, 5).map(({ d, name, reasons, readU, writeU, readT, writeT, health, op }) => {
      const bits = [`${name}: HealthStatus=${health || "нет данных"}, OperationalStatus=${op || "нет данных"}.`];
      if (readU !== null) bits.push(`Неисправленные ошибки чтения: ${fmt(readU)}.`);
      if (writeU !== null) bits.push(`Неисправленные ошибки записи: ${fmt(writeU)}.`);
      if (readT !== null) bits.push(`Всего ошибок чтения: ${fmt(readT)}.`);
      if (writeT !== null) bits.push(`Всего ошибок записи: ${fmt(writeT)}.`);
      bits.push("Причины: " + reasons.join("; ") + ".");
      return bits.join(" ");
    });
    findings.push(label({
      id: "disk_health", severity: "high",
      title: "Есть признаки проблемы с накопителем",
      summary: "Windows Storage вернул ненормальный статус или доступные счётчики сообщают об ошибках. Это повод сначала позаботиться о сохранности данных.",
      evidence,
      recommendation: "Сначала сохраните важные файлы на отдельный носитель и проверьте накопитель. Не запускайте восстановление системы, перенос подкачки и другие тяжёлые операции, пока риск потери данных не оценён.",
      confidence: "Высокая для передаваемых счётчиков; «Healthy» не равно пройденному SMART-тесту, а накопленные счётчики не доказывают текущую аварию.",
    }));
  }
  for (const d of diskUnknown.slice(0, 5)) {
    limits.push(`Состояние накопителя «${d.name}» не оценено: HealthStatus=${d.health}, OperationalStatus=${d.op}. Это не подтверждённая неисправность и не подтверждённое здоровье.`);
  }
  const smartMissing = disks.filter((d) => typeof d.smart_counters_available === "boolean" && !d.smart_counters_available).length;
  if (smartMissing) limits.push(`SMART-счётчики недоступны для ${smartMissing} накопител(я/ей). Статус Windows Storage не заменяет SMART-тест.`);
  for (const n of diskNotes.slice(0, 6)) limits.push(n);
  if (disks.some((d) => text(d.health_status).toLowerCase() === "healthy") && !diskBad.length) {
    limits.push("Windows Storage сообщает HealthStatus=Healthy. Это административный статус, он не является пройденным SMART-тестом и не гарантирует отсутствие ошибок.");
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
    if (totalMb !== null && availMb !== null && load !== null) evidence.push(`Всего ${fmt(totalMb)} МБ, свободно ${fmt(availMb)} МБ, занято ${fmt(load, 1)}%.`);
    else if (load !== null) evidence.push(`Загрузка оперативной памяти по счётчику: ${fmt(load, 1)}%.`);
    if (availMb !== null && totalMb !== null && totalMb > 0) evidence.push(`Свободная доля памяти: ${fmt((availMb / totalMb) * 100, 1)}%.`);
    if (pagesOut !== null) {
      if (pagesOut > 0) evidence.push(`Запись в файл подкачки: ${fmt(pagesOut)} страниц/с. Это может усиливать нагрузку на диск, но не доказывает причину.`);
      else evidence.push("Активной записи в файл подкачки на момент снимка не зафиксировано.");
    }
    if (pagesIn !== null) evidence.push(`Чтение из файла подкачки: ${fmt(pagesIn)} страниц/с.`);
    if (pageFaults !== null) evidence.push(`Страничных обращений: ${fmt(pageFaults)}/с (включая мягкие).`);
    const procs = rows(obj(data.processes).top_memory);
    const parts = [];
    for (const p of procs.slice(0, 4)) {
      const ws = num(p.ws_mb);
      if (p.name && ws !== null) parts.push(`${p.name} — ${fmt(ws)} МБ`);
    }
    if (parts.length) evidence.push("Самые большие процессы на момент проверки: " + parts.join("; ") + ".");
    findings.push(label({
      id: "memory_pressure", severity: load !== null && load >= 90 ? "high" : "medium",
      title: "На момент проверки память загружена почти полностью",
      summary: "Свободной памяти мало, и/или система активно обращается к файлу подкачки. Это может влиять на отзывчивость. Один снимок не доказывает постоянную причину.",
      evidence,
      recommendation: "Закрыть лишние вкладки и программы и повторить наблюдение. Вопрос увеличения памяти решать только после проверки точной модели, числа слотов и совместимости модулей; универсальной рекомендации по покупке здесь нет.",
      confidence: "Средняя: один снимок состояния. Для причинности нужны повторные измерения и нагрузка.",
    }));
  } else if (totalMb !== null && availMb !== null) {
    const pct = load !== null ? load : (totalMb > 0 ? (1 - availMb / totalMb) * 100 : null);
    positives.push(`На момент проверки память не была переполнена: свободно ${fmt(availMb)} МБ из ${fmt(totalMb)} МБ${pct !== null ? ` (занято ${fmt(pct, 1)}%)` : ""}.`);
  }

  for (const pf of rows(mem.pagefiles)) {
    const path = text(pf.name);
    const m = path.match(/^([A-Za-z]):/);
    const vol = m ? volByLetter(volumes, m[1]) : null;
    const media = text(vol && vol.media_type).toLowerCase();
    if (vol && /hdd|hard/i.test(media)) {
      const evidence = [
        `Файл подкачки: ${path}${num(pf.allocated_mb) !== null ? `, выделено ${fmt(num(pf.allocated_mb))} МБ.` : "."}`,
        `Диск ${normDrive(vol.drive_letter) || "?"} определён как HDD.`,
      ];
      if (pagesOut !== null && pagesOut > 0) evidence.push(`На момент проверки — запись подкачки ${fmt(pagesOut)} страниц/с.`);
      const sysIsSsd = systemVol && /ssd|solid/i.test(text(systemVol.media_type));
      const rec = diskRisk
        ? "Сначала сохраните данные и оцените состояние диска. Настройки файла подкачки не меняйте до этого."
        : (sysIsSsd && num(systemVol.free_gb) !== null && num(systemVol.free_gb) >= 20
          ? `После резервной копии можно рассмотреть перенос файла подкачки на системный SSD ${sysDrive}. Предварительно проверьте требования к аварийным дампам и текущие настройки.`
          : "Настройки файла подкачки не меняйте без резервной копии и проверки, что подходящий SSD действительно есть и на нём достаточно места.");
      findings.push(label({
        id: "pagefile_on_hdd", severity: "medium",
        title: "Файл подкачки расположен на HDD",
        summary: "Windows может обращаться к файлу подкачки на медленном диске. Это факт о конфигурации; его влияние на скорость нужно проверять по нагрузке.",
        evidence,
        recommendation: rec,
        confidence: "Высокая для пути и типа диска по данным Windows; влияние на конкретный симптом не доказано.",
      }));
    } else if (m && !vol) {
      limits.push(`Не удалось определить тип диска для файла подкачки ${path}.`);
    } else if (m && media && !/ssd|solid|hdd|hard/i.test(media)) {
      limits.push(`Тип носителя для файла подкачки ${path} неизвестен (media_type=${text(vol && vol.media_type) || "—"}).`);
    }
  }

  const systemVolName = sysDrive;
  if (systemVol) {
    const freeGb = num(systemVol.free_gb), freePct = num(systemVol.free_percent);
    const lowByGb = freeGb !== null && freeGb < 12;
    const lowByPct = freePct !== null && freePct < 10;
    if (lowByGb || lowByPct) {
      const ev = [];
      if (freeGb !== null) ev.push(`${systemVolName} свободно ${fmt(freeGb, 1)} ГБ${freePct !== null ? ` (${fmt(freePct, 1)}%).` : "."}`);
      else if (freePct !== null) ev.push(`${systemVolName} свободно ${fmt(freePct, 1)}% объёма.`);
      findings.push(label({
        id: "low_disk_space", severity: "high",
        title: `На системном диске ${systemVolName} мало свободного места`,
        summary: "При нехватке места Windows Update, временные файлы и программы могут работать нестабильно. Это снимок, а не прогноз.",
        evidence: ev,
        recommendation: diskRisk
          ? "Сначала сохраните важные данные и оцените состояние накопителя. Освобождение места и очистку отложите до этого."
          : "Освободите место штатными средствами Windows. Не удаляйте вручную папки Windows и Program Files. Если места не хватает, подбор накопителя делайте по точной модели устройства.",
        confidence: "Высокая для текущего свободного места; порог условный.",
      }));
    }
  } else {
    limits.push(`Данные о системном диске ${systemVolName} отсутствуют — оценить свободное место нельзя.`);
  }
  if (systemVol && /ssd|solid/i.test(text(systemVol.media_type))) {
    positives.push(`Системный диск ${systemVolName} — SSD (по данным Windows Storage).`);
  }

  const bugchecks = rows(events.bugchecks);
  const whea = rows(events.whea);
  if (bugchecks.length) {
    const evidence = bugchecks.slice(0, 5).map((b) => `${dshort(b.time_utc)}: bugcheck ${text(b.code) || "код не указан"}`);
    if (whea.length) evidence.push(`Также найдены события WHEA: ${whea.length}.`);
    findings.push(label({
      id: "bugchecks", severity: "high",
      title: "В журнале есть аварийные завершения Windows (bugcheck)",
      summary: "Windows зафиксировала критическую ошибку. Код помогает сузить класс проблемы, но не доказывает конкретный драйвер.",
      evidence,
      recommendation: "Сохраните код и дату. Проверьте драйверы и обновления для точной модели на сайте производителя. Если ошибка повторится — нужен разбор дампа или помощник.",
      confidence: "Средняя: есть событие, но конкретная причина не установлена.",
    }));
  } else if (whea.length) {
    findings.push(label({
      id: "whea", severity: "medium",
      title: "В журнале есть события WHEA об ошибках оборудования",
      summary: "Это сообщения об аппаратных ошибках. По одному факту события нельзя сказать, исправимая это ошибка и связана ли она с драйвером.",
      evidence: whea.slice(0, 3).map((w) => `${dshort(w.time_utc)}: WHEA event ${text(w.id) || "?"}${w.provider ? ` (${text(w.provider)})` : ""}`),
      recommendation: "Проверьте код события и события вокруг него, драйверы и обновления производителя. При повторении — диагностика у специалиста.",
      confidence: "Средняя: это признак, а не диагноз.",
    }));
  }

  const kp41 = num(events.kernel_power_41_count);
  const unexpected = num(events.unexpected_shutdown_count);
  if (unexpected !== null && unexpected >= 2 && !bugchecks.length) {
    findings.push(label({
      id: "unexpected_shutdowns", severity: "medium",
      title: "Windows перезапускалась без нормального завершения",
      summary: "В журнале есть события неожиданного выключения (EventLog 6008). Это признак, а не установленная причина.",
      evidence: [`Неожиданных выключений: ${fmt(unexpected)}${kp41 !== null ? `; Kernel-Power 41: ${fmt(kp41)}` : ""}.`],
      recommendation: "Проверьте питание/батарею и журналы. Если есть bugcheck, его код важнее.",
      confidence: "Средняя: причина не установлена.",
    }));
  }

  const hangs = rows(events.app_hangs);
  if (hangs.length >= 2) {
    findings.push(label({
      id: "app_hangs", severity: "medium",
      title: "Приложения и оболочка Windows периодически перестают отвечать",
      summary: "В журнале Application есть события Application Hang 1002. Журнал подтверждает симптомы, но не их причину.",
      evidence: [`Записей о зависаниях: ${hangs.length}. ` + hangs.slice(0, 3).map((h) => `${text(h.app) || "приложение"} — ${dshort(h.time_utc)}`).join("; ")],
      recommendation: "Проверьте память, обновления и драйверы. Если зависает конкретная программа — переустановите её; для системной оболочки проверьте обновления Windows.",
      confidence: "Средняя: журнал не указывает причину.",
    }));
  }

  const updates = rows(events.update_failures);
  if (updates.length) {
    const updRec = diskRisk
      ? "Сначала сохраните данные и оцените состояние диска. Состояние Центра обновления Windows проверьте после этого."
      : "Проверьте текущее состояние Центра обновления Windows: ошибки в истории не доказывают, что проблема осталась сейчас. Для восстановления используйте штатные средства Microsoft по инструкции.";
    const updEvidence = updates.slice(0, 5).map((u) => `${dshort(u.time_utc)}: ${text(u.code) || "без кода"}`);
    if (events.update_success_after_last_failure === true) updEvidence.push("После последней ошибки в журнале есть успешные события установки (WindowsUpdateClient 19).");
    findings.push(label({
      id: "update_failures", severity: "medium",
      title: "В истории Windows Update есть ошибки",
      summary: "В журнале есть неудачные попытки обновления. Это история за период; она не доказывает, что обновления не работают сейчас.",
      evidence: updEvidence,
      recommendation: updRec,
      confidence: "Средняя: есть только факт ошибки в прошлом.",
    }));
  }

  const gpus = rows(data.gpus);
  const oldGpus = gpus.map((g) => ({ g, age: ageYears(g.driver_date, ref) })).filter((x) => x.age !== null && x.age >= 3);
  if (oldGpus.length) {
    findings.push(label({
      id: "old_gpu_drivers", severity: "info",
      title: "Драйвер видеокарты давно не обновлялся — это наблюдение",
      summary: "Дата драйвера — только наблюдение. Возраст сам по себе не доказывает ошибку или причину тормозов.",
      evidence: oldGpus.map(({ g, age }) => `${text(g.name) || "GPU"}: драйвер ${text(g.driver_version) || "—"} от ${dshort(g.driver_date)} (≈${fmt(age, 1)} года).`),
      recommendation: "Проверьте наличие официального обновления для точной модели у производителя. Не обновляйте только из-за даты и не используйте драйвер-паки.",
      confidence: "Наблюдение; влияние на симптом не доказано.",
    }));
  }

  const bios = obj(data.bios);
  const biosAge = ageYears(bios.release_date, ref);
  if (biosAge !== null && biosAge >= 5) {
    findings.push(label({
      id: "old_bios", severity: "info",
      title: "BIOS давно не обновлялся — это наблюдение",
      summary: "Сама по себе дата BIOS не доказывает проблему. Обновление прошивки — отдельная рискованная операция, а не автоматическая рекомендация.",
      evidence: [`BIOS ${text(bios.version) || "—"} от ${dshort(bios.release_date)} (≈${fmt(biosAge, 1)} года).`],
      recommendation: "Проверьте на сайте производителя, есть ли исправления для вашей точной модели. Без необходимости и без резервной копии прошивку не обновляйте.",
      confidence: "Наблюдение; связь с симптомом не установлена.",
    }));
  }

  // The automatic collector never performs a stress test; imported stress data is not trusted.
  limits.push("Температуру под нагрузкой в этом скане не проверяли. ACPI-датчики не всегда отражают температуру ядра и не доказывают отсутствие перегрева.");
  const acpi = (Array.isArray(thermal.acpi_zones_c) ? thermal.acpi_zones_c : []).map(num).filter((v) => v !== null);
  if (acpi.length) limits.push("ACPI-зоны: " + acpi.map((v) => `${fmt(v, 1)} °C`).join(", ") + " — это не температура ядра и не стресс-тест.");

  const startupCount = num(obj(data.startup).count);
  if (startupCount !== null && startupCount >= 15) {
    findings.push(label({
      id: "many_startup", severity: "low",
      title: "Много записей в автозагрузке",
      summary: "Большое количество записей может задерживать вход в систему. Само число не доказывает причину.",
      evidence: [`Найдено записей Win32_StartupCommand: ${fmt(startupCount)}.`],
      recommendation: "Отключайте только понятные ненужные программы; антивирус, драйверы и средства доступа оставляйте.",
      confidence: "Низкая: это частичный список, а не все механизмы автозапуска.",
    }));
  }
  limits.push("Автозагрузка: Win32_StartupCommand — не полный список задач, служб и UWP-приложений; поле command не собирается.");

  for (const item of rows(data.cleanup)) {
    const size = num(item.size_mb);
    if (size === null) continue;
    if (item.id === "livekernel_dumps" && size >= 500) {
      findings.push(label({
        id: "livekernel_dumps", severity: "info",
        title: "Аварийные дампы занимают место (логический размер)",
        summary: "Это следы системных сбоев. Размер — логический объём, а не обещание безопасно освободить столько же. Это не главная причина тормозов.",
        evidence: [`${text(item.label) || "LiveKernelReports"}: ${fmt(size, 1)} МБ${item.truncated ? " (обход был ограничен)" : ""}.`],
        recommendation: "Сначала разберитесь с аварией. Удаляйте дампы только после этого или перенесите их для анализа.",
        confidence: "Информационно.",
      }));
    }
  }
  if (modules.some((m) => m.id === "cleanup.sizes" && moduleStatus(m) === "skipped")) {
    limits.push("Размеры временных папок не собирались: это необязательный расширенный режим.");
  }
  const trunc = obj(events.truncated);
  if (Object.keys(trunc).some((k) => trunc[k] === true)) {
    const capped = Object.keys(trunc).filter((k) => trunc[k] === true);
    limits.push("Выборки журналов ограничены лимитом запроса: " + capped.join(", ") + ". Числа могут быть занижены.");
  }

  if (data.elevated === false) limits.push("Агент был запущен без прав администратора — часть данных (SMART, драйверы) могла быть недоступна.");
  const codeErrors = rows(diagnostics.errors);
  if (codeErrors.length) {
    const names = codeErrors.slice(0, 5).map((e) => `${text(e.module) || "?"}${text(e.error_class) ? `: ${text(e.error_class)}` : ""}`);
    limits.push("Некоторые проверки завершились ошибкой: " + names.join("; ") + ".");
  }
  limits.push("Это снимок на момент проверки, а не постоянное наблюдение. Он не заменяет очный осмотр и не гарантирует отсутствие проблем в другое время.");
  limits.push("Выводы сформированы автоматически по заданным правилам; эталонная техника и совместимость комплектующих не проверялись.");
  limits.push("Точные рекомендации по покупке ОЗУ или накопителя требуют модели устройства, числа слотов, типа памяти и проверки совместимости. Этот отчёт их не даёт.");
  if (omarchyOffer) limits.push("Совместимость Omarchy с конкретным железом в этом отчёте не проверялась: сначала попробуйте загрузочную флешку без установки.");

  // No concrete RAM/SSD part numbers, prices or vendor-specific updates.
  // A generic next step is allowed only when the observation actually exists.
  if (memoryPressure) {
    upgrades.push({
      id: "manual_ram_check", priority: "Только после проверки",
      title: "Если нехватка памяти подтвердится повторными наблюдениями",
      action: "Уточните точную модель устройства, число слотов и установленные модули по документации производителя. Подбирайте память только по подтверждённой совместимости.",
      why: "Один снимок не доказывает постоянную нехватку памяти; установка модуля без проверки может быть бесполезной.",
      price_hint: "Цены и модели не подбираются автоматически.",
    });
  }
  if (!diskRisk && systemVol && num(systemVol.free_percent) !== null && num(systemVol.free_percent) < 25) {
    upgrades.push({
      id: "manual_disk_cleanup", priority: "Сначала без покупок",
      title: "Если свободное место мешает работе — сначала штатная очистка",
      action: "Посмотрите, чем занят диск, и используйте средства Windows для удаления ненужных временных файлов. Подбор нового накопителя — только после проверки точной модели и интерфейса.",
      why: "Свободное место ниже 25% — повод наблюдать, но не автоматическое показание к покупке SSD.",
      price_hint: "Конкретный накопитель и цену здесь не подбираем.",
    });
  }
  if (oldGpus.length || (biosAge !== null && biosAge >= 5)) {
    upgrades.push({
      id: "manual_driver_check", priority: "Наблюдение",
      title: "Проверьте актуальность драйверов и BIOS по точной модели",
      action: "Найдите модель устройства на сайте производителя и посмотрите список исправлений. Обновление оправдано, только если оно относится к вашей проблеме или закрывает уязвимость.",
      why: "Возраст драйвера или BIOS сам по себе не доказывает причину тормозов; здесь нет персональных рекомендаций и ссылок на файлы.",
      price_hint: "Бесплатно, но требует резервной копии и осторожности с прошивкой.",
    });
  }

  findings.sort((a, b) => (RANK[a.severity] ?? 9) - (RANK[b.severity] ?? 9) || a.title.localeCompare(b.title, "ru"));
  const high = findings.filter((f) => f.severity === "high");
  let verdict;
  if (!coverageSufficient) {
    verdict = "Недостаточно данных для общей оценки: часть ключевых проверок не выполнена. Можно рассматривать только отдельные наблюдения ниже, но не отсутствие проблем.";
  } else if (high.length) {
    verdict = "Главные темы: " + high.slice(0, 3).map((f) => f.title).join("; ") + ". Это наблюдения по доступным данным, а не окончательный диагноз.";
  } else if (findings.length) {
    verdict = "Критичных находок нет, но есть замечания ниже. Это не гарантия исправности.";
  } else {
    verdict = "Критичных проблем по проверенным правилам не обнаружено. Это не гарантия: смотрите ограничения и покрытие проверок.";
  }
  return {
    verdict, findings, positives, upgrades, limits, coverage, omarchyOffer,
    balance: buildBalance(data, findings, okIds),
    rules_version: RULES_VERSION,
  };
}
