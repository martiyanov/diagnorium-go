//go:build !windows

package sysload

import "time"

// Sampler is a no-op on non-Windows builds; the GUI is Windows-only.
type Sampler struct{}

// StartSampler exists so cross-platform tests compile.
func StartSampler(interval time.Duration) *Sampler { return &Sampler{} }

// Stop returns an empty series.
func (s *Sampler) Stop() ([]Sample, time.Duration) { return nil, 0 }
