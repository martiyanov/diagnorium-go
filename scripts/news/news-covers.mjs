// Deterministic editorial covers for Diagnorium News (B106).
//
// Two renderers share one controlled model:
//   * renderCoverSvg() — inline 16:9 SVG (viewBox 1200×675) for article pages and
//     feed cards. It uses the page's local Golos Text / JetBrains Mono fonts and
//     contains no external resources, <script>, <image>, links or event handlers.
//   * render_og.py — Python/PIL renders the same model to a 1200×630 PNG for
//     og:image/twitter:image. On the Finnish VDS Pillow + Lato are available; no
//     Chromium/rsvg/ImageMagick is needed. If Python/PIL is unavailable, existing
//     PNGs are kept and missing ones fall back to the language news OG card.
//
// The bot only supplies validated facts/labels (see news-schema.mjs); template
// markup is never taken from posts.json or an incoming draft.
import fs from "node:fs";
import path from "node:path";
import { execFileSync } from "node:child_process";
import { fileURLToPath } from "node:url";
import { formatDate, formatNumber, escapeXml } from "./news-format.mjs";
import {
  CLAIM_LABELS,
  COVER_THEMES,
  DEFAULT_CATEGORY_THEME,
  categoryLabel,
  coverAlt,
  hasEditorialCover,
  normalizeVisualType,
} from "./news-schema.mjs";

const here = path.dirname(fileURLToPath(import.meta.url));
export const repo = path.resolve(here, "..", "..");
export const site = path.join(repo, "landing", "diagnorium");
const rendererPath = path.join(here, "render_og.py");

export const COVER_WIDTH = 1200;
export const COVER_HEIGHT = 675; // 16:9
export const OG_WIDTH = 1200;
export const OG_HEIGHT = 630;

export const THEMES = {
  jade: {
    bg: "#f2f5ef", text: "#13211c", soft: "#22332c", muted: "#5c6c63", line: "#c2cfc8",
    accent: "#125e52", signal: "#e26038", brand: "#13211c", url: "#5c6c63",
    panel: "#10241f", panelText: "#edf6f1", panelMuted: "#9db9ae", panelLine: "#2b473e", panelNode: "#17332c",
    barTrack: "#2b473e", barFill: "#e26038", barFill2: "#8ad9c4",
  },
  signal: {
    bg: "#f2f5ef", text: "#13211c", soft: "#22332c", muted: "#5c6c63", line: "#d7c4bc",
    accent: "#b8481f", signal: "#125e52", brand: "#13211c", url: "#5c6c63",
    panel: "#10241f", panelText: "#edf6f1", panelMuted: "#9db9ae", panelLine: "#2b473e", panelNode: "#17332c",
    barTrack: "#2b473e", barFill: "#e26038", barFill2: "#8ad9c4",
  },
  ink: {
    bg: "#10241f", text: "#edf6f1", soft: "#d6e6dd", muted: "#9db9ae", line: "#2b473e",
    accent: "#8ad9c4", signal: "#e26038", brand: "#edf6f1", url: "#9db9ae",
    panel: "#0b1a16", panelText: "#edf6f1", panelMuted: "#9db9ae", panelLine: "#2b473e", panelNode: "#143028",
    barTrack: "#2b473e", barFill: "#e26038", barFill2: "#8ad9c4",
  },
};

function loc(value, lang) {
  return value && typeof value === "object" ? String(value[lang] || "") : "";
}

export function resolveVisual(post, lang) {
  const raw = post?.visual;
  if (!raw) return null;
  const type = normalizeVisualType(raw.type);
  if (!type) return null;
  const out = { type, title: loc(raw.title, lang), attribution: loc(raw.attribution, lang) };
  if (type === "number") {
    out.value = raw.value;
    out.decimals = Number.isInteger(raw.decimals) ? raw.decimals : undefined;
    out.prefix = raw.prefix || "";
    out.suffix = raw.suffix || "";
    out.unit = loc(raw.unit, lang);
    out.label = loc(raw.label, lang);
    out.displayValue = `${out.prefix}${formatNumber(raw.value, lang, out.decimals)}${out.suffix}`;
  } else if (type === "comparison") {
    const decimals = Number.isInteger(raw.decimals) ? raw.decimals : undefined;
    const values = raw.bars.map((bar) => bar.value);
    const axisMax = raw.max !== undefined ? raw.max : Math.max(...values, 0);
    out.unit = loc(raw.unit, lang);
    out.decimals = decimals;
    out.axisMin = 0;
    out.axisMax = axisMax > 0 ? axisMax : 1;
    out.axisMaxDisplay = formatNumber(out.axisMax, lang, decimals);
    out.bars = raw.bars.map((bar) => ({
      value: bar.value,
      label: loc(bar.label, lang),
      note: loc(bar.note, lang),
      displayValue: formatNumber(bar.value, lang, decimals),
      ratio: axisMax > 0 ? bar.value / axisMax : 0,
    }));
  } else if (type === "schema") {
    out.steps = raw.steps.map((step) => ({ label: loc(step.label, lang), note: loc(step.note, lang) }));
  } else if (type === "timeline") {
    out.items = raw.items.map((item) => ({ when: loc(item.when, lang), label: loc(item.label, lang), note: loc(item.note, lang) }));
  } else if (type === "typography") {
    out.kicker = loc(raw.kicker, lang);
    out.headline = loc(raw.headline, lang);
    out.label = loc(raw.label, lang);
  }
  return out;
}

function resolveTheme(post, { forOg = false } = {}) {
  const requested = (forOg && post.og_image?.theme) || post.cover?.theme || DEFAULT_CATEGORY_THEME[post.category] || "jade";
  return COVER_THEMES.includes(requested) ? requested : "jade";
}

export function buildCoverModel(post, lang, { forOg = false } = {}) {
  const en = lang === "en";
  const v = post[lang];
  const theme = resolveTheme(post, { forOg });
  const claimNote = loc(post.claim_note, lang);
  const cat = categoryLabel(post, lang);
  const kicker = [cat, post.project].filter(Boolean).join(" · ") || v.tag || (en ? "News" : "Новости");
  // A cover/og_image without a visual spec still gets a controlled typography
  // template (title/claim) instead of crashing or drawing an empty panel.
  const visual = resolveVisual(post, lang) || {
    type: "typography",
    title: "",
    attribution: claimNote,
    kicker: v.tag || kicker,
    headline: v.title,
    label: v.summary || "",
  };
  const caption = loc(post.cover?.caption, lang) || claimNote || visual?.attribution || "";
  return {
    lang,
    slug: post.slug,
    id: post.id || post.slug,
    kind: visual ? visual.type : "typography",
    theme,
    palette: THEMES[theme],
    title: v.title,
    summary: v.summary || "",
    kicker,
    dateText: formatDate(post.date, lang),
    alt: coverAlt(post, lang),
    caption,
    claimLabel: post.claim_status ? CLAIM_LABELS[post.claim_status]?.[lang] || "" : "",
    claimNote,
    attribution: visual?.attribution || claimNote || "",
    visual,
    brandName: "Diagnorium",
    brandTagline: en ? "Diagnorium News" : "Новости Diagnorium",
    siteUrl: en ? "diagnorium.com/en/news" : "diagnorium.ru/news",
    width: forOg ? OG_WIDTH : COVER_WIDTH,
    height: forOg ? OG_HEIGHT : COVER_HEIGHT,
  };
}

// --- SVG template -----------------------------------------------------------

const SANS = "'Golos Text', 'Segoe UI', Arial, sans-serif";
const MONO = "'JetBrains Mono', 'SFMono-Regular', Menlo, Consolas, monospace";

function round(n) {
  return Math.round(n * 100) / 100;
}

function charFactor(ch) {
  if (ch === " " || ch === "\u00A0") return 0.3;
  if ("ilI!|.,:;'’".includes(ch)) return 0.3;
  if ("mwMWЖШЩЮ".includes(ch)) return 0.84;
  if ("—–".includes(ch)) return 0.55;
  if (/[A-ZА-ЯЁ]/.test(ch)) return 0.68;
  if (/[0-9]/.test(ch)) return 0.6;
  return 0.55;
}

export function estimateTextWidth(text, fontSize, weight = 400) {
  let width = 0;
  for (const ch of String(text)) width += charFactor(ch) * fontSize;
  return width * (weight >= 600 ? 1.04 : 1);
}

export function wrapWords(text, maxWidth, fontSize, weight = 400, maxLines = 3) {
  const words = String(text || "").replace(/\s+/g, " ").trim().split(" ").filter(Boolean);
  const lines = [];
  let current = "";
  for (const word of words) {
    const next = current ? `${current} ${word}` : word;
    if (!current || estimateTextWidth(next, fontSize, weight) <= maxWidth) {
      current = next;
    } else {
      lines.push(current);
      current = word;
    }
  }
  if (current) lines.push(current);
  if (lines.length <= maxLines) return lines;
  const kept = lines.slice(0, maxLines);
  let last = kept[maxLines - 1];
  while (last.length > 1 && estimateTextWidth(`${last}…`, fontSize, weight) > maxWidth) last = last.slice(0, -1).trimEnd();
  kept[maxLines - 1] = `${last}…`;
  return kept;
}

function fitTitle(text, maxWidth, sizes, weight, maxLines) {
  for (const size of sizes) {
    const lines = wrapWords(text, maxWidth, size, weight, maxLines);
    const truncated = lines.some((line) => line.endsWith("…"));
    if (!truncated && lines.length <= maxLines) return { size, lines };
  }
  const size = sizes[sizes.length - 1];
  return { size, lines: wrapWords(text, maxWidth, size, weight, maxLines) };
}

function svgText(x, y, text, { size = 16, weight = 400, fill = "#13211c", font = "sans", anchor = "start", ls = null } = {}) {
  const attrs = [
    `x="${round(x)}"`,
    `y="${round(y)}"`,
    `font-family="${font === "mono" ? MONO : SANS}"`,
    `font-size="${round(size)}"`,
    `font-weight="${weight}"`,
    `fill="${fill}"`,
  ];
  if (anchor !== "start") attrs.push(`text-anchor="${anchor}"`);
  if (ls) attrs.push(`letter-spacing="${ls}"`);
  return `<text ${attrs.join(" ")}>${escapeXml(text)}</text>`;
}

function svgRect(x, y, w, h, fill, rx = 0, extra = "") {
  const attrs = [`x="${round(x)}"`, `y="${round(y)}"`, `width="${round(w)}"`, `height="${round(h)}"`, `fill="${fill}"`];
  if (rx) attrs.push(`rx="${round(rx)}"`);
  if (extra) attrs.push(extra);
  return `<rect ${attrs.join(" ")}/>`;
}

function svgLine(x1, y1, x2, y2, stroke, width = 1) {
  return `<line x1="${round(x1)}" y1="${round(y1)}" x2="${round(x2)}" y2="${round(y2)}" stroke="${stroke}" stroke-width="${round(width)}"/>`;
}

function svgCircle(cx, cy, r, fill) {
  return `<circle cx="${round(cx)}" cy="${round(cy)}" r="${round(r)}" fill="${fill}"/>`;
}

// D / Scan brand mark from assets/logo.svg, recoloured for the theme.
function svgBrandMark(x, y, size, brand, signal) {
  const scale = round((size / 128) * 1000) / 1000;
  return [
    `<g transform="translate(${round(x)} ${round(y)}) scale(${scale})">`,
    `<path fill="${brand}" fill-rule="evenodd" d="M16 14H58C93 14 112 34 112 64S93 114 58 114H16ZM36 34V94H58C79 94 92 82 92 64S79 34 58 34Z"/>`,
    `<path fill="${brand}" d="M34 59H63V69H34Z"/>`,
    `<rect x="54" y="46" width="24" height="36" rx="3" fill="${brand}"/>`,
    `<rect x="60" y="52" width="12" height="24" rx="1" fill="${signal}"/>`,
    `</g>`,
  ].join("");
}

function attributionBlock(model) {
  const text = model.visual?.attribution || model.attribution || "";
  if (!text) return [];
  return wrapWords(text, 372, 13, 500, 2);
}

function drawPanelNumber(model, x, y, w, bottomY) {
  const v = model.visual;
  const p = model.palette;
  const out = [];
  let cursor = y;
  if (v.title) {
    out.push(svgText(x, cursor + 12, v.title.toUpperCase(), { size: 11.5, weight: 600, fill: p.panelMuted, font: "mono", ls: ".08em" }));
    cursor += 34;
  } else {
    cursor += 10;
  }
  const display = v.displayValue;
  let valueSize = 104;
  while (valueSize > 56 && estimateTextWidth(display, valueSize, 700) > w) valueSize -= 6;
  const valueY = Math.max(cursor + valueSize * 0.82, y + 128);
  out.push(svgText(x, valueY, display, { size: valueSize, weight: 700, fill: p.panelText }));
  let labelY = valueY + 44;
  out.push(svgText(x, labelY, v.unit, { size: 22, weight: 600, fill: p.panelText }));
  labelY += 34;
  if (v.label) {
    const lines = wrapWords(v.label, w, 16.5, 500, 3);
    lines.forEach((line, i) => out.push(svgText(x, labelY + i * 23, line, { size: 16.5, weight: 500, fill: p.panelMuted })));
  }
  const attrLines = attributionBlock(model);
  const attrStart = bottomY - 16 - (attrLines.length - 1) * 17;
  attrLines.forEach((line, i) => out.push(svgText(x, attrStart + i * 17, line, { size: 13, weight: 500, fill: p.panelMuted })));
  return out;
}

function drawPanelComparison(model, x, y, w, bottomY) {
  const v = model.visual;
  const p = model.palette;
  const out = [];
  let cursor = y;
  if (v.title) {
    out.push(svgText(x, cursor + 12, v.title.toUpperCase(), { size: 11.5, weight: 600, fill: p.panelMuted, font: "mono", ls: ".08em" }));
    cursor += 36;
  } else {
    cursor += 12;
  }
  const rowH = 86;
  v.bars.forEach((bar, i) => {
    const rowY = cursor + i * rowH;
    out.push(svgText(x, rowY + 14, bar.label, { size: 17, weight: 600, fill: p.panelText }));
    const valueText = `${bar.displayValue}${v.unit ? ` ${v.unit}` : ""}`;
    out.push(svgText(x + w, rowY + 14, valueText, { size: 15, weight: 600, fill: p.panelText, font: "mono", anchor: "end" }));
    out.push(svgRect(x, rowY + 26, w, 22, p.barTrack, 4));
    const fill = i === 0 ? p.barFill : p.barFill2;
    // Bars start at zero: a zero value renders no fill at all (never a minimum stub).
    const barWidth = bar.ratio > 0 ? Math.max(2, w * bar.ratio) : 0;
    if (barWidth > 0) {
      out.push(
        `<rect x="${round(x)}" y="${round(rowY + 26)}" width="${round(barWidth)}" height="22" rx="4" fill="${fill}" class="news-bar-fill" data-bar-value="${round(bar.value)}" data-bar-ratio="${round(bar.ratio)}"/>`,
      );
    }
  });
  const lastTrackY = cursor + (v.bars.length - 1) * rowH + 26;
  const maxLabel = `${formatNumber(v.axisMax, model.lang, v.decimals)}${v.unit ? ` ${v.unit}` : ""}`;
  // Zero baseline is explicit: every bar starts at the same left edge (0).
  out.push(svgText(x, lastTrackY + 36, "0", { size: 11, weight: 500, fill: p.panelMuted, font: "mono" }));
  out.push(svgText(x + w, lastTrackY + 36, maxLabel, { size: 11, weight: 500, fill: p.panelMuted, font: "mono", anchor: "end" }));
  const attrLines = attributionBlock(model);
  const attrStart = bottomY - 16 - (attrLines.length - 1) * 17;
  attrLines.forEach((line, i) => out.push(svgText(x, attrStart + i * 17, line, { size: 13, weight: 500, fill: p.panelMuted })));
  return out;
}

function drawPanelSchema(model, x, y, w, bottomY) {
  const v = model.visual;
  const p = model.palette;
  const out = [];
  let cursor = y;
  if (v.title) {
    out.push(svgText(x, cursor + 12, v.title.toUpperCase(), { size: 11.5, weight: 600, fill: p.panelMuted, font: "mono", ls: ".08em" }));
    cursor += 36;
  } else {
    cursor += 12;
  }
  v.steps.forEach((step, i) => {
    const labelLines = wrapWords(step.label, w - 32, 16, 600, 2);
    const noteLines = step.note ? wrapWords(step.note, w - 32, 13, 500, 2) : [];
    const height = 14 + labelLines.length * 20 + (noteLines.length ? 6 + noteLines.length * 16 : 0) + 10;
    out.push(svgRect(x, cursor, w, height, p.panelNode, 6));
    out.push(svgRect(x, cursor, 4, height, p.barFill, 2));
    let ty = cursor + 26;
    labelLines.forEach((line) => {
      out.push(svgText(x + 16, ty, line, { size: 16, weight: 600, fill: p.panelText }));
      ty += 20;
    });
    noteLines.forEach((line) => {
      out.push(svgText(x + 16, ty + 2, line, { size: 13, weight: 500, fill: p.panelMuted }));
      ty += 16;
    });
    cursor += height;
    if (i < v.steps.length - 1) {
      const arrowX = x + 22;
      out.push(svgLine(arrowX, cursor + 3, arrowX, cursor + 17, p.panelMuted, 1.5));
      out.push(`<path d="M${round(arrowX - 5)} ${round(cursor + 12)}L${round(arrowX)} ${round(cursor + 20)}L${round(arrowX + 5)} ${round(cursor + 12)}Z" fill="${p.panelMuted}"/>`);
      cursor += 24;
    }
  });
  const attrLines = attributionBlock(model);
  const attrStart = bottomY - 16 - (attrLines.length - 1) * 17;
  attrLines.forEach((line, i) => out.push(svgText(x, attrStart + i * 17, line, { size: 13, weight: 500, fill: p.panelMuted })));
  return out;
}

function drawPanelTimeline(model, x, y, w, bottomY) {
  const v = model.visual;
  const p = model.palette;
  const out = [];
  let cursor = y;
  if (v.title) {
    out.push(svgText(x, cursor + 12, v.title.toUpperCase(), { size: 11.5, weight: 600, fill: p.panelMuted, font: "mono", ls: ".08em" }));
    cursor += 36;
  } else {
    cursor += 12;
  }
  const layout = [];
  let itemY = cursor;
  v.items.forEach((item) => {
    const labelLines = wrapWords(item.label, w - 28, 16, 600, 2);
    const noteLines = item.note ? wrapWords(item.note, w - 28, 12.5, 500, 2) : [];
    const height = 18 + labelLines.length * 20 + (noteLines.length ? 4 + noteLines.length * 15 : 0) + 14;
    layout.push({ item, itemY, labelLines, noteLines, height });
    itemY += height;
  });
  const firstY = cursor + 10;
  const lastY = layout.length ? layout[layout.length - 1].itemY + 10 : firstY;
  out.push(svgLine(x + 8, firstY, x + 8, lastY, p.panelLine, 2));
  layout.forEach(({ item, itemY: yy, labelLines, noteLines }, i) => {
    out.push(svgCircle(x + 8, yy + 10, 5, i === 0 ? p.barFill : p.barFill2));
    out.push(svgText(x + 28, yy + 14, item.when.toUpperCase(), { size: 11.5, weight: 600, fill: i === 0 ? p.barFill : p.accent, font: "mono", ls: ".06em" }));
    let ty = yy + 38;
    labelLines.forEach((line) => {
      out.push(svgText(x + 28, ty, line, { size: 16, weight: 600, fill: p.panelText }));
      ty += 20;
    });
    noteLines.forEach((line) => {
      out.push(svgText(x + 28, ty + 2, line, { size: 12.5, weight: 500, fill: p.panelMuted }));
      ty += 15;
    });
  });
  const attrLines = attributionBlock(model);
  const attrStart = bottomY - 16 - (attrLines.length - 1) * 17;
  attrLines.forEach((line, i) => out.push(svgText(x, attrStart + i * 17, line, { size: 13, weight: 500, fill: p.panelMuted })));
  return out;
}

function drawPanelTypography(model, x, y, w, bottomY) {
  const v = model.visual;
  const p = model.palette;
  const out = [];
  const kicker = v.kicker || model.kicker;
  out.push(svgText(x, y + 16, kicker.toUpperCase(), { size: 11.5, weight: 600, fill: p.accent, font: "mono", ls: ".08em" }));
  const headline = fitTitle(v.headline, w, [42, 40, 38, 36, 34, 32, 30, 28], 700, 4);
  let ty = y + 70;
  headline.lines.forEach((line) => {
    out.push(svgText(x, ty, line, { size: headline.size, weight: 700, fill: p.panelText }));
    ty += headline.size * 1.14;
  });
  if (v.label) {
    const lines = wrapWords(v.label, w, 16.5, 500, 4);
    ty += 16;
    lines.forEach((line) => {
      out.push(svgText(x, ty, line, { size: 16.5, weight: 500, fill: p.panelMuted }));
      ty += 23;
    });
  }
  const attrLines = attributionBlock(model);
  const attrStart = bottomY - 16 - (attrLines.length - 1) * 17;
  attrLines.forEach((line, i) => out.push(svgText(x, attrStart + i * 17, line, { size: 13, weight: 500, fill: p.panelMuted })));
  return out;
}

export function renderCoverSvg(post, lang, { idPrefix = null } = {}) {
  const model = buildCoverModel(post, lang);
  const p = model.palette;
  const W = COVER_WIDTH;
  const H = COVER_HEIGHT;
  const PAD = 56;
  const panel = { x: 724, y: 128, w: 420, h: 424 };
  const inner = { x: panel.x + 24, y: panel.y + 24, w: panel.w - 48 };
  const ids = idPrefix || `cover-${post.slug}-${lang}`;
  const titleId = `${ids}-title`;
  const descId = `${ids}-desc`;
  const descText = model.caption || model.claimNote || model.attribution || model.alt;
  const parts = [];

  parts.push(
    `<svg class="news-cover-art" xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1200 675" width="1200" height="675" role="img" aria-labelledby="${escapeXml(titleId)} ${escapeXml(descId)}" preserveAspectRatio="xMidYMid meet" data-cover-type="${escapeXml(model.kind)}" data-cover-theme="${escapeXml(model.theme)}" data-cover-lang="${escapeXml(lang)}">`,
  );
  parts.push(`<title id="${escapeXml(titleId)}">${escapeXml(model.alt)}</title>`);
  parts.push(`<desc id="${escapeXml(descId)}">${escapeXml(descText)}</desc>`);
  parts.push(svgRect(0, 0, W, H, p.bg));
  parts.push(svgRect(0, 0, W, 7, p.accent));

  // Header: brand + category/project + date.
  parts.push(svgBrandMark(PAD, 40, 36, p.brand, p.signal));
  parts.push(svgText(PAD + 48, 68, model.brandName, { size: 25, weight: 700, fill: p.text }));
  parts.push(svgText(W - PAD, 68, model.dateText, { size: 12.5, weight: 500, fill: p.muted, font: "mono", anchor: "end" }));

  // Left column: kicker, title, short summary.
  parts.push(svgRect(PAD, 126, 26, 3, p.accent));
  parts.push(svgText(PAD + 38, 135, model.kicker.toUpperCase(), { size: 13, weight: 600, fill: p.accent, font: "mono", ls: ".08em" }));
  const title = fitTitle(model.title, 636, [48, 46, 44, 42, 40, 38, 36, 34], 700, 3);
  const lineHeight = title.size * 1.13;
  let titleY = 198;
  title.lines.forEach((line) => {
    parts.push(svgText(PAD, titleY, line, { size: title.size, weight: 700, fill: p.text }));
    titleY += lineHeight;
  });
  if (model.summary) {
    const summaryLines = wrapWords(model.summary, 620, 18, 500, 3);
    let sy = titleY + 12;
    summaryLines.forEach((line) => {
      parts.push(svgText(PAD, sy, line, { size: 18, weight: 500, fill: p.soft }));
      sy += 26;
    });
  }

  // Right observation panel.
  parts.push(svgRect(panel.x, panel.y, panel.w, panel.h, p.panel, 10));
  parts.push(svgRect(panel.x + 24, panel.y + 18, 34, 3, p.barFill));
  const bottomY = panel.y + panel.h - 22;
  const contentY = inner.y + 12;
  let panelContent = [];
  if (model.visual?.type === "number") panelContent = drawPanelNumber(model, inner.x, contentY, inner.w, bottomY);
  else if (model.visual?.type === "comparison") panelContent = drawPanelComparison(model, inner.x, contentY, inner.w, bottomY);
  else if (model.visual?.type === "schema") panelContent = drawPanelSchema(model, inner.x, contentY, inner.w, bottomY);
  else if (model.visual?.type === "timeline") panelContent = drawPanelTimeline(model, inner.x, contentY, inner.w, bottomY);
  else panelContent = drawPanelTypography(model, inner.x, contentY, inner.w, bottomY);
  parts.push(...panelContent);

  // Footer: claim label + site URL.
  parts.push(svgLine(PAD, 596, W - PAD, 596, p.line, 2));
  parts.push(svgText(PAD, 625, (model.claimLabel || model.brandTagline).toUpperCase(), { size: 12, weight: 600, fill: model.claimLabel ? p.accent : p.muted, font: "mono", ls: ".08em" }));
  parts.push(svgText(W - PAD, 625, model.siteUrl, { size: 13, weight: 500, fill: p.url, font: "mono", anchor: "end" }));
  parts.push("</svg>");
  return parts.join("");
}

// --- OG PNG rendering -------------------------------------------------------

export function ogPathFor(lang, post) {
  return path.join(site, lang === "en" ? "en/news" : "news", post.slug, "og.png");
}

export function ogUrlFor(lang, post) {
  return `${lang === "en" ? "https://diagnorium.com/en/news" : "https://diagnorium.ru/news"}/${post.slug}/og.png`;
}

function copyGenericOg(lang, target) {
  // The language news card lives inside the deployable news tree (news/ for RU,
  // en/news/ for EN), not under /assets, which is root-owned on the VDS.
  const generic = path.join(site, lang === "en" ? "en/news" : "news", `news-og-${lang}.png`);
  if (!fs.existsSync(generic)) return false;
  fs.copyFileSync(generic, target);
  return true;
}

// Render 1200×630 OG PNGs for every post that has a cover/visual/OG spec.
// Deterministic: same model + same fonts → same bytes. Returns a small report so
// build-news.mjs can log a fallback instead of failing the build.
export function generateNewsOg(posts, { log = console } = {}) {
  const jobs = [];
  for (const post of posts) {
    if (!hasEditorialCover(post)) continue;
    for (const lang of ["ru", "en"]) {
      const out = ogPathFor(lang, post);
      fs.mkdirSync(path.dirname(out), { recursive: true });
      const model = buildCoverModel(post, lang, { forOg: true });
      jobs.push({ path: out, model });
    }
  }
  const report = { rendered: [], fallback: [], kept: [], failed: [], error: "" };
  if (!jobs.length) return report;

  try {
    if (!fs.existsSync(rendererPath)) throw new Error("render_og.py is missing");
    const python = process.env.DIAGNORIUM_NEWS_PYTHON || "python3";
    execFileSync(python, [rendererPath], {
      input: JSON.stringify({ version: 1, jobs }),
      cwd: repo,
      stdio: ["pipe", "pipe", "pipe"],
      encoding: "utf8",
      timeout: 120000,
    });
    for (const job of jobs) {
      if (fs.existsSync(job.path)) report.rendered.push(job.path);
      else report.failed.push(job.path);
    }
  } catch (err) {
    report.error = String(err?.stderr || err?.message || err).trim().split("\n")[0].slice(0, 300);
    for (const job of jobs) {
      if (fs.existsSync(job.path)) {
        report.kept.push(job.path);
      } else if (copyGenericOg(job.model.lang, job.path)) {
        report.fallback.push(job.path);
      } else {
        report.failed.push(job.path);
      }
    }
    if (typeof log?.warn === "function") {
      log.warn(`news OG: Python/PIL renderer unavailable (${report.error}); kept ${report.kept.length} existing PNG(s), fallback ${report.fallback.length}, failed ${report.failed.length}`);
    }
  }
  for (const job of jobs) {
    if (fs.existsSync(job.path)) continue;
    if (copyGenericOg(job.model.lang, job.path)) report.fallback.push(job.path);
    else report.failed.push(job.path);
  }
  report.failed = [...new Set(report.failed)].filter((file) => !fs.existsSync(file));
  return report;
}
