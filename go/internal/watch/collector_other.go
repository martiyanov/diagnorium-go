//go:build !windows

package watch

import "errors"

type unsupportedCollector struct{}

func (unsupportedCollector) Collect() (Sample, error) {
	return Sample{}, errors.New(tr("watch: сбор метрик доступен только в Windows", "watch: metrics collection is available on Windows only"))
}
func (unsupportedCollector) Reset()       {}
func (unsupportedCollector) Close() error { return nil }

// NewCollector returns an unavailable collector on non-Windows builds; unit
// tests use fake collectors, and the tray/CLI watch modes are Windows-only.
func NewCollector() Collector { return unsupportedCollector{} }

// Supported reports whether real collection is implemented on this platform.
func Supported() bool { return false }
