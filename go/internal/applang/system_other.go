//go:build !windows

package applang

// Non-Windows builds/tests keep Russian as the default; tests can set
// DIAGNORIUM_LANG or the language setting file explicitly.
func systemLang() Lang { return RU }
