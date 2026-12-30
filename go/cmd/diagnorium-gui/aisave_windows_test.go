//go:build windows

package main

import "testing"

// Pure helpers behind the "Save TXT…" dialog: no window or clipboard needed.
func TestAISummaryHelpers(t *testing.T) {
	t.Setenv("DIAGNORIUM_LANG", "ru")
	if got := aiSummaryFileName(); got != "Diagnorium-svodka-dlya-II.txt" {
		t.Errorf("RU default AI summary file name = %q", got)
	}
	if got := aiSummaryFilter(); got != "Текст (*.txt)|*.txt" {
		t.Errorf("RU AI summary filter = %q", got)
	}
	t.Setenv("DIAGNORIUM_LANG", "en")
	if got := aiSummaryFileName(); got != "Diagnorium-summary-for-AI.txt" {
		t.Errorf("EN default AI summary file name = %q", got)
	}
	if got := aiSummaryFilter(); got != "Text (*.txt)|*.txt" {
		t.Errorf("EN AI summary filter = %q", got)
	}

	for in, want := range map[string]string{
		"":             "",
		"   ":          "",
		"summary":      "summary.txt",
		"summary.txt":  "summary.txt",
		"summary.TXT":  "summary.TXT",
		"summary.log":  "summary.log",
		" dir/note ":   "dir/note.txt",
		"dir/note.txt": "dir/note.txt",
	} {
		if got := ensureTXTExt(in); got != want {
			t.Errorf("ensureTXTExt(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestClipboardRejectsEmptyText(t *testing.T) {
	for _, in := range []string{"", "   ", "\n\t"} {
		if err := clipboardSetText(in); err == nil {
			t.Errorf("clipboardSetText(%q) must fail without touching the clipboard", in)
		}
	}
}
