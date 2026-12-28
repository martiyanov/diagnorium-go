package updcheck

import (
	"errors"
	"time"
)

const (
	// DefaultManifestURL is the production update manifest. The package never
	// overrides it from the environment, command line or settings; production
	// builds always use this address. A test build may pass another path on
	// the same official host through Options.ManifestURL.
	DefaultManifestURL = "https://diagnorium.ru/updates/stable.json"

	// MaxManifestBytes is the largest manifest body accepted from the network
	// (64 KiB). A larger body is rejected without reading more than this many
	// bytes plus one.
	MaxManifestBytes = 64 << 10

	// DefaultTimeout bounds the whole check (request, response headers and body
	// read) when the caller's http.Client has no smaller timeout.
	DefaultTimeout = 8 * time.Second

	// ManifestSchemaVersion is the only manifest schema version accepted.
	ManifestSchemaVersion = 1

	// ManifestChannel is the only update channel accepted.
	ManifestChannel = "stable"
)

// Artifact keys required in Manifest.Artifacts.
const (
	ArtifactEXE = "exe"
	ArtifactZIP = "zip"
	ArtifactCLI = "cli"
)

// Values allowed in Manifest.Status.
const (
	StatusActive = "active"
	StatusYanked = "yanked"
)

// Values of Result.State. The GUI maps them to its own localized messages;
// Result.Message is a neutral technical reason for logs and is not meant to be
// shown to the user as-is.
const (
	// StateAvailable means the manifest offers a version newer than the
	// installed one, is active, is not withheld and is compatible with the OS.
	StateAvailable = "available"
	// StateUpToDate means the installed version is the latest one or newer
	// (no downgrade is ever offered).
	StateUpToDate = "up_to_date"
	// StateRevoked means the installed version is listed in revoked_versions
	// of the manifest. Checked before any version comparison.
	StateRevoked = "revoked"
	// StateWithdrawn means the manifest status is "yanked" or the published
	// version itself is listed in revoked_versions.
	StateWithdrawn = "withdrawn"
	// StateUnsupported means Windows is older than min_os_build. Only checked
	// when the installed build number is known (greater than zero).
	StateUnsupported = "unsupported"
	// StateOffline means the request did not complete: DNS, TCP, TLS, timeout,
	// cancellation, a body read error or another transport failure.
	StateOffline = "offline"
	// StateError means the input was invalid or the server answered with a
	// non-200 status, an oversized body, broken JSON or an invalid manifest.
	StateError = "error"
)

// Sentinel errors wrapped by the package. Result.Message contains the full
// text; callers that need to branch on a cause can use errors.Is.
var (
	// ErrInvalidVersion reports a version string that is not strict SemVer
	// (or not a stable X.Y.Z release where the manifest requires one).
	ErrInvalidVersion = errors.New("updcheck: invalid version")
	// ErrInvalidManifest reports a manifest that failed schema validation.
	ErrInvalidManifest = errors.New("updcheck: invalid manifest")
	// ErrUnsafeURL reports a URL that is not an allowed official HTTPS URL.
	ErrUnsafeURL = errors.New("updcheck: unsafe URL")
	// ErrManifestTooLarge reports a manifest body or Content-Length above
	// MaxManifestBytes.
	ErrManifestTooLarge = errors.New("updcheck: manifest exceeds size limit")
)
