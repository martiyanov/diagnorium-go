package battery_test

import (
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/martiyanov/diagnorium-go/internal/battery"
)

const powercfgXMLTwoBatteries = `<?xml version="1.0" encoding="UTF-8"?>
<BatteryReport xmlns="http://schemas.microsoft.com/battery/2012">
  <Batteries>
    <Battery>
      <Id>Primary</Id>
      <Manufacturer>SECRET-MANUFACTURER</Manufacturer>
      <SerialNumber>SECRET-SERIAL-123</SerialNumber>
      <DesignCapacity>62160</DesignCapacity>
      <FullChargeCapacity>49206</FullChargeCapacity>
      <CycleCount>438</CycleCount>
    </Battery>
    <Battery>
      <Id>Secondary</Id>
      <Name>SECRET-NAME</Name>
      <DesignCapacity>30000</DesignCapacity>
      <FullChargeCapacity>28000</FullChargeCapacity>
      <CycleCount>112</CycleCount>
    </Battery>
  </Batteries>
  <RecentUsage>
    <Usage>
      <Battery>Primary</Battery>
    </Usage>
  </RecentUsage>
</BatteryReport>`

func TestParsePowercfgXMLNamespaceAndTwoBatteries(t *testing.T) {
	rows, err := battery.ParsePowercfgXML([]byte(powercfgXMLTwoBatteries))
	if err != nil {
		t.Fatalf("ParsePowercfgXML: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("parsed %d batteries, want 2", len(rows))
	}
	want := []battery.PowercfgBattery{
		{ID: "Primary", DesignCapacity: 62160, FullChargeCapacity: 49206, CycleCount: 438},
		{ID: "Secondary", Name: "SECRET-NAME", DesignCapacity: 30000, FullChargeCapacity: 28000, CycleCount: 112},
	}
	for i, w := range want {
		if rows[i] != w {
			t.Fatalf("row %d = %+v, want %+v", i, rows[i], w)
		}
	}
}

func TestParsePowercfgXMLToleratesBOMAndUTF16(t *testing.T) {
	const one = `<?xml version="1.0" encoding="UTF-16"?>
<BatteryReport xmlns="http://schemas.microsoft.com/battery/2012">
  <Batteries>
    <Battery>
      <Id>Primary</Id>
      <DesignCapacity>60000</DesignCapacity>
      <FullChargeCapacity>42000</FullChargeCapacity>
      <CycleCount>5</CycleCount>
    </Battery>
  </Batteries>
</BatteryReport>`

	t.Run("UTF-8 BOM", func(t *testing.T) {
		data := append([]byte{0xEF, 0xBB, 0xBF}, []byte(strings.Replace(one, ` encoding="UTF-16"`, "", 1))...)
		rows, err := battery.ParsePowercfgXML(data)
		if err != nil {
			t.Fatalf("ParsePowercfgXML: %v", err)
		}
		if len(rows) != 1 || rows[0].DesignCapacity != 60000 || rows[0].FullChargeCapacity != 42000 || rows[0].CycleCount != 5 {
			t.Fatalf("unexpected rows: %+v", rows)
		}
	})

	t.Run("UTF-16LE with BOM", func(t *testing.T) {
		units := utf16.Encode([]rune(one))
		data := []byte{0xFF, 0xFE}
		for _, u := range units {
			data = append(data, byte(u), byte(u>>8))
		}
		rows, err := battery.ParsePowercfgXML(data)
		if err != nil {
			t.Fatalf("ParsePowercfgXML: %v", err)
		}
		if len(rows) != 1 || rows[0].DesignCapacity != 60000 || rows[0].FullChargeCapacity != 42000 || rows[0].CycleCount != 5 {
			t.Fatalf("unexpected rows: %+v", rows)
		}
	})
}

func TestParsePowercfgXMLZerosAndEmptyValues(t *testing.T) {
	const data = `<BatteryReport xmlns="http://schemas.microsoft.com/battery/2012">
  <Batteries>
    <Battery>
      <Id>Primary</Id>
      <DesignCapacity>0</DesignCapacity>
      <FullChargeCapacity></FullChargeCapacity>
      <CycleCount>4294967295</CycleCount>
    </Battery>
    <Battery>
      <Id>Secondary</Id>
      <DesignCapacity>abc</DesignCapacity>
      <FullChargeCapacity>-5</FullChargeCapacity>
      <CycleCount>0</CycleCount>
    </Battery>
  </Batteries>
</BatteryReport>`
	rows, err := battery.ParsePowercfgXML([]byte(data))
	if err != nil {
		t.Fatalf("ParsePowercfgXML: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("parsed %d batteries, want 2", len(rows))
	}
	for i, r := range rows {
		if r.DesignCapacity != 0 || r.FullChargeCapacity != 0 || r.CycleCount != 0 {
			t.Fatalf("row %d = %+v, want all zeros (no data)", i, r)
		}
	}

	// With GPS confirming a battery, zero XML values must not become zeros in
	// the report: every numeric field stays nil.
	res := battery.Build(battery.Input{Power: onAC(1, 70), Powercfg: rows})
	if !res.Present || res.Count != 2 {
		t.Fatalf("Present/Count = %v/%d, want true/2", res.Present, res.Count)
	}
	assertNilFloat(t, "DesignWh", res.DesignWh)
	assertNilFloat(t, "FullWh", res.FullWh)
	assertNilFloat(t, "RetentionPct", res.RetentionPct)
	assertNilFloat(t, "WearPct", res.WearPct)
	assertNilInt(t, "CycleCount", res.CycleCount)
	assertFloat(t, "ChargePct", res.ChargePct, 70)
}

func TestParsePowercfgXMLMalformed(t *testing.T) {
	cases := map[string]string{
		"empty":          "",
		"truncated":      `<BatteryReport><Batteries><Battery></Batteries>`,
		"wrong root":     `<Report><Batteries/></Report>`,
		"not xml at all": `DesignCapacity=60000`,
	}
	for name, data := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := battery.ParsePowercfgXML([]byte(data)); err == nil {
				t.Fatal("ParsePowercfgXML must fail on malformed input")
			}
		})
	}
}

func TestBuildWithPowercfgXMLFallback(t *testing.T) {
	t.Run("XML fills missing design and full capacities", func(t *testing.T) {
		in := battery.Input{
			Power:    onBattery(255),
			Powercfg: []battery.PowercfgBattery{{ID: "Primary", DesignCapacity: 60000, FullChargeCapacity: 42000}},
		}
		res := battery.Build(in)
		if res.Count != 1 {
			t.Fatalf("Count = %d, want 1", res.Count)
		}
		assertFloat(t, "DesignWh", res.DesignWh, 60)
		assertFloat(t, "FullWh", res.FullWh, 42)
		assertFloat(t, "RetentionPct", res.RetentionPct, 70)
		assertFloat(t, "WearPct", res.WearPct, 30)
	})

	t.Run("root\\wmi capacities win over XML", func(t *testing.T) {
		in := battery.Input{
			Power:       onBattery(255),
			Static:      []battery.WMIStaticData{{InstanceName: bat0, DesignedCapacity: 60000}},
			FullCharged: []battery.WMIFullChargedCapacity{{InstanceName: bat0, FullChargedCapacity: 42000}},
			Powercfg:    []battery.PowercfgBattery{{ID: "Primary", DesignCapacity: 90000, FullChargeCapacity: 80000}},
		}
		res := battery.Build(in)
		assertFloat(t, "DesignWh", res.DesignWh, 60)
		assertFloat(t, "FullWh", res.FullWh, 42)
		assertFloat(t, "RetentionPct", res.RetentionPct, 70)
	})

	t.Run("XML fills only the missing field and cycles", func(t *testing.T) {
		in := battery.Input{
			Power:  onBattery(255),
			Static: []battery.WMIStaticData{{InstanceName: bat0, DesignedCapacity: 60000}},
			Powercfg: []battery.PowercfgBattery{{
				ID: "Primary", DesignCapacity: 61000, FullChargeCapacity: 42000, CycleCount: 438,
			}},
		}
		res := battery.Build(in)
		assertFloat(t, "DesignWh", res.DesignWh, 60) // WMI design kept
		assertFloat(t, "FullWh", res.FullWh, 42)     // XML full used
		assertFloat(t, "RetentionPct", res.RetentionPct, 70)
		assertInt(t, "CycleCount", res.CycleCount, 438) // XML cycles used when WMI has none
	})

	t.Run("two XML batteries with a zero value stay unknown", func(t *testing.T) {
		in := battery.Input{
			Power: onBattery(255),
			Powercfg: []battery.PowercfgBattery{
				{ID: "Primary", DesignCapacity: 60000, FullChargeCapacity: 42000, CycleCount: 100},
				{ID: "Secondary", DesignCapacity: 0, FullChargeCapacity: 20000, CycleCount: 0},
			},
		}
		res := battery.Build(in)
		if res.Count != 2 {
			t.Fatalf("Count = %d, want 2", res.Count)
		}
		assertNilFloat(t, "DesignWh", res.DesignWh) // design incomplete -> not summed
		assertFloat(t, "FullWh", res.FullWh, 62)    // both full capacities reported
		assertNilFloat(t, "RetentionPct", res.RetentionPct)
		assertNilInt(t, "CycleCount", res.CycleCount)
	})
}

func TestApplyPowercfgMergesIntoResult(t *testing.T) {
	t.Run("worker result without capacities gets XML capacities, cycles and forecasts", func(t *testing.T) {
		// The worker only saw root\wmi BatteryStatus: no design/full capacity.
		base := battery.Build(battery.Input{
			Power: onBattery(255),
			Statuses: []battery.WMIStatus{{
				InstanceName: bat0, Discharging: true,
				RemainingCapacity: 35700, DischargeRate: 10000,
			}},
		})
		if base.DesignWh != nil || base.FullWh != nil {
			t.Fatalf("precondition failed: %+v", base)
		}
		assertInt(t, "worker RuntimeNowMin", base.RuntimeNowMin, 214)
		if base.RuntimeSource != "calculated" {
			t.Fatalf("worker RuntimeSource = %q, want calculated", base.RuntimeSource)
		}
		if !battery.NeedsPowercfgResult(&base) {
			t.Fatal("NeedsPowercfgResult must be true before XML is applied")
		}

		battery.ApplyPowercfg(&base, []battery.PowercfgBattery{{
			ID: "Primary", DesignCapacity: 60000, FullChargeCapacity: 42000, CycleCount: 438,
		}})
		assertFloat(t, "DesignWh", base.DesignWh, 60)
		assertFloat(t, "FullWh", base.FullWh, 42)
		assertFloat(t, "RetentionPct", base.RetentionPct, 70)
		assertFloat(t, "WearPct", base.WearPct, 30)
		assertFloat(t, "ChargePct", base.ChargePct, 85)
		assertInt(t, "CycleCount", base.CycleCount, 438)
		assertInt(t, "RuntimeNowMin", base.RuntimeNowMin, 214)
		assertInt(t, "RuntimeFullMin", base.RuntimeFullMin, 252)
		assertInt(t, "RuntimeNewMin", base.RuntimeNewMin, 360)
		if base.RuntimeSource != "calculated" {
			t.Fatalf("RuntimeSource = %q, want calculated", base.RuntimeSource)
		}
		if battery.NeedsPowercfgResult(&base) {
			t.Fatal("NeedsPowercfgResult must be false after XML is applied")
		}
	})

	t.Run("existing complete capacities are not overwritten", func(t *testing.T) {
		res := battery.Build(freshInput())
		before := res
		battery.ApplyPowercfg(&res, []battery.PowercfgBattery{{
			ID: "Primary", DesignCapacity: 90000, FullChargeCapacity: 80000,
		}})
		assertFloat(t, "DesignWh", res.DesignWh, 60)
		assertFloat(t, "FullWh", res.FullWh, 60)
		assertFloat(t, "RetentionPct", res.RetentionPct, 100)
		assertNilInt(t, "CycleCount", res.CycleCount)
		if before.CycleCount != nil {
			t.Fatalf("unexpected cycle count before merge: %v", *before.CycleCount)
		}
	})

	t.Run("mismatched battery count leaves the result untouched", func(t *testing.T) {
		res := battery.Result{Present: true, Count: 2, PowerOnline: boolPtr(true)}
		battery.ApplyPowercfg(&res, []battery.PowercfgBattery{{ID: "Primary", DesignCapacity: 60000, FullChargeCapacity: 42000}})
		if res.Count != 2 {
			t.Fatalf("Count = %d, want 2", res.Count)
		}
		if res.DesignWh != nil || res.FullWh != nil || res.RetentionPct != nil {
			t.Fatalf("XML with a different battery count must be ignored: %+v", res)
		}
	})

	t.Run("XML revealing more batteries updates Count and sums them", func(t *testing.T) {
		res := battery.Result{Present: true, Count: 1, PowerOnline: boolPtr(false), Discharging: boolPtr(true)}
		battery.ApplyPowercfg(&res, []battery.PowercfgBattery{
			{ID: "Primary", DesignCapacity: 30000, FullChargeCapacity: 25000, CycleCount: 10},
			{ID: "Secondary", DesignCapacity: 30000, FullChargeCapacity: 25000, CycleCount: 20},
		})
		if res.Count != 2 {
			t.Fatalf("Count = %d, want 2", res.Count)
		}
		assertFloat(t, "DesignWh", res.DesignWh, 60)
		assertFloat(t, "FullWh", res.FullWh, 50)
		assertFloat(t, "RetentionPct", res.RetentionPct, 83.3)
		assertFloat(t, "WearPct", res.WearPct, 16.7)
		assertInt(t, "CycleCount", res.CycleCount, 30)
	})

	t.Run("cycles are not summed when one XML battery has zero cycles", func(t *testing.T) {
		res := battery.Build(battery.Input{
			Power:       onAC(1, 255),
			Static:      []battery.WMIStaticData{{InstanceName: "BAT0", DesignedCapacity: 40000}, {InstanceName: "BAT1", DesignedCapacity: 20000}},
			FullCharged: []battery.WMIFullChargedCapacity{{InstanceName: "BAT0", FullChargedCapacity: 38000}, {InstanceName: "BAT1", FullChargedCapacity: 18000}},
		})
		battery.ApplyPowercfg(&res, []battery.PowercfgBattery{
			{ID: "Primary", DesignCapacity: 40000, FullChargeCapacity: 38000, CycleCount: 100},
			{ID: "Secondary", DesignCapacity: 20000, FullChargeCapacity: 18000, CycleCount: 0},
		})
		assertNilInt(t, "CycleCount", res.CycleCount)
	})

	t.Run("UPS entries in XML are ignored", func(t *testing.T) {
		res := battery.Result{Present: true, Count: 1, PowerOnline: boolPtr(false), Discharging: boolPtr(true)}
		battery.ApplyPowercfg(&res, []battery.PowercfgBattery{
			{ID: "UPS", Name: "Uninterruptible Power Supply", DesignCapacity: 100000, FullChargeCapacity: 99000, CycleCount: 999},
			{ID: "Primary", DesignCapacity: 60000, FullChargeCapacity: 42000, CycleCount: 438},
		})
		assertFloat(t, "DesignWh", res.DesignWh, 60)
		assertFloat(t, "FullWh", res.FullWh, 42)
		assertFloat(t, "RetentionPct", res.RetentionPct, 70)
		assertInt(t, "CycleCount", res.CycleCount, 438)
	})

	t.Run("no forecast is derived on AC", func(t *testing.T) {
		res := battery.Result{
			Present: true, Count: 1,
			PowerOnline: boolPtr(true), Charging: boolPtr(true), Discharging: boolPtr(false),
			DischargeRateW: floatPtrTest(10),
		}
		battery.ApplyPowercfg(&res, []battery.PowercfgBattery{{ID: "Primary", DesignCapacity: 60000, FullChargeCapacity: 42000}})
		assertFloat(t, "DesignWh", res.DesignWh, 60)
		assertFloat(t, "FullWh", res.FullWh, 42)
		assertFloat(t, "RetentionPct", res.RetentionPct, 70)
		assertNilInt(t, "RuntimeNowMin", res.RuntimeNowMin)
		assertNilInt(t, "RuntimeFullMin", res.RuntimeFullMin)
		assertNilInt(t, "RuntimeNewMin", res.RuntimeNewMin)
		if res.RuntimeSource != "" {
			t.Fatalf("RuntimeSource = %q, want empty", res.RuntimeSource)
		}
	})

	t.Run("partial XML is not used for retention", func(t *testing.T) {
		res := battery.Result{Present: true, Count: 2, PowerOnline: boolPtr(false), Discharging: boolPtr(true)}
		battery.ApplyPowercfg(&res, []battery.PowercfgBattery{
			{ID: "Primary", DesignCapacity: 30000, FullChargeCapacity: 25000, CycleCount: 5},
			{ID: "Secondary", DesignCapacity: 0, FullChargeCapacity: 25000, CycleCount: 6},
		})
		assertNilFloat(t, "DesignWh", res.DesignWh)
		assertFloat(t, "FullWh", res.FullWh, 50) // full capacities are complete
		assertNilFloat(t, "RetentionPct", res.RetentionPct)
		assertInt(t, "CycleCount", res.CycleCount, 11) // both cycle counters are reported
	})

	t.Run("nil/absent results are safe", func(t *testing.T) {
		battery.ApplyPowercfg(nil, []battery.PowercfgBattery{{ID: "Primary", DesignCapacity: 60000}})
		res := battery.Result{Present: false}
		battery.ApplyPowercfg(&res, []battery.PowercfgBattery{{ID: "Primary", DesignCapacity: 60000}})
		if res.DesignWh != nil || res.Count != 0 {
			t.Fatalf("absent battery must stay untouched: %+v", res)
		}
		ok := battery.Build(freshInput())
		battery.ApplyPowercfg(&ok, nil)
		assertFloat(t, "DesignWh", ok.DesignWh, 60)
	})
}

func TestNeedsPowercfgResult(t *testing.T) {
	complete := battery.Build(freshInput())
	if battery.NeedsPowercfgResult(&complete) {
		t.Fatal("complete result must not need powercfg")
	}
	noCaps := battery.Build(battery.Input{Power: onBattery(50)})
	if !battery.NeedsPowercfgResult(&noCaps) {
		t.Fatal("battery without capacities must need powercfg")
	}
	onlyDesign := battery.Build(battery.Input{
		Power:  onBattery(255),
		Static: []battery.WMIStaticData{{InstanceName: bat0, DesignedCapacity: 60000}},
	})
	if !battery.NeedsPowercfgResult(&onlyDesign) {
		t.Fatal("battery without full capacity must need powercfg")
	}
	if battery.NeedsPowercfgResult(nil) {
		t.Fatal("nil result must not need powercfg")
	}
	absent := battery.Result{Present: false}
	if battery.NeedsPowercfgResult(&absent) {
		t.Fatal("absent battery must not need powercfg")
	}
	if battery.NeedsPowercfgResult(&battery.Result{Present: true, Count: 1, DesignWh: floatPtrTest(60), FullWh: floatPtrTest(60), RetentionPct: floatPtrTest(100)}) {
		t.Fatal("complete manual result must not need powercfg")
	}
}

// floatPtrTest and boolPtr are local helpers so the tests do not depend on
// unexported helpers of the battery package.
func floatPtrTest(v float64) *float64 { return &v }

func boolPtr(v bool) *bool { return &v }
