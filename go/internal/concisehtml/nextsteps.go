package concisehtml

import (
	"strings"

	"github.com/martiyanov/diagnorium-go/internal/reportmodel"
)

// NextStep is one concrete, measurement-linked action shown in both the GUI
// result and the HTML report (single source of truth for B35).
type NextStep struct {
	Title string `json:"title"`
	Text  string `json:"text"`
	How   string `json:"how,omitempty"`
	// Area links the step to a Quick Scan tile (B123): cpu, memory, disk,
	// startup or stability. Empty for general steps.
	Area string `json:"area,omitempty"`
}

// NextStepsFor turns the measured report into a short action list. It never
// recommends buying hardware without a measured reason, and says "no changes
// needed" when the available data shows no problem.
func NextStepsFor(r *reportmodel.Report) []NextStep {
	if r == nil {
		return nil
	}
	var steps []NextStep
	add := func(title, text, how, area string) {
		steps = append(steps, NextStep{Title: title, Text: text, How: how, Area: area})
	}

	// B123: the stability tile also gets an action, so "what it means" never
	// dead-ends. These are the same triggers as the event-log findings.
	if len(r.Events.Bugchecks) > 0 || len(r.Events.WHEA) > 0 || r.Events.UnexpectedShutdownCount >= 2 ||
		len(r.Events.AppHangs) >= 2 || len(r.Events.UpdateFailures) > 0 {
		add(tr("Разберитесь с ошибками в журнале Windows", "Investigate the Windows event log errors"),
			tr("Посмотрите коды и даты в полном отчёте. Установите обновления Windows и драйверы с сайта производителя; если ошибки повторяются, покажите отчёт специалисту.", "Check the codes and dates in the full report. Install Windows updates and drivers from the manufacturer's website; if the errors repeat, show the report to a specialist."),
			tr("Повторите проверку через несколько дней: новых записей в журнале быть не должно.", "Repeat the check in a few days: there should be no new entries in the log."), "stability")
	}

	memLoad := 0.0
	haveMem := false
	if r.Memory.LoadPercent != nil {
		memLoad, haveMem = *r.Memory.LoadPercent, true
	} else if r.Memory.TotalMB != nil && r.Memory.AvailableMB != nil && *r.Memory.TotalMB > 0 {
		memLoad = (1 - *r.Memory.AvailableMB / *r.Memory.TotalMB) * 100
		haveMem = true
	}
	if haveMem && (memLoad >= 80 || (r.Memory.TotalMB != nil && r.Memory.AvailableMB != nil && *r.Memory.TotalMB > 0 && *r.Memory.AvailableMB / *r.Memory.TotalMB <= 0.1)) {
		add(tr("Освободите оперативную память", "Free up memory"),
			tr("Закройте лишние программы и проверьте автозагрузку. Это бесплатно и может убрать замедление без покупки памяти.", "Close unnecessary apps and review startup. This is free and may remove the slowdown without buying RAM."),
			tr("Запустите проверку снова: загрузка памяти должна стать ниже.", "Run the check again: memory load should be lower."), "memory")
	}
	if r.CPU.LoadPercent != nil && *r.CPU.LoadPercent >= 90 {
		add(tr("Проверьте, что нагружает процессор", "Check what is loading the processor"),
			tr("Посмотрите список программ в отчёте. Если это не рабочая задача — закройте лишнее; для игр и вычислений нужен отдельный замер под нагрузкой.", "Look at the program list in the report. If this is not work-related, close the extras; games and computing need a separate measurement under load."),
			tr("Повторите проверку в обычный момент работы.", "Repeat the check during normal use."), "cpu")
	}
	// System volume free space. Prefer the system drive reported by Windows.
	sys := strings.TrimSpace(r.OS.SystemDrive)
	for _, v := range r.Volumes {
		letter := strings.TrimSpace(v.DriveLetter)
		if letter == "" || (sys != "" && !strings.EqualFold(letter, sys)) {
			continue
		}
		if v.FreePercent != nil && (*v.FreePercent < 10 || (v.FreeGB != nil && *v.FreeGB < 10)) {
			add(tr("Освободите место на системном диске", "Free up space on the system drive"),
				tr("Удалите ненужные файлы и очистите «Временные файлы». Освобождение места помогает диску и обновлениям.", "Remove unneeded files and clear temporary files. Freeing space helps the disk and updates."),
				tr("Проверьте свободное место в Проводнике и повторите проверку.", "Check free space in File Explorer and repeat the check."), "disk")
		}
		break
	}
	if r.Startup.Count >= 10 {
		add(tr("Проверьте автозагрузку", "Review startup apps"),
			tr("В Диспетчере задач → «Автозагрузка» отключите то, что не нужно при старте Windows. Это не удаляет программы.", "In Task Manager → Startup, disable what you do not need at Windows sign-in. This does not uninstall programs."),
			tr("Перезагрузитесь и повторите проверку: число записей должно уменьшиться.", "Restart and repeat the check: the number of entries should drop."), "startup")
	}
	// B42: measured drive wear or uncorrected errors are a reason to protect data.
	diskRisk := false
	for _, d := range r.Disks {
		if (d.Wear != nil && *d.Wear >= 80) ||
			(d.ReadErrorsUncorrected != nil && *d.ReadErrorsUncorrected > 0) ||
			(d.WriteErrorsUncorrected != nil && *d.WriteErrorsUncorrected > 0) {
			diskRisk = true
		}
	}
	if diskRisk {
		add(tr("Сохраните важные файлы и проверьте накопитель", "Back up important files and check the drive"),
			tr("Windows сообщает высокий износ или неисправленные ошибки накопителя. Сначала сделайте копию важных данных и проверьте диск в фирменной утилите производителя; это не приговор и не повод покупать диск без проверки.", "Windows reports high wear or uncorrected drive errors. First copy important data and check the drive with the manufacturer’s tool; this is not a verdict and not a reason to buy a drive without checking."),
			tr("Повторите проверку после копирования; ошибки должны исчезнуть, износ не растёт скачками.", "Repeat the check after copying; errors should disappear and wear should not jump sharply."), "disk")
	}
	if len(steps) == 0 {
		add(tr("Ничего менять не нужно", "No changes needed"),
			tr("По доступным данным явных проблем нет. Не меняйте настройки и не покупайте комплектующие без причины.", "The available data shows no clear problems. Do not change settings or buy parts without a reason."),
			tr("Если компьютер всё равно тормозит эпизодически — включите «Наблюдение» и нажмите «Сейчас тормозит» в момент замедления.", "If the PC still slows down occasionally, start Watch and press “It’s slow now” when it happens."), "")
	}
	add(tr("Повторите проверку после изменений", "Repeat the check after changes"),
		tr("Сравните результат «до» и «после»: изменились ли загрузка, свободное место или число находок.", "Compare before and after: did load, free space or the number of findings change?"),
		tr("Запустите проверку ещё раз в похожих условиях.", "Run the check again under similar conditions."), "")
	add(tr("Если не хочется разбираться", "If you prefer not to dig in"),
		tr("Покажите полный отчёт мастеру или ИИ. Перед отправкой проверьте, что в нём нет личных данных; Diagnorium сам отчёт никуда не отправляет.", "Show the full report to a technician or an AI. Before sending, check for personal data; Diagnorium never sends it by itself."),
		"", "")
	return steps
}
