//go:build windows

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/lxn/walk"
	"github.com/lxn/win"

	"github.com/martiyanov/diagnorium-go/internal/applang"
	"github.com/martiyanov/diagnorium-go/internal/thermal"
)

// checkCooling imports a local HWiNFO CSV and analyses it passively. It never
// changes settings, installs drivers, raises privileges or runs a load test:
// the CPU stress test remains an explicit CLI action (diagnorium thermal -load).
func (g *gui) checkCooling() (map[string]any, error) {
	dlg := &walk.FileDialog{
		Title:       applang.T("Выберите CSV из HWiNFO", "Choose an HWiNFO CSV"),
		Filter:      applang.T("CSV HWiNFO (*.csv)|*.csv|Все файлы (*.*)|*.*", "HWiNFO CSV (*.csv)|*.csv|All files (*.*)|*.*"),
		FilterIndex: 1,
		Flags:       win.OFN_FILEMUSTEXIST | win.OFN_PATHMUSTEXIST,
	}
	if dir, err := downloadsDir(); err == nil {
		dlg.InitialDirPath = dir
	}
	accepted, err := dlg.ShowOpen(nil)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", applang.T("не удалось открыть окно выбора файла", "could not open the file dialog"), err)
	}
	if !accepted {
		return map[string]any{"cancelled": true}, nil
	}
	path := strings.TrimSpace(dlg.FilePath)
	if path == "" {
		return map[string]any{"cancelled": true}, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", applang.T("не удалось прочитать CSV", "could not read the CSV"), err)
	}
	profile, err := thermal.ParseHWiNFO(data, "cpu", 100)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", applang.T("не удалось разобрать CSV", "could not parse the CSV"), err)
	}
	analysis := thermal.Analyze(profile)
	html := thermal.RenderHTML(profile, analysis)
	outPath, err := saveReportHTMLPrefix(html, "diagnorium-thermal-")
	if err != nil {
		return nil, err
	}
	openErr := ""
	if err := openPath(outPath); err != nil {
		openErr = err.Error()
	}
	return map[string]any{
		"ok": true, "path": outPath, "openError": openErr,
		"headline": analysis.Headline, "reason": analysis.Reason,
		"verdict": string(analysis.Verdict), "peakC": analysis.PeakC,
		"deltaC": analysis.DeltaC, "samples": len(profile.Samples),
		"source": filepath.Base(path),
	}, nil
}
