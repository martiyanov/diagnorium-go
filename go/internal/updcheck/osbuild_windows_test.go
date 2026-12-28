//go:build windows

package updcheck

import "testing"

// TestCurrentOSBuildWindows runs on the Windows gate: the build number must be
// detected from the registry or RtlGetVersion and fall in a plausible range.
func TestCurrentOSBuildWindows(t *testing.T) {
	got := CurrentOSBuild()
	if got <= 0 || got > 1_000_000 {
		t.Fatalf("CurrentOSBuild() = %d, want a plausible Windows build number", got)
	}
}

func TestPlausibleOSBuild(t *testing.T) {
	for _, n := range []int{-1, 0, 1_000_001} {
		if plausibleOSBuild(n) {
			t.Errorf("plausibleOSBuild(%d) = true, want false", n)
		}
	}
	for _, n := range []int{1, 19045, 22631, 26100, 1_000_000} {
		if !plausibleOSBuild(n) {
			t.Errorf("plausibleOSBuild(%d) = false, want true", n)
		}
	}
}
