package wincollect

import (
	"testing"

	"github.com/martiyanov/diagnorium-go/internal/reportmodel"
)

func TestApplyStorageReliabilityHonestZero(t *testing.T) {
	var d reportmodel.Disk
	applyStorageReliability(&d, storageReliability{Wear: 0, Temperature: 0, PowerOnHours: 0, ReadLatencyMax: 0})
	if d.SmartCountersAvailable {
		t.Fatal("all-zero counters must be treated as unavailable, not as healthy SMART")
	}
	if d.TemperatureC != nil {
		t.Fatal("temperature 0 must remain unknown, not 0 °C")
	}
}

func TestApplyStorageReliabilityPopulated(t *testing.T) {
	var d reportmodel.Disk
	applyStorageReliability(&d, storageReliability{DeviceId: "0", PowerOnHours: 1234, Temperature: 38, Wear: 12, ReadErrorsTotal: 0, ReadErrorsUncorrected: 0, ReadLatencyMax: 271})
	if !d.SmartCountersAvailable || d.PowerOnHours == nil || *d.PowerOnHours != 1234 || d.TemperatureC == nil || *d.TemperatureC != 38 || d.Wear == nil || *d.Wear != 12 {
		t.Fatalf("expected populated counters, got %+v", d)
	}
	if d.ReadErrorsTotal == nil || *d.ReadErrorsTotal != 0 {
		t.Fatal("reported zero error counter should be recorded as measured zero")
	}
}

func TestApplyStorageReliabilityErrorsOnly(t *testing.T) {
	var d reportmodel.Disk
	applyStorageReliability(&d, storageReliability{ReadErrorsUncorrected: 3})
	if d.ReadErrorsUncorrected == nil || *d.ReadErrorsUncorrected != 3 || !d.SmartCountersAvailable {
		t.Fatalf("uncorrected read errors must be preserved: %+v", d)
	}
}

func TestEnrichMatchesByDeviceIDNotOrder(t *testing.T) {
	disks := []reportmodel.Disk{{DeviceID: "2", FriendlyName: "SSD B"}, {DeviceID: "0", FriendlyName: "SSD A"}}
	rels := []storageReliability{
		{DeviceId: "0", PowerOnHours: 100, Wear: 5},
		{DeviceId: "2", PowerOnHours: 900, Wear: 55},
	}
	enrichDisksWithReliability(disks, rels)
	if disks[0].PowerOnHours == nil || *disks[0].PowerOnHours != 900 || disks[0].Wear == nil || *disks[0].Wear != 55 {
		t.Fatalf("disk 2 must get its own counters, got %+v", disks[0])
	}
	if disks[1].PowerOnHours == nil || *disks[1].PowerOnHours != 100 || disks[1].Wear == nil || *disks[1].Wear != 5 {
		t.Fatalf("disk 0 must get its own counters, got %+v", disks[1])
	}
}

func TestEnrichUnmatchedStaysUnavailable(t *testing.T) {
	disks := []reportmodel.Disk{{DeviceID: "7", FriendlyName: "No counters"}}
	enrichDisksWithReliability(disks, []storageReliability{{DeviceId: "0", PowerOnHours: 100}})
	if disks[0].SmartCountersAvailable || disks[0].PowerOnHours != nil {
		t.Fatalf("unmatched disk must stay unavailable: %+v", disks[0])
	}
}
