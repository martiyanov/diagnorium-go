package securityscan

import (
	"strings"
	"testing"
)

func b35Modules() []Module {
	return []Module{
		{ID: moduleServices, Title: tr("Службы Windows", "Windows services"), Status: "ok"},
		{ID: moduleDrivers, Title: tr("Драйверы", "System drivers"), Status: "ok"},
		{ID: moduleCertificates, Title: tr("Сертификаты", "Root certificates"), Status: "ok"},
		{ID: moduleEndpoints, Title: tr("Сеть", "TCP/UDP connections and listeners"), Status: "ok"},
	}
}

func b35FindingReport() *Report {
	return &Report{
		SchemaVersion:    SchemaVersion,
		GeneratedAtLocal: "25.12.2026 12:00",
		DurationSec:      1.1,
		Elevated:         false,
		Modules:          b35Modules(),
		Services: []Service{
			{Name: "VendorSvc", DisplayName: "Vendor Service", State: "Running", PathName: `C:\Program Files\Vendor\svc.exe`},
			{Name: "MicrosoftEdge", DisplayName: "Microsoft Edge", State: "Running", PathName: `C:\Program Files\Microsoft\Edge\msedge.exe`},
		},
		Drivers: []Driver{{Name: "xdrv", DisplayName: "X Driver", State: "Running", PathName: `D:\tools\x.sys`}},
		Certificates: []Certificate{{
			Store: "LocalMachine", Subject: "CN=Long Root", Issuer: "CN=Long Root",
			NotAfter: "2066-01-01", Thumbprint: "AA", SubjectIssuerMatch: true,
		}},
		Endpoints: []Endpoint{{
			Protocol: "TCP", State: "LISTENING", LocalAddress: "127.0.0.1", LocalPort: 445, PID: 4,
			ProcessName: "svc.exe", ProcessPath: `C:\Program Files\Vendor\svc.exe`, PathStatus: "ok",
		}},
	}
}

func b35CalmReport() *Report {
	return &Report{
		SchemaVersion:    SchemaVersion,
		GeneratedAtLocal: "25.12.2026 12:00",
		DurationSec:      0.6,
		Elevated:         true,
		Modules:          b35Modules(),
		Services:         []Service{{Name: "svc", State: "Running", PathName: `C:\Windows\System32\svc.exe`}},
		Drivers:          []Driver{{Name: "drv", State: "Running", PathName: `C:\Windows\System32\drivers\drv.sys`}},
		Certificates:     []Certificate{{Store: "LocalMachine", Subject: "CN=Root", NotAfter: "2040-01-01", Thumbprint: "BB"}},
		Endpoints:        []Endpoint{{Protocol: "TCP", State: "LISTENING", LocalAddress: "127.0.0.1", LocalPort: 445, PID: 4, PathStatus: "ok"}},
	}
}

func TestB35SecurityFindingsHaveActionAndCheck(t *testing.T) {
	r := b35FindingReport()
	Summarize(r)
	v := buildSecView(r)
	if len(v.Notes) == 0 {
		t.Fatal("report should contain findings")
	}
	for _, n := range v.Notes {
		if strings.TrimSpace(n.Action) == "" {
			t.Errorf("finding %q has no next step", n.Title)
		}
		if strings.TrimSpace(n.Check) == "" {
			t.Errorf("finding %q has no how-to-check", n.Title)
		}
	}
	joined := ""
	for _, n := range v.Notes {
		joined += n.Action + " " + n.Check + " "
	}
	for _, want := range []string{"Цифровые подписи", "издател", "не отключайте", "специалист", "повторите проверку", "должно уменьшиться"} {
		if !strings.Contains(joined, want) {
			t.Errorf("security findings missing %q: %s", want, joined)
		}
	}

	out, err := RenderHTML(r)
	if err != nil {
		t.Fatal(err)
	}
	h := string(out)
	for _, want := range []string{
		"Что стоит проверить", "Что сделать", "Как проверить результат",
		"Откройте «Свойства» файла → «Цифровые подписи»",
		"не отключайте её вслепую",
		"покажите его специалисту",
		"повторите проверку", "должно уменьшиться",
	} {
		if !strings.Contains(h, want) {
			t.Errorf("RU concise security report missing %q", want)
		}
	}
	lower := strings.ToLower(h)
	for _, banned := range []string{"заражён", "заражено", "заражен", "виноват", "infected", "is guilty", "guilty"} {
		if strings.Contains(lower, banned) {
			t.Errorf("security report contains a verdict %q", banned)
		}
	}
}

func TestB35SecurityCalmSaysNoChanges(t *testing.T) {
	r := b35CalmReport()
	Summarize(r)
	v := buildSecView(r)
	if !strings.Contains(v.Lead, "Ничего менять не нужно") {
		t.Errorf("calm lead should say no changes needed: %q", v.Lead)
	}
	if !r.NoFindings() {
		t.Error("calm report should be recognised as having no findings")
	}

	out, err := RenderHTML(r)
	if err != nil {
		t.Fatal(err)
	}
	h := string(out)
	for _, want := range []string{"Явных проблем не найдено", "Ничего менять не нужно", "Других проблем не обнаружено"} {
		if !strings.Contains(h, want) {
			t.Errorf("calm RU report missing %q", want)
		}
	}

	legacy, err := renderLegacyHTML(r)
	if err != nil {
		t.Fatal(err)
	}
	lh := string(legacy)
	for _, want := range []string{"Ничего менять не нужно.", "Как проверить результат.", "не является вердиктом"} {
		if !strings.Contains(lh, want) {
			t.Errorf("calm RU legacy report missing %q", want)
		}
	}
}

func TestB35SecurityIncompleteDoesNotClaimNoChanges(t *testing.T) {
	r := &Report{
		SchemaVersion:    SchemaVersion,
		GeneratedAtLocal: "25.12.2026 12:00",
		Modules: []Module{
			{ID: moduleServices, Title: "Службы Windows", Status: "ok"},
			{ID: moduleDrivers, Title: "Драйверы", Status: "timeout"},
			{ID: moduleCertificates, Title: "Сертификаты", Status: "ok"},
			{ID: moduleEndpoints, Title: "Сеть", Status: "ok"},
		},
	}
	v := buildSecView(r)
	if strings.Contains(v.Lead, "Ничего менять не нужно") {
		t.Errorf("incomplete scan must not say nothing needs changing: %q", v.Lead)
	}
	if r.NoFindings() {
		t.Error("incomplete scan must not report NoFindings")
	}
	out, err := RenderHTML(r)
	if err != nil {
		t.Fatal(err)
	}
	h := string(out)
	if strings.Contains(h, "Ничего менять не нужно") {
		t.Error("incomplete report must not contain the no-changes line")
	}
	for _, want := range []string{"Проверка неполная", "Что не удалось выяснить"} {
		if !strings.Contains(h, want) {
			t.Errorf("incomplete report missing %q", want)
		}
	}
}

func TestB35SecurityEnglishFindingsAndCheck(t *testing.T) {
	t.Setenv("DIAGNORIUM_LANG", "en")
	r := b35FindingReport()

	out, err := RenderHTML(r)
	if err != nil {
		t.Fatal(err)
	}
	h := string(out)
	for _, want := range []string{
		"What is worth checking", "What to do", "How to check the result",
		"Open the file&#39;s Properties → Digital Signatures",
		"do not disable it blindly", "show it to a specialist",
		"Open the driver file&#39;s Properties → Digital Signatures",
		"Compare the certificate&#39;s subject and issuer",
		"repeat the check", "should go down",
	} {
		if !strings.Contains(h, want) {
			t.Errorf("EN concise security report missing %q", want)
		}
	}
	lower := strings.ToLower(h)
	for _, banned := range []string{"infected", "is guilty", "guilty", "is to blame"} {
		if strings.Contains(lower, banned) {
			t.Errorf("EN security report contains a verdict %q", banned)
		}
	}
	assertSecNoCyrillic(t, "EN B35 security report", h)

	legacy, err := renderLegacyHTML(r)
	if err != nil {
		t.Fatal(err)
	}
	lh := string(legacy)
	for _, want := range []string{"How to check the result.", "is not a verdict"} {
		if !strings.Contains(lh, want) {
			t.Errorf("EN legacy report missing %q", want)
		}
	}
	assertSecNoCyrillic(t, "EN B35 legacy report", lh)
}

func TestB35SecurityEnglishCalmAndIncomplete(t *testing.T) {
	t.Setenv("DIAGNORIUM_LANG", "en")

	calm, err := RenderHTML(b35CalmReport())
	if err != nil {
		t.Fatal(err)
	}
	ch := string(calm)
	for _, want := range []string{"No obvious problems found", "No changes needed", "This is not an antivirus check"} {
		if !strings.Contains(ch, want) {
			t.Errorf("EN calm report missing %q", want)
		}
	}
	assertSecNoCyrillic(t, "EN B35 calm report", ch)

	incomplete := &Report{
		Modules: []Module{{ID: moduleServices, Title: "Windows services", Status: "timeout"}},
	}
	out, err := RenderHTML(incomplete)
	if err != nil {
		t.Fatal(err)
	}
	ih := string(out)
	if strings.Contains(ih, "No changes needed") || strings.Contains(ih, "no changes are needed") {
		t.Error("EN incomplete report must not claim no changes are needed")
	}
	for _, want := range []string{"The check is incomplete", "What could not be determined"} {
		if !strings.Contains(ih, want) {
			t.Errorf("EN incomplete report missing %q", want)
		}
	}
	assertSecNoCyrillic(t, "EN B35 incomplete report", ih)
}

func TestB35SecurityNoFindingsMethod(t *testing.T) {
	if b35CalmReport().NoFindings() != true {
		t.Error("calm report should have no findings")
	}
	if b35FindingReport().NoFindings() != false {
		t.Error("report with findings must not be marked clean")
	}
	// A familiar Microsoft service outside the Windows folder is not a finding.
	familiar := &Report{
		Modules:  b35Modules(),
		Services: []Service{{Name: "MicrosoftEdge", DisplayName: "Microsoft Edge", State: "Running", PathName: `C:\Program Files\Microsoft\Edge\msedge.exe`}},
	}
	if !familiar.NoFindings() {
		t.Error("only familiar Program Files services should count as no findings")
	}
}
