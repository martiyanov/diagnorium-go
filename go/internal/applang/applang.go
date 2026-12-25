// Package applang resolves the Diagnorium interface language.
//
// Priority: DIAGNORIUM_LANG env override (tests/debug) → saved setting →
// GetUserDefaultUILanguage on Windows (Russian UI → RU, everything else → EN).
// The setting is shared by the main GUI and Watch; reports keep the language
// with which they were generated (it is embedded in their HTML lang/title).
package applang

import (
	"os"
	"path/filepath"
	"strings"
)

type Lang string

const (
	RU Lang = "ru"
	EN Lang = "en"
)

// SettingPath is shared by the GUI and the Watch process.
func SettingPath() string {
	if p := os.Getenv("DIAGNORIUM_LANGUAGE_FILE"); p != "" {
		return p
	}
	base, err := os.UserCacheDir()
	if err != nil || base == "" {
		base = os.TempDir()
	}
	return filepath.Join(base, "Diagnorium", "language.txt")
}

// ReadSetting returns "auto", "ru" or "en". Unknown/missing means auto.
func ReadSetting() string {
	b, err := os.ReadFile(SettingPath())
	if err != nil {
		return "auto"
	}
	switch strings.ToLower(strings.TrimSpace(string(b))) {
	case "ru", "en":
		return strings.ToLower(strings.TrimSpace(string(b)))
	default:
		return "auto"
	}
}

// SetSetting saves "auto", "ru" or "en"; the GUI asks for a restart.
func SetSetting(s string) error {
	s = strings.ToLower(strings.TrimSpace(s))
	if s != "auto" && s != "ru" && s != "en" {
		s = "auto"
	}
	path := SettingPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(s+"\n"), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Resolve maps a setting to a concrete language.
func Resolve(setting string) Lang {
	switch strings.ToLower(strings.TrimSpace(setting)) {
	case "ru":
		return RU
	case "en":
		return EN
	default:
		return systemLang()
	}
}

// Current is the language for new UI strings and reports.
func Current() Lang {
	if v := strings.ToLower(strings.TrimSpace(os.Getenv("DIAGNORIUM_LANG"))); v == "ru" {
		return RU
	} else if v == "en" {
		return EN
	}
	return Resolve(ReadSetting())
}

func IsEN() bool { return Current() == EN }

// T picks the text for the current language (short inline labels).
func T(ru, en string) string {
	if IsEN() {
		return en
	}
	return ru
}

// TFor picks the text for an explicit language.
func TFor(l Lang, ru, en string) string {
	if l == EN {
		return en
	}
	return ru
}
