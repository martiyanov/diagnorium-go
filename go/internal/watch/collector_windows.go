//go:build windows

package watch

import (
	"fmt"
	"math"
	"os"
	"runtime"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	modKernel32Watch        = windows.NewLazySystemDLL("kernel32.dll")
	procGetSystemTimesWatch = modKernel32Watch.NewProc("GetSystemTimes")
	procGlobalMemoryWatch   = modKernel32Watch.NewProc("GlobalMemoryStatusEx")
)

type systemTimes struct {
	idle, kernel, user uint64
}

type winCollector struct {
	logicalCPUs int

	prevSys systemTimes
	haveSys bool

	prevProcs  map[int]procState
	lastProcAt time.Time

	pdh       *pdhQuery
	pdhWarned bool
	sysDrive  string
}

// NewCollector returns the Windows collector. PDH may be unavailable on a
// locked-down system; collection continues with CPU/RAM/process metrics and
// exposes the reason in Sample.Problems.
func NewCollector() Collector {
	return &winCollector{
		logicalCPUs: runtime.NumCPU(),
		pdh:         newPDHQuery(),
		sysDrive:    systemDriveRoot(),
	}
}

// Supported reports whether real collection is implemented on this platform.
func Supported() bool { return true }

func systemDriveRoot() string {
	d := strings.TrimSpace(os.Getenv("SystemDrive"))
	if d == "" {
		d = "C:"
	}
	if !strings.HasSuffix(d, `\`) {
		d += `\`
	}
	return d
}

func rawFT(ft windows.Filetime) uint64 {
	return uint64(ft.HighDateTime)<<32 | uint64(ft.LowDateTime)
}

func readSystemTimes() (systemTimes, error) {
	var idle, kernel, user windows.Filetime
	r, _, e := procGetSystemTimesWatch.Call(
		uintptr(unsafe.Pointer(&idle)),
		uintptr(unsafe.Pointer(&kernel)),
		uintptr(unsafe.Pointer(&user)),
	)
	if r == 0 {
		if e != nil && e != windows.Errno(0) {
			return systemTimes{}, e
		}
		return systemTimes{}, fmt.Errorf("%s", tr("GetSystemTimes вернул 0", "GetSystemTimes returned 0"))
	}
	return systemTimes{idle: rawFT(idle), kernel: rawFT(kernel), user: rawFT(user)}, nil
}

type memoryStatusEx struct {
	Length               uint32
	MemoryLoad           uint32
	TotalPhys            uint64
	AvailPhys            uint64
	TotalPageFile        uint64
	AvailPageFile        uint64
	TotalVirtual         uint64
	AvailVirtual         uint64
	AvailExtendedVirtual uint64
}

func readMemory() (memoryStatusEx, error) {
	var m memoryStatusEx
	m.Length = uint32(unsafe.Sizeof(m))
	r, _, e := procGlobalMemoryWatch.Call(uintptr(unsafe.Pointer(&m)))
	if r == 0 {
		if e != nil && e != windows.Errno(0) {
			return m, e
		}
		return m, fmt.Errorf("%s", tr("GlobalMemoryStatusEx вернул 0", "GlobalMemoryStatusEx returned 0"))
	}
	return m, nil
}

func (c *winCollector) Collect() (Sample, error) {
	now := time.Now().UTC()
	s := Sample{Time: now}
	var problems []string

	// CPU: kernel time includes idle time. Compare deltas, not absolute values.
	if st, err := readSystemTimes(); err != nil {
		problems = append(problems, "CPU: "+err.Error())
	} else {
		if c.haveSys {
			di := st.idle - c.prevSys.idle
			dk := st.kernel - c.prevSys.kernel
			du := st.user - c.prevSys.user
			if st.idle >= c.prevSys.idle && st.kernel >= c.prevSys.kernel && st.user >= c.prevSys.user {
				total := dk + du
				if total > 0 && di <= total {
					v := 100 * float64(total-di) / float64(total)
					if v < 0 {
						v = 0
					}
					if v > 100 {
						v = 100
					}
					s.CPUPercent = valuePtr(math.Round(v*10) / 10)
				}
			}
		}
		c.prevSys = st
		c.haveSys = true
	}

	if m, err := readMemory(); err != nil {
		problems = append(problems, tr("Память: ", "Memory: ")+err.Error())
	} else {
		s.MemoryTotalMB = valuePtr(math.Round(float64(m.TotalPhys)/(1<<20)*10) / 10)
		s.MemoryAvailableMB = valuePtr(math.Round(float64(m.AvailPhys)/(1<<20)*10) / 10)
		s.MemoryLoadPercent = valuePtr(float64(m.MemoryLoad))
		if m.TotalPageFile > 0 {
			committed := m.TotalPageFile - m.AvailPageFile
			s.CommitLimitMB = valuePtr(math.Round(float64(m.TotalPageFile)/(1<<20)*10) / 10)
			s.CommitTotalMB = valuePtr(math.Round(float64(committed)/(1<<20)*10) / 10)
			s.CommitPercent = valuePtr(math.Round(float64(committed)/float64(m.TotalPageFile)*1000) / 10)
		}
	}

	// System drive free space.
	root, _ := windows.UTF16PtrFromString(c.sysDrive)
	var freeAvail, totalBytes, totalFree uint64
	if root != nil {
		if err := windows.GetDiskFreeSpaceEx(root, &freeAvail, &totalBytes, &totalFree); err != nil {
			problems = append(problems, tr("Свободное место: ", "Free space: ")+err.Error())
		} else if totalBytes > 0 {
			s.SystemDriveFreePct = valuePtr(math.Round(float64(totalFree)/float64(totalBytes)*1000) / 10)
		}
	}

	// Disk/paging performance counters. A missing PDH query is not fatal.
	pd := c.pdh.collect()
	s.DiskLatencyMs = pd.DiskLatencyMs
	s.DiskQueue = pd.DiskQueue
	s.DiskReadBytesPerSec = pd.DiskReadBytesPerSec
	s.DiskWriteBytesPerSec = pd.DiskWriteBytesPerSec
	s.PagesInputPerSec = pd.PagesInputPerSec
	if c.pdh.lastErr != "" && !c.pdhWarned {
		problems = append(problems, c.pdh.lastErr)
		c.pdhWarned = true
	} else if c.pdh.lastErr == "" {
		c.pdhWarned = false
	}

	// Top processes need a previous CPU snapshot; the first sample stores only
	// baselines, so no fake 0% rows are emitted.
	if top, err := c.collectTopCPU(); err != nil {
		problems = append(problems, tr("Процессы: ", "Processes: ")+err.Error())
	} else {
		s.TopCPU = top
	}
	if len(problems) > 0 {
		s.Problems = problems
	}
	return s, nil
}

func (c *winCollector) Reset() {
	c.haveSys = false
	c.prevSys = systemTimes{}
	c.prevProcs = nil
	c.lastProcAt = time.Time{}
	c.pdhWarned = false
	c.pdh.reset()
}

func (c *winCollector) Close() error {
	if c.pdh != nil {
		c.pdh.close()
	}
	return nil
}
