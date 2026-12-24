package smartinfo_test

import (
	"fmt"
	"path/filepath"

	"github.com/martiyanov/diagnorium-go/internal/smartinfo"
)

// ExampleParseFile shows the intended CLI/GUI import path: read a DiskInfo.txt
// written by CrystalDiskInfo /CopyExit, then read optional fields through
// pointers so "unknown" is not displayed as zero.
func ExampleParseFile() {
	disks, err := smartinfo.ParseFile(filepath.Join("testdata", "two_disks.txt"))
	if err != nil {
		fmt.Println("error:", err)
		return
	}
	for _, d := range disks {
		temp := "unknown"
		if d.TemperatureC != nil {
			temp = fmt.Sprintf("%d C", *d.TemperatureC)
		}
		hours := "unknown"
		if d.PowerOnHours != nil {
			hours = fmt.Sprintf("%d h", *d.PowerOnHours)
		}
		fmt.Printf("%d. %s: health=%s, temperature=%s, power-on hours=%s\n",
			d.Number, d.Model, d.Health, temp, hours)
	}
	// Output:
	// 1. Samsung SSD 860 EVO 500GB: health=good, temperature=36 C, power-on hours=12958 h
	// 2. WDC WD10EZEX-08WN4A0: health=warning, temperature=41 C, power-on hours=21055 h
}
