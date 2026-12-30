package main

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// 1.8.0 UI guard: battery tile, "Get a second opinion" block, the 16-check
// counters and the Go bridge. The Windows files are not compiled by `go test`
// on macOS/Linux, so they are checked as source text, like the other GUI
// guards in this package.

func ui180Read(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	return string(b)
}

func ui180Dict(t *testing.T) map[string]map[string]string {
	t.Helper()
	return webviewI18N(t, webviewReadUI(t))
}

func TestUI180CountersAndScopeList(t *testing.T) {
	ui := webviewReadUI(t)
	dict := ui180Dict(t)
	for key, want := range map[string][2]string{
		"diag.scope.count":         {"16 проверок", "16 checks"},
		"diag.scope.foot":          {"16 диагностических проверок · отчёт остаётся на этом компьютере", "16 diagnostic checks · the report stays on this computer"},
		"diag.scan.countInitial":   {"0 из 16", "0 of 16"},
		"diag.scope.battery.title": {"Батарея", "Battery"},
		"diag.scope.battery.desc":  {"ёмкость, износ и оценка времени работы", "capacity, wear and runtime estimate"},
	} {
		if dict["ru"][key] != want[0] {
			t.Errorf("RU %q = %q, want %q", key, dict["ru"][key], want[0])
		}
		if dict["en"][key] != want[1] {
			t.Errorf("EN %q = %q, want %q", key, dict["en"][key], want[1])
		}
	}
	for _, want := range []string{
		`data-i18n="diag.scope.count">16 проверок<`,
		`data-i18n="diag.scan.countInitial">0 из 16<`,
		`aria-valuemax="16"`,
		`const TOTAL = 16;`,
		`<span class="num">05</span>`,
		`data-i18n="diag.scope.battery.title"`,
		`data-i18n="diag.scope.battery.desc"`,
	} {
		if !strings.Contains(ui, want) {
			t.Errorf("ui.html is missing %q", want)
		}
	}
	if strings.Contains(ui, "15 проверок") || strings.Contains(ui, "15 checks") ||
		strings.Contains(ui, "0 из 15") || strings.Contains(ui, "0 of 15") ||
		strings.Contains(ui, "15 диагностических") || strings.Contains(ui, "15 diagnostic") ||
		strings.Contains(ui, `aria-valuemax="15"`) || strings.Contains(ui, "const TOTAL = 15;") {
		t.Error("ui.html still contains the old 15-check counter")
	}
	// 05 "Battery" belongs to the "what is checked" list, after 04.
	i04 := strings.Index(ui, `data-i18n="diag.scope.crashes.title"`)
	i05 := strings.Index(ui, `data-i18n="diag.scope.battery.title"`)
	iEnd := strings.Index(ui, `class="context-foot"`)
	if !(i04 >= 0 && i05 > i04 && iEnd > i05) {
		t.Error("the 05 Battery item must sit after 04 Crashes and before the scope footer")
	}
}

func TestUI180BatteryTile(t *testing.T) {
	ui := webviewReadUI(t)
	dict := ui180Dict(t)
	for key, want := range map[string][2]string{
		"ov.battery":              {"Батарея", "Battery"},
		"ov.batteryDisclaimer":    {"Оценка, а не замер: время зависит от нагрузки, яркости и настроек питания", "An estimate, not a measurement: runtime depends on load, screen brightness and power settings"},
		"ov.batteryNearDesign":    {"Ёмкость близка к проектной", "Capacity is close to the design value"},
		"ov.batteryRuntimeMains":  {"Питание от сети — оценка времени появится на батарее", "On mains power — the time estimate will appear on battery"},
		"ov.batteryRuntimeNone":   {"Оценку времени Windows не предоставила", "Windows did not provide a time estimate"},
		"ov.batteryRuntimeFull":   {"При полном заряде и той же нагрузке: ≈ {v}", "At full charge and the same load: ≈ {v}"},
		"ov.batteryRuntimeNew":    {"Расчёт для новой батареи при той же нагрузке: ≈ {v} — не заявленная производителем автономность", "New battery at the same load (calculated): ≈ {v} — not the manufacturer's claimed battery life"},
		"ov.batteryRuntimeNowWin": {"Осталось при текущей нагрузке: ≈ {v} (оценка Windows)", "Remaining at the current load: ≈ {v} (Windows estimate)"},
		"ov.batteryRuntimeNow":    {"Осталось при текущей нагрузке: ≈ {v}", "Remaining at the current load: ≈ {v}"},
		"ov.batteryUnavailable": {
			"Не удалось получить сведения о батарее: Windows не сообщила, есть ли она, и не отдала её параметры. Это не значит, что батареи нет.",
			"Could not get battery information: Windows did not say whether a battery is present and did not return its parameters. This does not mean there is no battery.",
		},
		"ov.batteryUnavailableHint": {
			"Проверьте службу WMI и повторите проверку.",
			"Check the WMI service and run the check again.",
		},
		"ov.batteryRetention": {
			"Сохраняется примерно {retention}% проектной ёмкости. При той же нагрузке время работы может быть меньше примерно на {wear}%.",
			"About {retention}% of the design capacity remains. At the same load, battery life may be about {wear}% shorter.",
		},
	} {
		if dict["ru"][key] != want[0] {
			t.Errorf("RU %q = %q, want %q", key, dict["ru"][key], want[0])
		}
		if dict["en"][key] != want[1] {
			t.Errorf("EN %q = %q, want %q", key, dict["en"][key], want[1])
		}
	}
	for _, want := range []string{
		`id="rd-tile-battery" hidden`,
		`id="ov-battery-bar"`,
		`id="ov-battery-sub"`,
		`id="ov-battery-meaning"`,
		`id="ov-battery-runtime"`,
		`id="ov-battery-note" data-i18n="ov.batteryDisclaimer"`,
		`data-i18n="ov.batteryDisclaimer"`,
		`function fmtMinutes(v)`,
		`t("ov.batteryWh"`,
		`t("ov.batteryCycles"`,
		`t("ov.batteryCharge"`,
		`t("ov.batteryMains"`,
		`t("ov.batteryRetention"`,
		`t("ov.batteryNearDesign")`,
		`t("ov.batteryRuntimeMains")`,
		`t("ov.batteryRuntimeNone")`,
		`t("ov.batteryRuntimeNowWin"`,
		`t("ov.batteryRuntimeFull"`,
		`t("ov.batteryRuntimeNew"`,
		`retention >= 95`,
		`ov.battery && typeof ov.battery === "object"`,
		`bt.hidden = !hasBatteryData`,
		`const unavailable = !!b && b.data_unavailable === true;`,
		`t("ov.batteryUnavailable")`,
		`t("ov.batteryUnavailableHint")`,
		`if (batteryNote) batteryNote.hidden = true;`,
		`Math.max(0, Math.min(100, retention || 0))`,
		`const fullWh = numOrNull(b.full_wh), designWh = numOrNull(b.design_wh);`,
		`t("ov.batteryNoRetention")`,
	} {
		if !strings.Contains(ui, want) {
			t.Errorf("ui.html is missing battery tile code %q", want)
		}
	}
	// The tile sits between Stability and Completeness in DOM order.
	iStab := strings.Index(ui, `id="rd-tile-stability"`)
	iBat := strings.Index(ui, `id="rd-tile-battery"`)
	iComp := strings.Index(ui, `id="rd-tile-completeness"`)
	if !(iStab >= 0 && iBat > iStab && iComp > iBat) {
		t.Error("rd-tile-battery must be placed after Stability and before Check completeness")
	}
	// No health-score style verdicts in the battery tile or its renderer.
	iStart := strings.Index(ui, "// Battery: capacity retention")
	iEnd := strings.Index(ui, "// Completeness is metadata")
	if iStart < 0 || iEnd < iStart {
		t.Fatal("battery renderer block not found")
	}
	batteryJS := ui[iStart:iEnd]
	for _, forbidden := range []string{"Health Score", "пора менять", "замените батарею", "изношена на", "проработает ровно"} {
		if strings.Contains(batteryJS, forbidden) {
			t.Errorf("battery tile must not contain verdict wording %q", forbidden)
		}
	}
	if strings.Contains(ui[iBat:iComp], "Health Score") {
		t.Error("battery tile markup must not mention Health Score")
	}
}

func TestUI180SecondOpinionBlock(t *testing.T) {
	ui := webviewReadUI(t)
	dict := ui180Dict(t)
	const warnRU = "Diagnorium ничего не отправляет автоматически. Проверьте текст перед отправкой. Google — внешний сервис со своей политикой обработки данных. Ответ ИИ может содержать ошибки и не заменяет проверку специалистом."
	if dict["ru"]["ai.warn"] != warnRU {
		t.Errorf("RU ai.warn = %q", dict["ru"]["ai.warn"])
	}
	if !strings.Contains(dict["en"]["ai.warn"], "never sends anything automatically") || !strings.Contains(dict["en"]["ai.warn"], "Google is an external service") {
		t.Errorf("EN ai.warn is incomplete: %q", dict["en"]["ai.warn"])
	}
	for key, want := range map[string][2]string{
		"ai.kicker": {"Второе мнение", "Second opinion"},
		"ai.title":  {"Получить второе мнение", "Get a second opinion"},
		"ai.show":   {"Показать текст для ИИ", "Show the text for AI"},
		"ai.copy":   {"Скопировать", "Copy"},
		"ai.save":   {"Сохранить TXT…", "Save TXT…"},
		"ai.google": {"Открыть ИИ-режим Google", "Open Google AI Mode"},
		"ai.copied": {"Скопировано", "Copied"},
	} {
		if dict["ru"][key] != want[0] {
			t.Errorf("RU %q = %q, want %q", key, dict["ru"][key], want[0])
		}
		if dict["en"][key] != want[1] {
			t.Errorf("EN %q = %q, want %q", key, dict["en"][key], want[1])
		}
	}
	for _, want := range []string{
		`<article class="result-ai" id="result-ai" hidden`,
		`id="result-ai-title" data-i18n="ai.title"`,
		`data-i18n="ai.warn"`,
		`id="ai-preview"`,
		`<summary data-i18n="ai.show"`,
		`<textarea id="ai-text" rows="10" readonly spellcheck="false" aria-label="Текст сводки для ИИ" data-i18n-aria-label="a11y.aiText"></textarea>`,
		`id="ai-copy-btn" data-i18n="ai.copy"`,
		`id="ai-save-btn" data-i18n="ai.save"`,
		`id="ai-google-btn" data-i18n="ai.google"`,
		`id="ai-status" role="status" aria-live="polite" hidden`,
		`function renderResultAI(summary)`,
		`renderResultAI(r.ai_summary);`,
		`await win.copyText(text);`,
		`await win.saveAIText(text);`,
		`await win.openExternal("google-ai");`,
		`setAIStatus(t("ai.copied"))`,
		`setAIStatus(t("common.savedPrefix") + baseName(saved))`,
		`setAIStatus(t("ai.googleOpened"))`,
		`text.trim().length > 0`,
	} {
		if !strings.Contains(ui, want) {
			t.Errorf("ui.html is missing second-opinion hook %q", want)
		}
	}
	// The block goes after "What to do next" and before the report notes.
	iNext := strings.Index(ui, `id="result-nextsteps"`)
	iAI := strings.Index(ui, `id="result-ai"`)
	iNote := strings.Index(ui, `id="save-note"`)
	if !(iNext >= 0 && iAI > iNext && iNote > iAI) {
		t.Error("result-ai must sit after result-nextsteps and before save-note")
	}
	// The summary is only ever shown in a readonly textarea; no auto-send.
	if strings.Contains(ui, "autofocus") || strings.Contains(ui, "window.open(") {
		t.Error("the second-opinion block must not auto-focus or open windows itself")
	}
	if !strings.Contains(ui, "connect-src 'none'") {
		t.Error("ui.html: CSP connect-src 'none' must stay")
	}
}

func TestUI180GoBridgeAndLinks(t *testing.T) {
	mainSrc := ui180Read(t, "main_windows.go")
	for _, want := range []string{
		`AISummary string ` + "`json:\"ai_summary,omitempty\"`",
		`aiSummary := concisehtml.AISummary(report)`,
		`AISummary: aiSummary`,
		`"copyText":`,
		`"saveAIText":`,
		`g.copyText`,
		`g.saveAIText`,
	} {
		if !strings.Contains(mainSrc, want) {
			t.Errorf("main_windows.go is missing %q", want)
		}
	}
	// The summary text must never be written to the local GUI log.
	logLine := regexp.MustCompile(`logGUI\([^\n]*`)
	for _, m := range logLine.FindAllString(mainSrc, -1) {
		if strings.Contains(m, "aiSummary") || strings.Contains(m, "AISummary") {
			t.Errorf("main_windows.go logs the AI summary: %s", m)
		}
	}
	links := ui180Read(t, "links_windows.go")
	for _, want := range []string{
		`"google-ai": "https://www.google.com/ai"`,
	} {
		if !strings.Contains(links, want) {
			t.Errorf("links_windows.go is missing %q", want)
		}
	}
	clip := ui180Read(t, "clipboard_windows.go")
	for _, want := range []string{
		`func (g *gui) copyText(text string) error`,
		`OpenClipboard(0)`,
		`SetClipboardData(win.CF_UNICODETEXT`,
		`clipboardSetText`,
	} {
		if !strings.Contains(clip, want) {
			t.Errorf("clipboard_windows.go is missing %q", want)
		}
	}
	if strings.Contains(clip, "logGUI") {
		t.Error("clipboard_windows.go must not log the copied text")
	}
	aisave := ui180Read(t, "aisave_windows.go")
	for _, want := range []string{
		`func (g *gui) saveAIText(text string) (string, error)`,
		`"Diagnorium-svodka-dlya-II.txt"`,
		`"Diagnorium-summary-for-AI.txt"`,
		`Текст (*.txt)|*.txt`,
		`Text (*.txt)|*.txt`,
		`InitialDirPath: initialDir`,
		`downloadsDir()`,
		`writeFileMode(dst, []byte(text))`,
		`win.OFN_OVERWRITEPROMPT`,
		`aiSummaryFilter()`,
		`ensureTXTExt(dlg.FilePath)`,
	} {
		if !strings.Contains(aisave, want) {
			t.Errorf("aisave_windows.go is missing %q", want)
		}
	}
	if strings.Contains(aisave, "logGUI") {
		t.Error("aisave_windows.go must not log the summary text")
	}
}

// The About card explains local-first behaviour next to the update note:
// external pages open only by an explicit user action and never receive the
// report automatically.
func TestUI180AboutPrivacyNote(t *testing.T) {
	ui := webviewReadUI(t)
	dict := ui180Dict(t)
	const ru = "Диагностика локальна. Внешние страницы (ИИ-режим Google, HWiNFO и др.) открываются только по вашему действию; отчёт им автоматически не передаётся."
	const en = "Diagnostics is local. External pages (Google AI Mode, HWiNFO, etc.) open only when you choose them; the report is never sent to them automatically."
	if dict["ru"]["about.privacyNote"] != ru {
		t.Errorf("RU about.privacyNote = %q", dict["ru"]["about.privacyNote"])
	}
	if dict["en"]["about.privacyNote"] != en {
		t.Errorf("EN about.privacyNote = %q", dict["en"]["about.privacyNote"])
	}
	if !strings.Contains(ui, `<p class="small" data-i18n="about.privacyNote">`+ru+`</p>`) {
		t.Error("ui.html: about.privacyNote markup is missing or not a translated leaf paragraph")
	}
	iNet := strings.Index(ui, `data-i18n="about.networkNote"`)
	iPriv := strings.Index(ui, `data-i18n="about.privacyNote"`)
	iResult := strings.Index(ui, `id="update-result"`)
	if !(iNet >= 0 && iPriv > iNet && iResult > iPriv) {
		t.Error("about.privacyNote must sit right after about.networkNote, before update-result")
	}
}

func TestUI180NativeFallback(t *testing.T) {
	src := ui180Read(t, "fallback_windows.go")
	for _, want := range []string{
		`quickTotal: 16`,
		`quickBatteryLine string`,
		`quickAISummary   string`,
		`quickAIStatus    string`,
		`batteryLine = concisehtml.BatteryLine(report)`,
		`aiSummary = concisehtml.AISummary(report)`,
		`v.quickBatteryLine = batteryLine`,
		`v.quickAISummary = aiSummary`,
		`if v.quickBatteryLine != ""`,
		`clipboardSetText(v.quickAISummary)`,
		`externalURL("google-ai")`,
		`case "quick.aicopy":`,
		`case "quick.aigoogle":`,
		`"quick.aicopy":`,
		`"quick.aigoogle":`,
		`16 ПРОВЕРОК`, `16 CHECKS`,
		`16 диагностических проверок`, `16 diagnostic checks`,
		`applang.T("Батарея", "Battery")`,
		`applang.T("Скопировать сводку для ИИ", "Copy the summary for AI")`,
		`applang.T("Открыть ИИ-режим Google", "Open Google AI Mode")`,
		`aiY := by + 116`,
	} {
		if !strings.Contains(src, want) {
			t.Errorf("fallback_windows.go is missing %q", want)
		}
	}
	// The new AI row must stay above the footer at the minimum 680 px window:
	// by = top + 226 = 342; worst case bottom = by + 116 + 60 + 42 + 34 = 594.
	// footerY at 680 = 638.
	if 342+116+60+42+34 >= 680-42 {
		t.Fatal("native battery/AI row would overlap the footer at the minimum window height")
	}
}
