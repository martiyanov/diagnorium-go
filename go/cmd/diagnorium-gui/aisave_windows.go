//go:build windows

package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/lxn/walk"
	"github.com/lxn/win"

	"github.com/martiyanov/diagnorium-go/internal/applang"
)

// aiSummaryFileName is the default file name offered by the save dialog. The
// Russian name is transliterated so the file opens correctly on any Windows
// code page; the extension is always .txt.
func aiSummaryFileName() string {
	if applang.IsEN() {
		return "Diagnorium-summary-for-AI.txt"
	}
	return "Diagnorium-svodka-dlya-II.txt"
}

// aiSummaryFilter is the save-dialog filter for the plain-text AI summary.
func aiSummaryFilter() string {
	return applang.T("Текст (*.txt)|*.txt", "Text (*.txt)|*.txt")
}

// ensureTXTExt adds the .txt extension when the user did not type one. A
// different explicit extension is left as chosen; the file is plain text either
// way.
func ensureTXTExt(path string) string {
	path = strings.TrimSpace(path)
	if path == "" || filepath.Ext(path) != "" {
		return path
	}
	return path + ".txt"
}

// saveAIText asks Windows where to save the prepared AI summary and writes the
// text with owner-only permissions. An empty path with a nil error means the
// user cancelled the dialog. The summary text is never logged.
func (g *gui) saveAIText(text string) (string, error) {
	if strings.TrimSpace(text) == "" {
		return "", errors.New(applang.T("Сводка для ИИ пуста.", "The summary for AI is empty."))
	}
	initialDir := ""
	if dir, err := downloadsDir(); err == nil {
		initialDir = dir
	}
	dlg := &walk.FileDialog{
		Title:          applang.T("Сохранить сводку для ИИ", "Save the summary for AI"),
		InitialDirPath: initialDir,
		FilePath:       aiSummaryFileName(),
		Filter:         aiSummaryFilter(),
		FilterIndex:    1,
		Flags:          win.OFN_OVERWRITEPROMPT | win.OFN_PATHMUSTEXIST,
	}
	accepted, err := dlg.ShowSave(nil)
	if err != nil {
		return "", fmt.Errorf("%s: %w", applang.T("не удалось открыть окно сохранения", "could not open the save dialog"), err)
	}
	if !accepted {
		return "", nil
	}
	dst := ensureTXTExt(dlg.FilePath)
	if dst == "" {
		return "", nil
	}
	if err := writeFileMode(dst, []byte(text)); err != nil {
		return "", fmt.Errorf("%s: %w", applang.T("не удалось сохранить сводку для ИИ", "could not save the summary for AI"), err)
	}
	return dst, nil
}
