package smartinfo

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"unicode/utf16"
)

func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	return data
}

func wantString(t *testing.T, field, got, want string) {
	t.Helper()
	if got != want {
		t.Errorf("%s = %q, want %q", field, got, want)
	}
}

func wantInt(t *testing.T, field string, got *int, want int) {
	t.Helper()
	if got == nil {
		t.Errorf("%s = nil, want %d", field, want)
		return
	}
	if *got != want {
		t.Errorf("%s = %d, want %d", field, *got, want)
	}
}

func wantInt64(t *testing.T, field string, got *int64, want int64) {
	t.Helper()
	if got == nil {
		t.Errorf("%s = nil, want %d", field, want)
		return
	}
	if *got != want {
		t.Errorf("%s = %d, want %d", field, *got, want)
	}
}

func wantUint64(t *testing.T, field string, got *uint64, want uint64) {
	t.Helper()
	if got == nil {
		t.Errorf("%s = nil, want %d", field, want)
		return
	}
	if *got != want {
		t.Errorf("%s = %d, want %d", field, *got, want)
	}
}

func wantFloat64(t *testing.T, field string, got *float64, want float64) {
	t.Helper()
	if got == nil {
		t.Errorf("%s = nil, want %v", field, want)
		return
	}
	if *got != want {
		t.Errorf("%s = %v, want %v", field, *got, want)
	}
}

func wantNoInt(t *testing.T, field string, got *int) {
	t.Helper()
	if got != nil {
		t.Errorf("%s = %d, want nil (unknown)", field, *got)
	}
}

func wantNoInt64(t *testing.T, field string, got *int64) {
	t.Helper()
	if got != nil {
		t.Errorf("%s = %d, want nil (unknown)", field, *got)
	}
}

func wantNoUint64(t *testing.T, field string, got *uint64) {
	t.Helper()
	if got != nil {
		t.Errorf("%s = %d, want nil", field, *got)
	}
}

// TestParseTwoDisksFixture is the primary realistic fixture: two SATA disks,
// one Good and one Warning (printed by CrystalDiskInfo as "Caution").
func TestParseTwoDisksFixture(t *testing.T) {
	data := readFixture(t, "two_disks.txt")

	rep, err := ParseReport(data)
	if err != nil {
		t.Fatalf("ParseReport: %v", err)
	}
	wantString(t, "Report.Product", rep.Product, "CrystalDiskInfo 9.9.2 (C) 2008-2026 hiyohiyo")
	wantString(t, "Report.Version", rep.Version, "9.9.2")
	wantString(t, "Report.OS", rep.OS, "Windows 11 Pro 25H2 [10.0 Build 26200] (x64)")
	wantString(t, "Report.Date", rep.Date, "2026/08/30 9:42:20")
	if len(rep.Disks) != 2 {
		t.Fatalf("got %d disks, want 2", len(rep.Disks))
	}

	disks, err := Parse(data)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if !reflect.DeepEqual(disks, rep.Disks) {
		t.Errorf("Parse and ParseReport returned different disks")
	}

	good := rep.Disks[0]
	if good.Number != 1 {
		t.Errorf("disk 1 Number = %d, want 1", good.Number)
	}
	wantString(t, "disk1.Model", good.Model, "Samsung SSD 860 EVO 500GB")
	wantString(t, "disk1.Firmware", good.Firmware, "RVT04B6Q")
	wantString(t, "disk1.Serial", good.Serial, "S3Z9NB0K123456A")
	wantString(t, "disk1.Interface", good.Interface, "Serial ATA")
	wantString(t, "disk1.Capacity", good.Capacity, "500.1 GB (8.4/137.4/500.1/500.1)")
	wantFloat64(t, "disk1.CapacityGB", good.CapacityGB, 500.1)
	if good.Health != HealthGood {
		t.Errorf("disk1.Health = %q, want %q", good.Health, HealthGood)
	}
	wantString(t, "disk1.HealthRaw", good.HealthRaw, "Good (98 %)")
	wantInt(t, "disk1.LifePercent", good.LifePercent, 98)
	wantInt(t, "disk1.TemperatureC", good.TemperatureC, 36)
	wantInt64(t, "disk1.PowerOnHours", good.PowerOnHours, 12958)
	wantInt64(t, "disk1.PowerOnCount", good.PowerOnCount, 2180)
	wantInt64(t, "disk1.HostReadsGB", good.HostReadsGB, 18422)
	wantInt64(t, "disk1.HostWritesGB", good.HostWritesGB, 21107)

	if len(good.Attributes) != 7 {
		t.Fatalf("disk1 attributes = %d, want 7", len(good.Attributes))
	}
	a := good.Attributes[0]
	wantString(t, "disk1.attr[0].ID", a.ID, "05")
	wantString(t, "disk1.attr[0].Name", a.Name, "Reallocated Sector Count")
	wantString(t, "disk1.attr[0].RawHex", a.RawHex, "000000000000")
	wantUint64(t, "disk1.attr[0].RawValue", a.RawValue, 0)
	wantInt(t, "disk1.attr[0].Current", a.Current, 98)
	wantInt(t, "disk1.attr[0].Worst", a.Worst, 98)
	wantInt(t, "disk1.attr[0].Threshold", a.Threshold, 10)

	a = good.Attributes[1]
	wantString(t, "disk1.attr[1].ID", a.ID, "09")
	wantString(t, "disk1.attr[1].Name", a.Name, "Power-on Hours")
	wantString(t, "disk1.attr[1].RawHex", a.RawHex, "00000000329E")
	wantUint64(t, "disk1.attr[1].RawValue", a.RawValue, 12958)
	wantInt(t, "disk1.attr[1].Current", a.Current, 97)
	wantInt(t, "disk1.attr[1].Worst", a.Worst, 97)
	// "__0" is a printed zero, not a missing threshold.
	wantInt(t, "disk1.attr[1].Threshold", a.Threshold, 0)

	a = good.Attributes[4]
	wantString(t, "disk1.attr[4].ID", a.ID, "C2")
	wantString(t, "disk1.attr[4].Name", a.Name, "Temperature")
	wantString(t, "disk1.attr[4].RawHex", a.RawHex, "000000000024")
	wantUint64(t, "disk1.attr[4].RawValue", a.RawValue, 36)
	wantInt(t, "disk1.attr[4].Current", a.Current, 36)
	wantInt(t, "disk1.attr[4].Worst", a.Worst, 52)
	wantInt(t, "disk1.attr[4].Threshold", a.Threshold, 0)

	a = good.Attributes[6]
	wantString(t, "disk1.attr[6].ID", a.ID, "F1")
	wantString(t, "disk1.attr[6].Name", a.Name, "Total LBAs Written")
	wantString(t, "disk1.attr[6].RawHex", a.RawHex, "000A3734EEF4")
	wantUint64(t, "disk1.attr[6].RawValue", a.RawValue, 43875888884)
	wantInt(t, "disk1.attr[6].Current", a.Current, 99)
	wantInt(t, "disk1.attr[6].Worst", a.Worst, 99)
	wantInt(t, "disk1.attr[6].Threshold", a.Threshold, 0)

	warning := rep.Disks[1]
	if warning.Number != 2 {
		t.Errorf("disk 2 Number = %d, want 2", warning.Number)
	}
	wantString(t, "disk2.Model", warning.Model, "WDC WD10EZEX-08WN4A0")
	wantString(t, "disk2.Firmware", warning.Firmware, "01.01A01")
	wantString(t, "disk2.Serial", warning.Serial, "WD-WCC6Y0ABCDEF")
	wantString(t, "disk2.Interface", warning.Interface, "Serial ATA")
	wantString(t, "disk2.Capacity", warning.Capacity, "1000.2 GB (8.4/137.4/1000.2/1000.2)")
	wantFloat64(t, "disk2.CapacityGB", warning.CapacityGB, 1000.2)
	if warning.Health != HealthWarning {
		t.Errorf("disk2.Health = %q, want %q", warning.Health, HealthWarning)
	}
	wantString(t, "disk2.HealthRaw", warning.HealthRaw, "Caution (0 %)")
	wantInt(t, "disk2.LifePercent", warning.LifePercent, 0)
	wantInt(t, "disk2.TemperatureC", warning.TemperatureC, 41)
	wantInt64(t, "disk2.PowerOnHours", warning.PowerOnHours, 21055)
	wantInt64(t, "disk2.PowerOnCount", warning.PowerOnCount, 4120)
	// This HDD does not print Host Reads / Host Writes: they must stay unknown.
	wantNoInt64(t, "disk2.HostReadsGB", warning.HostReadsGB)
	wantNoInt64(t, "disk2.HostWritesGB", warning.HostWritesGB)

	if len(warning.Attributes) != 11 {
		t.Fatalf("disk2 attributes = %d, want 11 (must not include disk1 rows or IDENTIFY data)", len(warning.Attributes))
	}
	a = warning.Attributes[3]
	wantString(t, "disk2.attr[3].ID", a.ID, "05")
	wantString(t, "disk2.attr[3].Name", a.Name, "Reallocated Sector Count")
	wantString(t, "disk2.attr[3].RawHex", a.RawHex, "0000000000A8")
	wantUint64(t, "disk2.attr[3].RawValue", a.RawValue, 168)
	wantInt(t, "disk2.attr[3].Current", a.Current, 100)
	wantInt(t, "disk2.attr[3].Worst", a.Worst, 100)
	wantInt(t, "disk2.attr[3].Threshold", a.Threshold, 10)

	a = warning.Attributes[8]
	wantString(t, "disk2.attr[8].ID", a.ID, "C2")
	wantString(t, "disk2.attr[8].RawHex", a.RawHex, "000000000029")
	wantUint64(t, "disk2.attr[8].RawValue", a.RawValue, 41)

	a = warning.Attributes[9]
	wantString(t, "disk2.attr[9].ID", a.ID, "C5")
	wantString(t, "disk2.attr[9].Name", a.Name, "Current Pending Sector Count")
	wantUint64(t, "disk2.attr[9].RawValue", a.RawValue, 8)

	for _, a := range warning.Attributes {
		if a.ID == "F1" {
			t.Errorf("disk2 contains disk1's F1 attribute")
		}
	}
}

func TestParseNVMeFixture(t *testing.T) {
	rep, err := ParseReport(readFixture(t, "nvme.txt"))
	if err != nil {
		t.Fatalf("ParseReport: %v", err)
	}
	if len(rep.Disks) != 1 {
		t.Fatalf("got %d disks, want 1", len(rep.Disks))
	}
	d := rep.Disks[0]
	if d.Number != 1 {
		t.Errorf("Number = %d, want 1", d.Number)
	}
	wantString(t, "Model", d.Model, "SAMSUNG MZVLB256HAHQ-000L7")
	wantString(t, "Firmware", d.Firmware, "1L2QEXD7")
	wantString(t, "Serial", d.Serial, "S41GNX2M00000001")
	wantString(t, "Interface", d.Interface, "NVM Express")
	wantString(t, "Capacity", d.Capacity, "256.0 GB")
	wantFloat64(t, "CapacityGB", d.CapacityGB, 256.0)
	if d.Health != HealthGood {
		t.Errorf("Health = %q, want %q", d.Health, HealthGood)
	}
	wantString(t, "HealthRaw", d.HealthRaw, "Good (92 %)")
	wantInt(t, "LifePercent", d.LifePercent, 92)
	wantInt(t, "TemperatureC", d.TemperatureC, 37)
	wantInt64(t, "PowerOnHours", d.PowerOnHours, 5983)
	wantInt64(t, "PowerOnCount", d.PowerOnCount, 3040)
	wantInt64(t, "HostReadsGB", d.HostReadsGB, 20272)
	wantInt64(t, "HostWritesGB", d.HostWritesGB, 22442)

	// 8 rows: the IDENTIFY_DEVICE and SMART_NVME hex dumps must not be parsed.
	if len(d.Attributes) != 8 {
		t.Fatalf("attributes = %d, want 8", len(d.Attributes))
	}
	a := d.Attributes[0]
	wantString(t, "attr[0].ID", a.ID, "01")
	wantString(t, "attr[0].Name", a.Name, "Critical Warning")
	wantString(t, "attr[0].RawHex", a.RawHex, "000000000000")
	wantUint64(t, "attr[0].RawValue", a.RawValue, 0)
	// NVMe rows have no current/worst/threshold columns.
	wantNoInt(t, "attr[0].Current", a.Current)
	wantNoInt(t, "attr[0].Worst", a.Worst)
	wantNoInt(t, "attr[0].Threshold", a.Threshold)

	a = d.Attributes[1]
	wantString(t, "attr[1].Name", a.Name, "Composite Temperature")
	wantUint64(t, "attr[1].RawValue", a.RawValue, 310)

	a = d.Attributes[4]
	wantString(t, "attr[4].ID", a.ID, "05")
	wantString(t, "attr[4].Name", a.Name, "Percentage Used")
	wantUint64(t, "attr[4].RawValue", a.RawValue, 8)

	a = d.Attributes[5]
	wantString(t, "attr[5].ID", a.ID, "0C")
	wantUint64(t, "attr[5].RawValue", a.RawValue, 5983)

	a = d.Attributes[7]
	wantString(t, "attr[7].ID", a.ID, "0F")
	wantString(t, "attr[7].Name", a.Name, "Number of Error Information Log Entries")
	wantUint64(t, "attr[7].RawValue", a.RawValue, 10732)
}

// TestParseUnknownsFixture checks that "unknown" never collapses to zero and
// that a genuine zero stays a non-nil pointer.
func TestParseUnknownsFixture(t *testing.T) {
	rep, err := ParseReport(readFixture(t, "unknowns.txt"))
	if err != nil {
		t.Fatalf("ParseReport: %v", err)
	}
	if len(rep.Disks) != 2 {
		t.Fatalf("got %d disks, want 2", len(rep.Disks))
	}

	zero := rep.Disks[0]
	wantString(t, "zero.Model", zero.Model, "Zero Values Disk")
	wantString(t, "zero.Firmware", zero.Firmware, "ZERO-FW-1.0")
	wantString(t, "zero.Serial", zero.Serial, "ZERO000000000001")
	wantString(t, "zero.Interface", zero.Interface, "Serial ATA")
	wantString(t, "zero.Capacity", zero.Capacity, "128.0 GB")
	wantFloat64(t, "zero.CapacityGB", zero.CapacityGB, 128.0)
	if zero.Health != HealthUnknown {
		t.Errorf("zero.Health = %q, want %q", zero.Health, HealthUnknown)
	}
	wantString(t, "zero.HealthRaw", zero.HealthRaw, "Unknown")
	wantNoInt(t, "zero.LifePercent", zero.LifePercent)
	// Every one of these was explicitly reported as 0 and must be non-nil.
	wantInt(t, "zero.TemperatureC", zero.TemperatureC, 0)
	wantInt64(t, "zero.PowerOnHours", zero.PowerOnHours, 0)
	wantInt64(t, "zero.PowerOnCount", zero.PowerOnCount, 0)
	wantInt64(t, "zero.HostReadsGB", zero.HostReadsGB, 0)
	wantInt64(t, "zero.HostWritesGB", zero.HostWritesGB, 0)
	if len(zero.Attributes) != 2 {
		t.Fatalf("zero.Attributes = %d, want 2", len(zero.Attributes))
	}
	wantUint64(t, "zero.attr[0].RawValue", zero.Attributes[0].RawValue, 0)

	missing := rep.Disks[1]
	if missing.Number != 2 {
		t.Errorf("missing.Number = %d, want 2", missing.Number)
	}
	// No "Model :" line: the name comes from the "(02) Missing Values Disk"
	// header.
	wantString(t, "missing.Model", missing.Model, "Missing Values Disk")
	// Placeholders and a masked serial are treated as absent.
	wantString(t, "missing.Firmware", missing.Firmware, "")
	wantString(t, "missing.Serial", missing.Serial, "")
	wantString(t, "missing.Interface", missing.Interface, "")
	wantString(t, "missing.Capacity", missing.Capacity, "240.0 GB")
	wantFloat64(t, "missing.CapacityGB", missing.CapacityGB, 240.0)
	if missing.Health != HealthGood {
		t.Errorf("missing.Health = %q, want %q", missing.Health, HealthGood)
	}
	wantString(t, "missing.HealthRaw", missing.HealthRaw, "Good")
	wantNoInt(t, "missing.LifePercent", missing.LifePercent)
	wantNoInt(t, "missing.TemperatureC", missing.TemperatureC)
	wantNoInt64(t, "missing.PowerOnHours", missing.PowerOnHours)
	wantNoInt64(t, "missing.PowerOnCount", missing.PowerOnCount)
	wantNoInt64(t, "missing.HostReadsGB", missing.HostReadsGB)
	wantNoInt64(t, "missing.HostWritesGB", missing.HostWritesGB)
	if missing.Attributes != nil {
		t.Errorf("missing.Attributes = %v, want nil", missing.Attributes)
	}
}

func checkRussianReport(t *testing.T, rep Report) {
	t.Helper()
	wantString(t, "Report.Product", rep.Product, "CrystalDiskInfo 9.9.2 (C) 2008-2026 hiyohiyo")
	wantString(t, "Report.Version", rep.Version, "9.9.2")
	wantString(t, "Report.OS", rep.OS, "Windows 11 Pro 25H2 [10.0 Build 26200] (x64)")
	wantString(t, "Report.Date", rep.Date, "2026/08/30 9:42:20")
	if len(rep.Disks) != 2 {
		t.Fatalf("got %d disks, want 2", len(rep.Disks))
	}

	good := rep.Disks[0]
	wantString(t, "good.Model", good.Model, "GOOD SSD 500GB")
	wantString(t, "good.Firmware", good.Firmware, "RVT04B6Q")
	wantString(t, "good.Serial", good.Serial, "S3Z9NB0K123456A")
	wantString(t, "good.Interface", good.Interface, "Serial ATA")
	wantString(t, "good.Capacity", good.Capacity, "500.1 GB (8.4/137.4/500.1/500.1)")
	wantFloat64(t, "good.CapacityGB", good.CapacityGB, 500.1)
	if good.Health != HealthGood {
		t.Errorf("good.Health = %q, want %q", good.Health, HealthGood)
	}
	wantString(t, "good.HealthRaw", good.HealthRaw, "Хорошо (98 %)")
	wantInt(t, "good.LifePercent", good.LifePercent, 98)
	wantInt(t, "good.TemperatureC", good.TemperatureC, 36)
	wantInt64(t, "good.PowerOnHours", good.PowerOnHours, 12958)
	wantInt64(t, "good.PowerOnCount", good.PowerOnCount, 2180)
	wantInt64(t, "good.HostReadsGB", good.HostReadsGB, 18422)
	wantInt64(t, "good.HostWritesGB", good.HostWritesGB, 21107)
	if len(good.Attributes) != 3 {
		t.Fatalf("good.Attributes = %d, want 3", len(good.Attributes))
	}
	wantString(t, "good.attr[0].ID", good.Attributes[0].ID, "05")
	wantString(t, "good.attr[0].Name", good.Attributes[0].Name, "Переназначенные сектора")
	wantString(t, "good.attr[0].RawHex", good.Attributes[0].RawHex, "000000000000")
	wantInt(t, "good.attr[0].Current", good.Attributes[0].Current, 100)
	wantInt(t, "good.attr[0].Worst", good.Attributes[0].Worst, 100)
	wantInt(t, "good.attr[0].Threshold", good.Attributes[0].Threshold, 10)
	wantString(t, "good.attr[1].Name", good.Attributes[1].Name, "Наработка")
	wantUint64(t, "good.attr[1].RawValue", good.Attributes[1].RawValue, 12958)

	warning := rep.Disks[1]
	wantString(t, "warning.Model", warning.Model, "WARN HDD 1000GB")
	wantString(t, "warning.Firmware", warning.Firmware, "01.01A01")
	wantString(t, "warning.Serial", warning.Serial, "WD-WCC6Y0ABCDEF")
	wantFloat64(t, "warning.CapacityGB", warning.CapacityGB, 1000.2)
	if warning.Health != HealthWarning {
		t.Errorf("warning.Health = %q, want %q", warning.Health, HealthWarning)
	}
	wantString(t, "warning.HealthRaw", warning.HealthRaw, "Тревога! (0 %)")
	wantInt(t, "warning.LifePercent", warning.LifePercent, 0)
	wantInt(t, "warning.TemperatureC", warning.TemperatureC, 41)
	wantInt64(t, "warning.PowerOnHours", warning.PowerOnHours, 21055)
	wantInt64(t, "warning.PowerOnCount", warning.PowerOnCount, 4120)
	wantNoInt64(t, "warning.HostReadsGB", warning.HostReadsGB)
	wantNoInt64(t, "warning.HostWritesGB", warning.HostWritesGB)
	if len(warning.Attributes) != 4 {
		t.Fatalf("warning.Attributes = %d, want 4", len(warning.Attributes))
	}
	wantString(t, "warning.attr[3].Name", warning.Attributes[3].Name, "Нестабильные сектора")
	wantUint64(t, "warning.attr[3].RawValue", warning.Attributes[3].RawValue, 8)
}

func utf16WithBOM(s string, littleEndian bool) []byte {
	units := utf16.Encode([]rune(s))
	out := make([]byte, 0, 2+2*len(units))
	if littleEndian {
		out = append(out, 0xFF, 0xFE)
	} else {
		out = append(out, 0xFE, 0xFF)
	}
	for _, u := range units {
		if littleEndian {
			out = append(out, byte(u), byte(u>>8))
		} else {
			out = append(out, byte(u>>8), byte(u))
		}
	}
	return out
}

// TestRussianEncodingVariants covers Russian labels/statuses and the accepted
// encodings: Windows-1251 ("ANSI"), UTF-8 with BOM and UTF-16 with BOM.
func TestRussianEncodingVariants(t *testing.T) {
	ansi := readFixture(t, "russian_cp1251.txt")
	utf8Text := decodeCP1251(ansi) // the fixture text as UTF-8, still CRLF

	variants := []struct {
		name string
		data []byte
	}{
		{"cp1251+crlf", ansi},
		{"utf8+bom+crlf", append([]byte{0xEF, 0xBB, 0xBF}, []byte(utf8Text)...)},
		{"utf8+bom+lf", append([]byte{0xEF, 0xBB, 0xBF}, []byte(strings.ReplaceAll(utf8Text, "\r\n", "\n"))...)},
		{"utf16le+bom", utf16WithBOM(utf8Text, true)},
		{"utf16be+bom", utf16WithBOM(utf8Text, false)},
	}
	for _, tt := range variants {
		t.Run(tt.name, func(t *testing.T) {
			rep, err := ParseReport(tt.data)
			if err != nil {
				t.Fatalf("ParseReport: %v", err)
			}
			checkRussianReport(t, rep)
		})
	}
}

// TestLineEndingBOMAndSpacingVariants feeds the English two-disk fixture in
// several real-world shapes: CRLF, lone CR, UTF-8 BOM, doubled blank lines,
// trailing whitespace and surrounding noise.
func TestLineEndingBOMAndSpacingVariants(t *testing.T) {
	raw := string(readFixture(t, "two_disks.txt"))
	addTrailingSpace := func(s string) string {
		lines := strings.Split(s, "\n")
		for i := range lines {
			lines[i] += " \t "
		}
		return strings.Join(lines, "\n")
	}

	variants := []struct {
		name string
		text string
	}{
		{"lf", raw},
		{"crlf", strings.ReplaceAll(raw, "\n", "\r\n")},
		{"cr-only", strings.ReplaceAll(raw, "\n", "\r")},
		{"utf8-bom", "\uFEFF" + raw},
		{"utf8-bom+crlf", "\uFEFF" + strings.ReplaceAll(raw, "\n", "\r\n")},
		{"double-spaced", strings.ReplaceAll(raw, "\n", "\n\n")},
		{"trailing-space", addTrailingSpace(raw)},
		{"noise-around", "some noise before the report\n\n" + raw + "\nnoise after the report\n"},
	}
	for _, tt := range variants {
		t.Run(tt.name, func(t *testing.T) {
			rep, err := ParseReport([]byte(tt.text))
			if err != nil {
				t.Fatalf("ParseReport: %v", err)
			}
			wantString(t, "Report.Product", rep.Product, "CrystalDiskInfo 9.9.2 (C) 2008-2026 hiyohiyo")
			wantString(t, "Report.OS", rep.OS, "Windows 11 Pro 25H2 [10.0 Build 26200] (x64)")
			wantString(t, "Report.Date", rep.Date, "2026/08/30 9:42:20")
			if len(rep.Disks) != 2 {
				t.Fatalf("got %d disks, want 2", len(rep.Disks))
			}
			wantString(t, "disk1.Model", rep.Disks[0].Model, "Samsung SSD 860 EVO 500GB")
			if rep.Disks[0].Health != HealthGood {
				t.Errorf("disk1.Health = %q, want good", rep.Disks[0].Health)
			}
			if len(rep.Disks[0].Attributes) != 7 {
				t.Errorf("disk1 attributes = %d, want 7", len(rep.Disks[0].Attributes))
			}
			wantInt(t, "disk1.TemperatureC", rep.Disks[0].TemperatureC, 36)
			wantString(t, "disk2.Model", rep.Disks[1].Model, "WDC WD10EZEX-08WN4A0")
			if rep.Disks[1].Health != HealthWarning {
				t.Errorf("disk2.Health = %q, want warning", rep.Disks[1].Health)
			}
			if len(rep.Disks[1].Attributes) != 11 {
				t.Errorf("disk2 attributes = %d, want 11", len(rep.Disks[1].Attributes))
			}
		})
	}
}

// TestFallbackWithoutDiskHeaders covers compact exports that lack the
// rule-bounded "(NN) MODEL" headers. Disk numbering is then sequential.
func TestFallbackWithoutDiskHeaders(t *testing.T) {
	doc := `CrystalDiskInfo 9.9.2 (C) 2008-2026 hiyohiyo
    OS : Windows 11 Pro 25H2 [10.0 Build 26200] (x64)
  Date : 2026/11/02 7:15:00

           Model : Compact Disk One
        Firmware : FW-ONE
   Serial Number : SN-ONE
       Disk Size : 120.0 GB
  Power On Hours : 10 hours
     Temperature : 31 C (88 F)
   Health Status : Good (99 %)

           Model : Compact Disk Two
        Firmware : FW-TWO
   Serial Number : SN-TWO
       Disk Size : 240.0 GB
  Power On Hours : Unknown
     Temperature : 42 C (108 F)
   Health Status : Caution (5 %)
`
	rep, err := ParseReport([]byte(doc))
	if err != nil {
		t.Fatalf("ParseReport: %v", err)
	}
	wantString(t, "Report.Version", rep.Version, "9.9.2")
	wantString(t, "Report.OS", rep.OS, "Windows 11 Pro 25H2 [10.0 Build 26200] (x64)")
	wantString(t, "Report.Date", rep.Date, "2026/11/02 7:15:00")
	if len(rep.Disks) != 2 {
		t.Fatalf("got %d disks, want 2", len(rep.Disks))
	}
	one, two := rep.Disks[0], rep.Disks[1]
	if one.Number != 1 || two.Number != 2 {
		t.Errorf("sequential Numbers = %d, %d; want 1, 2", one.Number, two.Number)
	}
	wantString(t, "one.Model", one.Model, "Compact Disk One")
	wantString(t, "one.Firmware", one.Firmware, "FW-ONE")
	wantString(t, "one.Serial", one.Serial, "SN-ONE")
	wantFloat64(t, "one.CapacityGB", one.CapacityGB, 120.0)
	wantInt(t, "one.TemperatureC", one.TemperatureC, 31)
	wantInt64(t, "one.PowerOnHours", one.PowerOnHours, 10)
	if one.Health != HealthGood {
		t.Errorf("one.Health = %q, want good", one.Health)
	}
	wantInt(t, "one.LifePercent", one.LifePercent, 99)
	if one.Attributes != nil {
		t.Errorf("one.Attributes = %v, want nil", one.Attributes)
	}

	wantString(t, "two.Model", two.Model, "Compact Disk Two")
	wantFloat64(t, "two.CapacityGB", two.CapacityGB, 240.0)
	wantInt(t, "two.TemperatureC", two.TemperatureC, 42)
	wantNoInt64(t, "two.PowerOnHours", two.PowerOnHours)
	if two.Health != HealthWarning {
		t.Errorf("two.Health = %q, want warning", two.Health)
	}
	wantInt(t, "two.LifePercent", two.LifePercent, 5)
}

// TestAttributeVendorFormats covers SATA raw widths (6/7/8/9 bytes), NVMe
// rows, one-stat vendor rows, "---" thresholds, extra spaces and invalid rows
// that must be skipped rather than abort the table.
func TestAttributeVendorFormats(t *testing.T) {
	doc := `----------------------------------------------------------------------------
CrystalDiskInfo 9.9.2 (C) 2008-2026 hiyohiyo
----------------------------------------------------------------------------

----------------------------------------------------------------------------
 (01) Attribute Format Test
----------------------------------------------------------------------------
           Model : Attribute Format Test
       Disk Size : 1.0 GB
   Health Status : Unknown

-- S.M.A.R.T. --------------------------------------------------------------
ID Cur Wor Thr RawValues(6) Attribute Name
01 100 100 _10 00000000000000 Vendor Raw Seven
02 100 100 _20 0000000000000000 Vendor Raw Eight
03 _50 _50 _10 000000000000 Standard Six
04 200 200 --- 000000000000 Missing Threshold
05 0000000000AB NVMe Style Row
06 100 100 _10 FFFFFFFFFFFFFFFFFF Vendor Nine Byte
07 100 0000000000000000 JMicron One Stat
08 _99 _99 __0 000000000000 Name With  Several   Spaces
09 100 100 __0 000000000000
0A 100 100 __0 000000000000 12345
0B 100 100 __0 00 00 00 00 00 00 Spaced Raw Not Parsed
`
	disks, err := Parse([]byte(doc))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(disks) != 1 {
		t.Fatalf("got %d disks, want 1", len(disks))
	}
	attrs := disks[0].Attributes

	var ids []string
	for _, a := range attrs {
		ids = append(ids, a.ID)
	}
	wantIDs := []string{"01", "02", "03", "04", "05", "06", "07", "08", "0A"}
	if !reflect.DeepEqual(ids, wantIDs) {
		t.Fatalf("attribute IDs = %v, want %v", ids, wantIDs)
	}

	a := attrs[0]
	wantString(t, "attr01.RawHex", a.RawHex, "00000000000000")
	wantUint64(t, "attr01.RawValue", a.RawValue, 0)
	wantInt(t, "attr01.Current", a.Current, 100)
	wantInt(t, "attr01.Worst", a.Worst, 100)
	wantInt(t, "attr01.Threshold", a.Threshold, 10)
	wantString(t, "attr01.Name", a.Name, "Vendor Raw Seven")

	a = attrs[1]
	wantString(t, "attr02.RawHex", a.RawHex, "0000000000000000")
	wantUint64(t, "attr02.RawValue", a.RawValue, 0)
	wantString(t, "attr02.Name", a.Name, "Vendor Raw Eight")

	a = attrs[2]
	wantInt(t, "attr03.Current", a.Current, 50)
	wantInt(t, "attr03.Worst", a.Worst, 50)
	wantInt(t, "attr03.Threshold", a.Threshold, 10)

	a = attrs[3]
	wantInt(t, "attr04.Current", a.Current, 200)
	wantInt(t, "attr04.Worst", a.Worst, 200)
	wantNoInt(t, "attr04.Threshold", a.Threshold) // printed as "---"

	a = attrs[4]
	wantString(t, "attr05.RawHex", a.RawHex, "0000000000AB")
	wantUint64(t, "attr05.RawValue", a.RawValue, 171)
	wantNoInt(t, "attr05.Current", a.Current)
	wantNoInt(t, "attr05.Worst", a.Worst)
	wantNoInt(t, "attr05.Threshold", a.Threshold)
	wantString(t, "attr05.Name", a.Name, "NVMe Style Row")

	a = attrs[5]
	wantString(t, "attr06.RawHex", a.RawHex, "FFFFFFFFFFFFFFFFFF")
	// 9 raw bytes do not fit in uint64; RawHex is still preserved.
	wantNoUint64(t, "attr06.RawValue", a.RawValue)
	wantInt(t, "attr06.Current", a.Current, 100)

	a = attrs[6]
	wantInt(t, "attr07.Current", a.Current, 100)
	wantNoInt(t, "attr07.Worst", a.Worst)
	wantNoInt(t, "attr07.Threshold", a.Threshold)
	wantString(t, "attr07.RawHex", a.RawHex, "0000000000000000")
	wantUint64(t, "attr07.RawValue", a.RawValue, 0)

	a = attrs[7]
	wantString(t, "attr08.Name", a.Name, "Name With Several Spaces")
	wantInt(t, "attr08.Current", a.Current, 99)
	wantInt(t, "attr08.Worst", a.Worst, 99)
	wantInt(t, "attr08.Threshold", a.Threshold, 0)

	a = attrs[8]
	wantString(t, "attr0A.Name", a.Name, "12345")
	wantUint64(t, "attr0A.RawValue", a.RawValue, 0)
}

func TestParseSizeValues(t *testing.T) {
	tests := []struct {
		name     string
		in       string
		assumeGB bool
		want     float64
		ok       bool
	}{
		{"gb capacity with breakdown", "500.1 GB (8.4/137.4/500.1/500.1)", false, 500.1, true},
		{"mb capacity", "128 MB (0.13/----/----/0.13)", false, 0.128, true},
		{"decimal comma", "500,1 GB (8.4/137.4/500.1/500.1)", false, 500.1, true},
		{"terabyte", "2.0 TB", false, 2000, true},
		{"unknown", "Unknown", false, 0, false},
		{"unit required for capacity", "500.1", false, 0, false},
		{"host counter gb", "20272 GB", true, 20272, true},
		{"host counter bare", "20272", true, 20272, true},
		{"host unknown", "Unknown", true, 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := parseSizeGB(tt.in, tt.assumeGB)
			if ok != tt.ok {
				t.Fatalf("parseSizeGB(%q, %v) ok = %v, want %v", tt.in, tt.assumeGB, ok, tt.ok)
			}
			if ok && got != tt.want {
				t.Errorf("parseSizeGB(%q, %v) = %v, want %v", tt.in, tt.assumeGB, got, tt.want)
			}
		})
	}
}

func TestParseHealth(t *testing.T) {
	tests := []struct {
		in       string
		want     Health
		wantLife int
		hasLife  bool
	}{
		{"Good", HealthGood, 0, false},
		{"Good (92 %)", HealthGood, 92, true},
		{"Good (92%)", HealthGood, 92, true},
		{"  Good  (92 %)  ", HealthGood, 92, true},
		{"good", HealthGood, 0, false},
		{"Caution", HealthWarning, 0, false},
		{"Caution (0 %)", HealthWarning, 0, true},
		{"Warning (10 %)", HealthWarning, 10, true},
		{"WARN", HealthWarning, 0, false},
		{"Bad", HealthBad, 0, false},
		{"Bad (5 %)", HealthBad, 5, true},
		{"Unknown", HealthUnknown, 0, false},
		{"Неизвестно", HealthUnknown, 0, false},
		{"Хорошо (98 %)", HealthGood, 98, true},
		{"Тревога! (0 %)", HealthWarning, 0, true},
		{"Плохо", HealthBad, 0, false},
		// Wording is kept in HealthRaw by the caller; life is still extracted.
		{"Непонятно (50 %)", HealthUnknown, 50, true},
		{"Gut (99 %)", HealthUnknown, 99, true},
		{"Good (120 %)", HealthGood, 0, false}, // out-of-range percentage is ignored
		{"", HealthUnknown, 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			got, life := parseHealth(tt.in)
			if got != tt.want {
				t.Errorf("parseHealth(%q) health = %q, want %q", tt.in, got, tt.want)
			}
			if tt.hasLife {
				if life == nil || *life != tt.wantLife {
					t.Errorf("parseHealth(%q) life = %v, want %d", tt.in, life, tt.wantLife)
				}
			} else if life != nil {
				t.Errorf("parseHealth(%q) life = %d, want nil", tt.in, *life)
			}
		})
	}
}

func TestParseTemperature(t *testing.T) {
	tests := []struct {
		in   string
		want int
		ok   bool
	}{
		{"36 C (97 F)", 36, true},
		{"0 C (32 F)", 0, true},
		{"41 C (105 F)", 41, true},
		{"37°C", 37, true},
		{"37 °C", 37, true},
		{"36,5 C", 37, true},
		{"98 F", 37, true},
		{"32 F", 0, true},
		{"-5 C", -5, true},
		{"37", 37, true},
		{"37 C (98 F) trailing", 37, true},
		{"Unknown", 0, false},
		{"Неизвестно", 0, false},
		{"----", 0, false},
		{"", 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			got := parseTemperatureC(tt.in)
			if !tt.ok {
				if got != nil {
					t.Errorf("parseTemperatureC(%q) = %d, want nil", tt.in, *got)
				}
				return
			}
			wantInt(t, "parseTemperatureC("+tt.in+")", got, tt.want)
		})
	}
}

// TestParseErrors covers empty input, HTML (including HTML wrapping a real
// report), arbitrary text and a report with no disk entries.
func TestParseErrors(t *testing.T) {
	valid := string(readFixture(t, "two_disks.txt"))
	htmlWrappingReport := "<!DOCTYPE html>\n<html><body><pre>\n" + valid + "\n</pre></body></html>"
	headerOnly := `----------------------------------------------------------------------------
CrystalDiskInfo 9.9.2 (C) 2008-2026 hiyohiyo
----------------------------------------------------------------------------

-- Disk List ---------------------------------------------------------------
 (01) Only In List : 100.0 GB [0/0/0, pd1]
`
	tests := []struct {
		name string
		data []byte
		want error
	}{
		{"nil", nil, ErrEmpty},
		{"empty", []byte{}, ErrEmpty},
		{"whitespace", []byte(" \t\r\n "), ErrEmpty},
		{"bom-only", []byte{0xEF, 0xBB, 0xBF}, ErrEmpty},
		{"html-document", []byte("<!DOCTYPE html><html><body>nope</body></html>"), ErrHTML},
		{"html-fragment", []byte("<table><tr><td>Model : nope</td></tr></table>"), ErrHTML},
		{"html-leading-whitespace", []byte("\n\t <html><body>x</body></html>"), ErrHTML},
		{"html-wrapping-report", []byte(htmlWrappingReport), ErrHTML},
		{"plain-text", []byte("just some text\nnot a disk report\n"), ErrNoDisks},
		{"binary", []byte{0x00, 0xFF, 0x13, 0x37, 0xC0, 0x01}, ErrNoDisks},
		{"disk-list-only", []byte(headerOnly), ErrNoDisks},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			disks, err := Parse(tt.data)
			if !errors.Is(err, tt.want) {
				t.Errorf("Parse error = %v, want errors.Is(_, %v)", err, tt.want)
			}
			if disks != nil {
				t.Errorf("Parse returned disks with error: %v", disks)
			}
			if _, err := ParseReport(tt.data); !errors.Is(err, tt.want) {
				t.Errorf("ParseReport error = %v, want errors.Is(_, %v)", err, tt.want)
			}
		})
	}
}

// TestSizeLimit checks that exactly MaxInputBytes is accepted while
// MaxInputBytes+1 is rejected before parsing, and that the limit is not
// confused with the emptiness check.
func TestSizeLimit(t *testing.T) {
	fixture := readFixture(t, "two_disks.txt")
	if len(fixture) >= MaxInputBytes {
		t.Fatalf("fixture is unexpectedly large: %d", len(fixture))
	}

	exact := make([]byte, MaxInputBytes)
	copy(exact, fixture)
	for i := len(fixture); i < len(exact); i++ {
		exact[i] = ' '
	}
	if disks, err := Parse(exact); err != nil {
		t.Fatalf("Parse(input of exactly MaxInputBytes): %v", err)
	} else if len(disks) != 2 {
		t.Fatalf("Parse(input of exactly MaxInputBytes) = %d disks, want 2", len(disks))
	}

	over := append(append([]byte{}, exact...), ' ')
	disks, err := Parse(over)
	if !errors.Is(err, ErrTooLarge) {
		t.Errorf("Parse(MaxInputBytes+1) error = %v, want ErrTooLarge", err)
	}
	if disks != nil {
		t.Errorf("Parse(MaxInputBytes+1) returned disks with error")
	}
	if _, err := ParseReport(over); !errors.Is(err, ErrTooLarge) {
		t.Errorf("ParseReport(MaxInputBytes+1) error = %v, want ErrTooLarge", err)
	}

	if _, err := Parse(bytes.Repeat([]byte(" "), MaxInputBytes)); !errors.Is(err, ErrEmpty) {
		t.Errorf("Parse(whitespace of exactly MaxInputBytes) error = %v, want ErrEmpty", err)
	}
	if _, err := Parse(bytes.Repeat([]byte(" "), MaxInputBytes+1)); !errors.Is(err, ErrTooLarge) {
		t.Errorf("Parse(whitespace of MaxInputBytes+1) error = %v, want ErrTooLarge", err)
	}
}

func TestParseFile(t *testing.T) {
	const path = "testdata/two_disks.txt"
	data := readFixture(t, "two_disks.txt")
	wantDisks, err := Parse(data)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	wantReport, err := ParseReport(data)
	if err != nil {
		t.Fatalf("ParseReport: %v", err)
	}

	gotDisks, err := ParseFile(path)
	if err != nil {
		t.Fatalf("ParseFile: %v", err)
	}
	if !reflect.DeepEqual(gotDisks, wantDisks) {
		t.Errorf("ParseFile result differs from Parse")
	}
	gotReport, err := ParseReportFile(path)
	if err != nil {
		t.Fatalf("ParseReportFile: %v", err)
	}
	if !reflect.DeepEqual(gotReport, wantReport) {
		t.Errorf("ParseReportFile result differs from ParseReport")
	}

	dir := t.TempDir()
	missing := filepath.Join(dir, "missing.txt")
	if _, err := ParseFile(missing); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("ParseFile(missing) error = %v, want fs.ErrNotExist", err)
	}
	if _, err := ParseReportFile(missing); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("ParseReportFile(missing) error = %v, want fs.ErrNotExist", err)
	}

	emptyPath := filepath.Join(dir, "empty.txt")
	if err := os.WriteFile(emptyPath, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ParseFile(emptyPath); !errors.Is(err, ErrEmpty) {
		t.Errorf("ParseFile(empty file) error = %v, want ErrEmpty", err)
	}

	bigPath := filepath.Join(dir, "big.txt")
	if err := os.WriteFile(bigPath, bytes.Repeat([]byte(" "), MaxInputBytes+1), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ParseFile(bigPath); !errors.Is(err, ErrTooLarge) {
		t.Errorf("ParseFile(oversized) error = %v, want ErrTooLarge", err)
	}
	if _, err := ParseReportFile(bigPath); !errors.Is(err, ErrTooLarge) {
		t.Errorf("ParseReportFile(oversized) error = %v, want ErrTooLarge", err)
	}
}

// TestToleratesMalformedLines checks that broken fields and attribute rows
// are skipped without losing the rest of the disk, and that unrecognised
// health wording stays unknown while its raw text is preserved.
func TestToleratesMalformedLines(t *testing.T) {
	doc := `----------------------------------------------------------------------------
CrystalDiskInfo 9.9.2 (C) 2008-2026 hiyohiyo
----------------------------------------------------------------------------

----------------------------------------------------------------------------
 (01) Broken But Present Disk
----------------------------------------------------------------------------
junk line without a colon
           Model : Broken But Present Disk
        Firmware :
     Temperature : not-a-number
   Health Status : Something Else
   Power On Hours : ----

-- S.M.A.R.T. --------------------------------------------------------------
ID Cur Wor Thr RawValues(6) Attribute Name
this is not an attribute
01 02
C2 100 100 __0 000000000036 Temperature
`
	disks, err := Parse([]byte(doc))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if len(disks) != 1 {
		t.Fatalf("got %d disks, want 1", len(disks))
	}
	d := disks[0]
	wantString(t, "Model", d.Model, "Broken But Present Disk")
	wantString(t, "Firmware", d.Firmware, "")
	if d.TemperatureC != nil {
		t.Errorf("TemperatureC = %d, want nil for non-numeric text", *d.TemperatureC)
	}
	if d.Health != HealthUnknown {
		t.Errorf("Health = %q, want unknown for unrecognised wording", d.Health)
	}
	wantString(t, "HealthRaw", d.HealthRaw, "Something Else")
	wantNoInt64(t, "PowerOnHours", d.PowerOnHours)
	if len(d.Attributes) != 1 {
		t.Fatalf("Attributes = %d, want 1", len(d.Attributes))
	}
	wantString(t, "attr[0].ID", d.Attributes[0].ID, "C2")
	wantUint64(t, "attr[0].RawValue", d.Attributes[0].RawValue, 0x36)
}

// FuzzParse runs the fixture seeds during a normal `go test` and guards
// against panics or internally inconsistent results on arbitrary input.
func FuzzParse(f *testing.F) {
	for _, name := range []string{"two_disks.txt", "nvme.txt", "russian_cp1251.txt", "unknowns.txt"} {
		if data, err := os.ReadFile(filepath.Join("testdata", name)); err == nil {
			f.Add(data)
		}
	}
	f.Add([]byte("<!DOCTYPE html><html><body>Model : nope</body></html>"))
	f.Add([]byte("----------------------------------------------------------------------------\n (01) broken\n-- S.M.A.R.T. --------------------------------------------------------------\n"))
	f.Add([]byte{0xFF, 0xFE, 0x00, 0x00, 0x41})
	f.Add([]byte{0xEF, 0xBB, 0xBF})

	f.Fuzz(func(t *testing.T, data []byte) {
		disks, err := Parse(data)
		if err != nil {
			if disks != nil {
				t.Fatalf("Parse returned %d disks together with error %v", len(disks), err)
			}
			return
		}
		if len(disks) == 0 {
			t.Fatalf("Parse returned no error and no disks")
		}
		for _, d := range disks {
			if d.Health == "" {
				t.Fatalf("disk %d has empty Health; want HealthUnknown or a known value", d.Number)
			}
			if d.Number <= 0 {
				t.Fatalf("disk has non-positive Number: %d", d.Number)
			}
		}
	})
}
