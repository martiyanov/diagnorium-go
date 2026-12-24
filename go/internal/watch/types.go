// Package watch implements the local Diagnorium Watch episode recorder.
//
// Watch keeps a short in-memory history of a few system metrics and, when the
// user presses "Сейчас тормозит", saves the measurements around that moment
// to a local JSON file and a standalone HTML report. It is a recorder, not an
// optimizer: it never changes system settings and never sends data anywhere.
package watch

import "time"

// ProcessSample is one process' share of CPU during a sampling interval.
// CPUPercent is normalised to all logical CPUs (the Task Manager column), so
// a process on a 4-thread machine maxes out at 100.0.
type ProcessSample struct {
	Name       string  `json:"name"`
	PID        int     `json:"pid,omitempty"`
	CPUPercent float64 `json:"cpu_percent"`
}

// Sample is one measurement. Optional numeric fields are nil when the metric
// was unavailable; nil must never be rendered as a real zero.
type Sample struct {
	Time                 time.Time       `json:"time"`
	CPUPercent           *float64        `json:"cpu_percent,omitempty"`
	MemoryTotalMB        *float64        `json:"memory_total_mb,omitempty"`
	MemoryAvailableMB    *float64        `json:"memory_available_mb,omitempty"`
	MemoryLoadPercent    *float64        `json:"memory_load_percent,omitempty"`
	CommitTotalMB        *float64        `json:"commit_total_mb,omitempty"`
	CommitLimitMB        *float64        `json:"commit_limit_mb,omitempty"`
	CommitPercent        *float64        `json:"commit_percent,omitempty"`
	PagesInputPerSec     *float64        `json:"pages_input_per_sec,omitempty"`
	DiskLatencyMs        *float64        `json:"disk_latency_ms,omitempty"`
	DiskQueue            *float64        `json:"disk_queue,omitempty"`
	DiskReadBytesPerSec  *float64        `json:"disk_read_bytes_per_sec,omitempty"`
	DiskWriteBytesPerSec *float64        `json:"disk_write_bytes_per_sec,omitempty"`
	SystemDriveFreePct   *float64        `json:"system_drive_free_percent,omitempty"`
	TopCPU               []ProcessSample `json:"top_cpu,omitempty"`
	Problems             []string        `json:"problems,omitempty"`
}

// Episode is one captured interval around a user's "Сейчас тормозит" mark.
type Episode struct {
	SchemaVersion   int       `json:"schema_version"`
	ID              string    `json:"id"`
	Trigger         string    `json:"trigger"`
	TriggeredAt     time.Time `json:"triggered_at"`
	PreSeconds      int       `json:"pre_seconds"`
	PostSeconds     int       `json:"post_seconds"`
	Complete        bool      `json:"complete"`
	IntervalSeconds float64   `json:"interval_seconds"`
	// Actual covered time on each side of the mark. Complete also requires
	// enough coverage, not merely the presence of one post sample.
	PreCoveredSeconds  float64  `json:"pre_covered_seconds,omitempty"`
	PostCoveredSeconds float64  `json:"post_covered_seconds,omitempty"`
	Samples            []Sample `json:"samples"`
	Note               string   `json:"note,omitempty"`
}

// Collector obtains one Sample. Implementations may keep previous counter
// values internally; Reset clears those baselines after pause/resume or sleep.
type Collector interface {
	Collect() (Sample, error)
	Reset()
	Close() error
}
