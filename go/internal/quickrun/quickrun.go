// Package quickrun holds the reusable Go Quick Scan orchestration shared by the
// CLI and the GUI. It does not open browsers or print progress; callers decide
// how to present results.
package quickrun

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"os/signal"
	"sync/atomic"
	"time"

	"github.com/martiyanov/diagnorium-go/internal/concisehtml"
	"github.com/martiyanov/diagnorium-go/internal/reportmodel"
	"github.com/martiyanov/diagnorium-go/internal/scheduler"
	"github.com/martiyanov/diagnorium-go/internal/wincollect"
)

const Version = "1.8.0"

// Options controls a Quick Scan.
type Options struct {
	Workers        int
	Timeout        time.Duration
	IncludeCleanup bool
	// OnProgress is called after each module finishes, possibly from a worker
	// goroutine. Do not block on the UI thread inside it.
	OnProgress func(Progress)
	// OnStart is called when a module actually begins, from the worker
	// goroutine. It lets the UI name the current check instead of showing a
	// generic "checking..." line.
	OnStart func(Progress)
}

// Progress is one module completion event.
type Progress struct {
	Done     int
	Total    int
	Module   string
	Title    string
	Phase    string // "start" or "done"
	OK       bool
	Status   string
	Error    string
	Duration time.Duration
}

// RunQuick runs all quick-scan modules and returns the report. Module-level
// errors are recorded in the report; cancellation/timeout of the whole scan is
// returned as an error.
func RunQuick(ctx context.Context, opts Options) (*reportmodel.Report, error) {
	if !wincollect.Supported() {
		return nil, errors.New("the Go quick-scan collector is Windows-only")
	}
	if opts.Workers < 1 {
		opts.Workers = 4
	}
	if opts.Timeout <= 0 {
		opts.Timeout = 90 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, opts.Timeout)
	defer cancel()

	tasks := wincollect.Tasks(opts.IncludeCleanup)
	started := time.Now()
	// The user-facing total is every check in the report, including the
	// optional cleanup.sizes placeholder that is reported as skipped when it
	// was not requested. Otherwise the start screen ("16 checks") and the
	// progress counter ("13 of 15") would disagree.
	totalChecks := len(reportmodel.AllModuleIDs)
	var done atomic.Int64
	if opts.OnStart != nil {
		wrapped := make([]scheduler.Task, len(tasks))
		for i := range tasks {
			t := tasks[i]
			wrapped[i] = t
			wrapped[i].Run = func(ctx context.Context) (any, error) {
				opts.OnStart(Progress{Done: int(done.Load()), Total: totalChecks, Module: t.ID, Title: concisehtml.ModuleName(t.ID), Phase: "start"})
				return t.Run(ctx)
			}
		}
		tasks = wrapped
	}
	results := scheduler.RunWithProgress(ctx, tasks, opts.Workers, func(res scheduler.Result) {
		d := int(done.Add(1))
		if opts.OnProgress != nil {
			p := Progress{Done: d, Total: totalChecks, Module: res.ID, Title: concisehtml.ModuleName(res.ID), Phase: "done", Duration: res.Duration}
			p.Status, p.OK = scheduler.Status(res)
			if res.Err != nil {
				p.Error = wincollect.ErrorClass(res.Err)
				if res.TimedOut {
					p.Error = "timeout"
				}
			}
			opts.OnProgress(p)
		}
	})
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	r := reportmodel.New(started)
	r.Elevated = wincollect.IsElevated()
	byID := make(map[string]scheduler.Result, len(results))
	for _, res := range results {
		byID[res.ID] = res
	}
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
			mr.Error = &msg
			r.Diagnostics.Errors = append(r.Diagnostics.Errors, reportmodel.ErrorItem{Module: id, ErrorClass: msg})
		} else {
			wincollect.Apply(r, id, res.Value)
		}
		r.Diagnostics.ModuleResults = append(r.Diagnostics.ModuleResults, mr)
	}
	// B42: reliability counters from the built-in Storage cmdlet; done outside
	// the job-limited worker so spawning PowerShell is allowed. Best effort.
	wincollect.EnrichStorageReliability(ctx, r.Disks)
	r.DurationSec = math.Round(time.Since(started).Seconds()*100) / 100
	r.CollectedAtUTC = time.Now().UTC().Format(time.RFC3339)
	return r, nil
}

// WriteReport writes JSON atomically. force=false refuses to overwrite.
func WriteReport(path string, report *reportmodel.Report, force bool) error {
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
	return os.Rename(tmp, path)
}

// RunWorker implements the hidden --worker subcommand used by isolated module
// workers. The GUI binary calls it too, so the same executable can run modules.
func RunWorker(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("diagnorium --worker", flag.ContinueOnError)
	fs.SetOutput(stderr)
	module := fs.String("module", "", "single module id")
	out := fs.String("out", "", "temporary result path")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *module == "" || *out == "" || fs.NArg() != 0 {
		fmt.Fprintln(stderr, "usage: diagnorium --worker -module ID -out FILE")
		return 2
	}
	var startSignal [1]byte
	if _, err := io.ReadFull(stdin, startSignal[:]); err != nil || startSignal[0] != 1 {
		fmt.Fprintln(stderr, "worker start signal was not received")
		return 1
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	value, runErr := wincollect.RunModule(ctx, *module)
	data, encodeErr := wincollect.MakeWorkerEnvelope(*module, value, runErr)
	if encodeErr != nil {
		fmt.Fprintln(stderr, "encode worker result:", encodeErr)
		return 1
	}
	if err := os.WriteFile(*out, data, 0o600); err != nil {
		fmt.Fprintln(stderr, "write worker result:", err)
		return 1
	}
	return 0
}
