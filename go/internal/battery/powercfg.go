package battery

import (
	"bytes"
	"encoding/xml"
	"io"
	"math"
	"strconv"
	"strings"
	"unicode/utf16"
)

// powercfgXMLBattery is the subset of <Battery> used from the powercfg XML
// report. Manufacturer and serial number elements are intentionally not
// parsed: only capacities, the cycle counter and names for UPS filtering are
// needed.
type powercfgXMLBattery struct {
	ID                 string `xml:"Id"`
	Name               string `xml:"Name"`
	DesignCapacity     string `xml:"DesignCapacity"`
	FullChargeCapacity string `xml:"FullChargeCapacity"`
	CycleCount         string `xml:"CycleCount"`
}

type powercfgXMLReport struct {
	XMLName   xml.Name             `xml:"BatteryReport"`
	Batteries []powercfgXMLBattery `xml:"Batteries>Battery"`
}

// ParsePowercfgXML extracts battery capacities and cycle counters from the
// XML written by `powercfg /batteryreport /xml /output <file>`.
//
// Element matching uses local names, so the documented
// "http://schemas.microsoft.com/battery/2012" namespace (or its absence) both
// work. Empty, unparsable and zero values mean "not reported" and become 0.
// UTF-8 with or without BOM and UTF-16 with BOM (as written by some Windows
// builds) are accepted. Malformed XML or an unexpected root element returns an
// error; the collector treats that as "no fallback data".
func ParsePowercfgXML(data []byte) ([]PowercfgBattery, error) {
	data = decodeXMLBytes(data)
	dec := xml.NewDecoder(bytes.NewReader(data))
	// decodeXMLBytes has already converted UTF-16/UTF-8 BOM input to UTF-8;
	// accept the matching XML declaration instead of requiring a CharsetReader.
	dec.CharsetReader = func(_ string, input io.Reader) (io.Reader, error) {
		return input, nil
	}
	var report powercfgXMLReport
	if err := dec.Decode(&report); err != nil {
		return nil, err
	}
	out := make([]PowercfgBattery, 0, len(report.Batteries))
	for _, b := range report.Batteries {
		out = append(out, PowercfgBattery{
			ID:                 strings.TrimSpace(b.ID),
			Name:               strings.TrimSpace(b.Name),
			DesignCapacity:     parseXMLMWh(b.DesignCapacity),
			FullChargeCapacity: parseXMLMWh(b.FullChargeCapacity),
			CycleCount:         parseXMLMWh(b.CycleCount),
		})
	}
	return out, nil
}

// decodeXMLBytes strips a UTF-8 BOM and converts UTF-16 payloads to UTF-8.
// Powercfg writes UTF-8 on tested builds; UTF-16 is handled defensively.
func decodeXMLBytes(data []byte) []byte {
	switch {
	case len(data) >= 3 && data[0] == 0xEF && data[1] == 0xBB && data[2] == 0xBF:
		return data[3:]
	case len(data) >= 2 && data[0] == 0xFF && data[1] == 0xFE:
		return utf16ToUTF8(data[2:], true)
	case len(data) >= 2 && data[0] == 0xFE && data[1] == 0xFF:
		return utf16ToUTF8(data[2:], false)
	case len(data) >= 4 && data[0] == '<' && data[1] == 0 && data[2] == '?' && data[3] == 0:
		return utf16ToUTF8(data, true)
	case len(data) >= 4 && data[0] == 0 && data[1] == '<' && data[2] == 0 && data[3] == '?':
		return utf16ToUTF8(data, false)
	}
	return data
}

func utf16ToUTF8(data []byte, littleEndian bool) []byte {
	units := make([]uint16, 0, len(data)/2)
	for i := 0; i+1 < len(data); i += 2 {
		if littleEndian {
			units = append(units, uint16(data[i])|uint16(data[i+1])<<8)
		} else {
			units = append(units, uint16(data[i])<<8|uint16(data[i+1]))
		}
	}
	return []byte(string(utf16.Decode(units)))
}

// parseXMLMWh parses a positive capacity/counter value. Empty or invalid
// values, zero and values above uint32 become 0 ("not reported").
func parseXMLMWh(raw string) uint32 {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 || v > math.MaxUint32 {
		return 0
	}
	u := uint32(math.Round(v))
	if u == unknownSeconds {
		return 0
	}
	return u
}
