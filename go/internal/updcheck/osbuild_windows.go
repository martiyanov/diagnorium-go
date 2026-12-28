//go:build windows

package updcheck

import (
	"strconv"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows/registry"
)

const windowsCurrentVersionKey = `SOFTWARE\Microsoft\Windows NT\CurrentVersion`

// CurrentOSBuild returns the installed Windows build number, for example
// 19045 for Windows 10 22H2 or 22631 for Windows 11 23H2.
//
// It reads CurrentBuildNumber (or the DWORD CurrentBuild) from the 64-bit
// view of HKLM\SOFTWARE\Microsoft\Windows NT\CurrentVersion and falls back to
// ntdll!RtlGetVersion, which is not subject to registry virtualization or
// compatibility shims. If neither source yields a plausible build, it returns
// 0 and Check skips the min_os_build comparison.
func CurrentOSBuild() int {
	if build := registryOSBuild(); build > 0 {
		return build
	}
	if build := rtlGetVersionBuild(); build > 0 {
		return build
	}
	return 0
}

func registryOSBuild() int {
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, windowsCurrentVersionKey, registry.QUERY_VALUE|registry.WOW64_64KEY)
	if err != nil {
		return 0
	}
	defer key.Close()

	if s, _, err := key.GetStringValue("CurrentBuildNumber"); err == nil {
		if n, err := strconv.Atoi(strings.TrimSpace(s)); err == nil && plausibleOSBuild(n) {
			return n
		}
	}
	if v, _, err := key.GetIntegerValue("CurrentBuild"); err == nil {
		if n := int(v); plausibleOSBuild(n) {
			return n
		}
	}
	return 0
}

// plausibleOSBuild guards against corrupted registry data; Windows build
// numbers are positive and far below one million.
func plausibleOSBuild(n int) bool {
	return n > 0 && n <= 1_000_000
}

// rtlOSVersionInfoExW mirrors RTL_OSVERSIONINFOEXW from winternl.h. Only
// dwBuildNumber is used, but the full structure is declared so RtlGetVersion
// can fill it in place.
type rtlOSVersionInfoExW struct {
	dwOSVersionInfoSize uint32
	dwMajorVersion      uint32
	dwMinorVersion      uint32
	dwBuildNumber       uint32
	dwPlatformID        uint32
	szCSDVersion        [128]uint16
	dwServicePackMajor  uint16
	dwServicePackMinor  uint16
	wSuiteMask          uint16
	wProductType        byte
	wReserved           byte
}

var (
	ntdllModule       = syscall.NewLazyDLL("ntdll.dll")
	rtlGetVersionProc = ntdllModule.NewProc("RtlGetVersion")
)

func rtlGetVersionBuild() int {
	info := rtlOSVersionInfoExW{dwOSVersionInfoSize: uint32(unsafe.Sizeof(rtlOSVersionInfoExW{}))}
	// RtlGetVersion returns NTSTATUS; 0 (STATUS_SUCCESS) means success.
	if status, _, _ := rtlGetVersionProc.Call(uintptr(unsafe.Pointer(&info))); status != 0 {
		return 0
	}
	if n := int(info.dwBuildNumber); plausibleOSBuild(n) {
		return n
	}
	return 0
}
