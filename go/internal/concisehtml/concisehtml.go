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

	"github.com/martiyanov/diagnorium-go/internal/reportmodel"
)

// ModuleName maps a collector module ID to the same plain-Russian name the
// report uses. Progress events use it so the UI never invents its own labels.
func ModuleName(id string) string {
	if name, ok := moduleNames[id]; ok {
		return name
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
}

func labelFor(sev int) string {
	switch sev {
	case sevHigh:
		return "Важно"
	case sevMed:
		return "Стоит исправить"
	case sevInfo:
		return "К сведению"
	default:
		return "Мелочь"
	}
}

func fnum(v float64) string { return strings.ReplaceAll(strconv.FormatFloat(v, 'f', 1, 64), ".", ",") }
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
	s = reClock.ReplaceAllString(s, ", $1,$2 ГГц")
	s = strings.Join(strings.Fields(s), " ")
	return s
}

func cleanOS(s string, build string) string {
	s = strings.TrimSpace(s)
	s = strings.ReplaceAll(s, "Майкрософт ", "")
	s = strings.Join(strings.Fields(s), " ")
	if build != "" && !strings.Contains(s, build) {
		s += " (сборка " + build + ")"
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
		return t.Format("02.01.2006")
	}
	return s
}

func ruDiskStatus(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "healthy":
		return "исправен"
	case "ok":
		return "в порядке"
	case "unknown":
		return "неизвестно"
	case "warning":
		return "предупреждение"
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
	var buf bytes.Buffer
	if err := template.Must(template.New("concise").Parse(pageTemplate)).Execute(&buf, v); err != nil {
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
		add(SummaryItem{Kind: "important", Label: f.Label, Title: f.Title, Text: f.What, Action: f.Action})
	}
	for _, b := range v.Bottlenecks {
		if len(items) >= 4 {
			break
		}
		add(SummaryItem{Kind: "assumption", Label: "Предположение", Title: b.Title, Text: b.Evidence, Action: b.Action})
	}
	for _, f := range v.Notes {
		if len(items) >= 4 {
			break
		}
		add(SummaryItem{Kind: "check", Label: f.Label, Title: f.Title, Text: f.What, Action: f.Action})
	}
	if len(items) == 0 {
		add(SummaryItem{Kind: "ok", Label: "Проблем не найдено", Title: v.Headline, Text: v.Lead})
	}
	if len(items) < 5 && v.OKLine != "" {
		add(SummaryItem{Kind: "ok", Label: "Остальное в порядке", Title: "Остальное в порядке", Text: v.OKLine})
	}
	if len(items) < 5 && len(v.NotChecked) > 0 {
		text := "Не все проверки дали данные. Подробности — в разделе «Что не проверено» ниже."
		if len(v.NotChecked) == 1 {
			text = v.NotChecked[0]
		} else if len(v.NotChecked) > 1 {
			text = v.NotChecked[0] + " " + v.NotChecked[1]
			if len(v.NotChecked) > 2 {
				text += " И ещё " + strconv.Itoa(len(v.NotChecked)-2) + " ограничения — ниже."
			}
		}
		add(SummaryItem{Kind: "limit", Label: "Что не проверено", Title: "Часть данных недоступна", Text: text})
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
		Title:   "Отчёт о проверке — Diagnorium",
		Version: r.Agent.Version,
		Date:    ref.Local().Format("02.01.2006, 15:04"),
		Duration: func() string {
			if r.DurationSec <= 0 {
				return ""
			}
			return fnum(r.DurationSec) + " с"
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
		parts = append(parts, fnum(*r.Memory.TotalMB/1024)+" ГБ памяти")
	}
	sysVol := ""
	for _, vol := range r.Volumes {
		if strings.EqualFold(strings.TrimSpace(vol.DriveLetter), strings.TrimSpace(r.OS.SystemDrive)) && strings.TrimSpace(vol.DriveLetter) != "" {
			sysVol = strings.TrimSpace(vol.DriveLetter)
			if vol.FreeGB != nil {
				parts = append(parts, sysVol+" — "+fnum(*vol.FreeGB)+" ГБ свободно")
			}
			break
		}
	}
	if sysVol == "" && len(r.Volumes) > 0 && r.Volumes[0].FreeGB != nil {
		sysVol = strings.TrimSpace(r.Volumes[0].DriveLetter)
		parts = append(parts, sysVol+" — "+fnum(*r.Volumes[0].FreeGB)+" ГБ свободно")
	}
	v.Passport = strings.Join(parts, " · ")

	// --- Disk health --------------------------------------------------------
	var badDisk []string
	for _, d := range r.Disks {
		health := strings.ToLower(strings.TrimSpace(d.HealthStatus))
		op := strings.ToLower(strings.TrimSpace(d.OperationalStatus))
		reasons := []string{}
		if health != "" && health != "healthy" && health != "ok" && health != "unknown" && health != "unknown failure" {
			reasons = append(reasons, "Windows сообщает о состоянии «"+d.HealthStatus+"»")
		}
		if strings.Contains(op, "warning") || strings.Contains(op, "unhealthy") || strings.Contains(op, "degraded") || strings.Contains(op, "error") || strings.Contains(op, "fail") || strings.Contains(op, "stressed") {
			reasons = append(reasons, "состояние работы «"+d.OperationalStatus+"»")
		}
		if d.ReadErrorsUncorrected != nil && *d.ReadErrorsUncorrected > 0 {
			reasons = append(reasons, "неисправленные ошибки чтения: "+inum(*d.ReadErrorsUncorrected))
		}
		if d.WriteErrorsUncorrected != nil && *d.WriteErrorsUncorrected > 0 {
			reasons = append(reasons, "неисправленные ошибки записи: "+inum(*d.WriteErrorsUncorrected))
		}
		if len(reasons) > 0 {
			badDisk = append(badDisk, d.FriendlyName+": "+strings.Join(reasons, "; "))
		}
	}
	if len(badDisk) > 0 {
		mark("disk")
		add(finding{Severity: sevHigh, Category: "disk",
			Title:  "Есть признаки проблемы с накопителем",
			What:   "Windows сообщает о нештатном состоянии диска или об ошибках чтения/записи. Это повод сначала позаботиться о сохранности файлов.",
			Detail: "Подробности: " + strings.Join(badDisk, " · "),
			Action: "Сохраните важные файлы на отдельный носитель и проверьте накопитель. Пока риск потери данных не оценён, не запускайте тяжёлые операции вроде переноса системы или восстановления.",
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
			action := "Освободите место штатными средствами Windows: удалите ненужные файлы и программы, очистите корзину. Не удаляйте вручную папки Windows и Program Files."
			if len(badDisk) > 0 {
				action = "Сначала сохраните важные файлы и оцените состояние диска. Чистку отложите до этого."
			}
			add(finding{Severity: sevHigh, Category: "space",
				Title:  "На системном диске " + strings.TrimSpace(vol.DriveLetter) + " мало свободного места",
				What:   "Когда на системном диске мало места, обновления Windows и программы могут работать нестабильно.",
				Detail: "Свободно " + fnum(*vol.FreeGB) + " ГБ (" + fnum(*vol.FreePercent) + "%).",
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
			detail := "Занято " + fnum(load) + "% оперативной памяти."
			if r.Memory.TotalMB != nil && r.Memory.AvailableMB != nil {
				detail = "Занято " + fnum(load) + "%: свободно " + fnum(*r.Memory.AvailableMB) + " МБ из " + fnum(*r.Memory.TotalMB) + " МБ."
			}
			add(finding{Severity: sev, Category: "memory",
				Title:  "На момент проверки память загружена почти полностью",
				What:   "Свободной памяти мало, поэтому компьютер может подтормаживать. Один замер не доказывает, что причина именно в этом.",
				Detail: detail,
				Action: "Закройте лишние вкладки и программы и повторите проверку. Если память снова занята почти полностью, сначала проверьте, какая программа её занимает; решение об увеличении памяти принимайте по точной модели компьютера.",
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
					Title:  "Файл подкачки находится на медленном диске",
					What:   "Windows использует файл подкачки, когда не хватает памяти. Если он на жёстком диске, это может добавлять замедление.",
					Detail: "Файл подкачки: " + pf.Name + "; диск " + drive + ": определён как жёсткий.",
					Action: "Не меняйте настройки подкачки без резервной копии. Если в компьютере есть быстрый SSD и на нём достаточно места, специалист может рассмотреть перенос файла подкачки на него.",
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
			Title:  "Windows аварийно завершалась",
			What:   "В журнале есть запись о критической ошибке Windows. Код ошибки помогает сузить причину, но сам по себе её не называет.",
			Detail: "Аварийных завершений: " + strconv.Itoa(len(r.Events.Bugchecks)) + ".",
			Action: "Сохраните код и дату ошибки. Проверьте обновления Windows и драйверы на сайте производителя вашей модели. Если ошибка повторится, нужен разбор специалистом.",
		})
	} else if len(r.Events.WHEA) > 0 {
		mark("events")
		add(finding{Severity: sevMed, Category: "events",
			Title:  "В журнале есть сообщения об ошибках оборудования",
			What:   "Windows зафиксировала аппаратные ошибки. Это признак, а не установленный диагноз.",
			Detail: "Сообщений об ошибках оборудования: " + strconv.Itoa(len(r.Events.WHEA)) + ".",
			Action: "Проверьте обновления и драйверы для точной модели компьютера. Если сообщения повторяются, покажите журнал специалисту.",
		})
	}
	if r.Events.UnexpectedShutdownCount > 0 && len(r.Events.Bugchecks) == 0 {
		if r.Events.UnexpectedShutdownCount >= 2 {
			mark("events")
			add(finding{Severity: sevMed, Category: "events",
				Title:  "Windows выключалась неожиданно",
				What:   "В журнале есть несколько случаев, когда Windows не завершилась обычным способом. Причина не установлена.",
				Detail: "Неожиданных выключений за " + strconv.Itoa(days) + " дн.: " + strconv.Itoa(r.Events.UnexpectedShutdownCount) + ".",
				Action: "Проверьте питание и батарею, установите обновления Windows и драйверы. Если компьютер выключается снова, обратитесь к специалисту — нужно смотреть журнал и дампы.",
			})
		} else {
			mark("events")
			add(finding{Severity: sevInfo, Category: "events",
				Title:  "Зафиксировано неожиданное выключение",
				What:   "За " + strconv.Itoa(days) + " дней Windows один раз завершилась без обычного выключения. Это бывает при сбое питания, виртуальной машины или программы.",
				Detail: "Неожиданных выключений: " + strconv.Itoa(r.Events.UnexpectedShutdownCount) + ".",
				Action: "Если это было плановое выключение или сбой виртуальной машины, ничего делать не нужно. Если повторится — проверьте питание и обновления.",
			})
		}
	}
	if len(r.Events.AppHangs) >= 2 {
		mark("events")
		add(finding{Severity: sevMed, Category: "events",
			Title:  "Программы периодически перестают отвечать",
			What:   "Журнал Windows фиксирует зависания приложений. Он подтверждает симптом, но не называет его причину.",
			Detail: "Случаев зависания: " + strconv.Itoa(len(r.Events.AppHangs)) + ".",
			Action: "Установите обновления Windows и драйверы. Если зависает конкретная программа, переустановите её; если зависает вся система — проверьте память и накопитель.",
		})
	}
	if len(r.Events.UpdateFailures) > 0 {
		mark("events")
		add(finding{Severity: sevMed, Category: "events",
			Title:  "В истории обновлений Windows были ошибки",
			What:   "Некоторые попытки установить обновления раньше не удались. Это история за период; сейчас обновления могут работать нормально.",
			Detail: "Неудачных попыток: " + strconv.Itoa(len(r.Events.UpdateFailures)) + ".",
			Action: "Откройте «Центр обновления Windows» и проверьте, установлены ли последние обновления. Если ошибки повторяются, воспользуйтесь средствами восстановления Microsoft.",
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
				name = "Видеокарта"
			}
			if strings.Contains(strings.ToLower(name), "базовый видеоадаптер") || strings.Contains(strings.ToLower(name), "basic display") {
				basic = true
				old = append(old, "базовый драйвер Windows, "+driverDate(g.DriverVersion, g.DriverDate))
			} else {
				old = append(old, name+": драйвер от "+driverDate(g.DriverVersion, g.DriverDate))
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
				title := "Установлен базовый драйвер видеокарты"
				what := "Windows использует встроенный базовый драйвер. Для рабочего стола и офисных задач этого достаточно; для игр и графики нужен драйвер производителя видеокарты."
				action := "Если изображение чёткое и игры не нужны, ничего делать не нужно. Если нужны игры, графика или вы видите мерцание — установите драйвер с сайта производителя видеокарты или компьютера."
				if len(nonBasic) > 0 {
					what = "Для части видеоадаптеров Windows использует базовый драйвер; для игр и графики нужен драйвер производителя."
				}
				add(finding{Severity: sevInfo, Category: "gpu",
					Title: title, What: what,
					Detail: "Драйвер: " + strings.Join(old, "; ") + ".",
					Action: action,
				})
			} else {
				add(finding{Severity: sevInfo, Category: "gpu",
					Title:  "Драйвер видеокарты давно не обновлялся",
					What:   "Сам по себе возраст драйвера не означает ошибку или причину тормозов. Это наблюдение, а не диагноз.",
					Detail: "Драйвер: " + strings.Join(old, "; ") + ".",
					Action: "Если есть жалобы на изображение или игры, проверьте обновление на сайте производителя видеокарты или компьютера. Если жалоб нет, можно не трогать.",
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
			Title:  "BIOS давно не обновлялся",
			What:   "Дата BIOS сама по себе не доказывает проблему. Обновление прошивки — отдельная операция с риском, а не автоматическая рекомендация.",
			Detail: "BIOS " + r.BIOS.Version + " от " + ruDate(*r.BIOS.ReleaseDate) + ".",
			Action: "Проверьте на сайте производителя, есть ли для вашей точной модели исправления. Без необходимости и без резервной копии прошивку не обновляйте.",
		})
	}
	if r.Startup.Count >= 15 {
		mark("startup")
		add(finding{Severity: sevLow, Category: "startup",
			Title:  "Много программ в автозагрузке",
			What:   "Большое число записей может замедлять вход в Windows, но само число ещё не доказывает причину.",
			Detail: "Видимых записей автозагрузки: " + strconv.Itoa(r.Startup.Count) + ".",
			Action: "Отключайте только те программы, которыми не пользуетесь. Антивирус, драйверы и средства удалённого доступа оставляйте включёнными.",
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
		v.Headline = "Найдено " + strconv.Itoa(serious) + " " + plural(serious, "замечание", "замечания", "замечаний")
		v.Lead = "Ниже — что не так и что с этим сделать. Остальные выполненные проверки прошли без замечаний."
	case notes > 0:
		v.Headline = "Серьёзных проблем не найдено"
		v.Lead = "Есть " + strconv.Itoa(notes) + " " + plural(notes, "наблюдение", "наблюдения", "наблюдений") + " — что стоит проверить. Остальные выполненные проверки прошли без замечаний."
	default:
		v.Headline = "Проблем не найдено"
		v.Lead = "Проверки, которые удалось выполнить, прошли без замечаний."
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
		name := moduleNames[m.ID]
		if name == "" {
			name = "Одна из проверок"
		}
		st := strings.ToLower(strings.TrimSpace(m.Status))
		if st == "ok" || st == "partial" {
			continue
		}
		if st == "skipped" {
			if m.ID == "cleanup.sizes" {
				v.NotChecked = append(v.NotChecked, "Размер временных файлов не проверялся: это необязательная проверка.")
			} else {
				v.NotChecked = append(v.NotChecked, "Проверка «"+name+"» не запускалась.")
			}
			seenMissing[m.ID] = true
			continue
		}
		if m.ID == "thermal.acpi" {
			v.NotChecked = append(v.NotChecked, "Датчик температуры не ответил. Проверка не измеряет температуру ядра и под нагрузкой — для этого нужны отдельные утилиты (см. ниже).")
		} else {
			reason := ""
			if m.Error != nil && strings.TrimSpace(*m.Error) != "" {
				reason = " (" + plainError(*m.Error) + ")"
			}
			v.NotChecked = append(v.NotChecked, "Проверка «"+name+"» не выполнена"+reason+".")
		}
		seenMissing[m.ID] = true
	}
	for id, name := range moduleNames {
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
			v.NotChecked = append(v.NotChecked, "Проверка «"+name+"» не запускалась.")
		}
	}
	if !r.Elevated {
		v.NotChecked = append(v.NotChecked, "Проверка шла без прав администратора — часть данных могла быть недоступна.")
	}
	smartMissing := 0
	for _, d := range r.Disks {
		if !d.SmartCountersAvailable {
			smartMissing++
		}
	}
	if smartMissing > 0 {
		v.NotChecked = append(v.NotChecked, "Windows не сообщил счётчики самодиагностики накопителя: состояние диска оценено только по общему статусу.")
	}
	if seenMissing["thermal.acpi"] || smartMissing > 0 {
		v.ShowTechLinks = true
	}
	v.NotChecked = append(v.NotChecked, "Список автозагрузки неполный: задачи и службы Windows в него не входят.")
	if !seenMissing["thermal.acpi"] {
		v.NotChecked = append(v.NotChecked, "Температура под нагрузкой не измерялась — проверка не создаёт нагрузку.")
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
			v.CPUProcNote = "Список программ, нагружавших процессор, получить не удалось."
		}
	}

	// --- Startup: read-only help, never automatic changes -------------------
	if moduleOK("startup.inventory") && r.Startup.Count >= 10 {
		v.ShowStartupHelp = true
		v.StartupCount = strconv.Itoa(r.Startup.Count) + " " + plural(r.Startup.Count, "видимая запись", "видимые записи", "видимых записей")
	}

	// --- Bottleneck candidates from the current snapshot only ---------------
	// These are hypotheses, not a benchmark. No GPU load/FPS, CPU or bus
	// benchmark, RAM bandwidth or real disk speed exists in this scan.
	var bns []bottleneck
	if r.CPU.LoadPercent != nil && *r.CPU.LoadPercent >= 90 {
		ev := "Загрузка в момент проверки: " + inum(*r.CPU.LoadPercent) + "%."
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
				ev += " Среднее за 15 с: " + strings.Join(parts, ", ") + "."
			}
		}
		bns = append(bns, bottleneck{
			Title: "Процессор был загружен на 100%", Confidence: "низкая — один снимок",
			Evidence: ev,
			Action:   "Посмотрите, какие программы нагружали процессор; если это не рабочая нагрузка, закройте лишнее и повторите проверку. Для игр и вычислений нужен отдельный замер, а не этот снимок.",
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
			ev := "Занято " + fnum(memLoad) + "% оперативной памяти"
			if r.Memory.TotalMB != nil && r.Memory.AvailableMB != nil {
				ev += ": свободно " + inum(*r.Memory.AvailableMB) + " МБ из " + inum(*r.Memory.TotalMB) + " МБ"
			}
			ev += "."
			bns = append(bns, bottleneck{
				Title: "Возможный ограничитель — память", Confidence: "низкая — один снимок",
				Evidence: ev,
				Action:   "Закройте лишние программы и повторите проверку. Если память снова почти занята — проверьте, какая программа её ест; вопрос об увеличении решайте по точной модели и слотам.",
			})
		}
	}
	for _, vol := range r.Volumes {
		if sysVol != "" && strings.EqualFold(strings.TrimSpace(vol.DriveLetter), sysVol) && vol.MediaType != nil {
			mt := strings.ToLower(*vol.MediaType)
			if strings.Contains(mt, "hdd") || strings.Contains(mt, "hard") {
				bns = append(bns, bottleneck{
					Title: "Системный диск — HDD", Confidence: "низкая — тип носителя, скорость не замерялась",
					Evidence: "Windows определяет системный диск " + sysVol + " как жёсткий (HDD). Скорость диска не измерялась.",
					Action:   "Если игры, загрузка и программы часто ждут диск — это кандидат на проверку. Подбор SSD — только после подтверждения и проверки точной модели/интерфейса.",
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
					Title: "Файл подкачки на HDD", Confidence: "низкая — конфигурация, не замер",
					Evidence: "Файл подкачки " + pf.Name + " расположен на диске, который Windows определяет как HDD.",
					Action:   "Не меняйте настройки подкачки без резервной копии. При достаточном месте на SSD специалист может рассмотреть перенос; это не автоматическая рекомендация.",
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
			Title: "Автозагрузка: много видимых записей", Confidence: "низкая — не доказательство причины",
			Evidence: "Видимых записей: " + strconv.Itoa(r.Startup.Count) + ". Список неполный: задачи и службы Windows в него не входят.",
			Action:   "Отключайте по одной лишние программы (см. памятку ниже) и перезагружайтесь; не удаляйте их вслепую.",
		})
	}
	if len(bns) > 0 {
		v.Bottlenecks = bns
		v.BottleneckLead = "Это кандидаты по одному снимку, а не диагноз. Точное узкое место покажет замер под вашей обычной нагрузкой; путать высокую загрузку с «слабым» железом нельзя."
	} else {
		v.BottleneckLead = "По текущим данным подтверждённого узкого места нет. Это не доказывает, что компьютер сбалансирован: скорость CPU, GPU, памяти и диска не измерялась."
	}
	v.BottleneckLimits = []string{
		"Нет FPS и загрузки GPU — для игр нельзя выбрать между процессором и видеокартой.",
		"Нет бенчмарка CPU, скорости памяти/шины и реальной скорости диска — «мощный» или «медленный» по названию не оценивается.",
		"Нет температуры под нагрузкой — троттлинг в этом отчёте не проверен.",
		"Сценарий использования не выбран: советы «для игр / для вычислений» по одному снимку были бы гаданием.",
	}

	// --- Brief "everything else is OK" -------------------------------------
	var ok []string
	if moduleOK("memory.usage") && r.Memory.TotalMB != nil && r.Memory.LoadPercent != nil && !catHas["memory"] {
		ok = append(ok, "память (занято "+fnum(*r.Memory.LoadPercent)+"%)")
	}
	if moduleOK("volumes.summary") && r.Volumes != nil && !catHas["space"] && sysVol != "" {
		for _, vol := range r.Volumes {
			if strings.EqualFold(strings.TrimSpace(vol.DriveLetter), sysVol) && vol.FreeGB != nil {
				ok = append(ok, "свободное место на "+sysVol+" ("+fnum(*vol.FreeGB)+" ГБ)")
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
			ok = append(ok, "состояние диска (Windows сообщает, что исправен)")
		}
	}
	if moduleOK("startup.inventory") && !catHas["startup"] && r.Startup.Count > 0 {
		ok = append(ok, "видимые записи автозагрузки ("+strconv.Itoa(r.Startup.Count)+")")
	}
	if moduleOK("events.summary") && !catHas["events"] {
		ok = append(ok, "журнал без аварий, зависаний и ошибок обновлений")
	}
	if moduleOK("gpu.summary") && !catHas["gpu"] && len(r.GPUs) > 0 {
		ok = append(ok, "драйвер видеокарты")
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
			cpu += "; ядер: " + strconv.Itoa(r.CPU.Cores) + ", потоков: " + strconv.Itoa(r.CPU.LogicalProcessors)
		}
		if r.CPU.LoadPercent != nil {
			cpu += "; загрузка в момент проверки: " + inum(*r.CPU.LoadPercent) + "%"
		}
		v.Technical = append(v.Technical, kv{"Процессор", cpu})
	}
	if r.Memory.TotalMB != nil {
		mem := fnum(*r.Memory.TotalMB/1024) + " ГБ"
		if r.Memory.AvailableMB != nil {
			mem += "; свободно " + inum(*r.Memory.AvailableMB) + " МБ"
		}
		if r.Memory.LoadPercent != nil {
			mem += "; занято " + fnum(*r.Memory.LoadPercent) + "%"
		}
		v.Technical = append(v.Technical, kv{"Память", mem})
	}
	for _, vol := range r.Volumes {
		s := strings.TrimSpace(vol.DriveLetter)
		if !strings.HasSuffix(s, ":") {
			s += ":"
		}
		if vol.SizeGB != nil {
			s += ": всего " + fnum(*vol.SizeGB) + " ГБ"
		}
		if vol.FreeGB != nil {
			s += ", свободно " + fnum(*vol.FreeGB) + " ГБ"
		}
		if vol.FreePercent != nil {
			s += " (" + fnum(*vol.FreePercent) + "%)"
		}
		v.Technical = append(v.Technical, kv{"Диск", s})
	}
	for _, d := range r.Disks {
		s := d.FriendlyName + ": состояние — " + ruDiskStatus(d.HealthStatus) + "; работа — " + ruDiskStatus(d.OperationalStatus)
		if d.SmartCountersAvailable {
			s += "; счётчики самодиагностики доступны"
		} else {
			s += "; счётчики самодиагностики недоступны"
		}
		v.Technical = append(v.Technical, kv{"Накопитель", s})
	}
	v.Technical = append(v.Technical, kv{"Автозагрузка", strconv.Itoa(r.Startup.Count) + " " + plural(r.Startup.Count, "видимая запись", "видимые записи", "видимых записей")})
	if days > 0 {
		ev := "за " + strconv.Itoa(days) + " дн.: аварийных завершений — " + strconv.Itoa(len(r.Events.Bugchecks)) +
			", ошибок оборудования — " + strconv.Itoa(len(r.Events.WHEA)) +
			", зависаний — " + strconv.Itoa(len(r.Events.AppHangs)) +
			", ошибок обновлений — " + strconv.Itoa(len(r.Events.UpdateFailures)) +
			", неожиданных выключений — " + strconv.Itoa(r.Events.UnexpectedShutdownCount)
		v.Technical = append(v.Technical, kv{"Журнал сбоев", ev})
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
	v.Technical = append(v.Technical, kv{"Проверки", "выполнено " + strconv.Itoa(okCount) + ", без данных " + strconv.Itoa(errCount) + ", пропущено " + strconv.Itoa(skipCount)})
	if r.DurationSec > 0 {
		v.Technical = append(v.Technical, kv{"Время проверки", fnum(r.DurationSec) + " с"})
	}
	if r.Elevated {
		v.Technical = append(v.Technical, kv{"Права", "с правами администратора"})
	} else {
		v.Technical = append(v.Technical, kv{"Права", "без прав администратора"})
	}
	v.Summary = summarizeView(v)
	return v
}

func plainError(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "go_collector_error", "collector_error", "error":
		return "сборщик не смог получить данные"
	case "timeout":
		return "истекло время ожидания"
	case "access_denied":
		return "нет доступа"
	case "not_requested":
		return "не запрашивалась"
	default:
		return "данные получить не удалось"
	}
}

const pageTemplate = `<!doctype html>
<html lang="ru">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'; base-uri 'none'; form-action 'none'">
<title>{{.Title}}</title>
<style>
:root{--paper:#f7f4ea;--card:#fffdf6;--ink:#20211e;--text:#2a2b26;--muted:#565a4e;--dim:#6b6f62;--line:#d8d3c1;--lime:#d8f45b;--red:#a83420}
*{box-sizing:border-box}
html{min-height:100%}
body{margin:0;background:var(--paper);color:var(--text);font-family:"Segoe UI",Roboto,Arial,sans-serif;font-size:16px;line-height:1.55;-webkit-font-smoothing:antialiased}
body::before{content:"";display:block;height:5px;background:var(--ink)}
.page{max-width:860px;margin:0 auto;padding:28px 36px 42px}
.top{display:flex;justify-content:space-between;align-items:baseline;gap:16px;border-bottom:1px solid var(--line);padding-bottom:14px;margin-bottom:26px}
.brand{font-family:Georgia,"Times New Roman",serif;font-weight:700;font-size:24px;color:var(--ink);letter-spacing:-.02em}
.brand i{display:inline-block;width:22px;height:22px;line-height:21px;text-align:center;background:var(--ink);color:var(--lime);font-style:normal;font-size:15px;margin-right:8px;vertical-align:2px}
.meta{font-family:Consolas,"Courier New",monospace;font-size:11px;letter-spacing:.08em;text-transform:uppercase;color:var(--dim);text-align:right}
h1{font-family:Georgia,"Times New Roman",serif;font-weight:400;font-size:38px;line-height:1.15;letter-spacing:-.02em;margin:0 0 12px;color:var(--ink)}
.lead{font-size:18px;line-height:1.5;margin:0 0 16px;max-width:680px}
.passport{font-size:13px;color:var(--muted);border-top:1px solid var(--line);border-bottom:1px solid var(--line);padding:11px 0;margin:0 0 30px}
h2{font-family:Georgia,"Times New Roman",serif;font-weight:400;font-size:26px;line-height:1.2;margin:34px 0 14px;color:var(--ink)}
.summary-box{border:1px solid var(--ink);background:var(--card);padding:16px 20px 6px;margin:0 0 28px}
.summary-box h2{font-size:21px;margin:0 0 8px}
.summary-list{list-style:none;margin:0;padding:0;display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:1px 22px}
.summary-item{padding:11px 0 12px;border-top:1px solid var(--line)}
.summary-item h3{font-size:16px;line-height:1.35;margin:0 0 4px;font-weight:650}
.summary-item p{margin:0 0 4px;font-size:14px}
.summary-item .tag{display:block;margin-bottom:4px}
.summary-item.important .tag{color:var(--red)}
.summary-item.assumption .tag{color:#7a5b00}
.summary-item.ok .tag{color:#52651a}
.summary-item.limit .tag{color:var(--muted)}
.summary-action{font-size:13px;color:var(--muted)}
.summary-action b{text-transform:uppercase;font-size:10px;letter-spacing:.05em;color:var(--ink)}
.issue{background:var(--card);border:1px solid var(--line);border-left:4px solid var(--ink);padding:18px 20px;margin:0 0 14px}
.issue.medium{border-left-color:#b7791f}
.issue.high{border-left-color:var(--red)}
.issue.info{border-left-color:#8a9a3a}
.issue.low{border-left-color:var(--dim)}
.tag{font-family:Consolas,"Courier New",monospace;font-size:10px;letter-spacing:.09em;text-transform:uppercase;color:var(--muted);margin:0 0 6px}
.issue.high .tag{color:var(--red)}
.issue h3{font-size:19px;line-height:1.35;margin:0 0 7px;font-weight:650}
.issue p{margin:0 0 9px}
.issue .detail{font-size:13px;color:var(--dim)}
.action{background:var(--paper);border:1px solid var(--line);padding:11px 14px;margin-top:11px}
.action b{display:block;font-size:12px;letter-spacing:.05em;text-transform:uppercase;margin-bottom:3px}
.action p{margin:0}
.ok{background:var(--card);border:1px solid var(--line);border-left:4px solid var(--lime);padding:15px 18px;margin:12px 0 0}
.ok h2{font-size:21px;margin:0 0 5px}
.ok p{margin:0}
ul{margin:8px 0 0;padding-left:20px}
li{margin:0 0 5px}
.small{font-size:13px;color:var(--muted)}
.glossary .route{margin:8px 0 0;padding-left:22px}
.glossary .route li{margin:0 0 8px}
.glossary .terms{display:grid;grid-template-columns:190px minmax(0,1fr);gap:7px 16px;margin:10px 0 12px;font-size:14px}
.glossary .terms dt{font-weight:650;color:var(--ink)}
.glossary .terms dd{margin:0;color:var(--text)}
details{margin-top:30px;border-top:1px solid var(--line);padding-top:14px}
summary{cursor:pointer;font-family:Consolas,"Courier New",monospace;font-size:11px;letter-spacing:.07em;text-transform:uppercase;color:var(--muted)}
table{border-collapse:collapse;width:100%;margin-top:12px;font-size:14px}
td{border-top:1px solid var(--line);padding:8px 8px 8px 0;vertical-align:top}
td:first-child{width:170px;color:var(--muted)}
footer{margin-top:32px;padding-top:14px;border-top:1px solid var(--line);font-size:12px;color:var(--dim)}
@media(max-width:640px){.page{padding:20px 18px 32px}.top{display:block}.meta{text-align:left;margin-top:7px}h1{font-size:31px}h2{font-size:23px}.summary-list{grid-template-columns:1fr}}
@media print{body{background:#fff}.page{max-width:none;padding:0}.issue,.ok{break-inside:avoid}details{display:none}}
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
  <h2>Остальное в порядке</h2>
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
<li><b>Сначала — бесплатные шаги.</b> Освободите место, закройте лишние программы, проверьте автозагрузку и обновите драйверы по инструкции. Если в отчёте есть важные находки — начните с них.</li>
<li><b>Повторите проверку.</b> Сделайте те же действия и запустите Diagnorium снова: так видно, помогло ли изменение. Для эпизодических тормозов включите «Наблюдение».</li>
<li><b>Апгрейд — только по узкому месту.</b> Если память почти всегда занята, а диск — HDD, сначала проверьте это; покупать «мощный компьютер» вслепую не нужно. Решение по точной модели принимает специалист.</li>
<li><b>Если не хочется разбираться.</b> Покажите полный отчёт мастеру или ИИ; перед отправкой проверьте, что в нём нет лишних личных данных. Diagnorium сам отчёт никуда не отправляет.</li>
</ol>
<h2>Термины простыми словами</h2>
<dl class="terms">
<dt>SSD и HDD</dt><dd>SSD — быстрый накопитель без движущихся частей. HDD — жёсткий диск с пластинами; он обычно медленнее.</dd>
<dt>Драйвер</dt><dd>Программа, через которую Windows общается с устройством: видеокартой, сетью, диском.</dd>
<dt>BIOS</dt><dd>Базовая прошивка материнской платы. Обновляйте только по официальной инструкции производителя.</dd>
<dt>SMART</dt><dd>Встроенная самодиагностика диска. Windows может не показать её без отдельной утилиты; неизвестное значение не значит «всё хорошо».</dd>
<dt>WHEA</dt><dd>Сообщения Windows об ошибках оборудования. Это признак для проверки, а не установленный диагноз.</dd>
<dt>Аварийное завершение Windows</dt><dd>Система выключилась из-за критической ошибки. Код ошибки помогает искать причину, но сам её не называет.</dd>
<dt>Файл подкачки</dt><dd>Место на диске, куда Windows выгружает часть оперативной памяти. На HDD он может замедлять работу.</dd>
<dt>Автозагрузка</dt><dd>Программы, которые запускаются вместе с Windows. Лишние можно отключить в Диспетчере задач.</dd>
</dl>
<p class="small">Не знаете, что значит слово? Не меняйте настройки вслепую: сначала проверьте, что оно относится к вашему компьютеру.</p>
</section>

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
</html>
`
