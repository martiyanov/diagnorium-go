package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"runtime"
	"sort"
	"time"

	"github.com/martiyanov/diagnorium-go/internal/thermal"
)

type thermalOutput struct {
	Profile  thermal.Profile  `json:"profile"`
	Analysis thermal.Analysis `json:"analysis"`
}

func runThermal(args []string) int {
	fs := flag.NewFlagSet("diagnorium thermal", flag.ContinueOnError)
	mockName := fs.String("mock", "", "mock scenario id (see -list)")
	hwinfoPath := fs.String("hwinfo", "", "HWiNFO sensor CSV log path")
	kind := fs.String("kind", "cpu", "cpu or gpu (for -hwinfo)")
	limit := fs.Float64("limit", 0, "temperature limit in °C (0 = read from CSV / unknown)")
	outPath := fs.String("out", "diagnorium-thermal.json", "output JSON path")
	htmlPath := fs.String("html", "diagnorium-thermal.html", "output HTML graph path")
	list := fs.Bool("list", false, "list available mock scenarios")
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "Usage: diagnorium thermal (-mock ID | -hwinfo FILE) [-kind cpu|gpu] [-limit C] [-out FILE] [-html FILE]")
		fmt.Fprintln(fs.Output(), "       diagnorium thermal -list")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *list {
		mocks := thermal.NamedMocks()
		names := make([]string, 0, len(mocks))
		for n := range mocks {
			names = append(names, n)
		}
		sort.Strings(names)
		for _, n := range names {
			fmt.Printf("%-14s %s\n", n, mocks[n].Title)
		}
		return 0
	}
	if (*mockName == "") == (*hwinfoPath == "") {
		fmt.Fprintln(os.Stderr, "укажите ровно одно: -mock ID или -hwinfo FILE (или -list)")
		fs.Usage()
		return 2
	}
	var profile thermal.Profile
	var err error
	if *mockName != "" {
		p, ok := thermal.NamedMocks()[*mockName]
		if !ok {
			fmt.Fprintf(os.Stderr, "неизвестный mock-сценарий %q; см. -list\n", *mockName)
			return 2
		}
		profile = p
	} else {
		data, rerr := os.ReadFile(*hwinfoPath)
		if rerr != nil {
			fmt.Fprintln(os.Stderr, "read HWiNFO CSV:", rerr)
			return 1
		}
		profile, err = thermal.ParseHWiNFO(data, *kind, *limit)
		if err != nil {
			fmt.Fprintln(os.Stderr, "parse HWiNFO CSV:", err)
			return 1
		}
	}
	a := thermal.Analyze(profile)
	out, err := json.MarshalIndent(thermalOutput{Profile: profile, Analysis: a}, "", "  ")
	if err != nil {
		fmt.Fprintln(os.Stderr, "encode thermal report:", err)
		return 1
	}
	if err := os.WriteFile(*outPath, append(out, '\n'), 0o600); err != nil {
		fmt.Fprintln(os.Stderr, "write thermal JSON:", err)
		return 1
	}
	htmlBytes := thermal.RenderHTML(profile, a)
	if err := os.WriteFile(*htmlPath, htmlBytes, 0o600); err != nil {
		fmt.Fprintln(os.Stderr, "write thermal HTML:", err)
		return 1
	}
	fmt.Printf("Тепловой профиль: %s\n", profile.Title)
	fmt.Printf("Вердикт: %s — %s\n", a.Verdict, a.Headline)
	if a.Reason != "" {
		fmt.Println("Причина:", a.Reason)
	}
	fmt.Printf("Простой %.1f °C, пик %.1f °C, стабильно %.1f °C, рост %.1f °C, троттлинг: %v\n", a.IdleC, a.PeakC, a.SteadyC, a.DeltaC, a.ThrottleDetected)
	fmt.Printf("JSON: %s\nHTML: %s\n", *outPath, *htmlPath)
	return 0
}

func runStress(args []string) int {
	fs := flag.NewFlagSet("diagnorium stress", flag.ContinueOnError)
	seconds := fs.Int("seconds", 120, "CPU load duration in seconds")
	workers := fs.Int("workers", 0, "number of burning goroutines (0 = all logical CPUs)")
	coolSeconds := fs.Int("cool", 30, "cooldown wait after load, seconds")
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "Usage: diagnorium stress [-seconds 120] [-workers 0] [-cool 30]")
		fmt.Fprintln(fs.Output(), "Start HWiNFO sensor CSV logging first, wait ~20s idle, then run this command.")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *seconds < 1 || *seconds > 1800 {
		fmt.Fprintln(os.Stderr, "-seconds must be between 1 and 1800")
		return 2
	}
	if *coolSeconds < 0 || *coolSeconds > 600 {
		fmt.Fprintln(os.Stderr, "-cool must be between 0 and 600")
		return 2
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if *workers == 0 {
		*workers = runtime.NumCPU()
	}
	fmt.Printf("CPU stress: %d s, workers: %d, cooldown: %d s. Ctrl+C stops early.\n", *seconds, *workers, *coolSeconds)
	fmt.Println("HWiNFO logging should already be running; it is not started or controlled by Diagnorium.")
	start := time.Now()
	err := thermal.RunCPULoad(ctx, time.Duration(*seconds)*time.Second, *workers, time.Duration(*coolSeconds)*time.Second)
	fmt.Printf("Finished in %.1f s.\n", time.Since(start).Seconds())
	if err != nil && ctx.Err() == nil {
		fmt.Fprintln(os.Stderr, "stress:", err)
		return 1
	}
	fmt.Println("Now import the HWiNFO CSV with: diagnorium thermal -hwinfo <file.csv> -limit <Tjmax>")
	return 0
}
