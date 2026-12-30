// Package concisehtml renders the short, plain-Russian user report for a
// Diagnorium quick check. The old 636 KB site-style report stays in
// internal/reporthtml for the legacy web page; the GUI now writes this report:
// verdict first, then only things worth attention, then "everything else is OK".
// No executable scripts, forms, external resources or network. One inert
// application/json block carries the report data so the same HTML file can be
// opened in the site report viewer or attached to the individual-review form.
package concisehtml

import (
	"bytes"
	"encoding/json"
	"html/template"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/martiyanov/diagnorium-go/internal/applang"
	"github.com/martiyanov/diagnorium-go/internal/reportmodel"
	"github.com/martiyanov/diagnorium-go/internal/reportstyle"
)

// ModuleName maps a collector module ID to the same plain-Russian name the
// report uses. Progress events use it so the UI never invents its own labels.
func ModuleName(id string) string {
	if name, ok := moduleNames[id]; ok {
		return tr(name, enModuleNames[id])
	}
	return id
}

var moduleNames = map[string]string{
	"system.model":        "Модель компьютера",
	"bios.summary":        "BIOS",
	"os.summary":          "Операционная система",
	"cpu.summary":         "Процессор",
	"memory.usage":        "Память",
	"gpu.summary":         "Видеокарта",
	"volumes.summary":     "Диски и место",
	"storage.health":      "Состояние дисков",
	"startup.inventory":   "Автозагрузка",
	"processes.snapshot":  "Запущенные программы",
	"events.summary":      "Журнал сбоев",
	"drivers.display_net": "Драйверы",
	"security.antivirus":  "Защита от вирусов",
	"thermal.acpi":        "Датчик температуры",
	"battery.health":      "Батарея",
	"cleanup.sizes":       "Размер временных файлов",
}

const (
	sevHigh = 3
	sevMed  = 2
	sevInfo = 1
	sevLow  = 0
)

type finding struct {
	Severity int
	Label    string
	Title    string
	What     string
	Detail   string
	Action   string
	Category string
}

type kv struct {
	Label string
	Value string
}

type cpuProcRow struct {
	Name    string
	Percent string
}

type bottleneck struct {
	Title      string
	Confidence string
	Evidence   string
	Action     string
	Area       string
}

// SummaryItem is a short, user-facing conclusion shared by the in-app result
// screen and the top of the HTML report. It is derived from the same view as
// the full report, so GUI and HTML cannot drift apart.
type SummaryItem struct {
	Kind   string `json:"kind"`
	Label  string `json:"label,omitempty"`
	Title  string `json:"title"`
	Text   string `json:"text,omitempty"`
	Action string `json:"action,omitempty"`
	// Area links a summary item to the Quick Scan tile it explains
	// (B123 "answer next to the number"): cpu, memory, disk, startup or
	// stability. Empty when no tile matches the finding.
	Area string `json:"area,omitempty"`
}

// tileAreaFor maps a finding category to a Quick Scan tile in the GUI.
// Categories without a matching tile (BIOS, GPU, page file) deliberately
// return "" so the UI never attaches a finding to the wrong number.
func tileAreaFor(category string) string {
	switch category {
	case "cpu":
		return "cpu"
	case "memory":
		return "memory"
	case "disk", "space":
		return "disk"
	case "events":
		return "stability"
	case "startup":
		return "startup"
	default:
		return ""
	}
}

type view struct {
	Title            string
	Headline         string
	Lead             string
	Passport         string
	Date             string
	Duration         string
	Serious          []finding
	Notes            []finding
	OKLine           string
	NotChecked       []string
	Technical        []kv
	Version          string
	CPUProcLoad      string
	CPUProcs         []cpuProcRow
	CPUProcNote      string
	ShowStartupHelp  bool
	StartupCount     string
	ShowTechLinks    bool
	BottleneckLead   string
	Bottlenecks      []bottleneck
	BottleneckLimits []string
	Summary          []SummaryItem
	NextSteps        []NextStep
	Battery          *batteryBlock
	AIExport         string
}

func labelFor(sev int) string {
	switch sev {
	case sevHigh:
		return tr("Важно", "Important")
	case sevMed:
		return tr("Стоит исправить", "Worth fixing")
	case sevInfo:
		return tr("К сведению", "For information")
	default:
		return tr("Мелочь", "Minor")
	}
}

func fnum(v float64) string {
	s := strconv.FormatFloat(v, 'f', 1, 64)
	if applang.IsEN() {
		return s
	}
	return strings.ReplaceAll(s, ".", ",")
}
func inum(v float64) string { return strconv.FormatInt(int64(math.Round(v)), 10) }

func plural(n int, one, few, many string) string {
	m10, m100 := n%10, n%100
	if m10 == 1 && m100 != 11 {
		return one
	}
	if m10 >= 2 && m10 <= 4 && (m100 < 12 || m100 > 14) {
		return few
	}
	return many
}

func parseDate(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	if len(s) >= 10 {
		if t, err := time.Parse("2006-01-02", s[:10]); err == nil {
			return t, true
		}
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t, true
	}
	return time.Time{}, false
}

func ageYears(date string, ref time.Time) (float64, bool) {
	t, ok := parseDate(date)
	if !ok {
		return 0, false
	}
	return ref.Sub(t).Hours() / 24 / 365.25, true
}

var (
	reGPUClock = regexp.MustCompile(`\(R\)|\(TM\)| CPU| @`)
	reClock    = regexp.MustCompile(`(\d+)\.(\d+)\s*GHz`)
)

func cleanCPU(s string) string {
	s = strings.TrimSpace(s)
	s = reGPUClock.ReplaceAllString(s, "")
	if applang.IsEN() {
		s = reClock.ReplaceAllString(s, ", $1.$2 GHz")
	} else {
		s = reClock.ReplaceAllString(s, ", $1,$2 ГГц")
	}
	s = strings.Join(strings.Fields(s), " ")
	// "i5-8250U , 1,60 ГГц": the removed "CPU @" left a space before the comma.
	s = strings.ReplaceAll(s, " ,", ",")
	return s
}

func cleanOS(s string, build string) string {
	s = strings.TrimSpace(s)
	if applang.IsEN() {
		s = strings.ReplaceAll(s, "Microsoft ", "")
	} else {
		s = strings.ReplaceAll(s, "Майкрософт ", "")
	}
	s = strings.Join(strings.Fields(s), " ")
	if build != "" && !strings.Contains(s, build) {
		s += trf(" (сборка %s)", " (build %s)", build)
	}
	return s
}

func driverDate(version string, date *string) string {
	if date == nil || strings.TrimSpace(*date) == "" {
		return ""
	}
	return ruDate(*date)
}

func ruDate(s string) string {
	if t, ok := parseDate(s); ok {
		if applang.IsEN() {
			return t.Format("2006-01-02")
		}
		return t.Format("02.01.2006")
	}
	return s
}

func ruDiskStatus(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "healthy":
		return tr("исправен", "healthy")
	case "ok":
		return tr("в порядке", "OK")
	case "unknown":
		return tr("неизвестно", "unknown")
	case "warning":
		return tr("предупреждение", "warning")
	default:
		return s
	}
}

// Generate builds the standalone concise report.
func Generate(r *reportmodel.Report) ([]byte, error) {
	if r == nil {
		return nil, nil
	}
	v := buildView(r)
	v.AIExport = aiSummaryFrom(r, &v)
	var buf bytes.Buffer
	tpl := pageTemplate
	if applang.IsEN() {
		tpl = pageTemplateEN
	}
	if err := template.Must(template.New("concise").Parse(tpl)).Execute(&buf, v); err != nil {
		return nil, err
	}
	// Keep the concise report human-readable, but make it self-describing for
	// the site viewer and the report-request form. encoding/json escapes '<',
	// '>' and '&', so report data cannot terminate the script element early.
	data, err := json.Marshal(r)
	if err != nil {
		return nil, err
	}
	block := make([]byte, 0, len(data)+64)
	block = append(block, `<script type="application/json" id="diagnorium-data">`...)
	block = append(block, data...)
	block = append(block, "</script>\n"...)
	out := buf.Bytes()
	if i := bytes.LastIndex(out, []byte("</body>")); i >= 0 {
		out = append(append(append([]byte{}, out[:i]...), block...), out[i:]...)
	} else {
		out = append(out, block...)
	}
	return out, nil
}

// SummaryFor returns the same short conclusions embedded at the top of the
// generated HTML report. The GUI displays these items after a quick scan.
func SummaryFor(r *reportmodel.Report) []SummaryItem {
	if r == nil {
		return nil
	}
	return buildView(r).Summary
}

func summarizeView(v view) []SummaryItem {
	items := make([]SummaryItem, 0, 5)
	add := func(it SummaryItem) {
		if len(items) >= 5 {
			return
		}
		items = append(items, it)
	}
	// Most important findings first, then assumptions about bottlenecks, then
	// observations. Keep the list short: the full report has all details.
	for _, f := range v.Serious {
		if len(items) >= 2 {
			break
		}
		add(SummaryItem{Kind: "important", Label: f.Label, Title: f.Title, Text: f.What, Action: f.Action, Area: tileAreaFor(f.Category)})
	}
	for _, b := range v.Bottlenecks {
		if len(items) >= 4 {
			break
		}
		add(SummaryItem{Kind: "assumption", Label: tr("Предположение", "Assumption"), Title: b.Title, Text: b.Evidence, Action: b.Action, Area: b.Area})
	}
	for _, f := range v.Notes {
		if len(items) >= 4 {
			break
		}
		add(SummaryItem{Kind: "check", Label: f.Label, Title: f.Title, Text: f.What, Action: f.Action, Area: tileAreaFor(f.Category)})
	}
	if len(items) == 0 {
		add(SummaryItem{Kind: "ok", Label: tr("Проблем не найдено", "No problems found"), Title: v.Headline, Text: v.Lead})
	}
	if len(items) < 5 && v.OKLine != "" {
		okTitle := tr("Других проблем не обнаружено", "No other problems found")
		if len(v.NotChecked) > 0 {
			okTitle = tr("Других проблем не обнаружено по доступным данным", "No other problems found in the available data")
		}
		add(SummaryItem{Kind: "ok", Label: okTitle, Title: okTitle, Text: v.OKLine})
	}
	if len(items) < 5 && len(v.NotChecked) > 0 {
		text := tr("Не все проверки дали данные. Подробности — в разделе «Что не проверено» ниже.", "Not all checks produced data. Details are in “What was not checked” below.")
		if len(v.NotChecked) == 1 {
			text = v.NotChecked[0]
		} else if len(v.NotChecked) > 1 {
			text = v.NotChecked[0] + " " + v.NotChecked[1]
			if len(v.NotChecked) > 2 {
				text += trf(" И ещё %d %s — ниже.", " %d more %s below.", len(v.NotChecked)-2,
					countWord(len(v.NotChecked)-2, "ограничение", "ограничения", "ограничений", "limitation", "limitations"))
			}
		}
		add(SummaryItem{Kind: "limit", Label: tr("Что не проверено", "What was not checked"), Title: tr("Часть данных недоступна", "Some data is unavailable"), Text: text})
	}
	if len(items) > 5 {
		items = items[:5]
	}
	return items
}

func buildView(r *reportmodel.Report) view {
	ref := time.Now()
	if t, err := time.Parse(time.RFC3339, r.CollectedAtUTC); err == nil {
		ref = t
	}
	v := view{
		Title:   tr("Отчёт о проверке — Diagnorium", "Diagnorium — check report"),
		Version: r.Agent.Version,
		Date: func() string {
			if applang.IsEN() {
				return ref.Local().Format("2006-01-02 15:04")
			}
			return ref.Local().Format("02.01.2006, 15:04")
		}(),
		Duration: func() string {
			if r.DurationSec <= 0 {
				return ""
			}
			return trf("%s с", "%s s", fnum(r.DurationSec))
		}(),
	}

	var all []finding
	add := func(f finding) { f.Label = labelFor(f.Severity); all = append(all, f) }
	catHas := map[string]bool{}
	mark := func(cat string) { catHas[cat] = true }

	// --- Passport -----------------------------------------------------------
	var parts []string
	if osName := cleanOS(r.OS.Caption, r.OS.Build); osName != "" {
		parts = append(parts, osName)
	}
	if cpu := cleanCPU(r.CPU.Name); cpu != "" {
		parts = append(parts, cpu)
	}
	if r.Memory.TotalMB != nil {
		parts = append(parts, trf("%s ГБ памяти", "%s GB RAM", fnum(*r.Memory.TotalMB/1024)))
	}
	sysVol := ""
	for _, vol := range r.Volumes {
		if strings.EqualFold(strings.TrimSpace(vol.DriveLetter), strings.TrimSpace(r.OS.SystemDrive)) && strings.TrimSpace(vol.DriveLetter) != "" {
			sysVol = strings.TrimSpace(vol.DriveLetter)
			if vol.FreeGB != nil {
				parts = append(parts, trf("%s — %s ГБ свободно", "%s — %s GB free", sysVol, fnum(*vol.FreeGB)))
			}
			break
		}
	}
	if sysVol == "" && len(r.Volumes) > 0 && r.Volumes[0].FreeGB != nil {
		sysVol = strings.TrimSpace(r.Volumes[0].DriveLetter)
		parts = append(parts, trf("%s — %s ГБ свободно", "%s — %s GB free", sysVol, fnum(*r.Volumes[0].FreeGB)))
	}
	v.Passport = strings.Join(parts, " · ")

	// --- Disk health --------------------------------------------------------
	var badDisk []string
	for _, d := range r.Disks {
		health := strings.ToLower(strings.TrimSpace(d.HealthStatus))
		op := strings.ToLower(strings.TrimSpace(d.OperationalStatus))
		reasons := []string{}
		if health != "" && health != "healthy" && health != "ok" && health != "unknown" && health != "unknown failure" {
			reasons = append(reasons, trf("Windows сообщает о состоянии «%s»", "Windows reports state “%s”", d.HealthStatus))
		}
		if strings.Contains(op, "warning") || strings.Contains(op, "unhealthy") || strings.Contains(op, "degraded") || strings.Contains(op, "error") || strings.Contains(op, "fail") || strings.Contains(op, "stressed") {
			reasons = append(reasons, trf("состояние работы «%s»", "operational status “%s”", d.OperationalStatus))
		}
		if d.ReadErrorsUncorrected != nil && *d.ReadErrorsUncorrected > 0 {
			reasons = append(reasons, trf("неисправленные ошибки чтения: %s", "uncorrected read errors: %s", inum(*d.ReadErrorsUncorrected)))
		}
		if d.WriteErrorsUncorrected != nil && *d.WriteErrorsUncorrected > 0 {
			reasons = append(reasons, trf("неисправленные ошибки записи: %s", "uncorrected write errors: %s", inum(*d.WriteErrorsUncorrected)))
		}
		if len(reasons) > 0 {
			badDisk = append(badDisk, d.FriendlyName+": "+strings.Join(reasons, "; "))
		}
	}
	if len(badDisk) > 0 {
		mark("disk")
		add(finding{Severity: sevHigh, Category: "disk",
			Title:  tr("Есть признаки проблемы с накопителем", "Signs of a storage drive problem"),
			What:   tr("Windows сообщает о нештатном состоянии диска или об ошибках чтения/записи. Это повод сначала позаботиться о сохранности файлов.", "Windows reports an abnormal disk state or read/write errors. That is a reason to take care of your files first."),
			Detail: tr("Подробности: ", "Details: ") + strings.Join(badDisk, " · "),
			Action: tr("Сохраните важные файлы на отдельный носитель и проверьте накопитель. Пока риск потери данных не оценён, не запускайте тяжёлые операции вроде переноса системы или восстановления.", "Back up important files to a separate drive and check the storage device. Until the risk of data loss is assessed, avoid heavy operations such as moving the system or recovering data."),
		})
	}
	// B42: wear is an estimate reported by the drive, not a failure verdict.
	var wornDisk []string
	for _, d := range r.Disks {
		if d.Wear != nil && *d.Wear >= 80 {
			wornDisk = append(wornDisk, trf("%s: износ %s%%", "%s: wear %s%%", d.FriendlyName, inum(*d.Wear)))
		}
	}
	if len(wornDisk) > 0 {
		mark("disk")
		add(finding{Severity: sevMed, Category: "disk",
			Title:  tr("Износ накопителя высокий", "High storage wear reported"),
			What:   tr("Накопитель сообщает высокий износ. Это не приговор, но повод заранее позаботиться о копии важных файлов и планировать замену.", "The drive reports high wear. This is not a verdict, but a reason to back up important files in advance and plan a replacement."),
			Detail: tr("По данным Windows: ", "Windows reports: ") + strings.Join(wornDisk, " · "),
			Action: tr("Сохраните важные файлы на отдельный носитель. Проверьте накопитель в фирменной утилите производителя; не покупайте новый диск только по одному числу без проверки.", "Back up important files to another drive. Check the drive with the manufacturer’s tool; do not buy a new drive based on one number alone."),
		})
	}

	// --- Low disk space -----------------------------------------------------
	for i := range r.Volumes {
		vol := &r.Volumes[i]
		if sysVol != "" && !strings.EqualFold(strings.TrimSpace(vol.DriveLetter), sysVol) {
			continue
		}
		if vol.FreeGB == nil || vol.FreePercent == nil {
			continue
		}
		if *vol.FreeGB < 12 || *vol.FreePercent < 10 {
			mark("space")
			action := tr("Освободите место штатными средствами Windows: удалите ненужные файлы и программы, очистите корзину. Не удаляйте вручную папки Windows и Program Files.", "Free up space with the built-in Windows tools: remove unnecessary files and programs, empty the Recycle Bin. Do not delete the Windows and Program Files folders manually.")
			if len(badDisk) > 0 {
				action = tr("Сначала сохраните важные файлы и оцените состояние диска. Чистку отложите до этого.", "Back up important files and check the disk state first. Postpone cleanup until then.")
			}
			add(finding{Severity: sevHigh, Category: "space",
				Title:  trf("На системном диске %s мало свободного места", "Low free space on system drive %s", strings.TrimSpace(vol.DriveLetter)),
				What:   tr("Когда на системном диске мало места, обновления Windows и программы могут работать нестабильно.", "When the system drive is low on space, Windows updates and programs may behave unreliably."),
				Detail: trf("Свободно %s ГБ (%s%%).", "Free: %s GB (%s%%).", fnum(*vol.FreeGB), fnum(*vol.FreePercent)),
				Action: action,
			})
		}
	}

	// --- Memory pressure ----------------------------------------------------
	if r.Memory.LoadPercent != nil || (r.Memory.TotalMB != nil && r.Memory.AvailableMB != nil) {
		load := 0.0
		if r.Memory.LoadPercent != nil {
			load = *r.Memory.LoadPercent
		} else if *r.Memory.TotalMB > 0 {
			load = (1 - *r.Memory.AvailableMB / *r.Memory.TotalMB) * 100
		}
		pressure := load >= 80 || (r.Memory.TotalMB != nil && r.Memory.AvailableMB != nil && *r.Memory.TotalMB > 0 && *r.Memory.AvailableMB / *r.Memory.TotalMB <= 0.1)
		if pressure {
			mark("memory")
			sev := sevMed
			if load >= 90 {
				sev = sevHigh
			}
			detail := trf("Занято %s%% оперативной памяти.", "%s%% of RAM in use.", fnum(load))
			if r.Memory.TotalMB != nil && r.Memory.AvailableMB != nil {
				detail = trf("Занято %s%%: свободно %s МБ из %s МБ.", "%s%% in use: %s MB free of %s MB.", fnum(load), fnum(*r.Memory.AvailableMB), fnum(*r.Memory.TotalMB))
			}
			add(finding{Severity: sev, Category: "memory",
				Title:  tr("На момент проверки память загружена почти полностью", "Memory was almost full at the time of the check"),
				What:   tr("Свободной памяти мало, поэтому компьютер может подтормаживать. Один замер не доказывает, что причина именно в этом.", "There is little free memory, so the computer may stutter. A single measurement does not prove that this is the cause."),
				Detail: detail,
				Action: tr("Закройте лишние вкладки и программы и повторите проверку. Если память снова занята почти полностью, сначала проверьте, какая программа её занимает; решение об увеличении памяти принимайте по точной модели компьютера.", "Close extra tabs and programs and repeat the check. If memory is almost full again, first find out which program is using it; decide on adding memory based on the exact computer model."),
			})
		}
	}

	// --- Pagefile on HDD ----------------------------------------------------
	for _, pf := range r.Memory.Pagefiles {
		if len(pf.Name) < 2 {
			continue
		}
		drive := strings.ToUpper(pf.Name[:1])
		for _, vol := range r.Volumes {
			if !strings.EqualFold(strings.TrimSpace(vol.DriveLetter), drive+":") || vol.MediaType == nil {
				continue
			}
			mt := strings.ToLower(*vol.MediaType)
			if strings.Contains(mt, "hdd") || strings.Contains(mt, "hard") {
				mark("pagefile")
				add(finding{Severity: sevMed, Category: "pagefile",
					Title:  tr("Файл подкачки находится на медленном диске", "The page file is on a slow drive"),
					What:   tr("Windows использует файл подкачки, когда не хватает памяти. Если он на жёстком диске, это может добавлять замедление.", "Windows uses the page file when memory is short. If it is on a hard drive, that can add slowdown."),
					Detail: trf("Файл подкачки: %s; диск %s: определён как жёсткий.", "Page file: %s; drive %s: detected as a hard drive.", pf.Name, drive),
					Action: tr("Не меняйте настройки подкачки без резервной копии. Если в компьютере есть быстрый SSD и на нём достаточно места, специалист может рассмотреть перенос файла подкачки на него.", "Do not change page file settings without a backup. If the computer has a fast SSD with enough free space, a specialist may consider moving the page file there."),
				})
			}
		}
	}

	// --- Events -------------------------------------------------------------
	days := r.Events.WindowDays
	if days <= 0 {
		days = 14
	}
	if len(r.Events.Bugchecks) > 0 {
		mark("events")
		add(finding{Severity: sevHigh, Category: "events",
			Title:  tr("Windows аварийно завершалась", "Windows crashed"),
			What:   tr("В журнале есть запись о критической ошибке Windows. Код ошибки помогает сузить причину, но сам по себе её не называет.", "The event log contains a critical Windows error. The error code helps narrow down the cause, but does not name it on its own."),
			Detail: trf("Аварийных завершений: %d.", "Crashes: %d.", len(r.Events.Bugchecks)),
			Action: tr("Сохраните код и дату ошибки. Проверьте обновления Windows и драйверы на сайте производителя вашей модели. Если ошибка повторится, нужен разбор специалистом.", "Save the error code and date. Check for Windows updates and drivers on your model's manufacturer website. If the error repeats, a specialist needs to review it."),
		})
	} else if len(r.Events.WHEA) > 0 {
		mark("events")
		add(finding{Severity: sevMed, Category: "events",
			Title:  tr("В журнале есть сообщения об ошибках оборудования", "The event log contains hardware error reports"),
			What:   tr("Windows зафиксировала аппаратные ошибки. Это признак, а не установленный диагноз.", "Windows recorded hardware errors. This is a sign, not an established diagnosis."),
			Detail: trf("Сообщений об ошибках оборудования: %d.", "Hardware error reports: %d.", len(r.Events.WHEA)),
			Action: tr("Проверьте обновления и драйверы для точной модели компьютера. Если сообщения повторяются, покажите журнал специалисту.", "Check updates and drivers for the exact computer model. If the messages repeat, show the event log to a specialist."),
		})
	}
	if r.Events.UnexpectedShutdownCount > 0 && len(r.Events.Bugchecks) == 0 {
		if r.Events.UnexpectedShutdownCount >= 2 {
			mark("events")
			add(finding{Severity: sevMed, Category: "events",
				Title:  tr("Windows выключалась неожиданно", "Windows shut down unexpectedly"),
				What:   tr("В журнале есть несколько случаев, когда Windows не завершилась обычным способом. Причина не установлена.", "The event log shows several cases where Windows did not shut down normally. The cause is not established."),
				Detail: trf("Неожиданных выключений за %d дн.: %d.", "Unexpected shutdowns in %d days: %d.", days, r.Events.UnexpectedShutdownCount),
				Action: tr("Проверьте питание и батарею, установите обновления Windows и драйверы. Если компьютер выключается снова, обратитесь к специалисту — нужно смотреть журнал и дампы.", "Check the power supply and battery, install Windows updates and drivers. If the computer shuts down again, contact a specialist: the event log and crash dumps need review."),
			})
		} else {
			mark("events")
			add(finding{Severity: sevInfo, Category: "events",
				Title:  tr("Зафиксировано неожиданное выключение", "An unexpected shutdown was recorded"),
				What:   trf("За %d дней Windows один раз завершилась без обычного выключения. Это бывает при сбое питания, виртуальной машины или программы.", "In %d days Windows shut down once without a normal shutdown. This can happen after a power failure, a virtual machine issue, or a program failure.", days),
				Detail: trf("Неожиданных выключений: %d.", "Unexpected shutdowns: %d.", r.Events.UnexpectedShutdownCount),
				Action: tr("Если это было плановое выключение или сбой виртуальной машины, ничего делать не нужно. Если повторится — проверьте питание и обновления.", "If it was a planned shutdown or a virtual machine issue, nothing needs to be done. If it happens again, check the power supply and updates."),
			})
		}
	}
	if len(r.Events.AppHangs) >= 2 {
		mark("events")
		add(finding{Severity: sevMed, Category: "events",
			Title:  tr("Программы периодически перестают отвечать", "Programs stop responding from time to time"),
			What:   tr("Журнал Windows фиксирует зависания приложений. Он подтверждает симптом, но не называет его причину.", "The Windows event log records application hangs. It confirms the symptom but does not name the cause."),
			Detail: trf("Случаев зависания: %d.", "Hang events: %d.", len(r.Events.AppHangs)),
			Action: tr("Установите обновления Windows и драйверы. Если зависает конкретная программа, переустановите её; если зависает вся система — проверьте память и накопитель.", "Install Windows updates and drivers. If one specific program hangs, reinstall it; if the whole system hangs, check memory and storage."),
		})
	}
	if len(r.Events.UpdateFailures) > 0 {
		mark("events")
		add(finding{Severity: sevMed, Category: "events",
			Title:  tr("В истории обновлений Windows были ошибки", "Windows Update history contains errors"),
			What:   tr("Некоторые попытки установить обновления раньше не удались. Это история за период; сейчас обновления могут работать нормально.", "Some earlier update attempts failed. This is the history for the period; updates may work fine now."),
			Detail: trf("Неудачных попыток: %d.", "Failed attempts: %d.", len(r.Events.UpdateFailures)),
			Action: tr("Откройте «Центр обновления Windows» и проверьте, установлены ли последние обновления. Если ошибки повторяются, воспользуйтесь средствами восстановления Microsoft.", "Open Windows Update and check whether the latest updates are installed. If errors repeat, use Microsoft's recovery tools."),
		})
	}

	// --- Drivers / BIOS / startup ------------------------------------------
	if len(r.GPUs) > 0 {
		var old []string
		basic := false
		for _, g := range r.GPUs {
			if g.DriverDate == nil {
				continue
			}
			age, ok := ageYears(*g.DriverDate, ref)
			if !ok || age < 3 {
				continue
			}
			name := g.Name
			if name == "" {
				name = tr("Видеокарта", "Graphics card")
			}
			if strings.Contains(strings.ToLower(name), "базовый видеоадаптер") || strings.Contains(strings.ToLower(name), "basic display") {
				basic = true
				old = append(old, tr("базовый драйвер Windows, ", "Windows basic driver, ")+driverDate(g.DriverVersion, g.DriverDate))
			} else {
				old = append(old, trf("%s: драйвер от %s", "%s: driver from %s", name, driverDate(g.DriverVersion, g.DriverDate)))
			}
		}
		if len(old) > 0 {
			mark("gpu")
			if basic {
				var nonBasic []string
				for _, g := range r.GPUs {
					if g.Name != "" && !strings.Contains(strings.ToLower(g.Name), "базовый видеоадаптер") {
						nonBasic = append(nonBasic, g.Name)
					}
				}
				title := tr("Установлен базовый драйвер видеокарты", "The basic graphics driver is installed")
				what := tr("Windows использует встроенный базовый драйвер. Для рабочего стола и офисных задач этого достаточно; для игр и графики нужен драйвер производителя видеокарты.", "Windows is using its built-in basic driver. That is enough for the desktop and office tasks; games and graphics need a driver from the graphics card vendor.")
				action := tr("Если изображение чёткое и игры не нужны, ничего делать не нужно. Если нужны игры, графика или вы видите мерцание — установите драйвер с сайта производителя видеокарты или компьютера.", "If the image is sharp and you do not need games, nothing needs to be done. If you need games or graphics, or see flicker, install the driver from the graphics card or computer manufacturer's website.")
				if len(nonBasic) > 0 {
					what = tr("Для части видеоадаптеров Windows использует базовый драйвер; для игр и графики нужен драйвер производителя.", "For some display adapters Windows uses the basic driver; games and graphics need the vendor's driver.")
				}
				add(finding{Severity: sevInfo, Category: "gpu",
					Title: title, What: what,
					Detail: tr("Драйвер: ", "Driver: ") + strings.Join(old, "; ") + ".",
					Action: action,
				})
			} else {
				add(finding{Severity: sevInfo, Category: "gpu",
					Title:  tr("Драйвер видеокарты давно не обновлялся", "The graphics driver has not been updated for a long time"),
					What:   tr("Сам по себе возраст драйвера не означает ошибку или причину тормозов. Это наблюдение, а не диагноз.", "The age of a driver alone does not mean an error or the cause of slowness. This is an observation, not a diagnosis."),
					Detail: tr("Драйвер: ", "Driver: ") + strings.Join(old, "; ") + ".",
					Action: tr("Если есть жалобы на изображение или игры, проверьте обновление на сайте производителя видеокарты или компьютера. Если жалоб нет, можно не трогать.", "If you have issues with the display or games, check for an update on the graphics card or computer manufacturer's website. If there are no issues, you can leave it as is."),
				})
			}
		}
	}
	if age, ok := ageYears(func() string {
		if r.BIOS.ReleaseDate != nil {
			return *r.BIOS.ReleaseDate
		}
		return ""
	}(), ref); ok && age >= 5 {
		mark("bios")
		add(finding{Severity: sevInfo, Category: "bios",
			Title:  tr("BIOS давно не обновлялся", "BIOS has not been updated for a long time"),
			What:   tr("Дата BIOS сама по себе не доказывает проблему. Обновление прошивки — отдельная операция с риском, а не автоматическая рекомендация.", "The BIOS date alone does not prove a problem. Firmware update is a separate risky operation, not an automatic recommendation."),
			Detail: trf("BIOS %s от %s.", "BIOS %s from %s.", r.BIOS.Version, ruDate(*r.BIOS.ReleaseDate)),
			Action: tr("Проверьте на сайте производителя, есть ли для вашей точной модели исправления. Без необходимости и без резервной копии прошивку не обновляйте.", "Check the manufacturer's website for fixes for your exact model. Do not update firmware without a reason and a backup."),
		})
	}
	if r.Startup.Count >= 15 {
		mark("startup")
		add(finding{Severity: sevLow, Category: "startup",
			Title:  tr("Много программ в автозагрузке", "Many startup programs"),
			What:   tr("Большое число записей может замедлять вход в Windows, но само число ещё не доказывает причину.", "A large number of entries can slow sign-in to Windows, but the number alone does not prove the cause."),
			Detail: trf("Видимых записей автозагрузки: %d.", "Visible startup entries: %d.", r.Startup.Count),
			Action: tr("Отключайте только те программы, которыми не пользуетесь. Антивирус, драйверы и средства удалённого доступа оставляйте включёнными.", "Disable only programs you do not use. Leave antivirus, drivers and remote access tools enabled."),
		})
	}

	// --- Sort and split -----------------------------------------------------
	sort.SliceStable(all, func(i, j int) bool { return all[i].Severity > all[j].Severity })
	for _, f := range all {
		if f.Severity >= sevMed {
			v.Serious = append(v.Serious, f)
		} else {
			v.Notes = append(v.Notes, f)
		}
	}
	serious, notes := len(v.Serious), len(v.Notes)
	switch {
	case serious > 0:
		v.Headline = trf("Найдено %d %s", "Found %d %s", serious, countWord(serious, "замечание", "замечания", "замечаний", "issue", "issues"))
		v.Lead = tr("Ниже — что не так и что с этим сделать. Остальные выполненные проверки прошли без замечаний.", "Below is what is wrong and what to do about it. The other completed checks found no issues.")
	case notes > 0:
		v.Headline = tr("Серьёзных проблем не найдено", "No serious problems found")
		v.Lead = trf("Есть %d %s — что стоит проверить. Остальные выполненные проверки прошли без замечаний.", "There are %d %s worth checking. The other completed checks found no issues.", notes, countWord(notes, "наблюдение", "наблюдения", "наблюдений", "observation", "observations"))
	default:
		v.Headline = tr("Проблем не найдено", "No problems found")
		v.Lead = tr("Проверки, которые удалось выполнить, прошли без замечаний.", "The checks that could be completed found no issues.")
	}

	// --- What was not checked ----------------------------------------------
	// Positive "everything is OK" lines below are only allowed for modules
	// that actually completed. A failed collector must never turn into
	// "the log is clean" just because no event finding was produced.
	moduleGood := map[string]bool{}
	for _, m := range r.Diagnostics.ModuleResults {
		st := strings.ToLower(strings.TrimSpace(m.Status))
		if st == "ok" || st == "partial" {
			moduleGood[m.ID] = true
		}
	}
	noModuleInfo := len(r.Diagnostics.ModuleResults) == 0
	moduleOK := func(id string) bool { return noModuleInfo || moduleGood[id] }
	seenMissing := map[string]bool{}
	for _, m := range r.Diagnostics.ModuleResults {
		name := localModuleName(m.ID)
		st := strings.ToLower(strings.TrimSpace(m.Status))
		if st == "ok" || st == "partial" {
			continue
		}
		if st == "skipped" {
			if m.ID == "cleanup.sizes" {
				v.NotChecked = append(v.NotChecked, tr("Размер временных файлов не проверялся: это необязательная проверка.", "Temporary file size was not checked: this is an optional check."))
			} else {
				v.NotChecked = append(v.NotChecked, trf("Проверка «%s» не запускалась.", "The “%s” check did not run.", name))
			}
			seenMissing[m.ID] = true
			continue
		}
		if m.ID == "thermal.acpi" {
			v.NotChecked = append(v.NotChecked, tr("Датчик температуры не ответил. Проверка не измеряет температуру ядра и под нагрузкой — для этого нужны отдельные утилиты (см. ниже).", "The temperature sensor did not respond. This check does not measure core temperature or temperature under load; separate utilities are needed for that (see below)."))
		} else {
			reason := ""
			if m.Error != nil && strings.TrimSpace(*m.Error) != "" {
				reason = " (" + plainError(*m.Error) + ")"
			}
			v.NotChecked = append(v.NotChecked, trf("Проверка «%s» не выполнена%s.", "The “%s” check did not complete%s.", name, reason))
		}
		seenMissing[m.ID] = true
	}
	for id := range moduleNames {
		if seenMissing[id] {
			continue
		}
		present := false
		for _, m := range r.Diagnostics.ModuleResults {
			if m.ID == id {
				present = true
				break
			}
		}
		if !present && len(r.Diagnostics.ModuleResults) > 0 {
			// A report may carry battery data from a fixture or a future
			// collector that did not list the module result; never call that
			// "not checked" when the battery section is actually present.
			if id == "battery.health" && r.Battery != nil && r.Battery.Present {
				continue
			}
			v.NotChecked = append(v.NotChecked, trf("Проверка «%s» не запускалась.", "The “%s” check did not run.", localModuleName(id)))
		}
	}
	if !r.Elevated {
		v.NotChecked = append(v.NotChecked, tr("Проверка шла без прав администратора — часть данных могла быть недоступна.", "The check ran without administrator rights, so some data may have been unavailable."))
	}
	smartMissing := 0
	for _, d := range r.Disks {
		if !d.SmartCountersAvailable {
			smartMissing++
		}
	}
	if smartMissing > 0 {
		v.NotChecked = append(v.NotChecked, tr("Windows не сообщил счётчики самодиагностики накопителя: состояние диска оценено только по общему статусу.", "Windows did not report drive self-test counters: disk health was assessed from the overall status only."))
	}
	if seenMissing["thermal.acpi"] || smartMissing > 0 {
		v.ShowTechLinks = true
	}
	v.NotChecked = append(v.NotChecked, tr("Список автозагрузки неполный: задачи и службы Windows в него не входят.", "The startup list is incomplete: Windows tasks and services are not included."))
	if !seenMissing["thermal.acpi"] {
		v.NotChecked = append(v.NotChecked, tr("Температура под нагрузкой не измерялась — проверка не создаёт нагрузку.", "Temperature under load was not measured: the check does not create load."))
	}

	// --- Which programs were using the CPU? --------------------------------
	if r.CPU.LoadPercent != nil && *r.CPU.LoadPercent >= 90 {
		v.CPUProcLoad = inum(*r.CPU.LoadPercent) + "%"
		procs := append([]reportmodel.ProcessCPU(nil), r.Processes.TopCPU...)
		sort.SliceStable(procs, func(i, j int) bool {
			ni, nj := 0.0, 0.0
			if procs[i].CPUPercentNormalized != nil {
				ni = *procs[i].CPUPercentNormalized
			}
			if procs[j].CPUPercentNormalized != nil {
				nj = *procs[j].CPUPercentNormalized
			}
			return ni > nj
		})
		for i, p := range procs {
			if i >= 5 {
				break
			}
			pct := 0.0
			if p.CPUPercentNormalized != nil {
				pct = *p.CPUPercentNormalized
			}
			v.CPUProcs = append(v.CPUProcs, cpuProcRow{Name: p.Name, Percent: fnum(pct) + "%"})
		}
		if len(v.CPUProcs) == 0 {
			v.CPUProcNote = tr("Список программ, нагружавших процессор, получить не удалось.", "Could not get the list of programs that loaded the processor.")
		}
	}

	// --- Startup: read-only help, never automatic changes -------------------
	if moduleOK("startup.inventory") && r.Startup.Count >= 10 {
		v.ShowStartupHelp = true
		v.StartupCount = strconv.Itoa(r.Startup.Count) + " " + countWord(r.Startup.Count, "видимая запись", "видимые записи", "видимых записей", "entry", "entries")
	}

	// --- Bottleneck candidates from the current snapshot only ---------------
	// These are hypotheses, not a benchmark. No GPU load/FPS, CPU or bus
	// benchmark, RAM bandwidth or real disk speed exists in this scan.
	var bns []bottleneck
	if r.CPU.LoadPercent != nil && *r.CPU.LoadPercent >= 90 {
		ev := trf("Загрузка в момент проверки: %s%%.", "Load at the time of the check: %s%%.", inum(*r.CPU.LoadPercent))
		if len(r.Processes.TopCPU) > 0 {
			parts := make([]string, 0, 3)
			for i, p := range r.Processes.TopCPU {
				if i >= 3 {
					break
				}
				if p.CPUPercentNormalized != nil {
					parts = append(parts, p.Name+" — "+fnum(*p.CPUPercentNormalized)+"%")
				}
			}
			if len(parts) > 0 {
				ev += trf(" Среднее за 15 с: %s.", " 15 s average: %s.", strings.Join(parts, ", "))
			}
		}
		bns = append(bns, bottleneck{
			Title: trf("Процессор был загружен на %s%%", "The processor was loaded at %s%%", inum(*r.CPU.LoadPercent)), Confidence: tr("низкая — один снимок", "low — single snapshot"),
			Evidence: ev,
			Action:   tr("Посмотрите, какие программы нагружали процессор; если это не рабочая нагрузка, закройте лишнее и повторите проверку. Для игр и вычислений нужен отдельный замер, а не этот снимок.", "Look at which programs loaded the processor; if this is not work-related load, close the extra ones and repeat the check. Games and computing need a separate measurement, not this snapshot."),
			Area:     "cpu",
		})
	}
	if moduleOK("memory.usage") {
		memLoad := 0.0
		haveMem := false
		if r.Memory.LoadPercent != nil {
			memLoad, haveMem = *r.Memory.LoadPercent, true
		} else if r.Memory.TotalMB != nil && r.Memory.AvailableMB != nil && *r.Memory.TotalMB > 0 {
			memLoad = (1 - *r.Memory.AvailableMB / *r.Memory.TotalMB) * 100
			haveMem = true
		}
		if haveMem && (memLoad >= 80 || (r.Memory.TotalMB != nil && r.Memory.AvailableMB != nil && *r.Memory.TotalMB > 0 && *r.Memory.AvailableMB / *r.Memory.TotalMB <= 0.1)) {
			ev := trf("Занято %s%% оперативной памяти", "%s%% of RAM in use", fnum(memLoad))
			if r.Memory.TotalMB != nil && r.Memory.AvailableMB != nil {
				ev += trf(": свободно %s МБ из %s МБ", ": %s MB free of %s MB", inum(*r.Memory.AvailableMB), inum(*r.Memory.TotalMB))
			}
			ev += "."
			bns = append(bns, bottleneck{
				Title: tr("Возможный ограничитель — память", "Possible constraint: memory"), Confidence: tr("низкая — один снимок", "low — single snapshot"),
				Evidence: ev,
				Action:   tr("Закройте лишние программы и повторите проверку. Если память снова почти занята — проверьте, какая программа её ест; вопрос об увеличении решайте по точной модели и слотам.", "Close extra programs and repeat the check. If memory is almost full again, find out which program is using it; decide on adding memory based on the exact model and slots."),
				Area:     "memory",
			})
		}
	}
	for _, vol := range r.Volumes {
		if sysVol != "" && strings.EqualFold(strings.TrimSpace(vol.DriveLetter), sysVol) && vol.MediaType != nil {
			mt := strings.ToLower(*vol.MediaType)
			if strings.Contains(mt, "hdd") || strings.Contains(mt, "hard") {
				bns = append(bns, bottleneck{
					Title: tr("Системный диск — HDD", "System drive is an HDD"), Confidence: tr("низкая — тип носителя, скорость не замерялась", "low — media type only, speed was not measured"),
					Evidence: trf("Windows определяет системный диск %s как жёсткий (HDD). Скорость диска не измерялась.", "Windows identifies system drive %s as a hard drive (HDD). Drive speed was not measured.", sysVol),
					Action:   tr("Если игры, загрузка и программы часто ждут диск — это кандидат на проверку. Подбор SSD — только после подтверждения и проверки точной модели/интерфейса.", "If games, loading and programs often wait for the disk, this is a candidate for review. Choose an SSD only after confirmation and checking the exact model/interface."),
					Area:     "disk",
				})
				break
			}
		}
	}
	pagefileHDD := false
	for _, pf := range r.Memory.Pagefiles {
		if len(pf.Name) < 2 {
			continue
		}
		drive := strings.ToUpper(pf.Name[:1])
		for _, vol := range r.Volumes {
			if !strings.EqualFold(strings.TrimSpace(vol.DriveLetter), drive+":") || vol.MediaType == nil {
				continue
			}
			mt := strings.ToLower(*vol.MediaType)
			if strings.Contains(mt, "hdd") || strings.Contains(mt, "hard") {
				bns = append(bns, bottleneck{
					Title: tr("Файл подкачки на HDD", "Page file on an HDD"), Confidence: tr("низкая — конфигурация, не замер", "low — configuration, not a measurement"),
					Evidence: trf("Файл подкачки %s расположен на диске, который Windows определяет как HDD.", "Page file %s is located on a drive that Windows identifies as an HDD.", pf.Name),
					Action:   tr("Не меняйте настройки подкачки без резервной копии. При достаточном месте на SSD специалист может рассмотреть перенос; это не автоматическая рекомендация.", "Do not change page file settings without a backup. With enough free space on an SSD, a specialist may consider moving it; this is not an automatic recommendation."),
				})
				pagefileHDD = true
				break
			}
		}
		if pagefileHDD {
			break
		}
	}
	if moduleOK("startup.inventory") && r.Startup.Count >= 10 {
		bns = append(bns, bottleneck{
			Title: tr("Автозагрузка: много видимых записей", "Startup: many visible entries"), Confidence: tr("низкая — не доказательство причины", "low — not proof of the cause"),
			Evidence: trf("Видимых записей: %d. Список неполный: задачи и службы Windows в него не входят.", "Visible entries: %d. The list is incomplete: Windows tasks and services are not included.", r.Startup.Count),
			Action:   tr("Отключайте по одной лишние программы (см. памятку ниже) и перезагружайтесь; не удаляйте их вслепую.", "Disable extra programs one at a time (see the guide below) and reboot; do not delete them blindly."),
			Area:     "startup",
		})
	}
	if len(bns) > 0 {
		v.Bottlenecks = bns
		v.BottleneckLead = tr("Это кандидаты по одному снимку, а не диагноз. Точное узкое место покажет замер под вашей обычной нагрузкой; путать высокую загрузку с «слабым» железом нельзя.", "These are candidates from a single snapshot, not a diagnosis. A measurement under your normal load would show the actual bottleneck; high load must not be confused with “weak” hardware.")
	} else {
		v.BottleneckLead = tr("По текущим данным подтверждённого узкого места нет. Это не доказывает, что компьютер сбалансирован: скорость CPU, GPU, памяти и диска не измерялась.", "The current data show no confirmed bottleneck. This does not prove the computer is balanced: CPU, GPU, memory and disk speed were not measured.")
	}
	v.BottleneckLimits = []string{
		tr("Нет FPS и загрузки GPU — для игр нельзя выбрать между процессором и видеокартой.", "No FPS or GPU load: for games, one cannot choose between the processor and the graphics card."),
		tr("Нет бенчмарка CPU, скорости памяти/шины и реальной скорости диска — «мощный» или «медленный» по названию не оценивается.", "No CPU benchmark, memory/bus speed or real disk speed: “fast” or “slow” is not judged by the name."),
		tr("Нет температуры под нагрузкой — троттлинг в этом отчёте не проверен.", "No temperature under load: throttling was not checked in this report."),
		tr("Сценарий использования не выбран: советы «для игр / для вычислений» по одному снимку были бы гаданием.", "No usage scenario selected: advice “for games / for computing” from a single snapshot would be guesswork."),
	}

	// --- Brief "everything else is OK" -------------------------------------
	var ok []string
	if moduleOK("memory.usage") && r.Memory.TotalMB != nil && r.Memory.LoadPercent != nil && !catHas["memory"] {
		ok = append(ok, trf("память (занято %s%%)", "memory (%s%% in use)", fnum(*r.Memory.LoadPercent)))
	}
	if moduleOK("volumes.summary") && r.Volumes != nil && !catHas["space"] && sysVol != "" {
		for _, vol := range r.Volumes {
			if strings.EqualFold(strings.TrimSpace(vol.DriveLetter), sysVol) && vol.FreeGB != nil {
				ok = append(ok, trf("свободное место на %s (%s ГБ)", "free space on %s (%s GB)", sysVol, fnum(*vol.FreeGB)))
				break
			}
		}
	}
	if moduleOK("storage.health") && !catHas["disk"] {
		healthy := false
		for _, d := range r.Disks {
			if strings.EqualFold(strings.TrimSpace(d.HealthStatus), "healthy") || strings.EqualFold(strings.TrimSpace(d.OperationalStatus), "ok") {
				healthy = true
				break
			}
		}
		if healthy {
			ok = append(ok, tr("состояние диска (Windows сообщает, что исправен)", "disk health (Windows reports it as healthy)"))
		}
	}
	if moduleOK("startup.inventory") && !catHas["startup"] && r.Startup.Count > 0 {
		ok = append(ok, trf("видимые записи автозагрузки (%d)", "visible startup entries (%d)", r.Startup.Count))
	}
	if moduleOK("events.summary") && !catHas["events"] {
		ok = append(ok, tr("журнал без аварий, зависаний и ошибок обновлений", "event log with no crashes, hangs or update errors"))
	}
	if moduleOK("gpu.summary") && !catHas["gpu"] && len(r.GPUs) > 0 {
		ok = append(ok, tr("драйвер видеокарты", "graphics driver"))
	}
	if moduleOK("bios.summary") && !catHas["bios"] && r.BIOS.ReleaseDate != nil && *r.BIOS.ReleaseDate != "" {
		ok = append(ok, "BIOS")
	}
	if len(ok) > 0 {
		v.OKLine = strings.Join(ok, "; ") + "."
	}

	// --- Hidden technical appendix for a specialist ------------------------
	if r.CPU.Name != "" {
		cpu := cleanCPU(r.CPU.Name)
		if r.CPU.Cores > 0 {
			cpu += trf("; ядер: %d, потоков: %d", "; cores: %d, threads: %d", r.CPU.Cores, r.CPU.LogicalProcessors)
		}
		if r.CPU.LoadPercent != nil {
			cpu += trf("; загрузка в момент проверки: %s%%", "; load at the time of check: %s%%", inum(*r.CPU.LoadPercent))
		}
		v.Technical = append(v.Technical, kv{tr("Процессор", "Processor"), cpu})
	}
	if r.Memory.TotalMB != nil {
		mem := trf("%s ГБ", "%s GB", fnum(*r.Memory.TotalMB/1024))
		if r.Memory.AvailableMB != nil {
			mem += trf("; свободно %s МБ", "; free %s MB", inum(*r.Memory.AvailableMB))
		}
		if r.Memory.LoadPercent != nil {
			mem += trf("; занято %s%%", "; in use %s%%", fnum(*r.Memory.LoadPercent))
		}
		v.Technical = append(v.Technical, kv{tr("Память", "Memory"), mem})
	}
	for _, vol := range r.Volumes {
		s := strings.TrimSpace(vol.DriveLetter)
		if !strings.HasSuffix(s, ":") {
			s += ":"
		}
		if vol.SizeGB != nil {
			s += trf(": всего %s ГБ", ": total %s GB", fnum(*vol.SizeGB))
		}
		if vol.FreeGB != nil {
			s += trf(", свободно %s ГБ", ", free %s GB", fnum(*vol.FreeGB))
		}
		if vol.FreePercent != nil {
			s += " (" + fnum(*vol.FreePercent) + "%)"
		}
		v.Technical = append(v.Technical, kv{tr("Диск", "Disk"), s})
	}
	for _, d := range r.Disks {
		s := trf("%s: состояние — %s; работа — %s", "%s: health — %s; status — %s", d.FriendlyName, ruDiskStatus(d.HealthStatus), ruDiskStatus(d.OperationalStatus))
		if d.SmartCountersAvailable {
			s += tr("; счётчики надёжности доступны", "; reliability counters available")
			if d.Wear != nil {
				s += trf("; износ %s%%", "; wear %s%%", fnum(*d.Wear))
			}
			if d.PowerOnHours != nil {
				s += trf("; наработка %s ч", "; power-on %s h", fnum(*d.PowerOnHours))
			}
			if d.TemperatureC != nil {
				s += trf("; температура %s °C", "; temperature %s °C", fnum(*d.TemperatureC))
			}
			if d.ReadErrorsUncorrected != nil && *d.ReadErrorsUncorrected > 0 {
				s += trf("; неисправленные ошибки чтения: %s", "; uncorrected read errors: %s", inum(*d.ReadErrorsUncorrected))
			}
			if d.WriteErrorsUncorrected != nil && *d.WriteErrorsUncorrected > 0 {
				s += trf("; неисправленные ошибки записи: %s", "; uncorrected write errors: %s", inum(*d.WriteErrorsUncorrected))
			}
		} else {
			s += tr("; счётчики надёжности недоступны", "; reliability counters unavailable")
		}
		v.Technical = append(v.Technical, kv{tr("Накопитель", "Storage"), s})
	}
	if len(r.Thermal.ACPI) > 0 {
		vals := make([]string, 0, len(r.Thermal.ACPI))
		for _, t := range r.Thermal.ACPI {
			vals = append(vals, fnum(t)+" °C")
		}
		v.Technical = append(v.Technical, kv{tr("Температурные зоны ACPI", "ACPI thermal zones"), strings.Join(vals, " · ") + tr(" (аппаратные зоны, не обязательно процессор; пассивное чтение)", " (hardware zones, not necessarily the CPU; passive read)")})
	}
	if bt := batteryTechnical(r); bt != "" {
		v.Technical = append(v.Technical, kv{tr("Батарея", "Battery"), bt})
	}
	v.Technical = append(v.Technical, kv{tr("Автозагрузка", "Startup"), strconv.Itoa(r.Startup.Count) + " " + countWord(r.Startup.Count, "видимая запись", "видимые записи", "видимых записей", "visible entry", "visible entries")})
	if days > 0 {
		ev := trf("за %d дн.: аварийных завершений — %d, ошибок оборудования — %d, зависаний — %d, ошибок обновлений — %d, неожиданных выключений — %d",
			"over %d days: crashes — %d, hardware errors — %d, hangs — %d, update errors — %d, unexpected shutdowns — %d",
			days, len(r.Events.Bugchecks), len(r.Events.WHEA), len(r.Events.AppHangs), len(r.Events.UpdateFailures), r.Events.UnexpectedShutdownCount)
		v.Technical = append(v.Technical, kv{tr("Журнал сбоев", "Event log"), ev})
	}
	okCount, skipCount, errCount := 0, 0, 0
	for _, m := range r.Diagnostics.ModuleResults {
		switch strings.ToLower(m.Status) {
		case "ok", "partial":
			okCount++
		case "skipped":
			skipCount++
		default:
			errCount++
		}
	}
	v.Technical = append(v.Technical, kv{tr("Проверки", "Checks"), trf("выполнено %d, без данных %d, пропущено %d", "completed %d, no data %d, skipped %d", okCount, errCount, skipCount)})
	if r.DurationSec > 0 {
		v.Technical = append(v.Technical, kv{tr("Время проверки", "Check duration"), trf("%s с", "%s s", fnum(r.DurationSec))})
	}
	if r.Elevated {
		v.Technical = append(v.Technical, kv{tr("Права", "Rights"), tr("с правами администратора", "administrator")})
	} else {
		v.Technical = append(v.Technical, kv{tr("Права", "Rights"), tr("без прав администратора", "standard user")})
	}
	v.Summary = summarizeView(v)
	v.NextSteps = NextStepsFor(r)
	v.Battery = batteryBlockFor(r)
	return v
}

func plainError(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "go_collector_error", "collector_error", "error":
		return tr("сборщик не смог получить данные", "the collector could not get the data")
	case "timeout":
		return tr("истекло время ожидания", "timed out")
	case "access_denied":
		return tr("нет доступа", "access denied")
	case "not_requested":
		return tr("не запрашивалась", "not requested")
	default:
		return tr("данные получить не удалось", "could not get the data")
	}
}

var pageTemplate = strings.Replace(`<!doctype html>
<html lang="ru">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'; font-src data:; base-uri 'none'; form-action 'none'">
<title>{{.Title}}</title>
<style>
/*{{REPORT_STYLE}}*/
</style>
</head>
<body>
<div class="page">
<header class="top">
  <div class="brand"><i>D</i>Diagnorium</div>
  <div class="meta">Отчёт о проверке<br>{{.Date}}{{if .Duration}} · {{.Duration}}{{end}}</div>
</header>
<main>
<h1>{{.Headline}}</h1>
<p class="lead">{{.Lead}}</p>
<p class="passport">{{.Passport}}</p>

{{if .Summary}}
<section class="summary-box" aria-label="Коротко">
<h2>Коротко</h2>
<ol class="summary-list">
{{range .Summary}}<li class="summary-item {{.Kind}}">
  <span class="tag">{{.Label}}</span>
  <h3>{{.Title}}</h3>
  {{if .Text}}<p>{{.Text}}</p>{{end}}
  {{if .Action}}<p class="summary-action"><b>Что сделать:</b> {{.Action}}</p>{{end}}
</li>{{end}}
</ol>
</section>
{{end}}

{{if .Battery}}
<section class="battery" id="battery" aria-label="Батарея">
<h2>Батарея</h2>
{{if .Battery.Unavailable}}
{{if .Battery.Meaning}}<p>{{.Battery.Meaning}}</p>{{end}}
{{else}}
<div class="battery-head">
  <div class="battery-score">{{if .Battery.Retention}}{{.Battery.Retention}}{{else}}—{{end}}</div>
  <div class="battery-score-note">остаточная ёмкость относительно проектной</div>
</div>
{{if .Battery.ShowBar}}<div class="battery-bar" aria-hidden="true"><i style="width:{{.Battery.BarPct}}%"></i></div>{{end}}
{{if .Battery.Meaning}}<p>{{.Battery.Meaning}}</p>{{end}}
{{if .Battery.Rows}}<table>
{{range .Battery.Rows}}<tr><td>{{.Label}}</td><td>{{.Value}}</td></tr>{{end}}
</table>{{end}}
{{end}}
{{range .Battery.Notes}}<p class="note">{{.}}</p>{{end}}
</section>
{{end}}

{{if .Serious}}
<section>
<h2>Что требует внимания</h2>
{{range .Serious}}
<article class="issue {{if eq .Severity 3}}high{{else}}medium{{end}}">
  <p class="tag">{{.Label}}</p>
  <h3>{{.Title}}</h3>
  <p>{{.What}}</p>
  {{if .Detail}}<p class="detail">{{.Detail}}</p>{{end}}
  <div class="action"><b>Что сделать</b><p>{{.Action}}</p></div>
</article>
{{end}}
</section>
{{end}}

{{if .Notes}}
<section>
<h2>Что стоит проверить</h2>
{{range .Notes}}
<article class="issue {{if eq .Severity 1}}info{{else}}low{{end}}">
  <p class="tag">{{.Label}}</p>
  <h3>{{.Title}}</h3>
  <p>{{.What}}</p>
  {{if .Detail}}<p class="detail">{{.Detail}}</p>{{end}}
  <div class="action"><b>Что сделать</b><p>{{.Action}}</p></div>
</article>
{{end}}
</section>
{{end}}

{{if .OKLine}}
<section class="ok">
  <h2>{{if .NotChecked}}Других проблем не обнаружено по доступным данным{{else}}Других проблем не обнаружено{{end}}</h2>
  <p>{{.OKLine}}</p>
</section>
{{end}}

<section>
<h2>Узкие места: что можно сказать по текущим данным</h2>
<p>{{.BottleneckLead}}</p>
{{if .Bottlenecks}}
<p class="small"><b>Это предположения, а не диагноз.</b></p>
<ul>
{{range .Bottlenecks}}<li><b>{{.Title}}</b><br>{{.Evidence}}<br><span class="small"><b>Что проверить:</b> {{.Action}}</span></li>{{end}}
</ul>
{{end}}
{{if .BottleneckLimits}}
<p class="small"><b>Чего не хватает для точного вывода:</b></p>
<ul class="small">
{{range .BottleneckLimits}}<li>{{.}}</li>{{end}}
</ul>
{{end}}
</section>

{{if .NotChecked}}
<section>
<h2>Что не проверено</h2>
<ul class="small">
{{range .NotChecked}}<li>{{.}}</li>{{end}}
</ul>
</section>
{{end}}

<section class="glossary">
<h2>Что делать дальше</h2>
<ol class="route">
{{range .NextSteps}}<li><b>{{.Title}}</b><br>{{.Text}}{{if .How}}<br><span class="small"><b>Как проверить:</b> {{.How}}</span>{{end}}</li>{{end}}
</ol>
</section>

{{if .AIExport}}
<section class="ai-export" id="ai-export" aria-label="Получить второе мнение">
<h2>Получить второе мнение</h2>
<p>Хотите подробнее разобраться в результатах? Подготовьте сокращённую сводку и задайте вопрос внешнему ИИ — например, в ИИ-режиме Google.</p>
<p class="small"><b>Перед отправкой.</b> Diagnorium ничего не отправляет автоматически. Проверьте содержимое сводки: в ней нет имени компьютера и пользователя, серийных номеров, имён программ и путей к личным файлам. Google — внешний сервис со своей политикой обработки данных. Ответ ИИ может содержать ошибки и не заменяет проверку специалистом.</p>
<ol class="ai-steps">
<li>Скопируйте текст ниже целиком.</li>
<li>Откройте <a href="https://www.google.com/ai" target="_blank" rel="noopener noreferrer">ИИ-режим Google</a>, вставьте текст в поле вопроса или прикрепите сохранённый TXT-файл.</li>
<li>Проверьте, что вопрос-подсказка в конце текста остался на месте.</li>
</ol>
<label class="small" for="ai-text">Текст сводки для ИИ</label>
<textarea id="ai-text" class="ai-text" readonly rows="16">{{.AIExport}}</textarea>
<p class="small">Тот же текст можно использовать в другом ИИ-сервисе. Diagnorium не связан с Google и не использует его API.</p>
</section>
{{end}}

{{if .CPUProcLoad}}
<section>
<h2>Почему загружен процессор</h2>
<p>В момент проверки загрузка процессора — {{.CPUProcLoad}}. Средняя загрузка программ за 15 секунд (доля всех логических процессоров, как в Диспетчере задач):</p>
{{if .CPUProcs}}
<ul>
{{range .CPUProcs}}<li><b>{{.Name}}</b> — {{.Percent}}</li>{{end}}
</ul>
{{else}}
<p class="small">{{.CPUProcNote}}</p>
{{end}}
<p class="small">100% — все ядра вместе: программа может показывать 25% на четырёх ядрах, если заняла одно. Если это не рабочая нагрузка, закройте лишнее и проверьте ещё раз.</p>
</section>
{{end}}

{{if .ShowStartupHelp}}
<section>
<h2>Автозагрузка: как отключить лишнее</h2>
<p>Видно {{.StartupCount}}. Само число ещё не доказывает причину тормозов, но лишние программы на старте можно отключить. Diagnorium ничего не отключает и не удаляет — это делаете вы.</p>
<ol>
<li>Нажмите <b>Ctrl+Shift+Esc</b> и откройте вкладку <b>«Автозагрузка»</b>.</li>
<li>Отключите программы, которые не нужны при старте: мессенджеры, игровые лаунчеры, обновляторы.</li>
<li>Не отключайте антивирус, драйверы, системные службы и нужную синхронизацию.</li>
<li>Перезагрузитесь и проверьте, всё ли работает как нужно.</li>
</ol>
<p class="small">То же есть в «Параметры → Приложения → Автозагрузка». Начинайте с одной-двух программ; если что-то перестало работать — включите обратно.</p>
</section>
{{end}}

{{if .ShowTechLinks}}
<section>
<h2>Температура и SMART</h2>
<p class="small">Diagnorium не читает SMART-атрибуты и температуру ядра. Для отдельной проверки можно установить официальные утилиты — Diagnorium их не скачивает и не запускает, условия и права администратора вы принимаете сами:</p>
<ul>
<li><a href="https://www.hwinfo.com/download/" target="_blank" rel="noopener noreferrer">HWiNFO</a> — датчики температуры, частоты, вентиляторы.</li>
<li><a href="https://crystalmark.info/en/software/crystaldiskinfo/" target="_blank" rel="noopener noreferrer">CrystalDiskInfo</a> — SMART-атрибуты и состояние дисков.</li>
</ul>
<p class="small"><a href="https://diagnorium.ru/guides/hwinfo-cooling/">Как получить CSV-лог датчиков HWiNFO и выбрать его в Diagnorium →</a></p>
<p class="small">Часть датчиков требует прав администратора или драйвера; если Windows его блокирует, не отключайте защиту ради утилиты. Температура под нагрузкой — не диагноз «термопаста», а повод проверить охлаждение.</p>
</section>
{{end}}

{{if .Technical}}
<details>
<summary>Подробные измерения для специалиста</summary>
<table>
{{range .Technical}}<tr><td>{{.Label}}</td><td>{{.Value}}</td></tr>{{end}}
</table>
</details>
{{end}}

<footer>
Это снимок на момент проверки, а не постоянное наблюдение. Diagnorium только читает данные, ничего не меняет в системе и не является антивирусом.
{{if .Version}} Версия {{.Version}}.{{end}}
Нашли ошибку или есть идея? <a href="mailto:support@diagnorium.com?subject=Diagnorium%20feedback">Оставьте отзыв или предложение</a>.
</footer>
</main>
</div>
</body>
</html>`,
	"/*{{REPORT_STYLE}}*/", reportstyle.ConciseCSS, 1)
