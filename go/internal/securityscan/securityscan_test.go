package securityscan

import (
	"encoding/binary"
	"strings"
	"testing"
)

func putPort(row []byte, off int, port uint16) {
	row[off] = byte(port >> 8)
	row[off+1] = byte(port)
}

func TestParseTCPTableV4(t *testing.T) {
	data := make([]byte, 4+2*24)
	binary.LittleEndian.PutUint32(data[:4], 2)
	r := data[4:28]
	binary.LittleEndian.PutUint32(r[0:4], 2) // LISTENING
	copy(r[4:8], []byte{127, 0, 0, 1})
	putPort(r, 8, 445)
	binary.LittleEndian.PutUint32(r[20:24], 4)

	r = data[28:52]
	binary.LittleEndian.PutUint32(r[0:4], 5) // ESTABLISHED
	copy(r[4:8], []byte{192, 168, 1, 5})
	putPort(r, 8, 51000)
	copy(r[12:16], []byte{93, 184, 216, 34})
	putPort(r, 16, 443)
	binary.LittleEndian.PutUint32(r[20:24], 1234)

	eps, err := parseTCPTable(data, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(eps) != 2 {
		t.Fatalf("got %d endpoints", len(eps))
	}
	a := eps[0]
	if a.Protocol != "TCP" || a.Family != "IPv4" || a.State != "LISTENING" || a.LocalAddress != "127.0.0.1" || a.LocalPort != 445 || a.RemoteAddress != "" || a.PID != 4 {
		t.Fatalf("listener decoded wrong: %+v", a)
	}
	b := eps[1]
	if b.State != "ESTABLISHED" || b.LocalAddress != "192.168.1.5" || b.LocalPort != 51000 || b.RemoteAddress != "93.184.216.34" || b.RemotePort != 443 || b.PID != 1234 {
		t.Fatalf("connection decoded wrong: %+v", b)
	}
}

func TestParseUDPTableV4(t *testing.T) {
	data := make([]byte, 4+12)
	binary.LittleEndian.PutUint32(data[:4], 1)
	r := data[4:16]
	copy(r[0:4], []byte{0, 0, 0, 0})
	putPort(r, 4, 5353)
	binary.LittleEndian.PutUint32(r[8:12], 999)
	eps, err := parseUDPTable(data, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(eps) != 1 || eps[0].Protocol != "UDP" || eps[0].State != "UDP" || eps[0].LocalPort != 5353 || eps[0].PID != 999 {
		t.Fatalf("unexpected UDP rows: %+v", eps)
	}
}

func TestParseTableRejectsTruncation(t *testing.T) {
	data := make([]byte, 8)
	binary.LittleEndian.PutUint32(data[:4], 2)
	if _, err := parseTCPTable(data, false); err == nil {
		t.Fatal("truncated table unexpectedly accepted")
	}
	if _, err := parseUDPTable(data, false); err == nil {
		t.Fatal("truncated UDP table unexpectedly accepted")
	}
}

func TestSummarize(t *testing.T) {
	r := &Report{
		Services: []Service{
			{Name: "a", State: "Running", PathName: `C:\Program Files\VNC\vncservice.exe`},
			{Name: "b", State: "Stopped", PathName: `C:\Windows\System32\foo.exe`},
			{Name: "c", State: "Running", PathName: ``},
		},
		Drivers: []Driver{{Name: "d1", State: "Running", PathName: `C:\Windows\System32\drivers\a.sys`}, {Name: "d2", State: "Stopped", PathName: `D:\tools\x.sys`}},
		Certificates: []Certificate{
			{Store: "CurrentUser", Thumbprint: "AA", NotAfter: "2066-01-01"},
			{Store: "LocalMachine", Thumbprint: "BB", NotAfter: "2040-01-01"},
			{Store: "LocalMachine", Thumbprint: "CC", NotAfter: "2050-05-05"},
		},
		Endpoints: []Endpoint{
			{Protocol: "TCP", State: "LISTENING", PathStatus: "ok"},
			{Protocol: "TCP", State: "ESTABLISHED", PathStatus: "access_denied"},
			{Protocol: "UDP", State: "UDP", PathStatus: "not_found"},
		},
	}
	Summarize(r)
	s := r.Summary
	if s.Services != 3 || s.RunningServices != 2 || s.ServicesOutsideWindows != 1 {
		t.Fatalf("services summary wrong: %+v", s)
	}
	if s.Drivers != 2 || s.RunningDrivers != 1 || s.DriversOutsideWindows != 1 {
		t.Fatalf("drivers summary wrong: %+v", s)
	}
	if s.RootCertificates != 3 || s.UniqueRootCertificates != 3 || s.UserRootCertificates != 1 || s.MachineRootCertificates != 2 || s.LongLivedRootCertificates != 2 {
		t.Fatalf("certificate summary wrong: %+v", s)
	}
	if s.TCPListeners != 1 || s.TCPConnections != 1 || s.TCPOtherStates != 0 || s.UDPEndpoints != 1 || s.UnknownProcessPaths != 2 {
		t.Fatalf("endpoint summary wrong: %+v", s)
	}
}

func TestRenderHTMLIsEscapedAndSelfContained(t *testing.T) {
	r := &Report{
		SchemaVersion:    SchemaVersion,
		GeneratedAtLocal: "23.12.2026 12:00",
		Services: []Service{{
			Name:        `<script>alert(1)</script>`,
			DisplayName: `<img src=x onerror=alert(2)>`,
			State:       "Running",
			PathName:    `C:\evil\" onmouseover="alert(3)`,
		}},
		Certificates: []Certificate{{Store: "LocalMachine", Subject: `</script><b>bad</b>`, NotAfter: "2066-01-01"}},
		Endpoints:    []Endpoint{{Protocol: "TCP", State: "LISTENING", LocalAddress: "127.0.0.1", LocalPort: 445, PID: 4, ProcessName: `<i>svc</i>`}},
		Modules:      []Module{{ID: moduleServices, Title: "Службы Windows", Status: "ok"}},
	}
	out, err := RenderHTML(r)
	if err != nil {
		t.Fatal(err)
	}
	html := string(out)
	if strings.Contains(html, "<script") {
		t.Fatal("report contains a script element")
	}
	if strings.Contains(html, "<img src=x") || strings.Contains(html, "<b>bad</b>") || strings.Contains(html, "<i>svc</i>") {
		t.Fatal("untrusted data was not HTML-escaped")
	}
	for _, want := range []string{"&lt;img src=x", "&lt;/script&gt;&lt;b&gt;bad&lt;/b&gt;", "Content-Security-Policy", "default-src 'none'", "Явных проблем не найдено", "Что стоит проверить", "Что не удалось выяснить"} {
		if !strings.Contains(html, want) {
			t.Errorf("report does not contain %q", want)
		}
	}
	if strings.Contains(html, "http://") || strings.Contains(html, "https://") || strings.Contains(html, "<link") || strings.Contains(html, "<script") {
		t.Fatal("report references external resources")
	}
}

func TestCertDate(t *testing.T) {
	if got := certDate("2026-12-23T09:00:00.0000000Z"); got != "2026-12-23" {
		t.Fatalf("certDate RFC3339Nano = %q", got)
	}
	if got := certDate("2026-12-23T09:00:00Z"); got != "2026-12-23" {
		t.Fatalf("certDate RFC3339 = %q", got)
	}
	if got := certDate("not a date"); got != "not a date" {
		t.Fatalf("certDate fallback = %q", got)
	}
}

func TestAllWindowsTCPStates(t *testing.T) {
	want := []string{"", "CLOSED", "LISTENING", "SYN_SENT", "SYN_RCVD", "ESTABLISHED", "FIN_WAIT1", "FIN_WAIT2", "CLOSE_WAIT", "CLOSING", "LAST_ACK", "TIME_WAIT", "DELETE_TCB"}
	for v := 1; v <= 12; v++ {
		if got := tcpStateName(uint32(v)); got != want[v] {
			t.Errorf("state %d = %q, want %q", v, got, want[v])
		}
	}
}

func TestParseTCPTableIPv6Scope(t *testing.T) {
	// One listening IPv6 row on interface scope 12. Windows stores scope IDs in
	// network byte order (00 00 00 0c), not host byte order.
	data := make([]byte, 4+56)
	binary.LittleEndian.PutUint32(data[:4], 1)
	r := data[4:60]
	binary.LittleEndian.PutUint32(r[48:52], 2) // LISTENING
	for i := 0; i < 16; i++ {
		r[i] = 0
	}
	r[15] = 1 // ::1
	binary.BigEndian.PutUint32(r[16:20], 12)
	putPort(r, 20, 445)
	binary.LittleEndian.PutUint32(r[52:56], 4)
	eps, err := parseTCPTable(data, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(eps) != 1 || eps[0].LocalAddress != "::1%12" || eps[0].LocalPort != 445 || eps[0].State != "LISTENING" {
		t.Fatalf("IPv6 row decoded wrong: %+v", eps)
	}
}

func TestExtractExecutablePath(t *testing.T) {
	cases := []struct {
		in, want string
		ok       bool
	}{
		{`C:\Windows\System32\svchost.exe -k netsvcs -token=SECRET`, `C:\Windows\System32\svchost.exe`, true},
		{`"C:\Program Files\Vendor\svc.exe" --password=SECRET`, `C:\Program Files\Vendor\svc.exe`, true},
		{`\??\C:\Program Files\Vendor\svc.exe --password=SECRET`, `C:\Program Files\Vendor\svc.exe`, true},
		{`\SystemRoot\System32\drivers\foo.sys`, `\SystemRoot\System32\drivers\foo.sys`, true},
		{`cmd.exe /c echo`, `cmd.exe`, true},
		{`C:\tools\run.cmd --token=TEST_SECRET C:\tools\helper.exe`, `C:\tools\run.cmd`, true},
		{`C:\tools\run.bat -x C:\tools\helper.exe`, `C:\tools\run.bat`, true},
		{`C:\Program Files\Vendor\svc.exe`, `C:\Program Files\Vendor\svc.exe`, true},
		{``, ``, false},
	}
	for _, c := range cases {
		got, ok := extractExecutablePath(c.in)
		if got != c.want || ok != c.ok {
			t.Errorf("extractExecutablePath(%q) = %q,%v; want %q,%v", c.in, got, ok, c.want, c.ok)
		}
	}
}

func TestParseUDPTableIPv6Scope(t *testing.T) {
	data := make([]byte, 4+28)
	binary.LittleEndian.PutUint32(data[:4], 1)
	r := data[4:32]
	r[15] = 1 // ::1
	binary.BigEndian.PutUint32(r[16:20], 7)
	putPort(r, 20, 5353)
	binary.LittleEndian.PutUint32(r[24:28], 42)
	eps, err := parseUDPTable(data, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(eps) != 1 || eps[0].LocalAddress != "::1%7" || eps[0].LocalPort != 5353 || eps[0].PID != 42 {
		t.Fatalf("IPv6 UDP row decoded wrong: %+v", eps)
	}
}

func TestDecodeCertRowsAcceptsArrayAndObject(t *testing.T) {
	rows, err := decodeCertRows([]byte(`[{"subject":"a"},{"subject":"b"}]`))
	if err != nil || len(rows) != 2 || rows[0].Subject != "a" {
		t.Fatalf("array decode: %v %+v", err, rows)
	}
	rows, err = decodeCertRows([]byte(`{"subject":"only"}`))
	if err != nil || len(rows) != 1 || rows[0].Subject != "only" {
		t.Fatalf("object decode: %v %+v", err, rows)
	}
	if rows, err := decodeCertRows([]byte(`[]`)); err != nil || len(rows) != 0 {
		t.Fatalf("empty decode: %v %+v", err, rows)
	}
}

func TestOutsideWindows(t *testing.T) {
	cases := []struct {
		path string
		want bool
	}{
		{`C:\Windows\System32\svchost.exe`, false},
		{`C:\Windows\System32\drivers\a.sys`, false},
		{`\SystemRoot\System32\drivers\a.sys`, false},
		{`\??\C:\Windows\System32\foo.exe`, false},
		{`C:\Windows.old\foo.exe`, true},
		{`C:\Program Files\Vendor\svc.exe`, true},
		{`D:\tools\x.sys`, true},
		{``, false},
	}
	for _, c := range cases {
		if got := outsideWindows(c.path); got != c.want {
			t.Errorf("outsideWindows(%q) = %v, want %v", c.path, got, c.want)
		}
	}
}

func TestBuildSecViewIncompleteDoesNotClaimClean(t *testing.T) {
	r := &Report{Modules: []Module{{ID: moduleServices, Title: "Службы Windows", Status: "timeout"}}}
	v := buildSecView(r)
	if v.Headline != "Проверка неполная" {
		t.Fatalf("headline = %q, want Проверка неполная", v.Headline)
	}
	if v.OKLine != "" {
		t.Fatalf("incomplete scan must not have an everything-is-OK block: %q", v.OKLine)
	}
	if strings.Contains(v.Headline+v.Lead, "Явных проблем не найдено") {
		t.Fatalf("incomplete scan must not claim no problems: %q / %q", v.Headline, v.Lead)
	}
	if len(v.NotChecked) == 0 || !strings.Contains(strings.Join(v.NotChecked, " "), "не уложилась") {
		t.Fatalf("timeout reason missing: %+v", v.NotChecked)
	}
}

func TestFamiliarOutsideServiceDoesNotHideThirdParty(t *testing.T) {
	cases := []struct {
		path, name string
		want       bool
	}{
		{`C:\\Windows\\System32\\OpenSSH\\sshd.exe`, "OpenSSH SSH Server", true},
		{`C:\\Program Files\\Microsoft\\Edge\\Application\\msedge.exe`, "Microsoft Edge Update", true},
		{`C:\\Program Files\\Kaspersky Lab\\AVP\\avp.exe`, "Kaspersky", false},
		{`C:\\Program Files\\AnyDesk\\AnyDesk.exe`, "AnyDesk", false},
		{`C:\\Program Files\\RustDesk\\rustdesk.exe`, "RustDesk", false},
		{`C:\\Program Files\\RuDesktop\\rudesktop.exe`, "RuDesktop", false},
		{`C:\\Program Files\\Google\\Chrome\\Application\\chrome.exe`, "Google Chrome", false},
	}
	for _, c := range cases {
		got := familiarOutsideService(Service{Name: c.name, PathName: c.path})
		if got != c.want {
			t.Errorf("familiarOutsideService(%q) = %v, want %v", c.path, got, c.want)
		}
	}
}

func TestThirdPartyServiceIsShownNotHiddenAsMicrosoft(t *testing.T) {
	r := &Report{
		Modules: []Module{
			{ID: moduleServices, Title: "Службы Windows", Status: "ok"},
			{ID: moduleDrivers, Title: "Драйверы", Status: "ok"},
			{ID: moduleCertificates, Title: "Сертификаты", Status: "ok"},
			{ID: moduleEndpoints, Title: "Сеть", Status: "ok"},
		},
		Services: []Service{{Name: "Kaspersky Anti-Virus Service", DisplayName: "Kaspersky Anti-Virus Service", PathName: `C:\\Program Files\\Kaspersky Lab\\AVP\\avp.exe`, State: "Running"}},
		Summary:  Summary{Services: 1, ServicesOutsideWindows: 1, RunningServices: 1},
	}
	v := buildSecView(r)
	if strings.Contains(v.OKLine, "Microsoft") || strings.Contains(v.OKLine, "OpenSSH") {
		t.Fatalf("third-party service must not be called a Microsoft component: %q", v.OKLine)
	}
	if len(v.Notes) == 0 {
		t.Fatal("third-party outside-Windows service was hidden from the report")
	}
	joined := ""
	for _, n := range v.Notes {
		joined += n.Title + " "
		for _, it := range n.Items {
			joined += it.Title + " "
		}
	}
	if !strings.Contains(joined, "Kaspersky") {
		t.Fatalf("Kaspersky service not listed: %q", joined)
	}
}
