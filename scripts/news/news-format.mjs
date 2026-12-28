// Shared formatting helpers for the Diagnorium news pipeline (pages, SVG covers,
// OG render models). Kept dependency-free and deterministic: the same input must
// produce the same strings on the Mac and on the Finnish VDS.

export const RU_MONTHS = ["января", "февраля", "марта", "апреля", "мая", "июня", "июля", "августа", "сентября", "октября", "ноября", "декабря"];
export const EN_MONTHS = ["January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"];

export function formatDate(date, lang) {
  const [y, m, d] = String(date).split("-").map(Number);
  if (!y || !m || !d) return String(date);
  if (lang === "en") return `${EN_MONTHS[m - 1]} ${d}, ${y}`;
  return `${d} ${RU_MONTHS[m - 1]} ${y}`;
}

// Format a finite number for a news cover: EN grouping is 19,600 / 13.4;
// RU grouping is 19 600 / 13,4. Values are shared between languages, only the
// separators differ.
export function formatNumber(value, lang, decimals) {
  const num = Number(value);
  if (!Number.isFinite(num)) return String(value);
  let fixed;
  if (Number.isInteger(decimals)) {
    fixed = num.toFixed(Math.max(0, Math.min(6, decimals)));
  } else if (Number.isInteger(num)) {
    fixed = String(num);
  } else {
    const frac = String(num).split(".")[1] || "";
    fixed = num.toFixed(Math.min(3, frac.length));
  }
  const [intPart, fracPart = ""] = fixed.split(".");
  const groupSep = lang === "en" ? "," : " ";
  const grouped = intPart.replace(/\B(?=(\d{3})+(?!\d))/g, groupSep);
  const decSep = lang === "en" ? "." : ",";
  return fracPart ? `${grouped}${decSep}${fracPart}` : grouped;
}

export function escapeXml(value) {
  return String(value)
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;")
    .replaceAll("'", "&#39;");
}
