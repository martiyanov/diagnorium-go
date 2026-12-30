package battery_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/martiyanov/diagnorium-go/internal/battery"
	"github.com/martiyanov/diagnorium-go/internal/reportmodel"
)

func TestReportModelBatteryWiring(t *testing.T) {
	if !containsID(reportmodel.AllModuleIDs, "battery.health") {
		t.Fatalf("AllModuleIDs = %v, want it to contain battery.health", reportmodel.AllModuleIDs)
	}
	if got := len(reportmodel.AllModuleIDs); got != 16 {
		t.Fatalf("AllModuleIDs has %d entries, want 16", got)
	}
	r := reportmodel.New(time.Unix(0, 0))
	if r.Agent.Version != "1.8.0" {
		t.Fatalf("Agent.Version = %q, want 1.8.0", r.Agent.Version)
	}
	if r.Battery != nil {
		t.Fatal("new report must not have Battery before the module is applied")
	}
	data, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), `"battery"`) {
		t.Fatalf("report without a battery must omit the battery field: %s", data)
	}
}

func TestReportBatteryJSONRoundTripAndNoPII(t *testing.T) {
	const (
		secretSerial   = "SECRET-SERIAL-123"
		secretMaker    = "SECRET-MANUFACTURER"
		secretDevice   = "SECRET-DEVICE-NAME"
		secretInstance = `ACPI\SECRET-INSTANCE\1_0`
		secretWinName  = "SECRET-WIN32-NAME"
		secretWinID    = "SECRET-WIN32-ID"
		secretXMLID    = "SECRET-XML-ID"
		secretXMLName  = "SECRET-XML-NAME"
		secretXMLMaker = "SECRET-XML-MANUFACTURER"
	)
	in := battery.Input{
		Power: onBattery(85),
		Static: []battery.WMIStaticData{{
			InstanceName: secretInstance, DeviceName: secretDevice,
			ManufactureName: secretMaker, SerialNumber: secretSerial,
			DesignedCapacity: 60000, DesignVoltage: 11400,
		}},
		FullCharged: []battery.WMIFullChargedCapacity{{InstanceName: secretInstance, FullChargedCapacity: 42000}},
		Statuses: []battery.WMIStatus{{
			InstanceName: secretInstance, Discharging: true,
			RemainingCapacity: 35700, DischargeRate: 10000,
		}},
		Cycles: []battery.WMICycleCount{{InstanceName: secretInstance, CycleCount: 438}},
		Win32: []battery.Win32Battery{{
			Name: secretWinName, DeviceID: secretWinID,
			BatteryStatus: 1, EstimatedChargeRemaining: 85, EstimatedRunTime: 214,
			DesignCapacity: 60000, FullChargeCapacity: 42000,
		}},
		Powercfg: []battery.PowercfgBattery{{
			ID: secretXMLID, Name: secretXMLName,
			DesignCapacity: 60000, FullChargeCapacity: 42000, CycleCount: 438,
		}},
	}
	res := battery.Build(in)
	if !res.Present || res.Count != 1 {
		t.Fatalf("Present/Count = %v/%d, want true/1", res.Present, res.Count)
	}

	r := reportmodel.New(time.Unix(0, 0))
	r.Battery = &res
	data, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, secret := range []string{
		secretSerial, secretMaker, secretDevice, secretInstance,
		secretWinName, secretWinID, secretXMLID, secretXMLName, secretXMLMaker,
		"SECRET",
	} {
		if strings.Contains(text, secret) {
			t.Fatalf("report JSON leaks %q: %s", secret, text)
		}
	}
	var sections map[string]json.RawMessage
	if err := json.Unmarshal(data, &sections); err != nil {
		t.Fatal(err)
	}
	batteryJSON := string(sections["battery"])
	for _, banned := range []string{
		"ACPI", "ManufactureName", "SerialNumber", "InstanceName",
		"DeviceName", "Manufacturer", "DeviceID", "Manufacture", "SECRET", "PNP0C0A",
	} {
		if strings.Contains(batteryJSON, banned) {
			t.Fatalf("battery JSON leaks %q: %s", banned, batteryJSON)
		}
	}
	for _, want := range []string{
		`"battery":{`,
		`"present":true`,
		`"count":1`,
		`"design_wh":60`,
		`"full_charge_wh":42`,
		`"remaining_wh":35.7`,
		`"capacity_retention_percent":70`,
		`"wear_percent":30`,
		`"charge_percent":85`,
		`"cycle_count":438`,
		`"power_online":false`,
		`"charging":false`,
		`"discharging":true`,
		`"discharge_rate_w":10`,
		`"runtime_now_minutes":214`,
		`"runtime_full_charge_minutes":252`,
		`"runtime_new_battery_minutes":360`,
		`"runtime_source":"windows"`, // Win32_Battery.EstimatedRunTime = 214 min
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("report JSON missing %s: %s", want, text)
		}
	}

	var decoded reportmodel.Report
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatalf("unmarshal report: %v", err)
	}
	if decoded.Battery == nil || !decoded.Battery.Present {
		t.Fatalf("decoded Battery = %+v, want present", decoded.Battery)
	}
	assertFloat(t, "decoded RetentionPct", decoded.Battery.RetentionPct, 70)
	assertInt(t, "decoded CycleCount", decoded.Battery.CycleCount, 438)
	assertFloat(t, "decoded RemainingWh", decoded.Battery.RemainingWh, 35.7)
}

func TestReportBatteryAbsentJSON(t *testing.T) {
	r := reportmodel.New(time.Unix(0, 0))
	res := battery.Build(battery.Input{Power: battery.PowerStatus{
		Available: true, ACLineStatus: 1, BatteryFlag: 128, BatteryLifePercent: 255,
		BatteryLifeTime: 0xFFFFFFFF, BatteryFullLifeTime: 0xFFFFFFFF,
	}})
	if res.Present {
		t.Fatal("desktop/VM input must not be present")
	}
	r.Battery = &res
	data, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if !strings.Contains(text, `"battery":{"present":false}`) {
		t.Fatalf("report JSON = %s, want battery present:false", text)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatal(err)
	}
	if got := string(raw["battery"]); got != `{"present":false}` {
		t.Fatalf("battery JSON = %s, want only {\"present\":false}", got)
	}
}

func containsID(ids []string, want string) bool {
	for _, id := range ids {
		if id == want {
			return true
		}
	}
	return false
}
