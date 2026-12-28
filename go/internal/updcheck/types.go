package updcheck

import "net/http"

// Artifact describes one downloadable release file. The update check only
// checks and reports metadata; it never downloads or executes the file.
type Artifact struct {
	URL    string `json:"url"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

// Manifest is the validated release manifest published at
// DefaultManifestURL. Unknown JSON fields are ignored for forward
// compatibility; unknown artifact keys are dropped.
type Manifest struct {
	SchemaVersion   int                 `json:"schema_version"`
	Version         string              `json:"version"`
	ReleaseDate     string              `json:"release_date"`
	Channel         string              `json:"channel"`
	Status          string              `json:"status"`
	MinOSBuild      int                 `json:"min_os_build"`
	Architecture    string              `json:"architecture"`
	DownloadPage    string              `json:"download_page"`
	NotesURL        string              `json:"notes_url"`
	Artifacts       map[string]Artifact `json:"artifacts"`
	RevokedVersions []string            `json:"revoked_versions"`
}

// Result is the outcome of one Check call.
//
// State is one of the State* constants. InstalledVersion echoes the requested
// current version. LatestVersion, ReleaseDate and MinOSBuild are filled from
// the manifest once it has been fetched and validated; they stay zero for
// "offline" and "error" results. Message is a short neutral technical reason
// for logs and debugging, not user-facing text: the GUI owns localization and
// wording.
type Result struct {
	State            string `json:"state"`
	InstalledVersion string `json:"installed_version"`
	LatestVersion    string `json:"latest_version"`
	ReleaseDate      string `json:"release_date"`
	MinOSBuild       int    `json:"min_os_build"`
	Message          string `json:"message"`
}

// Options configures one Check call.
type Options struct {
	// ManifestURL is the manifest to fetch. Empty means DefaultManifestURL.
	// Only https://diagnorium.ru/... URLs are accepted; production GUI code
	// leaves this empty and a test build may point at /updates/gate.json.
	ManifestURL string

	// CurrentVersion is the installed version as strict SemVer without a
	// leading "v", for example "1.7.0". It is required; an invalid value
	// yields StateError without any network request.
	CurrentVersion string

	// OSBuild is the installed Windows build number, for example from
	// CurrentOSBuild(). A value less than or equal to zero means "unknown"
	// and skips the min_os_build check; this is always the case on
	// non-Windows systems.
	OSBuild int

	// Client is an optional HTTP client. Check clones it and never mutates
	// it. Redirects are always disabled, even if Client has a custom
	// CheckRedirect. The whole check is bounded by DefaultTimeout unless
	// Client.Timeout is smaller, in which case the smaller timeout is used.
	Client *http.Client
}
