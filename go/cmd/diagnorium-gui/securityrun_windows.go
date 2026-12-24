//go:build windows

package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/martiyanov/diagnorium-go/internal/securityscan"
	"golang.org/x/sys/windows"
)

const securityWorkerTimeout = 120 * time.Second

// createSecurityJob creates a Job Object that kills the whole process tree
// (including the child's PowerShell) when its last handle closes, or when the
// process is terminated. No ActiveProcessLimit is set: the collector child
// legitimately starts PowerShell for the certificate stores.
func createSecurityJob() (windows.Handle, error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return 0, fmt.Errorf("CreateJobObject: %w", err)
	}
	var limits windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE |
		windows.JOB_OBJECT_LIMIT_DIE_ON_UNHANDLED_EXCEPTION
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits))); err != nil {
		windows.CloseHandle(job)
		return 0, fmt.Errorf("SetInformationJobObject: %w", err)
	}
	return job, nil
}

func assignSecurityJob(job windows.Handle, pid int) error {
	h, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return fmt.Errorf("OpenProcess for job: %w", err)
	}
	defer windows.CloseHandle(h)
	if err := windows.AssignProcessToJobObject(job, h); err != nil {
		return fmt.Errorf("AssignProcessToJobObject: %w", err)
	}
	return nil
}

// runSecurityChild is the isolated collector: --security-run -out FILE.
// Progress lines "P done total" go to stderr; the JSON report to the file.
// Running in a child means cancelling a hung WMI call can terminate the whole
// process instead of leaving an unkillable goroutine in the GUI.
func runSecurityChild(args []string) int {
	fs := flag.NewFlagSet("diagnorium --security-run", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	out := fs.String("out", "", "temporary security report path")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *out == "" || fs.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "usage: diagnorium --security-run -out FILE")
		return 2
	}
	report, err := securityscan.Run(context.Background(), securityscan.Options{
		OnProgress: func(p securityscan.Progress) {
			fmt.Fprintf(os.Stderr, "P %d %d\n", p.Done, p.Total)
		},
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "security scan: "+err.Error())
		return 1
	}
	data, err := json.Marshal(report)
	if err != nil {
		fmt.Fprintln(os.Stderr, "encode security report: "+err.Error())
		return 1
	}
	if err := os.WriteFile(*out, data, 0o600); err != nil {
		fmt.Fprintln(os.Stderr, "write security report: "+err.Error())
		return 1
	}
	return 0
}

// runSecurityWorker starts the isolated collector, forwards its progress lines
// to onProgress and returns the parsed report. CommandContext kills the child on
// cancellation/timeout, so no WMI call outlives the scan. Shared by the
// experimental WebView2 UI and the default native Walk UI.
func runSecurityWorker(ctx context.Context, onProgress func(done, total int)) (*securityscan.Report, error) {
	timeout := securityWorkerTimeout
	if v := os.Getenv("DIAGNORIUM_SECURITY_TIMEOUT_MS"); v != "" {
		if ms, e := strconv.Atoi(v); e == nil && ms > 0 {
			timeout = time.Duration(ms) * time.Millisecond
		}
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	job, err := createSecurityJob()
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(job)

	exe, err := os.Executable()
	if err != nil {
		return nil, fmt.Errorf("find executable: %w", err)
	}
	tmp, err := os.CreateTemp("", "diagnorium-security-*.json")
	if err != nil {
		return nil, fmt.Errorf("temp security report: %w", err)
	}
	path := tmp.Name()
	_ = tmp.Close()
	defer os.Remove(path)

	cmd := exec.CommandContext(ctx, exe, "--security-run", "-out", path)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return nil, fmt.Errorf("security worker stderr: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start security worker: %w", err)
	}
	if err := assignSecurityJob(job, cmd.Process.Pid); err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return nil, err
	}

	waitCh := make(chan error, 1)
	go func() {
		scanner := bufio.NewScanner(stderr)
		scanner.Buffer(make([]byte, 0, 4096), 64*1024)
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			var done, total int
			if strings.HasPrefix(line, "P ") && len(line) < 32 && func() bool {
				_, e := fmt.Sscanf(line, "P %d %d", &done, &total)
				return e == nil && total > 0
			}() {
				if onProgress != nil {
					onProgress(done, total)
				}
			}
		}
		waitCh <- cmd.Wait()
	}()

	waitErr := <-waitCh
	if ctxErr := ctx.Err(); ctxErr != nil {
		if errors.Is(ctxErr, context.DeadlineExceeded) {
			return nil, ctxErr
		}
		return nil, ctxErr
	}
	if waitErr != nil {
		return nil, fmt.Errorf("security worker: %w", waitErr)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read security worker report: %w", err)
	}
	var report securityscan.Report
	if err := json.Unmarshal(data, &report); err != nil {
		return nil, fmt.Errorf("decode security worker report: %w", err)
	}
	return &report, nil
}
