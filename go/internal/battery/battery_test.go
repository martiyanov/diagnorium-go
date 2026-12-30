package battery_test

import (
	"encoding/json"
	"math"
	"strings"
	"testing"

	"github.com/martiyanov/diagnorium-go/internal/battery"
)

const bat0 = `ACPI\PNP0C0A\1_0`

func onBattery(percent uint8) battery.PowerStatus {
	return battery.PowerStatus{
		Available:           true,
		ACLineStatus:        0,
		BatteryFlag:         1,
		BatteryLifePercent:  percent,
		BatteryLifeTime:     0xFFFFFFFF,
		BatteryFullLifeTime: 0xFFFFFFFF,
	}
}

func onAC(flag, percent uint8) battery.PowerStatus {
	return battery.PowerStatus{
		Available:           true,
		ACLineStatus:        1,
		BatteryFlag:         flag,
		BatteryLifePercent:  percent,
		BatteryLifeTime:     0xFFFFFFFF,
		BatteryFullLifeTime: 0xFFFFFFFF,
	}
}

func assertFloat(t *testing.T, label string, got *float64, want float64) {
	t.Helper()
	if got == nil {
		t.Fatalf("%s: got nil, want %v", label, want)
	}
	if math.Abs(*got-want) > 1e-9 {
		t.Fatalf("%s: got %v, want %v", label, *got, want)
	}
}

func assertInt(t *testing.T, label string, got *int, want int) {
	t.Helper()
	if got == nil {
		t.Fatalf("%s: got nil, want %d", label, want)
	}
	if *got != want {
		t.Fatalf("%s: got %d, want %d", label, *got, want)
	}
}

func assertBool(t *testing.T, label string, got *bool, want bool) {
	t.Helper()
	if got == nil {
		t.Fatalf("%s: got nil, want %v", label, want)
	}
	if *got != want {
		t.Fatalf("%s: got %v, want %v", label, *got, want)
	}
}

func assertNilFloat(t *testing.T, label string, got *float64) {
	t.Helper()
	if got != nil {
		t.Fatalf("%s: got %v, want nil", label, *got)
	}
}

func assertNilInt(t *testing.T, label string, got *int) {
	t.Helper()
	if got != nil {
		t.Fatalf("%s: got %d, want nil", label, *got)
	}
}

func assertNilBool(t *testing.T, label string, got *bool) {
	t.Helper()
	if got != nil {
		t.Fatalf("%s: got %v, want nil", label, *got)
	}
}

// freshInput is a healthy 60 Wh battery on battery power, discharging at 15 W
// with 45 Wh left (75%).
func freshInput() battery.Input {
	return battery.Input{
		Power: onBattery(255),
		Static: []battery.WMIStaticData{{
			InstanceName: bat0, DeviceName: "Laptop Battery",
			DesignedCapacity: 60000, DesignVoltage: 11400, Chemistry: 0x4c494f4e,
		}},
		FullCharged: []battery.WMIFullChargedCapacity{{InstanceName: bat0, FullChargedCapacity: 60000}},
		Statuses: []battery.WMIStatus{{
			InstanceName: bat0, Discharging: true,
			RemainingCapacity: 45000, DischargeRate: 15000,
		}},
	}
}

func TestNewBattery(t *testing.T) {
	res := battery.Build(freshInput())
	if !res.Present || res.Count != 1 {
		t.Fatalf("Present/Count = %v/%d, want true/1", res.Present, res.Count)
	}
	assertFloat(t, "DesignWh", res.DesignWh, 60)
	assertFloat(t, "FullWh", res.FullWh, 60)
	assertFloat(t, "RemainingWh", res.RemainingWh, 45)
	assertFloat(t, "RetentionPct", res.RetentionPct, 100)
	assertFloat(t, "WearPct", res.WearPct, 0)
	assertFloat(t, "ChargePct", res.ChargePct, 75)
	assertNilInt(t, "CycleCount", res.CycleCount)
	assertBool(t, "PowerOnline", res.PowerOnline, false)
	assertBool(t, "Charging", res.Charging, false)
	assertBool(t, "Discharging", res.Discharging, true)
	assertFloat(t, "DischargeRateW", res.DischargeRateW, 15)
	assertInt(t, "RuntimeNowMin", res.RuntimeNowMin, 180)   // 45 Wh / 15 W
	assertInt(t, "RuntimeFullMin", res.RuntimeFullMin, 240) // 60 Wh / 15 W
	assertInt(t, "RuntimeNewMin", res.RuntimeNewMin, 240)   // 60 Wh / 15 W
	if res.RuntimeSource != "calculated" {
		t.Fatalf("RuntimeSource = %q, want calculated", res.RuntimeSource)
	}
}

func TestDegradedBattery(t *testing.T) {
	in := battery.Input{
		Power: onBattery(255),
		Static: []battery.WMIStaticData{{
			InstanceName: bat0, DeviceName: "Laptop Battery", DesignedCapacity: 60000,
		}},
		FullCharged: []battery.WMIFullChargedCapacity{{InstanceName: bat0, FullChargedCapacity: 42000}},
		Statuses: []battery.WMIStatus{{
			InstanceName: bat0, Discharging: true,
			RemainingCapacity: 30000, DischargeRate: 12000,
		}},
		Cycles: []battery.WMICycleCount{{InstanceName: bat0, CycleCount: 438}},
	}
	res := battery.Build(in)
	assertFloat(t, "DesignWh", res.DesignWh, 60)
	assertFloat(t, "FullWh", res.FullWh, 42)
	assertFloat(t, "RemainingWh", res.RemainingWh, 30)
	assertFloat(t, "RetentionPct", res.RetentionPct, 70)
	assertFloat(t, "WearPct", res.WearPct, 30)
	assertFloat(t, "ChargePct", res.ChargePct, 71.4) // 30000 / 42000
	assertInt(t, "CycleCount", res.CycleCount, 438)
	assertFloat(t, "DischargeRateW", res.DischargeRateW, 12)
	assertInt(t, "RuntimeNowMin", res.RuntimeNowMin, 150)   // 30 Wh / 12 W
	assertInt(t, "RuntimeFullMin", res.RuntimeFullMin, 210) // 42 Wh / 12 W
	assertInt(t, "RuntimeNewMin", res.RuntimeNewMin, 300)   // 60 Wh / 12 W
	if res.RuntimeSource != "calculated" {
		t.Fatalf("RuntimeSource = %q, want calculated", res.RuntimeSource)
	}
}

func TestFullCapacityAboveDesignHasNoNegativeWear(t *testing.T) {
	in := battery.Input{
		Power: onAC(1, 255),
		Static: []battery.WMIStaticData{{
			InstanceName: bat0, DesignedCapacity: 60000,
		}},
		FullCharged: []battery.WMIFullChargedCapacity{{InstanceName: bat0, FullChargedCapacity: 65000}},
	}
	res := battery.Build(in)
	assertFloat(t, "DesignWh", res.DesignWh, 60)
	assertFloat(t, "FullWh", res.FullWh, 65)
	assertFloat(t, "RetentionPct", res.RetentionPct, 108.3)
	assertFloat(t, "WearPct", res.WearPct, 0)
	if res.RetentionPct != nil && *res.RetentionPct <= 100 {
		t.Fatalf("retention = %v, want >100", *res.RetentionPct)
	}
	if res.WearPct == nil || *res.WearPct < 0 {
		t.Fatalf("wear = %v, want 0", res.WearPct)
	}
	data, err := json.Marshal(res)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"capacity_retention_percent":108.3`, `"wear_percent":0`} {
		if !strings.Contains(string(data), want) {
			t.Fatalf("JSON %s does not contain %s", data, want)
		}
	}
}

func TestNoBattery(t *testing.T) {
	type noBatteryCase struct {
		in              battery.Input
		dataUnavailable bool
	}
	noBattery := battery.PowerStatus{
		Available: true, ACLineStatus: 1, BatteryFlag: 128,
		BatteryLifePercent: 255, BatteryLifeTime: 0xFFFFFFFF, BatteryFullLifeTime: 0xFFFFFFFF,
	}
	cases := map[string]noBatteryCase{
		// No battery rows and no usable power status: Windows did not say
		// whether a battery exists, so this is "unavailable", not "no battery".
		"empty input": {in: battery.Input{}, dataUnavailable: true},
		// Explicit "no system battery" flag: a normal desktop or VM result.
		"desktop VM without battery": {in: battery.Input{Power: noBattery}},
		"unknown battery flag": {
			in:              battery.Input{Power: battery.PowerStatus{Available: true, ACLineStatus: 1, BatteryFlag: 255, BatteryLifePercent: 255}},
			dataUnavailable: true,
		},
		"zero battery flag": {
			in:              battery.Input{Power: battery.PowerStatus{Available: true, ACLineStatus: 1, BatteryFlag: 0, BatteryLifePercent: 255}},
			dataUnavailable: true,
		},
		"only a UPS row with GPS no-battery": {
			in: battery.Input{
				Power: noBattery,
				Win32: []battery.Win32Battery{{Name: "HID UPS Battery", DeviceID: "UPS0", DesignCapacity: 100000}},
			},
		},
		"only a UPS row without GPS": {
			in:              battery.Input{Win32: []battery.Win32Battery{{Name: "HID UPS Battery", DeviceID: "UPS0", DesignCapacity: 100000}}},
			dataUnavailable: true,
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			in := tc.in
			res := battery.Build(in)
			if res.Present {
				t.Fatalf("Present = true, want false")
			}
			if res.DataUnavailable != tc.dataUnavailable {
				t.Fatalf("DataUnavailable = %v, want %v", res.DataUnavailable, tc.dataUnavailable)
			}
			if res.Count != 0 {
				t.Fatalf("Count = %d, want 0", res.Count)
			}
			if res.DesignWh != nil || res.FullWh != nil || res.RetentionPct != nil || res.WearPct != nil ||
				res.ChargePct != nil || res.CycleCount != nil || res.PowerOnline != nil || res.Charging != nil ||
				res.Discharging != nil || res.DischargeRateW != nil || res.RuntimeNowMin != nil ||
				res.RuntimeFullMin != nil || res.RuntimeNewMin != nil || res.RuntimeSource != "" {
				t.Fatalf("no-battery result must be empty except Present: %+v", res)
			}
			data, err := json.Marshal(res)
			if err != nil {
				t.Fatal(err)
			}
			want := `{"present":false}`
			if tc.dataUnavailable {
				want = `{"present":false,"data_unavailable":true}`
			}
			if string(data) != want {
				t.Fatalf("JSON = %s, want %s", data, want)
			}
			if battery.NeedsPowercfg(in) {
				t.Fatal("NeedsPowercfg must be false without a battery")
			}
		})
	}
}

// A failed WMI query must not turn into "there is no battery": when
// GetSystemPowerStatus still reports a battery, the result is present with
// whatever fields the power status can provide.
func TestWMIFailureWithGPSBatterySignalRemainsPresent(t *testing.T) {
	in := battery.Input{Power: battery.PowerStatus{
		Available: true, ACLineStatus: 0, BatteryFlag: 1, BatteryLifePercent: 80,
		BatteryLifeTime: 0xFFFFFFFF, BatteryFullLifeTime: 0xFFFFFFFF,
	}}
	res := battery.Build(in)
	if !res.Present {
		t.Fatalf("Present = false, want true with a GPS battery signal: %+v", res)
	}
	if res.DataUnavailable {
		t.Fatalf("DataUnavailable = true, want false: %+v", res)
	}
	if res.ChargePct == nil || *res.ChargePct != 80 {
		t.Fatalf("ChargePct = %v, want 80", res.ChargePct)
	}
	if res.RetentionPct != nil || res.FullWh != nil || res.DesignWh != nil {
		t.Fatalf("unknown capacities must stay nil: %+v", res)
	}
	data, err := json.Marshal(res)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "data_unavailable") {
		t.Fatalf("present result must not carry data_unavailable: %s", data)
	}
}

func TestMultipleBatteries(t *testing.T) {
	base := func() battery.Input {
		return battery.Input{
			Power: onBattery(255),
			Static: []battery.WMIStaticData{
				{InstanceName: "BAT0", DeviceName: "Battery 0", DesignedCapacity: 40000},
				{InstanceName: "BAT1", DeviceName: "Battery 1", DesignedCapacity: 20000},
			},
			FullCharged: []battery.WMIFullChargedCapacity{
				{InstanceName: "BAT0", FullChargedCapacity: 38000},
				{InstanceName: "BAT1", FullChargedCapacity: 18000},
			},
			Statuses: []battery.WMIStatus{
				{InstanceName: "BAT0", Discharging: true, RemainingCapacity: 20000, DischargeRate: 8000},
				{InstanceName: "BAT1", Discharging: true, RemainingCapacity: 10000, DischargeRate: 4000},
			},
			Cycles: []battery.WMICycleCount{
				{InstanceName: "BAT0", CycleCount: 300},
				{InstanceName: "BAT1", CycleCount: 400},
			},
			Runtimes: []battery.WMIRuntime{
				{InstanceName: "BAT0", EstimatedRuntime: 7200},
				{InstanceName: "BAT1", EstimatedRuntime: 10800},
			},
		}
	}

	t.Run("sums capacities, remaining, rate, cycles and runtime", func(t *testing.T) {
		res := battery.Build(base())
		if res.Count != 2 {
			t.Fatalf("Count = %d, want 2", res.Count)
		}
		assertFloat(t, "DesignWh", res.DesignWh, 60)
		assertFloat(t, "FullWh", res.FullWh, 56)
		assertFloat(t, "RemainingWh", res.RemainingWh, 30)
		assertFloat(t, "RetentionPct", res.RetentionPct, 93.3) // 56 / 60
		assertFloat(t, "WearPct", res.WearPct, 6.7)
		assertFloat(t, "ChargePct", res.ChargePct, 53.6) // 30 / 56
		assertInt(t, "CycleCount", res.CycleCount, 700)
		assertFloat(t, "DischargeRateW", res.DischargeRateW, 12)
		assertInt(t, "RuntimeNowMin", res.RuntimeNowMin, 300)   // 7200 + 10800 s
		assertInt(t, "RuntimeFullMin", res.RuntimeFullMin, 280) // 56 Wh / 12 W
		assertInt(t, "RuntimeNewMin", res.RuntimeNewMin, 300)   // 60 Wh / 12 W
		if res.RuntimeSource != "windows" {
			t.Fatalf("RuntimeSource = %q, want windows", res.RuntimeSource)
		}
	})

	t.Run("cycles are summed only when every battery reports them", func(t *testing.T) {
		in := base()
		in.Cycles = []battery.WMICycleCount{{InstanceName: "BAT0", CycleCount: 300}}
		res := battery.Build(in)
		assertNilInt(t, "CycleCount", res.CycleCount)
	})

	t.Run("one zero cycle counter hides the total", func(t *testing.T) {
		in := base()
		in.Cycles = []battery.WMICycleCount{
			{InstanceName: "BAT0", CycleCount: 300},
			{InstanceName: "BAT1", CycleCount: 0},
		}
		res := battery.Build(in)
		assertNilInt(t, "CycleCount", res.CycleCount)
	})

	t.Run("missing design capacity of one battery hides design and retention", func(t *testing.T) {
		in := base()
		in.Static[1].DesignedCapacity = 0
		res := battery.Build(in)
		assertNilFloat(t, "DesignWh", res.DesignWh)
		assertNilFloat(t, "RetentionPct", res.RetentionPct)
		assertNilFloat(t, "WearPct", res.WearPct)
		assertFloat(t, "FullWh", res.FullWh, 56)
		assertNilInt(t, "RuntimeNewMin", res.RuntimeNewMin)
		assertInt(t, "RuntimeFullMin", res.RuntimeFullMin, 280)
	})

	t.Run("runtime estimate falls back to calculated when one battery lacks it", func(t *testing.T) {
		in := base()
		in.Runtimes = []battery.WMIRuntime{{InstanceName: "BAT0", EstimatedRuntime: 7200}}
		res := battery.Build(in)
		assertInt(t, "RuntimeNowMin", res.RuntimeNowMin, 150) // 30 Wh / 12 W
		if res.RuntimeSource != "calculated" {
			t.Fatalf("RuntimeSource = %q, want calculated", res.RuntimeSource)
		}
	})
}

func TestUnknownCapacitiesAndCyclesStayNil(t *testing.T) {
	in := battery.Input{
		Power: onBattery(80),
		Static: []battery.WMIStaticData{{
			InstanceName: bat0, DesignedCapacity: 0,
		}},
		FullCharged: []battery.WMIFullChargedCapacity{{InstanceName: bat0, FullChargedCapacity: 0}},
		Statuses: []battery.WMIStatus{{
			InstanceName: bat0, Discharging: true, RemainingCapacity: 0, DischargeRate: 0,
		}},
		Cycles: []battery.WMICycleCount{{InstanceName: bat0, CycleCount: 0}},
	}
	res := battery.Build(in)
	if !res.Present || res.Count != 1 {
		t.Fatalf("Present/Count = %v/%d, want true/1", res.Present, res.Count)
	}
	assertNilFloat(t, "DesignWh", res.DesignWh)
	assertNilFloat(t, "FullWh", res.FullWh)
	assertNilFloat(t, "RemainingWh", res.RemainingWh)
	assertNilFloat(t, "RetentionPct", res.RetentionPct)
	assertNilFloat(t, "WearPct", res.WearPct)
	assertFloat(t, "ChargePct", res.ChargePct, 80) // GetSystemPowerStatus fallback
	assertNilInt(t, "CycleCount", res.CycleCount)
	assertNilFloat(t, "DischargeRateW", res.DischargeRateW)
	assertNilInt(t, "RuntimeNowMin", res.RuntimeNowMin)
	assertNilInt(t, "RuntimeFullMin", res.RuntimeFullMin)
	assertNilInt(t, "RuntimeNewMin", res.RuntimeNewMin)
	if res.RuntimeSource != "" {
		t.Fatalf("RuntimeSource = %q, want empty", res.RuntimeSource)
	}
	data, err := json.Marshal(res)
	if err != nil {
		t.Fatal(err)
	}
	for _, banned := range []string{`"design_wh"`, `"full_charge_wh"`, `"remaining_wh"`, `"capacity_retention_percent"`, `"wear_percent"`, `"cycle_count"`, `"discharge_rate_w"`, `"runtime_now_minutes"`, `"runtime_full_charge_minutes"`, `"runtime_new_battery_minutes"`} {
		if strings.Contains(string(data), banned) {
			t.Fatalf("JSON must omit unknown %s: %s", banned, data)
		}
	}

	// 0xFFFFFFFF in the cycle counter is "not reported" too.
	in.Cycles = []battery.WMICycleCount{{InstanceName: bat0, CycleCount: 0xFFFFFFFF}}
	res = battery.Build(in)
	assertNilInt(t, "CycleCount (0xFFFFFFFF)", res.CycleCount)

	// With no power source and no capacities the charge percent is unknown.
	in = battery.Input{Static: []battery.WMIStaticData{{InstanceName: bat0}}}
	res = battery.Build(in)
	if !res.Present {
		t.Fatal("battery from WMI must be present even without GPS")
	}
	assertNilFloat(t, "ChargePct", res.ChargePct)
	assertNilBool(t, "PowerOnline", res.PowerOnline)
	assertNilBool(t, "Charging", res.Charging)
	assertNilBool(t, "Discharging", res.Discharging)
}

func TestPoweredFromACHasNoRuntimeForecast(t *testing.T) {
	in := battery.Input{
		Power: battery.PowerStatus{
			Available: true, ACLineStatus: 1, BatteryFlag: 8, BatteryLifePercent: 80,
			BatteryLifeTime:     3600, // even a Windows estimate must not produce a forecast on AC
			BatteryFullLifeTime: 14400,
		},
		Static:      []battery.WMIStaticData{{InstanceName: bat0, DesignedCapacity: 60000}},
		FullCharged: []battery.WMIFullChargedCapacity{{InstanceName: bat0, FullChargedCapacity: 42000}},
		Statuses: []battery.WMIStatus{{
			InstanceName: bat0, PowerOnline: true, Charging: true, Discharging: false,
			RemainingCapacity: 33600, DischargeRate: 15000, ChargeRate: 30000,
		}},
		Runtimes: []battery.WMIRuntime{{InstanceName: bat0, EstimatedRuntime: 9000}},
		Win32: []battery.Win32Battery{{
			Name: "Battery", DeviceID: "BAT0", BatteryStatus: 6,
			EstimatedChargeRemaining: 80, EstimatedRunTime: 100,
			DesignCapacity: 60000, FullChargeCapacity: 42000,
		}},
	}
	res := battery.Build(in)
	assertFloat(t, "DesignWh", res.DesignWh, 60)
	assertFloat(t, "FullWh", res.FullWh, 42)
	assertFloat(t, "RemainingWh", res.RemainingWh, 33.6)
	assertFloat(t, "RetentionPct", res.RetentionPct, 70)
	assertFloat(t, "WearPct", res.WearPct, 30)
	assertFloat(t, "ChargePct", res.ChargePct, 80)
	assertBool(t, "PowerOnline", res.PowerOnline, true)
	assertBool(t, "Charging", res.Charging, true)
	assertBool(t, "Discharging", res.Discharging, false)
	assertFloat(t, "DischargeRateW", res.DischargeRateW, 15)
	assertNilInt(t, "RuntimeNowMin", res.RuntimeNowMin)
	assertNilInt(t, "RuntimeFullMin", res.RuntimeFullMin)
	assertNilInt(t, "RuntimeNewMin", res.RuntimeNewMin)
	if res.RuntimeSource != "" {
		t.Fatalf("RuntimeSource = %q, want empty on AC", res.RuntimeSource)
	}
}

func TestExplicitDischargeOnACStillAllowsForecast(t *testing.T) {
	in := battery.Input{
		Power:       onAC(1, 255),
		Static:      []battery.WMIStaticData{{InstanceName: bat0, DesignedCapacity: 60000}},
		FullCharged: []battery.WMIFullChargedCapacity{{InstanceName: bat0, FullChargedCapacity: 42000}},
		Statuses: []battery.WMIStatus{{
			InstanceName: bat0, PowerOnline: true, Charging: false, Discharging: true,
			RemainingCapacity: 21000, DischargeRate: 10000,
		}},
	}
	res := battery.Build(in)
	assertBool(t, "PowerOnline", res.PowerOnline, true)
	assertBool(t, "Discharging", res.Discharging, true)
	assertInt(t, "RuntimeNowMin", res.RuntimeNowMin, 126)   // 21 Wh / 10 W
	assertInt(t, "RuntimeFullMin", res.RuntimeFullMin, 252) // 42 Wh / 10 W
	assertInt(t, "RuntimeNewMin", res.RuntimeNewMin, 360)   // 60 Wh / 10 W
	if res.RuntimeSource != "calculated" {
		t.Fatalf("RuntimeSource = %q, want calculated", res.RuntimeSource)
	}
}

func TestDischargingBattery(t *testing.T) {
	in := battery.Input{
		Power:       onBattery(255),
		Static:      []battery.WMIStaticData{{InstanceName: bat0, DesignedCapacity: 60000}},
		FullCharged: []battery.WMIFullChargedCapacity{{InstanceName: bat0, FullChargedCapacity: 42000}},
		Statuses: []battery.WMIStatus{{
			InstanceName: bat0, PowerOnline: false, Discharging: true,
			RemainingCapacity: 20000, DischargeRate: 10000,
		}},
	}
	res := battery.Build(in)
	assertBool(t, "PowerOnline", res.PowerOnline, false)
	assertBool(t, "Charging", res.Charging, false)
	assertBool(t, "Discharging", res.Discharging, true)
	assertFloat(t, "DischargeRateW", res.DischargeRateW, 10)
	assertInt(t, "RuntimeNowMin", res.RuntimeNowMin, 120)
	assertInt(t, "RuntimeFullMin", res.RuntimeFullMin, 252)
	assertInt(t, "RuntimeNewMin", res.RuntimeNewMin, 360)
	if res.RuntimeSource != "calculated" {
		t.Fatalf("RuntimeSource = %q, want calculated", res.RuntimeSource)
	}
}

func TestBatteryStatusFallbackWithoutGPS(t *testing.T) {
	t.Run("discharging battery reported only by root\\wmi BatteryStatus", func(t *testing.T) {
		in := battery.Input{
			Statuses: []battery.WMIStatus{{
				InstanceName: bat0, PowerOnline: false, Discharging: true,
				RemainingCapacity: 25000, DischargeRate: 12500,
			}},
		}
		res := battery.Build(in)
		if !res.Present || res.Count != 1 {
			t.Fatalf("Present/Count = %v/%d, want true/1", res.Present, res.Count)
		}
		assertNilFloat(t, "DesignWh", res.DesignWh)
		assertNilFloat(t, "FullWh", res.FullWh)
		assertFloat(t, "RemainingWh", res.RemainingWh, 25)
		assertNilFloat(t, "RetentionPct", res.RetentionPct)
		assertNilFloat(t, "ChargePct", res.ChargePct)
		assertNilInt(t, "CycleCount", res.CycleCount)
		assertBool(t, "PowerOnline", res.PowerOnline, false)
		assertBool(t, "Charging", res.Charging, false)
		assertBool(t, "Discharging", res.Discharging, true)
		assertFloat(t, "DischargeRateW", res.DischargeRateW, 12.5)
		assertInt(t, "RuntimeNowMin", res.RuntimeNowMin, 120)
		assertNilInt(t, "RuntimeFullMin", res.RuntimeFullMin)
		assertNilInt(t, "RuntimeNewMin", res.RuntimeNewMin)
		if res.RuntimeSource != "calculated" {
			t.Fatalf("RuntimeSource = %q, want calculated", res.RuntimeSource)
		}
	})

	t.Run("charging on AC reported only by BatteryStatus", func(t *testing.T) {
		in := battery.Input{
			Statuses: []battery.WMIStatus{{
				InstanceName: bat0, PowerOnline: true, Charging: true, Discharging: false,
				RemainingCapacity: 10000, ChargeRate: 20000,
			}},
		}
		res := battery.Build(in)
		if !res.Present || res.Count != 1 {
			t.Fatalf("Present/Count = %v/%d, want true/1", res.Present, res.Count)
		}
		assertBool(t, "PowerOnline", res.PowerOnline, true)
		assertBool(t, "Charging", res.Charging, true)
		assertBool(t, "Discharging", res.Discharging, false)
		assertFloat(t, "RemainingWh", res.RemainingWh, 10)
		assertNilInt(t, "RuntimeNowMin", res.RuntimeNowMin)
		if res.RuntimeSource != "" {
			t.Fatalf("RuntimeSource = %q, want empty", res.RuntimeSource)
		}
	})
}

func TestWin32Fallback(t *testing.T) {
	t.Run("Win32_Battery provides capacities, charge, status and runtime", func(t *testing.T) {
		in := battery.Input{
			Win32: []battery.Win32Battery{{
				Name: "Battery", DeviceID: "BAT0",
				BatteryStatus:            1, // discharging
				EstimatedChargeRemaining: 50,
				EstimatedRunTime:         120,
				DesignCapacity:           50000,
				FullChargeCapacity:       45000,
			}},
		}
		res := battery.Build(in)
		if !res.Present || res.Count != 1 {
			t.Fatalf("Present/Count = %v/%d, want true/1", res.Present, res.Count)
		}
		assertFloat(t, "DesignWh", res.DesignWh, 50)
		assertFloat(t, "FullWh", res.FullWh, 45)
		assertFloat(t, "RetentionPct", res.RetentionPct, 90)
		assertFloat(t, "WearPct", res.WearPct, 10)
		assertFloat(t, "ChargePct", res.ChargePct, 50)
		assertBool(t, "PowerOnline", res.PowerOnline, false)
		assertBool(t, "Charging", res.Charging, false)
		assertBool(t, "Discharging", res.Discharging, true)
		assertInt(t, "RuntimeNowMin", res.RuntimeNowMin, 120)
		assertNilInt(t, "RuntimeFullMin", res.RuntimeFullMin)
		assertNilInt(t, "RuntimeNewMin", res.RuntimeNewMin)
		if res.RuntimeSource != "windows" {
			t.Fatalf("RuntimeSource = %q, want windows", res.RuntimeSource)
		}
	})

	t.Run("Win32 charging status and GPS percent with unknown Win32 runtime", func(t *testing.T) {
		in := battery.Input{
			Power: onAC(8, 70),
			Win32: []battery.Win32Battery{{
				Name: "Battery", DeviceID: "BAT0",
				BatteryStatus:            6, // charging
				EstimatedChargeRemaining: 80,
				EstimatedRunTime:         71582788, // "no estimate"
				DesignCapacity:           60000,
				FullChargeCapacity:       42000,
			}},
		}
		res := battery.Build(in)
		assertFloat(t, "DesignWh", res.DesignWh, 60)
		assertFloat(t, "FullWh", res.FullWh, 42)
		assertFloat(t, "RetentionPct", res.RetentionPct, 70)
		assertFloat(t, "WearPct", res.WearPct, 30)
		assertFloat(t, "ChargePct", res.ChargePct, 70) // GPS percent wins over Win32 here
		assertBool(t, "PowerOnline", res.PowerOnline, true)
		assertBool(t, "Charging", res.Charging, true)
		assertBool(t, "Discharging", res.Discharging, false)
		assertNilInt(t, "RuntimeNowMin", res.RuntimeNowMin)
		if res.RuntimeSource != "" {
			t.Fatalf("RuntimeSource = %q, want empty", res.RuntimeSource)
		}
	})

	t.Run("Win32 fills missing capacities when root\\wmi gave only status", func(t *testing.T) {
		in := battery.Input{
			Power: onBattery(255),
			Statuses: []battery.WMIStatus{{
				InstanceName: bat0, Discharging: true,
				RemainingCapacity: 20000, DischargeRate: 10000,
			}},
			Win32: []battery.Win32Battery{{
				Name: "Battery", DeviceID: "BAT0", BatteryStatus: 1,
				EstimatedChargeRemaining: 40,
				DesignCapacity:           60000,
				FullChargeCapacity:       42000,
			}},
		}
		res := battery.Build(in)
		if res.Count != 1 {
			t.Fatalf("Count = %d, want 1", res.Count)
		}
		assertFloat(t, "DesignWh", res.DesignWh, 60)
		assertFloat(t, "FullWh", res.FullWh, 42)
		assertFloat(t, "RetentionPct", res.RetentionPct, 70)
		assertFloat(t, "RemainingWh", res.RemainingWh, 20)
		assertFloat(t, "ChargePct", res.ChargePct, 47.6) // 20 / 42 from WMI capacities
		assertInt(t, "RuntimeNowMin", res.RuntimeNowMin, 120)
	})
}

func TestRuntimeSourcePriorityAndRounding(t *testing.T) {
	base := func() battery.Input {
		return battery.Input{
			Power:       onBattery(255),
			Static:      []battery.WMIStaticData{{InstanceName: bat0, DesignedCapacity: 60000}},
			FullCharged: []battery.WMIFullChargedCapacity{{InstanceName: bat0, FullChargedCapacity: 60000}},
			Statuses: []battery.WMIStatus{{
				InstanceName: bat0, Discharging: true,
				RemainingCapacity: 30000, DischargeRate: 10000,
			}},
		}
	}

	t.Run("BatteryRuntime wins over GPS", func(t *testing.T) {
		in := base()
		in.Power.BatteryLifeTime = 3600
		in.Runtimes = []battery.WMIRuntime{{InstanceName: bat0, EstimatedRuntime: 7200}}
		res := battery.Build(in)
		assertInt(t, "RuntimeNowMin", res.RuntimeNowMin, 120)
		if res.RuntimeSource != "windows" {
			t.Fatalf("RuntimeSource = %q, want windows", res.RuntimeSource)
		}
	})

	t.Run("GPS wins over Win32 EstimatedRunTime", func(t *testing.T) {
		in := base()
		in.Power.BatteryLifeTime = 3600
		in.Win32 = []battery.Win32Battery{{
			Name: "Battery", DeviceID: "BAT0", BatteryStatus: 1,
			EstimatedRunTime: 90, DesignCapacity: 60000, FullChargeCapacity: 60000,
		}}
		res := battery.Build(in)
		assertInt(t, "RuntimeNowMin", res.RuntimeNowMin, 60)
		if res.RuntimeSource != "windows" {
			t.Fatalf("RuntimeSource = %q, want windows", res.RuntimeSource)
		}
	})

	t.Run("Win32 EstimatedRunTime used when GPS has no estimate", func(t *testing.T) {
		in := base()
		in.Win32 = []battery.Win32Battery{{
			Name: "Battery", DeviceID: "BAT0", BatteryStatus: 1,
			EstimatedRunTime: 90, DesignCapacity: 60000, FullChargeCapacity: 60000,
		}}
		res := battery.Build(in)
		assertInt(t, "RuntimeNowMin", res.RuntimeNowMin, 90)
		if res.RuntimeSource != "windows" {
			t.Fatalf("RuntimeSource = %q, want windows", res.RuntimeSource)
		}
	})

	t.Run("Win32 unknown runtime sentinel is ignored", func(t *testing.T) {
		in := base()
		in.Win32 = []battery.Win32Battery{{
			Name: "Battery", DeviceID: "BAT0", BatteryStatus: 1,
			EstimatedRunTime: 71582788, DesignCapacity: 60000, FullChargeCapacity: 60000,
		}}
		res := battery.Build(in)
		assertInt(t, "RuntimeNowMin", res.RuntimeNowMin, 180) // calculated: 30 Wh / 10 W
		if res.RuntimeSource != "calculated" {
			t.Fatalf("RuntimeSource = %q, want calculated", res.RuntimeSource)
		}
	})

	t.Run("GPS zero-second runtime is ignored and calculated fallback used", func(t *testing.T) {
		in := base()
		in.Power.BatteryLifeTime = 0
		res := battery.Build(in)
		assertInt(t, "RuntimeNowMin", res.RuntimeNowMin, 180)
		if res.RuntimeSource != "calculated" {
			t.Fatalf("RuntimeSource = %q, want calculated", res.RuntimeSource)
		}
	})

	t.Run("rounding to whole minutes with minimum 1", func(t *testing.T) {
		cases := []struct {
			name  string
			input func() battery.Input
			want  int
			src   string
		}{
			{
				name: "WMI runtime 20 s -> 1 min",
				input: func() battery.Input {
					in := base()
					in.Runtimes = []battery.WMIRuntime{{InstanceName: bat0, EstimatedRuntime: 20}}
					return in
				},
				want: 1, src: "windows",
			},
			{
				name: "WMI runtime 89 s -> 1 min",
				input: func() battery.Input {
					in := base()
					in.Runtimes = []battery.WMIRuntime{{InstanceName: bat0, EstimatedRuntime: 89}}
					return in
				},
				want: 1, src: "windows",
			},
			{
				name: "WMI runtime 90 s -> 2 min",
				input: func() battery.Input {
					in := base()
					in.Runtimes = []battery.WMIRuntime{{InstanceName: bat0, EstimatedRuntime: 90}}
					return in
				},
				want: 2, src: "windows",
			},
			{
				name: "GPS 30 s -> 1 min",
				input: func() battery.Input {
					in := base()
					in.Power.BatteryLifeTime = 30
					return in
				},
				want: 1, src: "windows",
			},
			{
				name: "GPS 90 s -> 2 min",
				input: func() battery.Input {
					in := base()
					in.Power.BatteryLifeTime = 90
					return in
				},
				want: 2, src: "windows",
			},
			{
				name: "calculated 0.6 min -> 1 min",
				input: func() battery.Input {
					in := base()
					in.Statuses[0].RemainingCapacity = 100
					in.Statuses[0].DischargeRate = 10000
					return in
				},
				want: 1, src: "calculated",
			},
			{
				name: "calculated full 1.5 min -> 2 min (half away from zero)",
				input: func() battery.Input {
					in := base()
					in.Static[0].DesignedCapacity = 1000
					in.FullCharged[0].FullChargedCapacity = 1000
					in.Statuses[0].RemainingCapacity = 1000
					in.Statuses[0].DischargeRate = 40000 // 1 Wh / 40 W = 1.5 min
					return in
				},
				want: 2, src: "calculated",
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				res := battery.Build(tc.input())
				assertInt(t, "RuntimeNowMin", res.RuntimeNowMin, tc.want)
				if res.RuntimeSource != tc.src {
					t.Fatalf("RuntimeSource = %q, want %q", res.RuntimeSource, tc.src)
				}
			})
		}
	})
}

func TestChargePercentSourcesAndClamp(t *testing.T) {
	t.Run("remaining/full ratio wins over GPS percent", func(t *testing.T) {
		in := battery.Input{
			Power:       onBattery(90),
			Static:      []battery.WMIStaticData{{InstanceName: bat0, DesignedCapacity: 60000}},
			FullCharged: []battery.WMIFullChargedCapacity{{InstanceName: bat0, FullChargedCapacity: 42000}},
			Statuses: []battery.WMIStatus{{
				InstanceName: bat0, Discharging: true, RemainingCapacity: 20000, DischargeRate: 10000,
			}},
		}
		res := battery.Build(in)
		assertFloat(t, "ChargePct", res.ChargePct, 47.6)
	})

	t.Run("GPS percent used when remaining capacity is missing", func(t *testing.T) {
		in := battery.Input{
			Power:       onBattery(63),
			Static:      []battery.WMIStaticData{{InstanceName: bat0, DesignedCapacity: 60000}},
			FullCharged: []battery.WMIFullChargedCapacity{{InstanceName: bat0, FullChargedCapacity: 42000}},
		}
		res := battery.Build(in)
		assertFloat(t, "ChargePct", res.ChargePct, 63)
	})

	t.Run("remaining above full is clamped to 100", func(t *testing.T) {
		in := battery.Input{
			Power:       onBattery(255),
			Static:      []battery.WMIStaticData{{InstanceName: bat0, DesignedCapacity: 60000}},
			FullCharged: []battery.WMIFullChargedCapacity{{InstanceName: bat0, FullChargedCapacity: 42000}},
			Statuses: []battery.WMIStatus{{
				InstanceName: bat0, Discharging: true, RemainingCapacity: 50000, DischargeRate: 10000,
			}},
		}
		res := battery.Build(in)
		assertFloat(t, "ChargePct", res.ChargePct, 100)
	})

	t.Run("GPS 255 means unknown", func(t *testing.T) {
		in := battery.Input{
			Power:  onBattery(255),
			Static: []battery.WMIStaticData{{InstanceName: bat0, DesignedCapacity: 60000}},
		}
		res := battery.Build(in)
		assertNilFloat(t, "ChargePct", res.ChargePct)
	})
}

func TestUPSBatteriesAreExcluded(t *testing.T) {
	in := battery.Input{
		Power: onBattery(255),
		Static: []battery.WMIStaticData{
			{InstanceName: bat0, DeviceName: "Laptop Battery", DesignedCapacity: 60000},
			{InstanceName: "UPS0", DeviceName: "UPS Battery", DesignedCapacity: 100000},
			{InstanceName: "Uninterruptible Power Supply", DeviceName: "Backup", DesignedCapacity: 200000},
		},
		FullCharged: []battery.WMIFullChargedCapacity{
			{InstanceName: bat0, FullChargedCapacity: 50000},
			{InstanceName: "UPS0", FullChargedCapacity: 99000},
			{InstanceName: "Uninterruptible Power Supply", FullChargedCapacity: 199000},
		},
		Statuses: []battery.WMIStatus{
			{InstanceName: bat0, Discharging: true, RemainingCapacity: 25000, DischargeRate: 10000},
			{InstanceName: "UPS0", Discharging: true, RemainingCapacity: 90000, DischargeRate: 50000},
		},
		Cycles: []battery.WMICycleCount{
			{InstanceName: bat0, CycleCount: 100},
			{InstanceName: "UPS0", CycleCount: 999},
		},
		Win32: []battery.Win32Battery{
			{Name: "Battery", DeviceID: "BAT0", DesignCapacity: 60000, FullChargeCapacity: 50000, BatteryStatus: 1},
			{Name: "HID UPS Battery", DeviceID: "UPS0", DesignCapacity: 100000, FullChargeCapacity: 99000, BatteryStatus: 1},
		},
		Powercfg: []battery.PowercfgBattery{
			{ID: "Primary", DesignCapacity: 60000, FullChargeCapacity: 50000, CycleCount: 100},
			{ID: "UPS", DesignCapacity: 100000, FullChargeCapacity: 99000, CycleCount: 999},
		},
	}
	res := battery.Build(in)
	if res.Count != 1 {
		t.Fatalf("Count = %d, want 1 (UPS excluded)", res.Count)
	}
	assertFloat(t, "DesignWh", res.DesignWh, 60)
	assertFloat(t, "FullWh", res.FullWh, 50)
	assertFloat(t, "RemainingWh", res.RemainingWh, 25)
	assertFloat(t, "RetentionPct", res.RetentionPct, 83.3)
	assertFloat(t, "WearPct", res.WearPct, 16.7)
	assertFloat(t, "ChargePct", res.ChargePct, 50)
	assertInt(t, "CycleCount", res.CycleCount, 100)
	assertFloat(t, "DischargeRateW", res.DischargeRateW, 10)
}

func TestNeedsPowercfg(t *testing.T) {
	cases := []struct {
		name string
		in   battery.Input
		want bool
	}{
		{
			name: "no battery",
			in:   battery.Input{Power: onAC(128, 255)},
			want: false,
		},
		{
			name: "battery from GPS only",
			in:   battery.Input{Power: onBattery(50)},
			want: true,
		},
		{
			name: "WMI gives design and full",
			in: battery.Input{
				Power:       onBattery(255),
				Static:      []battery.WMIStaticData{{InstanceName: bat0, DesignedCapacity: 60000}},
				FullCharged: []battery.WMIFullChargedCapacity{{InstanceName: bat0, FullChargedCapacity: 42000}},
			},
			want: false,
		},
		{
			name: "WMI gives only design",
			in: battery.Input{
				Power:  onBattery(255),
				Static: []battery.WMIStaticData{{InstanceName: bat0, DesignedCapacity: 60000}},
			},
			want: true,
		},
		{
			name: "WMI gives only full",
			in: battery.Input{
				Power:       onBattery(255),
				FullCharged: []battery.WMIFullChargedCapacity{{InstanceName: bat0, FullChargedCapacity: 42000}},
			},
			want: true,
		},
		{
			name: "WMI missing full but Win32 gives both",
			in: battery.Input{
				Power:  onBattery(255),
				Static: []battery.WMIStaticData{{InstanceName: bat0, DesignedCapacity: 60000}},
				Win32: []battery.Win32Battery{{
					Name: "Battery", DeviceID: "BAT0", DesignCapacity: 60000, FullChargeCapacity: 42000,
				}},
			},
			want: false,
		},
		{
			name: "two batteries, WMI gives design for one, Win32 gives both",
			in: battery.Input{
				Power: onBattery(255),
				Static: []battery.WMIStaticData{
					{InstanceName: "BAT0", DesignedCapacity: 40000},
					{InstanceName: "BAT1"},
				},
				Win32: []battery.Win32Battery{
					{Name: "Battery 0", DeviceID: "BAT0", DesignCapacity: 40000, FullChargeCapacity: 38000},
					{Name: "Battery 1", DeviceID: "BAT1", DesignCapacity: 20000, FullChargeCapacity: 18000},
				},
			},
			want: false,
		},
		{
			name: "two batteries, one design missing everywhere",
			in: battery.Input{
				Power: onBattery(255),
				Static: []battery.WMIStaticData{
					{InstanceName: "BAT0", DesignedCapacity: 40000},
					{InstanceName: "BAT1"},
				},
				FullCharged: []battery.WMIFullChargedCapacity{
					{InstanceName: "BAT0", FullChargedCapacity: 38000},
					{InstanceName: "BAT1", FullChargedCapacity: 18000},
				},
			},
			want: true,
		},
		{
			name: "UPS only is not a battery",
			in: battery.Input{
				Static: []battery.WMIStaticData{{InstanceName: "UPS0", DeviceName: "UPS Battery", DesignedCapacity: 100000}},
			},
			want: false,
		},
		{
			name: "only cycles missing does not trigger powercfg",
			in: battery.Input{
				Power:       onBattery(255),
				Static:      []battery.WMIStaticData{{InstanceName: bat0, DesignedCapacity: 60000}},
				FullCharged: []battery.WMIFullChargedCapacity{{InstanceName: bat0, FullChargedCapacity: 42000}},
			},
			want: false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := battery.NeedsPowercfg(tc.in); got != tc.want {
				t.Fatalf("NeedsPowercfg = %v, want %v", got, tc.want)
			}
		})
	}
}
