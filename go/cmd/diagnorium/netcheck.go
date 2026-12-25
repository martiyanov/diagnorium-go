package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/martiyanov/diagnorium-go/internal/netcheck"
)

func summaryLine(s string) { fmt.Println(s) }

func runNetcheck(args []string) int {
	fs := flag.NewFlagSet("diagnorium netcheck", flag.ContinueOnError)
	out := fs.String("out", "", "save standalone HTML report to FILE")
	jsonOut := fs.String("json", "", "save JSON result to FILE")
	skipSpeed := fs.Bool("skip-speed", false, "skip download/upload and bufferbloat (DNS/TCP/ICMP only)")
	timeout := fs.Duration("timeout", 90*time.Second, "overall timeout")
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "Usage: diagnorium netcheck [-out FILE.html] [-json FILE.json] [-skip-speed] [-timeout 90s]")
		fmt.Fprintln(fs.Output(), "Opt-in network test: DNS, TCP:443, ICMP ping/loss/jitter, download/upload speed and bufferbloat.")
		fmt.Fprintln(fs.Output(), "Uses our own speed endpoint (diagnorium.ru/netcheck); up to ~40 MB traffic; runs only on this command.")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "unexpected arguments:", fs.Args())
		return 2
	}
	if *timeout < 5*time.Second || *timeout > 180*time.Second {
		fmt.Fprintln(os.Stderr, "-timeout must be between 5s and 180s")
		return 2
	}
	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()
	fmt.Println("Network test: DNS/TCP/ICMP, speed and bufferbloat; up to ~40 MB, this can take ~10-40 seconds.")
	res := netcheck.Run(ctx, netcheck.Config{Version: version, SkipSpeed: *skipSpeed})

	if len(res.Connection.Links) > 0 {
		fmt.Println("connection chain:")
		for _, l := range res.Connection.Links {
			fmt.Printf("  %-14s %-10s %s", l.Title, l.State, l.Summary)
			if l.Detail != "" {
				fmt.Printf(" (%s)", l.Detail)
			}
			fmt.Println()
		}
		if res.Connection.Observation != "" {
			fmt.Printf("  observation: %s\n", res.Connection.Observation)
		}
		for _, s := range res.Connection.WhatToDo {
			fmt.Printf("  next: %s\n", s)
		}
	}
	for _, p := range res.Ping {
		if p.Received > 0 {
			fmt.Printf("ping %-10s avg %.1f ms, loss %.0f%%, jitter %.1f ms, %d/%d\n", p.Host, p.AvgMs, p.LossPercent, p.JitterMs, p.Received, p.Sent)
		} else {
			fmt.Printf("ping %-10s no reply (%s)\n", p.Host, p.Error)
		}
	}
	for _, d := range res.DNS {
		if d.Error == "" {
			fmt.Printf("dns  %-16s %.0f ms, %d addr\n", d.Host, d.DurationMs, len(d.Addresses))
		} else {
			fmt.Printf("dns  %-16s FAIL: %s\n", d.Host, d.Error)
		}
	}
	for _, t := range res.TCP {
		if t.OK {
			fmt.Printf("tcp  %-20s OK %.0f ms\n", t.Target, t.DurationMs)
		} else {
			fmt.Printf("tcp  %-20s FAIL: %s\n", t.Target, t.Error)
		}
	}
	if res.Speed.Skipped {
		if res.Speed.SkipReason != "" {
			fmt.Println("speed: skipped (" + res.Speed.SkipReason + ")")
		} else {
			fmt.Println("speed: skipped (-skip-speed)")
		}
	} else {
		if res.Speed.DownloadBytes > 0 {
			fmt.Printf("down %.1f Mbit/s (%.1f MB in %.1fs)\n", res.Speed.DownloadMbps, float64(res.Speed.DownloadBytes)/(1<<20), res.Speed.DownloadSeconds)
		} else {
			fmt.Printf("down: not measured (%s)\n", res.Speed.DownloadError)
		}
		if res.Speed.UploadBytes > 0 {
			fmt.Printf("up   %.1f Mbit/s (%.1f MB in %.1fs)\n", res.Speed.UploadMbps, float64(res.Speed.UploadBytes)/(1<<20), res.Speed.UploadSeconds)
		} else {
			fmt.Printf("up: not measured (%s)\n", res.Speed.UploadError)
		}
	}
	bq := res.Bufferbloat
	if bq.Sufficient {
		fmt.Printf("bufferbloat (%s to %s): idle %.1f ms; download %.1f ms; upload %.1f ms\n", bq.ProbeProtocol, bq.ProbeTarget, bq.Idle.MedianMs, bq.DuringDownload.MedianMs, bq.DuringUpload.MedianMs)
		if bq.DownloadDeltaMs != nil {
			fmt.Printf("  download delta: %+.1f ms (%s)\n", *bq.DownloadDeltaMs, netcheck.BufferbloatLabel(*bq.DownloadDeltaMs))
		}
		if bq.UploadDeltaMs != nil {
			fmt.Printf("  upload delta:   %+.1f ms (%s)\n", *bq.UploadDeltaMs, netcheck.BufferbloatLabel(*bq.UploadDeltaMs))
		}
	} else {
		fmt.Printf("bufferbloat: insufficient data (%s)\n", bq.Note)
	}
	for _, p := range res.Problems {
		fmt.Println("note:", p)
	}
	if *out != "" {
		html, err := netcheck.RenderHTML(res, version)
		if err != nil {
			fmt.Fprintln(os.Stderr, "render report:", err)
			return 1
		}
		if err := os.WriteFile(*out, html, 0o600); err != nil {
			fmt.Fprintln(os.Stderr, "write report:", err)
			return 1
		}
		fmt.Println("HTML:", *out)
	}
	if *jsonOut != "" {
		data, err := json.MarshalIndent(res, "", "  ")
		if err != nil {
			fmt.Fprintln(os.Stderr, "encode json:", err)
			return 1
		}
		if err := os.WriteFile(*jsonOut, append(data, '\n'), 0o600); err != nil {
			fmt.Fprintln(os.Stderr, "write json:", err)
			return 1
		}
		fmt.Println("JSON:", *jsonOut)
	}
	return 0
}
