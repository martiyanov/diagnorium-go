//go:build windows

// Palette shared by the native Walk fallback. The fallback itself is painted
// on a single custom canvas in fallback_windows.go; these are the same
// "Protocol" tokens as the HTML interface (cold paper, ink, jade primary,
// coral signal, dark Watch panel).
package main

import (
	"os"
	"unsafe"

	"github.com/lxn/walk"
	"github.com/lxn/win"
)

var (
	fbPaper        = walk.RGB(242, 245, 239) // #F2F5EF cold paper
	fbCard         = walk.RGB(255, 255, 255) // #FFFFFF surface
	fbInk          = walk.RGB(19, 33, 28)    // #13211C ink
	fbText         = walk.RGB(34, 51, 44)    // #22332C body text
	fbMuted        = walk.RGB(82, 99, 90)    // #52635A muted text
	fbDim          = walk.RGB(92, 108, 99)   // #5C6C63 captions / mono labels
	fbLine         = walk.RGB(207, 217, 210) // #CFD9D2 rules and borders
	fbPrimary      = walk.RGB(18, 94, 82)    // #125E52 jade action
	fbPrimaryHover = walk.RGB(15, 78, 68)    // #0F4E44
	fbPrimaryPress = walk.RGB(12, 65, 57)    // #0C4139
	fbOnPrimary    = walk.RGB(255, 255, 255) // white text on jade
	fbWash         = walk.RGB(221, 235, 227) // #DDEBE3 secondary hover
	fbWashPress    = walk.RGB(208, 226, 217) // #D0E2D9
	fbDisabled     = walk.RGB(227, 235, 230) // #E3EBE6 disabled surface
	fbRed          = walk.RGB(190, 62, 43)   // #BE3E2B errors / attention on light
	fbSignal       = walk.RGB(226, 96, 56)   // #E26038 coral: active Watch, logo mark
	fbDark         = walk.RGB(16, 36, 31)    // #10241F active Watch panel
	fbDarkText     = walk.RGB(237, 246, 241) // #EDF6F1 text on dark
	fbDarkMuted    = walk.RGB(157, 185, 174) // #9DB9AE muted text on dark
	fbDarkLine     = walk.RGB(43, 71, 62)    // #2B473E rules on dark
	fbDarkHover    = walk.RGB(27, 53, 47)    // #1B352F dark button hover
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
	highlightText := walk.Color(win.GetSysColor(win.COLOR_HIGHLIGHTTEXT))
	fbPaper = window
	fbCard = window
	fbInk = text
	fbText = text
	fbMuted = text
	fbDim = text
	fbLine = text
	fbPrimary = highlight
	fbPrimaryHover = highlight
	fbPrimaryPress = highlight
	fbOnPrimary = highlightText
	fbWash = window
	fbWashPress = window
	fbDisabled = window
	fbRed = text
	fbSignal = highlight
	fbDark = window
	fbDarkText = text
	fbDarkMuted = text
	fbDarkLine = text
	fbDarkHover = window
}
