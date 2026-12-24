package wincollect

import (
	"math"
	"sort"
	"strings"

	"github.com/martiyanov/diagnorium-go/internal/reportmodel"
)

// processCPUSample is one process' cumulative CPU time at the start or end of
// the sampling window. CPUSeconds includes user and kernel time.
type processCPUSample struct {
	PID        int
	Name       string
	CPUSeconds float64
}

// topProcessCPU turns two cumulative snapshots into average CPU usage over the
// elapsed wall-clock window. Processes are grouped by image name (so several
// chrome.exe processes become one "chrome.exe" entry); CPUPercentRaw can exceed
// 100% for a multithreaded program and CPUPercentNormalized is the share of all
// logical processors, matching Task Manager's CPU column.
func topProcessCPU(before, after []processCPUSample, elapsedSeconds float64, logicalProcessors, limit int) []reportmodel.ProcessCPU {
	if elapsedSeconds <= 0 || limit <= 0 {
		return nil
	}
	if logicalProcessors < 1 {
		logicalProcessors = 1
	}
	prev := make(map[int]processCPUSample, len(before))
	for _, s := range before {
		prev[s.PID] = s
	}
	type agg struct {
		name     string
		pid      int
		raw      float64
		norm     float64
		maxDelta float64
	}
	byName := make(map[string]*agg)
	for _, now := range after {
		name := strings.TrimSpace(now.Name)
		if name == "" {
			continue
		}
		was, ok := prev[now.PID]
		if !ok {
			continue // a process that started during the window has no full-window delta
		}
		delta := now.CPUSeconds - was.CPUSeconds
		if delta <= 0 {
			continue
		}
		key := strings.ToLower(name)
		a := byName[key]
		if a == nil {
			a = &agg{name: name, pid: now.PID}
			byName[key] = a
		}
		raw := delta / elapsedSeconds * 100
		a.raw += raw
		a.norm += raw / float64(logicalProcessors)
		if delta > a.maxDelta {
			a.maxDelta = delta
			a.pid = now.PID
		}
	}
	list := make([]*agg, 0, len(byName))
	for _, a := range byName {
		if a.raw <= 0 {
			continue
		}
		list = append(list, a)
	}
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].norm != list[j].norm {
			return list[i].norm > list[j].norm
		}
		return list[i].name < list[j].name
	})
	if len(list) > limit {
		list = list[:limit]
	}
	out := make([]reportmodel.ProcessCPU, 0, len(list))
	for _, a := range list {
		raw := math.Round(a.raw*10) / 10
		norm := math.Round(a.norm*10) / 10
		out = append(out, reportmodel.ProcessCPU{
			Name: a.name, PID: a.pid,
			CPUPercentRaw: &raw, CPUPercentNormalized: &norm,
		})
	}
	return out
}
