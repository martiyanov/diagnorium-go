package reportmodel

import (
	"fmt"
	"time"

	"github.com/martiyanov/diagnorium-go/internal/battery"
)

// ModuleResult mirrors diagnostics.module_results in schema 0.2.
type ModuleResult struct {
	ID         string   `json:"id"`
	OK         bool     `json:"ok"`
	Status     string   `json:"status"`
	DurationMS int64    `json:"duration_ms"`
	Error      *string  `json:"error"`
	Notes      []string `json:"notes"`
}

type ErrorItem struct {
	Module     string `json:"module"`
	ErrorClass string `json:"error_class"`
}

type Diagnostics struct {
	ModuleResults []ModuleResult `json:"module_results"`
	Errors        []ErrorItem    `json:"errors"`
}

type Agent struct {
	Name         string `json:"name"`
	Version      string `json:"version"`
	RulesVersion string `json:"rules_version"`
}

type System struct {
	Manufacturer string `json:"manufacturer"`
	Model        string `json:"model"`
}

type BIOS struct {
	Version     string  `json:"version"`
	ReleaseDate *string `json:"release_date"`
}

type OS struct {
	Caption       string   `json:"caption"`
	Version       string   `json:"version"`
	Build         string   `json:"build"`
	Architecture  string   `json:"architecture"`
	SystemDrive   string   `json:"system_drive"`
	LastBootUTC   *string  `json:"last_boot_utc"`
	UptimeSeconds *float64 `json:"uptime_seconds"`
}

type CPU struct {
	Name              string   `json:"name"`
	SocketCount       int      `json:"socket_count"`
	Cores             int      `json:"cores"`
	LogicalProcessors int      `json:"logical_processors"`
	MaxClockMHz       *float64 `json:"max_clock_mhz"`
	CurrentClockMHz   *float64 `json:"current_clock_mhz"`
	LoadPercent       *float64 `json:"load_percent"`
}

type MemoryModule struct {
	Slot               string   `json:"slot"`
	CapacityGB         *float64 `json:"capacity_gb"`
	SpeedMHz           *float64 `json:"speed_mhz"`
	ConfiguredClockMHz *float64 `json:"configured_clock_mhz"`
	Manufacturer       string   `json:"manufacturer"`
	PartNumber         string   `json:"part_number"`
}

type Pagefile struct {
	Name           string   `json:"name"`
	AllocatedMB    *float64 `json:"allocated_mb"`
	CurrentUsageMB *float64 `json:"current_usage_mb"`
	PeakUsageMB    *float64 `json:"peak_usage_mb"`
}

type Memory struct {
	TotalMB           *float64       `json:"total_mb"`
	AvailableMB       *float64       `json:"available_mb"`
	LoadPercent       *float64       `json:"load_percent"`
	CommitLimitMB     *float64       `json:"commit_limit_mb"`
	CommittedMB       *float64       `json:"committed_mb"`
	PagesInputPerSec  *float64       `json:"pages_input_per_sec"`
	PagesOutputPerSec *float64       `json:"pages_output_per_sec"`
	PageFaultsPerSec  *float64       `json:"page_faults_per_sec"`
	Modules           []MemoryModule `json:"modules"`
	Pagefiles         []Pagefile     `json:"pagefiles"`
}

type GPU struct {
	Name          string   `json:"name"`
	DriverVersion string   `json:"driver_version"`
	DriverDate    *string  `json:"driver_date"`
	AdapterRAMMB  *float64 `json:"adapter_ram_mb"`
}

type Volume struct {
	DriveLetter     string   `json:"drive_letter"`
	FileSystem      string   `json:"file_system"`
	SizeGB          *float64 `json:"size_gb"`
	FreeGB          *float64 `json:"free_gb"`
	FreePercent     *float64 `json:"free_percent"`
	MediaType       *string  `json:"media_type"`
	MediaTypeSource *string  `json:"media_type_source"`
	DiskNumber      *int     `json:"disk_number"`
}

type Disk struct {
	DeviceID               string   `json:"device_id,omitempty"`
	FriendlyName           string   `json:"friendly_name"`
	MediaType              string   `json:"media_type"`
	BusType                string   `json:"bus_type"`
	HealthStatus           string   `json:"health_status"`
	OperationalStatus      string   `json:"operational_status"`
	SizeGB                 *float64 `json:"size_gb"`
	SmartCountersAvailable bool     `json:"smart_counters_available"`
	TemperatureC           *float64 `json:"temperature_c"`
	PowerOnHours           *float64 `json:"power_on_hours"`
	Wear                   *float64 `json:"wear"`
	ReadErrorsTotal        *float64 `json:"read_errors_total"`
	ReadErrorsUncorrected  *float64 `json:"read_errors_uncorrected"`
	WriteErrorsTotal       *float64 `json:"write_errors_total"`
	WriteErrorsUncorrected *float64 `json:"write_errors_uncorrected"`
	ReadLatencyMaxMS       *float64 `json:"read_latency_max_ms"`
	WriteLatencyMaxMS      *float64 `json:"write_latency_max_ms"`
}

type StartupEntry struct {
	Name  string `json:"name"`
	Scope string `json:"scope"`
}

type Startup struct {
	Count     int            `json:"count"`
	Entries   []StartupEntry `json:"entries"`
	ScopeNote string         `json:"scope_note"`
}

type Driver struct {
	Category string  `json:"category"`
	Name     string  `json:"name"`
	Version  string  `json:"version"`
	Date     *string `json:"date"`
}

type Antivirus struct {
	Name               string `json:"name"`
	RegistrationSource string `json:"registration_source"`
}

type CleanupItem struct {
	ID           string   `json:"id"`
	Label        string   `json:"label"`
	SizeMB       *float64 `json:"size_mb"`
	FileCount    *int     `json:"file_count"`
	OldFileCount *int     `json:"old_file_count"`
	Truncated    bool     `json:"truncated"`
	SizeKind     string   `json:"size_kind"`
}

type ProcessMemory struct {
	Name       string   `json:"name"`
	PID        int      `json:"pid"`
	WSMB       *float64 `json:"ws_mb"`
	PrivateMB  *float64 `json:"private_mb"`
	CPUSeconds *float64 `json:"cpu_seconds"`
}

type ProcessCPU struct {
	Name                 string   `json:"name"`
	PID                  int      `json:"pid"`
	CPUPercentRaw        *float64 `json:"cpu_percent_raw"`
	CPUPercentNormalized *float64 `json:"cpu_percent_normalized"`
}

type Processes struct {
	Count       int             `json:"count"`
	ThreadCount *int            `json:"thread_count"`
	TopMemory   []ProcessMemory `json:"top_memory"`
	TopCPU      []ProcessCPU    `json:"top_cpu"`
	TopCPUNote  string          `json:"top_cpu_note"`
}

type EventRow struct {
	TimeUTC  *string `json:"time_utc"`
	Code     *string `json:"code,omitempty"`
	App      string  `json:"app,omitempty"`
	ID       int     `json:"id"`
	Provider string  `json:"provider"`
}

type Events struct {
	WindowDays                 int              `json:"window_days"`
	Bugchecks                  []map[string]any `json:"bugchecks"`
	KernelPower41Count         int              `json:"kernel_power_41_count"`
	UnexpectedShutdownCount    int              `json:"unexpected_shutdown_count"`
	WHEA                       []map[string]any `json:"whea"`
	AppHangs                   []map[string]any `json:"app_hangs"`
	UpdateFailures             []map[string]any `json:"update_failures"`
	UpdateSuccesses            int              `json:"update_success_count"`
	UpdateSuccessAfterLastFail bool             `json:"update_success_after_last_failure"`
	SystemErrorGroups          []map[string]any `json:"system_error_groups"`
	Truncated                  map[string]bool  `json:"truncated"`
}

type Thermal struct {
	ACPI []float64 `json:"acpi_zones_c"`
	Note string    `json:"note"`
}

type Report struct {
	SchemaVersion  string          `json:"schema_version"`
	Agent          Agent           `json:"agent"`
	RunID          string          `json:"run_id"`
	CollectedAtUTC string          `json:"collected_at_utc"`
	DurationSec    float64         `json:"duration_sec"`
	Elevated       bool            `json:"elevated"`
	Diagnostics    Diagnostics     `json:"diagnostics"`
	System         System          `json:"system"`
	BIOS           BIOS            `json:"bios"`
	OS             OS              `json:"os"`
	CPU            CPU             `json:"cpu"`
	Memory         Memory          `json:"memory"`
	GPUs           []GPU           `json:"gpus"`
	Volumes        []Volume        `json:"volumes"`
	Disks          []Disk          `json:"disks"`
	Startup        Startup         `json:"startup"`
	Processes      Processes       `json:"processes"`
	Events         Events          `json:"events"`
	Drivers        []Driver        `json:"drivers"`
	Antivirus      []Antivirus     `json:"antivirus"`
	Thermal        Thermal         `json:"thermal"`
	Battery        *battery.Result `json:"battery,omitempty"`
	Cleanup        []CleanupItem   `json:"cleanup"`
}

var AllModuleIDs = []string{
	"system.model", "bios.summary", "os.summary", "cpu.summary", "memory.usage",
	"gpu.summary", "volumes.summary", "storage.health", "startup.inventory",
	"processes.snapshot", "events.summary", "drivers.display_net",
	"security.antivirus", "thermal.acpi", "battery.health", "cleanup.sizes",
}

func New(now time.Time) *Report {
	r := &Report{
		SchemaVersion: "0.2",
		Agent: Agent{
			Name:         "diagnorium-proto",
			Version:      "1.8.0",
			RulesVersion: "0.2.1",
		},
		RunID:          fmt.Sprintf("go-%d", now.UnixNano()),
		CollectedAtUTC: now.UTC().Format(time.RFC3339),
	}
	r.Diagnostics.ModuleResults = make([]ModuleResult, 0, len(AllModuleIDs))
	r.Diagnostics.Errors = make([]ErrorItem, 0)
	r.GPUs = make([]GPU, 0)
	r.Volumes = make([]Volume, 0)
	r.Disks = make([]Disk, 0)
	r.Drivers = make([]Driver, 0)
	r.Antivirus = make([]Antivirus, 0)
	r.Cleanup = make([]CleanupItem, 0)
	r.Memory.Modules = make([]MemoryModule, 0)
	r.Memory.Pagefiles = make([]Pagefile, 0)
	r.Startup.Entries = make([]StartupEntry, 0)
	r.Processes.TopMemory = make([]ProcessMemory, 0)
	r.Processes.TopCPU = make([]ProcessCPU, 0)
	r.Processes.TopCPUNote = "This prototype reports a single snapshot."
	r.Events = Events{
		WindowDays:        14,
		Bugchecks:         make([]map[string]any, 0),
		WHEA:              make([]map[string]any, 0),
		AppHangs:          make([]map[string]any, 0),
		UpdateFailures:    make([]map[string]any, 0),
		SystemErrorGroups: make([]map[string]any, 0),
		Truncated: map[string]bool{
			"system_errors": false, "bugchecks": false, "whea": false,
			"app_hangs": false, "update_failures": false, "update_successes": false,
		},
	}
	r.Thermal = Thermal{ACPI: make([]float64, 0), Note: "ACPI temperature is not collected by the Go prototype."}
	return r
}
