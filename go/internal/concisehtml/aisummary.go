package concisehtml

import (
	"fmt"
	"sort"
	"strings"

	"github.com/martiyanov/diagnorium-go/internal/applang"
	"github.com/martiyanov/diagnorium-go/internal/reportmodel"
)

const aiPromptRU = "Проанализируй результаты диагностики Windows. Отдели измеренные факты от предположений. Объясни, какие показатели могут быть связаны с замедлением компьютера. Предложи сначала безопасные бесплатные действия и способы проверить их результат. Не рекомендуй покупку комплектующих без подтверждённой необходимости и проверки совместимости. Не делай выводов по отсутствующим данным. Ответь простым языком."

const aiPromptEN = "Analyze the Windows diagnostic results. Separate measured facts from assumptions. Explain which indicators may be related to the computer's slowness. Suggest safe, free steps first and how to verify their result. Do not recommend buying components without a confirmed need and a compatibility check. Do not draw conclusions from missing data. Answer in plain language."

// AISummary returns the clean, allowlisted plain-text summary that the user can
// copy or save and pass to an external AI service. It is generated locally:
// nothing is sent anywhere, and the text deliberately excludes the computer
// and user names, serial numbers, process and startup app names, network
// addresses and personal file paths. The same text is embedded in the concise
// HTML report and offered in the in-app result screen.
func AISummary(r *reportmodel.Report) string {
	if r == nil {
		return ""
	}
	v := buildView(r)
	return aiSummaryFrom(r, &v)
}

func aiSummaryFrom(r *reportmodel.Report, v *view) string {
	if r == nil || v == nil {
		return ""
	}
	var b strings.Builder
	sec := func(title string) {
		if b.Len() > 0 {
			b.WriteString("\n")
		}
		b.WriteString(title)
		b.WriteString("\n")
	}
	item := func(format string, args ...any) {
		fmt.Fprintf(&b, format+"\n", args...)
	}

	b.WriteString(tr("Diagnorium — сводка для ИИ", "Diagnorium — summary for AI"))
	b.WriteString("\n")
	b.WriteString(tr(
		"Сокращённая сводка по белому списку полей: без имени компьютера и пользователя, серийных номеров, имён программ и автозагрузки, сетевых адресов и личных файлов. Подготовлена локально; Diagnorium ничего не отправляет автоматически.",
		"A shortened summary built from an allowlist: no computer or user name, serial numbers, program or startup names, network addresses or personal files. Prepared locally; Diagnorium does not send anything automatically.",
	))
	b.WriteString("\n")

	// --- Check metadata -----------------------------------------------------
	sec(tr("ПРОВЕРКА", "CHECK"))
	item("- %s: %s", tr("Тип", "Type"), tr("быстрая проверка Windows", "Windows quick check"))
	version := strings.TrimSpace(v.Version)
	if version != "" {
		if rv := strings.TrimSpace(r.Agent.RulesVersion); rv != "" {
			item("- %s: %s (%s %s)", tr("Версия Diagnorium", "Diagnorium version"), version, tr("правила", "rules"), rv)
		} else {
			item("- %s: %s", tr("Версия Diagnorium", "Diagnorium version"), version)
		}
	}
	if v.Date != "" {
		item("- %s: %s", tr("Дата проверки", "Check date"), v.Date)
	}
	if v.Duration != "" {
		item("- %s: %s", tr("Длительность", "Duration"), v.Duration)
	}

	// --- Computer configuration --------------------------------------------
	sec(tr("КОМПЬЮТЕР", "COMPUTER"))
	if osName := cleanOS(r.OS.Caption, r.OS.Build); osName != "" {
		line := osName
		if arch := strings.TrimSpace(r.OS.Architecture); arch != "" {
			line += ", " + arch
		}
		item("- %s: %s", tr("ОС", "OS"), line)
	}
	if cpu := cleanCPU(r.CPU.Name); cpu != "" {
		line := cpu
		if r.CPU.Cores > 0 && r.CPU.LogicalProcessors > 0 {
			line += trf("; ядер: %d, потоков: %d", "; cores: %d, threads: %d", r.CPU.Cores, r.CPU.LogicalProcessors)
		}
		if r.CPU.LoadPercent != nil {
			line += trf("; загрузка в момент проверки: %s%%", "; load at the time of the check: %s%%", inum(*r.CPU.LoadPercent))
		}
		item("- %s: %s", tr("Процессор", "Processor"), line)
	}
	if r.Memory.TotalMB != nil || r.Memory.AvailableMB != nil || r.Memory.LoadPercent != nil {
		parts := make([]string, 0, 3)
		if r.Memory.TotalMB != nil {
			parts = append(parts, trf("%s ГБ всего", "%s GB total", fmt1(*r.Memory.TotalMB/1024)))
		}
		if r.Memory.AvailableMB != nil {
			parts = append(parts, trf("свободно %s МБ", "free %s MB", inum(*r.Memory.AvailableMB)))
		}
		if r.Memory.LoadPercent != nil {
			parts = append(parts, trf("занято %s%%", "%s%% in use", fmt1(*r.Memory.LoadPercent)))
		}
		item("- %s: %s", tr("Память", "Memory"), strings.Join(parts, "; "))
	}
	if len(r.GPUs) > 0 {
		names := make([]string, 0, len(r.GPUs))
		for _, g := range r.GPUs {
			if name := strings.TrimSpace(g.Name); name != "" {
				names = append(names, name)
			}
		}
		if len(names) > 0 {
			item("- %s: %s", tr("Видеокарты", "Graphics"), strings.Join(names, "; "))
		}
	}
	if vol := systemVolume(r); vol != nil {
		parts := make([]string, 0, 4)
		if vol.FreeGB != nil {
			parts = append(parts, trf("свободно %s ГБ", "free %s GB", fmt1(*vol.FreeGB)))
		}
		if vol.SizeGB != nil {
			parts = append(parts, trf("всего %s ГБ", "total %s GB", fmt1(*vol.SizeGB)))
		}
		if vol.FreePercent != nil {
			parts = append(parts, fmt1(*vol.FreePercent)+"%")
		}
		if vol.MediaType != nil {
			if mt := strings.ToUpper(strings.TrimSpace(*vol.MediaType)); mt != "" {
				parts = append(parts, trf("тип: %s", "type: %s", mt))
			}
		}
		if len(parts) > 0 {
			drive := strings.TrimSpace(vol.DriveLetter)
			if drive != "" {
				item("- %s %s — %s", tr("Системный диск", "System drive"), drive, strings.Join(parts, ", "))
			}
		}
	}
	if len(r.Memory.Pagefiles) > 0 {
		names := make([]string, 0, len(r.Memory.Pagefiles))
		for _, pf := range r.Memory.Pagefiles {
			if name := strings.TrimSpace(pf.Name); name != "" {
				names = append(names, name)
			}
		}
		if len(names) > 0 {
			item("- %s: %s", tr("Файл подкачки", "Page file"), strings.Join(names, "; "))
		}
	}
	if r.Startup.Count > 0 {
		item("- %s: %d %s (%s)", tr("Автозагрузка", "Startup"), r.Startup.Count,
			countWord(r.Startup.Count, "видимая запись", "видимые записи", "видимых записей", "visible entry", "visible entries"),
			tr("задачи и службы Windows в список не входят", "Windows tasks and services are not included"))
	}
	if blk := batteryBlockFor(r); blk != nil {
		if blk.Unavailable {
			item("- %s: %s", tr("Батарея", "Battery"), tr("не удалось получить сведения о батарее (это не значит, что батареи нет)", "could not get battery information (this does not mean there is no battery)"))
		} else {
			parts := make([]string, 0, len(blk.Rows)+1)
			if blk.Retention != "" {
				parts = append(parts, trf("остаточная ёмкость: %s", "retained capacity: %s", blk.Retention))
			}
			for _, row := range blk.Rows {
				parts = append(parts, row.Label+": "+row.Value)
			}
			line := "- " + tr("Батарея", "Battery") + ": " + strings.Join(parts, "; ")
			b.WriteString(line)
			b.WriteString("\n")
			if blk.Meaning != "" {
				item("  %s", blk.Meaning)
			}
			for _, n := range blk.Notes {
				if strings.Contains(n, tr("Оценка времени — ориентир", "Runtime is an estimate")) {
					item("  %s", n)
				}
			}
		}
	}

	// --- Findings -----------------------------------------------------------
	sec(tr("ЧТО НАШЛА ПРОВЕРКА", "WHAT THE CHECK FOUND"))
	findings := append(append([]finding(nil), v.Serious...), v.Notes...)
	if len(findings) == 0 {
		item("- %s", tr("Замечаний и наблюдений нет по доступным данным.", "No issues or observations in the available data."))
	}
	for _, f := range findings {
		item("- [%s] %s", f.Label, f.Title)
		if f.What != "" {
			item("  %s", f.What)
		}
		if f.Detail != "" {
			item("  %s: %s", tr("Основание", "Evidence"), f.Detail)
		}
		if f.Action != "" {
			item("  %s: %s", tr("Что сделать", "What to do"), f.Action)
		}
	}

	// --- Everything else that passed ----------------------------------------
	sec(tr("ЧТО ПРОШЛО БЕЗ ЗАМЕЧАНИЙ ПО ДОСТУПНЫМ ДАННЫМ", "WHAT PASSED IN THE AVAILABLE DATA"))
	if okLine := strings.TrimSpace(v.OKLine); okLine != "" {
		item("- %s", okLine)
	} else {
		item("- %s", tr("Данных для положительного вывода нет.", "No data for a positive conclusion."))
	}

	// --- Next steps ---------------------------------------------------------
	sec(tr("ЧТО ДЕЛАТЬ ДАЛЬШЕ", "WHAT TO DO NEXT"))
	if len(v.NextSteps) == 0 {
		item("- %s", tr("Отдельных действий Diagnorium не предлагает.", "Diagnorium suggests no specific actions."))
	}
	for i, ns := range v.NextSteps {
		line := fmt.Sprintf("%d. %s", i+1, ns.Title)
		if strings.TrimSpace(ns.Text) != "" {
			line += " — " + strings.TrimSpace(ns.Text)
		}
		b.WriteString(line)
		b.WriteString("\n")
		if strings.TrimSpace(ns.How) != "" {
			item("   %s: %s", tr("Как проверить", "How to check"), strings.TrimSpace(ns.How))
		}
	}

	// --- Limitations --------------------------------------------------------
	sec(tr("ОГРАНИЧЕНИЯ ПРОВЕРКИ", "CHECK LIMITATIONS"))
	allLimits := append(append([]string(nil), v.NotChecked...), v.BottleneckLimits...)
	hasTempNotChecked := false
	for _, s := range v.NotChecked {
		low := strings.ToLower(s)
		if strings.Contains(low, "температура под нагрузкой") || strings.Contains(low, "temperature under load") {
			hasTempNotChecked = true
		}
	}
	seen := map[string]bool{}
	for _, s := range allLimits {
		s = strings.TrimSpace(s)
		if s == "" || seen[s] {
			continue
		}
		low := strings.ToLower(s)
		if hasTempNotChecked && (strings.Contains(low, "нет температуры под нагрузкой") || strings.Contains(low, "no temperature under load")) {
			continue
		}
		seen[s] = true
		item("- %s", s)
	}
	item("- %s", tr("Это один снимок на момент проверки, а не длительное наблюдение.", "This is a single snapshot at the time of the check, not continuous monitoring."))

	// --- Prompt -------------------------------------------------------------
	sec(tr("ВОПРОС К ИИ", "QUESTION FOR AI"))
	if applang.IsEN() {
		b.WriteString(aiPromptEN)
	} else {
		b.WriteString(aiPromptRU)
	}
	b.WriteString("\n")

	return sanitizeAIText(b.String(), r)
}

// systemVolume finds the system volume the same way the report passport does.
func systemVolume(r *reportmodel.Report) *reportmodel.Volume {
	if r == nil {
		return nil
	}
	sys := normDrive(r.OS.SystemDrive)
	for i := range r.Volumes {
		if sys != "" && normDrive(r.Volumes[i].DriveLetter) == sys {
			return &r.Volumes[i]
		}
	}
	if sys == "" && len(r.Volumes) > 0 {
		return &r.Volumes[0]
	}
	return nil
}

// sanitizeAIText removes names that must not leave the machine in the AI
// summary: startup app names, process names and disk model/serial-like friendly
// names. The report itself keeps them for the user; only the allowlisted AI
// text is rewritten. Replacements are generic words in the current language.
func sanitizeAIText(text string, r *reportmodel.Report) string {
	if r == nil || text == "" {
		return text
	}
	type pair struct{ old, new string }
	pairs := make([]pair, 0, 16)
	seen := map[string]bool{}
	prog := tr("программа", "program")
	startup := tr("программа из автозагрузки", "startup program")
	drive := tr("накопитель", "storage drive")
	add := func(s, repl string) {
		s = strings.TrimSpace(s)
		if len([]rune(s)) < 4 {
			return
		}
		key := strings.ToLower(s)
		if seen[key] || genericAIToken(key) {
			return
		}
		seen[key] = true
		pairs = append(pairs, pair{s, repl})
	}
	for _, e := range r.Startup.Entries {
		add(e.Name, startup)
	}
	for _, p := range r.Processes.TopCPU {
		add(p.Name, prog)
	}
	for _, p := range r.Processes.TopMemory {
		add(p.Name, prog)
	}
	for _, d := range r.Disks {
		add(d.FriendlyName, drive)
	}
	sort.SliceStable(pairs, func(i, j int) bool {
		return len([]rune(pairs[i].old)) > len([]rune(pairs[j].old))
	})
	for _, p := range pairs {
		text = strings.ReplaceAll(text, p.old, p.new)
	}
	return text
}

// genericAIToken lists OS-level names that are not app-specific and should not
// be replaced if they ever appear in a finding.
func genericAIToken(lower string) bool {
	switch lower {
	case "windows", "system", "idle", "registry", "memory compression", "system interrupts":
		return true
	}
	return false
}
