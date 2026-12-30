package concisehtml

import (
	"encoding/json"
	"regexp"
	"strings"
	"testing"

	"github.com/martiyanov/diagnorium-go/internal/reportmodel"
)

func baseReport() *reportmodel.Report {
	total, avail, load := 4096.0, 1840.0, 55.0
	freeGB, freePct, sizeGB := 43.0, 68.0, 63.0
	smart := false
	return &reportmodel.Report{
		CollectedAtUTC: "2026-12-23T12:18:44Z",
		DurationSec:    8.5,
		Elevated:       false,
		Agent:          reportmodel.Agent{Version: "1.7.3"},
		OS:             reportmodel.OS{Caption: "Майкрософт Windows 11 Домашняя", Build: "26100", SystemDrive: "C:"},
		CPU:            reportmodel.CPU{Name: "Intel(R) Core(TM) i7-4770 CPU @ 3.40GHz", Cores: 4, LogicalProcessors: 4},
		Memory:         reportmodel.Memory{TotalMB: &total, AvailableMB: &avail, LoadPercent: &load},
		Volumes:        []reportmodel.Volume{{DriveLetter: "C:", SizeGB: &sizeGB, FreeGB: &freeGB, FreePercent: &freePct}},
		Disks:          []reportmodel.Disk{{FriendlyName: "SSD", HealthStatus: "Healthy", OperationalStatus: "OK", SmartCountersAvailable: smart}},
		Startup:        reportmodel.Startup{Count: 3},
	}
}

func TestConciseReportCalm(t *testing.T) {
	out, err := Generate(baseReport())
	if err != nil {
		t.Fatal(err)
	}
	h := string(out)
	for _, want := range []string{"Проблем не найдено", "Других проблем не обнаружено", "Проверки, которые удалось выполнить", "Подробные измерения для специалиста"} {
		if !strings.Contains(h, want) {
			t.Errorf("missing %q", want)
		}
	}
	dataRe := regexp.MustCompile(`(?s)<script type="application/json" id="diagnorium-data">(.*?)</script>`)
	if m := dataRe.FindStringSubmatch(h); m == nil {
		t.Fatal("embedded report data is missing")
	} else {
		var got reportmodel.Report
		if err := json.Unmarshal([]byte(m[1]), &got); err != nil {
			t.Fatalf("embedded report data is not valid JSON: %v", err)
		}
		if got.CPU.Name != "Intel(R) Core(TM) i7-4770 CPU @ 3.40GHz" || got.Memory.TotalMB == nil || *got.Memory.TotalMB != 4096 {
			t.Fatalf("embedded report data does not match the report: %+v", got.CPU)
		}
	}
	body := dataRe.ReplaceAllString(h, "")
	for _, allowed := range []string{"https://www.hwinfo.com/download/", "https://crystalmark.info/en/software/crystaldiskinfo/", "https://diagnorium.ru/guides/hwinfo-cooling/", "https://www.google.com/ai"} {
		body = strings.ReplaceAll(body, allowed, "")
	}
	for _, banned := range []string{"<script", "http://", "https://", "<form", "<link", "<img", "thermal.acpi", "Win32_StartupCommand", "ACPI", "HealthStatus", "ESTABLISHED"} {
		if strings.Contains(body, banned) {
			t.Errorf("concise report contains unwanted %q", banned)
		}
	}
	if len(out) > 80000 {
		t.Errorf("report too large: %d bytes", len(out))
	}
}

func TestConciseReportProblemsAndEscape(t *testing.T) {
	r := baseReport()
	r.Elevated = true
	little := 7.0
	pct := 5.0
	r.Volumes[0].FreeGB, r.Volumes[0].FreePercent = &little, &pct
	gpuName := `<script>alert(1)</script> NVIDIA`
	date := "2018-01-01"
	r.GPUs = []reportmodel.GPU{{Name: gpuName, DriverVersion: "1.0", DriverDate: &date}}
	r.Diagnostics.ModuleResults = []reportmodel.ModuleResult{{ID: "thermal.acpi", Status: "error", Error: strp("go_collector_error")}}
	out, err := Generate(r)
	if err != nil {
		t.Fatal(err)
	}
	h := string(out)
	for _, want := range []string{"Найдено 1 замечание", "мало свободного места", "Что сделать", "Драйвер видеокарты давно не обновлялся", "Датчик температуры", "&lt;script&gt;alert(1)&lt;/script&gt;"} {
		if !strings.Contains(h, want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Contains(h, "<script>alert(1)") {
		t.Fatal("untrusted GPU name was not escaped")
	}
	visible := regexp.MustCompile(`(?s)<script type="application/json" id="diagnorium-data">.*?</script>`).ReplaceAllString(h, "")
	for _, banned := range []string{"thermal.acpi", "go_collector_error", "Win32_StartupCommand", "HealthStatus"} {
		if strings.Contains(visible, banned) {
			t.Errorf("report leaks internal term %q", banned)
		}
	}
}

func strp(s string) *string { return &s }

func TestConciseReportDoesNotPraiseFailedEvents(t *testing.T) {
	r := baseReport()
	r.Diagnostics.ModuleResults = []reportmodel.ModuleResult{
		{ID: "memory.usage", Status: "ok"}, {ID: "volumes.summary", Status: "ok"},
		{ID: "storage.health", Status: "ok"}, {ID: "startup.inventory", Status: "ok"},
		{ID: "gpu.summary", Status: "ok"}, {ID: "bios.summary", Status: "ok"},
		{ID: "events.summary", Status: "error", Error: strp("access_denied")},
	}
	out, err := Generate(r)
	if err != nil {
		t.Fatal(err)
	}
	h := string(out)
	if strings.Contains(h, "журнал без аварий") {
		t.Fatal("failed events module must not be reported as a clean log")
	}
	if !strings.Contains(h, "Журнал сбоев") || !strings.Contains(h, "не выполнена") {
		t.Fatal("failed events module must be listed in NotChecked")
	}
}

func TestConciseReportHighCPUAndStartupHelp(t *testing.T) {
	r := baseReport()
	load := 100.0
	r.CPU.LoadPercent = &load
	r.CPU.LogicalProcessors = 4
	normChrome, normOther := 62.5, 12.5
	rawChrome, rawOther := 250.0, 50.0
	r.Processes.TopCPU = []reportmodel.ProcessCPU{
		{Name: "chrome.exe", PID: 10, CPUPercentRaw: &rawChrome, CPUPercentNormalized: &normChrome},
		{Name: "other.exe", PID: 11, CPUPercentRaw: &rawOther, CPUPercentNormalized: &normOther},
	}
	r.Startup.Count = 12
	out, err := Generate(r)
	if err != nil {
		t.Fatal(err)
	}
	h := string(out)
	for _, want := range []string{"Почему загружен процессор", "chrome.exe", "62,5%", "other.exe", "за 15 секунд", "Автозагрузка: как отключить лишнее", "12 видимых записей", "Ctrl+Shift+Esc"} {
		if !strings.Contains(h, want) {
			t.Errorf("missing %q", want)
		}
	}
	// Low CPU load must not show a "why CPU is loaded" section.
	r.CPU.LoadPercent = nil
	r.Processes.TopCPU = nil
	out, err = Generate(r)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(out), "Почему загружен процессор") {
		t.Error("CPU block must not appear when load is unknown")
	}
}

func TestConciseReportHelpLinks(t *testing.T) {
	out, err := Generate(baseReport())
	if err != nil {
		t.Fatal(err)
	}
	h := string(out)
	for _, want := range []string{"Температура и SMART", "https://www.hwinfo.com/download/", "https://crystalmark.info/en/software/crystaldiskinfo/", "https://diagnorium.ru/guides/hwinfo-cooling/"} {
		if !strings.Contains(h, want) {
			t.Errorf("missing %q", want)
		}
	}
}

func TestConciseReportBottleneckCandidates(t *testing.T) {
	r := baseReport()
	cpuLoad := 100.0
	memLoad := 88.0
	hdd := "HDD"
	r.CPU.LoadPercent = &cpuLoad
	r.Memory.LoadPercent = &memLoad
	r.Volumes[0].MediaType = &hdd
	r.Startup.Count = 14
	norm, raw := 62.5, 250.0
	r.Processes.TopCPU = []reportmodel.ProcessCPU{{Name: "chrome.exe", CPUPercentRaw: &raw, CPUPercentNormalized: &norm}}
	out, err := Generate(r)
	if err != nil {
		t.Fatal(err)
	}
	h := string(out)
	for _, want := range []string{
		"Узкие места: что можно сказать по текущим данным",
		"Процессор был загружен на 100%",
		"chrome.exe — 62,5%",
		"Возможный ограничитель — память",
		"Системный диск — HDD",
		"Автозагрузка: много видимых записей",
		"Чего не хватает для точного вывода",
		"Нет FPS и загрузки GPU",
		"не диагноз",
	} {
		if !strings.Contains(h, want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Contains(h, "подтверждённого узкого места нет") {
		t.Error("with candidates, the no-bottleneck lead must not be shown")
	}
}

func TestConciseReportNoBottleneckClaimWithoutData(t *testing.T) {
	out, err := Generate(baseReport())
	if err != nil {
		t.Fatal(err)
	}
	h := string(out)
	if !strings.Contains(h, "Узкие места: что можно сказать по текущим данным") {
		t.Fatal("bottleneck section missing")
	}
	if !strings.Contains(h, "подтверждённого узкого места нет") {
		t.Fatal("expected honest no-bottleneck lead on base data")
	}
	if strings.Contains(h, "Процессор был загружен на 100%") {
		t.Error("CPU candidate must not appear without CPU load")
	}
}

func TestConciseReportCPUHeadingMatchesMeasurement(t *testing.T) {
	r := baseReport()
	load := 90.0
	r.CPU.LoadPercent = &load
	out, err := Generate(r)
	if err != nil {
		t.Fatal(err)
	}
	h := string(out)
	if !strings.Contains(h, "Процессор был загружен на 90%") {
		t.Fatal("CPU candidate heading must use the measured load")
	}
	if strings.Contains(h, "Процессор был загружен на 100%") {
		t.Fatal("CPU candidate heading must not claim 100% when the measurement is 90%")
	}
}

func TestSummarySharedAndNoConfidence(t *testing.T) {
	r := baseReport()
	little := 7.0
	pct := 5.0
	r.Volumes[0].FreeGB, r.Volumes[0].FreePercent = &little, &pct
	items := SummaryFor(r)
	if len(items) < 3 || len(items) > 5 {
		t.Fatalf("want 3–5 summary items, got %d: %+v", len(items), items)
	}
	foundSpace := false
	for _, it := range items {
		if strings.Contains(strings.ToLower(it.Label+it.Title+it.Text+it.Action), "уверен") {
			t.Errorf("summary exposes confidence wording: %+v", it)
		}
		if strings.Contains(it.Title, "мало свободного места") {
			foundSpace = true
		}
	}
	if !foundSpace {
		t.Errorf("summary should lead with the serious disk-space finding: %+v", items)
	}
	out, err := Generate(r)
	if err != nil {
		t.Fatal(err)
	}
	h := string(out)
	if strings.Contains(strings.ToLower(h), "уверенность") {
		t.Fatal("concise report still mentions confidence")
	}
	for _, it := range items {
		if !strings.Contains(h, it.Title) {
			t.Errorf("HTML missing shared summary title %q", it.Title)
		}
	}
	if !strings.Contains(h, "Коротко") {
		t.Fatal("HTML missing summary block")
	}
}

func TestConciseReportNextStepsWithoutGlossary(t *testing.T) {
	out, err := Generate(baseReport())
	if err != nil {
		t.Fatal(err)
	}
	h := string(out)
	for _, want := range []string{"Что делать дальше", "Если не хочется разбираться"} {
		if !strings.Contains(h, want) {
			t.Errorf("report missing %q", want)
		}
	}
	for _, gone := range []string{"Термины простыми словами", `class="terms"`, "Не знаете, что значит слово", "SSD и HDD"} {
		if strings.Contains(h, gone) {
			t.Errorf("report must not contain removed glossary markup %q", gone)
		}
	}
}
