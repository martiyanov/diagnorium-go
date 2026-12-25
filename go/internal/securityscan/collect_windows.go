//go:build windows

package securityscan

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/martiyanov/diagnorium-go/internal/applang"
	"github.com/yusufpapurcu/wmi"
	"golang.org/x/sys/windows"
)

func Supported() bool { return true }

// Run executes the four P0 modules sequentially. Every module is bounded and
// records its own status; a failure in one module does not hide the others.
func Run(ctx context.Context, opts Options) (*Report, error) {
	started := time.Now()
	r := &Report{
		SchemaVersion:    SchemaVersion,
		GeneratedAtUTC:   time.Now().UTC().Format(time.RFC3339),
		GeneratedAtLocal: time.Now().Format(generatedAtLayout()),
		Elevated:         windows.GetCurrentProcessToken().IsElevated(),
	}
	const total = 4
	done := 0
	announce := func(id string) {
		done++
		if opts.OnProgress != nil {
			opts.OnProgress(Progress{Done: done, Total: total, Module: id})
		}
	}

	// 1. Services.
	start := time.Now()
	cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	services, err := collectServices(cctx)
	cancel()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	r.Services = services
	r.Modules = append(r.Modules, moduleResult(moduleServices, tr("Службы Windows", "Windows services"), start, len(services), err, nil))
	announce(moduleServices)

	// 2. Kernel/system drivers.
	start = time.Now()
	cctx, cancel = context.WithTimeout(ctx, 30*time.Second)
	drivers, err := collectDrivers(cctx)
	cancel()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	r.Drivers = drivers
	r.Modules = append(r.Modules, moduleResult(moduleDrivers, tr("Системные драйверы", "System drivers"), start, len(drivers), err, nil))
	announce(moduleDrivers)

	// 3. Trusted root certificates.
	start = time.Now()
	cctx, cancel = context.WithTimeout(ctx, 30*time.Second)
	certs, certNotes, err := collectCertificates(cctx)
	cancel()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	r.Certificates = certs
	certNotes = append(certNotes, tr("Читались только хранилища Root (CurrentUser и LocalMachine); закрытые ключи не читаются.", "Only the Root stores (CurrentUser and LocalMachine) were read; private keys are not read."))
	r.Modules = append(r.Modules, moduleResult(moduleCertificates, tr("Корневые сертификаты", "Root certificates"), start, len(certs), err, certNotes))
	announce(moduleCertificates)

	// 4. TCP/UDP tables and process paths.
	start = time.Now()
	cctx, cancel = context.WithTimeout(ctx, 25*time.Second)
	endpoints, err := collectEndpoints(cctx)
	cancel()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	r.Endpoints = endpoints
	r.Modules = append(r.Modules, moduleResult(moduleEndpoints, tr("TCP/UDP-соединения и слушатели", "TCP/UDP connections and listeners"), start, len(endpoints), err, nil))
	announce(moduleEndpoints)

	r.DurationSec = float64(time.Since(started).Milliseconds()) / 1000
	r.Notes = []string{
		tr("Это снимок на момент проверки. Diagnorium не определяет вредоносность программ и не является антивирусом.", "This is a snapshot at the time of the check. Diagnorium does not determine whether programs are malicious and is not an antivirus."),
		tr("Reverse DNS не выполнялся, соединения не устанавливались. Путь процесса определяется по PID и может быть недоступен без прав администратора.", "No reverse DNS was done and no connections were made. The process path is determined by PID and may be unavailable without administrator rights."),
		tr("Проверялись только службы, системные драйверы, корневые сертификаты и TCP/UDP-таблицы. Подписи файлов, состояние защиты, прокси, задачи и WFP/NDIS в этот срез не входят.", "Only services, system drivers, root certificates and TCP/UDP tables were checked. File signatures, protection state, proxy, tasks and WFP/NDIS are not part of this slice."),
	}
	Summarize(r)
	return r, nil
}

func moduleResult(id, title string, started time.Time, count int, err error, notes []string) Module {
	m := Module{
		ID:         id,
		Title:      title,
		Status:     "ok",
		DurationMS: time.Since(started).Milliseconds(),
		Count:      count,
		Notes:      notes,
	}
	if err != nil {
		switch {
		case errors.Is(err, context.DeadlineExceeded):
			m.Status = "timeout"
		case errors.Is(err, context.Canceled):
			m.Status = "unavailable"
		case count > 0:
			m.Status = "partial"
		default:
			m.Status = "unavailable"
		}
		msg := err.Error()
		if len(msg) > 300 {
			msg = msg[:300] + "…"
		}
		m.Error = msg
	}
	return m
}

// ---- services & drivers -------------------------------------------------

type win32Service struct {
	Name        string
	DisplayName string
	State       string
	StartMode   string
	StartName   string
	PathName    string
	ServiceType string
	ProcessId   uint32
}

type win32SystemDriver struct {
	Name        string
	DisplayName string
	State       string
	StartMode   string
	ServiceType string
	PathName    string
}

type wmiResult[T any] struct {
	rows []T
	err  error
}

// queryWMI wraps wmi.Query so a timeout can return while the provider call is
// still winding down; the goroutine is left to finish on its own.
func queryWMI[T any](ctx context.Context, wql string) ([]T, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	ch := make(chan wmiResult[T], 1)
	go func() {
		var rows []T
		err := wmi.Query(wql, &rows)
		ch <- wmiResult[T]{rows: rows, err: err}
	}()
	select {
	case got := <-ch:
		if got.err != nil {
			return nil, got.err
		}
		return got.rows, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func collectServices(ctx context.Context) ([]Service, error) {
	rows, err := queryWMI[win32Service](ctx, `SELECT Name, DisplayName, State, StartMode, StartName, PathName, ServiceType, ProcessId FROM Win32_Service`)
	if err != nil {
		return nil, err
	}
	out := make([]Service, 0, len(rows))
	for _, r := range rows {
		path, ok := extractExecutablePath(r.PathName)
		out = append(out, Service{
			Name:            r.Name,
			DisplayName:     r.DisplayName,
			State:           r.State,
			StartMode:       r.StartMode,
			StartName:       r.StartName,
			PathName:        path,
			PathUnconfirmed: !ok,
			ProcessID:       r.ProcessId,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out, nil
}

func collectDrivers(ctx context.Context) ([]Driver, error) {
	rows, err := queryWMI[win32SystemDriver](ctx, `SELECT Name, DisplayName, State, StartMode, ServiceType, PathName FROM Win32_SystemDriver`)
	if err != nil {
		return nil, err
	}
	out := make([]Driver, 0, len(rows))
	for _, r := range rows {
		path, ok := extractExecutablePath(r.PathName)
		out = append(out, Driver{
			Name:            r.Name,
			DisplayName:     r.DisplayName,
			State:           r.State,
			StartMode:       r.StartMode,
			ServiceType:     r.ServiceType,
			PathName:        path,
			PathUnconfirmed: !ok,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out, nil
}

// ---- root certificates --------------------------------------------------

const certScript = `
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
$result = [ordered]@{ current_user = @(); local_machine = @(); errors = @() }
foreach ($store in @('CurrentUser','LocalMachine')) {
  try {
    $certs = Get-ChildItem -Path ("Cert:\{0}\Root" -f $store) -ErrorAction Stop
    foreach ($c in $certs) {
      $row = [pscustomobject]@{
        subject = [string]$c.Subject
        issuer = [string]$c.Issuer
        thumbprint = [string]$c.Thumbprint
        not_before = $c.NotBefore.ToUniversalTime().ToString('o')
        not_after = $c.NotAfter.ToUniversalTime().ToString('o')
        friendly_name = [string]$c.FriendlyName
        has_private_key = [bool]$c.HasPrivateKey
      }
      if ($store -eq 'CurrentUser') { $result['current_user'] += $row } else { $result['local_machine'] += $row }
    }
  } catch {
    $result['errors'] += [pscustomobject]@{ store = $store; message = [string]$_.Exception.Message }
  }
}
$json = ConvertTo-Json -InputObject $result -Compress -Depth 5
$utf8 = New-Object System.Text.UTF8Encoding($false)
[System.IO.File]::WriteAllText($env:DIAGNORIUM_CERT_OUT, $json, $utf8)
`

func certificatePowerShellPath() (string, error) {
	root := strings.TrimSpace(os.Getenv("SystemRoot"))
	if root == "" {
		return "", errors.New("SystemRoot is empty; cannot locate Windows PowerShell")
	}
	p := filepath.Join(root, "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	if _, err := os.Stat(p); err != nil {
		return "", fmt.Errorf("Windows PowerShell not found at %s: %w", p, err)
	}
	return p, nil
}

// collectCertificates returns rows, per-store notes and an error when either
// logical Root store could not be read. It never treats a failed/empty
// PowerShell output as an empty trusted root list.
func collectCertificates(ctx context.Context) ([]Certificate, []string, error) {
	outFile, err := os.CreateTemp("", "diagnorium-certs-*.json")
	if err != nil {
		return nil, nil, err
	}
	outPath := outFile.Name()
	_ = outFile.Close()
	defer os.Remove(outPath)

	psPath, err := certificatePowerShellPath()
	if err != nil {
		return nil, nil, err
	}
	// No -ExecutionPolicy Bypass: run the default policy and let an enterprise
	// policy blocking the cmdlet fail visibly instead of overriding it.
	cmd := exec.CommandContext(ctx, psPath, "-NoProfile", "-NonInteractive", "-Command", certScript)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	cmd.Env = append(os.Environ(), "DIAGNORIUM_CERT_OUT="+outPath)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	runErr := cmd.Run()

	data, readErr := os.ReadFile(outPath)
	text := strings.TrimPrefix(strings.TrimSpace(string(data)), "\ufeff")
	if readErr != nil || text == "" {
		msg := "PowerShell produced no certificate output"
		if runErr != nil {
			msg = runErr.Error()
		}
		if detail := strings.TrimSpace(stderr.String()); detail != "" {
			msg += ": " + detail
		}
		return nil, nil, fmt.Errorf("certificates: %s", msg)
	}
	// The script writes one object with three properties. An array here means
	// an unexpected format; accept only objects.
	if !strings.HasPrefix(text, "{") {
		return nil, nil, errors.New("certificates: unexpected JSON from PowerShell (expected an object)")
	}
	var output certOutput
	if err := json.Unmarshal([]byte(text), &output); err != nil {
		return nil, nil, fmt.Errorf("certificate JSON: %w", err)
	}
	if len(output.CurrentUser) == 0 || len(output.LocalMachine) == 0 || len(output.Errors) == 0 {
		return nil, nil, errors.New("certificates: PowerShell JSON is missing required store fields")
	}
	userRows, err := decodeCertRows(output.CurrentUser)
	if err != nil {
		return nil, nil, fmt.Errorf("certificate CurrentUser JSON: %w", err)
	}
	machineRows, err := decodeCertRows(output.LocalMachine)
	if err != nil {
		return nil, nil, fmt.Errorf("certificate LocalMachine JSON: %w", err)
	}
	storeErrors, err := decodeCertErrors(output.Errors)
	if err != nil {
		return nil, nil, fmt.Errorf("certificate errors JSON: %w", err)
	}
	out := make([]Certificate, 0, len(userRows)+len(machineRows))
	add := func(store string, rows []certRow) {
		for _, r := range rows {
			out = append(out, Certificate{
				Store:              store,
				Subject:            r.Subject,
				Issuer:             r.Issuer,
				Thumbprint:         r.Thumbprint,
				NotBefore:          certDate(r.NotBefore),
				NotAfter:           certDate(r.NotAfter),
				FriendlyName:       r.FriendlyName,
				SubjectIssuerMatch: strings.EqualFold(strings.TrimSpace(r.Subject), strings.TrimSpace(r.Issuer)),
				HasPrivateKey:      r.HasPrivateKey,
			})
		}
	}
	add("CurrentUser", userRows)
	add("LocalMachine", machineRows)
	sort.Slice(out, func(i, j int) bool {
		if out[i].Store != out[j].Store {
			return out[i].Store < out[j].Store
		}
		if out[i].Subject != out[j].Subject {
			return strings.ToLower(out[i].Subject) < strings.ToLower(out[j].Subject)
		}
		return out[i].Thumbprint < out[j].Thumbprint
	})
	notes := []string{}
	failed := map[string]bool{}
	for _, se := range storeErrors {
		failed[se.Store] = true
		notes = append(notes, trf("%s: ошибка чтения: %s", "%s: read error: %s", se.Store, se.Message))
	}
	for _, store := range []string{"CurrentUser", "LocalMachine"} {
		if !failed[store] {
			n := 0
			if store == "CurrentUser" {
				n = len(userRows)
			} else {
				n = len(machineRows)
			}
			notes = append(notes, trf("%s: записей %d", "%s: %d entries", store, n))
		}
	}
	if len(storeErrors) > 0 {
		var msgs []string
		for _, se := range storeErrors {
			msgs = append(msgs, se.Store+": "+se.Message)
		}
		return out, notes, fmt.Errorf("certificates: %s", strings.Join(msgs, "; "))
	}
	if runErr != nil {
		return out, notes, fmt.Errorf("certificates: PowerShell exited: %w", runErr)
	}
	return out, notes, nil
}

// ---- TCP/UDP tables -----------------------------------------------------

var (
	iphlpapi                = windows.NewLazySystemDLL("iphlpapi.dll")
	procGetExtendedTcpTable = iphlpapi.NewProc("GetExtendedTcpTable")
	procGetExtendedUdpTable = iphlpapi.NewProc("GetExtendedUdpTable")
)

func getIPHelperTable(ctx context.Context, proc *windows.LazyProc, af, class uint32) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var size uint32
	r, _, _ := proc.Call(0, uintptr(unsafe.Pointer(&size)), 0, uintptr(af), uintptr(class), 0)
	if r != 0 && r != uintptr(windows.ERROR_INSUFFICIENT_BUFFER) {
		return nil, syscall.Errno(r)
	}
	if size == 0 {
		return nil, nil
	}
	for attempt := 0; attempt < 4; attempt++ {
		buf := make([]byte, size)
		r, _, _ = proc.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)), 0, uintptr(af), uintptr(class), 0)
		if r == 0 {
			if int(size) < len(buf) {
				return buf[:size], nil
			}
			return buf, nil
		}
		if r == uintptr(windows.ERROR_INSUFFICIENT_BUFFER) {
			continue
		}
		return nil, syscall.Errno(r)
	}
	return nil, errors.New("IP Helper table size kept changing")
}

const (
	afInet              = 2
	afInet6             = 23
	tcpTableOwnerPIDAll = 5
	udpTableOwnerPID    = 1
)

func collectEndpoints(ctx context.Context) ([]Endpoint, error) {
	type spec struct {
		name  string
		proc  *windows.LazyProc
		af    uint32
		class uint32
		ipv6  bool
		udp   bool
	}
	specs := []spec{
		{"TCP/IPv4", procGetExtendedTcpTable, afInet, tcpTableOwnerPIDAll, false, false},
		{"TCP/IPv6", procGetExtendedTcpTable, afInet6, tcpTableOwnerPIDAll, true, false},
		{"UDP/IPv4", procGetExtendedUdpTable, afInet, udpTableOwnerPID, false, true},
		{"UDP/IPv6", procGetExtendedUdpTable, afInet6, udpTableOwnerPID, true, true},
	}
	var out []Endpoint
	var errs []string
	for _, sp := range specs {
		data, err := getIPHelperTable(ctx, sp.proc, sp.af, sp.class)
		if err != nil {
			errs = append(errs, sp.name+": "+err.Error())
			continue
		}
		var rows []Endpoint
		if sp.udp {
			rows, err = parseUDPTable(data, sp.ipv6)
		} else {
			rows, err = parseTCPTable(data, sp.ipv6)
		}
		if err != nil {
			errs = append(errs, sp.name+": "+err.Error())
			continue
		}
		out = append(out, rows...)
	}

	// Enrich PIDs with a process path. A missing path is a gap in data, not a
	// finding: services running as another user often deny even limited query.
	paths := make(map[uint32]processInfo)
	for i := range out {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		pid := out[i].PID
		info, ok := paths[pid]
		if !ok {
			info = lookupProcess(pid)
			paths[pid] = info
		}
		out[i].ProcessName = info.name
		out[i].ProcessPath = info.path
		out[i].PathStatus = info.status
	}

	// Listeners first, then established/other TCP, then UDP; deterministic.
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Protocol != b.Protocol {
			return a.Protocol == "TCP"
		}
		if a.State != b.State {
			return stateRank(a.State) < stateRank(b.State)
		}
		if a.LocalPort != b.LocalPort {
			return a.LocalPort < b.LocalPort
		}
		if a.LocalAddress != b.LocalAddress {
			return a.LocalAddress < b.LocalAddress
		}
		return a.PID < b.PID
	})
	if len(errs) > 0 {
		err := fmt.Errorf("%s", strings.Join(errs, "; "))
		if len(out) > 0 {
			return out, err
		}
		return nil, err
	}
	return out, nil
}

func stateRank(s string) int {
	switch s {
	case "LISTENING":
		return 0
	case "ESTABLISHED":
		return 1
	case "UDP":
		return 3
	default:
		return 2
	}
}

type processInfo struct {
	name   string
	path   string
	status string
}

func lookupProcess(pid uint32) processInfo {
	if pid == 0 {
		return processInfo{status: "not_found"}
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
			return processInfo{status: "access_denied"}
		}
		return processInfo{status: "not_found"}
	}
	defer windows.CloseHandle(h)
	buf := make([]uint16, 32768)
	size := uint32(len(buf))
	if err := windows.QueryFullProcessImageName(h, 0, &buf[0], &size); err != nil {
		if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
			return processInfo{status: "access_denied"}
		}
		return processInfo{status: "unavailable"}
	}
	path := windows.UTF16ToString(buf[:size])
	if path == "" {
		return processInfo{status: "unavailable"}
	}
	return processInfo{name: filepath.Base(path), path: path, status: "ok"}
}

// ---- summary ------------------------------------------------------------

// generatedAtLayout is the local timestamp layout of the report header.
func generatedAtLayout() string {
	if applang.IsEN() {
		return "2006-01-02 15:04"
	}
	return "02.01.2006 15:04"
}
