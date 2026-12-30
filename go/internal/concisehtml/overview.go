package concisehtml

import (
	"strings"

	"github.com/martiyanov/diagnorium-go/internal/reportmodel"
)

// Overview is the compact, structured set of measurements shown on the
// in-app result screen. It is a presentation model: it does not change the
// diagnostic JSON schema 0.2. Pointers are nil when the corresponding check did
// not produce usable data, so the UI can show "no data" instead of a fake zero.
type Overview struct {
	DurationSec float64 `json:"duration_sec,omitempty"`

	CPUSnapshot *float64 `json:"cpu_snapshot,omitempty"`

	MemoryLoad        *float64 `json:"memory_load,omitempty"`
	MemoryAvailableMB *float64 `json:"memory_available_mb,omitempty"`
	MemoryTotalMB     *float64 `json:"memory_total_mb,omitempty"`

	SystemDrive            string   `json:"system_drive,omitempty"`
	SystemDriveFreeGB      *float64 `json:"system_drive_free_gb,omitempty"`
	SystemDriveSizeGB      *float64 `json:"system_drive_size_gb,omitempty"`
	SystemDriveFreePercent *float64 `json:"system_drive_free_percent,omitempty"`
	SystemDriveMediaType   string   `json:"system_drive_media_type,omitempty"`

	StartupCount *int `json:"startup_count,omitempty"`

	EventsChecked       bool `json:"events_checked,omitempty"`
	EventsWindowDays    int  `json:"events_window_days,omitempty"`
	Crashes             int  `json:"crashes,omitempty"`
	WHEA                int  `json:"whea,omitempty"`
	AppHangs            int  `json:"app_hangs,omitempty"`
	UnexpectedShutdowns int  `json:"unexpected_shutdowns,omitempty"`

	// Battery is present only when a real battery was found. On desktops and
	// VMs it stays nil and the tile is hidden — absence is not an error.
	Battery *BatteryTile `json:"battery,omitempty"`
}

// VerdictFor returns the same content headline and lead that the short report
// uses, so the in-app title does not have to duplicate the rules.
func VerdictFor(r *reportmodel.Report) (headline, lead string) {
	v := buildView(r)
	return v.Headline, v.Lead
}

func moduleDone(r *reportmodel.Report, id string) bool {
	if len(r.Diagnostics.ModuleResults) == 0 {
		return true
	}
	for _, m := range r.Diagnostics.ModuleResults {
		if m.ID != id {
			continue
		}
		st := strings.ToLower(strings.TrimSpace(m.Status))
		return st == "ok" || st == "partial"
	}
	return false
}

func normDrive(s string) string {
	s = strings.ToUpper(strings.TrimSpace(s))
	s = strings.TrimSuffix(s, `\`)
	return s
}

// OverviewFor extracts the few measurements needed above the fold on the
// result screen. Missing modules/fields stay nil; no value is invented.
func OverviewFor(r *reportmodel.Report) Overview {
	out := Overview{DurationSec: r.DurationSec}

	if moduleDone(r, "cpu.summary") && r.CPU.LoadPercent != nil {
		v := *r.CPU.LoadPercent
		out.CPUSnapshot = &v
	}
	if moduleDone(r, "memory.usage") {
		if r.Memory.LoadPercent != nil {
			v := *r.Memory.LoadPercent
			out.MemoryLoad = &v
		}
		if r.Memory.AvailableMB != nil {
			v := *r.Memory.AvailableMB
			out.MemoryAvailableMB = &v
		}
		if r.Memory.TotalMB != nil {
			v := *r.Memory.TotalMB
			out.MemoryTotalMB = &v
		}
	}
	if moduleDone(r, "volumes.summary") {
		sys := normDrive(r.OS.SystemDrive)
		var chosen *reportmodel.Volume
		for i := range r.Volumes {
			if sys != "" && normDrive(r.Volumes[i].DriveLetter) == sys {
				chosen = &r.Volumes[i]
				break
			}
		}
		if chosen == nil && sys == "" && len(r.Volumes) > 0 {
			chosen = &r.Volumes[0]
		}
		if chosen != nil {
			out.SystemDrive = strings.TrimSpace(chosen.DriveLetter)
			out.SystemDriveFreeGB = chosen.FreeGB
			out.SystemDriveSizeGB = chosen.SizeGB
			out.SystemDriveFreePercent = chosen.FreePercent
			if chosen.MediaType != nil {
				out.SystemDriveMediaType = strings.TrimSpace(*chosen.MediaType)
			}
		}
	}
	if moduleDone(r, "startup.inventory") {
		n := r.Startup.Count
		out.StartupCount = &n
	}
	if moduleDone(r, "events.summary") {
		checked := r.Events.WindowDays > 0 || len(r.Events.Bugchecks) > 0 || len(r.Events.WHEA) > 0 ||
			len(r.Events.AppHangs) > 0 || r.Events.UnexpectedShutdownCount > 0
		if checked {
			out.EventsChecked = true
			out.EventsWindowDays = r.Events.WindowDays
			out.Crashes = len(r.Events.Bugchecks)
			out.WHEA = len(r.Events.WHEA)
			out.AppHangs = len(r.Events.AppHangs)
			out.UnexpectedShutdowns = r.Events.UnexpectedShutdownCount
		}
	}
	out.Battery = BatteryTileFor(r)
	return out
}
