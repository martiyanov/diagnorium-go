package securityscan

import (
	"regexp"
	"strings"
	"testing"
)

var secCyrillicRe = regexp.MustCompile(`[А-Яа-яЁё]`)

func assertSecNoCyrillic(t *testing.T, label, text string) {
	t.Helper()
	if m := secCyrillicRe.FindString(text); m != "" {
		idx := strings.Index(text, m)
		start := idx - 70
		if start < 0 {
			start = 0
		}
		end := idx + 70
		if end > len(text) {
			end = len(text)
		}
		t.Errorf("%s contains Cyrillic %q near %q", label, m, text[start:end])
	}
}

func enSecurityReport() *Report {
	return &Report{
		SchemaVersion:    SchemaVersion,
		GeneratedAtLocal: "2026-12-23 12:00",
		DurationSec:      1.2,
		Elevated:         false,
		Services: []Service{
			{Name: "VendorSvc", DisplayName: "Vendor Service", State: "Running", PathName: `C:\Program Files\Vendor\svc.exe`},
			{Name: "MicrosoftEdge", DisplayName: "Microsoft Edge", State: "Running", PathName: `C:\Program Files\Microsoft\Edge\msedge.exe`},
		},
		Drivers: []Driver{{Name: "xdrv", DisplayName: "X Driver", State: "Running", PathName: `D:\tools\x.sys`, PathUnconfirmed: true}},
		Certificates: []Certificate{{
			Store: "LocalMachine", Subject: "CN=Long Root", Issuer: "CN=Long Root",
			NotAfter: "2066-01-01", Thumbprint: "AA", SubjectIssuerMatch: true,
		}},
		Endpoints: []Endpoint{{
			Protocol: "TCP", State: "LISTENING", LocalAddress: "127.0.0.1", LocalPort: 445, PID: 4,
			ProcessName: "svc.exe", ProcessPath: `C:\Program Files\Vendor\svc.exe`, PathStatus: "access_denied",
		}},
		Modules: []Module{
			{ID: moduleServices, Title: "Windows services", Status: "ok"},
			{ID: moduleDrivers, Title: "System drivers", Status: "partial"},
			{ID: moduleCertificates, Title: "Root certificates", Status: "timeout", Error: "read failed"},
			{ID: moduleEndpoints, Title: "TCP/UDP connections and listeners", Status: "access_denied"},
		},
	}
}

func TestSecurityConciseEnglish(t *testing.T) {
	t.Setenv("DIAGNORIUM_LANG", "en")
	r := enSecurityReport()
	out, err := RenderHTML(r)
	if err != nil {
		t.Fatal(err)
	}
	h := string(out)
	for _, want := range []string{
		`<html lang="en">`, "<title>Services and connections check — Diagnorium</title>",
		"The check is incomplete", "What is worth checking", "For information",
		"Vendor Service", "X Driver",
		"Some root certificates are valid after 2050", "valid until 2066-01-01",
		"outside the Windows folder", "What to do",
		"What could not be determined",
		"The “System drivers” check did not complete fully.",
		"The “Root certificates” check timed out.",
		"The “TCP/UDP connections and listeners” check: access denied.",
		"Details for a specialist", "This is not an antivirus check",
		"without administrator rights", "2 services", "1 driver",
	} {
		if !strings.Contains(h, want) {
			t.Errorf("EN security report missing %q", want)
		}
	}
	assertSecNoCyrillic(t, "EN security report", h)
}

func TestSecurityConciseEnglishCalm(t *testing.T) {
	t.Setenv("DIAGNORIUM_LANG", "en")
	r := &Report{
		SchemaVersion:    SchemaVersion,
		GeneratedAtLocal: "2026-12-23 12:00",
		DurationSec:      0.5,
		Elevated:         true,
		Services: []Service{
			{Name: "svc", State: "Running", PathName: `C:\Windows\System32\svc.exe`},
			{Name: "MicrosoftEdge", DisplayName: "Microsoft Edge", State: "Running", PathName: `C:\Program Files\Microsoft\Edge\msedge.exe`},
		},
		Drivers:      []Driver{{Name: "drv", State: "Running", PathName: `C:\Windows\System32\drivers\drv.sys`}},
		Certificates: []Certificate{{Store: "LocalMachine", Subject: "CN=Root", NotAfter: "2040-01-01", Thumbprint: "BB"}},
		Modules: []Module{
			{ID: moduleServices, Title: "Windows services", Status: "ok"},
			{ID: moduleDrivers, Title: "System drivers", Status: "ok"},
			{ID: moduleCertificates, Title: "Root certificates", Status: "ok"},
			{ID: moduleEndpoints, Title: "TCP/UDP connections and listeners", Status: "ok"},
		},
	}
	out, err := RenderHTML(r)
	if err != nil {
		t.Fatal(err)
	}
	h := string(out)
	for _, want := range []string{"No obvious problems found", "No other problems found", "Checked: services — 2, drivers — 1, root certificates — 1", "1 service from Program Files — standard Microsoft and OpenSSH components."} {
		if !strings.Contains(h, want) {
			t.Errorf("EN calm security report missing %q", want)
		}
	}
	assertSecNoCyrillic(t, "EN calm security report", h)
}

func TestSecurityLegacyEnglish(t *testing.T) {
	t.Setenv("DIAGNORIUM_LANG", "en")
	r := enSecurityReport()
	Summarize(r)
	out, err := renderLegacyHTML(r)
	if err != nil {
		t.Fatal(err)
	}
	h := string(out)
	for _, want := range []string{
		`<html lang="en">`, "<title>Services and connections check — Diagnorium</title>",
		"Security status and network activity", "What was checked", "What to do about it",
		"Windows services", "System drivers", "Root certificates", "TCP and UDP",
		"Show certificate table", "Show network entries", "Error:", "path not recognised",
		"path access denied", "listening", "yes", "partial", "access denied",
		"Not a verdict and not “the system is safe”", "Snapshot:", "Rights: standard",
	} {
		if !strings.Contains(h, want) {
			t.Errorf("EN legacy security report missing %q", want)
		}
	}
	assertSecNoCyrillic(t, "EN legacy security report", h)
}

func TestBuildSecViewEnglishStateLabels(t *testing.T) {
	t.Setenv("DIAGNORIUM_LANG", "en")
	if got := secState("Running"); got != "running" {
		t.Errorf("EN secState(Running) = %q", got)
	}
	if got := secState(""); got != "state unknown" {
		t.Errorf("EN secState('') = %q", got)
	}
	if got := yesNo(true); got != "yes" {
		t.Errorf("EN yesNo = %q", got)
	}
	if got := moduleStatus("not_run"); got != "not run" {
		t.Errorf("EN moduleStatus = %q", got)
	}
	if got := secFnum(1.5); got != "1.5" {
		t.Errorf("EN secFnum = %q", got)
	}
	r := enSecurityReport()
	Summarize(r)
	v := buildSecView(r)
	for _, s := range append([]string{v.Headline, v.Lead, v.OKLine, v.Meta}, v.NotChecked...) {
		assertSecNoCyrillic(t, "EN secView string", s)
	}
}
