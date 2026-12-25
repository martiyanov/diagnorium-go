//go:build windows

package main

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/martiyanov/diagnorium-go/internal/applang"
	"github.com/martiyanov/diagnorium-go/internal/netcheck"
)

const netcheckVersion = "1.5.3"

// launchNetcheckProcess starts a separate --netcheck process: the GUI button
// returns immediately, and the report opens in the default browser when ready.
func startNetcheckFromGUI() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(exe, "--netcheck")
	return cmd.Start()
}

// runNetcheckGUI is the opt-in network-test worker. It prints nothing (the
// GUI binary has no console), saves HTML+JSON to Reports and opens the HTML.
// Network access happens only here, only after the user clicked the button or
// ran --netcheck; normal scans and Watch never call this package.
// writeNetcheckReport saves the network HTML report and its JSON sidecar under
// the same local Reports folder as quick/security reports.
func writeNetcheckReport(res netcheck.Result) (string, error) {
	html, err := netcheck.RenderHTML(res, netcheckVersion)
	if err != nil {
		return "", err
	}
	path, err := saveReportHTMLPrefix(html, "diagnorium-netcheck-")
	if err != nil {
		return "", err
	}
	if data, jerr := json.MarshalIndent(res, "", "  "); jerr == nil {
		_ = os.WriteFile(strings.TrimSuffix(path, filepath.Ext(path))+".json", append(data, '\n'), 0o600)
	}
	return path, nil
}

func runNetcheckGUI() int {
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	res := netcheck.Run(ctx, netcheck.Config{Version: netcheckVersion})
	path, err := writeNetcheckReport(res)
	if err != nil {
		messageBox(applang.T("Не удалось сохранить отчёт о сети: ", "Could not save the network report: ")+err.Error(),
			applang.T("Diagnorium — проверка сети", "Diagnorium — internet check"))
		return 1
	}
	if err := openPath(path); err != nil {
		messageBox(applang.T("Отчёт о сети сохранён: ", "The network report is saved: ")+path+
			applang.T(". Но браузер не открылся: ", ". But the browser did not open: ")+err.Error(),
			applang.T("Diagnorium — проверка сети", "Diagnorium — internet check"))
		return 1
	}
	return 0
}
