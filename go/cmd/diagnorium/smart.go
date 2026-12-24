package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"github.com/martiyanov/diagnorium-go/internal/smartinfo"
)

func runSmart(args []string) int {
	fs := flag.NewFlagSet("diagnorium smart", flag.ContinueOnError)
	from := fs.String("from", "", "DiskInfo.txt saved by CrystalDiskInfo (/Copy or /CopyExit)")
	outPath := fs.String("out", "diagnorium-smart.json", "output JSON path")
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "Usage: diagnorium smart -from DiskInfo.txt [-out FILE]")
		fmt.Fprintln(fs.Output(), "Reads a CrystalDiskInfo plain-text report locally; does not run CrystalDiskInfo.")
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *from == "" {
		fmt.Fprintln(os.Stderr, "укажите -from DiskInfo.txt")
		fs.Usage()
		return 2
	}
	rep, err := smartinfo.ParseReportFile(*from)
	if err != nil {
		fmt.Fprintln(os.Stderr, "parse CrystalDiskInfo report:", err)
		return 1
	}
	data, err := json.MarshalIndent(rep, "", "  ")
	if err != nil {
		fmt.Fprintln(os.Stderr, "encode SMART report:", err)
		return 1
	}
	if err := os.WriteFile(*outPath, append(data, '\n'), 0o600); err != nil {
		fmt.Fprintln(os.Stderr, "write SMART JSON:", err)
		return 1
	}
	fmt.Printf("CrystalDiskInfo: %s %s (дисков: %d)\n", rep.Product, rep.Version, len(rep.Disks))
	for _, d := range rep.Disks {
		temp := "н/д"
		if d.TemperatureC != nil {
			temp = fmt.Sprintf("%d °C", *d.TemperatureC)
		}
		hours := "н/д"
		if d.PowerOnHours != nil {
			hours = fmt.Sprintf("%d ч", *d.PowerOnHours)
		}
		fmt.Printf("  %02d %s — health=%s, температура=%s, наработка=%s, атрибутов=%d\n", d.Number, d.Model, d.Health, temp, hours, len(d.Attributes))
	}
	fmt.Printf("JSON: %s\n", *outPath)
	return 0
}
