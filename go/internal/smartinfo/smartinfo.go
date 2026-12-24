// Package smartinfo parses the plain-text disk report produced by
// CrystalDiskInfo's "Edit > Copy" command and by its /Copy and /CopyExit
// switches (usually saved as DiskInfo.txt).
//
// CrystalDiskInfo has no published machine-readable schema for this text.
// This package follows the layout written by upstream's SaveText function
// (CrystalDiskInfo 9.x) and is deliberately tolerant: sections it does not
// need (Controller Map, IDENTIFY_DEVICE, raw SMART dumps) are skipped, extra
// whitespace and blank lines are ignored, and data that is missing or not
// understood is reported as unknown instead of being invented.
//
// # Input
//
// The input must be plain text. HTML (including an HTML fragment that starts
// with a tag) is rejected with ErrHTML. Inputs larger than MaxInputBytes are
// rejected with ErrTooLarge before any parsing. The accepted encodings are
// UTF-8 with or without a BOM, UTF-16 with a BOM, and — as a best effort for
// legacy Russian "ANSI" files — Windows-1251 when the payload is not valid
// UTF-8. Other legacy code pages are not guessed. CRLF, LF and lone CR line
// endings are all accepted. An empty or whitespace-only input returns
// ErrEmpty; text without any recognisable disk entry returns ErrNoDisks.
//
// # Missing data
//
// Optional numeric fields are pointers. A nil pointer means "not present in
// the report, or not parseable"; it is not zero. A disk that really reports
// "Temperature : 0 C" has a non-nil TemperatureC pointing at 0. String fields
// are empty when the report omitted them or printed a placeholder such as
// "Unknown", "Неизвестно" or "----". A serial number masked by
// CrystalDiskInfo's "Hide serial number" option (a string of '*') is also
// treated as absent. Health is always one of the Health constants and is
// HealthUnknown when the field is absent or its wording is not recognised;
// HealthRaw keeps the original text. An absent S.M.A.R.T. table is a nil
// Attributes slice, not an empty one.
//
// # Format assumptions and limitations
//
//   - The parser was written against the upstream /Copy writer (SaveText in
//     DiskInfoDlgCopy.cpp) and Language/Russian.lang. That writer hardcodes
//     English field labels in the copy output while localizing health words
//     and some units. Russian field-label aliases ("Модель", "Прошивка",
//     "Состояние", "Температура", …) are accepted defensively for translated
//     variants and forks; they are not guaranteed to appear in any given
//     release.
//   - Recognised health words are Good, Caution (reported as HealthWarning),
//     Warning, Bad, Unknown, and the Russian Хорошо, Тревога!, Плохо,
//     Неизвестно. Health words in other languages are not classified:
//     Health stays HealthUnknown and HealthRaw preserves the original text.
//   - Only the fields declared on Disk are captured; other informational
//     lines (Transfer Mode, Standard, Rotation Rate, Drive Letter, Features,
//     APM/AAM, NAND writes, …) are read past and ignored.
//   - SATA attribute rows ("ID Cur Wor Thr RawValues(6) Attribute Name"),
//     wider raw-value variants (7, 8 and 9 raw bytes) and NVMe rows
//     ("ID RawValues(6) Attribute Name") are recognised heuristically. The
//     current/worst/threshold values are copied as printed and are not
//     evaluated. RawValue is the printed RawHex converted to an unsigned
//     integer; when the numeric value does not fit in 64 bits (some vendor
//     formats) it is nil while RawHex is preserved.
//   - Numbers are copied the way CrystalDiskInfo prints them, in its decimal
//     units: CapacityGB is derived from the "500.1 GB (…)" / "128 MB (…)"
//     prefix (1 GB = 1000 MB), and HostReadsGB/HostWritesGB are the printed
//     GB counters. Report.Date is the raw header text; no time zone or clock
//     correctness is assumed. It is not parsed into a time.Time.
//   - Attribute rows are collected from every "-- S.M.A.R.T." table in a disk
//     block, in printed order. Upstream emits exactly one such table per disk.
//   - The format is not a stable, documented contract. A future CrystalDiskInfo
//     release can change it; callers should surface parse errors and unknown
//     values to the user rather than treating them as a healthy disk.
//
// Parse, ParseReport, ParseFile and ParseReportFile are safe for concurrent
// use and never panic on malformed input.
package smartinfo

import (
	"errors"
	"fmt"
	"io"
	"os"
)

// MaxInputBytes is the largest input accepted by Parse and ParseReport: 2 MiB.
// ParseFile and ParseReportFile read at most MaxInputBytes+1 bytes, so a huge
// file is rejected without being loaded into memory.
const MaxInputBytes = 2 << 20

// Health is the normalised health verdict printed by CrystalDiskInfo.
//
// CrystalDiskInfo calls the warning state "Caution" (Russian "Тревога!"); it
// is normalised to HealthWarning here. The values are lowercase so they can be
// used directly in JSON or logs.
type Health string

const (
	// HealthGood means the report printed Good / Хорошо.
	HealthGood Health = "good"
	// HealthWarning means the report printed Caution, Warning or Тревога!.
	HealthWarning Health = "warning"
	// HealthBad means the report printed Bad or Плохо.
	HealthBad Health = "bad"
	// HealthUnknown means the health field was absent, printed Unknown /
	// Неизвестно, or used wording this package does not recognise.
	HealthUnknown Health = "unknown"
)

// Attribute is one row of a CrystalDiskInfo S.M.A.R.T. table.
//
// ID is the two-digit uppercase hexadecimal identifier as printed ("09", "C2").
// Name is the attribute name as printed, in whatever language the report used;
// names that were padded with spaces are normalised to single spaces. RawHex is
// the raw value exactly as printed, uppercased, including leading zeros
// ("000000003A4B"); its width varies with the table type and vendor. RawValue
// is RawHex interpreted as an unsigned base-16 integer, and is nil when the raw
// value does not fit in 64 bits. Current, Worst and Threshold are the
// normalised SATA values as printed; they are nil for NVMe rows and for fields
// printed as "---". They are not compared or evaluated by this package.
type Attribute struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	RawHex    string  `json:"raw_hex"`
	RawValue  *uint64 `json:"raw_value,omitempty"`
	Current   *int    `json:"current,omitempty"`
	Worst     *int    `json:"worst,omitempty"`
	Threshold *int    `json:"threshold,omitempty"`
}

// Disk is one disk entry from a CrystalDiskInfo text report.
//
// Number is the 1-based number printed in the "(01) MODEL" header (sequential
// order is used only when the report has no such headers). Model is the value
// of the "Model" line, falling back to the model in the header. All string
// fields are empty when the report omitted the value or printed a placeholder;
// all optional numbers are pointers so that "unknown" is never confused with
// zero. Health is never empty: it is HealthUnknown when no usable health
// wording was found. Attributes is nil when no S.M.A.R.T. rows were parsed.
type Disk struct {
	Number   int    `json:"number"`
	Model    string `json:"model"`
	Firmware string `json:"firmware"`
	Serial   string `json:"serial"`
	// Interface is the bus/interface text as printed, e.g. "Serial ATA" or
	// "NVM Express".
	Interface string `json:"interface"`
	// Capacity is the complete value printed after "Disk Size", e.g.
	// "500.1 GB (8.4/137.4/500.1/500.1)". CapacityGB is the numeric part of
	// that value converted to decimal GB; it is nil if no size was printed.
	Capacity   string   `json:"capacity"`
	CapacityGB *float64 `json:"capacity_gb,omitempty"`

	// Health is the normalised verdict and HealthRaw is the original text,
	// e.g. "Good (98 %)" or "Тревога! (0 %)".
	Health    Health `json:"health"`
	HealthRaw string `json:"health_raw"`
	// LifePercent is the "98" from "Good (98 %)", when CrystalDiskInfo printed
	// the remaining-life percentage. It is nil when only the verdict was given.
	LifePercent *int `json:"life_percent,omitempty"`

	// TemperatureC is the drive temperature in degrees Celsius. It is nil when
	// the report had no temperature or a placeholder. A reported 0 is non-nil.
	TemperatureC *int `json:"temperature_c,omitempty"`

	// PowerOnHours and PowerOnCount are the leading integers from the
	// "Power On Hours" / "Power On Count" lines (hours and count,
	// respectively). Nil means absent or "Unknown".
	PowerOnHours *int64 `json:"power_on_hours,omitempty"`
	PowerOnCount *int64 `json:"power_on_count,omitempty"`

	// HostReadsGB and HostWritesGB are the lifetime host read/write counters
	// printed by CrystalDiskInfo in GB. Many drives (notably HDDs) do not
	// report them; that is represented by nil, not by 0.
	HostReadsGB  *int64 `json:"host_reads_gb,omitempty"`
	HostWritesGB *int64 `json:"host_writes_gb,omitempty"`

	// Attributes are the rows of the S.M.A.R.T. table(s) in this disk's block,
	// in printed order. It is nil when the block had no such table.
	Attributes []Attribute `json:"attributes,omitempty"`
}

// Report is a parsed DiskInfo.txt: the optional header metadata and one Disk
// per recognised disk entry.
type Report struct {
	// Product is the first header line containing "CrystalDiskInfo", e.g.
	// "CrystalDiskInfo 9.9.2 (C) 2008-2026 hiyohiyo". Version is the version
	// token extracted from it ("9.9.2"), or empty when not present.
	Product string `json:"product,omitempty"`
	Version string `json:"version,omitempty"`
	// OS is the value of the "OS :" header line, as printed.
	OS string `json:"os,omitempty"`
	// Date is the value of the "Date :" header line, as printed. It is kept
	// verbatim (the format and time zone are not specified by the producer).
	Date  string `json:"date,omitempty"`
	Disks []Disk `json:"disks"`
}

var (
	// ErrEmpty is returned for an empty or whitespace-only input (after a BOM,
	// if any, is removed).
	ErrEmpty = errors.New("smartinfo: empty input")
	// ErrTooLarge is returned when the input exceeds MaxInputBytes.
	ErrTooLarge = errors.New("smartinfo: input exceeds the size limit")
	// ErrHTML is returned when the input looks like HTML rather than a
	// CrystalDiskInfo plain-text report. HTML is not accepted.
	ErrHTML = errors.New("smartinfo: HTML input is not supported")
	// ErrNoDisks is returned when the input contains no recognisable disk
	// entry (arbitrary text, a report with an empty disk list, or an
	// unsupported format).
	ErrNoDisks = errors.New("smartinfo: no CrystalDiskInfo disk entries found")
)

// Parse parses a CrystalDiskInfo text report and returns one Disk per disk
// entry. It is equivalent to ParseReport followed by taking Report.Disks.
//
// On error the returned slice is nil. Errors wrap ErrEmpty, ErrTooLarge,
// ErrHTML or ErrNoDisks, so callers can test them with errors.Is.
func Parse(data []byte) ([]Disk, error) {
	rep, err := ParseReport(data)
	if err != nil {
		return nil, err
	}
	return rep.Disks, nil
}

// ParseFile reads path and parses it like Parse. The file is read through a
// limit of MaxInputBytes+1 bytes, so oversized files are rejected with
// ErrTooLarge without reading the whole file. An I/O error is returned wrapped
// with the path (errors.Is(err, fs.ErrNotExist) works for a missing file).
func ParseFile(path string) ([]Disk, error) {
	rep, err := ParseReportFile(path)
	if err != nil {
		return nil, err
	}
	return rep.Disks, nil
}

// ParseReportFile is ParseFile for callers that also want the report header
// metadata. It reads at most MaxInputBytes+1 bytes and applies the same
// decoding and validation rules as ParseReport.
func ParseReportFile(path string) (Report, error) {
	f, err := os.Open(path)
	if err != nil {
		return Report{}, fmt.Errorf("smartinfo: open %q: %w", path, err)
	}
	defer f.Close()

	data, err := io.ReadAll(io.LimitReader(f, MaxInputBytes+1))
	if err != nil {
		return Report{}, fmt.Errorf("smartinfo: read %q: %w", path, err)
	}
	if len(data) > MaxInputBytes {
		return Report{}, fmt.Errorf("%w: %q is larger than %d bytes", ErrTooLarge, path, MaxInputBytes)
	}
	return ParseReport(data)
}
