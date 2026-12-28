package watch

import (
	"strings"
	"testing"
	"time"
)

// flatEpisode has the same coverage as comparisonEpisode but no metric moves,
// so no recommendation should be invented.
func flatEpisode() Episode {
	trigger := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	ep := Episode{
		SchemaVersion: 1, ID: "watch-flat", Trigger: "manual", TriggeredAt: trigger,
		PreSeconds: 60, PostSeconds: 60, IntervalSeconds: 5, Complete: true,
	}
	for off := -55; off <= 55; off += 5 {
		s := Sample{
			Time:              trigger.Add(time.Duration(off) * time.Second),
			CPUPercent:        fp(20),
			MemoryLoadPercent: fp(50),
			CommitPercent:     fp(30),
			DiskLatencyMs:     fp(2),
			DiskQueue:         fp(0.1),
		}
		if off%10 == 0 {
			s.PagesInputPerSec = fp(100)
		}
		ep.Samples = append(ep.Samples, s)
	}
	return ep
}

func adviceText(advice []reportAdvice) string {
	var parts []string
	for _, a := range advice {
		parts = append(parts, a.Title, a.Observed, a.Meaning, a.Action, a.Check)
	}
	return strings.Join(parts, " ")
}

func TestB35WatchAdviceIsMeasurementLinked(t *testing.T) {
	ep := comparisonEpisode()
	cmp := SummarizeEpisode(ep)
	if !cmp.Comparable {
		t.Fatalf("test episode should be comparable: %s", cmp.Reason)
	}
	advice, noChanges := episodeAdvice(ep, cmp)
	if noChanges != "" {
		t.Errorf("episode with notable changes must not say no changes needed: %s", noChanges)
	}
	if len(advice) < 4 {
		t.Fatalf("expected CPU, memory, disk latency and queue advice, got %d: %+v", len(advice), advice)
	}
	byTitle := map[string]reportAdvice{}
	for _, a := range advice {
		byTitle[a.Title] = a
		if a.Title == "" || a.Observed == "" || a.Meaning == "" || a.Action == "" || a.Check == "" {
			t.Errorf("advice item lacks one of the B35 fields: %+v", a)
		}
	}
	cpu, ok := byTitle["Процессор: нагрузка около отметки выросла"]
	if !ok {
		t.Fatalf("no CPU advice: %+v", advice)
	}
	for _, want := range []string{"в среднем 90 %", "ранее 20 %", "выше на 70 п.п.", "максимум 90 %"} {
		if !strings.Contains(cpu.Observed, want) {
			t.Errorf("CPU evidence missing %q: %s", want, cpu.Observed)
		}
	}
	if !strings.Contains(cpu.Check, "Запишите эпизод ещё раз") {
		t.Errorf("CPU advice should say how to verify: %s", cpu.Check)
	}
	disk, ok := byTitle["Диск: задержка около отметки выросла"]
	if !ok {
		t.Fatalf("no disk latency advice: %+v", advice)
	}
	for _, want := range []string{"в среднем 50 мс", "ранее 2 мс", "выше на 48 мс"} {
		if !strings.Contains(disk.Observed, want) {
			t.Errorf("disk evidence missing %q: %s", want, disk.Observed)
		}
	}
	if !strings.Contains(disk.Action, "драйвер") {
		t.Errorf("disk advice should mention checking the driver: %s", disk.Action)
	}
	if _, ok := byTitle["Память: около отметки занято больше"]; !ok {
		t.Errorf("no memory advice: %+v", advice)
	}
	if _, ok := byTitle["Диск: очередь запросов около отметки выросла"]; !ok {
		t.Errorf("no disk queue advice: %+v", advice)
	}

	all := strings.ToLower(adviceText(advice))
	for _, banned := range []string{"виноват", "гарантир", "точно установлено", "нужно купить", "купите", "апгрейд нужен"} {
		if strings.Contains(all, banned) {
			t.Errorf("watch advice contains a promise/verdict %q: %s", banned, all)
		}
	}
}

func TestB35WatchNoChangesOnFlatEpisode(t *testing.T) {
	ep := flatEpisode()
	cmp := SummarizeEpisode(ep)
	advice, noChanges := episodeAdvice(ep, cmp)
	if len(advice) != 0 {
		t.Fatalf("flat episode must not produce recommendations: %+v", advice)
	}
	for _, want := range []string{"Около вашей отметки измеренные показатели существенно не изменились", "Причину замедления установить не удалось"} {
		if !strings.Contains(noChanges, want) {
			t.Errorf("no-changes text missing %q: %s", want, noChanges)
		}
	}
	if strings.Contains(strings.ToLower(noChanges), "ничего менять не нужно") {
		t.Errorf("no-changes text must not say nothing needs changing: %s", noChanges)
	}

	out, err := RenderHTML(ep)
	if err != nil {
		t.Fatal(err)
	}
	h := string(out)
	for _, want := range []string{"Заметных изменений не обнаружено", "Что измерено", "Не измерялись", "Что проверить дальше", "Что делать", "не диагноз"} {
		if !strings.Contains(h, want) {
			t.Errorf("flat episode report missing %q", want)
		}
	}
	if strings.Contains(h, "Ничего менять не нужно") {
		t.Error("flat episode report still says nothing needs changing")
	}
	if strings.Contains(h, "Как проверить результат") {
		t.Error("flat episode report must not show a finding's how-to-check block")
	}
}

func TestB35WatchInsufficientCoverageDoesNotGuess(t *testing.T) {
	trigger := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	ep := Episode{SchemaVersion: 1, ID: "short", TriggeredAt: trigger, IntervalSeconds: 1, Complete: true}
	for off := -3; off <= 3; off++ {
		ep.Samples = append(ep.Samples, Sample{Time: trigger.Add(time.Duration(off) * time.Second), CPUPercent: fp(95)})
	}
	cmp := SummarizeEpisode(ep)
	if cmp.Comparable {
		t.Fatal("short episode must not be comparable")
	}
	advice, noChanges := episodeAdvice(ep, cmp)
	if noChanges != "" {
		t.Errorf("incomplete coverage must not say nothing to change: %s", noChanges)
	}
	if len(advice) != 1 || !strings.Contains(advice[0].Title, "Недостаточно данных") {
		t.Fatalf("expected a single insufficient-data advice, got: %+v", advice)
	}
	for _, want := range []string{"80%", "Запишите эпизод ещё раз", "n больше нуля"} {
		if !strings.Contains(adviceText(advice), want) {
			t.Errorf("insufficient-data advice missing %q: %s", want, adviceText(advice))
		}
	}

	out, err := RenderHTML(ep)
	if err != nil {
		t.Fatal(err)
	}
	h := string(out)
	for _, want := range []string{"Недостаточно данных для вывода", "Как проверить результат", "Запишите эпизод ещё раз"} {
		if !strings.Contains(h, want) {
			t.Errorf("short episode report missing %q", want)
		}
	}
	if strings.Contains(h, "Ничего менять не нужно") {
		t.Error("short episode report must not claim nothing needs changing")
	}
}

func TestB35WatchTopProcessAdvice(t *testing.T) {
	ep := comparisonEpisode()
	for i := range ep.Samples {
		ep.Samples[i].TopCPU = []ProcessSample{{Name: "chrome.exe", CPUPercent: 40}}
	}
	cmp := SummarizeEpisode(ep)
	advice, _ := episodeAdvice(ep, cmp)
	var top *reportAdvice
	for i := range advice {
		if strings.Contains(advice[i].Title, "chrome.exe") {
			top = &advice[i]
			break
		}
	}
	if top == nil {
		t.Fatalf("no top-process advice: %+v", advice)
	}
	for _, want := range []string{"в среднем 40", "максимум 40", "chrome.exe"} {
		if !strings.Contains(top.Observed, want) {
			t.Errorf("top-process evidence missing %q: %s", want, top.Observed)
		}
	}
	if !strings.Contains(top.Meaning, "не диагноз") {
		t.Errorf("top-process advice should say it is an observation: %s", top.Meaning)
	}
	if !strings.Contains(top.Action, "закройте") {
		t.Errorf("top-process advice should suggest closing only if not needed: %s", top.Action)
	}
	if !strings.Contains(top.Check, "Запишите новый эпизод") {
		t.Errorf("top-process advice should say how to check: %s", top.Check)
	}

	out, err := RenderHTML(ep)
	if err != nil {
		t.Fatal(err)
	}
	h := string(out)
	for _, want := range []string{"Процесс chrome.exe занимал заметную долю CPU", "Как проверить результат", "Что это может означать", "Что сделать"} {
		if !strings.Contains(h, want) {
			t.Errorf("top-process report missing %q", want)
		}
	}
}

func TestB35WatchAdviceEnglish(t *testing.T) {
	t.Setenv("DIAGNORIUM_LANG", "en")

	ep := comparisonEpisode()
	for i := range ep.Samples {
		ep.Samples[i].TopCPU = []ProcessSample{{Name: "chrome.exe", CPUPercent: 40}}
	}
	out, err := RenderHTML(ep)
	if err != nil {
		t.Fatal(err)
	}
	h := string(out)
	for _, want := range []string{
		"What to do", "What is visible", "What it may mean", "What to do", "How to check the result",
		"Processor: load around the mark increased", "average 90 %", "earlier 20 %", "higher by 70 p.p.",
		"Record another episode at a similar moment", "does not determine the cause",
		"Process chrome.exe used a noticeable share of CPU", "This is an observation about the process",
		"A recommendation appears only when the change",
	} {
		if !strings.Contains(h, want) {
			t.Errorf("EN watch advice missing %q", want)
		}
	}
	assertWatchNoCyrillic(t, "EN watch advice report", h)

	flatOut, err := RenderHTML(flatEpisode())
	if err != nil {
		t.Fatal(err)
	}
	fh := string(flatOut)
	if !strings.Contains(fh, "No notable changes found") {
		t.Errorf("EN flat report should say no notable changes found: %s", fh)
	}
	for _, want := range []string{"did not change substantially around your mark", "cause of the slowdown was not established", "What was measured", "What was not measured", "What to check next"} {
		if !strings.Contains(fh, want) {
			t.Errorf("EN flat report missing %q", want)
		}
	}
	if strings.Contains(fh, "No changes needed") {
		t.Error("EN flat report must not say no changes needed")
	}
	assertWatchNoCyrillic(t, "EN flat watch report", fh)

	trigger := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	short := Episode{SchemaVersion: 1, ID: "short", TriggeredAt: trigger, IntervalSeconds: 1, Complete: true}
	for off := -3; off <= 3; off++ {
		short.Samples = append(short.Samples, Sample{Time: trigger.Add(time.Duration(off) * time.Second), CPUPercent: fp(95)})
	}
	shortOut, err := RenderHTML(short)
	if err != nil {
		t.Fatal(err)
	}
	sh := string(shortOut)
	for _, want := range []string{"Not enough data for a conclusion", "How to check the result", "Record the episode again"} {
		if !strings.Contains(sh, want) {
			t.Errorf("EN short advice report missing %q", want)
		}
	}
	if strings.Contains(sh, "No changes needed") || strings.Contains(sh, "No notable changes found") {
		t.Error("EN short report must not say no changes are needed")
	}
	assertWatchNoCyrillic(t, "EN short advice report", sh)
}
