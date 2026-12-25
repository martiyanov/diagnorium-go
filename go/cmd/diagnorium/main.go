package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"time"

	"github.com/martiyanov/diagnorium-go/internal/reportmodel"
	"github.com/martiyanov/diagnorium-go/internal/scheduler"
	"github.com/martiyanov/diagnorium-go/internal/wincollect"
)

const version = "0.5.10"

func main() {
	os.Exit(runMain(os.Args[1:]))
}

func runMain(args []string) int {
	if len(args) > 0 && args[0] == "--worker" {
		return runWorker(args[1:])
	}
	return run(args)
}

func runWorker(args []string) int {
	fs := flag.NewFlagSet("diagnorium --worker", flag.ContinueOnError)
	module := fs.String("module", "", "single module id")
	out := fs.String("out", "", "temporary result path")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *module == "" || *out == "" || fs.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "usage: diagnorium --worker -module ID -out FILE")
		return 2
	}
	var startSignal [1]byte
	if _, err := io.ReadFull(os.Stdin, startSignal[:]); err != nil || startSignal[0] != 1 {
		fmt.Fprintln(os.Stderr, "worker start signal was not received")
		return 1
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	value, runErr := wincollect.RunModule(ctx, *module)
	data, encodeErr := wincollect.MakeWorkerEnvelope(*module, value, runErr)
	if encodeErr != nil {
		fmt.Fprintln(os.Stderr, "encode worker result:", encodeErr)
		return 1
	}
	if err := os.WriteFile(*out, data, 0o600); err != nil {
		fmt.Fprintln(os.Stderr, "write worker result:", err)
		return 1
	}
	return 0
}

func run(args []string) int {
	portableMode := len(args) == 0
	if len(args) > 0 {
		switch args[0] {
		case "version", "--version", "-version":
			fmt.Println(version)
			return 0
		case "quick":
			args = args[1:]
		case "thermal":
			return runThermal(args[1:])
		case "stress":
			return runStress(args[1:])
		case "smart":
			return runSmart(args[1:])
		case "watch-probe":
			return runWatchProbe(args[1:])
		case "netcheck":
			return runNetcheck(args[1:])
		}
	}

	fs := flag.NewFlagSet("diagnorium quick", flag.ContinueOnError)
	out := fs.String("out", "diagnorium-go-preview.json", "output JSON path")
	force := fs.Bool("force", false, "replace an existing output file")
	timeout := fs.Duration("timeout", 90*time.Second, "overall scan deadline")
	workers := fs.Int("workers", 4, "maximum number of collector tasks in flight")
	includeCleanup := fs.Bool("include-cleanup-sizes", false, "scan bounded temp/update folders for logical sizes (not a cleanup)")
	fs.Usage = func() {
		fmt.Fprintf(fs.Output(), "Usage: diagnorium quick [-out FILE] [-force] [-timeout 90s] [-workers 4] [-include-cleanup-sizes]\n\n")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 0 {
		fmt.Fprintf(os.Stderr, "unexpected arguments: %s\n", strings.Join(fs.Args(), " "))
		return 2
	}
	if portableMode {
		*force = true
	}
	if !wincollect.Supported() {
		fmt.Fprintln(os.Stderr, "The Go quick-scan collector is Windows-only in this prototype.")
		return 2
	}
	if *workers < 1 {
		fmt.Fprintln(os.Stderr, "-workers must be at least 1")
		return 2
	}

	outPath, err := filepath.Abs(*out)
	if err != nil {
		fmt.Fprintln(os.Stderr, "resolve output path:", err)
		return 2
	}
	if !*force {
		if _, err := os.Stat(outPath); err == nil {
			fmt.Fprintf(os.Stderr, "Report already exists: %s. Pass -force to replace it or choose another -out.\n", outPath)
			return 1
		}
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, *timeout)
	defer cancel()

	started := time.Now()
	fmt.Printf("Diagnorium Go quick scan %s\n", version)
	fmt.Printf("Collecting %d modules, max parallelism %d, deadline %s...\n", len(wincollect.Tasks(*includeCleanup)), *workers, timeout.String())
	results := scheduler.Run(ctx, wincollect.Tasks(*includeCleanup), *workers)
	r := reportmodel.New(started)
	r.Elevated = wincollect.IsElevated()

	byID := make(map[string]scheduler.Result, len(results))
	for _, res := range results {
		byID[res.ID] = res
	}
	okCount := 0
	for _, id := range reportmodel.AllModuleIDs {
		res, implemented := byID[id]
		if !implemented {
			note := "not implemented in Go prototype"
			if id == "cleanup.sizes" {
				note = "not_requested"
			}
			r.Diagnostics.ModuleResults = append(r.Diagnostics.ModuleResults, reportmodel.ModuleResult{
				ID: id, OK: false, Status: "skipped", Notes: []string{note},
			})
			continue
		}
		status, ok := scheduler.Status(res)
		mr := reportmodel.ModuleResult{
			ID: id, OK: ok, Status: status, DurationMS: res.Duration.Milliseconds(),
			Notes: []string{},
		}
		if res.Err != nil || res.TimedOut {
			msg := wincollect.ErrorClass(res.Err)
			if res.TimedOut {
				msg = "timeout"
			}
			fmt.Fprintf(os.Stderr, "module %s: %v\n", id, res.Err)
			mr.Error = &msg
			r.Diagnostics.Errors = append(r.Diagnostics.Errors, reportmodel.ErrorItem{Module: id, ErrorClass: msg})
			fmt.Fprintf(os.Stderr, "module %s: %s\n", id, msg)
		} else {
			wincollect.Apply(r, id, res.Value)
			okCount++
		}
		r.Diagnostics.ModuleResults = append(r.Diagnostics.ModuleResults, mr)
	}

	r.DurationSec = math.Round(time.Since(started).Seconds()*100) / 100
	r.CollectedAtUTC = time.Now().UTC().Format(time.RFC3339)
	if err := writeReport(outPath, r, *force); err != nil {
		fmt.Fprintln(os.Stderr, "write report:", err)
		return 1
	}
	fmt.Printf("Modules OK: %d/%d; errors: %d; elevated: %t\n", okCount, len(reportmodel.AllModuleIDs), len(r.Diagnostics.Errors), r.Elevated)
	fmt.Printf("Duration: %.2fs\n", r.DurationSec)
	fmt.Printf("Report saved: %s\n", outPath)
	if portableMode {
		openReportPage(outPath)
	}
	return 0
}

func reportFragment(reportPath string) string {
	data, err := os.ReadFile(reportPath)
	if err != nil {
		return ""
	}
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if _, err := zw.Write(data); err != nil {
		return ""
	}
	if err := zw.Close(); err != nil {
		return ""
	}
	encoded := base64.RawURLEncoding.EncodeToString(buf.Bytes())
	if len(encoded) > 24000 {
		return ""
	}
	return "#reportz=" + encoded
}

func openReportPage(reportPath string) {
	page := reportPageURL()
	target := page
	if fragment := reportFragment(reportPath); fragment != "" {
		target = page + fragment
	}
	if err := exec.Command("rundll32", "url.dll,FileProtocolHandler", target).Start(); err != nil {
		fmt.Fprintf(os.Stderr, "Не удалось открыть браузер. Откройте %s вручную.\n", page)
		return
	}
	fmt.Printf("Открываю страницу отчёта: %s\n", page)
	if target == page {
		fmt.Println("Выберите сохранённый JSON на странице.")
	} else {
		fmt.Println("Отчёт загрузится автоматически.")
	}
}

func writeReport(path string, report *reportmodel.Report, force bool) error {
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if !force {
		if _, err := os.Stat(path); err == nil {
			return errors.New("report already exists")
		} else if !os.IsNotExist(err) {
			return err
		}
	}
	tmp := fmt.Sprintf("%s.tmp-%d", path, time.Now().UnixNano())
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	defer os.Remove(tmp)
	if err := os.Rename(tmp, path); err != nil {
		return err
	}
	return nil
}
