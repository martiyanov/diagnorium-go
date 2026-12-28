//go:build !windows

package updcheck

// CurrentOSBuild returns 0 on non-Windows systems. A zero build means the
// installed OS build is unknown, so the min_os_build check is skipped.
func CurrentOSBuild() int {
	return 0
}
