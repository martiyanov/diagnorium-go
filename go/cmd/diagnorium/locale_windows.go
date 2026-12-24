//go:build windows

package main

import "golang.org/x/sys/windows"

// GetUserDefaultUILanguage returns a LANGID; the primary language is its low 10 bits.
func reportPageURL() string {
	r, _, _ := windows.NewLazySystemDLL("kernel32.dll").NewProc("GetUserDefaultUILanguage").Call()
	if uint16(r)&0x3ff == 0x19 { // LANG_RUSSIAN
		return "https://diagnorium.ru/report/"
	}
	return "https://diagnorium.com/en/report/"
}
