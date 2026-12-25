//go:build windows

package wincollect

import (
	"context"
	"encoding/json"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/martiyanov/diagnorium-go/internal/reportmodel"
)

// collectStorageReliability uses the official Storage cmdlet. The underlying
// MSFT_StorageReliabilityCounter class is not enumerable via plain WQL (it
// returns 0 rows); Get-PhysicalDisk | Get-StorageReliabilityCounter is the
// documented read-only path and needs no extra libraries or admin rights.
func collectStorageReliability(ctx context.Context) ([]storageReliability, error) {
	cctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	script := `$rows = @(Get-PhysicalDisk | Get-StorageReliabilityCounter | Select-Object DeviceId,Wear,PowerOnHours,Temperature,ReadErrorsTotal,ReadErrorsCorrected,ReadErrorsUncorrected,WriteErrorsTotal,WriteErrorsCorrected,WriteErrorsUncorrected,ReadLatencyMax,WriteLatencyMax,StartStopCycleCount); ConvertTo-Json -InputObject $rows -Compress`
	cmd := exec.CommandContext(cctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-Command", script)
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	txt := strings.TrimSpace(string(out))
	if txt == "" || txt == "null" {
		return nil, nil
	}
	var rows []storageReliability
	if err := json.Unmarshal([]byte(txt), &rows); err != nil {
		// A single object is not an array; wrap it.
		var one storageReliability
		if err2 := json.Unmarshal([]byte(txt), &one); err2 == nil {
			return []storageReliability{one}, nil
		}
		return nil, err
	}
	return rows, nil
}

// EnrichStorageReliability adds official Storage reliability counters to disks
// already collected by the isolated worker. Call it from the main process
// (RunQuick), where spawning the built-in PowerShell cmdlet is permitted.
func EnrichStorageReliability(ctx context.Context, disks []reportmodel.Disk) {
	if len(disks) == 0 {
		return
	}
	rels, err := collectStorageReliability(ctx)
	if err != nil || len(rels) == 0 {
		return
	}
	relByID := make(map[string]storageReliability, len(rels))
	for _, r := range rels {
		relByID[strings.TrimSpace(r.DeviceId)] = r
	}
	// MSFT_PhysicalDisk rows and Get-StorageReliabilityCounter are returned in
	// the same physical-disk order; DeviceId is 0..N. Apply by DeviceId if it
	// parses into the slice index, otherwise by order.
	for i := range disks {
		rel, ok := relByID[strconv.Itoa(i)]
		if !ok {
			// fall back to the i-th reliability row (same enumeration order)
			if i < len(rels) {
				rel, ok = rels[i], true
			}
		}
		if ok {
			applyStorageReliability(&disks[i], rel)
		}
	}
}
