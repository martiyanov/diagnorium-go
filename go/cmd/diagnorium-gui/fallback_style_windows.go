//go:build windows

// Palette shared by the native Walk fallback. The fallback itself is painted
// on a single custom canvas in fallback_windows.go; these are the same paper /
// ink / lime tokens as the HTML interface.
package main

import (
	"os"
	"unsafe"

	"github.com/lxn/walk"
	"github.com/lxn/win"
)

var (
	fbPaper      = walk.RGB(247, 244, 234)
	fbCard       = walk.RGB(255, 253, 246)
	fbInk        = walk.RGB(32, 33, 30)
	fbText       = walk.RGB(42, 43, 38)
	fbMuted      = walk.RGB(100, 104, 92)
	fbDim        = walk.RGB(122, 126, 112)
	fbLine       = walk.RGB(216, 211, 193)
	fbLime       = walk.RGB(216, 244, 91)
	fbLimeHover  = walk.RGB(203, 230, 87)
	fbLimePress  = walk.RGB(189, 214, 80)
	fbDisabled   = walk.RGB(232, 228, 214)
	fbRed        = walk.RGB(168, 52, 32)
	fbWhitePaper = walk.RGB(255, 255, 255)
)

// applyHighContrastPalette switches the fallback to Windows system colours
// when High Contrast is active (or DIAGNORIUM_FORCE_HC=1 for a smoke test).
// It runs before brushes/fonts/pens are created in newFBView.
func applyHighContrastPalette() {
	hcOn := os.Getenv("DIAGNORIUM_FORCE_HC") == "1"
	if !hcOn {
		var hc win.HIGHCONTRAST
		hc.CbSize = uint32(unsafe.Sizeof(hc))
		if win.SystemParametersInfo(win.SPI_GETHIGHCONTRAST, hc.CbSize, unsafe.Pointer(&hc), 0) {
			hcOn = hc.DwFlags&win.HCF_HIGHCONTRASTON != 0
		}
	}
	if !hcOn {
		return
	}
	window := walk.Color(win.GetSysColor(win.COLOR_WINDOW))
	text := walk.Color(win.GetSysColor(win.COLOR_WINDOWTEXT))
	highlight := walk.Color(win.GetSysColor(win.COLOR_HIGHLIGHT))
	fbPaper = window
	fbCard = window
	fbInk = text
	fbText = text
	fbMuted = text
	fbDim = text
	fbLine = text
	fbLime = highlight
	fbLimeHover = highlight
	fbLimePress = highlight
	fbDisabled = window
	fbRed = text
	fbWhitePaper = window
}
