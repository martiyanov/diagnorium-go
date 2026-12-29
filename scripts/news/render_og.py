#!/usr/bin/env python3
"""Render Diagnorium News OG cards (1200x630 PNG) with Python + Pillow.

The Node pipeline (news-covers.mjs) sends one JSON model per article/language on
stdin; all strings, numbers and palette colours are already resolved and
validated there. This script only draws text, bars and shapes: it never reads
posts.json and never evaluates markup from a draft.

Works on the Finnish VDS (python3 + Pillow 10.2.0 + Lato under
/usr/share/fonts/truetype/lato) without Chromium/rsvg/ImageMagick. On macOS it
falls back to Arial/Menlo (or a font directory from DIAGNORIUM_NEWS_OG_FONT_DIR)
for local previews. Exit code 3 means Pillow is unavailable; the Node caller
then keeps existing PNGs and uses the language fallback card for new ones.
"""
import json
import os
import sys

try:
    from PIL import Image, ImageDraw, ImageFont
except Exception as exc:  # pragma: no cover - environment dependent
    sys.stderr.write(f"Pillow is unavailable: {exc}\n")
    sys.exit(3)

W, H = 1200, 630
PAD = 48
PANEL = {"x": 714, "y": 112, "w": 438, "h": 414}
INNER = {"x": PANEL["x"] + 22, "y": PANEL["y"] + 22, "w": PANEL["w"] - 44}
FOOTER_LINE_Y = 558
FOOTER_TEXT_Y = 584

FONT_CACHE = {}
FONTS = None


def _usable(path, size=24):
    if not path or not os.path.exists(path):
        return False
    try:
        font = ImageFont.truetype(path, size)
        return font.getlength("Тест Test 1.7.1") > 0 and font.getlength("Новости Diagnorium") > 0
    except Exception:
        return False


def resolve_fonts():
    """Pick local fonts. VDS: Lato + DejaVu Sans Mono. macOS: Arial/Menlo."""
    env_dir = os.environ.get("DIAGNORIUM_NEWS_OG_FONT_DIR")
    lato = "/usr/share/fonts/truetype/lato"
    dejavu = "/usr/share/fonts/truetype/dejavu"
    mac = "/System/Library/Fonts/Supplemental"
    cands = {"regular": [], "bold": [], "black": [], "mono": []}
    if env_dir:
        for role, names in {
            "regular": ["Lato-Regular.ttf", "GolosText-Regular.ttf"],
            "bold": ["Lato-Bold.ttf", "GolosText-Bold.ttf"],
            "black": ["Lato-Black.ttf", "Lato-Heavy.ttf", "Lato-Bold.ttf"],
            "mono": ["DejaVuSansMono.ttf", "JetBrainsMono-Regular.ttf"],
        }.items():
            cands[role].extend(os.path.join(env_dir, name) for name in names)
    if sys.platform == "darwin":
        cands["regular"].extend([os.path.join(mac, "Arial.ttf"), "/Library/Fonts/Arial Unicode.ttf"])
        cands["bold"].extend([os.path.join(mac, "Arial Bold.ttf"), os.path.join(mac, "Arial Black.ttf")])
        cands["black"].extend([os.path.join(mac, "Arial Black.ttf"), os.path.join(mac, "Arial Bold.ttf")])
        cands["mono"].extend(["/System/Library/Fonts/Menlo.ttc", os.path.join(mac, "Arial Bold.ttf"), os.path.join(mac, "Arial.ttf")])
    cands["regular"].extend([os.path.join(lato, "Lato-Regular.ttf"), os.path.join(lato, "Lato-Medium.ttf"), os.path.join(dejavu, "DejaVuSans.ttf")])
    cands["bold"].extend([os.path.join(lato, "Lato-Bold.ttf"), os.path.join(lato, "Lato-Semibold.ttf"), os.path.join(dejavu, "DejaVuSans-Bold.ttf")])
    cands["black"].extend([os.path.join(lato, "Lato-Black.ttf"), os.path.join(lato, "Lato-Heavy.ttf"), os.path.join(lato, "Lato-Bold.ttf"), os.path.join(dejavu, "DejaVuSans-Bold.ttf")])
    cands["mono"].extend([os.path.join(dejavu, "DejaVuSansMono.ttf"), os.path.join(lato, "Lato-Regular.ttf"), os.path.join(mac, "Arial.ttf")])
    resolved = {}
    for role, paths in cands.items():
        resolved[role] = next((p for p in paths if _usable(p)), None)
        if resolved[role] is None:
            raise RuntimeError(f"no usable {role} font found")
    return resolved


def font(role, size):
    key = (role, size)
    if key not in FONT_CACHE:
        FONT_CACHE[key] = ImageFont.truetype(FONTS[role], size)
    return FONT_CACHE[key]


def wrap_all(draw, text, fnt, max_width):
    words = str(text or "").split()
    lines = []
    current = ""
    for word in words:
        nxt = f"{current} {word}".strip()
        if not current or draw.textlength(nxt, font=fnt) <= max_width:
            current = nxt
        else:
            lines.append(current)
            current = word
    if current:
        lines.append(current)
    return lines


def wrap_lines(draw, text, fnt, max_width, max_lines):
    lines = wrap_all(draw, text, fnt, max_width)
    if len(lines) <= max_lines:
        return lines
    kept = lines[:max_lines]
    last = kept[-1]
    while len(last) > 1 and draw.textlength(last + "…", font=fnt) > max_width:
        last = last[:-1].rstrip()
    kept[-1] = last + "…"
    return kept


def fit_font(draw, text, role, sizes, max_width, max_lines):
    for size in sizes:
        fnt = font(role, size)
        lines = wrap_all(draw, text, fnt, max_width)
        if len(lines) <= max_lines:
            return fnt, size, lines
    size = sizes[-1]
    return font(role, size), size, wrap_lines(draw, text, font(role, size), max_width, max_lines)


def draw_lines(draw, x, y, lines, fnt, fill, line_height):
    for index, line in enumerate(lines):
        draw.text((x, y + index * line_height), line, font=fnt, fill=fill)


def hex_color(value):
    return value


def draw_mark(draw, x, y, size, brand, bg, signal):
    draw.rounded_rectangle((x, y, x + size, y + size), radius=round(size * 0.18), fill=brand)
    draw.rounded_rectangle(
        (x + size * 0.27, y + size * 0.22, x + size * 0.72, y + size * 0.78),
        radius=round(size * 0.08), fill=bg,
    )
    draw.rounded_rectangle(
        (x + size * 0.42, y + size * 0.34, x + size * 0.58, y + size * 0.66),
        radius=round(size * 0.03), fill=signal,
    )


def attribution_lines(draw, model, max_width):
    text = (model.get("visual") or {}).get("attribution") or model.get("attribution") or ""
    if not text:
        return []
    return wrap_lines(draw, text, font("regular", 12.5), max_width, 2)


def draw_attribution(draw, lines, x, bottom_y, color):
    for index, line in enumerate(lines):
        draw.text((x, bottom_y - (len(lines) - 1 - index) * 16), line, font=font("regular", 12.5), fill=color, anchor="ls")


def panel_header(draw, model, x, y, color):
    visual = model.get("visual") or {}
    title = visual.get("title") or ""
    if not title:
        return y + 14
    draw.text((x, y), title.upper(), font=font("mono", 10.5), fill=color)
    return y + 34


def draw_panel_number(draw, model, x, y, w, bottom_y, p):
    visual = model["visual"]
    cursor = panel_header(draw, model, x, y, p["panelMuted"])
    display = visual["displayValue"]
    size = 96
    while size > 52 and draw.textlength(display, font=font("black", size)) > w:
        size -= 4
    value_top = cursor + 18
    draw.text((x, value_top), display, font=font("black", size), fill=p["panelText"])
    unit_top = value_top + size * 1.16
    draw.text((x, unit_top), visual.get("unit", ""), font=font("bold", 20), fill=p["panelText"])
    label = visual.get("label") or ""
    if label:
        lines = wrap_lines(draw, label, font("regular", 15), w, 3)
        draw_lines(draw, x, unit_top + 36, lines, font("regular", 15), p["panelMuted"], 21)
    draw_attribution(draw, attribution_lines(draw, model, w), x, bottom_y, p["panelMuted"])


def draw_panel_comparison(draw, model, x, y, w, bottom_y, p):
    visual = model["visual"]
    cursor = panel_header(draw, model, x, y, p["panelMuted"])
    row_h = 86
    bars = visual.get("bars") or []
    last_track = cursor
    for index, bar in enumerate(bars):
        row_y = cursor + index * row_h
        draw.text((x, row_y), bar["label"], font=font("bold", 16), fill=p["panelText"])
        unit = f" {visual['unit']}" if visual.get("unit") else ""
        draw.text((x + w, row_y), f"{bar['displayValue']}{unit}", font=font("mono", 14), fill=p["panelText"], anchor="ra")
        draw.rounded_rectangle((x, row_y + 26, x + w, row_y + 46), radius=4, fill=p["barTrack"])
        if bar["ratio"] > 0:
            bar_w = max(2, w * bar["ratio"])
            fill = p["barFill"] if index == 0 else p["barFill2"]
            draw.rounded_rectangle((x, row_y + 26, x + bar_w, row_y + 46), radius=4, fill=fill)
        last_track = row_y + 26
    unit = f" {visual['unit']}" if visual.get("unit") else ""
    axis_max_text = visual.get("axisMaxDisplay")
    if axis_max_text is None:
        axis_max_text = str(visual["axisMax"])
    draw.text((x, last_track + 24), "0", font=font("mono", 10.5), fill=p["panelMuted"])
    draw.text((x + w, last_track + 24), f"{axis_max_text}{unit}", font=font("mono", 10.5), fill=p["panelMuted"], anchor="ra")
    draw_attribution(draw, attribution_lines(draw, model, w), x, bottom_y, p["panelMuted"])


def draw_panel_schema(draw, model, x, y, w, bottom_y, p):
    visual = model["visual"]
    cursor = panel_header(draw, model, x, y, p["panelMuted"])
    steps = visual.get("steps") or []
    for index, step in enumerate(steps):
        label_lines = wrap_lines(draw, step["label"], font("bold", 15), w - 30, 2)
        note_lines = wrap_lines(draw, step.get("note", ""), font("regular", 12.5), w - 30, 2) if step.get("note") else []
        height = 12 + len(label_lines) * 19 + (5 + len(note_lines) * 15 if note_lines else 0) + 10
        draw.rounded_rectangle((x, cursor, x + w, cursor + height), radius=6, fill=p["panelNode"])
        draw.rounded_rectangle((x, cursor, x + 4, cursor + height), radius=2, fill=p["barFill"])
        ty = cursor + 24
        for line in label_lines:
            draw.text((x + 15, ty), line, font=font("bold", 15), fill=p["panelText"], anchor="ls")
            ty += 19
        for line in note_lines:
            ty += 2
            draw.text((x + 15, ty + 12), line, font=font("regular", 12.5), fill=p["panelMuted"], anchor="ls")
            ty += 15
        cursor += height
        if index < len(steps) - 1:
            ax = x + 22
            draw.line((ax, cursor + 3, ax, cursor + 15), fill=p["panelMuted"], width=2)
            draw.polygon([(ax - 5, cursor + 11), (ax, cursor + 19), (ax + 5, cursor + 11)], fill=p["panelMuted"])
            cursor += 24
    draw_attribution(draw, attribution_lines(draw, model, w), x, bottom_y, p["panelMuted"])


def draw_panel_timeline(draw, model, x, y, w, bottom_y, p):
    visual = model["visual"]
    cursor = panel_header(draw, model, x, y, p["panelMuted"])
    items = visual.get("items") or []
    layout = []
    item_y = cursor
    for item in items:
        label_lines = wrap_lines(draw, item["label"], font("bold", 15), w - 26, 2)
        note_lines = wrap_lines(draw, item.get("note", ""), font("regular", 12), w - 26, 2) if item.get("note") else []
        height = 18 + len(label_lines) * 19 + (4 + len(note_lines) * 14 if note_lines else 0) + 12
        layout.append((item, item_y, label_lines, note_lines))
        item_y += height
    first_dot = cursor + 10
    last_dot = layout[-1][1] + 10 if layout else first_dot
    draw.line((x + 8, first_dot, x + 8, last_dot), fill=p["panelLine"], width=2)
    for index, (item, yy, label_lines, note_lines) in enumerate(layout):
        dot = p["barFill"] if index == 0 else p["barFill2"]
        draw.ellipse((x + 3, yy + 5, x + 13, yy + 15), fill=dot)
        when_color = p["barFill"] if index == 0 else p["accent"]
        draw.text((x + 26, yy), item["when"].upper(), font=font("mono", 10.5), fill=when_color)
        ty = yy + 18
        for line in label_lines:
            draw.text((x + 26, ty), line, font=font("bold", 15), fill=p["panelText"])
            ty += 19
        for line in note_lines:
            ty += 3
            draw.text((x + 26, ty), line, font=font("regular", 12), fill=p["panelMuted"])
            ty += 14
    draw_attribution(draw, attribution_lines(draw, model, w), x, bottom_y, p["panelMuted"])


def draw_panel_typography(draw, model, x, y, w, bottom_y, p):
    visual = model["visual"]
    kicker = (visual.get("kicker") or model.get("kicker") or "").upper()
    draw.text((x, y + 4), kicker, font=font("mono", 10.5), fill=p["accent"])
    fnt, size, lines = fit_font(draw, visual["headline"], "black", [40, 38, 36, 34, 32, 30, 28, 26], w, 4)
    ty = y + 42
    for line in lines:
        draw.text((x, ty), line, font=fnt, fill=p["panelText"])
        ty += size * 1.14
    label = visual.get("label") or ""
    if label:
        ty += 18
        label_lines = wrap_lines(draw, label, font("regular", 15), w, 4)
        draw_lines(draw, x, ty, label_lines, font("regular", 15), p["panelMuted"], 21)
    draw_attribution(draw, attribution_lines(draw, model, w), x, bottom_y, p["panelMuted"])


def render_job(model, out_path):
    p = model["palette"]
    img = Image.new("RGB", (W, H), hex_color(p["bg"]))
    draw = ImageDraw.Draw(img)

    # Top accent bar.
    draw.rectangle((0, 0, W, 7), fill=p["accent"])

    # Header: brand mark, brand name, category/project and date.
    draw_mark(draw, PAD, 34, 34, p["brand"], p["bg"], p["signal"])
    draw.text((PAD + 46, 51), model.get("brandName", "Diagnorium"), font=font("bold", 23), fill=p["text"], anchor="lm")
    draw.text((W - PAD, 51), model["dateText"], font=font("mono", 11.5), fill=p["muted"], anchor="rm")

    # Left column: kicker, title, summary.
    draw.rectangle((PAD, 118, PAD + 24, 121), fill=p["accent"])
    draw.text((PAD + 36, 120), model["kicker"].upper(), font=font("mono", 11.5), fill=p["accent"], anchor="lm")
    fnt, size, lines = fit_font(draw, model["title"], "black", [46, 44, 42, 40, 38, 36, 34], 630, 3)
    ty = 148
    for line in lines:
        draw.text((PAD, ty), line, font=fnt, fill=p["text"])
        ty += size * 1.13
    if model.get("summary"):
        ty += 12
        summary_lines = wrap_lines(draw, model["summary"], font("regular", 17), 610, 3)
        draw_lines(draw, PAD, ty, summary_lines, font("regular", 17), p["soft"], 24)

    # Right observation panel.
    draw.rounded_rectangle((PANEL["x"], PANEL["y"], PANEL["x"] + PANEL["w"], PANEL["y"] + PANEL["h"]), radius=10, fill=p["panel"])
    draw.rectangle((PANEL["x"] + 22, PANEL["y"] + 16, PANEL["x"] + 56, PANEL["y"] + 19), fill=p["barFill"])
    bottom_y = PANEL["y"] + PANEL["h"] - 20
    content_y = INNER["y"] + 14
    visual = model.get("visual") or {}
    kind = visual.get("type") or "typography"
    if kind == "number":
        draw_panel_number(draw, model, INNER["x"], content_y, INNER["w"], bottom_y, p)
    elif kind == "comparison":
        draw_panel_comparison(draw, model, INNER["x"], content_y, INNER["w"], bottom_y, p)
    elif kind == "schema":
        draw_panel_schema(draw, model, INNER["x"], content_y, INNER["w"], bottom_y, p)
    elif kind == "timeline":
        draw_panel_timeline(draw, model, INNER["x"], content_y, INNER["w"], bottom_y, p)
    else:
        draw_panel_typography(draw, model, INNER["x"], content_y, INNER["w"], bottom_y, p)

    # Footer: claim label (or brand) and site URL.
    draw.line((PAD, FOOTER_LINE_Y, W - PAD, FOOTER_LINE_Y), fill=p["line"], width=2)
    left = (model.get("claimLabel") or model.get("brandTagline") or "").upper()
    draw.text((PAD, FOOTER_TEXT_Y), left, font=font("mono", 11.5), fill=p["accent"] if model.get("claimLabel") else p["muted"], anchor="lm")
    draw.text((W - PAD, FOOTER_TEXT_Y), model.get("siteUrl", ""), font=font("mono", 12), fill=p["url"], anchor="rm")

    os.makedirs(os.path.dirname(out_path), exist_ok=True)
    tmp = out_path + ".tmp"
    img.save(tmp, "PNG")
    os.replace(tmp, out_path)


def main():
    global FONTS
    try:
        payload = json.load(sys.stdin)
        jobs = payload.get("jobs") or []
        if not jobs:
            return 0
        FONTS = resolve_fonts()
        for job in jobs:
            render_job(job["model"], job["path"])
        return 0
    except Exception as exc:
        sys.stderr.write(f"render_og: {type(exc).__name__}: {exc}\n")
        return 1


if __name__ == "__main__":
    sys.exit(main())
