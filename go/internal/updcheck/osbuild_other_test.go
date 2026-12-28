//go:build !windows

package updcheck

import "testing"

// TestCurrentOSBuildNonWindows verifies that the build number is unknown on
// non-Windows systems, so Check skips the Windows-specific min_os_build check.
func TestCurrentOSBuildNonWindows(t *testing.T) {
	if got := CurrentOSBuild(); got != 0 {
		t.Fatalf("CurrentOSBuild() = %d, want 0 on non-Windows", got)
	}
}
