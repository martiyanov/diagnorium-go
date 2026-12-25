package wincollect

import (
	"strings"

	"github.com/martiyanov/diagnorium-go/internal/reportmodel"
)

func f64(v float64) *float64 { return &v }

// MSFT_StorageReliabilityCounter (root/Microsoft/Windows/Storage). WMI returns
// zero for counters a device does not report, so callers must not read 0 °C as
// a real temperature or 0 wear as proof of a healthy drive.
type storageReliability struct {
	DeviceId               string
	Wear                   uint8
	PowerOnHours           uint32
	Temperature            uint8
	TemperatureMax         uint8
	ReadErrorsTotal        uint64
	ReadErrorsCorrected    uint64
	ReadErrorsUncorrected  uint64
	WriteErrorsTotal       uint64
	WriteErrorsCorrected   uint64
	WriteErrorsUncorrected uint64
	ReadLatencyMax         uint64
	WriteLatencyMax        uint64
	StartStopCycleCount    uint32
}

// applyStorageReliability maps WMI counters to the report. Zero is ambiguous
// in WMI: it is both "none" and "not reported". Temperature 0 is always
// unavailable (0 °C is not a plausible drive reading); wear/errors are only
// marked available when the device reports a meaningful reliability signal.
func applyStorageReliability(d *reportmodel.Disk, r storageReliability) {
	if d == nil {
		return
	}
	rel := false
	// Errors: 0 from a counter that exists is a useful measured zero.
	if r.ReadErrorsTotal > 0 || r.ReadErrorsCorrected > 0 || r.ReadErrorsUncorrected > 0 || r.WriteErrorsTotal > 0 || r.WriteErrorsCorrected > 0 || r.WriteErrorsUncorrected > 0 {
		rel = true
	}
	if r.PowerOnHours > 0 {
		rel = true
		d.PowerOnHours = f64(float64(r.PowerOnHours))
	}
	if r.Temperature > 0 {
		rel = true
		d.TemperatureC = f64(float64(r.Temperature))
	}
	if r.Wear > 0 {
		rel = true
		d.Wear = f64(float64(r.Wear))
	}
	if r.ReadLatencyMax > 0 || r.WriteLatencyMax > 0 {
		rel = true
	}
	if r.StartStopCycleCount > 0 {
		rel = true
	}
	// With any reliability signal present, zero error counters are real zeros,
	// not "missing". This deliberately does not claim the drive is healthy.
	if rel {
		d.SmartCountersAvailable = true
		zero := 0.0
		if r.ReadErrorsTotal > 0 || r.ReadErrorsCorrected > 0 || r.ReadErrorsUncorrected > 0 {
			d.ReadErrorsTotal = f64(float64(r.ReadErrorsTotal))
			d.ReadErrorsUncorrected = f64(float64(r.ReadErrorsUncorrected))
		} else if r.PowerOnHours > 0 || r.Wear > 0 {
			d.ReadErrorsTotal = &zero
			d.ReadErrorsUncorrected = &zero
		}
		if r.WriteErrorsTotal > 0 || r.WriteErrorsCorrected > 0 || r.WriteErrorsUncorrected > 0 {
			d.WriteErrorsTotal = f64(float64(r.WriteErrorsTotal))
			d.WriteErrorsUncorrected = f64(float64(r.WriteErrorsUncorrected))
		} else if r.PowerOnHours > 0 || r.Wear > 0 {
			d.WriteErrorsTotal = f64(zero)
			d.WriteErrorsUncorrected = f64(zero)
		}
		if r.ReadLatencyMax > 0 {
			d.ReadLatencyMaxMS = f64(float64(r.ReadLatencyMax))
		}
		if r.WriteLatencyMax > 0 {
			d.WriteLatencyMaxMS = f64(float64(r.WriteLatencyMax))
		}
	}
}

// enrichDisksWithReliability matches by DeviceId first; index is only a legacy
// fallback for old report JSON without DeviceID. A disk with no matching
// counter stays unavailable rather than inheriting another disk's numbers.
func enrichDisksWithReliability(disks []reportmodel.Disk, rels []storageReliability) {
	if len(disks) == 0 || len(rels) == 0 {
		return
	}
	relByID := make(map[string]storageReliability, len(rels))
	for _, r := range rels {
		relByID[strings.TrimSpace(r.DeviceId)] = r
	}
	used := make(map[int]bool, len(rels))
	for i := range disks {
		id := strings.TrimSpace(disks[i].DeviceID)
		if rel, ok := relByID[id]; id != "" && ok {
			applyStorageReliability(&disks[i], rel)
			for j := range rels {
				if strings.TrimSpace(rels[j].DeviceId) == id {
					used[j] = true
					break
				}
			}
			continue
		}
		if id == "" && i < len(rels) && !used[i] {
			applyStorageReliability(&disks[i], rels[i])
			used[i] = true
		}
	}
}
