//go:build windows

package applang

import "golang.org/x/sys/windows"

var procGetUserDefaultUILanguage = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetUserDefaultUILanguage")

// systemLang uses the Windows interface language, not the regional format or
// keyboard layout. Russian (primary language id 0x19) → RU; otherwise EN.
func systemLang() Lang {
	r, _, _ := procGetUserDefaultUILanguage.Call()
	if uint16(r)&0x03ff == 0x19 {
		return RU
	}
	return EN
}
