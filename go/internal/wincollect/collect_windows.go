//go:build windows

package wincollect

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/martiyanov/diagnorium-go/internal/battery"
	"github.com/martiyanov/diagnorium-go/internal/reportmodel"
	"github.com/martiyanov/diagnorium-go/internal/scheduler"
	"github.com/yusufpapurcu/wmi"
	"golang.org/x/sys/windows"
)

var getTickCount64 = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetTickCount64")

func Supported() bool { return true }

func IsElevated() bool {
	return windows.GetCurrentProcessToken().IsElevated()
}

func isoDateFromWMI(value string) *string {
	s := strings.TrimSpace(value)
	if len(s) < 8 {
		return nil
	}
	if _, err := time.Parse("20060102", s[:8]); err != nil {
		return nil
	}
	out := s[:4] + "-" + s[4:6] + "-" + s[6:8]
	return &out
}

func uptimeSeconds() *float64 {
	ticks, _, _ := getTickCount64.Call()
	if ticks == 0 {
		return nil
	}
	return f64(float64(ticks) / 1000)
}

func query[T any](ctx context.Context, wql string) ([]T, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var rows []T
	if err := wmi.Query(wql, &rows); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return rows, nil
}

type win32ComputerSystem struct {
	Manufacturer string
	Model        string
}

type win32BIOS struct {
	SMBIOSBIOSVersion string
	ReleaseDate       string
}

type win32OSIdentity struct {
	Caption        string
	Version        string
	BuildNumber    string
	OSArchitecture string
}

type win32OSMemory struct {
	TotalVisibleMemorySize uint64
	FreePhysicalMemory     uint64
}

type win32Processor struct {
	Name                      string
	NumberOfCores             uint32
	NumberOfLogicalProcessors uint32
	MaxClockSpeed             uint32
	CurrentClockSpeed         uint32
	LoadPercentage            uint32
}

type win32PhysicalMemory struct {
	DeviceLocator        string
	Capacity             uint64
	Speed                uint32
	ConfiguredClockSpeed uint32
	Manufacturer         string
	PartNumber           string
}

type win32PageFileUsage struct {
	Name              string
	AllocatedBaseSize uint32
	CurrentUsage      uint32
	PeakUsage         uint32
}

type win32LogicalDisk struct {
	DeviceID   string
	FileSystem string
	Size       uint64
	FreeSpace  uint64
}

type win32StartupCommand struct {
	Name     string
	Location string
}

type win32Process struct {
	Name             string
	ProcessID        uint32
	WorkingSetSize   uint64
	PrivatePageCount uint64
	UserModeTime     uint64
	KernelModeTime   uint64
	ThreadCount      uint32
}

type win32VideoController struct {
	Name          string
	DriverVersion string
	DriverDate    string
	AdapterRAM    uint64
}

type win32PerfMemory struct {
	PagesInputPersec  uint32
	PagesOutputPersec uint32
	PageFaultsPersec  uint64
	CommitLimit       uint64
	CommittedBytes    uint64
}

type win32ThermalZone struct {
	CurrentTemperature uint32
}

type win32PhysicalDisk struct {
	FriendlyName      string
	HealthStatus      uint16
	OperationalStatus []int32
	BusType           uint16
	DeviceId          string
	MediaType         uint16
	Size              uint64
}

type win32NTLogEvent struct {
	TimeGenerated    time.Time
	EventCode        uint16
	SourceName       string
	InsertionStrings []string
	Message          string
	EventType        uint8
}

type win32PnPSignedDriver struct {
	DeviceClass   string
	DeviceName    string
	DriverVersion string
	DriverDate    string
}

type win32AntiVirusProduct struct {
	DisplayName string
}

func runSystem(ctx context.Context) (any, error) {
	rows, err := query[win32ComputerSystem](ctx, "SELECT Manufacturer, Model FROM Win32_ComputerSystem")
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, errors.New("Win32_ComputerSystem returned no rows")
	}
	return reportmodel.System{
		Manufacturer: strings.TrimSpace(rows[0].Manufacturer),
		Model:        strings.TrimSpace(rows[0].Model),
	}, nil
}

func runBIOS(ctx context.Context) (any, error) {
	rows, err := query[win32BIOS](ctx, "SELECT SMBIOSBIOSVersion, ReleaseDate FROM Win32_BIOS")
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, errors.New("Win32_BIOS returned no rows")
	}
	return reportmodel.BIOS{
		Version:     strings.TrimSpace(rows[0].SMBIOSBIOSVersion),
		ReleaseDate: isoDateFromWMI(rows[0].ReleaseDate),
	}, nil
}

func runOS(ctx context.Context) (any, error) {
	rows, err := query[win32OSIdentity](ctx, "SELECT Caption, Version, BuildNumber, OSArchitecture FROM Win32_OperatingSystem")
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, errors.New("Win32_OperatingSystem returned no rows")
	}
	row := rows[0]
	up := uptimeSeconds()
	var lastBoot *string
	if up != nil {
		value := time.Now().UTC().Add(-time.Duration(*up * float64(time.Second))).Format(time.RFC3339)
		lastBoot = &value
	}
	sysDrive := strings.ToUpper(strings.TrimSpace(os.Getenv("SystemDrive")))
	if sysDrive == "" {
		sysDrive = "C:"
	}
	return reportmodel.OS{
		Caption:       strings.TrimSpace(row.Caption),
		Version:       strings.TrimSpace(row.Version),
		Build:         strings.TrimSpace(row.BuildNumber),
		Architecture:  strings.TrimSpace(row.OSArchitecture),
		SystemDrive:   sysDrive,
		LastBootUTC:   lastBoot,
		UptimeSeconds: up,
	}, nil
}

func runCPU(ctx context.Context) (any, error) {
	rows, err := query[win32Processor](ctx, "SELECT Name, NumberOfCores, NumberOfLogicalProcessors, MaxClockSpeed, CurrentClockSpeed, LoadPercentage FROM Win32_Processor")
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, errors.New("Win32_Processor returned no rows")
	}
	r := reportmodel.CPU{Name: strings.TrimSpace(rows[0].Name), SocketCount: len(rows)}
	if r.SocketCount < 1 {
		r.SocketCount = 1
	}
	var maxClock, currentClock, loadSum float64
	var loadCount int
	for _, row := range rows {
		r.Cores += int(row.NumberOfCores)
		r.LogicalProcessors += int(row.NumberOfLogicalProcessors)
		if float64(row.MaxClockSpeed) > maxClock {
			maxClock = float64(row.MaxClockSpeed)
		}
		if float64(row.CurrentClockSpeed) > currentClock {
			currentClock = float64(row.CurrentClockSpeed)
		}
		if row.LoadPercentage > 0 {
			loadSum += float64(row.LoadPercentage)
			loadCount++
		}
	}
	if maxClock > 0 {
		r.MaxClockMHz = f64(maxClock)
	}
	if currentClock > 0 {
		r.CurrentClockMHz = f64(currentClock)
	}
	if loadCount > 0 {
		r.LoadPercent = f64(math.Round((loadSum/float64(loadCount))*10) / 10)
	}
	if r.LogicalProcessors == 0 {
		r.LogicalProcessors = runtime.NumCPU()
	}
	return r, nil
}

func runMemory(ctx context.Context) (any, error) {
	osRows, err := query[win32OSMemory](ctx, "SELECT TotalVisibleMemorySize, FreePhysicalMemory FROM Win32_OperatingSystem")
	if err != nil {
		return nil, err
	}
	if len(osRows) == 0 {
		return nil, errors.New("Win32_OperatingSystem returned no rows")
	}
	result := reportmodel.Memory{
		Modules:   make([]reportmodel.MemoryModule, 0),
		Pagefiles: make([]reportmodel.Pagefile, 0),
	}
	totalKB := osRows[0].TotalVisibleMemorySize
	freeKB := osRows[0].FreePhysicalMemory
	if totalKB > 0 {
		totalMB := float64(totalKB) / 1024
		freeMB := float64(freeKB) / 1024
		result.TotalMB = f64(totalMB)
		result.AvailableMB = f64(freeMB)
		load := (1 - float64(freeKB)/float64(totalKB)) * 100
		result.LoadPercent = f64(math.Round(load*10) / 10)
	}

	if rows, err := query[win32PhysicalMemory](ctx, "SELECT DeviceLocator, Capacity, Speed, ConfiguredClockSpeed, Manufacturer, PartNumber FROM Win32_PhysicalMemory"); err == nil {
		for _, row := range rows {
			m := reportmodel.MemoryModule{
				Slot:         strings.TrimSpace(row.DeviceLocator),
				Manufacturer: strings.TrimSpace(row.Manufacturer),
				PartNumber:   strings.TrimSpace(row.PartNumber),
			}
			if row.Capacity > 0 {
				m.CapacityGB = f64(math.Round(float64(row.Capacity)/(1024*1024*1024)*100) / 100)
			}
			if row.Speed > 0 {
				m.SpeedMHz = f64(float64(row.Speed))
			}
			if row.ConfiguredClockSpeed > 0 {
				m.ConfiguredClockMHz = f64(float64(row.ConfiguredClockSpeed))
			}
			result.Modules = append(result.Modules, m)
		}
	}

	if rows, err := query[win32PageFileUsage](ctx, "SELECT Name, AllocatedBaseSize, CurrentUsage, PeakUsage FROM Win32_PageFileUsage"); err == nil {
		for _, row := range rows {
			result.Pagefiles = append(result.Pagefiles, reportmodel.Pagefile{
				Name:           row.Name,
				AllocatedMB:    f64(float64(row.AllocatedBaseSize)),
				CurrentUsageMB: f64(float64(row.CurrentUsage)),
				PeakUsageMB:    f64(float64(row.PeakUsage)),
			})
		}
	}

	// Performance counters are best-effort; a missing provider must not mask the
	// direct memory measurements above.
	if rows, err := query[win32PerfMemory](ctx, "SELECT PagesInputPersec, PagesOutputPersec, PageFaultsPersec, CommitLimit, CommittedBytes FROM Win32_PerfFormattedData_PerfOS_Memory"); err == nil && len(rows) > 0 {
		p := rows[0]
		result.PagesInputPerSec = f64(float64(p.PagesInputPersec))
		result.PagesOutputPerSec = f64(float64(p.PagesOutputPersec))
		result.PageFaultsPerSec = f64(float64(p.PageFaultsPersec))
		result.CommitLimitMB = f64(float64(p.CommitLimit) / 1024 / 1024)
		result.CommittedMB = f64(float64(p.CommittedBytes) / 1024 / 1024)
	}
	return result, nil
}

func runGPU(ctx context.Context) (any, error) {
	rows, err := query[win32VideoController](ctx, "SELECT Name, DriverVersion, DriverDate, AdapterRAM FROM Win32_VideoController")
	if err != nil {
		return nil, err
	}
	out := make([]reportmodel.GPU, 0, len(rows))
	for _, row := range rows {
		if strings.TrimSpace(row.Name) == "" {
			continue
		}
		g := reportmodel.GPU{
			Name:          strings.TrimSpace(row.Name),
			DriverVersion: strings.TrimSpace(row.DriverVersion),
			DriverDate:    isoDateFromWMI(row.DriverDate),
		}
		if row.AdapterRAM > 0 {
			g.AdapterRAMMB = f64(math.Round(float64(row.AdapterRAM)/(1024*1024)*10) / 10)
		}
		out = append(out, g)
	}
	return out, nil
}

func runVolumes(ctx context.Context) (any, error) {
	rows, err := query[win32LogicalDisk](ctx, "SELECT DeviceID, FileSystem, Size, FreeSpace FROM Win32_LogicalDisk WHERE DriveType=3")
	if err != nil {
		return nil, err
	}
	out := make([]reportmodel.Volume, 0, len(rows))
	for _, row := range rows {
		v := reportmodel.Volume{
			DriveLetter: strings.ToUpper(strings.TrimSpace(row.DeviceID)),
			FileSystem:  strings.TrimSpace(row.FileSystem),
		}
		if row.Size > 0 {
			sizeGB := float64(row.Size) / (1024 * 1024 * 1024)
			freeGB := float64(row.FreeSpace) / (1024 * 1024 * 1024)
			v.SizeGB = f64(math.Round(sizeGB*10) / 10)
			v.FreeGB = f64(math.Round(freeGB*10) / 10)
			v.FreePercent = f64(math.Round(freeGB/sizeGB*1000) / 10)
		}
		out = append(out, v)
	}
	return out, nil
}

func healthName(value uint16) string {
	switch value {
	case 0:
		return "Healthy"
	case 1:
		return "Warning"
	case 2:
		return "Unhealthy"
	case 5:
		return "Unknown"
	default:
		return "Unknown"
	}
}

func operationalName(values []int32) string {
	names := make([]string, 0, len(values))
	for _, value := range values {
		switch value {
		case 2:
			names = append(names, "OK")
		case 3:
			names = append(names, "Degraded")
		case 4:
			names = append(names, "Stressed")
		case 5:
			names = append(names, "Predictive Failure")
		case 6:
			names = append(names, "Error")
		case 7:
			names = append(names, "Non-Recoverable Error")
		case 12:
			names = append(names, "No Contact")
		case 13:
			names = append(names, "Lost Communication")
		case 16:
			names = append(names, "Supporting Entity in Error")
		case 17:
			names = append(names, "Completed")
		case 20:
			names = append(names, "Online")
		default:
			names = append(names, "Unknown")
		}
	}
	if len(names) == 0 {
		return "Unknown"
	}
	return strings.Join(names, ", ")
}

func mediaName(value uint16) string {
	switch value {
	case 3:
		return "HDD"
	case 4:
		return "SSD"
	case 5:
		return "SCM"
	default:
		return "Unspecified"
	}
}

func busName(value uint16) string {
	switch value {
	case 1:
		return "SCSI"
	case 2:
		return "ATAPI"
	case 3:
		return "ATA"
	case 4:
		return "IEEE1394"
	case 5:
		return "SSA"
	case 6:
		return "Fibre Channel"
	case 7:
		return "USB"
	case 8:
		return "RAID"
	case 9:
		return "iSCSI"
	case 10:
		return "SAS"
	case 11:
		return "SATA"
	case 12:
		return "SD"
	case 13:
		return "MMC"
	case 14:
		return "Virtual"
	case 15:
		return "File Backed Virtual"
	case 16:
		return "Storage Spaces"
	case 17:
		return "NVMe"
	case 18:
		return "SCM"
	case 19:
		return "UFS"
	default:
		return "Unknown"
	}
}

func runStorage(ctx context.Context) (any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var rows []win32PhysicalDisk
	err := wmi.QueryNamespace("SELECT FriendlyName, HealthStatus, OperationalStatus, BusType, DeviceId, MediaType, Size FROM MSFT_PhysicalDisk", &rows, "root/Microsoft/Windows/Storage")
	if err != nil {
		return nil, err
	}
	// Reliability counters are enriched after all isolated modules finish (see
	// EnrichStorageReliability): spawning PowerShell from the job-limited worker
	// fails with "Not enough quota".
	out := make([]reportmodel.Disk, 0, len(rows))
	for _, row := range rows {
		d := reportmodel.Disk{
			DeviceID:          strings.TrimSpace(row.DeviceId),
			FriendlyName:      strings.TrimSpace(row.FriendlyName),
			MediaType:         mediaName(row.MediaType),
			BusType:           busName(row.BusType),
			HealthStatus:      healthName(row.HealthStatus),
			OperationalStatus: operationalName(row.OperationalStatus),
		}
		if row.Size > 0 {
			d.SizeGB = f64(math.Round(float64(row.Size)/(1024*1024*1024)*10) / 10)
		}
		out = append(out, d)
	}
	return out, nil
}

const eventColumns = "TimeGenerated, EventCode, SourceName, InsertionStrings, Message, EventType"

func eventTime(t time.Time) *string {
	if t.IsZero() {
		return nil
	}
	v := t.UTC().Format(time.RFC3339)
	return &v
}

var hexCodePattern = regexp.MustCompile(`(?i)0x[0-9a-f]+`)

func extractHex(values []string, message string) *string {
	for _, value := range values {
		if match := hexCodePattern.FindString(value); match != "" {
			code := "0x" + strings.ToUpper(match[2:])
			return &code
		}
	}
	if match := hexCodePattern.FindString(message); match != "" {
		code := "0x" + strings.ToUpper(match[2:])
		return &code
	}
	return nil
}

func eventAppName(values []string) string {
	if len(values) == 0 {
		return ""
	}
	raw := strings.Trim(values[0], "\" ")
	app := filepath.Base(raw)
	if len(app) > 80 {
		app = app[:80]
	}
	return app
}

func eventIsWarningOrError(eventType uint8) bool {
	return eventType == 1 || eventType == 2
}

func eventSortDesc(rows []win32NTLogEvent) {
	sort.Slice(rows, func(i, j int) bool { return rows[i].TimeGenerated.After(rows[j].TimeGenerated) })
}

func runEvents(ctx context.Context) (any, error) {
	const windowDays = 14
	since := time.Now().UTC().AddDate(0, 0, -windowDays).Format("20060102150405") + ".000000+000"
	queryEvents := func(logfile, extra string) ([]win32NTLogEvent, error) {
		q := fmt.Sprintf("SELECT %s FROM Win32_NTLogEvent WHERE Logfile='%s' AND TimeGenerated >= '%s' %s", eventColumns, logfile, since, extra)
		var rows []win32NTLogEvent
		if err := wmi.Query(q, &rows); err != nil {
			return nil, err
		}
		return rows, nil
	}
	sysRows, err := queryEvents("System", "")
	if err != nil {
		return nil, err
	}
	bugRows, err := queryEvents("System", "AND EventCode=1001 AND SourceName='Microsoft-Windows-WER-SystemErrorReporting'")
	if err != nil {
		return nil, err
	}
	wheaRows, err := queryEvents("System", "AND SourceName='Microsoft-Windows-WHEA-Logger'")
	if err != nil {
		return nil, err
	}
	hangRows, err := queryEvents("Application", "AND EventCode=1002 AND SourceName='Application Hang'")
	if err != nil {
		return nil, err
	}
	updateFailRows, err := queryEvents("System", "AND EventCode=20 AND SourceName='Microsoft-Windows-WindowsUpdateClient'")
	if err != nil {
		return nil, err
	}
	updateSuccessRows, err := queryEvents("System", "AND EventCode=19 AND SourceName='Microsoft-Windows-WindowsUpdateClient'")
	if err != nil {
		return nil, err
	}

	out := reportmodel.Events{
		WindowDays:        windowDays,
		Bugchecks:         make([]map[string]any, 0),
		WHEA:              make([]map[string]any, 0),
		AppHangs:          make([]map[string]any, 0),
		UpdateFailures:    make([]map[string]any, 0),
		UpdateSuccesses:   len(updateSuccessRows),
		SystemErrorGroups: make([]map[string]any, 0),
		Truncated:         map[string]bool{"system_errors": len(sysRows) > 500, "bugchecks": len(bugRows) > 50, "whea": len(wheaRows) > 50, "app_hangs": len(hangRows) > 50, "update_failures": len(updateFailRows) > 50, "update_successes": len(updateSuccessRows) > 50},
	}
	limitRows := func(rows []win32NTLogEvent, limit int) []win32NTLogEvent {
		eventSortDesc(rows)
		if len(rows) > limit {
			return rows[:limit]
		}
		return rows
	}
	bugRows = limitRows(bugRows, 50)
	wheaRows = limitRows(wheaRows, 50)
	hangRows = limitRows(hangRows, 50)
	updateFailRows = limitRows(updateFailRows, 50)
	updateSuccessRows = limitRows(updateSuccessRows, 50)

	for _, row := range bugRows {
		out.Bugchecks = append(out.Bugchecks, map[string]any{
			"time_utc": eventTime(row.TimeGenerated), "code": extractHex(row.InsertionStrings, row.Message),
			"id": int(row.EventCode), "provider": strings.TrimSpace(row.SourceName),
		})
	}
	for _, row := range wheaRows {
		out.WHEA = append(out.WHEA, map[string]any{
			"time_utc": eventTime(row.TimeGenerated), "id": int(row.EventCode), "provider": strings.TrimSpace(row.SourceName),
		})
	}
	for _, row := range hangRows {
		out.AppHangs = append(out.AppHangs, map[string]any{
			"time_utc": eventTime(row.TimeGenerated), "app": eventAppName(row.InsertionStrings), "provider": strings.TrimSpace(row.SourceName),
		})
	}
	for _, row := range updateFailRows {
		out.UpdateFailures = append(out.UpdateFailures, map[string]any{
			"time_utc": eventTime(row.TimeGenerated), "code": extractHex(row.InsertionStrings, row.Message),
			"id": int(row.EventCode), "provider": strings.TrimSpace(row.SourceName),
		})
	}

	type errorGroup struct {
		provider string
		id       int
		count    int
	}
	groupCounts := map[string]*errorGroup{}
	for _, row := range sysRows {
		if row.EventCode == 41 && strings.Contains(strings.ToLower(row.SourceName), "kernel-power") {
			out.KernelPower41Count++
		}
		if row.EventCode == 6008 && strings.Contains(strings.ToLower(row.SourceName), "eventlog") {
			out.UnexpectedShutdownCount++
		}
		if !eventIsWarningOrError(row.EventType) {
			continue
		}
		key := fmt.Sprintf("%s\x00%d", row.SourceName, row.EventCode)
		if groupCounts[key] == nil {
			groupCounts[key] = &errorGroup{provider: strings.TrimSpace(row.SourceName), id: int(row.EventCode)}
		}
		groupCounts[key].count++
	}
	groups := make([]errorGroup, 0, len(groupCounts))
	for _, group := range groupCounts {
		groups = append(groups, *group)
	}
	sort.Slice(groups, func(i, j int) bool {
		if groups[i].count != groups[j].count {
			return groups[i].count > groups[j].count
		}
		if groups[i].provider != groups[j].provider {
			return groups[i].provider < groups[j].provider
		}
		return groups[i].id < groups[j].id
	})
	for i := 0; i < len(groups) && i < 20; i++ {
		out.SystemErrorGroups = append(out.SystemErrorGroups, map[string]any{
			"provider": groups[i].provider, "id": groups[i].id, "count": groups[i].count,
		})
	}

	sort.Slice(updateSuccessRows, func(i, j int) bool {
		return updateSuccessRows[i].TimeGenerated.After(updateSuccessRows[j].TimeGenerated)
	})
	sort.Slice(updateFailRows, func(i, j int) bool { return updateFailRows[i].TimeGenerated.After(updateFailRows[j].TimeGenerated) })
	if len(updateFailRows) > 0 && len(updateSuccessRows) > 0 {
		out.UpdateSuccessAfterLastFail = updateSuccessRows[0].TimeGenerated.After(updateFailRows[0].TimeGenerated)
	}
	return out, nil
}

func runDrivers(ctx context.Context) (any, error) {
	rows, err := query[win32PnPSignedDriver](ctx, "SELECT DeviceClass, DeviceName, DriverVersion, DriverDate FROM Win32_PnPSignedDriver WHERE DeviceClass='DISPLAY' OR DeviceClass='NET'")
	if err != nil {
		return nil, err
	}
	out := make([]reportmodel.Driver, 0, 40)
	for _, row := range rows {
		if len(out) >= 40 {
			break
		}
		out = append(out, reportmodel.Driver{
			Category: strings.TrimSpace(row.DeviceClass),
			Name:     strings.TrimSpace(row.DeviceName),
			Version:  strings.TrimSpace(row.DriverVersion),
			Date:     isoDateFromWMI(row.DriverDate),
		})
	}
	return out, nil
}

func runAntivirus(ctx context.Context) (any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var rows []win32AntiVirusProduct
	if err := wmi.QueryNamespace("SELECT displayName FROM AntiVirusProduct", &rows, "root/SecurityCenter2"); err != nil {
		return nil, err
	}
	out := make([]reportmodel.Antivirus, 0, len(rows))
	for _, row := range rows {
		out = append(out, reportmodel.Antivirus{
			Name:               strings.TrimSpace(row.DisplayName),
			RegistrationSource: "SecurityCenter2",
		})
	}
	return out, nil
}

type dirStats struct {
	SizeBytes    int64
	SizeMB       float64
	FileCount    int
	OldFileCount int
	Truncated    bool
}

func isReparsePoint(d fs.DirEntry) bool {
	if d.Type()&os.ModeSymlink != 0 {
		return true
	}
	info, err := d.Info()
	if err != nil {
		return false
	}
	data, ok := info.Sys().(*syscall.Win32FileAttributeData)
	return ok && data.FileAttributes&syscall.FILE_ATTRIBUTE_REPARSE_POINT != 0
}

func getDirStats(root string, maxFiles int, timeout time.Duration) (dirStats, bool) {
	stats := dirStats{}
	if strings.TrimSpace(root) == "" {
		return stats, false
	}
	if _, err := os.Lstat(root); err != nil {
		return stats, false
	}
	started := time.Now()
	cutoff := time.Now().AddDate(0, 0, -30)
	errStop := errors.New("diagnorium directory scan limit")
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
		if time.Since(started) >= timeout || stats.FileCount >= maxFiles {
			stats.Truncated = true
			return errStop
		}
		if walkErr != nil {
			stats.Truncated = true
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if path != root && isReparsePoint(d) {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			stats.Truncated = true
			return nil
		}
		stats.SizeBytes += info.Size()
		stats.FileCount++
		if info.ModTime().Before(cutoff) {
			stats.OldFileCount++
		}
		return nil
	})
	if err != nil && !errors.Is(err, errStop) {
		stats.Truncated = true
	}
	stats.SizeMB = math.Round(float64(stats.SizeBytes)/(1024*1024)*10) / 10
	return stats, true
}

func runCleanup(ctx context.Context) (any, error) {
	windir := os.Getenv("WINDIR")
	if windir == "" {
		windir = os.Getenv("SystemRoot")
	}
	type cleanupSpec struct{ id, label, path string }
	specs := []cleanupSpec{
		{"user_temp", "User TEMP", os.Getenv("TEMP")},
		{"windows_temp", "Windows TEMP", filepath.Join(windir, "Temp")},
		{"update_cache", "Windows Update download cache", filepath.Join(windir, "SoftwareDistribution", "Download")},
		{"livekernel_dumps", "LiveKernelReports", filepath.Join(windir, "LiveKernelReports")},
	}
	out := make([]reportmodel.CleanupItem, 0, len(specs))
	for _, spec := range specs {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		stats, ok := getDirStats(spec.path, 5000, 3*time.Second)
		if !ok {
			continue
		}
		sizeMB := stats.SizeMB
		count := stats.FileCount
		oldCount := stats.OldFileCount
		out = append(out, reportmodel.CleanupItem{
			ID: spec.id, Label: spec.label, SizeMB: &sizeMB,
			FileCount: &count, OldFileCount: &oldCount,
			Truncated: stats.Truncated, SizeKind: "logical_not_reclaimable",
		})
	}
	return out, nil
}

func startupScope(location string) string {
	s := strings.ToLower(location)
	switch {
	case strings.Contains(s, "hklm") || strings.Contains(s, "hkey_local_machine") || strings.Contains(s, "localmachine"):
		return "machine"
	case strings.Contains(s, "hkcu") || strings.Contains(s, "hkey_current_user") || strings.Contains(s, "hku") || strings.Contains(s, "currentversion\\run"):
		return "user"
	case strings.Contains(s, "startup"):
		return "common"
	default:
		return "other"
	}
}

func runStartup(ctx context.Context) (any, error) {
	rows, err := query[win32StartupCommand](ctx, "SELECT Name, Location FROM Win32_StartupCommand")
	if err != nil {
		return nil, err
	}
	out := reportmodel.Startup{
		Entries:   make([]reportmodel.StartupEntry, 0, len(rows)),
		Count:     len(rows),
		ScopeNote: "Win32_StartupCommand only: scheduled tasks, services and UWP startup tasks are not included; command lines are intentionally not collected.",
	}
	for _, row := range rows {
		out.Entries = append(out.Entries, reportmodel.StartupEntry{
			Name:  strings.TrimSpace(row.Name),
			Scope: startupScope(row.Location),
		})
	}
	return out, nil
}

func runProcesses(ctx context.Context) (any, error) {
	sampleStart := time.Now()
	rows, err := query[win32Process](ctx, "SELECT Name, ProcessID, WorkingSetSize, PrivatePageCount, UserModeTime, KernelModeTime, ThreadCount FROM Win32_Process")
	if err != nil {
		return nil, err
	}
	out := reportmodel.Processes{
		Count:      len(rows),
		TopMemory:  make([]reportmodel.ProcessMemory, 0, 15),
		TopCPU:     make([]reportmodel.ProcessCPU, 0),
		TopCPUNote: "Prototype: process CPU percentage needs a time series and is planned for Performance Scan.",
	}
	threads := 0
	before := make([]processCPUSample, 0, len(rows))
	for _, row := range rows {
		threads += int(row.ThreadCount)
		before = append(before, processCPUSample{
			PID: int(row.ProcessID), Name: row.Name,
			CPUSeconds: float64(row.UserModeTime+row.KernelModeTime) / 1e7,
		})
	}
	out.ThreadCount = &threads
	sort.Slice(rows, func(i, j int) bool { return rows[i].WorkingSetSize > rows[j].WorkingSetSize })
	for i := 0; i < len(rows) && i < 15; i++ {
		row := rows[i]
		ws := float64(row.WorkingSetSize) / 1024 / 1024
		private := float64(row.PrivatePageCount) / 1024 / 1024
		cpu := float64(row.UserModeTime+row.KernelModeTime) / 1e7
		out.TopMemory = append(out.TopMemory, reportmodel.ProcessMemory{
			Name: row.Name, PID: int(row.ProcessID),
			WSMB: f64(math.Round(ws*10) / 10), PrivateMB: f64(math.Round(private*10) / 10),
			CPUSeconds: f64(math.Round(cpu*10) / 10),
		})
	}

	// A single WMI snapshot cannot show which programs are using the CPU. Take
	// a second snapshot after 15 seconds and report the top five programs by
	// average share of all logical processors. Other scan modules run in
	// parallel, so this mostly fits inside the existing scan duration.
	const processCPUWindow = 15 * time.Second
	timer := time.NewTimer(processCPUWindow)
	select {
	case <-timer.C:
	case <-ctx.Done():
		timer.Stop()
		return nil, ctx.Err()
	}
	rowsAfter, err := query[win32Process](ctx, "SELECT Name, ProcessID, UserModeTime, KernelModeTime FROM Win32_Process")
	if err != nil {
		out.TopCPUNote = "Не удалось измерить загрузку процессоров по программам."
		return out, nil
	}
	after := make([]processCPUSample, 0, len(rowsAfter))
	for _, row := range rowsAfter {
		after = append(after, processCPUSample{
			PID: int(row.ProcessID), Name: row.Name,
			CPUSeconds: float64(row.UserModeTime+row.KernelModeTime) / 1e7,
		})
	}
	out.TopCPU = topProcessCPU(before, after, time.Since(sampleStart).Seconds(), runtime.NumCPU(), 5)
	if len(out.TopCPU) > 0 {
		out.TopCPUNote = "Средняя доля всех логических процессоров за 15 с; как в Диспетчере задач."
	} else {
		out.TopCPUNote = "За 15 с заметной нагрузки процессоров по программам не было."
	}
	return out, nil
}

func runThermal(ctx context.Context) (any, error) {
	var rows []win32ThermalZone
	if err := wmi.QueryNamespace("SELECT CurrentTemperature FROM MSAcpi_ThermalZoneTemperature", &rows, "root/WMI"); err != nil {
		return nil, err
	}
	out := reportmodel.Thermal{ACPI: make([]float64, 0, len(rows)), Note: "ACPI thermal zones are not CPU core temperature."}
	for _, row := range rows {
		if row.CurrentTemperature > 0 {
			out.ACPI = append(out.ACPI, math.Round((float64(row.CurrentTemperature)/10-273.15)*10)/10)
		}
	}
	return out, nil
}

func Tasks(includeCleanup bool) []scheduler.Task {
	tasks := make([]scheduler.Task, 0, len(reportmodel.AllModuleIDs))
	for _, moduleID := range reportmodel.AllModuleIDs {
		if moduleID == "cleanup.sizes" && !includeCleanup {
			continue
		}
		// The event-log query is the slowest module (about 25-27 s on the
		// shared Windows test VM). With the battery check running in parallel
		// and the WebView2 UI on the same 4-vCPU VM, 30 s was occasionally
		// exceeded and the check was reported as timed out. 45 s keeps the
		// occasional slow query inside the overall 90 s scan budget.
		timeout := 30 * time.Second
		if moduleID == "events.summary" {
			timeout = 45 * time.Second
		}
		id := moduleID
		tasks = append(tasks, scheduler.Task{
			ID: id, Timeout: timeout,
			Run: func(ctx context.Context) (any, error) { return runModuleIsolated(ctx, id) },
		})
	}
	return tasks
}

// Apply copies a completed module's value into the report. Unknown module IDs
// are deliberately ignored: main adds skipped placeholders for the rest.
func Apply(r *reportmodel.Report, id string, value any) {
	switch id {
	case "system.model":
		if v, ok := value.(reportmodel.System); ok {
			r.System = v
		}
	case "bios.summary":
		if v, ok := value.(reportmodel.BIOS); ok {
			r.BIOS = v
		}
	case "os.summary":
		if v, ok := value.(reportmodel.OS); ok {
			r.OS = v
		}
	case "cpu.summary":
		if v, ok := value.(reportmodel.CPU); ok {
			r.CPU = v
		}
	case "memory.usage":
		if v, ok := value.(reportmodel.Memory); ok {
			r.Memory = v
		}
	case "gpu.summary":
		if v, ok := value.([]reportmodel.GPU); ok {
			r.GPUs = v
		}
	case "volumes.summary":
		if v, ok := value.([]reportmodel.Volume); ok {
			r.Volumes = v
		}
	case "storage.health":
		if v, ok := value.([]reportmodel.Disk); ok {
			r.Disks = v
		}
	case "events.summary":
		if v, ok := value.(reportmodel.Events); ok {
			r.Events = v
		}
	case "drivers.display_net":
		if v, ok := value.([]reportmodel.Driver); ok {
			r.Drivers = v
		}
	case "security.antivirus":
		if v, ok := value.([]reportmodel.Antivirus); ok {
			r.Antivirus = v
		}
	case "cleanup.sizes":
		if v, ok := value.([]reportmodel.CleanupItem); ok {
			r.Cleanup = v
		}
	case "startup.inventory":
		if v, ok := value.(reportmodel.Startup); ok {
			r.Startup = v
		}
	case "processes.snapshot":
		if v, ok := value.(reportmodel.Processes); ok {
			r.Processes = v
		}
	case "thermal.acpi":
		if v, ok := value.(reportmodel.Thermal); ok {
			r.Thermal = v
		}
	case "battery.health":
		switch v := value.(type) {
		case battery.Result:
			r.Battery = &v
		case *battery.Result:
			r.Battery = v
		}
	}
}

func ErrorClass(err error) string {
	if err == nil {
		return ""
	}
	return fmt.Sprintf("go_collector_error")
}

// keep strconv linked for future raw error diagnostics; not included in JSON.
var _ = strconv.Itoa
