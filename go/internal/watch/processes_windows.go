//go:build windows

package watch

import (
	"fmt"
	"math"
	"runtime"
	"sort"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

type procState struct {
	creation uint64
	cpuSec   float64
}

func filetimeRaw(ft windows.Filetime) uint64 {
	return uint64(ft.HighDateTime)<<32 | uint64(ft.LowDateTime)
}

// collectTopCPU returns up to five process names by CPU share. A process is
// only compared with itself (same PID and creation time), so PID reuse and
// newly started processes do not produce fake percentages.
func (c *winCollector) collectTopCPU() ([]ProcessSample, error) {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, fmt.Errorf("Toolhelp32: %w", err)
	}
	defer windows.CloseHandle(snap)

	now := time.Now()
	elapsed := 0.0
	if !c.lastProcAt.IsZero() {
		elapsed = now.Sub(c.lastProcAt).Seconds()
	}
	c.lastProcAt = now

	type delta struct {
		name string
		pid  int
		norm float64
	}
	next := make(map[int]procState, 128)
	var deltas []delta
	var pe windows.ProcessEntry32
	pe.Size = uint32(unsafe.Sizeof(pe))
	for err = windows.Process32First(snap, &pe); err == nil; err = windows.Process32Next(snap, &pe) {
		pid := int(pe.ProcessID)
		name := windows.UTF16ToString(pe.ExeFile[:])
		h, oerr := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
		if oerr != nil {
			continue
		}
		var creation, exit, kernel, user windows.Filetime
		terr := windows.GetProcessTimes(h, &creation, &exit, &kernel, &user)
		_ = windows.CloseHandle(h)
		if terr != nil {
			continue
		}
		raw := filetimeRaw(creation)
		cpuSec := float64(filetimeRaw(kernel)+filetimeRaw(user)) / 1e7
		next[pid] = procState{creation: raw, cpuSec: cpuSec}
		if elapsed <= 0 || c.prevProcs == nil {
			continue
		}
		prev, ok := c.prevProcs[pid]
		if !ok || prev.creation != raw {
			continue
		}
		d := cpuSec - prev.cpuSec
		if d <= 0 {
			continue
		}
		logical := c.logicalCPUs
		if logical < 1 {
			logical = runtime.NumCPU()
		}
		norm := d / elapsed * 100 / float64(logical)
		deltas = append(deltas, delta{name: name, pid: pid, norm: norm})
	}
	c.prevProcs = next
	if elapsed <= 0 {
		return nil, nil
	}
	sort.SliceStable(deltas, func(i, j int) bool {
		if deltas[i].norm != deltas[j].norm {
			return deltas[i].norm > deltas[j].norm
		}
		return deltas[i].name < deltas[j].name
	})
	if len(deltas) > 5 {
		deltas = deltas[:5]
	}
	out := make([]ProcessSample, 0, len(deltas))
	for _, d := range deltas {
		out = append(out, ProcessSample{
			Name: d.name, PID: d.pid,
			CPUPercent: math.Round(d.norm*10) / 10,
		})
	}
	return out, nil
}
