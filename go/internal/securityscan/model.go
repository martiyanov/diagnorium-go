// Package securityscan builds the optional Diagnorium "Расширенная проверка
// безопасности" report: services, kernel drivers, root certificates and
// network endpoints. It is read-only and never calls an antivirus engine or
// makes a network request. It does not assign a "safe/infected" verdict.
package securityscan

const SchemaVersion = "0.1"

const (
	moduleServices     = "security.services"
	moduleDrivers      = "security.drivers"
	moduleCertificates = "security.certificates"
	moduleEndpoints    = "security.endpoints"
)

// Report is the local JSON document behind the security report. It contains
// sensitive data (paths, addresses, certificate subjects) and must not be
// shared through the public quick-report flow.
type Report struct {
	SchemaVersion    string        `json:"schema_version"`
	GeneratedAtUTC   string        `json:"generated_at_utc"`
	GeneratedAtLocal string        `json:"generated_at_local"`
	DurationSec      float64       `json:"duration_sec"`
	Elevated         bool          `json:"elevated"`
	Modules          []Module      `json:"modules"`
	Services         []Service     `json:"services"`
	Drivers          []Driver      `json:"drivers"`
	Certificates     []Certificate `json:"certificates"`
	Endpoints        []Endpoint    `json:"endpoints"`
	Summary          Summary       `json:"summary"`
	Notes            []string      `json:"notes"`
}

// Module records what was checked and what was not. Status values:
// ok, partial, access_denied, timeout, unavailable, not_run.
type Module struct {
	ID         string   `json:"id"`
	Title      string   `json:"title"`
	Status     string   `json:"status"`
	DurationMS int64    `json:"duration_ms"`
	Count      int      `json:"count"`
	Error      string   `json:"error,omitempty"`
	Notes      []string `json:"notes,omitempty"`
}

type Service struct {
	Name            string `json:"name"`
	DisplayName     string `json:"display_name"`
	State           string `json:"state"`
	StartMode       string `json:"start_mode"`
	StartName       string `json:"start_name"`
	PathName        string `json:"path_name"`
	PathUnconfirmed bool   `json:"path_unconfirmed,omitempty"`
	ProcessID       uint32 `json:"process_id,omitempty"`
}

type Driver struct {
	Name            string `json:"name"`
	DisplayName     string `json:"display_name"`
	State           string `json:"state"`
	StartMode       string `json:"start_mode"`
	ServiceType     string `json:"service_type"`
	PathName        string `json:"path_name"`
	PathUnconfirmed bool   `json:"path_unconfirmed,omitempty"`
}

type Certificate struct {
	Store              string `json:"store"` // CurrentUser or LocalMachine
	Subject            string `json:"subject"`
	Issuer             string `json:"issuer"`
	Thumbprint         string `json:"thumbprint"`
	NotBefore          string `json:"not_before"` // YYYY-MM-DD
	NotAfter           string `json:"not_after"`  // YYYY-MM-DD
	FriendlyName       string `json:"friendly_name,omitempty"`
	SubjectIssuerMatch bool   `json:"subject_issuer_match"`
	HasPrivateKey      bool   `json:"has_private_key"`
}

type Endpoint struct {
	Protocol      string `json:"protocol"` // TCP or UDP
	Family        string `json:"family"`   // IPv4 or IPv6
	State         string `json:"state"`    // LISTENING, ESTABLISHED, ... or UDP
	LocalAddress  string `json:"local_address"`
	LocalPort     uint16 `json:"local_port"`
	RemoteAddress string `json:"remote_address,omitempty"`
	RemotePort    uint16 `json:"remote_port,omitempty"`
	PID           uint32 `json:"pid"`
	ProcessName   string `json:"process_name,omitempty"`
	ProcessPath   string `json:"process_path,omitempty"`
	PathStatus    string `json:"path_status"` // ok, access_denied, not_found, unavailable
}

type Summary struct {
	Services                  int `json:"services"`
	RunningServices           int `json:"running_services"`
	Drivers                   int `json:"drivers"`
	RunningDrivers            int `json:"running_drivers"`
	RootCertificates          int `json:"root_certificates"` // entries across both logical stores
	UniqueRootCertificates    int `json:"unique_root_certificates"`
	UserRootCertificates      int `json:"user_root_certificates"`
	MachineRootCertificates   int `json:"machine_root_certificates"`
	LongLivedRootCertificates int `json:"long_lived_root_certificates"`
	TCPListeners              int `json:"tcp_listeners"`
	TCPConnections            int `json:"tcp_connections"` // ESTABLISHED only
	TCPOtherStates            int `json:"tcp_other_states"`
	UDPEndpoints              int `json:"udp_endpoints"`
	UnknownProcessPaths       int `json:"unknown_process_paths"`
	ServicesOutsideWindows    int `json:"services_outside_windows"`
	DriversOutsideWindows     int `json:"drivers_outside_windows"`
}

// Progress is sent after each of the four P0 modules finishes.
type Progress struct {
	Done   int
	Total  int
	Module string
}

type Options struct {
	OnProgress func(Progress)
}
