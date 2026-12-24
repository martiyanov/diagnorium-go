//go:build windows

package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/lxn/walk"
	"github.com/lxn/win"
)

const (
	reportHTMLFilter = "HTML-отчёт (*.html)|*.html|JSON-отчёт (*.json)|*.json"
)

// pickReportSavePath asks Windows where to put a copy of a finished report.
// An empty path with a nil error means the user cancelled the dialog.
func pickReportSavePath(src string, jsonAllowed bool) (string, error) {
	filter := reportHTMLFilter
	if !jsonAllowed {
		filter = "HTML-отчёт (*.html)|*.html"
	}
	dlg := &walk.FileDialog{
		Title:          "Сохранить отчёт",
		InitialDirPath: filepath.Dir(src),
		FilePath:       filepath.Base(src),
		Filter:         filter,
		FilterIndex:    1,
		Flags:          win.OFN_OVERWRITEPROMPT | win.OFN_PATHMUSTEXIST,
	}
	accepted, err := dlg.ShowSave(nil)
	if err != nil {
		return "", fmt.Errorf("не удалось открыть окно сохранения: %w", err)
	}
	if !accepted {
		return "", nil
	}
	dst := strings.TrimSpace(dlg.FilePath)
	if dst == "" {
		return "", nil
	}
	ext := strings.ToLower(filepath.Ext(dst))
	if ext == "" {
		if jsonAllowed && dlg.FilterIndex == 2 {
			dst += ".json"
		} else {
			dst += ".html"
		}
	}
	return dst, nil
}

var embeddedReportDataRE = regexp.MustCompile(`(?s)<script[^>]*id=["']diagnorium-data["'][^>]*>(.*?)</script>`)

// readReportJSON returns the JSON sidecar when available, otherwise extracts
// the inert data block embedded in the concise HTML report.
func readReportJSON(src string) ([]byte, error) {
	sidecar := strings.TrimSuffix(src, filepath.Ext(src)) + ".json"
	if data, err := os.ReadFile(sidecar); err == nil && len(data) > 0 {
		return data, nil
	}
	html, err := os.ReadFile(src)
	if err != nil {
		return nil, err
	}
	m := embeddedReportDataRE.FindSubmatch(html)
	if len(m) < 2 || len(m[1]) == 0 {
		return nil, errors.New("в HTML-отчёте нет данных для JSON; выберите HTML")
	}
	return m[1], nil
}

func writeFileMode(path string, data []byte) error {
	return os.WriteFile(path, data, 0o600)
}

// saveReportAsFor copies a quick report to a user-selected location. Saving
// as HTML also copies the JSON sidecar next to it; saving as JSON writes the
// sidecar's contents (or extracts it from the embedded data block).
func saveReportAsFor(src string) (string, error) {
	if src == "" {
		return "", errors.New("Отчёт ещё не готов.")
	}
	if _, err := os.Stat(src); err != nil {
		return "", fmt.Errorf("отчёт не найден: %w", err)
	}
	dst, err := pickReportSavePath(src, true)
	if err != nil || dst == "" {
		return dst, err
	}
	if strings.EqualFold(filepath.Ext(dst), ".json") {
		data, err := readReportJSON(src)
		if err != nil {
			return "", err
		}
		if err := writeFileMode(dst, data); err != nil {
			return "", fmt.Errorf("не удалось сохранить JSON: %w", err)
		}
		return dst, nil
	}
	data, err := os.ReadFile(src)
	if err != nil {
		return "", fmt.Errorf("не удалось прочитать отчёт: %w", err)
	}
	if err := writeFileMode(dst, data); err != nil {
		return "", fmt.Errorf("не удалось сохранить отчёт: %w", err)
	}
	srcJSON := strings.TrimSuffix(src, filepath.Ext(src)) + ".json"
	dstJSON := strings.TrimSuffix(dst, filepath.Ext(dst)) + ".json"
	if !strings.EqualFold(srcJSON, dstJSON) {
		if sidecar, err := os.ReadFile(srcJSON); err == nil {
			if err := writeFileMode(dstJSON, sidecar); err != nil {
				return dst, nil // the HTML itself was saved; the sidecar is best-effort
			}
		}
	}
	return dst, nil
}

// saveSecurityReportAsFor saves the separate services/network report. That
// report has no JSON sidecar, so only the HTML filter is offered.
func saveSecurityReportAsFor(src string) (string, error) {
	if src == "" {
		return "", errors.New("Отчёт ещё не готов.")
	}
	if _, err := os.Stat(src); err != nil {
		return "", fmt.Errorf("отчёт не найден: %w", err)
	}
	dst, err := pickReportSavePath(src, false)
	if err != nil || dst == "" {
		return dst, err
	}
	data, err := os.ReadFile(src)
	if err != nil {
		return "", fmt.Errorf("не удалось прочитать отчёт: %w", err)
	}
	if err := writeFileMode(dst, data); err != nil {
		return "", fmt.Errorf("не удалось сохранить отчёт: %w", err)
	}
	return dst, nil
}
