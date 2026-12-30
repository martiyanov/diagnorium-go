// Package battery normalizes Windows battery data into the optional schema 0.2
// "battery" section of the Diagnorium report.
//
// The package is portable and has no Windows dependencies: the Windows
// collector (internal/wincollect) reads raw rows from GetSystemPowerStatus,
// WMI (root\wmi and root\cimv2 Win32_Battery) and powercfg /batteryreport /xml,
// and passes them here as raw samples. This package matches rows of the same
// battery, excludes UPS devices, applies the formulas and fills Result.
//
// Privacy: only aggregate numbers leave this package. DeviceName,
// InstanceName, ManufactureName, SerialNumber and Win32_Battery Name/DeviceID
// stay in memory solely for matching rows of one battery and for UPS
// filtering; Result has no field that can carry them, so they never appear in
// the report JSON.
//
// Missing data stays nil (omitted from JSON) instead of zero. Zero and
// 0xFFFFFFFF in WMI capacities, cycle counters and runtimes mean "not
// reported"; a cycle count of zero is not shown as a fact. Retention is
// FullChargeCapacity / DesignCapacity * 100 (one decimal); wear is
// max(0, 100 - retention), so a battery above its design capacity never shows
// negative wear.
package battery

import (
	"math"
	"strings"
)

const (
	// unknownSeconds is the WMI "no estimate" sentinel for runtime values.
	unknownSeconds = uint32(0xFFFFFFFF)
	// unknownWin32Runtime is Win32_Battery.EstimatedRunTime "unknown" (and
	// anything above it is treated as not reported).
	unknownWin32Runtime = uint32(71582788)
	noSystemBatteryFlag = uint8(128)
	unknownBatteryFlag  = uint8(255)
)

// Result is the schema 0.2 "battery" section. Pointer fields are nil when the
// value is unknown; they are omitted from JSON by omitempty.
//
// There are three distinct states:
//   - Present: a real (non-UPS) battery was found; pointers carry whatever
//     Windows reported and stay nil for unknown values.
//   - Present=false without DataUnavailable: Windows explicitly reported that
//     the system has no battery (GetSystemPowerStatus BatteryFlag 128), so a
//     desktop or a VM without a battery is a normal "no battery" result.
//   - Present=false with DataUnavailable: no battery rows were found and the
//     system power status was unavailable or did not confirm the absence of a
//     battery. A failed WMI query alone never means "there is no battery";
//     the report says that battery information could not be obtained.
type Result struct {
	Present         bool     `json:"present"`
	DataUnavailable bool     `json:"data_unavailable,omitempty"`
	Count           int      `json:"count,omitempty"`
	DesignWh        *float64 `json:"design_wh,omitempty"`
	FullWh          *float64 `json:"full_charge_wh,omitempty"`
	RemainingWh     *float64 `json:"remaining_wh,omitempty"`
	RetentionPct    *float64 `json:"capacity_retention_percent,omitempty"`
	WearPct         *float64 `json:"wear_percent,omitempty"`
	ChargePct       *float64 `json:"charge_percent,omitempty"`
	CycleCount      *int     `json:"cycle_count,omitempty"`
	PowerOnline     *bool    `json:"power_online,omitempty"`
	Charging        *bool    `json:"charging,omitempty"`
	Discharging     *bool    `json:"discharging,omitempty"`
	DischargeRateW  *float64 `json:"discharge_rate_w,omitempty"`
	RuntimeNowMin   *int     `json:"runtime_now_minutes,omitempty"`
	RuntimeFullMin  *int     `json:"runtime_full_charge_minutes,omitempty"`
	RuntimeNewMin   *int     `json:"runtime_new_battery_minutes,omitempty"`
	RuntimeSource   string   `json:"runtime_source,omitempty"` // "windows" | "calculated"
}

// PowerStatus mirrors SYSTEM_POWER_STATUS from GetSystemPowerStatus.
// Available is false when the API could not be read; the other fields then
// carry no meaning and are ignored. BatteryFlag 128 (no system battery), 255
// (unknown) and 0 (no data) are not treated as a battery signal.
type PowerStatus struct {
	Available           bool
	ACLineStatus        uint8  // 0 = off AC, 1 = on AC, 255 = unknown
	BatteryFlag         uint8  // bit 8 = charging; 128 = no battery; 255 = unknown
	BatteryLifePercent  uint8  // 0..100; 255 = unknown
	BatteryLifeTime     uint32 // seconds; 0xFFFFFFFF = unknown
	BatteryFullLifeTime uint32 // seconds; 0xFFFFFFFF = unknown
}

// WMIStaticData mirrors one root\wmi BatteryStaticData row. InstanceName,
// DeviceName, ManufactureName and SerialNumber are used only for matching and
// UPS filtering.
type WMIStaticData struct {
	InstanceName     string
	DeviceName       string
	ManufactureName  string
	SerialNumber     string
	Chemistry        uint32
	DesignedCapacity uint32 // mWh
	DesignVoltage    uint32 // mV
}

// WMIFullChargedCapacity mirrors one root\wmi BatteryFullChargedCapacity row.
type WMIFullChargedCapacity struct {
	InstanceName        string
	FullChargedCapacity uint32 // mWh
}

// WMICycleCount mirrors one root\wmi BatteryCycleCount row.
type WMICycleCount struct {
	InstanceName string
	CycleCount   uint32
}

// WMIStatus mirrors one root\wmi BatteryStatus row.
type WMIStatus struct {
	InstanceName      string
	PowerOnline       bool
	Charging          bool
	Discharging       bool
	Critical          bool
	RemainingCapacity uint32 // mWh
	DischargeRate     uint32 // mW
	ChargeRate        uint32 // mW
	Voltage           uint32 // mV
}

// WMIRuntime mirrors one root\wmi BatteryRuntime row.
type WMIRuntime struct {
	InstanceName     string
	EstimatedRuntime uint32 // seconds; 0xFFFFFFFF = no estimate
}

// Win32Battery mirrors one root\cimv2 Win32_Battery row. Name and DeviceID are
// used only for UPS filtering and row matching.
type Win32Battery struct {
	Name                     string
	DeviceID                 string
	BatteryStatus            uint16
	EstimatedChargeRemaining uint16
	EstimatedRunTime         uint32 // minutes; 71582788 = no estimate
	DesignCapacity           uint32 // mWh
	FullChargeCapacity       uint32 // mWh
	DesignVoltage            uint64 // mV
	Chemistry                uint16
	TimeToFullCharge         uint32
	ExpectedLife             uint32
}

// PowercfgBattery is one <Battery> entry from `powercfg /batteryreport /xml`.
// ID and Name are used only for UPS filtering.
type PowercfgBattery struct {
	ID                 string
	Name               string
	DesignCapacity     uint32 // mWh
	FullChargeCapacity uint32 // mWh
	CycleCount         uint32
}

// Input is everything collected before normalization. Slices may be nil.
type Input struct {
	Power       PowerStatus
	Static      []WMIStaticData
	FullCharged []WMIFullChargedCapacity
	Cycles      []WMICycleCount
	Statuses    []WMIStatus
	Runtimes    []WMIRuntime
	Win32       []Win32Battery
	Powercfg    []PowercfgBattery
}

// wmiGroup is one physical battery assembled from root\wmi rows that share an
// InstanceName.
type wmiGroup struct {
	key   string
	names []string // raw InstanceName/DeviceName values, only for UPS filtering

	designMWh float64
	fullMWh   float64

	remainingMWh float64
	dischargeMW  float64

	statusRows  int
	online      bool
	charging    bool
	discharging bool

	runtimeRows  int
	runtimeValid bool
	runtimeSec   float64
	runtimeKnown bool

	cycleRows  int
	cycleValid bool
	cycleCount int
	cycleKnown bool
}

type capCandidate struct {
	valid    bool
	count    int
	total    float64
	complete bool // every battery in this source reported the value
}

type survey struct {
	present  bool
	count    int
	gps      bool
	groups   []wmiGroup
	win32    []Win32Battery
	powercfg []PowercfgBattery

	designMWh float64
	fullMWh   float64
}

func boolPtr(v bool) *bool        { return &v }
func intPtr(v int) *int           { return &v }
func floatPtr(v float64) *float64 { return &v }

// round1 rounds to one decimal place (half away from zero).
func round1(v float64) float64 { return math.Round(v*10) / 10 }

func normalizeKey(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}

// isUPS reports whether any of the names belongs to an uninterruptible power
// supply rather than a laptop battery. It is the only use of device names:
// they never reach Result.
func isUPS(names ...string) bool {
	for _, name := range names {
		u := strings.ToUpper(name)
		if strings.Contains(u, "UPS") || strings.Contains(u, "UNINTERRUPTIBLE") {
			return true
		}
	}
	return false
}

func gpsReportsBattery(p PowerStatus) bool {
	if !p.Available {
		return false
	}
	return p.BatteryFlag != noSystemBatteryFlag && p.BatteryFlag != unknownBatteryFlag && p.BatteryFlag != 0
}

// buildWMIGroups merges root\wmi rows by InstanceName. Rows with an empty
// InstanceName are attached to the only battery when there is exactly one;
// with several batteries they cannot be matched safely and are ignored.
func buildWMIGroups(in Input) []wmiGroup {
	var keys []string
	seen := map[string]bool{}
	addKey := func(raw string) {
		k := normalizeKey(raw)
		if k == "" || seen[k] {
			return
		}
		seen[k] = true
		keys = append(keys, k)
	}
	for _, r := range in.Static {
		addKey(r.InstanceName)
	}
	for _, r := range in.FullCharged {
		addKey(r.InstanceName)
	}
	for _, r := range in.Statuses {
		addKey(r.InstanceName)
	}
	for _, r := range in.Runtimes {
		addKey(r.InstanceName)
	}
	for _, r := range in.Cycles {
		addKey(r.InstanceName)
	}
	anyRow := len(in.Static)+len(in.FullCharged)+len(in.Statuses)+len(in.Runtimes)+len(in.Cycles) > 0
	if len(keys) == 0 {
		if !anyRow {
			return nil
		}
		keys = []string{""}
	}
	single := len(keys) == 1
	index := make(map[string]int, len(keys))
	groups := make([]wmiGroup, len(keys))
	for i, k := range keys {
		index[k] = i
		groups[i].key = k
		groups[i].runtimeValid = true
		groups[i].cycleValid = true
	}
	resolve := func(raw string) (int, bool) {
		k := normalizeKey(raw)
		if k == "" {
			if single {
				return 0, true
			}
			return 0, false
		}
		i, ok := index[k]
		return i, ok
	}

	for _, r := range in.Static {
		i, ok := resolve(r.InstanceName)
		if !ok {
			continue
		}
		g := &groups[i]
		g.names = append(g.names, r.InstanceName, r.DeviceName)
		if r.DesignedCapacity > 0 {
			g.designMWh += float64(r.DesignedCapacity)
		}
	}
	for _, r := range in.FullCharged {
		i, ok := resolve(r.InstanceName)
		if !ok {
			continue
		}
		g := &groups[i]
		g.names = append(g.names, r.InstanceName)
		if r.FullChargedCapacity > 0 {
			g.fullMWh += float64(r.FullChargedCapacity)
		}
	}
	for _, r := range in.Statuses {
		i, ok := resolve(r.InstanceName)
		if !ok {
			continue
		}
		g := &groups[i]
		g.names = append(g.names, r.InstanceName)
		g.statusRows++
		g.online = g.online || r.PowerOnline
		g.charging = g.charging || r.Charging
		g.discharging = g.discharging || r.Discharging
		if r.RemainingCapacity > 0 {
			g.remainingMWh += float64(r.RemainingCapacity)
		}
		if r.DischargeRate > 0 {
			g.dischargeMW += float64(r.DischargeRate)
		}
	}
	for _, r := range in.Runtimes {
		i, ok := resolve(r.InstanceName)
		if !ok {
			continue
		}
		g := &groups[i]
		g.names = append(g.names, r.InstanceName)
		g.runtimeRows++
		if r.EstimatedRuntime > 0 && r.EstimatedRuntime != unknownSeconds {
			g.runtimeSec += float64(r.EstimatedRuntime)
		} else {
			g.runtimeValid = false
		}
	}
	for _, r := range in.Cycles {
		i, ok := resolve(r.InstanceName)
		if !ok {
			continue
		}
		g := &groups[i]
		g.names = append(g.names, r.InstanceName)
		g.cycleRows++
		if r.CycleCount > 0 && r.CycleCount != unknownSeconds {
			g.cycleCount += int(r.CycleCount)
		} else {
			g.cycleValid = false
		}
	}

	real := make([]wmiGroup, 0, len(groups))
	for _, g := range groups {
		if isUPS(g.names...) {
			continue
		}
		g.runtimeKnown = g.runtimeRows > 0 && g.runtimeValid && g.runtimeSec > 0
		g.cycleKnown = g.cycleRows > 0 && g.cycleValid && g.cycleCount > 0
		real = append(real, g)
	}
	return real
}

func realWin32(rows []Win32Battery) []Win32Battery {
	out := make([]Win32Battery, 0, len(rows))
	for _, r := range rows {
		if isUPS(r.Name, r.DeviceID) {
			continue
		}
		out = append(out, r)
	}
	return out
}

func realPowercfg(rows []PowercfgBattery) []PowercfgBattery {
	out := make([]PowercfgBattery, 0, len(rows))
	for _, r := range rows {
		if isUPS(r.ID, r.Name) {
			continue
		}
		out = append(out, r)
	}
	return out
}

// capacityCandidate builds a capacity candidate from per-battery values; 0
// means the battery did not report the value.
func capacityCandidate(values []float64) capCandidate {
	if len(values) == 0 {
		return capCandidate{}
	}
	var total float64
	complete := true
	for _, v := range values {
		if v > 0 {
			total += v
		} else {
			complete = false
		}
	}
	return capCandidate{valid: true, count: len(values), total: total, complete: complete && total > 0}
}

// pickCapacity selects a capacity total in priority order (root\wmi, then
// Win32_Battery, then powercfg XML). Only a complete source (every battery
// reported the value) with the same battery count as the report is used: a
// partial sum across several batteries would understate the real total and
// produce a misleading retention ratio.
func pickCapacity(count int, candidates ...capCandidate) float64 {
	for _, c := range candidates {
		if c.valid && c.count == count && c.complete && c.total > 0 {
			return c.total
		}
	}
	return 0
}

func surveyInput(in Input) survey {
	s := survey{
		groups:   buildWMIGroups(in),
		win32:    realWin32(in.Win32),
		powercfg: realPowercfg(in.Powercfg),
		gps:      gpsReportsBattery(in.Power),
	}
	s.present = len(s.groups) > 0 || len(s.win32) > 0 || s.gps
	switch {
	case len(s.groups) > 0:
		s.count = len(s.groups)
	case len(s.win32) > 0:
		s.count = len(s.win32)
	case s.gps && len(s.powercfg) > 0:
		// No root\wmi or Win32 rows: trust the battery count reported by
		// powercfg only after GetSystemPowerStatus confirmed a battery.
		s.count = len(s.powercfg)
	case s.gps:
		s.count = 1
	}
	// powercfg lists every battery. When it reports more batteries than the
	// other sources saw, trust its count; fewer means the sets do not match
	// and XML capacities/cycles are not used.
	if len(s.powercfg) > s.count {
		s.count = len(s.powercfg)
	}
	if !s.present {
		return s
	}

	groupValues := func(pick func(wmiGroup) float64) []float64 {
		vals := make([]float64, 0, len(s.groups))
		for _, g := range s.groups {
			vals = append(vals, pick(g))
		}
		return vals
	}
	win32Values := func(pick func(Win32Battery) float64) []float64 {
		vals := make([]float64, 0, len(s.win32))
		for _, r := range s.win32 {
			vals = append(vals, pick(r))
		}
		return vals
	}
	powercfgValues := func(pick func(PowercfgBattery) float64) []float64 {
		vals := make([]float64, 0, len(s.powercfg))
		for _, r := range s.powercfg {
			vals = append(vals, pick(r))
		}
		return vals
	}

	designCandidates := []capCandidate{
		capacityCandidate(groupValues(func(g wmiGroup) float64 { return g.designMWh })),
		capacityCandidate(win32Values(func(r Win32Battery) float64 { return float64(r.DesignCapacity) })),
		capacityCandidate(powercfgValues(func(r PowercfgBattery) float64 { return float64(r.DesignCapacity) })),
	}
	fullCandidates := []capCandidate{
		capacityCandidate(groupValues(func(g wmiGroup) float64 { return g.fullMWh })),
		capacityCandidate(win32Values(func(r Win32Battery) float64 { return float64(r.FullChargeCapacity) })),
		capacityCandidate(powercfgValues(func(r PowercfgBattery) float64 { return float64(r.FullChargeCapacity) })),
	}
	s.designMWh = pickCapacity(s.count, designCandidates...)
	s.fullMWh = pickCapacity(s.count, fullCandidates...)
	return s
}

// HasBattery reports whether the raw samples describe at least one real
// (non-UPS) battery.
func HasBattery(in Input) bool {
	return surveyInput(in).present
}

// NeedsPowercfg reports whether the powercfg XML fallback should be collected:
// a battery is present and root\wmi plus Win32_Battery do not provide both the
// design and the full-charge capacity for every battery. Powercfg is never the
// only source of "battery present"; it only fills capacities/cycles.
func NeedsPowercfg(in Input) bool {
	in.Powercfg = nil
	s := surveyInput(in)
	if !s.present {
		return false
	}
	return !(s.designMWh > 0 && s.fullMWh > 0)
}

// NeedsPowercfgResult reports whether the parent process should run the
// powercfg XML fallback for an already built result. It is the Result-level
// equivalent of NeedsPowercfg: a battery is present and the design capacity,
// full-charge capacity or the ratio between them is still missing.
func NeedsPowercfgResult(res *Result) bool {
	if res == nil || !res.Present {
		return false
	}
	return res.DesignWh == nil || res.FullWh == nil || res.RetentionPct == nil
}

// ApplyPowercfg merges powercfg XML batteries into a Result that was built
// without XML. The isolated worker cannot spawn powercfg (the Job Object
// forbids child processes), so the parent supervisor runs powercfg after the
// worker returns and calls this function.
//
// XML is the fallback for design/full capacity and cycles. It is applied only
// when its battery count matches the result (or reveals more batteries than
// the other sources saw). Retention/wear and the full/new runtime estimates
// are derived only from complete data; partial XML never replaces values that
// are already present.
func ApplyPowercfg(res *Result, rows []PowercfgBattery) {
	if res == nil || !res.Present {
		return
	}
	xml := realPowercfg(rows)
	if len(xml) == 0 {
		return
	}
	count := res.Count
	if len(xml) > count {
		count = len(xml)
		res.Count = count
	}
	if len(xml) != count {
		return
	}
	designValues := make([]float64, 0, len(xml))
	fullValues := make([]float64, 0, len(xml))
	cycleComplete := true
	cycles := 0
	for _, r := range xml {
		designValues = append(designValues, float64(r.DesignCapacity))
		fullValues = append(fullValues, float64(r.FullChargeCapacity))
		if r.CycleCount == 0 || r.CycleCount == unknownSeconds {
			cycleComplete = false
		} else {
			cycles += int(r.CycleCount)
		}
	}
	design := capacityCandidate(designValues)
	full := capacityCandidate(fullValues)
	xmlDesign := design.complete && design.total > 0
	xmlFull := full.complete && full.total > 0

	if res.RetentionPct == nil {
		if xmlDesign && xmlFull {
			res.DesignWh = floatPtr(round1(design.total / 1000))
			res.FullWh = floatPtr(round1(full.total / 1000))
			retention := round1(full.total / design.total * 100)
			res.RetentionPct = floatPtr(retention)
			res.WearPct = floatPtr(round1(math.Max(0, 100-retention)))
		} else {
			// Partial XML data is not used: a sum over only some batteries
			// would understate the real total.
			if res.DesignWh == nil && xmlDesign {
				res.DesignWh = floatPtr(round1(design.total / 1000))
			}
			if res.FullWh == nil && xmlFull {
				res.FullWh = floatPtr(round1(full.total / 1000))
			}
		}
		// Both values now come from complete sources; derive retention from
		// the rounded Wh values shown in the report so the displayed numbers
		// stay consistent with each other.
		if res.RetentionPct == nil && res.DesignWh != nil && res.FullWh != nil && *res.DesignWh > 0 {
			retention := round1(*res.FullWh / *res.DesignWh * 100)
			res.RetentionPct = floatPtr(retention)
			res.WearPct = floatPtr(round1(math.Max(0, 100-retention)))
		}
	}
	if res.CycleCount == nil && cycleComplete && cycles > 0 {
		res.CycleCount = intPtr(cycles)
	}
	if res.DischargeRateW != nil && *res.DischargeRateW > 0 {
		onAC := res.PowerOnline != nil && *res.PowerOnline && (res.Discharging == nil || !*res.Discharging)
		if !onAC {
			if res.RuntimeFullMin == nil && res.FullWh != nil {
				res.RuntimeFullMin = minutesFromValue(*res.FullWh / *res.DischargeRateW * 60)
			}
			if res.RuntimeNewMin == nil && res.DesignWh != nil {
				res.RuntimeNewMin = minutesFromValue(*res.DesignWh / *res.DischargeRateW * 60)
			}
			if res.RuntimeSource == "" && (res.RuntimeFullMin != nil || res.RuntimeNewMin != nil) {
				res.RuntimeSource = "calculated"
			}
		}
	}
	if res.ChargePct == nil && res.RemainingWh != nil && res.FullWh != nil && *res.FullWh > 0 && *res.RemainingWh > 0 {
		pct := *res.RemainingWh / *res.FullWh * 100
		if pct > 100 {
			pct = 100
		}
		res.ChargePct = floatPtr(round1(pct))
	}
}

// Build normalizes raw samples into the report section. No battery is not an
// error: it returns Result{Present: false} when Windows explicitly confirms
// that the system has no battery, and Result{Present: false, DataUnavailable:
// true} when the absence of a battery could not be confirmed (for example,
// GetSystemPowerStatus failed and WMI returned nothing). WMI class errors on a
// desktop without a battery are normal and do not by themselves make the data
// unavailable: an explicit "no system battery" flag from Windows does.
func Build(in Input) Result {
	s := surveyInput(in)
	if !s.present {
		return notPresentResult(in.Power)
	}
	out := Result{Present: true, Count: s.count}
	designMWh, fullMWh := s.designMWh, s.fullMWh

	if designMWh > 0 {
		out.DesignWh = floatPtr(round1(designMWh / 1000))
	}
	if fullMWh > 0 {
		out.FullWh = floatPtr(round1(fullMWh / 1000))
	}
	// Capacity totals only come from complete sources (see pickCapacity), so
	// both values are known for every battery when they are present.
	if designMWh > 0 && fullMWh > 0 {
		retention := round1(fullMWh / designMWh * 100)
		out.RetentionPct = floatPtr(retention)
		out.WearPct = floatPtr(round1(math.Max(0, 100-retention)))
	}

	var remainingMWh, rateMW float64
	for _, g := range s.groups {
		remainingMWh += g.remainingMWh
		rateMW += g.dischargeMW
	}
	if remainingMWh > 0 {
		out.RemainingWh = floatPtr(round1(remainingMWh / 1000))
	}
	if rateMW > 0 {
		out.DischargeRateW = floatPtr(round1(rateMW / 1000))
	}

	out.CycleCount = resolveCycles(s)
	out.ChargePct = resolveChargePct(in, s, remainingMWh, fullMWh)
	out.PowerOnline, out.Charging, out.Discharging = resolveFlags(in, s)
	resolveRuntimes(&out, in, s, remainingMWh, rateMW, fullMWh, designMWh)
	return out
}

// notPresentResult separates a confirmed absence of a system battery from
// unknown data. Only an explicit "no system battery" flag (128) from a
// successful GetSystemPowerStatus call means "no battery". Unavailable or
// unknown power status with no battery rows means that Windows did not tell
// us whether a battery exists, so the report says data is unavailable instead
// of claiming there is no battery.
func notPresentResult(p PowerStatus) Result {
	if p.Available && p.BatteryFlag == noSystemBatteryFlag {
		return Result{Present: false}
	}
	return Result{Present: false, DataUnavailable: true}
}

// resolveCycles sums cycle counters only when every real battery reports one.
// A zero or 0xFFFFFFFF counter means "not reported"; powercfg XML is the
// fallback when root\wmi did not give the counter for all batteries.
func resolveCycles(s survey) *int {
	if len(s.groups) > 0 {
		complete := true
		total := 0
		for _, g := range s.groups {
			if !g.cycleKnown {
				complete = false
				break
			}
			total += g.cycleCount
		}
		if complete && total > 0 {
			return intPtr(total)
		}
	}
	if len(s.powercfg) > 0 && len(s.powercfg) == s.count {
		complete := true
		total := 0
		for _, r := range s.powercfg {
			if r.CycleCount == 0 || r.CycleCount == unknownSeconds {
				complete = false
				break
			}
			total += int(r.CycleCount)
		}
		if complete && total > 0 {
			return intPtr(total)
		}
	}
	return nil
}

// resolveChargePct prefers the measured RemainingCapacity / FullChargedCapacity
// ratio, then GetSystemPowerStatus.BatteryLifePercent (255 = unknown), then
// Win32_Battery.EstimatedChargeRemaining. The result is clamped to 0..100.
func resolveChargePct(in Input, s survey, remainingMWh, fullMWh float64) *float64 {
	if fullMWh > 0 && remainingMWh > 0 {
		pct := remainingMWh / fullMWh * 100
		if pct > 100 {
			pct = 100
		}
		if pct < 0 {
			pct = 0
		}
		return floatPtr(round1(pct))
	}
	if in.Power.Available && in.Power.BatteryLifePercent != 255 {
		pct := float64(in.Power.BatteryLifePercent)
		if pct > 100 {
			pct = 100
		}
		return floatPtr(round1(pct))
	}
	if len(s.win32) > 0 && len(s.win32) == s.count {
		var weighted, weights float64
		ok := true
		for _, r := range s.win32 {
			pct := r.EstimatedChargeRemaining
			if pct == 0 || pct > 100 {
				ok = false
				break
			}
			weight := float64(r.FullChargeCapacity)
			if weight <= 0 {
				weight = 1
			}
			weighted += float64(pct) * weight
			weights += weight
		}
		if ok && weights > 0 {
			pct := weighted / weights
			if pct > 100 {
				pct = 100
			}
			return floatPtr(round1(pct))
		}
	}
	return nil
}

// win32Flags maps Win32_Battery.BatteryStatus codes to power flags. Codes:
// 1/4/5 discharging (or low/critical), 2 on AC but not necessarily charging,
// 3 fully charged, 6/7/8/9 charging; 10/11/0 carry no reliable flag state.
func win32Flags(rows []Win32Battery) (online, charging, discharging *bool) {
	var sawOnline, sawCharging, sawDischarging bool
	var anyOnline, anyCharging, anyDischarging bool
	for _, r := range rows {
		var o, c, d *bool
		switch r.BatteryStatus {
		case 1, 4, 5:
			o, c, d = boolPtr(false), boolPtr(false), boolPtr(true)
		case 2:
			o, d = boolPtr(true), boolPtr(false)
		case 3:
			o, c, d = boolPtr(true), boolPtr(false), boolPtr(false)
		case 6, 7, 8, 9:
			o, c, d = boolPtr(true), boolPtr(true), boolPtr(false)
		}
		if o != nil {
			sawOnline = true
			anyOnline = anyOnline || *o
		}
		if c != nil {
			sawCharging = true
			anyCharging = anyCharging || *c
		}
		if d != nil {
			sawDischarging = true
			anyDischarging = anyDischarging || *d
		}
	}
	if sawOnline {
		online = boolPtr(anyOnline)
	}
	if sawCharging {
		charging = boolPtr(anyCharging)
	}
	if sawDischarging {
		discharging = boolPtr(anyDischarging)
	}
	return online, charging, discharging
}

// resolveFlags prefers GetSystemPowerStatus for the system-level AC state,
// then root\wmi BatteryStatus, then Win32_Battery.BatteryStatus codes.
// An explicit discharging/charging report from WMI or Win32 still wins over
// the "on AC means not discharging" assumption.
func resolveFlags(in Input, s survey) (online, charging, discharging *bool) {
	acKnown := in.Power.Available && (in.Power.ACLineStatus == 0 || in.Power.ACLineStatus == 1)
	flag := in.Power.BatteryFlag
	flagKnown := in.Power.Available && flag != 255 && flag != 0 && flag != 128

	wmiKnown := false
	var wmiOnline, wmiCharging, wmiDischarging bool
	for _, g := range s.groups {
		if g.statusRows == 0 {
			continue
		}
		wmiKnown = true
		wmiOnline = wmiOnline || g.online
		wmiCharging = wmiCharging || g.charging
		wmiDischarging = wmiDischarging || g.discharging
	}
	winOnline, winCharging, winDischarging := win32Flags(s.win32)

	if !acKnown {
		if flagKnown && flag&0x08 != 0 {
			// The charging bit is an explicit "plugged in and charging" signal
			// even when ACLineStatus itself is unknown.
			return boolPtr(true), boolPtr(true), boolPtr(false)
		}
		if wmiKnown {
			return boolPtr(wmiOnline), boolPtr(wmiCharging), boolPtr(wmiDischarging)
		}
		return winOnline, winCharging, winDischarging
	}

	onAC := in.Power.ACLineStatus == 1
	online = boolPtr(onAC)
	if !onAC {
		charging = boolPtr(false)
		discharging = boolPtr(true)
		if flagKnown && flag&0x08 != 0 {
			// Contradictory flags; trust the explicit charging bit.
			charging = boolPtr(true)
			discharging = boolPtr(false)
		}
		return online, charging, discharging
	}

	// On AC: not discharging unless the battery itself reports discharge.
	discharging = boolPtr(false)
	switch {
	case flagKnown:
		charging = boolPtr(flag&0x08 != 0)
	case wmiKnown:
		charging = boolPtr(wmiCharging)
	case winCharging != nil:
		charging = boolPtr(*winCharging)
	}
	if (wmiKnown && wmiDischarging) || (winDischarging != nil && *winDischarging) {
		discharging = boolPtr(true)
	}
	if (wmiKnown && wmiCharging) || (winCharging != nil && *winCharging) {
		charging = boolPtr(true)
	}
	return online, charging, discharging
}

// minutesFromValue rounds a positive minute count to a whole minute, with a
// minimum of one minute. Non-positive values mean "no estimate".
func minutesFromValue(minutes float64) *int {
	if minutes <= 0 {
		return nil
	}
	rounded := int(math.Round(minutes))
	if rounded < 1 {
		rounded = 1
	}
	return intPtr(rounded)
}

func minutesFromSeconds(seconds float64) *int {
	return minutesFromValue(seconds / 60)
}

// resolveRuntimes fills the three runtime estimates.
//
//   - RuntimeNowMin: root\wmi BatteryRuntime (all batteries must report) ->
//     GetSystemPowerStatus.BatteryLifeTime -> Win32_Battery.EstimatedRunTime ->
//     RemainingCapacity / DischargeRate.
//   - RuntimeFullMin: FullChargedCapacity / DischargeRate at the current load.
//   - RuntimeNewMin: DesignedCapacity / DischargeRate at the current load.
//
// While powered from AC without an explicit discharge report, no runtime
// forecast is invented. RuntimeSource is "windows" when the "now" estimate
// comes from a Windows estimate, "calculated" when any runtime is derived from
// capacity and discharge rate, otherwise "".
func resolveRuntimes(out *Result, in Input, s survey, remainingMWh, rateMW, fullMWh, designMWh float64) {
	online, discharging := out.PowerOnline, out.Discharging
	if online != nil && *online && (discharging == nil || !*discharging) {
		return
	}

	var now, full, newBattery *int
	source := ""

	if len(s.groups) > 0 {
		complete := true
		var totalSec float64
		for _, g := range s.groups {
			if !g.runtimeKnown {
				complete = false
				break
			}
			totalSec += g.runtimeSec
		}
		if complete && totalSec > 0 {
			now = minutesFromSeconds(totalSec)
			source = "windows"
		}
	}
	if now == nil && in.Power.Available && in.Power.BatteryLifeTime > 0 && in.Power.BatteryLifeTime != unknownSeconds {
		now = minutesFromSeconds(float64(in.Power.BatteryLifeTime))
		source = "windows"
	}
	if now == nil && len(s.win32) > 0 && len(s.win32) == s.count {
		complete := true
		var total float64
		for _, r := range s.win32 {
			if r.EstimatedRunTime == 0 || r.EstimatedRunTime >= unknownWin32Runtime {
				complete = false
				break
			}
			total += float64(r.EstimatedRunTime)
		}
		if complete && total > 0 {
			now = minutesFromValue(total)
			source = "windows"
		}
	}
	if now == nil && remainingMWh > 0 && rateMW > 0 {
		now = minutesFromValue(remainingMWh / rateMW * 60)
		source = "calculated"
	}

	if rateMW > 0 {
		if fullMWh > 0 {
			full = minutesFromValue(fullMWh / rateMW * 60)
		}
		if designMWh > 0 {
			newBattery = minutesFromValue(designMWh / rateMW * 60)
		}
		if source == "" && (full != nil || newBattery != nil) {
			source = "calculated"
		}
	}

	out.RuntimeNowMin = now
	out.RuntimeFullMin = full
	out.RuntimeNewMin = newBattery
	out.RuntimeSource = source
}
