// Package updcheck implements Diagnorium's manual update check.
//
// The check fetches the static release manifest from the official website,
// validates it strictly and compares the published version with the installed
// one. It only reports whether a newer release is offered; it never downloads,
// executes or installs anything and never reads environment variables,
// command-line arguments or user settings. Network access happens only inside
// Check, which the GUI calls from a goroutine after the user explicitly presses
// the "Check for updates" button. Nothing in this package runs in the
// background or on startup.
//
// The production manifest URL is fixed in DefaultManifestURL. A test build may
// point Options.ManifestURL at another path on https://diagnorium.ru (for
// example /updates/gate.json), but no other host or scheme is accepted.
package updcheck
