// Package netcheck implements Diagnorium's opt-in network test: DNS, TCP
// reachability, ICMP ping/loss/jitter, download/upload speed and latency under
// load (bufferbloat). It only runs on explicit user action; it never runs in
// the background and never uploads the report. The speed endpoint is our own
// minimal server (diagnorium.ru/netcheck); ICMP uses iphlpapi IcmpSendEcho.
package netcheck

import (
	"context"
	"net"
	"net/http"
	"time"
)

// Result is the complete, locally saved result of one network test.
type Result struct {
	Version         string       `json:"version"`
	StartedAt       time.Time    `json:"started_at"`
	DurationSeconds float64      `json:"duration_seconds"`
	Ping            []PingTarget `json:"ping"`
	DNS             []DNSCheck   `json:"dns"`
	TCP             []TCPCheck   `json:"tcp"`
	Speed           SpeedResult  `json:"speed"`
	Bufferbloat     Bufferbloat  `json:"bufferbloat"`
	Connection      Connection   `json:"connection,omitempty"`
	Problems        []string     `json:"problems,omitempty"`
}

// Link keys of the "Компьютер → Роутер → Внешняя сеть → DNS" chain.
const (
	LinkComputer = "computer"
	LinkRouter   = "router"
	LinkExternal = "external"
	LinkDNS      = "dns"
)

// LinkState is the observed state of one link in the connection chain.
// "partial" means some controls answered and some did not; "unknown" means
// there is no data; "skipped" means the check was not run.
type LinkState string

const (
	LinkOK      LinkState = "ok"
	LinkPartial LinkState = "partial"
	LinkFail    LinkState = "fail"
	LinkUnknown LinkState = "unknown"
	LinkSkipped LinkState = "skipped"
)

// ChainLink is one step of the connection chain with the observed state and
// the facts behind it. The wording is an observation, not a provider verdict.
type ChainLink struct {
	Key     string    `json:"key"`
	Title   string    `json:"title"`
	State   LinkState `json:"state"`
	Summary string    `json:"summary"`
	Detail  string    `json:"detail,omitempty"`
}

// Connection is the "Компьютер → Роутер → Внешняя сеть → DNS" summary: the
// four links, the observation, what to check next and the measured facts.
type Connection struct {
	Links       []ChainLink `json:"links"`
	Observation string      `json:"observation,omitempty"`
	WhatToDo    []string    `json:"what_to_do,omitempty"`
	// HowToCheck is the expected outcome of a repeat check after the actions
	// in WhatToDo. It is the "how to verify" half of the B35 recommendation
	// structure and never assigns a culprit.
	HowToCheck   []string `json:"how_to_check,omitempty"`
	Facts        []string `json:"facts,omitempty"`
	SpeedSkipped bool     `json:"speed_skipped,omitempty"`
	SkipReason   string   `json:"speed_skip_reason,omitempty"`
}

// NetworkInfo is a snapshot of the active local adapter and default gateway.
type NetworkInfo struct {
	AdapterUp   bool   `json:"adapter_up"`
	AdapterName string `json:"adapter_name,omitempty"`
	AdapterType string `json:"adapter_type,omitempty"`
	IP          string `json:"ip,omitempty"`
	Gateway     string `json:"gateway,omitempty"`
	HasGateway  bool   `json:"has_gateway,omitempty"`
	// RouteKnown is true when the platform can tell whether a default route
	// exists. On systems without that information HasGateway stays false and
	// the router link is reported as unknown instead of failed.
	RouteKnown bool `json:"route_known,omitempty"`
}

// GatewayProbeResult tells whether the local gateway answered ICMP or a TCP
// fallback port (53/80/443) and how.
type GatewayProbeResult struct {
	OK     bool   `json:"ok"`
	Method string `json:"method,omitempty"`
	Error  string `json:"error,omitempty"`
}

// NetworkInfoFunc returns the active adapter and default gateway. It is
// injectable so the chain can be tested without touching real interfaces.
type NetworkInfoFunc func() (NetworkInfo, error)

// GatewayProbeFunc checks whether the local gateway answers. It is injectable
// for the same reason.
type GatewayProbeFunc func(ctx context.Context, gateway string, timeout time.Duration) GatewayProbeResult

// PingTarget is a series of ICMP echo requests to one host.
type PingTarget struct {
	Host        string  `json:"host"`
	Sent        int     `json:"sent"`
	Received    int     `json:"received"`
	LossPercent float64 `json:"loss_percent"`
	MinMs       float64 `json:"min_ms,omitempty"`
	AvgMs       float64 `json:"avg_ms,omitempty"`
	MaxMs       float64 `json:"max_ms,omitempty"`
	JitterMs    float64 `json:"jitter_ms,omitempty"`
	Error       string  `json:"error,omitempty"`
}

// DNSCheck is one system-resolver lookup.
type DNSCheck struct {
	Host       string   `json:"host"`
	DurationMs float64  `json:"duration_ms"`
	Addresses  []string `json:"addresses,omitempty"`
	Error      string   `json:"error,omitempty"`
}

// TCPCheck is a TCP connect attempt to host:port (443 for checks).
type TCPCheck struct {
	Target     string  `json:"target"`
	OK         bool    `json:"ok"`
	DurationMs float64 `json:"duration_ms,omitempty"`
	Error      string  `json:"error,omitempty"`
}

// SpeedResult covers the bounded download/upload measurement against our own
// endpoint. Zero bytes + an Error means "not measured", never a real 0 Mbit/s.
type SpeedResult struct {
	Server          string  `json:"server"`
	Endpoint        string  `json:"endpoint"`
	DownloadMbps    float64 `json:"download_mbps,omitempty"`
	UploadMbps      float64 `json:"upload_mbps,omitempty"`
	DownloadBytes   int64   `json:"download_bytes,omitempty"`
	UploadBytes     int64   `json:"upload_bytes,omitempty"`
	DownloadSeconds float64 `json:"download_seconds,omitempty"`
	UploadSeconds   float64 `json:"upload_seconds,omitempty"`
	DownloadError   string  `json:"download_error,omitempty"`
	UploadError     string  `json:"upload_error,omitempty"`
	Skipped         bool    `json:"skipped,omitempty"`
	SkipReason      string  `json:"skip_reason,omitempty"`
}

// LatencyStats is the distribution of ICMP latency probes in one phase.
type LatencyStats struct {
	Count    int     `json:"count"`
	MedianMs float64 `json:"median_ms,omitempty"`
	P95Ms    float64 `json:"p95_ms,omitempty"`
	MinMs    float64 `json:"min_ms,omitempty"`
	MaxMs    float64 `json:"max_ms,omitempty"`
}

// Bufferbloat compares latency at idle, during download and during upload.
// It never assigns an A-F grade: a rise under load is a fact, not a verdict.
type Bufferbloat struct {
	ProbeTarget     string       `json:"probe_target"`
	ProbeProtocol   string       `json:"probe_protocol"`
	Idle            LatencyStats `json:"idle"`
	DuringDownload  LatencyStats `json:"during_download"`
	DuringUpload    LatencyStats `json:"during_upload"`
	DownloadDeltaMs *float64     `json:"download_delta_ms,omitempty"`
	UploadDeltaMs   *float64     `json:"upload_delta_ms,omitempty"`
	Sufficient      bool         `json:"sufficient"`
	Note            string       `json:"note,omitempty"`
}

// ProbeFunc measures one latency probe and returns its duration.
type ProbeFunc func(ctx context.Context, host string, timeout time.Duration) (time.Duration, error)

// ProgressMetrics carries structured live values for the network UI. Values
// are nil until measured: a real zero is kept, an absent measurement stays nil.
type ProgressMetrics struct {
	DownloadMbps *float64 `json:"download_mbps,omitempty"`
	UploadMbps   *float64 `json:"upload_mbps,omitempty"`
	LatencyMs    *float64 `json:"latency_ms,omitempty"`
	LossPercent  *float64 `json:"loss_percent,omitempty"`
}

// Progress is one stage update for the network test UI. Done is the number of
// fully completed stages out of Total; Detail carries the latest measurement.
type Progress struct {
	Stage  string
	Label  string
	Detail string
	Done   int
	Total  int
	// Chain is an optional snapshot of the connection chain for live UI
	// updates. It is sent for the "connection", "idle" and "done" stages.
	Chain []ChainLink
	// Metrics are optional structured live values; the UI must not parse Detail
	// with regular expressions when these are present.
	Metrics *ProgressMetrics
}

// Config controls the bounded test. Zero values are filled by withDefaults.
type Config struct {
	Version string
	// OnProgress, when set, is called from Run's goroutine between stages.
	// Callers must not block the UI thread inside it.
	OnProgress func(Progress)

	PingTargets  []string
	PingCount    int
	PingInterval time.Duration
	ProbeTimeout time.Duration

	DNSTargets []string
	TCPTargets []string
	TCPTimeout time.Duration

	SpeedBaseURL           string
	DownloadChunkBytes     int64
	DownloadMinDuration    time.Duration
	DownloadMaxBytes       int64
	DownloadRequestTimeout time.Duration
	UploadChunkBytes       int64
	UploadMinDuration      time.Duration
	UploadMaxBytes         int64
	UploadRequestTimeout   time.Duration
	RecoveryTime           time.Duration
	SkipSpeed              bool

	IdleCount     int
	ProbeInterval time.Duration
	ProbeTarget   string
	Probe         ProbeFunc
	HTTPClient    *http.Client
	Resolver      *net.Resolver

	// Connection chain (B68). Zero values use the platform adapter/gateway
	// detection and a probe that tries ICMP and then TCP 53/80/443.
	NetworkInfo    NetworkInfoFunc
	GatewayProbe   GatewayProbeFunc
	GatewayTimeout time.Duration
}

func (c Config) withDefaults() Config {
	if c.Version == "" {
		c.Version = "dev"
	}
	if len(c.PingTargets) == 0 {
		c.PingTargets = []string{"1.5.4.1", "8.8.8.8", "9.9.9.9"}
	}
	if c.PingCount <= 0 {
		c.PingCount = 8
	}
	if c.PingInterval <= 0 {
		c.PingInterval = 250 * time.Millisecond
	}
	if c.ProbeTimeout <= 0 {
		c.ProbeTimeout = time.Second
	}
	if len(c.DNSTargets) == 0 {
		c.DNSTargets = []string{"ya.ru", "diagnorium.ru", "google.com"}
	}
	if len(c.TCPTargets) == 0 {
		c.TCPTargets = []string{"1.5.4.1:443", "ya.ru:443", "8.8.8.8:443"}
	}
	if c.TCPTimeout <= 0 {
		c.TCPTimeout = 4 * time.Second
	}
	if c.SpeedBaseURL == "" {
		c.SpeedBaseURL = "https://diagnorium.ru/netcheck"
	}
	if c.DownloadChunkBytes <= 0 {
		c.DownloadChunkBytes = 8 << 20
	}
	if c.DownloadMinDuration <= 0 {
		c.DownloadMinDuration = 3 * time.Second
	}
	if c.DownloadMaxBytes <= 0 {
		c.DownloadMaxBytes = 32 << 20
	}
	if c.DownloadRequestTimeout <= 0 {
		c.DownloadRequestTimeout = 15 * time.Second
	}
	if c.UploadChunkBytes <= 0 {
		c.UploadChunkBytes = 1 << 20
	}
	if c.UploadMinDuration <= 0 {
		c.UploadMinDuration = 2 * time.Second
	}
	if c.UploadMaxBytes <= 0 {
		c.UploadMaxBytes = 8 << 20
	}
	if c.UploadRequestTimeout <= 0 {
		c.UploadRequestTimeout = 15 * time.Second
	}
	if c.RecoveryTime <= 0 {
		c.RecoveryTime = time.Second
	}
	if c.IdleCount <= 0 {
		c.IdleCount = 6
	}
	if c.ProbeInterval <= 0 {
		c.ProbeInterval = 250 * time.Millisecond
	}
	if c.ProbeTarget == "" {
		c.ProbeTarget = "1.5.4.1"
	}
	if c.HTTPClient == nil {
		c.HTTPClient = &http.Client{}
	}
	if c.Resolver == nil {
		c.Resolver = net.DefaultResolver
	}
	if c.NetworkInfo == nil {
		c.NetworkInfo = platformNetworkInfo
	}
	if c.GatewayTimeout <= 0 {
		c.GatewayTimeout = 1500 * time.Millisecond
	}
	return c
}
