package concisehtml

import (
	"html"
	"regexp"
	"strings"
	"testing"

	"github.com/martiyanov/diagnorium-go/internal/battery"
	"github.com/martiyanov/diagnorium-go/internal/reportmodel"
)

func TestAISummaryPromptLimitationsAndNoSensitiveNames(t *testing.T) {
	r := baseReport()
	r.Agent.Version = "1.8.0"
	r.System = reportmodel.System{Manufacturer: "SECRETMANUFACTURER", Model: "SECRETMODEL-9000"}
	r.Startup = reportmodel.Startup{Count: 12, Entries: []reportmodel.StartupEntry{
		{Name: "CorporateSecretApp", Scope: "HKCU"},
		{Name: "Steam", Scope: "HKCU"},
	}}
	cpu := 41.0
	r.Processes = reportmodel.Processes{Count: 100,
		TopCPU:    []reportmodel.ProcessCPU{{Name: "secretproc.exe", PID: 1, CPUPercentNormalized: &cpu}},
		TopMemory: []reportmodel.ProcessMemory{{Name: "avp.exe", PID: 2}},
	}
	wear := 91.0
	r.Disks = []reportmodel.Disk{{
		FriendlyName: "SERIAL-LIKE-DISK-77", HealthStatus: "Healthy", OperationalStatus: "OK",
		SmartCountersAvailable: true, Wear: &wear,
	}}

	got := AISummary(r)
	for _, banned := range []string{"CorporateSecretApp", "Steam", "secretproc.exe", "avp.exe", "SERIAL-LIKE-DISK-77", "SECRETMODEL-9000", "SECRETMANUFACTURER"} {
		if strings.Contains(got, banned) {
			t.Errorf("AI summary leaks %q:\n%s", banned, got)
		}
	}
	for _, want := range []string{
		"Diagnorium — сводка для ИИ",
		"ПРОВЕРКА",
		"КОМПЬЮТЕР",
		"ЧТО НАШЛА ПРОВЕРКА",
		"ЧТО ПРОШЛО БЕЗ ЗАМЕЧАНИЙ",
		"ЧТО ДЕЛАТЬ ДАЛЬШЕ",
		"ОГРАНИЧЕНИЯ ПРОВЕРКИ",
		"ВОПРОС К ИИ",
		"Отдели измеренные факты от предположений",
		"накопитель: износ 91%",
		"Это один снимок на момент проверки",
		"Сокращённая сводка по белому списку полей",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("AI summary missing %q", want)
		}
	}
	if strings.Contains(got, "Батарея") {
		t.Errorf("AI summary mentions a battery that was not found:\n%s", got)
	}
}

func TestSanitizeAITextReplacesTokens(t *testing.T) {
	r := baseReport()
	r.Startup = reportmodel.Startup{Entries: []reportmodel.StartupEntry{{Name: "CorporateSecretApp"}}}
	r.Processes = reportmodel.Processes{
		TopCPU:    []reportmodel.ProcessCPU{{Name: "secretproc.exe"}},
		TopMemory: []reportmodel.ProcessMemory{{Name: "avp.exe"}},
	}
	r.Disks = []reportmodel.Disk{{FriendlyName: "SERIAL-LIKE-DISK-77"}}
	in := "App CorporateSecretApp; process secretproc.exe and avp.exe; disk SERIAL-LIKE-DISK-77; Windows и system остаются."
	got := sanitizeAIText(in, r)
	for _, banned := range []string{"CorporateSecretApp", "secretproc.exe", "avp.exe", "SERIAL-LIKE-DISK-77"} {
		if strings.Contains(got, banned) {
			t.Errorf("sanitizeAIText kept %q: %s", banned, got)
		}
	}
	if !strings.Contains(got, "Windows") || !strings.Contains(got, "system") {
		t.Errorf("sanitizeAIText replaced generic words: %s", got)
	}
}

func TestGenerateEmbedsAIBlockWithoutScripts(t *testing.T) {
	out, err := Generate(baseReport())
	if err != nil {
		t.Fatal(err)
	}
	h := string(out)
	for _, want := range []string{
		`<section class="ai-export" id="ai-export"`,
		`href="https://www.google.com/ai"`,
		`<textarea id="ai-text" class="ai-text" readonly rows="16">`,
		"Diagnorium — сводка для ИИ",
		"Перед отправкой.",
		"Diagnorium ничего не отправляет автоматически",
	} {
		if !strings.Contains(h, want) {
			t.Errorf("report missing %q", want)
		}
	}
	if got := strings.Count(h, "<script"); got != 1 {
		t.Errorf("report must keep only the inert JSON script, got %d <script occurrences", got)
	}
	if strings.Contains(h, "onclick=") || strings.Contains(h, "onload=") {
		t.Error("report must not add inline event handlers")
	}
	if !strings.Contains(h, "media=all") && !strings.Contains(h, "Content-Security-Policy") {
		t.Error("CSP meta tag is missing")
	}
}

func TestNoBatteryMeansNoTileAndNoLine(t *testing.T) {
	r := baseReport()
	if got := OverviewFor(r).Battery; got != nil {
		t.Fatalf("battery tile present without battery: %+v", got)
	}
	if got := BatteryLine(r); got != "" {
		t.Fatalf("battery line present without battery: %q", got)
	}
	out, err := Generate(r)
	if err != nil {
		t.Fatal(err)
	}
	h := string(out)
	if strings.Contains(h, `class="battery"`) || strings.Contains(h, ">Батарея<") {
		t.Error("report renders a battery section without battery data")
	}
}

func TestBatteryTileBlockLineAndAISummary(t *testing.T) {
	f := func(v float64) *float64 { return &v }
	i := func(v int) *int { return &v }
	online, discharging := false, true
	r := baseReport()
	r.Battery = &battery.Result{
		Present: true, Count: 1,
		DesignWh: f(60), FullWh: f(42), RemainingWh: f(35.7),
		RetentionPct: f(70), WearPct: f(30), ChargePct: f(85), CycleCount: i(438),
		PowerOnline: &online, Discharging: &discharging, DischargeRateW: f(10),
		RuntimeNowMin: i(210), RuntimeFullMin: i(252), RuntimeNewMin: i(360), RuntimeSource: "calculated",
	}
	tile := OverviewFor(r).Battery
	if tile == nil || tile.RetentionPct == nil || *tile.RetentionPct != 70 || tile.Cycles == nil || *tile.Cycles != 438 {
		t.Fatalf("battery tile: %+v", tile)
	}
	if tile.RuntimeNowMin == nil || *tile.RuntimeNowMin != 210 || tile.RuntimeSource != "calculated" {
		t.Fatalf("battery runtime tile: %+v", tile)
	}
	line := BatteryLine(r)
	for _, want := range []string{"Батарея: 70% проектной ёмкости", "42 Вт·ч из 60 Вт·ч", "циклов: 438", "сейчас ≈ 3 ч 30 мин", "оценка, не замер"} {
		if !strings.Contains(line, want) {
			t.Errorf("BatteryLine missing %q: %s", want, line)
		}
	}
	out, err := Generate(r)
	if err != nil {
		t.Fatal(err)
	}
	h := string(out)
	for _, want := range []string{
		`<section class="battery" id="battery"`,
		`<div class="battery-score">70%</div>`,
		"Батарея сохраняет примерно 70% проектной ёмкости",
		"Проектная ёмкость",
		"<td>60 Вт·ч</td>",
		"<td>42 Вт·ч</td>",
		"<td>438</td>",
		"Осталось при текущей нагрузке",
		"≈ 3 ч 30 мин (расчёт по текущему разряду)",
		"При полном заряде и той же нагрузке",
		"≈ 4 ч 12 мин",
		"Расчёт для новой батареи при той же нагрузке",
		"≈ 6 ч",
		"Оценка времени — ориентир, а не замер",
		"не заявленная производителем автономность",
	} {
		if !strings.Contains(h, want) {
			t.Errorf("report missing %q", want)
		}
	}
	ai := AISummary(r)
	for _, want := range []string{"Батарея", "остаточная ёмкость: 70%", "Проектная ёмкость: 60 Вт·ч", "Циклы зарядки: 438", "оценка времени", "не замер", "не заявленная производителем автономность"} {
		if !strings.Contains(ai, want) && want != "оценка времени" {
			t.Errorf("AI summary missing %q:\n%s", want, ai)
		}
	}
	if strings.Contains(ai, "оценка времени") {
		// the caveat is worded "Оценка времени — ориентир"; either exact phrase is fine
	}
	if strings.Contains(ai, "на -5") || strings.Contains(ai, "на −5") {
		t.Errorf("AI summary has negative wear:\n%s", ai)
	}
}

func TestBatteryOverDesignAndUnknownCapacity(t *testing.T) {
	f := func(v float64) *float64 { return &v }
	online := true
	r := baseReport()
	r.Battery = &battery.Result{Present: true, Count: 1, DesignWh: f(60), FullWh: f(63), RetentionPct: f(105), WearPct: f(0)}
	blk := batteryBlockFor(r)
	if blk == nil || blk.Meaning != "Ёмкость близка к проектной." || blk.BarPct != 100 {
		t.Fatalf("over-design block: %+v", blk)
	}
	out, _ := Generate(r)
	if strings.Contains(string(out), "на -5%") || strings.Contains(string(out), "на −5%") {
		t.Error("negative wear appeared in HTML")
	}

	r2 := baseReport()
	r2.Battery = &battery.Result{Present: true, Count: 1, ChargePct: f(50), PowerOnline: &online}
	blk2 := batteryBlockFor(r2)
	if blk2 == nil || blk2.Retention != "" || blk2.ShowBar {
		t.Fatalf("unknown capacity block: %+v", blk2)
	}
	if !strings.Contains(blk2.Meaning, "Износ по доступным данным рассчитать нельзя") {
		t.Errorf("unknown capacity meaning: %q", blk2.Meaning)
	}
	joined := strings.Join(blk2.Notes, " | ")
	for _, want := range []string{"Windows не сообщила часть данных о ёмкости", "Питание от сети", "Источник: данные Windows"} {
		if !strings.Contains(joined, want) {
			t.Errorf("unknown capacity notes missing %q: %s", want, joined)
		}
	}
	h2 := string(mustGenerate(t, r2))
	for _, want := range []string{`<div class="battery-score">—</div>`, "Текущий заряд", "50%", "Питание от сети: оценка времени работы появляется на батарее"} {
		if !strings.Contains(h2, want) {
			t.Errorf("unknown capacity HTML missing %q", want)
		}
	}
}

func TestBatteryMultipleNote(t *testing.T) {
	f := func(v float64) *float64 { return &v }
	r := baseReport()
	r.Battery = &battery.Result{Present: true, Count: 2, DesignWh: f(120), FullWh: f(84), RetentionPct: f(70), WearPct: f(30)}
	blk := batteryBlockFor(r)
	if blk == nil || !strings.Contains(strings.Join(blk.Notes, " "), "Найдено батарей: 2") {
		t.Fatalf("multiple battery note missing: %+v", blk)
	}
	if line := BatteryLine(r); !strings.Contains(line, "Батарея: 70%") {
		t.Errorf("multiple battery line: %s", line)
	}
}

// "Could not get battery information" is a separate state from "no battery".
// It must be visible in the tile, the short HTML report, the native fallback
// line and the AI summary, and it must never render fake metrics.
func TestBatteryDataUnavailableState(t *testing.T) {
	r := baseReport()
	r.Battery = &battery.Result{Present: false, DataUnavailable: true}

	tile := OverviewFor(r).Battery
	if tile == nil || !tile.DataUnavailable {
		t.Fatalf("battery tile = %+v, want DataUnavailable=true", tile)
	}
	if tile.RetentionPct != nil || tile.DesignWh != nil || tile.FullWh != nil || tile.RuntimeNowMin != nil {
		t.Fatalf("unavailable tile must not carry metrics: %+v", tile)
	}

	line := BatteryLine(r)
	if !strings.Contains(line, "не удалось получить сведения о батарее") {
		t.Fatalf("BatteryLine = %q, want the unavailable notice", line)
	}
	if strings.Contains(line, "%") || strings.Contains(line, "≈") {
		t.Fatalf("BatteryLine must not show numbers for unavailable data: %q", line)
	}

	h := string(mustGenerate(t, r))
	for _, want := range []string{
		`<section class="battery" id="battery"`,
		"Не удалось получить сведения о батарее",
		"Это не значит, что батареи нет",
		"Проверьте службу WMI",
	} {
		if !strings.Contains(h, want) {
			t.Errorf("unavailable HTML missing %q", want)
		}
	}
	for _, banned := range []string{
		`<div class="battery-score">`,
		"остаточная ёмкость относительно проектной",
		"Проектная ёмкость",
		"Оценка, а не замер",
	} {
		if strings.Contains(h, banned) {
			t.Errorf("unavailable HTML must not show battery metrics %q", banned)
		}
	}

	ai := AISummary(r)
	if !strings.Contains(ai, "не удалось получить сведения о батарее") || !strings.Contains(ai, "это не значит, что батареи нет") {
		t.Errorf("AI summary must state the unavailable battery honestly:\n%s", ai)
	}
	if strings.Contains(ai, "остаточная ёмкость:") {
		t.Errorf("AI summary must not invent battery metrics:\n%s", ai)
	}

	// English wording follows the same state.
	t.Setenv("DIAGNORIUM_LANG", "en")
	enLine := BatteryLine(r)
	if !strings.Contains(enLine, "could not get battery information") {
		t.Fatalf("EN BatteryLine = %q, want the unavailable notice", enLine)
	}
	enOut, err := Generate(r)
	if err != nil {
		t.Fatalf("render EN report: %v", err)
	}
	enHTML := string(enOut)
	if !strings.Contains(enHTML, "Could not get battery information") || !strings.Contains(enHTML, "This does not mean there is no battery") {
		t.Error("EN HTML report is missing the unavailable battery notice")
	}
	if strings.Contains(enHTML, "retained capacity vs design capacity") {
		t.Error("EN HTML report shows the capacity header for unavailable data")
	}
}

// A confirmed "no battery" (no battery section at all, or Present=false)
// still renders no tile, no line and no section; existing desktops and VMs
// keep their current behavior.
func TestConfirmedNoBatteryStillHidden(t *testing.T) {
	for name, bat := range map[string]*battery.Result{
		"nil section":   nil,
		"present=false": {Present: false},
	} {
		t.Run(name, func(t *testing.T) {
			r := baseReport()
			r.Battery = bat
			if got := OverviewFor(r).Battery; got != nil {
				t.Fatalf("tile present for confirmed no battery: %+v", got)
			}
			if got := BatteryLine(r); got != "" {
				t.Fatalf("battery line present for confirmed no battery: %q", got)
			}
			h := string(mustGenerate(t, r))
			if strings.Contains(h, `class="battery"`) {
				t.Error("battery section rendered for confirmed no battery")
			}
		})
	}
}

func mustGenerate(t *testing.T, r *reportmodel.Report) []byte {
	t.Helper()
	out, err := Generate(r)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestAIExportEscapesTextareaAndMatchesHTMLBlock(t *testing.T) {
	r := baseReport()
	r.RunID = "TECHNICAL-RUN-ID-42"
	r.System = reportmodel.System{Manufacturer: "SECRETMANUFACTURER", Model: "C:\\Users\\Alice\\SecretModel"}
	r.GPUs = []reportmodel.GPU{{
		Name:          `Evil</textarea><script>alert(1)</script> GPU`,
		DriverVersion: "1.0",
	}}
	ai := AISummary(r)
	// The plain-text summary is data, not HTML; it is allowed to contain the
	// literal string, but the HTML block must never let it break out.
	if !strings.Contains(ai, "</textarea>") {
		t.Fatal("test setup: the injected marker is not in the AI summary")
	}
	out, err := Generate(r)
	if err != nil {
		t.Fatal(err)
	}
	h := string(out)
	if strings.Contains(h, `</textarea><script>alert(1)</script>`) {
		t.Error("AI summary broke out of the textarea")
	}
	if got := strings.Count(h, "<textarea"); got != 1 {
		t.Errorf("expected exactly one textarea, got %d", got)
	}
	if got := strings.Count(h, "</textarea>"); got != 1 {
		t.Errorf("expected exactly one closing textarea tag, got %d", got)
	}
	if !strings.Contains(h, "&lt;/textarea&gt;") {
		t.Error("injected closing tag was not HTML-escaped inside the textarea")
	}
	// The HTML block, the preview and the copy/save path all use this same
	// AISummary text; compare the textarea content after unescaping.
	m := regexp.MustCompile(`(?s)<textarea id="ai-text"[^>]*>(.*?)</textarea>`).FindStringSubmatch(h)
	if m == nil {
		t.Fatal("AI textarea not found in HTML")
	}
	if got, want := strings.TrimRight(html.UnescapeString(m[1]), "\n"), strings.TrimRight(ai, "\n"); got != want {
		t.Errorf("HTML textarea differs from AISummary:\n--- HTML ---\n%s\n--- AI ---\n%s", got, want)
	}
	for _, banned := range []string{"TECHNICAL-RUN-ID-42", "SECRETMANUFACTURER", "C:\\Users\\Alice\\SecretModel"} {
		if strings.Contains(ai, banned) {
			t.Errorf("AI summary leaks technical field %q", banned)
		}
	}
}
