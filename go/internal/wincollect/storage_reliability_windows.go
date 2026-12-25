//go:build windows

package wincollect

import (
	"context"
	"encoding/json"
	"os/exec"
	"strings"
	"syscall"
	"time"

	"github.com/martiyanov/diagnorium-go/internal/reportmodel"
	"golang.org/x/sys/windows"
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
	// No console flash from the GUI; let CommandContext terminate the helper,
	// and bound the wait for inherited pipes so a stuck child cannot leak.
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	cmd.WaitDelay = 2 * time.Second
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
	enrichDisksWithReliability(disks, rels)
}
