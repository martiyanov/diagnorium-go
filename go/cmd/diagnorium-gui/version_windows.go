//go:build windows

package main

// appVersion is the installed application version shown in the UI and used
// for the manual update check. Release builds set this constant at build time
// together with the manifest; there is no runtime override.
const appVersion = "1.7.1"
