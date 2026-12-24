//go:build windows

package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"time"

	"github.com/martiyanov/diagnorium-go/internal/watch"
)

func runWatchProbe(args []string) int {
	fs := flag.NewFlagSet("diagnorium watch-probe", flag.ContinueOnError)
	seconds := fs.Int("seconds", 10, "how long to sample")
	interval := fs.Duration("interval", time.Second, "sampling interval")
	out := fs.String("out", "", "optional path to save the raw samples as JSON")
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "Usage: diagnorium watch-probe [-seconds 10] [-interval 1s] [-out FILE]")
		fmt.Fprintln(fs.Output(), "Samples CPU, memory, disk counters and top processes; does not change Windows.")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *seconds < 1 || *seconds > 300 {
		fmt.Fprintln(os.Stderr, "-seconds must be between 1 and 300")
		return 2
	}
	if *interval < 100*time.Millisecond || *interval > 30*time.Second {
		fmt.Fprintln(os.Stderr, "-interval must be between 100ms and 30s")
		return 2
	}
	if !watch.Supported() {
		fmt.Fprintln(os.Stderr, "watch-probe is available on Windows only")
		return 2
	}
	c := watch.NewCollector()
	defer c.Close()
	deadline := time.Now().Add(time.Duration(*seconds) * time.Second)
	started := time.Now()
	var samples []watch.Sample
	for n := 0; ; n++ {
		s, err := c.Collect()
		if err != nil {
			fmt.Fprintln(os.Stderr, "collect:", err)
			return 1
		}
		samples = append(samples, s)
		fmt.Printf("%02d  %s  cpu=%s  mem=%s/%s MB  load=%s%%  commit=%s%%  disk=%s ms  queue=%s  pages=%s/s  top=%d  problems=%v\n",
			n+1, s.Time.Local().Format("15:04:05.000"),
			fmtPtr(s.CPUPercent, 1), fmtPtr(s.MemoryAvailableMB, 0), fmtPtr(s.MemoryTotalMB, 0),
			fmtPtr(s.MemoryLoadPercent, 0), fmtPtr(s.CommitPercent, 1),
			fmtPtr(s.DiskLatencyMs, 1), fmtPtr(s.DiskQueue, 2), fmtPtr(s.PagesInputPerSec, 0),
			len(s.TopCPU), s.Problems)
		if !time.Now().Before(deadline) {
			break
		}
		remaining := time.Until(deadline)
		if remaining <= 0 {
			break
		}
		wait := *interval
		if wait > remaining {
			wait = remaining
		}
		time.Sleep(wait)
	}
	if *out != "" {
		data, err := json.MarshalIndent(samples, "", "  ")
		if err != nil {
			fmt.Fprintln(os.Stderr, "encode:", err)
			return 1
		}
		if err := os.WriteFile(*out, append(data, '\n'), 0o600); err != nil {
			fmt.Fprintln(os.Stderr, "write:", err)
			return 1
		}
		fmt.Printf("JSON: %s (%d samples in %.1fs)\n", *out, len(samples), time.Since(started).Seconds())
	}
	return 0
}

func fmtPtr(p *float64, digits int) string {
	if p == nil || math.IsNaN(*p) || math.IsInf(*p, 0) {
		return "—"
	}
	return fmt.Sprintf("%.*f", digits, *p)
}
