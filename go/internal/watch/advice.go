package watch

import (
	"sort"
	"strings"
)

// Thresholds for a notable change around the user's mark. They are deliberately
// conservative, and the report states them next to the recommendations so every
// item is tied to a measurable criterion. A change below the threshold is not
// reported as a finding; an episode with no findings gets an honest
// "no notable changes found" instead of an invented problem. Level thresholds
// (CPU ≥80%, RAM ≥90%, etc.) are checked separately: a constantly high level
// with no growth is still worth showing and must never be presented as normal.
const (
	adviceCPUChangePP    = 15.0
	adviceCPUHighPct     = 80.0
	adviceMemChangePP    = 10.0
	adviceMemHighPct     = 90.0
	adviceCommitChangePP = 15.0
	adviceCommitHighPct  = 90.0
	adviceDiskChangeMs   = 10.0
	adviceDiskHighMs     = 20.0
	adviceDiskHighMaxMs  = 100.0
	adviceQueueChange    = 1.0
	adviceQueueHigh      = 2.0
	advicePagesChange    = 500.0
	advicePagesHigh      = 1000.0
	adviceTopProcessPct  = 25.0
)

// reportAdvice is one recommendation for an episode report: what was observed
// (with the measured numbers), what it may mean, what to do and how to verify
// the result on a repeat episode. It describes measurements and never claims a
// diagnosed cause or recommends an upgrade.
type reportAdvice struct {
	Title    string
	Observed string
	Meaning  string
	Action   string
	Check    string
}

// findingBasis records why a recommendation appeared: because the average
// changed around the mark (delta) or because the level around the mark was
// high even without a notable change (level). The in-app digest uses it to keep
// "notable changes" and "constantly high load" as two different results.
type findingBasis int

const (
	findingDelta findingBasis = iota
	findingLevel
)

// topProcessAgg is the episode-wide aggregate for one process image name.
type topProcessAgg struct {
	Name    string
	Sum     float64
	Max     float64
	Present int
}

// aggregateTopProcesses groups the per-sample top CPU lists by image name and
// orders them by total CPU share. It is descriptive only.
func aggregateTopProcesses(ep Episode) []topProcessAgg {
	byName := map[string]*topProcessAgg{}
	for _, s := range ep.Samples {
		for _, p := range s.TopCPU {
			name := strings.TrimSpace(p.Name)
			if name == "" {
				continue
			}
			key := strings.ToLower(name)
			a := byName[key]
			if a == nil {
				a = &topProcessAgg{Name: name}
				byName[key] = a
			}
			a.Sum += p.CPUPercent
			if p.CPUPercent > a.Max {
				a.Max = p.CPUPercent
			}
			a.Present++
		}
	}
	list := make([]topProcessAgg, 0, len(byName))
	for _, a := range byName {
		list = append(list, *a)
	}
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].Sum != list[j].Sum {
			return list[i].Sum > list[j].Sum
		}
		return list[i].Name < list[j].Name
	})
	return list
}

// metricValue formats one metric value with its unit the way the report does.
func metricValue(v float64, m MetricComparison) string {
	switch m.Unit {
	case "%":
		return fmtNum(v, m.Digits) + " %"
	case "":
		return fmtNum(v, m.Digits)
	default:
		return fmtNum(v, m.Digits) + " " + m.Unit
	}
}

// metricEvidence states the measured basis of a finding: the average around
// the mark, the earlier average, the change and the maximum.
func metricEvidence(m MetricComparison) string {
	return trf("%s около отметки: в среднем %s (ранее %s; %s), максимум %s.",
		"%s around the mark: average %s (earlier %s; %s), maximum %s.",
		m.Label, metricValue(m.Around.Mean, m), metricValue(m.Earlier.Mean, m), fmtAroundChange(m), metricValue(m.Around.Max, m))
}

// metricFinding turns one metric comparison into a recommendation only when
// the measured change or level crosses a stated threshold.
func metricFinding(m MetricComparison) (reportAdvice, findingBasis, bool) {
	if m.AroundChange == nil || m.Earlier.Count == 0 || m.Around.Count == 0 {
		return reportAdvice{}, findingDelta, false
	}
	change := *m.AroundChange
	observed := metricEvidence(m)
	switch m.Key {
	case "cpu":
		if change >= adviceCPUChangePP || m.Around.Mean >= adviceCPUHighPct {
			basis := findingDelta
			title := tr("Процессор: нагрузка около отметки выросла", "Processor: load around the mark increased")
			meaning := tr("Нагрузка на процессор около отметки была выше, чем ранее. Это может быть рабочая задача, фоновая программа или обновление; запись не определяет причину.", "Processor load around the mark was higher than earlier. This may be a work task, a background program or an update; the recording does not determine the cause.")
			if change < adviceCPUChangePP {
				basis = findingLevel
				title = tr("Процессор: высокая нагрузка около отметки", "Processor: high load around the mark")
				meaning = tr("Процессор был сильно загружен и до отметки. Это может быть рабочая задача или фоновая программа; запись не определяет причину.", "The processor was already heavily loaded before the mark. This may be a work task or a background program; the recording does not determine the cause.")
			}
			return reportAdvice{
				Title:    title,
				Observed: observed,
				Meaning:  meaning,
				Action:   tr("Посмотрите таблицу процессов ниже. Если среди них есть лишние программы, закройте их; не завершайте системные процессы вслепую. Если нагрузка повторяется, запишите, что вы делали в этот момент.", "Look at the process table below. If there are unnecessary programs, close them; do not kill system processes blindly. If the load recurs, note what you were doing at that moment."),
				Check:    tr("Запишите эпизод ещё раз в похожий момент: средняя загрузка CPU около отметки должна снизиться — или станет видно, что её даёт рабочая задача.", "Record another episode at a similar moment: the average CPU load around the mark should drop — or it will become clear that a work task is causing it."),
			}, basis, true
		}
	case "memory_load":
		if change >= adviceMemChangePP || m.Around.Mean >= adviceMemHighPct {
			basis := findingDelta
			title := tr("Память: около отметки занято больше", "Memory: more in use around the mark")
			meaning := tr("Физическая память около отметки была занята сильнее, чем ранее. Это может быть много открытых программ или вкладок; запись не доказывает нехватку памяти и не является основанием для покупки.", "Physical memory around the mark was more in use than earlier. This may be many open programs or tabs; the recording does not prove a memory shortage and is not a reason to buy anything.")
			if change < adviceMemChangePP {
				basis = findingLevel
				title = tr("Память: высокая занятость около отметки", "Memory: high usage around the mark")
				meaning = tr("Память была сильно занята и до отметки. Это может быть много открытых программ или вкладок; запись не доказывает нехватку памяти и не является основанием для покупки.", "Memory was already heavily used before the mark. This may be many open programs or tabs; the recording does not prove a memory shortage and is not a reason to buy anything.")
			}
			return reportAdvice{
				Title:    title,
				Observed: observed,
				Meaning:  meaning,
				Action:   tr("Закройте лишние программы и вкладки, проверьте автозагрузку: Диспетчер задач → «Автозагрузка». Это бесплатно и не удаляет программы.", "Close unnecessary programs and tabs and review startup: Task Manager → Startup. This is free and does not uninstall anything."),
				Check:    tr("Запишите эпизод ещё раз: максимальная занятость RAM около отметки должна снизиться. Если она снова близка к 100% при обычной работе, покажите запись специалисту.", "Record the episode again: the maximum RAM usage around the mark should drop. If it is close to 100% again during normal work, show the recording to a specialist."),
			}, basis, true
		}
	case "commit":
		if change >= adviceCommitChangePP || m.Around.Mean >= adviceCommitHighPct {
			basis := findingDelta
			if change < adviceCommitChangePP {
				basis = findingLevel
			}
			return reportAdvice{
				Title:    tr("Файл подкачки: commit около отметки выше", "Page file: commit is higher around the mark"),
				Observed: observed,
				Meaning:  tr("Commit — это выделенная программам память, включая файл подкачки. Рост может указывать на нехватку памяти, но сам по себе её не доказывает.", "Commit is memory reserved for programs, including the page file. A rise may point to a memory shortage, but does not prove it by itself."),
				Action:   tr("Закройте лишние программы и вкладки, проверьте автозагрузку; при повторе покажите запись специалисту.", "Close unnecessary programs and tabs and review startup; if it recurs, show the recording to a specialist."),
				Check:    tr("Запишите эпизод снова: максимум commit около отметки должен снизиться.", "Record the episode again: the maximum commit around the mark should drop."),
			}, basis, true
		}
	case "disk_latency":
		if change >= adviceDiskChangeMs || m.Around.Mean >= adviceDiskHighMs || m.Around.Max >= adviceDiskHighMaxMs {
			basis := findingDelta
			title := tr("Диск: задержка около отметки выросла", "Disk: latency around the mark increased")
			meaning := tr("Диск отвечал медленнее, чем ранее. Это может быть фоновая запись, обновление, проверка антивирусом или состояние накопителя; запись не определяет причину.", "The disk responded more slowly than earlier. This may be a background write, an update, an antivirus scan or the drive's condition; the recording does not determine the cause.")
			if change < adviceDiskChangeMs {
				basis = findingLevel
				title = tr("Диск: высокая задержка около отметки", "Disk: high latency around the mark")
				meaning = tr("Диск отвечал медленно около отметки. Это может быть фоновая запись, обновление или состояние накопителя; запись не определяет причину.", "The disk responded slowly around the mark. This may be a background write, an update or the drive's condition; the recording does not determine the cause.")
			}
			return reportAdvice{
				Title:    title,
				Observed: observed,
				Meaning:  meaning,
				Action:   tr("Проверьте, что активно пишет на диск: обновления, резервное копирование, антивирусная проверка. Закройте лишние задачи и повторите эпизод. Если задержка остаётся высокой без нагрузки, обновите драйвер накопителя и чипсета у производителя компьютера.", "Check what is writing to the disk: updates, backups, an antivirus scan. Close the extra tasks and repeat the episode. If latency stays high without load, update the storage and chipset driver from the PC manufacturer."),
				Check:    tr("Запишите эпизод снова: задержка диска около отметки должна стать ниже. Если рост повторяется при простое, покажите запись специалисту.", "Record the episode again: disk latency around the mark should drop. If the rise recurs at idle, show the recording to a specialist."),
			}, basis, true
		}
	case "disk_queue":
		if change >= adviceQueueChange || m.Around.Mean >= adviceQueueHigh {
			basis := findingDelta
			if change < adviceQueueChange {
				basis = findingLevel
			}
			return reportAdvice{
				Title:    tr("Диск: очередь запросов около отметки выросла", "Disk: queue around the mark increased"),
				Observed: observed,
				Meaning:  tr("Одновременных запросов к диску стало больше. Это может быть следствием фоновой записи или медленного накопителя; запись не определяет причину.", "More requests were waiting for the disk at the same time. This may follow from background writes or a slow drive; the recording does not determine the cause."),
				Action:   tr("Закройте программы, которые активно пишут на диск, и повторите эпизод. Если очередь растёт без нагрузки, проверьте накопитель и его драйвер.", "Close programs that actively write to the disk and repeat the episode. If the queue grows without load, check the drive and its driver."),
				Check:    tr("Запишите эпизод снова: средняя очередь диска около отметки должна уменьшиться.", "Record the episode again: the average disk queue around the mark should decrease."),
			}, basis, true
		}
	case "pages":
		if change >= advicePagesChange || m.Around.Mean >= advicePagesHigh {
			basis := findingDelta
			if change < advicePagesChange {
				basis = findingLevel
			}
			return reportAdvice{
				Title:    tr("Обмен страниц: около отметки вырос", "Page swapping: increased around the mark"),
				Observed: observed,
				Meaning:  tr("Система чаще обращалась к файлу подкачки. Это может указывать на нехватку памяти, но не доказывает её; запись не определяет причину.", "The system used the page file more often. This may point to a memory shortage, but does not prove it; the recording does not determine the cause."),
				Action:   tr("Закройте лишние программы и вкладки, проверьте автозагрузку. Если обмен страниц растёт и при небольшой нагрузке, покажите запись специалисту.", "Close unnecessary programs and tabs and review startup. If page swapping grows even under light load, show the recording to a specialist."),
				Check:    tr("Запишите эпизод снова: число страниц в секунду около отметки должно снизиться.", "Record the episode again: the number of pages per second around the mark should drop."),
			}, basis, true
		}
	}
	return reportAdvice{}, findingDelta, false
}

// adviceSummary is the shared result of the advice pass. Digest and the HTML
// report both consume it, so they cannot disagree about what was found.
type adviceSummary struct {
	advice    []reportAdvice
	noChanges string
	deltaKeys []string
	levelKeys []string
	topName   string
}

// episodeAdviceDetailed builds the "what to do" block and records which
// findings came from a notable change (delta), which from a high level alone
// and whether a process stood out. It is the single source for both the report
// and the in-app digest.
func episodeAdviceDetailed(ep Episode, cmp EpisodeComparison) adviceSummary {
	out := adviceSummary{}
	if !cmp.Comparable {
		out.advice = []reportAdvice{{
			Title:    tr("Недостаточно данных для вывода", "Not enough data for a conclusion"),
			Observed: cmp.Reason,
			Meaning:  tr("Сравнение строится, только когда в каждом из трёх окон есть измерения и покрытие не меньше 80%. При меньшем покрытии разница может быть случайной, поэтому вывод о причине не делается.", "The comparison is built only when all three windows have measurements and at least 80% coverage. With less coverage the difference may be random, so no conclusion about the cause is drawn."),
			Action:   tr("Запишите эпизод ещё раз и дождитесь полного окна после отметки: не закрывайте наблюдение раньше времени.", "Record the episode again and wait for the full window after the mark: do not close Watch early."),
			Check:    tr("В новой записи сравнение должно построиться: n больше нуля в каждом из трёх окон, покрытие — не менее 80%.", "In the new recording the comparison should be built: n above zero in each of the three windows and coverage of at least 80%."),
		}}
		return out
	}

	for _, m := range cmp.Metrics {
		if a, basis, ok := metricFinding(m); ok {
			out.advice = append(out.advice, a)
			if basis == findingLevel {
				out.levelKeys = append(out.levelKeys, m.Key)
			} else {
				out.deltaKeys = append(out.deltaKeys, m.Key)
			}
		}
	}

	// A process that held a large share of all CPUs for a sustained part of the
	// episode is a measured observation worth a look, even if the window
	// averages did not cross a threshold.
	if len(ep.Samples) > 0 {
		if list := aggregateTopProcesses(ep); len(list) > 0 {
			top := list[0]
			avg := top.Sum / float64(len(ep.Samples))
			if avg >= adviceTopProcessPct {
				out.topName = top.Name
				out.advice = append(out.advice, reportAdvice{
					Title:    trf("Процесс %s занимал заметную долю CPU", "Process %s used a noticeable share of CPU", top.Name),
					Observed: trf("%s: в среднем %s %% всех CPU за эпизод, максимум %s %%.", "%s: average %s%% of all CPUs over the episode, maximum %s%%.", top.Name, fmtNum(avg, 1), fmtNum(top.Max, 1)),
					Meaning:  tr("Это наблюдение о процессе, а не диагноз: так может вести себя рабочая программа, браузер или фоновая задача.", "This is an observation about the process, not a diagnosis: a work application, a browser or a background task can behave like this."),
					Action:   tr("Проверьте, что это за программа и нужна ли она вам сейчас. Если нет — закройте её обычным способом; не отключайте службы и системные процессы вслепую.", "Check what this program is and whether you need it now. If not, close it normally; do not disable services or system processes blindly."),
					Check:    tr("Запишите новый эпизод в похожий момент: средняя доля этого процесса должна снизиться.", "Record a new episode at a similar moment: the average share of this process should drop."),
				})
			}
		}
	}

	if len(out.advice) == 0 {
		out.noChanges = tr("Около вашей отметки измеренные показатели существенно не изменились. Причину замедления установить не удалось.", "The measured values did not change substantially around your mark. The cause of the slowdown was not established.")
	}
	return out
}

// episodeAdvice builds the "what to do" block of the episode report from the
// measured comparison. It returns either measurement-linked recommendations or
// an honest "no notable changes found" conclusion. When the comparison could
// not be built it says so and asks for a repeat episode instead of guessing.
func episodeAdvice(ep Episode, cmp EpisodeComparison) (advice []reportAdvice, noChanges string) {
	s := episodeAdviceDetailed(ep, cmp)
	return s.advice, s.noChanges
}
