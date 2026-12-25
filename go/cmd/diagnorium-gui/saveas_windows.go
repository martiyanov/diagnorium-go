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
	"golang.org/x/sys/windows"

	"github.com/martiyanov/diagnorium-go/internal/applang"
)

func reportHTMLFilter() string {
	return applang.T("HTML-отчёт (*.html)|*.html|JSON-отчёт (*.json)|*.json",
		"HTML report (*.html)|*.html|JSON report (*.json)|*.json")
}

// pickReportSavePath asks Windows where to put a copy of a finished report.
// An empty path with a nil error means the user cancelled the dialog.
func pickReportSavePath(src string, jsonAllowed bool) (string, error) {
	filter := reportHTMLFilter()
	if !jsonAllowed {
		filter = applang.T("HTML-отчёт (*.html)|*.html", "HTML report (*.html)|*.html")
	}
	initialDir := filepath.Dir(src)
	if dir, derr := downloadsDir(); derr == nil {
		initialDir = dir
	}
	dlg := &walk.FileDialog{
		Title:          applang.T("Сохранить отчёт", "Save report"),
		InitialDirPath: initialDir,
		FilePath:       filepath.Base(src),
		Filter:         filter,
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
		return nil, errors.New(applang.T("в HTML-отчёте нет данных для JSON; выберите HTML",
			"the HTML report has no data for JSON; choose HTML"))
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
		return "", errors.New(applang.T("Отчёт ещё не готов.", "The report is not ready yet."))
	}
	if _, err := os.Stat(src); err != nil {
		return "", fmt.Errorf("%s: %w", applang.T("отчёт не найден", "report not found"), err)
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
			return "", fmt.Errorf("%s: %w", applang.T("не удалось сохранить JSON", "could not save JSON"), err)
		}
		return dst, nil
	}
	data, err := os.ReadFile(src)
	if err != nil {
		return "", fmt.Errorf("%s: %w", applang.T("не удалось прочитать отчёт", "could not read the report"), err)
	}
	if err := writeFileMode(dst, data); err != nil {
		return "", fmt.Errorf("%s: %w", applang.T("не удалось сохранить отчёт", "could not save the report"), err)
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
		return "", errors.New(applang.T("Отчёт ещё не готов.", "The report is not ready yet."))
	}
	if _, err := os.Stat(src); err != nil {
		return "", fmt.Errorf("%s: %w", applang.T("отчёт не найден", "report not found"), err)
	}
	dst, err := pickReportSavePath(src, false)
	if err != nil || dst == "" {
		return dst, err
	}
	data, err := os.ReadFile(src)
	if err != nil {
		return "", fmt.Errorf("%s: %w", applang.T("не удалось прочитать отчёт", "could not read the report"), err)
	}
	if err := writeFileMode(dst, data); err != nil {
		return "", fmt.Errorf("%s: %w", applang.T("не удалось сохранить отчёт", "could not save the report"), err)
	}
	return dst, nil
}

// downloadsDir returns the real user Downloads folder (localized name is
// resolved by Windows Known Folders, not by an env-var path in the UI).
func downloadsDir() (string, error) {
	dir, err := windows.KnownFolderPath(windows.FOLDERID_Downloads, windows.KF_FLAG_DEFAULT)
	if err == nil && strings.TrimSpace(dir) != "" {
		return dir, nil
	}
	home, herr := os.UserHomeDir()
	if herr != nil {
		return "", herr
	}
	dir = filepath.Join(home, "Downloads")
	if st, serr := os.Stat(dir); serr == nil && st.IsDir() {
		return dir, nil
	}
	return "", errors.New(applang.T("папка «Загрузки» не найдена", "the Downloads folder was not found"))
}

func uniqueDownloadPath(dir, base string) string {
	candidate := filepath.Join(dir, base)
	if _, err := os.Stat(candidate); os.IsNotExist(err) {
		return candidate
	}
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	for i := 2; i < 1000; i++ {
		candidate = filepath.Join(dir, fmt.Sprintf("%s-%d%s", stem, i, ext))
		if _, err := os.Stat(candidate); os.IsNotExist(err) {
			return candidate
		}
	}
	return filepath.Join(dir, base)
}

// saveReportToDownloadsFor copies the report (HTML + optional JSON sidecar)
// into the user's Downloads folder with a collision-free name. It is the
// one-click path; saveReportAsFor remains the "any folder" dialog.
func saveReportToDownloadsFor(src string, security bool) (string, error) {
	if src == "" {
		return "", errors.New(applang.T("Отчёт ещё не готов.", "The report is not ready yet."))
	}
	if _, err := os.Stat(src); err != nil {
		return "", fmt.Errorf("%s: %w", applang.T("отчёт не найден", "report not found"), err)
	}
	dir, err := downloadsDir()
	if err != nil {
		return "", fmt.Errorf("%s: %w", applang.T("не удалось найти папку «Загрузки»", "could not find the Downloads folder"), err)
	}
	dst := uniqueDownloadPath(dir, filepath.Base(src))
	data, err := os.ReadFile(src)
	if err != nil {
		return "", fmt.Errorf("%s: %w", applang.T("не удалось прочитать отчёт", "could not read the report"), err)
	}
	if err := writeFileMode(dst, data); err != nil {
		return "", fmt.Errorf("%s: %w", applang.T("не удалось сохранить отчёт в «Загрузки»", "could not save the report to Downloads"), err)
	}
	if !security {
		srcJSON := strings.TrimSuffix(src, filepath.Ext(src)) + ".json"
		if sidecar, err := os.ReadFile(srcJSON); err == nil && len(sidecar) > 0 {
			dstJSON := strings.TrimSuffix(dst, filepath.Ext(dst)) + ".json"
			_ = writeFileMode(dstJSON, sidecar) // HTML already saved; sidecar is best-effort
		}
	}
	return dst, nil
}
