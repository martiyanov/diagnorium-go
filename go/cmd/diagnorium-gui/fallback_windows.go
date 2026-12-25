//go:build windows

// Native fallback for Windows 10/11 without a usable WebView2 Runtime.
// It uses Walk's GDI canvas to draw the same "Protocol" language as the main
// HTML UI: cold paper, white surfaces, ink, jade primary buttons, coral for
// the active Watch panel and warnings. Brand, home, quick/security states,
// buttons, progress and result stay on one canvas. All data collection still
// goes through the shared Go workers.
package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/lxn/walk"
	"github.com/lxn/win"

	"github.com/martiyanov/diagnorium-go/internal/quickrun"
	"github.com/martiyanov/diagnorium-go/internal/securityscan"
)

type fbHit struct {
	rect walk.Rectangle
	id   string
	dark bool // hit region sits on the dark active-Watch panel
}

type fbView struct {
	*walk.CustomWidget
	mw *walk.MainWindow

	fonts map[string]*walk.Font
	brush map[string]*walk.SolidColorBrush
	pen   map[string]*walk.CosmeticPen

	scale          float64 // logical→physical factor (DPI/96)
	accName        string
	runtimeMissing bool
	runtimeMsg     string
	hits           []fbHit
	focusables     []string
	hover          string
	pressed        string
	focused        string
	tab            int // 0 diagnostics, 1 security
	scrollZero     int
	onDark         bool // next registered hit is on the dark Watch panel

	quickProgress int
	quickTotal    int
	quickStage    string
	quickState    int // 0 idle, 1 running, 2 result
	quickStatus   string
	quickErr      string
	quickPath     string
	quickOK       int
	quickErrs     int
	quickSum      int
	quickCancel   context.CancelFunc
	quickCanceled bool

	secState    int // 0 idle, 1 running, 2 result
	secProgress int
	secTotal    int
	secStatus   string
	secErr      string
	secPath     string
	secOK       int
	secErrs     int
	secSum      int
	secCancel   context.CancelFunc

	mu         sync.Mutex
	closed     bool
	geomLogged bool
}

func fbNewFont(family string, size int, style walk.FontStyle) *walk.Font {
	f, err := walk.NewFont(family, size, style)
	if err != nil {
		return nil
	}
	return f
}

func newFBView(mw *walk.MainWindow) (*fbView, error) {
	v := &fbView{mw: mw, tab: -1, quickTotal: 15, secTotal: 4, quickStatus: "", secStatus: ""}
	// Golos Text and JetBrains Mono are embedded as WOFF2 for the WebView2 UI;
	// GDI cannot consume WOFF2 without installing the fonts, and the fallback
	// must not touch the system. It deliberately stays on the system sans
	// (Segoe UI) and Consolas, which ship with Windows 10/11.
	v.fonts = map[string]*walk.Font{
		"brand":  fbNewFont("Segoe UI", 19, walk.FontBold),
		"title":  fbNewFont("Segoe UI", 24, walk.FontBold),
		"h2":     fbNewFont("Segoe UI", 18, walk.FontBold),
		"h3":     fbNewFont("Segoe UI", 13, walk.FontBold),
		"stat":   fbNewFont("Segoe UI", 22, walk.FontBold),
		"lead":   fbNewFont("Segoe UI", 11, 0),
		"body":   fbNewFont("Segoe UI", 10, 0),
		"bold":   fbNewFont("Segoe UI", 10, walk.FontBold),
		"small":  fbNewFont("Segoe UI", 8, 0),
		"kicker": fbNewFont("Segoe UI", 8, walk.FontBold),
		"btn":    fbNewFont("Segoe UI", 10, walk.FontBold),
		"ghost":  fbNewFont("Segoe UI", 10, 0),
		"mono":   fbNewFont("Consolas", 8, 0),
		"monoB":  fbNewFont("Consolas", 8, walk.FontBold),
	}
	v.brush = map[string]*walk.SolidColorBrush{}
	for name, col := range map[string]walk.Color{
		"paper": fbPaper, "card": fbCard, "ink": fbInk, "text": fbText,
		"muted": fbMuted, "dim": fbDim, "line": fbLine,
		"primary": fbPrimary, "primaryHover": fbPrimaryHover, "primaryPress": fbPrimaryPress,
		"onPrimary": fbOnPrimary, "wash": fbWash, "washPress": fbWashPress,
		"disabled": fbDisabled, "red": fbRed, "signal": fbSignal,
		"dark": fbDark, "darkText": fbDarkText, "darkMuted": fbDarkMuted,
		"darkLine": fbDarkLine, "darkHover": fbDarkHover,
	} {
		if b, err := walk.NewSolidColorBrush(col); err == nil {
			v.brush[name] = b
		}
	}
	v.pen = map[string]*walk.CosmeticPen{}
	for name, col := range map[string]walk.Color{
		"ink": fbInk, "line": fbLine, "muted": fbMuted, "red": fbRed,
		"primary": fbPrimary, "signal": fbSignal, "onPrimary": fbOnPrimary,
		"darkLine": fbDarkLine, "darkText": fbDarkText,
	} {
		if p, err := walk.NewCosmeticPen(walk.PenSolid, col); err == nil {
			v.pen[name] = p
		}
	}
	cw, err := walk.NewCustomWidgetPixels(mw, uint(win.WS_TABSTOP), v.paint)
	if err != nil {
		return nil, err
	}
	v.CustomWidget = cw
	cw.SetInvalidatesOnResize(true)
	cw.MouseDown().Attach(v.onMouseDown)
	cw.MouseMove().Attach(v.onMouseMove)
	cw.MouseUp().Attach(v.onMouseUp)
	cw.KeyDown().Attach(v.onKeyDown)
	go func() {
		defer func() { _ = recover() }()
		t := time.NewTicker(time.Second)
		defer t.Stop()
		for range t.C {
			if v.mw == nil {
				return
			}
			v.mw.Synchronize(func() {
				if v.mw != nil {
					_ = v.Invalidate()
				}
			})
		}
	}()
	return v, nil
}

func (v *fbView) onMouseDown(x, y int, button walk.MouseButton) {
	if button != walk.LeftButton {
		return
	}
	_ = v.SetFocus()
	id := v.hitAt(x, y)
	if id == "" {
		v.pressed = ""
		return
	}
	v.pressed = id
	v.focused = id
	_ = v.Invalidate()
}

func (v *fbView) onMouseMove(x, y int, _ walk.MouseButton) {
	id := v.hitAt(x, y)
	if id != v.hover {
		v.hover = id
		_ = v.Invalidate()
	}
}

func (v *fbView) onMouseUp(x, y int, button walk.MouseButton) {
	if button != walk.LeftButton {
		return
	}
	id := v.pressed
	v.pressed = ""
	_ = v.Invalidate()
	if id == "" {
		return
	}
	if hit := v.hitAt(x, y); hit == id {
		v.dispatch(id)
	}
}

func (v *fbView) moveFocus(step int) {
	if len(v.focusables) == 0 {
		return
	}
	i := -1
	for j, id := range v.focusables {
		if id == v.focused {
			i = j
			break
		}
	}
	if i < 0 {
		if step >= 0 {
			i = 0
		} else {
			i = len(v.focusables) - 1
		}
	} else {
		i = (i + step + len(v.focusables)) % len(v.focusables)
	}
	v.focused = v.focusables[i]
	_ = v.Invalidate()
}

// onKeyDown provides keyboard access to every action: Tab cycles the same
// hit regions that mouse clicks use, Enter/Space activates, Esc clears focus.
func (v *fbView) onKeyDown(key walk.Key) {
	switch key {
	case walk.KeyTab, walk.KeyRight, walk.KeyDown:
		v.moveFocus(1)
	case walk.KeyLeft, walk.KeyUp:
		v.moveFocus(-1)
	case walk.KeyReturn, walk.KeySpace:
		if v.focused != "" {
			v.dispatch(v.focused)
		}
	case walk.KeyEscape:
		v.focused = ""
		_ = v.Invalidate()
	}
}

// fbFocusLabel returns the spoken name of a focusable action.
func fbFocusLabel(id string) string {
	labels := map[string]string{
		"tab.diag": "Вкладка Диагностика", "tab.sec": "Вкладка Службы, драйверы и подключения", "tab.useful": "Вкладка Полезное",
		"quick.start": "Начать проверку", "quick.cancel": "Отменить проверку", "quick.open": "Открыть отчёт",
		"quick.save": "Сохранить отчёт в другую папку", "quick.folder": "Папка с отчётом", "quick.again": "Повторить проверку",
		"quick.windowssecurity": "Открыть Безопасность Windows",
		"sec.start":             "Запустить проверку служб и подключений", "sec.cancel": "Отменить проверку служб и подключений",
		"sec.open": "Открыть отчёт", "sec.save": "Сохранить отчёт в другую папку", "sec.folder": "Папка с отчётом",
		"sec.again":      "Повторить проверку служб и подключений",
		"link.kvrt":      "Kaspersky Virus Removal Tool — официальная страница загрузки",
		"link.drweb":     "Dr.Web CureIt! — официальная страница загрузки",
		"link.safety":    "Microsoft Safety Scanner — официальная страница загрузки",
		"link.eset":      "ESET Online Scanner — официальная страница",
		"link.rudesktop": "RuDesktop — удалённая помощь", "link.litemanager": "LiteManager Free — удалённая помощь",
		"link.getscreen": "Getscreen.me — удалённая помощь", "link.rustdesk": "RustDesk — удалённая помощь",
		"link.winsec":     "Открыть Безопасность Windows",
		"link.repo":       "Открыть исходный код Diagnorium на GitHub",
		"link.feedback":   "Оставить отзыв о Diagnorium",
		"watch.start":     "Начать наблюдение — запись эпизодов",
		"netcheck.start":  "Проверить интернет — пинг, скорость, bufferbloat",
		"runtime.install": "Открыть страницу WebView2 на сайте Microsoft",
	}
	return labels[id]
}

// syncAccessibleName publishes the focused action through Walk's Dynamic
// Annotation (MSAA), so a screen reader can read at least the current control.
// The canvas is one custom widget: individual buttons are not separate UIA
// elements (recorded limitation).
func (v *fbView) syncAccessibleName() {
	name := "Diagnorium — проверка компьютера"
	if v.focused != "" {
		if label := fbFocusLabel(v.focused); label != "" {
			name = label + ". Tab или стрелки — выбрать, Enter — открыть."
		}
	}
	if name == v.accName {
		return
	}
	v.accName = name
	_ = v.Accessibility().SetName(name)
}

func (v *fbView) hitAt(x, y int) string {
	for i := len(v.hits) - 1; i >= 0; i-- {
		h := v.hits[i]
		if x >= h.rect.X && y >= h.rect.Y && x < h.rect.X+h.rect.Width && y < h.rect.Y+h.rect.Height {
			return h.id
		}
	}
	return ""
}

// srect maps logical 96-DPI layout coordinates to physical pixels. Text
// itself is rendered through Walk's DPI-aware font handles, so geometry scales
// once while glyph sizes scale once via the font DPI.
func (v *fbView) srect(r walk.Rectangle) walk.Rectangle {
	s := v.scale
	if s <= 0 {
		s = 1
	}
	x := int(math.Round(float64(r.X) * s))
	y := int(math.Round(float64(r.Y) * s))
	w := int(math.Round(float64(r.Width) * s))
	h := int(math.Round(float64(r.Height) * s))
	if w < 1 && r.Width > 0 {
		w = 1
	}
	if h < 1 && r.Height > 0 {
		h = 1
	}
	return walk.Rectangle{X: x, Y: y, Width: w, Height: h}
}

func (v *fbView) hit(id string, r walk.Rectangle) {
	v.hits = append(v.hits, fbHit{rect: v.srect(r), id: id, dark: v.onDark})
	v.focusables = append(v.focusables, id)
}

func (v *fbView) isHover(id string) bool { return v.hover == id }
func (v *fbView) isPressed(id string) bool {
	return v.pressed == id && v.hover == id
}

func (v *fbView) fill(c *walk.Canvas, name string, r walk.Rectangle) {
	if b := v.brush[name]; b != nil {
		_ = c.FillRectanglePixels(b, v.srect(r))
	}
}
func (v *fbView) rect(c *walk.Canvas, name string, r walk.Rectangle) {
	if p := v.pen[name]; p != nil {
		_ = c.DrawRectanglePixels(p, v.srect(r))
	}
}
func (v *fbView) border(c *walk.Canvas, name string, r walk.Rectangle) {
	if p := v.pen[name]; p != nil {
		_ = c.DrawRectanglePixels(p, v.srect(r))
	}
}
func (v *fbView) text(c *walk.Canvas, font, color, s string, r walk.Rectangle, flags walk.DrawTextFormat) {
	if f := v.fonts[font]; f != nil {
		_ = c.DrawTextPixels(s, f, v.color(color), v.srect(r), flags|walk.TextNoPrefix)
	}
}
func (v *fbView) color(name string) walk.Color {
	switch name {
	case "paper":
		return fbPaper
	case "card":
		return fbCard
	case "ink":
		return fbInk
	case "text":
		return fbText
	case "muted":
		return fbMuted
	case "dim":
		return fbDim
	case "primary":
		return fbPrimary
	case "onPrimary":
		return fbOnPrimary
	case "signal":
		return fbSignal
	case "red":
		return fbRed
	case "dark":
		return fbDark
	case "darkText":
		return fbDarkText
	case "darkMuted":
		return fbDarkMuted
	case "darkLine":
		return fbDarkLine
	}
	return fbText
}

// button draws a flat Protocol button and registers its hit rectangle.
// Kinds: primary (jade, white text), secondary (white, ink border), ghost
// (text only) and dark (on the active-Watch instrument panel).
func (v *fbView) button(c *walk.Canvas, id, label, kind string, x, y, w, h int, enabled bool) {
	r := walk.Rectangle{X: x, Y: y, Width: w, Height: h}
	bg, fg, border := "card", "ink", "ink"
	switch kind {
	case "primary":
		bg, fg, border = "primary", "onPrimary", "primary"
		if v.isHover(id) && enabled {
			bg, border = "primaryHover", "primaryHover"
		}
		if v.isPressed(id) && enabled {
			bg, border = "primaryPress", "primaryPress"
		}
	case "secondary":
		bg, fg, border = "card", "ink", "ink"
		if v.isHover(id) && enabled {
			bg = "wash"
		}
		if v.isPressed(id) && enabled {
			bg = "washPress"
		}
	case "ghost":
		bg, fg, border = "paper", "muted", "paper"
		if v.isHover(id) && enabled {
			fg = "ink"
		}
		if v.isPressed(id) && enabled {
			fg = "ink"
		}
	case "dark":
		bg, fg, border = "dark", "darkText", "darkLine"
		if v.isHover(id) && enabled {
			bg, border = "darkHover", "darkText"
		}
		if v.isPressed(id) && enabled {
			bg, border = "darkHover", "darkText"
		}
	}
	if !enabled {
		if kind == "dark" {
			bg, fg, border = "dark", "darkMuted", "darkLine"
		} else {
			fg = "dim"
			if kind == "primary" || kind == "secondary" {
				bg, border = "disabled", "line"
			}
		}
	}
	// Ghost buttons have no chrome of their own: leaving the surface visible
	// lets them sit on paper (home links) and on white cards (the idle Watch
	// "Последний отчёт" action) without a grey block behind the label.
	if kind != "ghost" {
		v.fill(c, bg, r)
	}
	if border != "paper" {
		v.border(c, border, r)
	}
	font := "btn"
	if kind == "ghost" {
		font = "ghost"
	}
	v.text(c, font, fg, label, r, walk.TextCenter|walk.TextVCenter|walk.TextSingleLine)
	if enabled {
		v.hit(id, r)
	}
}

func (v *fbView) panel(c *walk.Canvas, x0, x1, y int) int { return y }

func (v *fbView) paint(c *walk.Canvas, _ walk.Rectangle) error {
	v.hits = v.hits[:0]
	v.focusables = v.focusables[:0]
	v.onDark = false
	// Walk's canvas bounds are the screen rectangle; the widget's own bounds
	// are the client-area size we paint into.
	vb := v.BoundsPixels()
	physW, physH := vb.Width, vb.Height
	scale := v.scale
	if scale <= 0 {
		scale = 1
	}
	W, H := int(float64(physW)/scale), int(float64(physH)/scale)
	if W < 300 || H < 200 {
		return nil
	}
	if b := v.brush["paper"]; b != nil {
		_ = c.FillRectanglePixels(b, walk.Rectangle{X: 0, Y: 0, Width: physW, Height: physH})
	}
	if b := v.brush["ink"]; b != nil {
		_ = c.FillRectanglePixels(b, walk.Rectangle{X: 0, Y: 0, Width: physW, Height: int(math.Round(5 * scale))})
	}
	pad := 40
	if W < 900 {
		pad = 26
	}
	x0, x1 := pad, W-pad
	contentW := x1 - x0

	// Header: the same D / Scan logo as the WebView2 UI and the site. The old
	// hand-drawn "D in a square" no longer matches the brand.
	logoDrawn := false
	if im, derr := png.Decode(bytes.NewReader(watchIconPNG)); derr == nil {
		if bmp, berr := walk.NewBitmapFromImage(im); berr == nil {
			_ = c.DrawImageStretchedPixels(bmp, walk.Rectangle{X: x0, Y: 14, Width: 34, Height: 34})
			bmp.Dispose()
			logoDrawn = true
		}
	}
	if !logoDrawn {
		v.fill(c, "ink", walk.Rectangle{X: x0, Y: 18, Width: 28, Height: 28})
		v.fill(c, "paper", walk.Rectangle{X: x0 + 18, Y: 20, Width: 8, Height: 8})
		v.fill(c, "signal", walk.Rectangle{X: x0 + 19, Y: 21, Width: 6, Height: 6})
	}
	v.text(c, "brand", "ink", "Diagnorium", walk.Rectangle{X: x0 + 42, Y: 15, Width: 260, Height: 34}, walk.TextLeft|walk.TextVCenter|walk.TextSingleLine)
	v.text(c, "mono", "dim", "WINDOWS 10 / 11 · X64 · 1.1.3", walk.Rectangle{X: x0, Y: 22, Width: contentW, Height: 18}, walk.TextRight|walk.TextVCenter|walk.TextSingleLine)
	v.fill(c, "line", walk.Rectangle{X: x0, Y: 64, Width: contentW, Height: 1})

	// Tabs.
	v.tabBar(c, x0, x1, 64)
	top := 64 + 40 + 12
	footerY := H - 42
	v.fill(c, "line", walk.Rectangle{X: x0, Y: footerY, Width: contentW, Height: 1})
	v.text(c, "mono", "dim", "ТОЛЬКО ЧТЕНИЕ · БЕЗ ОТПРАВКИ ДАННЫХ", walk.Rectangle{X: x0, Y: footerY + 11, Width: contentW / 2, Height: 18}, walk.TextLeft|walk.TextVCenter|walk.TextSingleLine)
	v.text(c, "mono", "dim", "TAB / ← → — ВЫБОР · ENTER — ОТКРЫТЬ", walk.Rectangle{X: x0 + contentW/2 - 120, Y: footerY + 11, Width: 320, Height: 18}, walk.TextCenter|walk.TextVCenter|walk.TextSingleLine)
	v.text(c, "mono", "dim", "DIAGNORIUM / WINDOWS 10 · 11 · X64", walk.Rectangle{X: x0 + contentW/2, Y: footerY + 11, Width: contentW - contentW/2, Height: 18}, walk.TextRight|walk.TextVCenter|walk.TextSingleLine)

	switch v.tab {
	case -1:
		v.drawHome(c, x0, x1, top, footerY)
	case 1:
		v.drawSecurity(c, x0, x1, top, footerY)
	case 2:
		v.drawUseful(c, x0, x1, top, footerY)
	default:
		v.drawDiagnostics(c, x0, x1, top, footerY)
	}
	// Keyboard focus ring: drawn last, over the same rectangle that mouse
	// hit-testing uses. Two 1px outlines make it readable at 100% and on HC.
	if v.focused != "" {
		for _, h := range v.hits {
			if h.id != v.focused {
				continue
			}
			r := h.rect
			ring := "ink"
			if h.dark {
				ring = "darkText"
			}
			for _, off := range []int{1, 2} {
				rr := walk.Rectangle{X: r.X - off, Y: r.Y - off, Width: r.Width + 2*off, Height: r.Height + 2*off}
				if p := v.pen[ring]; p != nil {
					_ = c.DrawRectanglePixels(p, rr)
				}
			}
			break
		}
	}
	v.syncAccessibleName()
	return nil
}

func (v *fbView) tabBar(c *walk.Canvas, x0, x1, y int) {
	if v.tab == -1 {
		v.text(c, "mono", "dim", "ДВА ДЕЙСТВИЯ · НАБЛЮДЕНИЕ · ЛОКАЛЬНО", walk.Rectangle{X: x0, Y: y + 16, Width: x1 - x0, Height: 18}, walk.TextLeft|walk.TextVCenter|walk.TextSingleLine)
		v.fill(c, "line", walk.Rectangle{X: x0, Y: y + 49, Width: x1 - x0, Height: 1})
		return
	}
	name := "Проверить компьютер"
	if v.tab == 1 {
		name = "Службы, драйверы и подключения"
	} else if v.tab == 2 {
		name = "О программе"
	}
	if v.quickState != 1 && v.secState != 1 {
		v.hit("home", walk.Rectangle{X: x0 - 4, Y: y + 6, Width: 210, Height: 36})
	}
	v.text(c, "bold", "ink", "← Назад", walk.Rectangle{X: x0, Y: y + 10, Width: 190, Height: 24}, walk.TextLeft|walk.TextVCenter|walk.TextSingleLine)
	v.text(c, "mono", "dim", " / ", walk.Rectangle{X: x0 + 188, Y: y + 12, Width: 24, Height: 20}, walk.TextLeft|walk.TextVCenter|walk.TextSingleLine)
	v.text(c, "bold", "ink", name, walk.Rectangle{X: x0 + 210, Y: y + 10, Width: 360, Height: 24}, walk.TextLeft|walk.TextVCenter|walk.TextSingleLine)
	v.fill(c, "primary", walk.Rectangle{X: x0, Y: y + 46, Width: 140, Height: 3})
	v.fill(c, "line", walk.Rectangle{X: x0, Y: y + 49, Width: x1 - x0, Height: 1})
}

func optPct(p *float64) string {
	if p == nil {
		return "—"
	}
	return fmt.Sprintf("%.0f%%", *p)
}

func optMs(p *float64) string {
	if p == nil {
		return "—"
	}
	return fmt.Sprintf("%.1f мс", *p)
}

func (v *fbView) drawHome(c *walk.Canvas, x0, x1, top, footerY int) {
	st := readWatchStatus()
	v.kicker(c, "DIAGNORIUM · WINDOWS 10 / 11 X64", x0, top)
	v.text(c, "title", "ink", "Что нужно проверить?", walk.Rectangle{X: x0, Y: top + 20, Width: x1 - x0, Height: 54}, walk.TextLeft|walk.TextTop|walk.TextSingleLine)
	y := top + 84
	gap := 14
	cardW := (x1 - x0 - gap) / 2
	cards := []struct{ num, title, desc, btn, id, kind string }{
		{"01 · КОМПЬЮТЕР", "Компьютер", "Память, диски, автозагрузка и ошибки.", "Проверить  →", "home.quick", "primary"},
		{"02 · ИНТЕРНЕТ", "Интернет", "Пинг, DNS, TCP, скорость и задержка.", "Проверить  →", "home.netcheck", "primary"},
	}
	for i, card := range cards {
		cx := x0 + i*(cardW+gap)
		cardRect := walk.Rectangle{X: cx, Y: y, Width: cardW, Height: 140}
		v.fill(c, "card", cardRect)
		v.border(c, "line", cardRect)
		v.text(c, "mono", "dim", card.num, walk.Rectangle{X: cx + 14, Y: y + 10, Width: cardW - 28, Height: 16}, walk.TextLeft|walk.TextVCenter|walk.TextSingleLine)
		v.text(c, "bold", "ink", card.title, walk.Rectangle{X: cx + 14, Y: y + 29, Width: cardW - 28, Height: 24}, walk.TextLeft|walk.TextVCenter|walk.TextSingleLine)
		v.text(c, "small", "muted", card.desc, walk.Rectangle{X: cx + 14, Y: y + 55, Width: cardW - 28, Height: 36}, walk.TextLeft|walk.TextTop|walk.TextWordbreak)
		v.button(c, card.id, card.btn, card.kind, cx+14, y+96, cardW-28, 36, true)
	}
	wy := y + 152
	wh := 176
	panel := walk.Rectangle{X: x0, Y: wy, Width: x1 - x0, Height: wh}
	title, detail := "Наблюдение выключено", "Включите наблюдение. При торможении — «Сейчас тормозит» в трее. Получите отчёт: что менялось за минуту до и после."
	if st.Running {
		// Active Watch is the single dark instrument panel in Protocol: light
		// ink, muted green labels, coral signal dot/progress and a dark button.
		v.fill(c, "dark", panel)
		v.border(c, "darkLine", panel)
		v.kickerDark(c, "НАБЛЮДЕНИЕ · ЗАПИСЬ ЭПИЗОДА", x0+16, wy+12, true)
		stateColor := "darkText"
		switch st.State {
		case "paused":
			title, detail, stateColor = "На паузе", "Наблюдение приостановлено в меню трея.", "signal"
		case "capturing":
			title = "Записываю эпизод"
			detail = fmt.Sprintf("Осталось %d с. Не закрывайте наблюдение до конца записи.", st.CaptureRemainingSecs)
		case "ready":
			title, detail = "Наблюдение активно", "Готов к записи. Отметьте «Сейчас тормозит» в меню трея."
		default:
			title = "Накапливаю данные"
			detail = fmt.Sprintf("Буфер: %.0f из %d с. Ещё немного — и можно отмечать.", st.SpanSeconds, st.PreSeconds)
		}
		v.text(c, "bold", stateColor, title, walk.Rectangle{X: x0 + 16, Y: wy + 32, Width: 250, Height: 24}, walk.TextLeft|walk.TextVCenter|walk.TextSingleLine)
		v.text(c, "small", "darkMuted", detail, walk.Rectangle{X: x0 + 16, Y: wy + 58, Width: 250, Height: 34}, walk.TextLeft|walk.TextTop|walk.TextWordbreak)
		v.progressDark(c, x0+16, wy+98, 230, 6, st.Progress, 100)
		plabel := fmt.Sprintf("Буфер %d%%", st.Progress)
		if st.State == "capturing" {
			plabel = fmt.Sprintf("Запись %d%%", st.Progress)
		}
		v.text(c, "mono", "darkMuted", plabel, walk.Rectangle{X: x0 + 16, Y: wy + 110, Width: 230, Height: 16}, walk.TextLeft|walk.TextVCenter|walk.TextSingleLine)
		mx := x0 + 292
		v.text(c, "mono", "darkMuted", "СЕЙЧАС", walk.Rectangle{X: mx, Y: wy + 12, Width: 100, Height: 16}, walk.TextLeft|walk.TextVCenter|walk.TextSingleLine)
		cols := []struct{ label, val string }{
			{"Процессор", optPct(st.CPUPercent)},
			{"Память", optPct(st.MemoryLoadPercent)},
			{"Диск · задержка", optMs(st.DiskLatencyMs)},
		}
		for i, col := range cols {
			xx := mx + i*176
			v.text(c, "mono", "darkMuted", strings.ToUpper(col.label), walk.Rectangle{X: xx, Y: wy + 34, Width: 168, Height: 16}, walk.TextLeft|walk.TextVCenter|walk.TextSingleLine)
			v.text(c, "stat", "darkText", col.val, walk.Rectangle{X: xx, Y: wy + 52, Width: 168, Height: 34}, walk.TextLeft|walk.TextVCenter|walk.TextSingleLine)
		}
		topProc := "—"
		if st.TopProcess != "" {
			topProc = st.TopProcess
			if st.TopProcessCPU != nil {
				topProc += fmt.Sprintf(" · %.0f%%", *st.TopProcessCPU)
			}
		}
		v.text(c, "small", "darkMuted", "Наибольшая нагрузка CPU: "+topProc, walk.Rectangle{X: mx, Y: wy + 94, Width: x1 - mx - 16, Height: 20}, walk.TextLeft|walk.TextVCenter|walk.TextSingleLine)
		ep := "Эпизодов пока нет"
		if st.Episodes > 0 {
			ep = fmt.Sprintf("Эпизодов: %d", st.Episodes)
			if st.LastReportAt != "" {
				ep += " · последний " + st.LastReportAt
			}
		}
		v.text(c, "small", "darkMuted", ep, walk.Rectangle{X: mx, Y: wy + 118, Width: 360, Height: 20}, walk.TextLeft|walk.TextVCenter|walk.TextSingleLine)
		label := "Открыть отчёт  →"
		if st.LastReport == "" {
			label = "Отчёт появится после эпизода"
		}
		v.onDark = true
		v.button(c, "home.watchreport", label, "dark", x1-206, wy+wh-46, 190, 34, st.LastReport != "")
		v.onDark = false
	} else {
		// Idle Watch is a light card without metrics: a single quiet entry
		// point, as in the Protocol home screen.
		v.fill(c, "card", panel)
		v.border(c, "line", panel)
		v.kicker(c, "НАБЛЮДЕНИЕ · ЗАПИСЬ ЭПИЗОДА", x0+16, wy+12)
		v.text(c, "bold", "ink", title, walk.Rectangle{X: x0 + 16, Y: wy + 32, Width: 320, Height: 24}, walk.TextLeft|walk.TextVCenter|walk.TextSingleLine)
		v.text(c, "small", "muted", detail, walk.Rectangle{X: x0 + 16, Y: wy + 58, Width: x1 - x0 - 250, Height: 44}, walk.TextLeft|walk.TextTop|walk.TextWordbreak)
		v.button(c, "home.watch", "Начать наблюдение  →", "primary", x1-206, wy+wh-46, 190, 34, true)
		if st.LastReport != "" {
			v.button(c, "home.watchreport", "Последний отчёт", "ghost", x1-406, wy+wh-46, 180, 34, true)
		}
	}
	// Secondary navigation as one aligned row, not two floating links.
	ly := wy + wh + 10
	v.button(c, "home.extended", "Службы, драйверы и подключения", "ghost", x0-10, ly, 400, 30, true)
	v.button(c, "home.about", "О программе", "ghost", x1-180, ly, 180, 30, true)
}

func (v *fbView) kicker(c *walk.Canvas, s string, x, y int) {
	v.fill(c, "primary", walk.Rectangle{X: x, Y: y + 4, Width: 7, Height: 7})
	v.text(c, "kicker", "muted", s, walk.Rectangle{X: x + 15, Y: y, Width: 500, Height: 16}, walk.TextLeft|walk.TextVCenter|walk.TextSingleLine)
}

// kickerDark is the section label on the dark Watch panel. The coral square
// marks the live instrument state and is the only decorative use of signal.
func (v *fbView) kickerDark(c *walk.Canvas, s string, x, y int, live bool) {
	dot := "primary"
	if live {
		dot = "signal"
	}
	v.fill(c, dot, walk.Rectangle{X: x, Y: y + 4, Width: 7, Height: 7})
	v.text(c, "kicker", "darkMuted", s, walk.Rectangle{X: x + 15, Y: y, Width: 500, Height: 16}, walk.TextLeft|walk.TextVCenter|walk.TextSingleLine)
}

// rightItems keeps three text fields (number/title/description) in one type.
type rightItem = [3]string

func (v *fbView) rightList(c *walk.Canvas, x, y, w int, heading, count string, items []rightItem, foot string) int {
	v.fill(c, "ink", walk.Rectangle{X: x, Y: y, Width: w, Height: 1})
	yy := y + 10
	v.text(c, "mono", "dim", heading, walk.Rectangle{X: x, Y: yy, Width: w - 70, Height: 15}, walk.TextLeft|walk.TextVCenter|walk.TextSingleLine)
	v.text(c, "mono", "dim", count, walk.Rectangle{X: x, Y: yy, Width: w, Height: 15}, walk.TextRight|walk.TextVCenter|walk.TextSingleLine)
	yy += 20
	for _, it := range items {
		v.text(c, "mono", "dim", it[0], walk.Rectangle{X: x, Y: yy + 2, Width: 24, Height: 16}, walk.TextLeft|walk.TextVCenter|walk.TextSingleLine)
		v.text(c, "bold", "ink", it[1], walk.Rectangle{X: x + 28, Y: yy, Width: w - 28, Height: 20}, walk.TextLeft|walk.TextVCenter|walk.TextSingleLine)
		yy += 22
		v.text(c, "small", "muted", it[2], walk.Rectangle{X: x + 28, Y: yy, Width: w - 28, Height: 18}, walk.TextLeft|walk.TextVCenter|walk.TextSingleLine)
		yy += 26
		v.fill(c, "line", walk.Rectangle{X: x, Y: yy, Width: w, Height: 1})
		yy++
	}
	yy += 9
	v.text(c, "small", "dim", foot, walk.Rectangle{X: x, Y: yy, Width: w, Height: 36}, walk.TextLeft|walk.TextTop|walk.TextWordbreak)
	return yy + 38
}

func (v *fbView) progress(c *walk.Canvas, x, y, w, h, value, total int) {
	v.fill(c, "card", walk.Rectangle{X: x, Y: y, Width: w, Height: h})
	v.rect(c, "line", walk.Rectangle{X: x, Y: y, Width: w, Height: h})
	if total > 0 && value > 0 {
		ww := int(float64(w-2) * float64(value) / float64(total))
		if ww > 0 {
			v.fill(c, "ink", walk.Rectangle{X: x + 1, Y: y + 1, Width: ww, Height: h - 2})
		}
	}
}

// progressDark is the Watch progress bar on the dark instrument panel: a
// dark rule track with the coral signal as the fill.
func (v *fbView) progressDark(c *walk.Canvas, x, y, w, h, value, total int) {
	v.fill(c, "darkLine", walk.Rectangle{X: x, Y: y, Width: w, Height: h})
	if total > 0 && value > 0 {
		ww := int(float64(w-2) * float64(value) / float64(total))
		if ww > 0 {
			v.fill(c, "signal", walk.Rectangle{X: x + 1, Y: y + 1, Width: ww, Height: h - 2})
		}
	}
}

var (
	fbDiagItems = []rightItem{
		{"01", "Память и процессы", "занятая память и лишние процессы"},
		{"02", "Диски и свободное место", "тома, подкачка и свободное место"},
		{"03", "Автозагрузка", "программы на старте Windows"},
		{"04", "Сбои и драйверы", "журнал сбоев и датчики"},
	}
	fbSecItems = []rightItem{
		{"01", "Службы Windows", "список, состояние и пути"},
		{"02", "Системные драйверы", "загруженные драйверы"},
		{"03", "Корневые сертификаты", "сертификаты пользователя и ПК"},
		{"04", "TCP/UDP-соединения", "слушатели, соединения, процессы"},
	}
)

func (v *fbView) drawDiagnostics(c *walk.Canvas, x0, x1, top, footerY int) {
	leftW := int(float64(x1-x0) * 0.57)
	rightX := x0 + leftW + 38
	rightW := x1 - rightX
	if rightW < 240 {
		rightW = 240
		rightX = x1 - rightW
	}
	leftX := x0
	if v.quickState == 0 {
		v.kicker(c, "ПРОТОКОЛ ИССЛЕДОВАНИЯ · WINDOWS", leftX, top)
		v.text(c, "title", "ink", "Что мешает компьютеру работать?", walk.Rectangle{X: leftX, Y: top + 24, Width: leftW, Height: 90}, walk.TextLeft|walk.TextTop|walk.TextWordbreak)
		v.text(c, "lead", "text", "Проверим память, диски, автозагрузку и журналы сбоев. Покажем, на что стоит обратить внимание.", walk.Rectangle{X: leftX, Y: top + 112, Width: leftW - 20, Height: 52}, walk.TextLeft|walk.TextTop|walk.TextWordbreak)
		v.text(c, "small", "dim", "Обычно занимает меньше минуты. Права администратора необязательны — без них часть показателей будет недоступна.", walk.Rectangle{X: leftX, Y: top + 166, Width: leftW - 20, Height: 32}, walk.TextLeft|walk.TextTop|walk.TextWordbreak)
		by := top + 204
		v.button(c, "quick.start", "Начать проверку  →", "primary", leftX, by, 210, 44, true)
		ny := by + 54
		if v.quickErr != "" {
			v.text(c, "small", "red", v.quickErr, walk.Rectangle{X: leftX, Y: ny, Width: leftW - 20, Height: 38}, walk.TextLeft|walk.TextTop|walk.TextWordbreak)
			ny += 42
		}
		if v.runtimeMissing {
			v.text(c, "small", "muted", "Встроенный интерфейс: WebView2 не установлен. Diagnorium работает и без него. Установить WebView2 можно на официальной странице Microsoft — по желанию.", walk.Rectangle{X: leftX, Y: ny, Width: leftW - 20, Height: 36}, walk.TextLeft|walk.TextTop|walk.TextWordbreak)
			ny += 40
			if v.runtimeMsg != "" {
				v.text(c, "small", "muted", v.runtimeMsg, walk.Rectangle{X: leftX, Y: ny, Width: leftW - 20, Height: 36}, walk.TextLeft|walk.TextTop|walk.TextWordbreak)
				ny += 40
			}
			v.button(c, "runtime.install", "Открыть страницу WebView2 (Microsoft)…", "ghost", leftX, ny, 360, 36, true)
		}
		v.rightList(c, rightX, top, rightW, "ЧТО ПРОВЕРЯЕТСЯ", "15 ПРОВЕРОК", fbDiagItems, "15 диагностических проверок · отчёт остаётся на этом компьютере")
		return
	}
	if v.quickState == 1 {
		v.kicker(c, "ИДЁТ ПРОВЕРКА", leftX, top)
		v.text(c, "h2", "ink", "Проверяем компьютер", walk.Rectangle{X: leftX, Y: top + 24, Width: leftW, Height: 34}, walk.TextLeft|walk.TextVCenter|walk.TextSingleLine)
		v.text(c, "stat", "ink", fmt.Sprintf("%d из %d", v.quickProgress, v.quickTotal), walk.Rectangle{X: x0, Y: top + 22, Width: x1 - x0, Height: 32}, walk.TextRight|walk.TextVCenter|walk.TextSingleLine)
		v.text(c, "mono", "dim", "ПРОВЕРОК", walk.Rectangle{X: x0, Y: top + 52, Width: x1 - x0, Height: 16}, walk.TextRight|walk.TextVCenter|walk.TextSingleLine)
		barW := x1 - x0
		if barW > 760 {
			barW = 760
		}
		v.progress(c, x0, top+76, barW, 10, v.quickProgress, v.quickTotal)
		stage := "Подготовка"
		if v.quickStage != "" {
			stage = "Сейчас: " + v.quickStage + " · готово " + fmt.Sprintf("%d из %d", v.quickProgress, v.quickTotal)
		}
		v.text(c, "body", "muted", stage, walk.Rectangle{X: x0, Y: top + 94, Width: barW, Height: 20}, walk.TextLeft|walk.TextVCenter|walk.TextSingleLine)
		v.text(c, "mono", "dim", "ТОЛЬКО ЧТЕНИЕ", walk.Rectangle{X: x0, Y: top + 94, Width: barW, Height: 20}, walk.TextRight|walk.TextVCenter|walk.TextSingleLine)
		v.button(c, "quick.cancel", "Отменить проверку", "ghost", x0, top+130, 180, 40, true)
		v.text(c, "small", "dim", "Проверка не меняет настройки и не отправляет данные. Если закрыть окно, она остановится.", walk.Rectangle{X: x0, Y: top + 186, Width: barW, Height: 20}, walk.TextLeft|walk.TextVCenter|walk.TextSingleLine)
		return
	}
	// Result.
	v.kicker(c, "ПРОВЕРКА ЗАВЕРШЕНА", leftX, top)
	v.text(c, "h2", "ink", "Отчёт готов", walk.Rectangle{X: leftX, Y: top + 24, Width: leftW, Height: 32}, walk.TextLeft|walk.TextVCenter|walk.TextSingleLine)
	lead := "Данные получены по всем проверкам. В отчёте — находки, ограничения и рекомендации."
	if v.quickErrs == 1 {
		lead = "Данные получены не полностью: одна проверка не дала данных. Ограничения указаны в отчёте."
	} else if v.quickErrs > 1 {
		lead = fmt.Sprintf("Данные получены не полностью: %d проверки не дали данных. Ограничения указаны в отчёте.", v.quickErrs)
	}
	v.text(c, "lead", "text", lead, walk.Rectangle{X: leftX, Y: top + 60, Width: leftW, Height: 40}, walk.TextLeft|walk.TextTop|walk.TextWordbreak)
	sy := top + 106
	stW := leftW
	v.fill(c, "ink", walk.Rectangle{X: leftX, Y: sy, Width: stW, Height: 1})
	col := stW / 3
	skipped := v.quickSum - v.quickOK - v.quickErrs
	if skipped < 0 {
		skipped = 0
	}
	vals := []string{fmt.Sprintf("%d / %d", v.quickOK, v.quickSum), fmt.Sprintf("%d", v.quickErrs), fmt.Sprintf("%d", skipped)}
	labels := []string{"успешно", "ошибка сбора", "пропущено"}
	for i := 0; i < 3; i++ {
		cx := leftX + i*col
		colr := "ink"
		if i == 1 && v.quickErrs > 0 {
			colr = "red"
		}
		v.text(c, "stat", colr, vals[i], walk.Rectangle{X: cx, Y: sy + 8, Width: col - 12, Height: 32}, walk.TextLeft|walk.TextVCenter|walk.TextSingleLine)
		v.text(c, "small", "muted", labels[i], walk.Rectangle{X: cx, Y: sy + 40, Width: col - 12, Height: 17}, walk.TextLeft|walk.TextVCenter|walk.TextSingleLine)
		if i > 0 {
			v.fill(c, "line", walk.Rectangle{X: cx - 12, Y: sy + 8, Width: 1, Height: 46})
		}
	}
	v.fill(c, "line", walk.Rectangle{X: leftX, Y: sy + 66, Width: stW, Height: 1})
	v.text(c, "mono", "dim", "ОТЧЁТ СОХРАНЁН НА ЭТОМ КОМПЬЮТЕРЕ", walk.Rectangle{X: leftX, Y: sy + 76, Width: stW, Height: 14}, walk.TextLeft|walk.TextVCenter|walk.TextSingleLine)
	v.text(c, "mono", "muted", filepath.Base(v.quickPath), walk.Rectangle{X: leftX, Y: sy + 91, Width: stW, Height: 18}, walk.TextLeft|walk.TextVCenter|walk.TextSingleLine|walk.TextEndEllipsis)
	by := sy + 120
	v.button(c, "quick.open", "Открыть отчёт  →", "primary", leftX, by, 160, 42, true)
	v.button(c, "quick.save", "Сохранить в…", "secondary", leftX+168, by, 130, 42, true)
	v.button(c, "quick.again", "Повторить", "ghost", leftX+306, by, 90, 42, true)
	if v.quickPath != "" {
		v.text(c, "small", "dim", "Диагностика — не антивирус: она не удаляет программы и не ставит диагноз «заражено».", walk.Rectangle{X: leftX, Y: by + 56, Width: leftW, Height: 18}, walk.TextLeft|walk.TextVCenter|walk.TextSingleLine)
		v.button(c, "quick.windowssecurity", "Открыть «Безопасность Windows»  →", "ghost", leftX-10, by+78, 285, 32, true)
	}
	v.rightList(c, rightX, top, rightW, "В ОТЧЁТЕ", "HTML", []rightItem{
		{"01", "Находки и ограничения", "что найдено и каким проверкам доверять"},
		{"02", "Что делать в первую очередь", "рекомендации без лишних подробностей"},
		{"03", "Паспорт устройства", "ОС, память, диск, права, версия правил"},
	}, "Diagnorium — диагностика, а не антивирус. Он не удаляет программы и не ставит диагноз «заражено».")
}

func (v *fbView) drawSecurity(c *walk.Canvas, x0, x1, top, footerY int) {
	leftW := int(float64(x1-x0) * 0.57)
	rightX := x0 + leftW + 38
	rightW := x1 - rightX
	if rightW < 240 {
		rightW = 240
		rightX = x1 - rightW
	}
	leftX := x0
	busy := v.secState == 1
	if v.secState == 0 {
		v.kicker(c, "ОТДЕЛЬНАЯ ПРОВЕРКА · 4 МОДУЛЯ", leftX, top)
		v.text(c, "title", "ink", "Службы, драйверы и подключения", walk.Rectangle{X: leftX, Y: top + 24, Width: leftW, Height: 90}, walk.TextLeft|walk.TextTop|walk.TextWordbreak)
		v.text(c, "lead", "text", "Отдельная проверка служб, драйверов, сертификатов и подключений. Это не тест скорости интернета — он кнопкой «Проверить интернет» на главной. Факты для проверки, без диагноза «заражено» и без изменений системы.", walk.Rectangle{X: leftX, Y: top + 112, Width: leftW - 20, Height: 56}, walk.TextLeft|walk.TextTop|walk.TextWordbreak)
		v.text(c, "small", "dim", "Это не антивирус: подписи файлов, антивирус и брандмауэр не проверяются. Отчёт содержит пути и IP-адреса — не публикуйте его без необходимости.", walk.Rectangle{X: leftX, Y: top + 170, Width: leftW - 20, Height: 42}, walk.TextLeft|walk.TextTop|walk.TextWordbreak)
		by := top + 218
		v.button(c, "sec.start", "Проверить службы и подключения  →", "primary", leftX, by, 340, 44, true)
		if v.secErr != "" {
			v.text(c, "small", "red", v.secErr, walk.Rectangle{X: leftX, Y: by + 54, Width: leftW - 20, Height: 38}, walk.TextLeft|walk.TextTop|walk.TextWordbreak)
		}
		v.rightList(c, rightX, top, rightW, "ЧТО ПРОВЕРЯЕТСЯ", "4 МОДУЛЯ", fbSecItems, "Отдельный отчёт · в него входят только эти четыре модуля")
		return
	}
	if busy {
		v.kicker(c, "ИДЁТ ПРОВЕРКА", leftX, top)
		v.text(c, "h2", "ink", "Проверяем службы, драйверы и подключения", walk.Rectangle{X: leftX, Y: top + 24, Width: leftW, Height: 62}, walk.TextLeft|walk.TextTop|walk.TextWordbreak)
		v.text(c, "stat", "ink", fmt.Sprintf("%d из %d", v.secProgress, v.secTotal), walk.Rectangle{X: x0, Y: top + 22, Width: x1 - x0, Height: 32}, walk.TextRight|walk.TextVCenter|walk.TextSingleLine)
		v.text(c, "mono", "dim", "МОДУЛЕЙ", walk.Rectangle{X: x0, Y: top + 52, Width: x1 - x0, Height: 16}, walk.TextRight|walk.TextVCenter|walk.TextSingleLine)
		barW := x1 - x0
		if barW > 760 {
			barW = 760
		}
		v.progress(c, x0, top+100, barW, 10, v.secProgress, v.secTotal)
		v.text(c, "body", "muted", "Проверяем…", walk.Rectangle{X: x0, Y: top + 118, Width: barW, Height: 20}, walk.TextLeft|walk.TextVCenter|walk.TextSingleLine)
		v.button(c, "sec.cancel", "Отменить проверку", "ghost", x0, top+154, 180, 40, true)
		v.text(c, "small", "dim", "Можно продолжать пользоваться компьютером. Если закрыть окно, проверка остановится.", walk.Rectangle{X: x0, Y: top + 210, Width: barW, Height: 20}, walk.TextLeft|walk.TextVCenter|walk.TextSingleLine)
		return
	}
	v.kicker(c, "ПРОВЕРКА ЗАВЕРШЕНА", leftX, top)
	v.text(c, "h2", "ink", "Отчёт о службах и подключениях готов", walk.Rectangle{X: leftX, Y: top + 24, Width: leftW, Height: 34}, walk.TextLeft|walk.TextVCenter|walk.TextSingleLine)
	summary := fmt.Sprintf("Данные получены по всем %d разделам. Отчёт сохранён на компьютере.", v.secSum)
	if v.secErrs > 0 {
		summary = fmt.Sprintf("Данные получены не по всем разделам: успешно %d из %d, с ошибками %d. Отчёт сохранён на компьютере.", v.secOK, v.secSum, v.secErrs)
	}
	v.text(c, "lead", "text", summary, walk.Rectangle{X: leftX, Y: top + 64, Width: leftW, Height: 44}, walk.TextLeft|walk.TextTop|walk.TextWordbreak)
	v.text(c, "mono", "dim", "ОТЧЁТ СОХРАНЁН НА ЭТОМ КОМПЬЮТЕРЕ", walk.Rectangle{X: leftX, Y: top + 116, Width: leftW, Height: 14}, walk.TextLeft|walk.TextVCenter|walk.TextSingleLine)
	v.text(c, "mono", "muted", filepath.Base(v.secPath), walk.Rectangle{X: leftX, Y: top + 131, Width: leftW, Height: 18}, walk.TextLeft|walk.TextVCenter|walk.TextSingleLine|walk.TextEndEllipsis)
	by := top + 164
	v.button(c, "sec.open", "Открыть отчёт  →", "primary", leftX, by, 160, 42, true)
	v.button(c, "sec.save", "Сохранить в…", "secondary", leftX+168, by, 130, 42, true)
	v.button(c, "sec.again", "Повторить", "ghost", leftX+306, by, 90, 42, true)
	v.text(c, "small", "dim", "Это факты для проверки, а не диагноз. Не удаляйте и не отключайте объекты вслепую: сначала проверьте объект и его подпись. Антивирусная проверка в Diagnorium не входит.", walk.Rectangle{X: leftX, Y: by + 58, Width: leftW, Height: 44}, walk.TextLeft|walk.TextTop|walk.TextWordbreak)
}

func (v *fbView) drawUseful(c *walk.Canvas, x0, x1, top, footerY int) {
	v.kicker(c, "ДОПОЛНИТЕЛЬНО", x0, top)
	v.text(c, "h2", "ink", "Ещё", walk.Rectangle{X: x0, Y: top + 24, Width: 700, Height: 34}, walk.TextLeft|walk.TextVCenter|walk.TextSingleLine)
	v.text(c, "body", "muted", "Наблюдение, проверка сети, исходный код и обратная связь.", walk.Rectangle{X: x0, Y: top + 62, Width: x1 - x0 - 10, Height: 24}, walk.TextLeft|walk.TextVCenter|walk.TextSingleLine)
	y := top + 108
	v.text(c, "bold", "ink", "Запись эпизода и проверка сети", walk.Rectangle{X: x0, Y: y, Width: 500, Height: 20}, walk.TextLeft|walk.TextVCenter|walk.TextSingleLine)
	by := y + 26
	v.button(c, "watch.start", "Наблюдение: запись эпизода", "primary", x0, by, 240, 40, true)
	v.button(c, "netcheck.start", "Проверить интернет", "secondary", x0+252, by, 220, 40, true)
	v.text(c, "small", "dim", "Наблюдение — эпизод замедления ±60 с. Сетевой тест — только по кнопке, до ~40 МБ трафика.", walk.Rectangle{X: x0, Y: by + 46, Width: x1 - x0, Height: 18}, walk.TextLeft|walk.TextVCenter|walk.TextSingleLine)

	y2 := y + 100
	v.text(c, "bold", "ink", "Открытый код и проверка", walk.Rectangle{X: x0, Y: y2, Width: 400, Height: 20}, walk.TextLeft|walk.TextVCenter|walk.TextSingleLine)
	v.button(c, "link.repo", "Открыть исходный код и инструкцию по проверке", "primary", x1-340, y2-8, 340, 40, true)
	v.text(c, "small", "muted", "Исходный код, сайт и проверки — в публичном репозитории martiyanov/diagnorium-go (Apache-2.0): можно собрать и проверить самостоятельно. Сборка не подписана, поэтому SmartScreen предупреждает; проходить через предупреждение не обязательно — если не доверяете, проверьте исходники и SHA-256 или соберите из репозитория.", walk.Rectangle{X: x0, Y: y2 + 22, Width: x1 - x0 - 360, Height: 92}, walk.TextLeft|walk.TextTop|walk.TextWordbreak)
	v.button(c, "link.feedback", "Оставить отзыв", "secondary", x1-190, y2+114, 190, 28, true)
}

func (v *fbView) dispatch(id string) {
	switch id {
	case "home":
		v.tab = -1
	case "home.quick":
		v.tab = 0
		v.startQuick()
	case "home.extended":
		if v.quickState != 1 && v.secState != 1 {
			v.tab = 1
		}
	case "home.about":
		if v.quickState != 1 && v.secState != 1 {
			v.tab = 2
		}
	case "home.watchreport":
		openLatestWatchReport()
	case "home.watch":
		if err := startWatchFromGUI(); err != nil {
			walk.MsgBox(v.mw, "Diagnorium Наблюдение", "Не удалось запустить наблюдение: "+err.Error(), walk.MsgBoxIconWarning)
		}
	case "home.netcheck":
		if err := startNetcheckFromGUI(); err != nil {
			walk.MsgBox(v.mw, "Diagnorium — проверка сети", "Не удалось запустить проверку сети: "+err.Error(), walk.MsgBoxIconWarning)
		}
	case "tab.diag":
		if v.quickState != 1 && v.secState != 1 {
			v.tab = 0
		}
	case "tab.sec":
		if v.quickState != 1 && v.secState != 1 {
			v.tab = 1
		}
	case "tab.useful":
		if v.quickState != 1 && v.secState != 1 {
			v.tab = 2
		}
	case "runtime.install":
		// Never download or execute an installer ourselves. The user opens the
		// official Microsoft page and installs WebView2 manually if they want.
		if v.runtimeMissing && v.runtimeMsg == "" {
			const page = "https://developer.microsoft.com/en-us/microsoft-edge/webview2/"
			if err := openPath(page); err != nil {
				v.runtimeMsg = "Не удалось открыть страницу Microsoft: " + err.Error() + ". Встроенный интерфейс продолжает работать."
			} else {
				v.runtimeMsg = "Открыта официальная страница Microsoft. Скачайте и установите WebView2 Runtime, затем закройте и откройте Diagnorium снова. Встроенный интерфейс продолжает работать."
			}
		}
	case "link.winsec":
		if err := openWindowsSecurityURI(); err != nil {
			walk.MsgBox(v.mw, "Diagnorium", "Не удалось открыть Безопасность Windows: "+err.Error(), walk.MsgBoxIconWarning)
		}
	case "link.kvrt", "link.drweb", "link.safety", "link.eset", "link.rudesktop", "link.litemanager", "link.getscreen", "link.rustdesk", "link.repo", "link.feedback":
		if target, ok := externalURL(strings.TrimPrefix(id, "link.")); ok {
			if err := openPath(target); err != nil {
				walk.MsgBox(v.mw, "Diagnorium", "Не удалось открыть страницу: "+err.Error(), walk.MsgBoxIconWarning)
			}
		}
	case "watch.start":
		if err := startWatchFromGUI(); err != nil {
			walk.MsgBox(v.mw, "Diagnorium Наблюдение", "Не удалось запустить наблюдение: "+err.Error(), walk.MsgBoxIconWarning)
		}
	case "netcheck.start":
		if err := startNetcheckFromGUI(); err != nil {
			walk.MsgBox(v.mw, "Diagnorium — проверка сети", "Не удалось запустить проверку сети: "+err.Error(), walk.MsgBoxIconWarning)
		}
	case "quick.start", "quick.again":
		v.startQuick()
	case "quick.cancel":
		v.cancelQuick()
	case "quick.open":
		v.openReport(v.quickPath)
	case "quick.save":
		v.saveReportAs(v.quickPath, false)
	case "quick.folder":
		v.openFolder(v.quickPath)
	case "quick.windowssecurity":
		if err := openWindowsSecurityURI(); err != nil {
			walk.MsgBox(v.mw, "Diagnorium", "Не удалось открыть Безопасность Windows: "+err.Error(), walk.MsgBoxIconWarning)
		}
	case "sec.start", "sec.again":
		v.startSecurity()
	case "sec.cancel":
		v.cancelSecurity()
	case "sec.open":
		v.openReport(v.secPath)
	case "sec.save":
		v.saveReportAs(v.secPath, true)
	case "sec.folder":
		v.openFolder(v.secPath)
	}
	_ = v.Invalidate()
}

func (v *fbView) openReport(path string) {
	if path == "" {
		return
	}
	if err := openPath(path); err != nil {
		walk.MsgBox(v.mw, "Diagnorium", "Не удалось открыть отчёт: "+err.Error(), walk.MsgBoxIconWarning)
	}
}

func (v *fbView) saveReportAs(path string, security bool) {
	if path == "" {
		return
	}
	var dst string
	var err error
	if security {
		dst, err = saveSecurityReportAsFor(path)
	} else {
		dst, err = saveReportAsFor(path)
	}
	if err != nil {
		walk.MsgBox(v.mw, "Diagnorium", "Не удалось сохранить отчёт: "+err.Error(), walk.MsgBoxIconWarning)
		return
	}
	if dst != "" {
		walk.MsgBox(v.mw, "Diagnorium", "Отчёт сохранён:\n"+dst, walk.MsgBoxIconInformation)
	}
}

func (v *fbView) openFolder(path string) {
	if path == "" {
		return
	}
	if err := openPath(filepath.Dir(path)); err != nil {
		walk.MsgBox(v.mw, "Diagnorium", "Не удалось открыть папку: "+err.Error(), walk.MsgBoxIconWarning)
	}
}

func (v *fbView) cancelQuick() {
	v.mu.Lock()
	stop := v.quickCancel
	v.mu.Unlock()
	if stop != nil {
		stop()
	}
}

func (v *fbView) cancelSecurity() {
	v.mu.Lock()
	stop := v.secCancel
	v.mu.Unlock()
	if stop != nil {
		stop()
	}
}

func (v *fbView) startQuick() {
	v.mu.Lock()
	if v.closed || v.quickState == 1 || v.secState == 1 {
		v.mu.Unlock()
		return
	}
	ctx, stop := context.WithCancel(context.Background())
	v.quickCancel = stop
	v.mu.Unlock()
	v.quickState = 1
	v.quickProgress = 0
	v.quickStage = ""
	v.quickErr = ""
	v.quickPath = ""
	v.quickCanceled = false
	_ = v.Invalidate()
	go func() {
		timeout := 90 * time.Second
		if v := os.Getenv("DIAGNORIUM_QUICK_TIMEOUT_MS"); v != "" {
			if ms, e := strconv.Atoi(v); e == nil && ms > 0 {
				timeout = time.Duration(ms) * time.Millisecond
			}
		}
		report, err := quickrun.RunQuick(ctx, quickrun.Options{
			Workers: 4, Timeout: timeout,
			OnStart: func(p quickrun.Progress) {
				v.mw.Synchronize(func() {
					v.quickStage = p.Title
					v.quickTotal = p.Total
					_ = v.Invalidate()
				})
			},
			OnProgress: func(p quickrun.Progress) {
				v.mw.Synchronize(func() {
					v.quickProgress = p.Done
					v.quickTotal = p.Total
					v.quickStage = p.Title
					_ = v.Invalidate()
				})
			},
		})
		path := ""
		var writeErr error
		if err == nil {
			_, path, writeErr = writeReport(report)
		}
		v.mw.Synchronize(func() {
			v.mu.Lock()
			v.quickCancel = nil
			wasClosed := v.closed
			v.mu.Unlock()
			if wasClosed {
				return
			}
			v.quickState = 0
			v.quickPath = ""
			switch {
			case errors.Is(err, context.Canceled):
				v.quickErr = "Проверка отменена. Можно запустить её заново."
			case err != nil:
				v.quickErr = "Не удалось выполнить проверку: " + err.Error()
			case writeErr != nil:
				v.quickErr = "Не удалось сохранить отчёт: " + writeErr.Error()
			default:
				ok, errorsN, total := summarize(report)
				v.quickState = 2
				v.quickOK, v.quickErrs, v.quickSum = ok, errorsN, total
				v.quickPath = path
			}
			_ = v.Invalidate()
		})
	}()
}

func (v *fbView) startSecurity() {
	v.mu.Lock()
	if v.closed || v.quickState == 1 || v.secState == 1 {
		v.mu.Unlock()
		return
	}
	ctx, stop := context.WithCancel(context.Background())
	v.secCancel = stop
	v.mu.Unlock()
	v.secState = 1
	v.secProgress = 0
	v.secErr = ""
	v.secPath = ""
	_ = v.Invalidate()
	go func() {
		report, err := runSecurityWorker(ctx, func(done, total int) {
			v.mw.Synchronize(func() {
				v.secProgress, v.secTotal = done, total
				_ = v.Invalidate()
			})
		})
		path := ""
		var writeErr error
		if err == nil {
			var html []byte
			html, writeErr = securityscan.RenderHTML(report)
			if writeErr == nil {
				path, writeErr = saveReportHTMLPrefix(html, "diagnorium-security-report-")
			}
		}
		v.mw.Synchronize(func() {
			v.mu.Lock()
			v.secCancel = nil
			wasClosed := v.closed
			v.mu.Unlock()
			if wasClosed {
				return
			}
			v.secState = 0
			v.secPath = ""
			switch {
			case errors.Is(err, context.Canceled):
				v.secErr = "Проверка отменена. Можно запустить её заново."
			case err != nil:
				if errors.Is(err, context.DeadlineExceeded) {
					v.secErr = "Проверка не уложилась в отведённое время. Попробуйте ещё раз."
				} else {
					v.secErr = "Не удалось выполнить проверку: " + err.Error()
				}
			case writeErr != nil:
				v.secErr = "Не удалось сохранить отчёт: " + writeErr.Error()
			default:
				ok, bad := 0, 0
				for _, m := range report.Modules {
					if m.Status == "ok" {
						ok++
					} else {
						bad++
					}
				}
				v.secState = 2
				v.secOK, v.secErrs, v.secSum = ok, bad, len(report.Modules)
				v.secPath = path
			}
			_ = v.Invalidate()
		})
	}()
}

func focusFallbackWindow(mw *walk.MainWindow, v *fbView) {
	hwnd := mw.Handle()
	fg := win.GetForegroundWindow()
	var pid uint32
	fgThread := win.GetWindowThreadProcessId(fg, &pid)
	cur := win.GetCurrentThreadId()
	attached := false
	if fgThread != 0 && fgThread != cur {
		attached = win.AttachThreadInput(int32(cur), int32(fgThread), true)
	}
	win.BringWindowToTop(hwnd)
	win.SetForegroundWindow(hwnd)
	win.SetActiveWindow(hwnd)
	_ = v.SetFocus()
	if attached {
		win.AttachThreadInput(int32(cur), int32(fgThread), false)
	}
}

func runFallback() int {
	mw, err := walk.NewMainWindow()
	if err != nil {
		messageBox("Не удалось открыть упрощённое окно: "+err.Error(), "Diagnorium")
		return 1
	}
	if err := mw.SetTitle("Diagnorium — проверка компьютера"); err != nil {
		return 1
	}
	dpi := int(win.GetDpiForWindow(mw.Handle()))
	if dpi <= 0 {
		dpi = 96
	}
	scale := float64(dpi) / 96.0
	if fv := os.Getenv("DIAGNORIUM_FORCE_SCALE"); fv != "" {
		if f, err := strconv.ParseFloat(fv, 64); err == nil && f >= 1 && f <= 2 {
			scale = f
		}
	}
	if scale < 1 {
		scale = 1
	}
	if scale > 2 {
		scale = 2
	}
	_ = mw.SetMinMaxSize(walk.Size{Width: 860, Height: 680}, walk.Size{Width: 0, Height: 0})
	sw, sh := int(win.GetSystemMetrics(win.SM_CXSCREEN)), int(win.GetSystemMetrics(win.SM_CYSCREEN))
	ww, wh := int(math.Round(960*scale)), int(math.Round(700*scale))
	if sw-ww < 40 {
		ww = sw - 40
	}
	if sh-wh < 60 {
		wh = sh - 60
	}
	_ = mw.SetBoundsPixels(walk.Rectangle{X: (sw - ww) / 2, Y: (sh - wh) / 2, Width: ww, Height: wh})
	applyHighContrastPalette()
	paper, err := walk.NewSolidColorBrush(fbPaper)
	if err == nil {
		mw.SetBackground(paper)
	}
	v, err := newFBView(mw)
	if err != nil {
		messageBox("Не удалось создать интерфейс: "+err.Error(), "Diagnorium")
		return 1
	}
	v.scale = scale
	v.runtimeMissing = os.Getenv("DIAGNORIUM_RUNTIME_MISSING") == "1" && os.Getenv("DIAGNORIUM_NO_RUNTIME_INSTALL") != "1"
	_ = v.Accessibility().SetRole(walk.AccRoleClient)
	_ = v.Accessibility().SetDescription("Диагностика Windows. Кнопки и вкладки выбираются Tab и стрелками, Enter — открыть.")
	layout := walk.NewVBoxLayout()
	_ = layout.SetMargins(walk.Margins{})
	_ = layout.SetSpacing(0)
	_ = mw.SetLayout(layout)
	mw.Show()
	_ = v.SetBoundsPixels(mw.ClientBoundsPixels())
	// The supervisor starts the fallback from a background task; make sure it
	// becomes the foreground window so Tab/Enter actually reach the canvas.
	focusFallbackWindow(mw, v)
	// The supervisor may start the fallback from a background task; re-assert
	// foreground/focus once the message loop is running so keyboard works.
	go func() {
		time.Sleep(400 * time.Millisecond)
		mw.Synchronize(func() { focusFallbackWindow(mw, v) })
	}()
	mw.Closing().Attach(func(_ *bool, _ walk.CloseReason) {
		v.mu.Lock()
		v.closed = true
		q, s := v.quickCancel, v.secCancel
		v.mu.Unlock()
		if q != nil {
			q()
		}
		if s != nil {
			s()
		}
	})
	if mode := os.Getenv("DIAGNORIUM_SMOKE"); mode != "" {
		go func() {
			time.Sleep(700 * time.Millisecond)
			switch mode {
			case "security":
				v.tab = 1
				v.startSecurity()
			case "useful":
				v.tab = 2
			case "focus":
				v.focused = "quick.start"
			case "cancel":
				v.mw.Synchronize(func() { v.dispatch("quick.start") })
				time.Sleep(350 * time.Millisecond)
				v.mw.Synchronize(func() { v.dispatch("quick.cancel") })
			case "repeat":
				waitQuickDone := func() {
					for i := 0; i < 160; i++ {
						time.Sleep(250 * time.Millisecond)
						done := false
						v.mw.Synchronize(func() { done = v.quickState == 2 })
						if done {
							return
						}
					}
				}
				v.mw.Synchronize(func() { v.dispatch("quick.start") })
				waitQuickDone()
				time.Sleep(400 * time.Millisecond)
				v.mw.Synchronize(func() { v.dispatch("quick.again") })
				waitQuickDone()
			default:
				v.startQuick()
			}
			_ = v.Invalidate()
		}()
	}
	mw.Run()
	return 0
}
