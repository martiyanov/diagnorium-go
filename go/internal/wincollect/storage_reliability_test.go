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
