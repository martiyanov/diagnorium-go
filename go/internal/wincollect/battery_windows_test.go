//go:build windows

package wincollect

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/martiyanov/diagnorium-go/internal/battery"
)

func TestReadPowerStatusAvailable(t *testing.T) {
	st := readPowerStatus()
	if !st.Available {
		t.Fatal("GetSystemPowerStatus failed on Windows")
	}
}

func TestBatteryFixtureFreshAndWorn(t *testing.T) {
	t.Run("empty env disables the fixture", func(t *testing.T) {
		t.Setenv("DIAGNORIUM_BATTERY_FIXTURE", "")
		if _, ok := batteryFixture(); ok {
			t.Fatal("empty env must not enable a fixture")
		}
		t.Setenv("DIAGNORIUM_BATTERY_FIXTURE", "unknown-value")
		if _, ok := batteryFixture(); ok {
			t.Fatal("unknown env value must not enable a fixture")
		}
	})

	t.Run("fresh", func(t *testing.T) {
		t.Setenv("DIAGNORIUM_BATTERY_FIXTURE", "fresh")
		value, err := runBattery(context.Background())
		if err != nil {
			t.Fatalf("runBattery: %v", err)
		}
		res, ok := value.(battery.Result)
		if !ok {
			t.Fatalf("result type = %T, want battery.Result", value)
		}
		if !res.Present || res.Count != 1 {
			t.Fatalf("Present/Count = %v/%d, want true/1", res.Present, res.Count)
		}
		checkF := func(name string, got *float64, want float64) {
			t.Helper()
			if got == nil || *got != want {
				t.Fatalf("%s = %v, want %v", name, got, want)
			}
		}
		checkF("DesignWh", res.DesignWh, 60)
		checkF("FullWh", res.FullWh, 60)
		checkF("RemainingWh", res.RemainingWh, 60)
		checkF("RetentionPct", res.RetentionPct, 100)
		checkF("WearPct", res.WearPct, 0)
		checkF("ChargePct", res.ChargePct, 100)
		if res.CycleCount == nil || *res.CycleCount != 12 {
			t.Fatalf("CycleCount = %v, want 12", res.CycleCount)
		}
		if res.PowerOnline == nil || !*res.PowerOnline || res.Discharging == nil || *res.Discharging {
			t.Fatalf("fresh fixture must be on AC and not discharging: %+v", res)
		}
		if res.RuntimeNowMin != nil || res.RuntimeFullMin != nil || res.RuntimeNewMin != nil || res.RuntimeSource != "" {
			t.Fatalf("fresh fixture must not have runtime forecasts on AC: %+v", res)
		}
		if battery.NeedsPowercfgResult(&res) {
			t.Fatal("fresh fixture must not trigger powercfg")
		}
	})

	t.Run("worn", func(t *testing.T) {
		t.Setenv("DIAGNORIUM_BATTERY_FIXTURE", "worn")
		value, err := runBattery(context.Background())
		if err != nil {
			t.Fatalf("runBattery: %v", err)
		}
		res, ok := value.(battery.Result)
		if !ok {
			t.Fatalf("result type = %T, want battery.Result", value)
		}
		checkF := func(name string, got *float64, want float64) {
			t.Helper()
			if got == nil || *got != want {
				t.Fatalf("%s = %v, want %v", name, got, want)
			}
		}
		checkF("DesignWh", res.DesignWh, 60)
		checkF("FullWh", res.FullWh, 42)
		checkF("RemainingWh", res.RemainingWh, 35.7)
		checkF("RetentionPct", res.RetentionPct, 70)
		checkF("WearPct", res.WearPct, 30)
		checkF("ChargePct", res.ChargePct, 85)
		checkF("DischargeRateW", res.DischargeRateW, 10)
		checkInt := func(name string, got *int, want int) {
			t.Helper()
			if got == nil || *got != want {
				t.Fatalf("%s = %v, want %d", name, got, want)
			}
		}
		checkInt("CycleCount", res.CycleCount, 438)
		checkInt("RuntimeNowMin", res.RuntimeNowMin, 210)
		checkInt("RuntimeFullMin", res.RuntimeFullMin, 252)
		checkInt("RuntimeNewMin", res.RuntimeNewMin, 360)
		if res.RuntimeSource != "calculated" {
			t.Fatalf("RuntimeSource = %q, want calculated", res.RuntimeSource)
		}
		if res.Discharging == nil || !*res.Discharging || res.PowerOnline == nil || *res.PowerOnline {
			t.Fatalf("worn fixture must be discharging: %+v", res)
		}
		if battery.NeedsPowercfgResult(&res) {
			t.Fatal("worn fixture must not trigger powercfg")
		}
	})

	t.Run("unavailable", func(t *testing.T) {
		t.Setenv("DIAGNORIUM_BATTERY_FIXTURE", "unavailable")
		value, err := runBattery(context.Background())
		if err != nil {
			t.Fatalf("runBattery: %v", err)
		}
		res, ok := value.(battery.Result)
		if !ok {
			t.Fatalf("runBattery returned %T, want battery.Result", value)
		}
		if res.Present || !res.DataUnavailable {
			t.Fatalf("unavailable fixture = %+v, want present=false, data_unavailable=true", res)
		}
		if res.Count != 0 || res.DesignWh != nil || res.FullWh != nil || res.RetentionPct != nil {
			t.Fatalf("unavailable fixture must carry no battery numbers: %+v", res)
		}
		if battery.NeedsPowercfgResult(&res) {
			t.Fatal("unavailable fixture must not trigger powercfg")
		}
	})
}

func TestEnrichBatteryFallbackSkipsPowercfgForFixture(t *testing.T) {
	t.Setenv("DIAGNORIUM_BATTERY_FIXTURE", "worn")
	// Even a result without capacities must not launch powercfg while a
	// fixture is active: the fixture is a ready-made, synthetic result.
	in := battery.Result{Present: true, Count: 1}
	value, err := enrichBatteryFallback(context.Background(), in)
	if err != nil {
		t.Fatalf("enrichBatteryFallback: %v", err)
	}
	got, ok := value.(battery.Result)
	if !ok {
		t.Fatalf("result type = %T, want battery.Result", value)
	}
	if got != in {
		t.Fatalf("fixture must bypass powercfg enrichment, got %+v, want %+v", got, in)
	}
}

func TestRunBatteryCanceledContext(t *testing.T) {
	// No fixture here: cancellation must be reported before any collection.
	t.Setenv("DIAGNORIUM_BATTERY_FIXTURE", "")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := runBattery(ctx); err == nil {
		t.Fatal("runBattery must return the context error when canceled")
	}
}

func TestRunBatterySmokeAndNoPII(t *testing.T) {
	t.Setenv("DIAGNORIUM_BATTERY_FIXTURE", "")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	value, err := runBattery(ctx)
	if err != nil {
		t.Fatalf("runBattery: %v", err)
	}
	res, ok := value.(battery.Result)
	if !ok {
		t.Fatalf("result type = %T, want battery.Result", value)
	}
	data, err := json.Marshal(res)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, banned := range []string{
		"SerialNumber", "ManufactureName", "DeviceName", "InstanceName",
		"Manufacturer", "DeviceID", "ACPI\\", "PNP0C0A",
	} {
		if strings.Contains(text, banned) {
			t.Fatalf("battery JSON leaks %q: %s", banned, text)
		}
	}
	if !res.Present {
		// A VM/desktop without a battery must produce exactly this, with no
		// error: absence is a normal result.
		if text != `{"present":false}` {
			t.Fatalf("no-battery JSON = %s, want {\"present\":false}", text)
		}
		if battery.NeedsPowercfgResult(&res) {
			t.Fatal("no-battery result must not trigger the powercfg fallback")
		}
	}
}
