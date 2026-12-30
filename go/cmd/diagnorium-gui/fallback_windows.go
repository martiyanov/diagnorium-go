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

	"github.com/martiyanov/diagnorium-go/internal/applang"
	"github.com/martiyanov/diagnorium-go/internal/concisehtml"
	"github.com/martiyanov/diagnorium-go/internal/quickrun"
	"github.com/martiyanov/diagnorium-go/internal/securityscan"
	"github.com/martiyanov/diagnorium-go/internal/thermal"
)

// logNativeError writes the raw technical error to the local GUI log (only
// with DIAGNORIUM_DEBUG=1). Dialogs show a human message; the raw text never
// becomes the main text of an error (B123).
func logNativeError(where string, err error) {
	if err != nil {
		logGUI("native error %s: %v", where, err)
	}
}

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

	// 1.8.0 result extras: compact battery line and the cleaned AI summary
	// from concisehtml; quickAIStatus is the short line under the AI buttons.
	quickBatteryLine string
	quickAISummary   string
	quickAIStatus    string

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

	updateBusy      bool
	updateState     string
	updateInstalled string
	updateLatest    string
	updateDate      string
	updateActions   bool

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
	v := &fbView{mw: mw, tab: -1, quickTotal: 16, secTotal: 4, quickStatus: "", secStatus: ""}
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
		"tab.diag":              applang.T("Вкладка Диагностика", "Diagnostics tab"),
		"tab.sec":               applang.T("Вкладка Службы, драйверы и подключения", "Services, drivers and connections tab"),
		"tab.useful":            applang.T("Вкладка Полезное", "More tab"),
		"quick.start":           applang.T("Начать проверку", "Start check"),
		"quick.cancel":          applang.T("Отменить проверку", "Cancel check"),
		"quick.open":            applang.T("Открыть отчёт", "Open report"),
		"quick.save":            applang.T("Сохранить отчёт в другую папку", "Save report to another folder"),
		"quick.folder":          applang.T("Папка с отчётом", "Report folder"),
		"quick.again":           applang.T("Повторить проверку", "Repeat check"),
		"quick.windowssecurity": applang.T("Открыть Безопасность Windows", "Open Windows Security"),
		"quick.aicopy":          applang.T("Скопировать сводку для ИИ", "Copy the summary for AI"),
		"quick.aigoogle":        applang.T("Открыть ИИ-режим Google", "Open Google AI Mode"),
		"sec.start":             applang.T("Запустить проверку служб и подключений", "Run services and connections check"),
		"sec.cancel":            applang.T("Отменить проверку служб и подключений", "Cancel services and connections check"),
		"sec.open":              applang.T("Открыть отчёт", "Open report"),
		"sec.save":              applang.T("Сохранить отчёт в другую папку", "Save report to another folder"),
		"sec.folder":            applang.T("Папка с отчётом", "Report folder"),
		"sec.again":             applang.T("Повторить проверку служб и подключений", "Repeat services and connections check"),
		"link.kvrt": applang.T("Kaspersky Virus Removal Tool — официальная страница загрузки",
			"Kaspersky Virus Removal Tool — official download page"),
		"link.drweb": applang.T("Dr.Web CureIt! — официальная страница загрузки",
			"Dr.Web CureIt! — official download page"),
		"link.safety": applang.T("Microsoft Safety Scanner — официальная страница загрузки",
			"Microsoft Safety Scanner — official download page"),
		"link.eset": applang.T("ESET Online Scanner — официальная страница",
			"ESET Online Scanner — official page"),
		"link.rudesktop":   applang.T("RuDesktop — удалённая помощь", "RuDesktop — remote assistance"),
		"link.litemanager": applang.T("LiteManager Free — удалённая помощь", "LiteManager Free — remote assistance"),
		"link.getscreen":   applang.T("Getscreen.me — удалённая помощь", "Getscreen.me — remote assistance"),
		"link.rustdesk":    applang.T("RustDesk — удалённая помощь", "RustDesk — remote assistance"),
		"link.winsec":      applang.T("Открыть Безопасность Windows", "Open Windows Security"),
		"link.repo":        applang.T("Открыть исходный код Diagnorium на GitHub", "Open Diagnorium source code on GitHub"),
		"link.feedback":    applang.T("Оставить отзыв о Diagnorium", "Send feedback about Diagnorium"),
		"watch.start":      applang.T("Начать запись — поймать торможение", "Start recording — capture a slowdown"),
		"netcheck.start": applang.T("Проверить интернет — пинг, скорость, bufferbloat",
			"Test internet — ping, speed, bufferbloat"),
		"runtime.install": applang.T("Открыть страницу WebView2 на сайте Microsoft",
			"Open the WebView2 page on Microsoft’s website"),
	}
	return labels[id]
}

// syncAccessibleName publishes the focused action through Walk's Dynamic
// Annotation (MSAA), so a screen reader can read at least the current control.
// The canvas is one custom widget: individual buttons are not separate UIA
// elements (recorded limitation).
func (v *fbView) syncAccessibleName() {
	name := mainWindowTitle()
	if v.focused != "" {
		if label := fbFocusLabel(v.focused); label != "" {
			name = label + applang.T(". Tab или стрелки — выбрать, Enter — открыть.",
				". Use Tab or arrows to select, Enter to open.")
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
	v.text(c, "mono", "dim", "WINDOWS 10 / 11 · X64 · "+appVersion, walk.Rectangle{X: x0, Y: 22, Width: contentW, Height: 18}, walk.TextRight|walk.TextVCenter|walk.TextSingleLine)
	v.fill(c, "line", walk.Rectangle{X: x0, Y: 64, Width: contentW, Height: 1})

	// Tabs.
	v.tabBar(c, x0, x1, 64)
	top := 64 + 40 + 12
	footerY := H - 42
	v.fill(c, "line", walk.Rectangle{X: x0, Y: footerY, Width: contentW, Height: 1})
	v.text(c, "mono", "dim", applang.T("ТОЛЬКО ЧТЕНИЕ · БЕЗ ОТПРАВКИ ДАННЫХ", "READ-ONLY · NO DATA SENT"), walk.Rectangle{X: x0, Y: footerY + 11, Width: contentW / 2, Height: 18}, walk.TextLeft|walk.TextVCenter|walk.TextSingleLine)
	v.text(c, "mono", "dim", applang.T("TAB / ← → — ВЫБОР · ENTER — ОТКРЫТЬ", "TAB / ← → — SELECT · ENTER — OPEN"), walk.Rectangle{X: x0 + contentW/2 - 120, Y: footerY + 11, Width: 320, Height: 18}, walk.TextCenter|walk.TextVCenter|walk.TextSingleLine)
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
		v.text(c, "mono", "dim", applang.T("ДВА ДЕЙСТВИЯ · НАБЛЮДЕНИЕ · ЛОКАЛЬНО", "TWO ACTIONS · WATCH · LOCAL"), walk.Rectangle{X: x0, Y: y + 16, Width: x1 - x0, Height: 18}, walk.TextLeft|walk.TextVCenter|walk.TextSingleLine)
		v.fill(c, "line", walk.Rectangle{X: x0, Y: y + 49, Width: x1 - x0, Height: 1})
		return
	}
	name := applang.T("Проверить компьютер", "Check computer")
	if v.tab == 1 {
		name = applang.T("Службы, драйверы и подключения", "Services, drivers and connections")
	} else if v.tab == 2 {
		name = applang.T("О программе", "About")
	}
	if v.quickState != 1 && v.secState != 1 {
		v.hit("home", walk.Rectangle{X: x0 - 4, Y: y + 6, Width: 210, Height: 36})
	}
	v.text(c, "bold", "ink", applang.T("← Назад", "← Back"), walk.Rectangle{X: x0, Y: y + 10, Width: 190, Height: 24}, walk.TextLeft|walk.TextVCenter|walk.TextSingleLine)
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
	return fmt.Sprintf("%.1f %s", *p, applang.T("мс", "ms"))
}

// While Watch is running, a missing value means "data is coming", not "no
// data": show an ellipsis instead of a dead dash (B123).
func optPctPending(p *float64) string {
	if p == nil {
		return "…"
	}
	return optPct(p)
}

func optMsPending(p *float64) string {
	if p == nil {
		return "…"
	}
	return optMs(p)
}

func (v *fbView) drawHome(c *walk.Canvas, x0, x1, top, footerY int) {
	st := readWatchStatus()
	v.kicker(c, "DIAGNORIUM · WINDOWS 10 / 11 X64", x0, top)
	v.text(c, "title", "ink", applang.T("Что нужно проверить?", "What would you like to check?"), walk.Rectangle{X: x0, Y: top + 20, Width: x1 - x0, Height: 54}, walk.TextLeft|walk.TextTop|walk.TextSingleLine)
	y := top + 84
	gap := 14
	cardW := (x1 - x0 - gap) / 2
	cards := []struct{ num, title, desc, btn, id, kind string }{
		{applang.T("01 · КОМПЬЮТЕР", "01 · COMPUTER"), applang.T("Компьютер", "Computer"),
			applang.T("Память, диски, автозагрузка и ошибки.", "Memory, disks, startup apps and errors."),
			applang.T("Проверить  →", "Check  →"), "home.quick", "primary"},
		{applang.T("02 · ИНТЕРНЕТ", "02 · INTERNET"), applang.T("Интернет", "Internet"),
			applang.T("Пинг, DNS, TCP, скорость и задержка.", "Ping, DNS, TCP, speed and latency."),
			applang.T("Проверить  →", "Check  →"), "home.netcheck", "primary"},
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
	showSummary := st.LastDigest != nil && st.LastMarkError == "" && st.State != "warming" && st.State != "capturing"
	if showSummary {
		wh = 236
	}
	panel := walk.Rectangle{X: x0, Y: wy, Width: x1 - x0, Height: wh}
	title := applang.T("Поймать торможение выключено", "Capture a slowdown is off")
	detail := applang.T("Включите запись заранее. При торможении — «Сейчас тормозит» в трее. Получите сводку и подробный отчёт: что менялось до, около и после отметки.",
		"Start recording in advance. When the PC slows down, choose “It’s slow now” in the tray. You’ll get a summary and a detailed report of what changed before, around and after the mark.")
	if st.LastMarkError != "" {
		logNativeError("save watch episode", errors.New(st.LastMarkError))
		title = applang.T("Не удалось сохранить эпизод", "Could not save the episode")
		detail = applang.T("Проверьте свободное место на диске и попробуйте отметить «Сейчас тормозит» ещё раз.",
			"Check free disk space and choose “It’s slow now” again.")
	}
	if showSummary {
		// A saved episode has a compact "what changed" summary; during
		// warming/capturing showSummary is false and the live instrument panel
		// below is shown instead.
		v.drawWatchSummary(c, x0, x1, wy, wh, st)
	} else if st.Running {
		// Active Watch is the single dark instrument panel in Protocol: light
		// ink, muted green labels, coral signal dot/progress and a dark button.
		v.fill(c, "dark", panel)
		v.border(c, "darkLine", panel)
		v.kickerDark(c, applang.T("ПОЙМАТЬ ТОРМОЖЕНИЕ · ЗАПИСЬ ЭПИЗОДА", "CAPTURE A SLOWDOWN · EPISODE RECORDING"), x0+16, wy+12, true)
		stateColor := "darkText"
		switch st.State {
		case "paused":
			title = applang.T("На паузе", "Paused")
			detail = applang.T("Запись приостановлена в меню трея.", "Recording is paused from the tray menu.")
			stateColor = "signal"
		case "capturing":
			title = applang.T("Записываю эпизод", "Recording an episode")
			detail = fmt.Sprintf(applang.T("Осталось %d с. Дождитесь сводки — она появится в окне или откроется в браузере.",
				"%d s left. Wait for the summary — it will appear in the window or open in your browser."), st.CaptureRemainingSecs)
		case "ready":
			title = applang.T("Поймать торможение включено", "Capture a slowdown is on")
			detail = applang.T("Готов к записи. Отметьте «Сейчас тормозит» в меню трея.",
				"Ready to record. Choose “It’s slow now” in the tray menu.")
		default:
			title = applang.T("Накапливаю данные", "Collecting data")
			detail = fmt.Sprintf(applang.T("Буфер: %.0f из %d с. Ещё немного — и можно отмечать.",
				"Buffer: %.0f of %d s. Almost ready to mark."), st.SpanSeconds, st.PreSeconds)
		}
		v.text(c, "bold", stateColor, title, walk.Rectangle{X: x0 + 16, Y: wy + 32, Width: 250, Height: 24}, walk.TextLeft|walk.TextVCenter|walk.TextSingleLine)
		v.text(c, "small", "darkMuted", detail, walk.Rectangle{X: x0 + 16, Y: wy + 58, Width: 250, Height: 34}, walk.TextLeft|walk.TextTop|walk.TextWordbreak)
		v.progressDark(c, x0+16, wy+98, 230, 6, st.Progress, 100)
		plabel := fmt.Sprintf(applang.T("Буфер %d%%", "Buffer %d%%"), st.Progress)
		if st.State == "capturing" {
			plabel = fmt.Sprintf(applang.T("Запись %d%%", "Recording %d%%"), st.Progress)
		}
		v.text(c, "mono", "darkMuted", plabel, walk.Rectangle{X: x0 + 16, Y: wy + 110, Width: 230, Height: 16}, walk.TextLeft|walk.TextVCenter|walk.TextSingleLine)
		mx := x0 + 292
		v.text(c, "mono", "darkMuted", applang.T("СЕЙЧАС", "NOW"), walk.Rectangle{X: mx, Y: wy + 12, Width: 100, Height: 16}, walk.TextLeft|walk.TextVCenter|walk.TextSingleLine)
		cols := []struct{ label, val string }{
			{applang.T("Процессор", "CPU"), optPctPending(st.CPUPercent)},
			{applang.T("Память", "Memory"), optPctPending(st.MemoryLoadPercent)},
			{applang.T("Диск · задержка", "Disk · latency"), optMsPending(st.DiskLatencyMs)},
		}
		for i, col := range cols {
			xx := mx + i*176
			v.text(c, "mono", "darkMuted", strings.ToUpper(col.label), walk.Rectangle{X: xx, Y: wy + 34, Width: 168, Height: 16}, walk.TextLeft|walk.TextVCenter|walk.TextSingleLine)
			v.text(c, "stat", "darkText", col.val, walk.Rectangle{X: xx, Y: wy + 52, Width: 168, Height: 34}, walk.TextLeft|walk.TextVCenter|walk.TextSingleLine)
		}
		topProc := "…"
		if st.TopProcess != "" {
			topProc = st.TopProcess
			if st.TopProcessCPU != nil {
				topProc += fmt.Sprintf(" · %.0f%%", *st.TopProcessCPU)
			}
		}
		v.text(c, "small", "darkMuted", applang.T("Наибольшая нагрузка CPU: ", "Top CPU load: ")+topProc, walk.Rectangle{X: mx, Y: wy + 94, Width: x1 - mx - 16, Height: 20}, walk.TextLeft|walk.TextVCenter|walk.TextSingleLine)
		ep := applang.T("Эпизоды — после отметки «Сейчас тормозит»", "Episodes appear after “It’s slow now”")
		if st.Episodes > 0 {
			ep = fmt.Sprintf(applang.T("Эпизодов: %d", "Episodes: %d"), st.Episodes)
			if st.LastReportAt != "" {
				ep += applang.T(" · последний ", " · last ") + st.LastReportAt
			}
		}
		v.text(c, "small", "darkMuted", ep, walk.Rectangle{X: mx, Y: wy + 118, Width: 360, Height: 20}, walk.TextLeft|walk.TextVCenter|walk.TextSingleLine)
		label := applang.T("Открыть отчёт  →", "Open report  →")
		if st.LastReport == "" {
			label = applang.T("Отчёт появится после эпизода", "Report after the episode")
		}
		v.onDark = true
		v.button(c, "home.watchreport", label, "dark", x1-206, wy+wh-46, 190, 34, st.LastReport != "")
		v.onDark = false
	} else {
		// Idle Watch is a light card without metrics: a single quiet entry
		// point, as in the Protocol home screen.
		v.fill(c, "card", panel)
		v.border(c, "line", panel)
		v.kicker(c, applang.T("ПОЙМАТЬ ТОРМОЖЕНИЕ · ЗАПИСЬ ЭПИЗОДА", "CAPTURE A SLOWDOWN · EPISODE RECORDING"), x0+16, wy+12)
		v.text(c, "bold", "ink", title, walk.Rectangle{X: x0 + 16, Y: wy + 32, Width: 320, Height: 24}, walk.TextLeft|walk.TextVCenter|walk.TextSingleLine)
		v.text(c, "small", "muted", detail, walk.Rectangle{X: x0 + 16, Y: wy + 58, Width: x1 - x0 - 250, Height: 44}, walk.TextLeft|walk.TextTop|walk.TextWordbreak)
		v.button(c, "home.watch", applang.T("Начать наблюдение  →", "Start Watch  →"), "primary", x1-206, wy+wh-46, 190, 34, true)
		if st.LastReport != "" {
			v.button(c, "home.watchreport", applang.T("Последний отчёт", "Latest report"), "ghost", x1-406, wy+wh-46, 180, 34, true)
		}
	}
	// Secondary navigation as one aligned row, not two floating links.
	ly := wy + wh + 10
	v.button(c, "home.extended", applang.T("Службы, драйверы и подключения", "Services, drivers and connections"), "ghost", x0-10, ly, 400, 30, true)
	v.button(c, "home.about", applang.T("О программе", "About"), "ghost", x1-180, ly, 180, 30, true)
}

// drawWatchSummary draws the compact in-app Watch summary in the native
// fallback: the Digest title, four stable metrics (processor, disk latency,
// memory, disk queue), one priority action, completeness, and the buttons to
// open the detailed report or record another episode. When Watch is running
// the panel stays dark, like the active instrument panel.
func (v *fbView) drawWatchSummary(c *walk.Canvas, x0, x1, wy, wh int, st watchLiveStatus) {
	d := st.LastDigest
	if d == nil {
		return
	}
	panel := walk.Rectangle{X: x0, Y: wy, Width: x1 - x0, Height: wh}
	dark := st.Running
	ink, muted := "ink", "muted"
	if dark {
		v.fill(c, "dark", panel)
		v.border(c, "darkLine", panel)
		ink, muted = "darkText", "darkMuted"
		v.kickerDark(c, applang.T("ПОЙМАТЬ ТОРМОЖЕНИЕ · СВОДКА", "CAPTURE A SLOWDOWN · SUMMARY"), x0+16, wy+12, true)
	} else {
		v.fill(c, "card", panel)
		v.border(c, "line", panel)
		v.kicker(c, applang.T("ПОЙМАТЬ ТОРМОЖЕНИЕ · СВОДКА", "CAPTURE A SLOWDOWN · SUMMARY"), x0+16, wy+12)
	}
	v.text(c, "bold", ink, d.Title, walk.Rectangle{X: x0 + 16, Y: wy + 28, Width: x1 - x0 - 32, Height: 24}, walk.TextLeft|walk.TextVCenter|walk.TextSingleLine)
	status := applang.T("Запись выключена", "Recording is off")
	if st.Running {
		if st.State == "paused" {
			status = applang.T("Запись на паузе", "Recording is paused")
		} else {
			status = applang.T("Запись идёт · готово к записи", "Recording is on · ready to record")
		}
	}
	if d.Complete {
		status += " · " + applang.T("запись полная", "recording complete")
	} else {
		status += " · " + applang.T("запись неполная", "recording incomplete")
	}
	v.text(c, "small", muted, status, walk.Rectangle{X: x0 + 16, Y: wy + 53, Width: x1 - x0 - 32, Height: 14}, walk.TextLeft|walk.TextVCenter|walk.TextSingleLine)
	if d.Summary != "" {
		v.text(c, "small", muted, d.Summary, walk.Rectangle{X: x0 + 16, Y: wy + 67, Width: x1 - x0 - 32, Height: 30}, walk.TextLeft|walk.TextTop|walk.TextWordbreak)
	}
	metrics := d.Metrics
	const cols = 4
	const gap = 10
	colW := (x1 - x0 - 32 - gap*(cols-1)) / cols
	my := wy + 100
	for i, m := range metrics {
		if i >= cols {
			break
		}
		x := x0 + 16 + i*(colW+gap)
		v.text(c, "mono", muted, strings.ToUpper(m.Label), walk.Rectangle{X: x, Y: my, Width: colW, Height: 14}, walk.TextLeft|walk.TextVCenter|walk.TextSingleLine)
		arrow := "—"
		switch m.Trend {
		case "up":
			arrow = "↑"
		case "down":
			arrow = "↓"
		case "flat":
			arrow = "→"
		}
		delta := arrow + " " + m.Delta
		if m.Trend == "missing" || m.Delta == "" {
			delta = "—"
		}
		v.text(c, "bold", ink, delta, walk.Rectangle{X: x, Y: my + 14, Width: colW, Height: 22}, walk.TextLeft|walk.TextVCenter|walk.TextSingleLine)
		v.text(c, "small", muted, m.Change, walk.Rectangle{X: x, Y: my + 37, Width: colW, Height: 14}, walk.TextLeft|walk.TextVCenter|walk.TextSingleLine)
	}
	v.text(c, "small", ink, applang.T("Что делать: ", "What to do: ")+d.Action, walk.Rectangle{X: x0 + 16, Y: wy + 155, Width: x1 - x0 - 32, Height: 34}, walk.TextLeft|walk.TextTop|walk.TextWordbreak)
	by := wy + wh - 42
	openKind, againKind := "primary", "secondary"
	if dark {
		openKind, againKind = "dark", "dark"
	}
	if st.LastReport != "" {
		v.button(c, "home.watchreport", applang.T("Открыть подробный отчёт  →", "Open the detailed report  →"), openKind, x1-266, by, 250, 34, true)
	}
	if st.Running {
		label := applang.T("Сейчас тормозит", "It’s slow now")
		enabled := st.State == "ready"
		if st.State == "paused" {
			label = applang.T("Пауза — продолжить в трее", "Paused — resume in the tray")
			enabled = false
		}
		v.button(c, "home.watchmark", label, againKind, x1-266-200, by, 190, 34, enabled)
	} else {
		v.button(c, "home.watch", applang.T("Записать ещё эпизод  →", "Record another episode  →"), againKind, x1-266-210, by, 200, 34, true)
	}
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
		{"01", applang.T("Память и процессы", "Memory and processes"),
			applang.T("занятая память и лишние процессы", "used memory and extra processes")},
		{"02", applang.T("Диски и свободное место", "Disks and free space"),
			applang.T("тома, подкачка и свободное место", "volumes, paging and free space")},
		{"03", applang.T("Автозагрузка", "Startup apps"),
			applang.T("программы на старте Windows", "programs at Windows startup")},
		{"04", applang.T("Сбои и драйверы", "Crashes and drivers"),
			applang.T("журнал сбоев и датчики", "crash log and sensors")},
		{"05", applang.T("Батарея", "Battery"),
			applang.T("ёмкость, износ и оценка времени", "capacity, wear and runtime estimate")},
	}
	fbSecItems = []rightItem{
		{"01", applang.T("Службы Windows", "Windows services"),
			applang.T("список, состояние и пути", "list, state and paths")},
		{"02", applang.T("Системные драйверы", "System drivers"),
			applang.T("загруженные драйверы", "loaded drivers")},
		{"03", applang.T("Корневые сертификаты", "Root certificates"),
			applang.T("сертификаты пользователя и ПК", "user and machine certificates")},
		{"04", applang.T("TCP/UDP-соединения", "TCP/UDP connections"),
			applang.T("слушатели, соединения, процессы", "listeners, connections, processes")},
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
		v.kicker(c, applang.T("ПРОТОКОЛ ИССЛЕДОВАНИЯ · WINDOWS", "EXAMINATION PROTOCOL · WINDOWS"), leftX, top)
		v.text(c, "title", "ink", applang.T("Что мешает компьютеру работать?", "What keeps your computer from running well?"), walk.Rectangle{X: leftX, Y: top + 24, Width: leftW, Height: 90}, walk.TextLeft|walk.TextTop|walk.TextWordbreak)
		v.text(c, "lead", "text", applang.T("Проверим память, диски, автозагрузку и журналы сбоев. Покажем, на что стоит обратить внимание.",
			"We’ll check memory, disks, startup apps and crash logs, and show what deserves attention."), walk.Rectangle{X: leftX, Y: top + 112, Width: leftW - 20, Height: 52}, walk.TextLeft|walk.TextTop|walk.TextWordbreak)
		v.text(c, "small", "dim", applang.T("Обычно занимает меньше минуты. Права администратора необязательны — без них часть показателей будет недоступна.",
			"Usually takes less than a minute. Administrator rights are optional — some metrics won’t be available without them."), walk.Rectangle{X: leftX, Y: top + 166, Width: leftW - 20, Height: 32}, walk.TextLeft|walk.TextTop|walk.TextWordbreak)
		by := top + 204
		v.button(c, "quick.start", applang.T("Начать проверку  →", "Start check  →"), "primary", leftX, by, 210, 44, true)
		ny := by + 54
		if v.quickErr != "" {
			v.text(c, "small", "red", v.quickErr, walk.Rectangle{X: leftX, Y: ny, Width: leftW - 20, Height: 38}, walk.TextLeft|walk.TextTop|walk.TextWordbreak)
			ny += 42
		}
		if v.runtimeMissing {
			v.text(c, "small", "muted", applang.T("Встроенный интерфейс: WebView2 не установлен. Diagnorium работает и без него. Установить WebView2 можно на официальной странице Microsoft — по желанию.",
				"Built-in interface: WebView2 is not installed. Diagnorium works without it. You can install WebView2 from Microsoft’s official page — optional."), walk.Rectangle{X: leftX, Y: ny, Width: leftW - 20, Height: 36}, walk.TextLeft|walk.TextTop|walk.TextWordbreak)
			ny += 40
			if v.runtimeMsg != "" {
				v.text(c, "small", "muted", v.runtimeMsg, walk.Rectangle{X: leftX, Y: ny, Width: leftW - 20, Height: 36}, walk.TextLeft|walk.TextTop|walk.TextWordbreak)
				ny += 40
			}
			v.button(c, "runtime.install", applang.T("Открыть страницу WebView2 (Microsoft)…", "Open the WebView2 page (Microsoft)…"), "ghost", leftX, ny, 360, 36, true)
		}
		v.rightList(c, rightX, top, rightW, applang.T("ЧТО ПРОВЕРЯЕТСЯ", "WHAT IS CHECKED"), applang.T("16 ПРОВЕРОК", "16 CHECKS"), fbDiagItems,
			applang.T("16 диагностических проверок · отчёт остаётся на этом компьютере",
				"16 diagnostic checks · the report stays on this computer"))
		return
	}
	if v.quickState == 1 {
		v.kicker(c, applang.T("ИДЁТ ПРОВЕРКА", "CHECK IN PROGRESS"), leftX, top)
		v.text(c, "h2", "ink", applang.T("Проверяем компьютер", "Checking your computer"), walk.Rectangle{X: leftX, Y: top + 24, Width: leftW, Height: 34}, walk.TextLeft|walk.TextVCenter|walk.TextSingleLine)
		v.text(c, "stat", "ink", fmt.Sprintf(applang.T("%d из %d", "%d of %d"), v.quickProgress, v.quickTotal), walk.Rectangle{X: x0, Y: top + 22, Width: x1 - x0, Height: 32}, walk.TextRight|walk.TextVCenter|walk.TextSingleLine)
		v.text(c, "mono", "dim", applang.T("ПРОВЕРОК", "CHECKS"), walk.Rectangle{X: x0, Y: top + 52, Width: x1 - x0, Height: 16}, walk.TextRight|walk.TextVCenter|walk.TextSingleLine)
		barW := x1 - x0
		if barW > 760 {
			barW = 760
		}
		v.progress(c, x0, top+76, barW, 10, v.quickProgress, v.quickTotal)
		stage := applang.T("Подготовка", "Preparing")
		if v.quickStage != "" {
			stage = applang.T("Сейчас: ", "Now: ") + v.quickStage + applang.T(" · готово ", " · done ") +
				fmt.Sprintf(applang.T("%d из %d", "%d of %d"), v.quickProgress, v.quickTotal)
		}
		v.text(c, "body", "muted", stage, walk.Rectangle{X: x0, Y: top + 94, Width: barW, Height: 20}, walk.TextLeft|walk.TextVCenter|walk.TextSingleLine)
		v.text(c, "mono", "dim", applang.T("ТОЛЬКО ЧТЕНИЕ", "READ-ONLY"), walk.Rectangle{X: x0, Y: top + 94, Width: barW, Height: 20}, walk.TextRight|walk.TextVCenter|walk.TextSingleLine)
		v.button(c, "quick.cancel", applang.T("Отменить проверку", "Cancel check"), "ghost", x0, top+130, 180, 40, true)
		v.text(c, "small", "dim", applang.T("Проверка не меняет настройки и не отправляет данные. Если закрыть окно, она остановится.",
			"The check doesn’t change settings or send data. If you close the window, it stops."), walk.Rectangle{X: x0, Y: top + 186, Width: barW, Height: 20}, walk.TextLeft|walk.TextVCenter|walk.TextSingleLine)
		return
	}
	// Result.
	v.kicker(c, applang.T("ПРОВЕРКА ЗАВЕРШЕНА", "CHECK COMPLETE"), leftX, top)
	v.text(c, "h2", "ink", applang.T("Отчёт готов", "Report ready"), walk.Rectangle{X: leftX, Y: top + 24, Width: leftW, Height: 32}, walk.TextLeft|walk.TextVCenter|walk.TextSingleLine)
	lead := applang.T("Данные получены по всем проверкам. В отчёте — находки, ограничения и рекомендации.",
		"Data was collected for every check. The report lists findings, limitations and recommendations.")
	if v.quickErrs == 1 {
		lead = applang.T("Данные получены не полностью: одна проверка не дала данных. Ограничения указаны в отчёте.",
			"Data is incomplete: one check returned no data. Limitations are listed in the report.")
	} else if v.quickErrs > 1 {
		lead = fmt.Sprintf(applang.T("Данные получены не полностью: %d проверки не дали данных. Ограничения указаны в отчёте.",
			"Data is incomplete: %d checks returned no data. Limitations are listed in the report."), v.quickErrs)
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
	labels := []string{applang.T("успешно", "success"), applang.T("ошибка сбора", "collection error"), applang.T("пропущено", "skipped")}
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
	v.text(c, "mono", "dim", applang.T("ОТЧЁТ СОХРАНЁН НА ЭТОМ КОМПЬЮТЕРЕ", "REPORT SAVED ON THIS COMPUTER"), walk.Rectangle{X: leftX, Y: sy + 76, Width: stW, Height: 14}, walk.TextLeft|walk.TextVCenter|walk.TextSingleLine)
	v.text(c, "mono", "muted", filepath.Base(v.quickPath), walk.Rectangle{X: leftX, Y: sy + 91, Width: stW, Height: 18}, walk.TextLeft|walk.TextVCenter|walk.TextSingleLine|walk.TextEndEllipsis)
	by := sy + 120
	v.button(c, "quick.open", applang.T("Открыть отчёт  →", "Open report  →"), "primary", leftX, by, 160, 42, true)
	v.button(c, "quick.save", applang.T("Сохранить в…", "Save as…"), "secondary", leftX+168, by, 130, 42, true)
	v.button(c, "quick.again", applang.T("Повторить", "Repeat"), "ghost", leftX+306, by, 90, 42, true)
	v.button(c, "quick.cooling", applang.T("Проверить охлаждение…", "Check cooling…"), "ghost", leftX+404, by, 185, 42, true)
	if v.quickPath != "" {
		v.text(c, "small", "dim", applang.T("Диагностика — не антивирус: она не удаляет программы и не ставит диагноз «заражено».",
			"Diagnostics is not antivirus: it doesn’t remove programs or diagnose “infected”."), walk.Rectangle{X: leftX, Y: by + 56, Width: leftW, Height: 18}, walk.TextLeft|walk.TextVCenter|walk.TextSingleLine)
		v.button(c, "quick.windowssecurity", applang.T("Открыть «Безопасность Windows»  →", "Open Windows Security  →"), "ghost", leftX-10, by+78, 285, 32, true)
	}
	// 1.8.0: compact battery line (only when the report has a battery) and
	// "second opinion" actions. Everything below the main buttons stays above
	// the footer even at the minimum window height (680 px).
	aiY := by + 116
	if v.quickBatteryLine != "" {
		v.text(c, "small", "ink", v.quickBatteryLine, walk.Rectangle{X: leftX, Y: aiY, Width: leftW, Height: 54}, walk.TextLeft|walk.TextTop|walk.TextWordbreak)
		aiY += 60
	}
	if v.quickAISummary != "" {
		v.button(c, "quick.aicopy", applang.T("Скопировать сводку для ИИ", "Copy the summary for AI"), "secondary", leftX, aiY, 226, 34, true)
		v.button(c, "quick.aigoogle", applang.T("Открыть ИИ-режим Google", "Open Google AI Mode"), "ghost", leftX+234, aiY, 220, 34, true)
		hint := v.quickAIStatus
		if hint == "" {
			hint = applang.T("Diagnorium ничего не отправляет автоматически. Проверьте текст перед отправкой; Google — внешний сервис.",
				"Diagnorium never sends anything automatically. Review the text before sending it; Google is an external service.")
		}
		v.text(c, "small", "muted", hint, walk.Rectangle{X: leftX, Y: aiY + 42, Width: leftW, Height: 34}, walk.TextLeft|walk.TextTop|walk.TextWordbreak)
	}
	v.rightList(c, rightX, top, rightW, applang.T("В ОТЧЁТЕ", "IN THE REPORT"), "HTML", []rightItem{
		{"01", applang.T("Находки и ограничения", "Findings and limitations"),
			applang.T("что найдено и каким проверкам доверять", "what was found and which checks to trust")},
		{"02", applang.T("Что делать в первую очередь", "What to do first"),
			applang.T("рекомендации без лишних подробностей", "recommendations without unnecessary detail")},
		{"03", applang.T("Паспорт устройства", "Device profile"),
			applang.T("ОС, память, диск, права, версия правил", "OS, memory, disk, privileges, rules version")},
	}, applang.T("Diagnorium — диагностика, а не антивирус. Он не удаляет программы и не ставит диагноз «заражено».",
		"Diagnorium is diagnostics, not antivirus. It doesn’t remove programs or diagnose “infected”."))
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
		v.kicker(c, applang.T("ОТДЕЛЬНАЯ ПРОВЕРКА · 4 МОДУЛЯ", "SEPARATE CHECK · 4 MODULES"), leftX, top)
		v.text(c, "title", "ink", applang.T("Службы, драйверы и подключения", "Services, drivers and connections"), walk.Rectangle{X: leftX, Y: top + 24, Width: leftW, Height: 90}, walk.TextLeft|walk.TextTop|walk.TextWordbreak)
		v.text(c, "lead", "text", applang.T("Отдельная проверка служб, драйверов, сертификатов и подключений. Это не тест скорости интернета — он кнопкой «Проверить интернет» на главной. Факты для проверки, без диагноза «заражено» и без изменений системы.",
			"A separate check of services, drivers, certificates and connections. It is not an internet speed test — use “Test internet” on the home screen. Facts to review, with no “infected” verdict and no system changes."), walk.Rectangle{X: leftX, Y: top + 112, Width: leftW - 20, Height: 56}, walk.TextLeft|walk.TextTop|walk.TextWordbreak)
		v.text(c, "small", "dim", applang.T("Это не антивирус: подписи файлов, антивирус и брандмауэр не проверяются. Отчёт содержит пути и IP-адреса — не публикуйте его без необходимости.",
			"This is not antivirus: file signatures, antivirus and firewall are not checked. The report contains paths and IP addresses — don’t publish it unnecessarily."), walk.Rectangle{X: leftX, Y: top + 170, Width: leftW - 20, Height: 42}, walk.TextLeft|walk.TextTop|walk.TextWordbreak)
		by := top + 218
		v.button(c, "sec.start", applang.T("Проверить службы и подключения  →", "Check services and connections  →"), "primary", leftX, by, 340, 44, true)
		if v.secErr != "" {
			v.text(c, "small", "red", v.secErr, walk.Rectangle{X: leftX, Y: by + 54, Width: leftW - 20, Height: 38}, walk.TextLeft|walk.TextTop|walk.TextWordbreak)
		}
		v.rightList(c, rightX, top, rightW, applang.T("ЧТО ПРОВЕРЯЕТСЯ", "WHAT IS CHECKED"), applang.T("4 МОДУЛЯ", "4 MODULES"), fbSecItems,
			applang.T("Отдельный отчёт · в него входят только эти четыре модуля",
				"Separate report · only these four modules are included"))
		return
	}
	if busy {
		v.kicker(c, applang.T("ИДЁТ ПРОВЕРКА", "CHECK IN PROGRESS"), leftX, top)
		v.text(c, "h2", "ink", applang.T("Проверяем службы, драйверы и подключения", "Checking services, drivers and connections"), walk.Rectangle{X: leftX, Y: top + 24, Width: leftW, Height: 62}, walk.TextLeft|walk.TextTop|walk.TextWordbreak)
		v.text(c, "stat", "ink", fmt.Sprintf(applang.T("%d из %d", "%d of %d"), v.secProgress, v.secTotal), walk.Rectangle{X: x0, Y: top + 22, Width: x1 - x0, Height: 32}, walk.TextRight|walk.TextVCenter|walk.TextSingleLine)
		v.text(c, "mono", "dim", applang.T("МОДУЛЕЙ", "MODULES"), walk.Rectangle{X: x0, Y: top + 52, Width: x1 - x0, Height: 16}, walk.TextRight|walk.TextVCenter|walk.TextSingleLine)
		barW := x1 - x0
		if barW > 760 {
			barW = 760
		}
		v.progress(c, x0, top+100, barW, 10, v.secProgress, v.secTotal)
		v.text(c, "body", "muted", applang.T("Проверяем…", "Checking…"), walk.Rectangle{X: x0, Y: top + 118, Width: barW, Height: 20}, walk.TextLeft|walk.TextVCenter|walk.TextSingleLine)
		v.button(c, "sec.cancel", applang.T("Отменить проверку", "Cancel check"), "ghost", x0, top+154, 180, 40, true)
		v.text(c, "small", "dim", applang.T("Можно продолжать пользоваться компьютером. Если закрыть окно, проверка остановится.",
			"You can keep using the computer. If you close the window, the check stops."), walk.Rectangle{X: x0, Y: top + 210, Width: barW, Height: 20}, walk.TextLeft|walk.TextVCenter|walk.TextSingleLine)
		return
	}
	v.kicker(c, applang.T("ПРОВЕРКА ЗАВЕРШЕНА", "CHECK COMPLETE"), leftX, top)
	v.text(c, "h2", "ink", applang.T("Отчёт о службах и подключениях готов", "The services and connections report is ready"), walk.Rectangle{X: leftX, Y: top + 24, Width: leftW, Height: 34}, walk.TextLeft|walk.TextVCenter|walk.TextSingleLine)
	summary := fmt.Sprintf(applang.T("Данные получены по всем %d разделам. Отчёт сохранён на компьютере.",
		"Data was collected for all %d sections. The report is saved on this computer."), v.secSum)
	if v.secErrs > 0 {
		summary = fmt.Sprintf(applang.T("Данные получены не по всем разделам: успешно %d из %d, с ошибками %d. Отчёт сохранён на компьютере.",
			"Data was not collected for every section: %d of %d succeeded, %d failed. The report is saved on this computer."), v.secOK, v.secSum, v.secErrs)
	}
	v.text(c, "lead", "text", summary, walk.Rectangle{X: leftX, Y: top + 64, Width: leftW, Height: 44}, walk.TextLeft|walk.TextTop|walk.TextWordbreak)
	v.text(c, "mono", "dim", applang.T("ОТЧЁТ СОХРАНЁН НА ЭТОМ КОМПЬЮТЕРЕ", "REPORT SAVED ON THIS COMPUTER"), walk.Rectangle{X: leftX, Y: top + 116, Width: leftW, Height: 14}, walk.TextLeft|walk.TextVCenter|walk.TextSingleLine)
	v.text(c, "mono", "muted", filepath.Base(v.secPath), walk.Rectangle{X: leftX, Y: top + 131, Width: leftW, Height: 18}, walk.TextLeft|walk.TextVCenter|walk.TextSingleLine|walk.TextEndEllipsis)
	by := top + 164
	v.button(c, "sec.open", applang.T("Открыть отчёт  →", "Open report  →"), "primary", leftX, by, 160, 42, true)
	v.button(c, "sec.save", applang.T("Сохранить в…", "Save as…"), "secondary", leftX+168, by, 130, 42, true)
	v.button(c, "sec.again", applang.T("Повторить", "Repeat"), "ghost", leftX+306, by, 90, 42, true)
	v.text(c, "small", "dim", applang.T("Это факты для проверки, а не диагноз. Не удаляйте и не отключайте объекты вслепую: сначала проверьте объект и его подпись. Антивирусная проверка в Diagnorium не входит.",
		"These are facts to review, not a diagnosis. Don’t delete or disable items blindly: check the item and its signature first. Diagnorium does not include an antivirus scan."), walk.Rectangle{X: leftX, Y: by + 58, Width: leftW, Height: 44}, walk.TextLeft|walk.TextTop|walk.TextWordbreak)
}

func (v *fbView) drawUseful(c *walk.Canvas, x0, x1, top, footerY int) {
	v.kicker(c, applang.T("ДОПОЛНИТЕЛЬНО", "MORE"), x0, top)
	v.text(c, "h2", "ink", applang.T("Ещё", "More"), walk.Rectangle{X: x0, Y: top + 24, Width: 700, Height: 34}, walk.TextLeft|walk.TextVCenter|walk.TextSingleLine)
	v.text(c, "body", "muted", applang.T("Поймать торможение, проверка сети, исходный код и обратная связь.", "Capture a slowdown, internet check, source code and feedback."), walk.Rectangle{X: x0, Y: top + 62, Width: x1 - x0 - 10, Height: 24}, walk.TextLeft|walk.TextVCenter|walk.TextSingleLine)
	y := top + 108
	v.text(c, "bold", "ink", applang.T("Запись эпизода и проверка сети", "Episode recording and internet check"), walk.Rectangle{X: x0, Y: y, Width: 500, Height: 20}, walk.TextLeft|walk.TextVCenter|walk.TextSingleLine)
	by := y + 26
	v.button(c, "watch.start", applang.T("Поймать торможение: запись эпизода", "Capture a slowdown: record an episode"), "primary", x0, by, 240, 40, true)
	v.button(c, "netcheck.start", applang.T("Проверить интернет", "Test internet"), "secondary", x0+252, by, 220, 40, true)
	v.text(c, "small", "dim", applang.T("Поймать торможение — эпизод замедления ±60 с. Сетевой тест — только по кнопке, до ~40 МБ трафика.",
		"Capture a slowdown records a ±60 s slowdown episode. The network test runs only on click, up to ~40 MB of traffic."), walk.Rectangle{X: x0, Y: by + 46, Width: x1 - x0, Height: 18}, walk.TextLeft|walk.TextVCenter|walk.TextSingleLine)

	y2 := y + 100
	v.text(c, "bold", "ink", applang.T("Открытый код и проверка", "Open source and verification"), walk.Rectangle{X: x0, Y: y2, Width: 400, Height: 20}, walk.TextLeft|walk.TextVCenter|walk.TextSingleLine)
	v.button(c, "link.repo", applang.T("Открыть исходный код и инструкцию по проверке", "Open the source code and verification guide"), "primary", x1-340, y2-8, 340, 40, true)
	v.text(c, "small", "muted", applang.T("Исходный код, сайт и проверки — в публичном репозитории martiyanov/diagnorium-go (Apache-2.0): можно собрать и проверить самостоятельно. Сборка не подписана, поэтому SmartScreen предупреждает; проходить через предупреждение не обязательно — если не доверяете, проверьте исходники и SHA-256 или соберите из репозитория.",
		"Source code, website and checks are in the public martiyanov/diagnorium-go repository (Apache-2.0): you can build and verify them yourself. The build is unsigned, so SmartScreen warns; you don’t have to pass the warning — if you don’t trust it, review the sources and SHA-256 or build from the repository."), walk.Rectangle{X: x0, Y: y2 + 22, Width: x1 - x0 - 360, Height: 92}, walk.TextLeft|walk.TextTop|walk.TextWordbreak)
	v.button(c, "link.feedback", applang.T("Оставить отзыв", "Send feedback"), "secondary", x1-190, y2+114, 190, 28, true)

	y3 := y2 + 160
	v.fill(c, "line", walk.Rectangle{X: x0, Y: y3 - 10, Width: x1 - x0, Height: 1})
	v.text(c, "bold", "ink", applang.T("О программе", "About Diagnorium"), walk.Rectangle{X: x0, Y: y3, Width: 400, Height: 20}, walk.TextLeft|walk.TextVCenter|walk.TextSingleLine)
	v.text(c, "small", "muted", applang.T("Версия ", "Version ")+appVersion+applang.T(" · Windows 10/11 x64", " · Windows 10/11 x64"), walk.Rectangle{X: x0, Y: y3 + 22, Width: 400, Height: 18}, walk.TextLeft|walk.TextVCenter|walk.TextSingleLine)
	v.button(c, "update.check", applang.T("Проверить обновления", "Check for updates"), "secondary", x1-260, y3-8, 260, 36, !v.updateBusy)
	v.text(c, "small", "muted", applang.T("Программа подключится к официальному сайту. Диагностические данные не отправляются.", "The app will connect to the official website. Diagnostic data is not sent."), walk.Rectangle{X: x0, Y: y3 + 48, Width: x1 - x0, Height: 18}, walk.TextLeft|walk.TextVCenter|walk.TextSingleLine)
	if st := v.updateStatusText(); st != "" {
		v.text(c, "body", "ink", st, walk.Rectangle{X: x0, Y: y3 + 70, Width: x1 - x0, Height: 40}, walk.TextLeft|walk.TextTop|walk.TextWordbreak)
	}
	if v.updateActions && !v.updateBusy {
		ay := y3 + 112
		v.button(c, "update.download", applang.T("Перейти к скачиванию", "Go to download"), "primary", x0, ay, 220, 36, true)
		v.button(c, "update.notes", applang.T("Что нового", "What’s new"), "ghost", x0+232, ay, 150, 36, true)
		v.button(c, "update.later", applang.T("Не сейчас", "Not now"), "ghost", x0+394, ay, 130, 36, true)
	}
}

func (v *fbView) updateStatusText() string {
	switch v.updateState {
	case "checking":
		return applang.T("Проверяем наличие новой версии…", "Checking for a new version…")
	case "available":
		s := applang.T("Доступна версия ", "Version ") + v.updateLatest + applang.T(". Установленная версия: ", ". Installed version: ") + v.updateInstalled + "."
		if v.updateDate != "" {
			s += " · " + v.updateDate
		}
		return s
	case "revoked", "withdrawn":
		return applang.T("Эта версия отозвана. Рекомендуем ознакомиться с информацией на сайте.", "This version has been withdrawn. Please check the website for details.")
	case "up_to_date":
		return applang.T("У вас последняя версия Diagnorium.", "You have the latest version of Diagnorium.")
	case "unsupported":
		return applang.T("Эта версия не поддерживается вашей версией Windows. Подробности на сайте.", "This version is not supported by your Windows version. See the website for details.")
	case "offline":
		return applang.T("Не удалось подключиться к сайту. Попробуйте позже.", "Could not connect to the website. Try again later.")
	case "error":
		return applang.T("Не удалось получить сведения об обновлении.", "Could not get update information.")
	}
	return ""
}

func (v *fbView) startUpdateCheck() {
	v.mu.Lock()
	if v.closed || v.updateBusy {
		v.mu.Unlock()
		return
	}
	v.updateBusy = true
	v.mu.Unlock()
	v.updateState = "checking"
	v.updateActions = false
	_ = v.Invalidate()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		r := checkForUpdate(ctx)
		v.mw.Synchronize(func() {
			v.mu.Lock()
			wasClosed := v.closed
			v.updateBusy = false
			v.mu.Unlock()
			if wasClosed {
				return
			}
			v.updateState = r.State
			v.updateInstalled = r.InstalledVersion
			v.updateLatest = r.LatestVersion
			v.updateDate = r.ReleaseDate
			v.updateActions = r.State == "available" || r.State == "revoked" || r.State == "withdrawn" || r.State == "unsupported"
			_ = v.Invalidate()
		})
	}()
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
	case "home.watchmark":
		if err := requestWatchMark(); err != nil {
			logNativeError("watch mark", err)
			walk.MsgBox(v.mw, applang.T("Diagnorium Поймать торможение", "Diagnorium Capture a slowdown"),
				applang.T("Не удалось поставить отметку. Проверьте, что наблюдение запущено, и попробуйте ещё раз.",
					"Could not place the mark. Make sure Watch is running and try again."), walk.MsgBoxIconWarning)
		}
	case "home.watch":
		if err := startWatchFromGUI(); err != nil {
			logNativeError("start watch", err)
			walk.MsgBox(v.mw, applang.T("Diagnorium Поймать торможение", "Diagnorium Capture a slowdown"),
				applang.T("Не удалось запустить запись. Закройте лишние окна и попробуйте ещё раз.",
					"Could not start recording. Close extra windows and try again."), walk.MsgBoxIconWarning)
		}
	case "home.netcheck":
		if err := startNetcheckFromGUI(); err != nil {
			logNativeError("start network check", err)
			walk.MsgBox(v.mw, applang.T("Diagnorium — проверка сети", "Diagnorium — internet check"),
				applang.T("Не удалось запустить проверку сети. Попробуйте ещё раз.",
					"Could not start the internet check. Try again."), walk.MsgBoxIconWarning)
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
				logNativeError("open Microsoft page", err)
				v.runtimeMsg = applang.T("Не удалось открыть страницу Microsoft. Встроенный интерфейс продолжает работать.",
					"Could not open the Microsoft page. The built-in interface keeps working.")
			} else {
				v.runtimeMsg = applang.T("Открыта официальная страница Microsoft. Скачайте и установите WebView2 Runtime, затем закройте и откройте Diagnorium снова. Встроенный интерфейс продолжает работать.",
					"The official Microsoft page is open. Download and install WebView2 Runtime, then close and reopen Diagnorium. The built-in interface keeps working.")
			}
		}
	case "link.winsec":
		if err := openWindowsSecurityURI(); err != nil {
			logNativeError("open Windows Security", err)
			walk.MsgBox(v.mw, "Diagnorium", applang.T("Не удалось открыть Безопасность Windows. Откройте её через «Пуск» → «Безопасность Windows».",
				"Could not open Windows Security. Open it from Start → Windows Security."), walk.MsgBoxIconWarning)
		}
	case "link.kvrt", "link.drweb", "link.safety", "link.eset", "link.rudesktop", "link.litemanager", "link.getscreen", "link.rustdesk", "link.repo", "link.feedback":
		if target, ok := externalURL(strings.TrimPrefix(id, "link.")); ok {
			if err := openPath(target); err != nil {
				logNativeError("open external page", err)
				walk.MsgBox(v.mw, "Diagnorium", applang.T("Не удалось открыть страницу. Проверьте подключение к интернету и браузер по умолчанию.",
					"Could not open the page. Check your internet connection and default browser."), walk.MsgBoxIconWarning)
			}
		}
	case "update.check":
		v.startUpdateCheck()
	case "update.download":
		if err := openPath(updateDownloadURL()); err != nil {
			logNativeError("open update download", err)
			walk.MsgBox(v.mw, "Diagnorium", applang.T("Не удалось открыть страницу. Проверьте подключение к интернету и браузер по умолчанию.",
				"Could not open the page. Check your internet connection and default browser."), walk.MsgBoxIconWarning)
		}
	case "update.notes":
		if err := openPath(updateReleaseNotesURL(v.updateLatest)); err != nil {
			logNativeError("open update notes", err)
			walk.MsgBox(v.mw, "Diagnorium", applang.T("Не удалось открыть страницу. Проверьте подключение к интернету и браузер по умолчанию.",
				"Could not open the page. Check your internet connection and default browser."), walk.MsgBoxIconWarning)
		}
	case "update.later":
		v.updateState = ""
		v.updateActions = false
		v.updateLatest = ""
		v.updateDate = ""
	case "watch.start":
		if err := startWatchFromGUI(); err != nil {
			logNativeError("start watch", err)
			walk.MsgBox(v.mw, applang.T("Diagnorium Поймать торможение", "Diagnorium Capture a slowdown"),
				applang.T("Не удалось запустить запись. Закройте лишние окна и попробуйте ещё раз.",
					"Could not start recording. Close extra windows and try again."), walk.MsgBoxIconWarning)
		}
	case "netcheck.start":
		if err := startNetcheckFromGUI(); err != nil {
			logNativeError("start network check", err)
			walk.MsgBox(v.mw, applang.T("Diagnorium — проверка сети", "Diagnorium — internet check"),
				applang.T("Не удалось запустить проверку сети. Попробуйте ещё раз.",
					"Could not start the internet check. Try again."), walk.MsgBoxIconWarning)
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
	case "quick.cooling":
		v.checkCoolingNative()
	case "quick.windowssecurity":
		if err := openWindowsSecurityURI(); err != nil {
			logNativeError("open Windows Security", err)
			walk.MsgBox(v.mw, "Diagnorium", applang.T("Не удалось открыть Безопасность Windows. Откройте её через «Пуск» → «Безопасность Windows».",
				"Could not open Windows Security. Open it from Start → Windows Security."), walk.MsgBoxIconWarning)
		}
	case "quick.aicopy":
		if v.quickAISummary == "" {
			break
		}
		if err := clipboardSetText(v.quickAISummary); err != nil {
			logNativeError("copy AI summary", err)
			v.quickAIStatus = applang.T("Не удалось скопировать сводку в буфер обмена. Попробуйте ещё раз.",
				"Could not copy the summary to the clipboard. Try again.")
		} else {
			v.quickAIStatus = applang.T("Сводка для ИИ скопирована. Вставьте её в ИИ-режим Google и проверьте текст перед отправкой.",
				"The summary for AI is copied. Paste it into Google AI Mode and review the text before sending.")
		}
	case "quick.aigoogle":
		if target, ok := externalURL("google-ai"); ok {
			if err := openPath(target); err != nil {
				logNativeError("open Google AI Mode", err)
				v.quickAIStatus = applang.T("Не удалось открыть страницу. Проверьте подключение к интернету и браузер по умолчанию.",
					"Could not open the page. Check your internet connection and default browser.")
			} else {
				v.quickAIStatus = applang.T("Открыт ИИ-режим Google. Diagnorium ничего не отправляет автоматически.",
					"Google AI Mode is open. Diagnorium does not send anything automatically.")
			}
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

// checkCoolingNative imports a local HWiNFO CSV and runs the shared passive
// thermal analyser. No load test, driver install or privilege elevation.
func (v *fbView) checkCoolingNative() {
	intro := applang.T(
		"Для расширенной проверки температур понадобится отдельная программа HWiNFO. Diagnorium не устанавливает, не скачивает и не запускает её.\n\n"+
			"1. Скачайте HWiNFO с официального сайта и запустите её.\n"+
			"2. Выберите режим датчиков (Sensors-only) и включите запись в CSV-файл.\n"+
			"3. Запишите ~20–60 с покоя, затем обычную нагрузку 1–2 минуты и ~30–60 с остывания.\n"+
			"4. Остановите запись и выберите этот CSV-файл здесь.\n\n"+
			"Поддерживается только CSV-лог датчиков HWiNFO (не AIDA64, не HTML/JSON и не произвольный CSV). Файл обрабатывается локально и никуда не отправляется.\n\n"+
			"«Да» — открыть инструкцию «Как получить CSV», «Нет» — выбрать CSV-лог, «Отмена» — закрыть.",
		"For the extended temperature check you will need the separate HWiNFO program. Diagnorium does not install, download or run it.\n\n"+
			"1. Download HWiNFO from the official website and run it.\n"+
			"2. Choose Sensors-only mode and start logging to a CSV file.\n"+
			"3. Log ~20–60 s at idle, then your usual load for 1–2 minutes and ~30–60 s of cooldown.\n"+
			"4. Stop logging and choose that CSV file here.\n\n"+
			"Only an HWiNFO sensor CSV log is supported (not an AIDA64 report, HTML/JSON or an arbitrary CSV). The file is processed locally and is not sent anywhere.\n\n"+
			"“Yes” opens the “How to get a CSV” guide, “No” opens the CSV picker, “Cancel” closes this dialog.")
	title := applang.T("Diagnorium — проверка охлаждения", "Diagnorium — cooling check")
	switch walk.MsgBox(v.mw, title, intro, walk.MsgBoxYesNoCancel|walk.MsgBoxIconInformation|walk.MsgBoxDefButton2) {
	case win.IDYES:
		if err := openPath(coolingGuideURL()); err != nil {
			logNativeError("open cooling guide", err)
			walk.MsgBox(v.mw, title, applang.T("Не удалось открыть страницу. Проверьте подключение к интернету и браузер по умолчанию.",
				"Could not open the page. Check your internet connection and default browser."), walk.MsgBoxIconWarning)
		}
		return
	case win.IDNO:
		// continue to the CSV picker
	default:
		return
	}
	dlg := &walk.FileDialog{
		Title:       applang.T("Выберите CSV-лог датчиков HWiNFO", "Choose an HWiNFO sensor CSV log"),
		Filter:      applang.T("CSV-лог HWiNFO (*.csv)|*.csv|Все файлы (*.*)|*.*", "HWiNFO sensor CSV log (*.csv)|*.csv|All files (*.*)|*.*"),
		FilterIndex: 1,
		Flags:       win.OFN_FILEMUSTEXIST | win.OFN_PATHMUSTEXIST,
	}
	if dir, err := downloadsDir(); err == nil {
		dlg.InitialDirPath = dir
	}
	accepted, err := dlg.ShowOpen(v.mw)
	if err != nil {
		logNativeError("open CSV file dialog", err)
		walk.MsgBox(v.mw, applang.T("Diagnorium — охлаждение", "Diagnorium — cooling"),
			applang.T("Не удалось открыть окно выбора файла. Попробуйте ещё раз.",
				"Could not open the file dialog. Try again."), walk.MsgBoxIconWarning)
		return
	}
	if !accepted || strings.TrimSpace(dlg.FilePath) == "" {
		return
	}
	data, err := os.ReadFile(dlg.FilePath)
	if err != nil {
		logNativeError("read HWiNFO CSV", err)
		walk.MsgBox(v.mw, applang.T("Diagnorium — охлаждение", "Diagnorium — cooling"),
			applang.T("Не удалось прочитать CSV-файл. Проверьте, что файл доступен, и выберите его снова.",
				"Could not read the CSV file. Make sure the file is accessible and choose it again."), walk.MsgBoxIconWarning)
		return
	}
	profile, err := thermal.ParseHWiNFO(data, "cpu", 100)
	if err != nil {
		walk.MsgBox(v.mw, title, coolingParseMessage(err), walk.MsgBoxIconWarning)
		return
	}
	analysis := thermal.Analyze(profile)
	outPath, err := saveReportHTMLPrefix(thermal.RenderHTML(profile, analysis), "diagnorium-thermal-")
	if err != nil {
		logNativeError("save thermal report", err)
		walk.MsgBox(v.mw, applang.T("Diagnorium — охлаждение", "Diagnorium — cooling"),
			applang.T("Не удалось сохранить тепловой отчёт. Проверьте свободное место и доступ к папке.",
				"Could not save the thermal report. Check free space and folder access."), walk.MsgBoxIconWarning)
		return
	}
	if err := openPath(outPath); err != nil {
		logNativeError("open thermal report", err)
		walk.MsgBox(v.mw, applang.T("Diagnorium — охлаждение", "Diagnorium — cooling"),
			applang.T("Не удалось открыть отчёт. Попробуйте ещё раз.",
				"Could not open the report. Try again."), walk.MsgBoxIconWarning)
		return
	}
	walk.MsgBox(v.mw, title,
		applang.T("Тепловой отчёт открыт: ", "Thermal report opened: ")+filepath.Base(outPath)+
			applang.T("\nCSV обработан локально и никуда не отправлялся.", "\nThe CSV was processed locally and was not sent anywhere."),
		walk.MsgBoxIconInformation)
}

func (v *fbView) openReport(path string) {
	if path == "" {
		return
	}
	if err := openPath(path); err != nil {
		logNativeError("open report", err)
		walk.MsgBox(v.mw, "Diagnorium", applang.T("Не удалось открыть отчёт. Попробуйте ещё раз.",
			"Could not open the report. Try again."), walk.MsgBoxIconWarning)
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
		logNativeError("save report as", err)
		walk.MsgBox(v.mw, "Diagnorium", applang.T("Не удалось сохранить отчёт. Проверьте свободное место и доступ к папке.",
			"Could not save the report. Check free space and folder access."), walk.MsgBoxIconWarning)
		return
	}
	if dst != "" {
		walk.MsgBox(v.mw, "Diagnorium", applang.T("Отчёт сохранён:\n", "Report saved:\n")+dst, walk.MsgBoxIconInformation)
	}
}

func (v *fbView) openFolder(path string) {
	if path == "" {
		return
	}
	if err := openPath(filepath.Dir(path)); err != nil {
		logNativeError("open report folder", err)
		walk.MsgBox(v.mw, "Diagnorium", applang.T("Не удалось открыть папку. Откройте её вручную в Проводнике.",
			"Could not open the folder. Open it manually in File Explorer."), walk.MsgBoxIconWarning)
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
	v.quickBatteryLine = ""
	v.quickAISummary = ""
	v.quickAIStatus = ""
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
		batteryLine := ""
		aiSummary := ""
		if err == nil {
			_, path, writeErr = writeReport(report)
			batteryLine = concisehtml.BatteryLine(report)
			aiSummary = concisehtml.AISummary(report)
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
				v.quickErr = applang.T("Проверка отменена. Можно запустить её заново.", "The check was cancelled. You can start it again.")
			case err != nil:
				logNativeError("quick scan", err)
				v.quickErr = applang.T("Не удалось выполнить проверку. Попробуйте ещё раз.",
					"Could not run the check. Try again.")
			case writeErr != nil:
				logNativeError("save quick report", writeErr)
				v.quickErr = applang.T("Не удалось сохранить отчёт. Проверьте, доступна ли папка для записи, и попробуйте ещё раз.",
					"Could not save the report. Check that the folder is writable, then try again.")
			default:
				ok, errorsN, total := summarize(report)
				v.quickState = 2
				v.quickOK, v.quickErrs, v.quickSum = ok, errorsN, total
				v.quickPath = path
				v.quickBatteryLine = batteryLine
				v.quickAISummary = aiSummary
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
				v.secErr = applang.T("Проверка отменена. Можно запустить её заново.", "The check was cancelled. You can start it again.")
			case err != nil:
				if errors.Is(err, context.DeadlineExceeded) {
					v.secErr = applang.T("Проверка не уложилась в отведённое время. Попробуйте ещё раз.",
						"The check did not finish in time. Try again.")
				} else {
					logNativeError("extended scan", err)
					v.secErr = applang.T("Не удалось выполнить проверку. Попробуйте ещё раз.",
						"Could not run the check. Try again.")
				}
			case writeErr != nil:
				logNativeError("save extended report", writeErr)
				v.secErr = applang.T("Не удалось сохранить отчёт. Проверьте, доступна ли папка для записи, и попробуйте ещё раз.",
					"Could not save the report. Check that the folder is writable, then try again.")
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
		logNativeError("open simplified window", err)
		messageBox(applang.T("Не удалось открыть упрощённое окно Diagnorium.", "Could not open the simplified Diagnorium window."), "Diagnorium")
		return 1
	}
	if err := mw.SetTitle(mainWindowTitle()); err != nil {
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
		logNativeError("create simplified interface", err)
		messageBox(applang.T("Не удалось создать интерфейс Diagnorium.", "Could not create the Diagnorium interface."), "Diagnorium")
		return 1
	}
	v.scale = scale
	v.runtimeMissing = os.Getenv("DIAGNORIUM_RUNTIME_MISSING") == "1" && os.Getenv("DIAGNORIUM_NO_RUNTIME_INSTALL") != "1"
	_ = v.Accessibility().SetRole(walk.AccRoleClient)
	_ = v.Accessibility().SetDescription(applang.T("Диагностика Windows. Кнопки и вкладки выбираются Tab и стрелками, Enter — открыть.",
		"Windows diagnostics. Use Tab and arrow keys to select buttons and tabs, Enter to open."))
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
