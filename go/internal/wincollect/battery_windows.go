//go:build windows

package wincollect

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/martiyanov/diagnorium-go/internal/battery"
	"github.com/yusufpapurcu/wmi"
	"golang.org/x/sys/windows"
)

// The quick-scan worker runs inside a Job Object with ActiveProcessLimit=1
// (child processes are forbidden), so powercfg cannot be started from
// runBattery. The worker collects GetSystemPowerStatus, root\wmi and
// Win32_Battery only; the parent supervisor (runModuleIsolated) runs the
// powercfg XML fallback in the parent process and merges it through
// battery.ApplyPowercfg. That keeps the process-tree restriction intact.

const (
	batteryPowercfgTimeout = 8 * time.Second
	// BatteryStatus/PowerOnline etc. are root\wmi classes. They may be absent
	// or return "invalid class" on desktops and in VMs without a battery, and
	// Win32_Battery may return no rows; that is "no data", not an error.
)

var getSystemPowerStatusProc = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetSystemPowerStatus")

// systemPowerStatus mirrors SYSTEM_POWER_STATUS.
type systemPowerStatus struct {
	ACLineStatus        uint8
	BatteryFlag         uint8
	BatteryLifePercent  uint8
	SystemStatusFlag    uint8
	BatteryLifeTime     uint32
	BatteryFullLifeTime uint32
}

type wmiBatteryStaticData struct {
	InstanceName     string
	DeviceName       string
	Chemistry        uint32
	DesignedCapacity uint32
	DesignVoltage    uint32
}

type wmiBatteryFullChargedCapacity struct {
	InstanceName        string
	FullChargedCapacity uint32
}

type wmiBatteryCycleCount struct {
	InstanceName string
	CycleCount   uint32
}

type wmiBatteryStatus struct {
	InstanceName      string
	PowerOnline       bool
	Charging          bool
	Discharging       bool
	Critical          bool
	RemainingCapacity uint32
	DischargeRate     uint32
	ChargeRate        uint32
	Voltage           uint32
}

type wmiBatteryRuntime struct {
	InstanceName     string
	EstimatedRuntime uint32
}

type win32Battery struct {
	Name                     string
	DeviceID                 string
	BatteryStatus            uint16
	EstimatedChargeRemaining uint16
	EstimatedRunTime         uint32
	DesignCapacity           uint32
	FullChargeCapacity       uint32
}

// readPowerStatus reads GetSystemPowerStatus. On failure the returned status
// has Available=false and is ignored by the battery package.
func readPowerStatus() battery.PowerStatus {
	var raw systemPowerStatus
	ok, _, _ := getSystemPowerStatusProc.Call(uintptr(unsafe.Pointer(&raw)))
	if ok == 0 {
		return battery.PowerStatus{}
	}
	return battery.PowerStatus{
		Available:           true,
		ACLineStatus:        raw.ACLineStatus,
		BatteryFlag:         raw.BatteryFlag,
		BatteryLifePercent:  raw.BatteryLifePercent,
		BatteryLifeTime:     raw.BatteryLifeTime,
		BatteryFullLifeTime: raw.BatteryFullLifeTime,
	}
}

// batteryFixture returns a synthetic battery result for UI and native-fallback
// checks on a VM that has no battery. It is enabled only by the environment
// variable DIAGNORIUM_BATTERY_FIXTURE ("fresh", "worn" or "unavailable") and
// is not a measurement: the numbers are invented for screenshots, say nothing
// about a real battery and do not replace testing on a physical laptop. An
// empty or unrecognised value keeps the normal collection path. "unavailable"
// produces the "could not get battery information" state, never a real one.
func batteryFixture() (battery.Result, bool) {
	f := func(v float64) *float64 { return &v }
	i := func(v int) *int { return &v }
	b := func(v bool) *bool { return &v }
	switch strings.ToLower(strings.TrimSpace(os.Getenv("DIAGNORIUM_BATTERY_FIXTURE"))) {
	case "fresh":
		// New battery: 60 Wh design and full charge, no wear, on AC.
		return battery.Result{
			Present:      true,
			Count:        1,
			DesignWh:     f(60),
			FullWh:       f(60),
			RemainingWh:  f(60),
			RetentionPct: f(100),
			WearPct:      f(0),
			ChargePct:    f(100),
			CycleCount:   i(12),
			PowerOnline:  b(true),
			Charging:     b(false),
			Discharging:  b(false),
		}, true
	case "worn":
		// Degraded battery: 60 Wh design, 42 Wh full (70% retention, 30% wear),
		// 35.7 Wh remaining (85% charge), 438 cycles, discharging at 10 W.
		return battery.Result{
			Present:        true,
			Count:          1,
			DesignWh:       f(60),
			FullWh:         f(42),
			RemainingWh:    f(35.7),
			RetentionPct:   f(70),
			WearPct:        f(30),
			ChargePct:      f(85),
			CycleCount:     i(438),
			PowerOnline:    b(false),
			Charging:       b(false),
			Discharging:    b(true),
			DischargeRateW: f(10),
			RuntimeNowMin:  i(210),
			RuntimeFullMin: i(252),
			RuntimeNewMin:  i(360),
			RuntimeSource:  "calculated",
		}, true
	case "unavailable":
		// The state where Windows did not say whether a battery exists (for
		// example, a failed power-status call with no battery rows). It must
		// show "could not get battery information", not "no battery".
		return battery.Result{Present: false, DataUnavailable: true}, true
	}
	return battery.Result{}, false
}

// queryWMIBestEffort asks a WMI namespace and ignores class-level failures
// ("invalid class", access denied, field mismatch). Rows that were populated
// before a field mismatch are kept. Only context cancellation is returned.
func queryWMIBestEffort(ctx context.Context, namespace, wql string, dst any) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	_ = wmi.QueryNamespace(wql, dst, namespace)
	return ctx.Err()
}

// collectBatteryRaw gathers GetSystemPowerStatus, root\wmi and Win32_Battery
// into raw battery samples. It never treats an unavailable WMI class as a
// collection error.
func collectBatteryRaw(ctx context.Context) (battery.Input, error) {
	in := battery.Input{Power: readPowerStatus()}

	var static []wmiBatteryStaticData
	if err := queryWMIBestEffort(ctx, "root/WMI",
		"SELECT InstanceName, DeviceName, Chemistry, DesignedCapacity, DesignVoltage FROM BatteryStaticData", &static); err != nil {
		return in, err
	}
	for _, r := range static {
		in.Static = append(in.Static, battery.WMIStaticData{
			InstanceName:     r.InstanceName,
			DeviceName:       r.DeviceName,
			Chemistry:        r.Chemistry,
			DesignedCapacity: r.DesignedCapacity,
			DesignVoltage:    r.DesignVoltage,
		})
	}

	var full []wmiBatteryFullChargedCapacity
	if err := queryWMIBestEffort(ctx, "root/WMI",
		"SELECT InstanceName, FullChargedCapacity FROM BatteryFullChargedCapacity", &full); err != nil {
		return in, err
	}
	for _, r := range full {
		in.FullCharged = append(in.FullCharged, battery.WMIFullChargedCapacity{
			InstanceName:        r.InstanceName,
			FullChargedCapacity: r.FullChargedCapacity,
		})
	}

	var statuses []wmiBatteryStatus
	if err := queryWMIBestEffort(ctx, "root/WMI",
		"SELECT InstanceName, PowerOnline, Charging, Discharging, Critical, RemainingCapacity, DischargeRate, ChargeRate, Voltage FROM BatteryStatus", &statuses); err != nil {
		return in, err
	}
	for _, r := range statuses {
		in.Statuses = append(in.Statuses, battery.WMIStatus{
			InstanceName:      r.InstanceName,
			PowerOnline:       r.PowerOnline,
			Charging:          r.Charging,
			Discharging:       r.Discharging,
			Critical:          r.Critical,
			RemainingCapacity: r.RemainingCapacity,
			DischargeRate:     r.DischargeRate,
			ChargeRate:        r.ChargeRate,
			Voltage:           r.Voltage,
		})
	}

	var runtimes []wmiBatteryRuntime
	if err := queryWMIBestEffort(ctx, "root/WMI",
		"SELECT InstanceName, EstimatedRuntime FROM BatteryRuntime", &runtimes); err != nil {
		return in, err
	}
	for _, r := range runtimes {
		in.Runtimes = append(in.Runtimes, battery.WMIRuntime{
			InstanceName:     r.InstanceName,
			EstimatedRuntime: r.EstimatedRuntime,
		})
	}

	var cycles []wmiBatteryCycleCount
	if err := queryWMIBestEffort(ctx, "root/WMI",
		"SELECT InstanceName, CycleCount FROM BatteryCycleCount", &cycles); err != nil {
		return in, err
	}
	for _, r := range cycles {
		in.Cycles = append(in.Cycles, battery.WMICycleCount{
			InstanceName: r.InstanceName,
			CycleCount:   r.CycleCount,
		})
	}

	// Win32_Battery is the root\cimv2 fallback. Serial numbers and
	// manufacturer names are not selected: they are never part of the report.
	win32Rows, win32Err := query[win32Battery](ctx,
		"SELECT Name, DeviceID, BatteryStatus, EstimatedChargeRemaining, EstimatedRunTime, DesignCapacity, FullChargeCapacity FROM Win32_Battery")
	if win32Err != nil && ctx.Err() != nil {
		return in, ctx.Err()
	}
	// A field mismatch or another WMI error still leaves usable rows; only a
	// cancelled context aborts the module.
	for _, r := range win32Rows {
		in.Win32 = append(in.Win32, battery.Win32Battery{
			Name:                     r.Name,
			DeviceID:                 r.DeviceID,
			BatteryStatus:            r.BatteryStatus,
			EstimatedChargeRemaining: r.EstimatedChargeRemaining,
			EstimatedRunTime:         r.EstimatedRunTime,
			DesignCapacity:           r.DesignCapacity,
			FullChargeCapacity:       r.FullChargeCapacity,
		})
	}
	return in, nil
}

// runBattery is the in-worker battery module. A desktop or VM without a
// battery returns Result{Present:false} with a nil error.
func runBattery(ctx context.Context) (any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if fixture, ok := batteryFixture(); ok {
		return fixture, nil
	}
	in, err := collectBatteryRaw(ctx)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return battery.Build(in), nil
}

// enrichBatteryFallback runs the powercfg XML fallback in the parent process
// for an already built battery result. It is a no-op when the battery is
// absent or root\wmi/Win32_Battery already provided design and full-charge
// capacities. Failures of powercfg (non-zero exit code, unsupported XML,
// timeout) never fail the module; only context cancellation is returned.
func enrichBatteryFallback(ctx context.Context, value any) (any, error) {
	if _, ok := batteryFixture(); ok {
		// A fixture is a ready-made result and must never launch powercfg.
		return value, nil
	}
	res, ok := value.(battery.Result)
	if !ok || !battery.NeedsPowercfgResult(&res) {
		return value, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	rows, err := collectPowercfgXML(ctx)
	if err != nil {
		return nil, err
	}
	battery.ApplyPowercfg(&res, rows)
	return res, nil
}

func powercfgPath() string {
	if root := os.Getenv("SystemRoot"); root != "" {
		candidate := filepath.Join(root, "System32", "powercfg.exe")
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}
	return "powercfg.exe"
}

// collectPowercfgXML runs `powercfg /batteryreport /xml /output <temp>` with a
// hidden console window, an 8 s timeout and an isolated temporary path that is
// removed afterwards (also on failure). powercfg writes mWh values; the XML is
// parsed by the portable battery package.
func collectPowercfgXML(ctx context.Context) ([]battery.PowercfgBattery, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "diagnorium-battery-")
	if err != nil {
		return nil, nil
	}
	defer os.RemoveAll(dir)
	outPath := filepath.Join(dir, "battery-report.xml")

	runCtx, cancel := context.WithTimeout(ctx, batteryPowercfgTimeout)
	defer cancel()
	cmd := exec.CommandContext(runCtx, powercfgPath(), "/batteryreport", "/xml", "/output", outPath)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	cmd.WaitDelay = 2 * time.Second
	runErr := cmd.Run()
	if ctxErr := ctx.Err(); ctxErr != nil {
		return nil, ctxErr
	}
	if runErr != nil {
		// powercfg may fail on machines without a battery controller (for
		// example 0x10d2 on Windows 10); that simply means "no XML data".
		return nil, nil
	}
	data, readErr := os.ReadFile(outPath)
	if readErr != nil {
		return nil, nil
	}
	rows, parseErr := battery.ParsePowercfgXML(data)
	if parseErr != nil {
		return nil, nil
	}
	return rows, nil
}
