//go:build windows

package wincollect

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const workerMemoryLimit = 256 * 1024 * 1024

func moduleRunner(id string) (func(context.Context) (any, error), bool) {
	runners := map[string]func(context.Context) (any, error){
		"system.model":        runSystem,
		"bios.summary":        runBIOS,
		"os.summary":          runOS,
		"cpu.summary":         runCPU,
		"memory.usage":        runMemory,
		"gpu.summary":         runGPU,
		"volumes.summary":     runVolumes,
		"storage.health":      runStorage,
		"startup.inventory":   runStartup,
		"processes.snapshot":  runProcesses,
		"events.summary":      runEvents,
		"drivers.display_net": runDrivers,
		"security.antivirus":  runAntivirus,
		"thermal.acpi":        runThermal,
		"battery.health":      runBattery,
		"cleanup.sizes":       runCleanup,
	}
	runner, ok := runners[id]
	return runner, ok
}

// RunModule is the in-worker entry point. It never starts another worker.
func RunModule(ctx context.Context, id string) (any, error) {
	runner, ok := moduleRunner(id)
	if !ok {
		return nil, fmt.Errorf("unknown module id %q", id)
	}
	return runner(ctx)
}

func createWorkerJob() (windows.Handle, error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return 0, fmt.Errorf("CreateJobObject: %w", err)
	}
	var limits windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE |
		windows.JOB_OBJECT_LIMIT_PROCESS_MEMORY |
		windows.JOB_OBJECT_LIMIT_ACTIVE_PROCESS |
		windows.JOB_OBJECT_LIMIT_DIE_ON_UNHANDLED_EXCEPTION
	limits.BasicLimitInformation.ActiveProcessLimit = 1
	limits.ProcessMemoryLimit = workerMemoryLimit
	if _, err := windows.SetInformationJobObject(
		job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits)),
	); err != nil {
		windows.CloseHandle(job)
		return 0, fmt.Errorf("SetInformationJobObject: %w", err)
	}
	return job, nil
}

func runModuleIsolated(ctx context.Context, id string) (any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	exe, err := os.Executable()
	if err != nil {
		return nil, fmt.Errorf("resolve executable: %w", err)
	}
	tmpDir, err := os.MkdirTemp("", "diagnorium-worker-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmpDir)
	outPath := filepath.Join(tmpDir, "result.json")

	job, err := createWorkerJob()
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(job)

	cmd := exec.Command(exe, "--worker", "-module", id, "-out", outPath)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("worker stdin: %w", err)
	}
	if err := cmd.Start(); err != nil {
		stdin.Close()
		return nil, fmt.Errorf("start worker: %w", err)
	}
	processHandle, err := windows.OpenProcess(
		windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE|windows.PROCESS_QUERY_LIMITED_INFORMATION,
		false, uint32(cmd.Process.Pid),
	)
	if err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return nil, fmt.Errorf("OpenProcess: %w", err)
	}
	assignErr := windows.AssignProcessToJobObject(job, processHandle)
	windows.CloseHandle(processHandle)
	if assignErr != nil {
		stdin.Close()
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return nil, fmt.Errorf("AssignProcessToJobObject: %w", assignErr)
	}
	if err := ctx.Err(); err != nil {
		stdin.Close()
		_ = windows.TerminateJobObject(job, 1)
		_ = cmd.Wait()
		return nil, err
	}
	if _, err := stdin.Write([]byte{1}); err != nil {
		stdin.Close()
		_ = windows.TerminateJobObject(job, 1)
		_ = cmd.Wait()
		return nil, fmt.Errorf("release worker: %w", err)
	}
	stdin.Close()

	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case <-ctx.Done():
		_ = windows.TerminateJobObject(job, 1)
		<-done
		return nil, ctx.Err()
	case waitErr := <-done:
		data, readErr := os.ReadFile(outPath)
		if readErr != nil {
			if waitErr != nil {
				return nil, fmt.Errorf("worker exited: %w", waitErr)
			}
			return nil, fmt.Errorf("read worker result: %w", readErr)
		}
		env, decodeErr := DecodeWorkerEnvelope(data)
		if decodeErr != nil {
			return nil, fmt.Errorf("decode worker envelope: %w", decodeErr)
		}
		if !env.OK {
			if env.Error == "" {
				return nil, errors.New("worker failed without detail")
			}
			return nil, errors.New(env.Error)
		}
		if env.ID != id {
			return nil, fmt.Errorf("worker returned module %q, expected %q", env.ID, id)
		}
		value, valueErr := DecodeModuleValue(id, env.Value)
		if valueErr != nil {
			return nil, fmt.Errorf("decode worker value: %w", valueErr)
		}
		// The job-limited worker cannot spawn child processes, so the powercfg
		// XML fallback for the battery module runs here, in the parent process,
		// right after the worker result arrives (only when a battery is present
		// and root\wmi/Win32_Battery did not provide design/full capacity).
		if id == "battery.health" {
			value, valueErr = enrichBatteryFallback(ctx, value)
			if valueErr != nil {
				return nil, valueErr
			}
		}
		return value, nil
	}
}
