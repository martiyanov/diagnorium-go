package watch

import (
	"encoding/json"
	"math"
	"os"
	"strings"
	"testing"
	"time"
)

func highLoadEpisode() Episode {
	trigger := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)
	ep := Episode{
		SchemaVersion: 1, ID: "watch-high-load", Trigger: "manual", TriggeredAt: trigger,
		PreSeconds: 60, PostSeconds: 60, IntervalSeconds: 5, Complete: true,
	}
	for off := -55; off <= 55; off += 5 {
		ep.Samples = append(ep.Samples, Sample{
			Time:              trigger.Add(time.Duration(off) * time.Second),
			CPUPercent:        fp(92),
			MemoryLoadPercent: fp(94),
			CommitPercent:     fp(95),
			DiskLatencyMs:     fp(25),
			DiskQueue:         fp(3),
			PagesInputPerSec:  fp(1500),
		})
	}
	return ep
}

func digestMetric(d Digest, key string) (DigestMetric, bool) {
	for _, m := range d.Metrics {
		if m.Key == key {
			return m, true
		}
	}
	return DigestMetric{}, false
}

func TestDigestGrowthIsContentful(t *testing.T) {
	d := SummarizeDigest(DemoEpisode())
	if d.Kind != DigestKindChanges {
		t.Fatalf("kind = %q, want %q", d.Kind, DigestKindChanges)
	}
	if d.Title != "Выросла нагрузка на процессор и диск" {
		t.Errorf("title = %q", d.Title)
	}
	if !d.Complete || !d.Comparable {
		t.Errorf("complete/comparable = %v/%v, want true/true", d.Complete, d.Comparable)
	}
	if d.EpisodeID != DemoEpisode().ID {
		t.Errorf("episode id = %q", d.EpisodeID)
	}
	if len(d.Metrics) != 4 {
		t.Fatalf("metrics = %d, want exactly 4", len(d.Metrics))
	}
	// Stable order: CPU, disk latency, memory, disk queue.
	wantOrder := []string{"cpu", "disk_latency", "memory_load", "disk_queue"}
	for i, key := range wantOrder {
		if d.Metrics[i].Key != key {
			t.Fatalf("metric[%d] = %q, want %q (order must not be sorted by delta)", i, d.Metrics[i].Key, key)
		}
	}
	cpu, _ := digestMetric(d, "cpu")
	if cpu.Label != "Процессор" || cpu.Before != "24%" || cpu.Around != "87%" || cpu.After != "31%" ||
		cpu.MaxAround != "94%" || cpu.Change != "24% → 87%" || cpu.Delta != "+63 п.п." || cpu.Trend != "up" {
		t.Errorf("cpu digest = %+v", cpu)
	}
	disk, _ := digestMetric(d, "disk_latency")
	if disk.Label != "Задержка диска" || disk.Change != "3 → 31 мс" || disk.Delta != "+28 мс" || disk.MaxAround != "48 мс" {
		t.Errorf("disk digest = %+v", disk)
	}
	mem, _ := digestMetric(d, "memory_load")
	if mem.Label != "Память" || mem.Change != "62% → 64%" || mem.Delta != "+2 п.п." || mem.MaxAround != "65%" {
		t.Errorf("memory digest = %+v", mem)
	}
	queue, _ := digestMetric(d, "disk_queue")
	if queue.Label != "Очередь диска" || queue.Change != "0,2 → 1,6" || queue.Delta != "+1,4" || queue.MaxAround != "2,2" {
		t.Errorf("queue digest = %+v", queue)
	}
	if !strings.Contains(d.Action, "процесс") {
		t.Errorf("priority action = %q, want CPU action", d.Action)
	}
	if d.TopProcess != "example-app.exe" {
		t.Errorf("top process = %q", d.TopProcess)
	}
	if len(d.Measured) != 4 || d.NotMeasured == "" || len(d.NextSteps) != 4 {
		t.Errorf("guide fields incomplete: measured=%v notMeasured=%q next=%v", d.Measured, d.NotMeasured, d.NextSteps)
	}
	jsonBytes, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"kind":"changes"`, `"key":"cpu"`, `"delta":"+63 п.п."`, `"complete":true`, `"episode_id":`} {
		if !strings.Contains(string(jsonBytes), want) {
			t.Errorf("digest JSON missing %s: %s", want, jsonBytes)
		}
	}
}

func TestDigestStableIsNoChangesNotNoChangesNeeded(t *testing.T) {
	ep := flatEpisode()
	d := SummarizeDigest(ep)
	if d.Kind != DigestKindNoChanges {
		t.Fatalf("kind = %q, want %q", d.Kind, DigestKindNoChanges)
	}
	if d.Title != "Заметных изменений не обнаружено" {
		t.Errorf("title = %q", d.Title)
	}
	wantSummary := "Около вашей отметки измеренные показатели существенно не изменились. Причину замедления установить не удалось."
	if d.Summary != wantSummary {
		t.Errorf("summary = %q", d.Summary)
	}
	if len(d.Metrics) != 4 {
		t.Fatalf("metrics = %d, want 4", len(d.Metrics))
	}
	// Unchanged metrics are still present, with zero deltas and no missing flag.
	for _, m := range d.Metrics {
		if m.Missing {
			t.Errorf("metric %s unexpectedly missing", m.Key)
		}
		if m.Trend != "flat" {
			t.Errorf("metric %s trend = %q, want flat", m.Key, m.Trend)
		}
		if m.Change == "—" || m.Delta == "—" {
			t.Errorf("metric %s should still show values: %+v", m.Key, m)
		}
	}
	if d.Action != "Запишите ещё один эпизод непосредственно в момент замедления." {
		t.Errorf("action = %q", d.Action)
	}
	if strings.Contains(strings.ToLower(d.Title+d.Summary+d.Action), "ничего менять не нужно") {
		t.Error("digest must not say nothing needs changing")
	}
}

func TestDigestHighLoadIsSeparateFromNoChanges(t *testing.T) {
	d := SummarizeDigest(highLoadEpisode())
	if d.Kind != DigestKindHighLoad {
		t.Fatalf("kind = %q, want %q (high load must not be reported as no changes)", d.Kind, DigestKindHighLoad)
	}
	if d.Title != "Высокая нагрузка около отметки" {
		t.Errorf("title = %q", d.Title)
	}
	if strings.Contains(d.Summary, "существенно не изменились") || strings.Contains(d.Summary, "Причину замедления установить не удалось") {
		t.Errorf("high-load summary must not use the no-changes wording: %q", d.Summary)
	}
	if !strings.Contains(d.Summary, "пороги по уровню") {
		t.Errorf("high-load summary should explain level thresholds: %q", d.Summary)
	}
	// Flat values here, so all deltas are zero and metrics stay visible.
	cpu, _ := digestMetric(d, "cpu")
	if cpu.Before != "92%" || cpu.Around != "92%" || cpu.Delta != "0 п.п." || cpu.Trend != "flat" {
		t.Errorf("cpu high-load metric = %+v", cpu)
	}
	if d.Action == "" || !strings.Contains(d.Action, "Проверьте") {
		t.Errorf("high-load action = %q", d.Action)
	}
}

func TestDigestInsufficientCoverage(t *testing.T) {
	trigger := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	ep := Episode{SchemaVersion: 1, ID: "watch-short", TriggeredAt: trigger, IntervalSeconds: 1, Complete: false}
	for off := -3; off <= 3; off++ {
		ep.Samples = append(ep.Samples, Sample{Time: trigger.Add(time.Duration(off) * time.Second), CPUPercent: fp(95)})
	}
	d := SummarizeDigest(ep)
	if d.Kind != DigestKindInsufficientData {
		t.Fatalf("kind = %q, want %q", d.Kind, DigestKindInsufficientData)
	}
	if d.Title != "Недостаточно данных для сравнения" {
		t.Errorf("title = %q", d.Title)
	}
	if d.Complete {
		t.Error("complete must preserve episode.Complete=false")
	}
	if d.Comparable {
		t.Error("comparable must be false")
	}
	if !strings.Contains(d.Summary, "80%") {
		t.Errorf("summary should explain coverage: %q", d.Summary)
	}
	if len(d.Metrics) != 4 {
		t.Fatalf("metrics = %d, want 4 stable positions", len(d.Metrics))
	}
	for _, m := range d.Metrics {
		if m.Before != "—" || m.Around != "—" || m.After != "—" || m.MaxAround != "—" || m.Delta != "—" || m.Change != "—" || m.Trend != "missing" {
			t.Errorf("metric %s should be explicitly missing: %+v", m.Key, m)
		}
	}
	if strings.Contains(d.Action, "таблиц") || d.Action == "" {
		t.Errorf("insufficient action = %q", d.Action)
	}

	// An episode without any measurements is also insufficient, not "no changes".
	empty := SummarizeDigest(Episode{ID: "watch-empty", TriggeredAt: trigger, Complete: false})
	if empty.Kind != DigestKindInsufficientData {
		t.Errorf("empty episode kind = %q", empty.Kind)
	}
}

func TestDigestMissingMetricsStayExplicit(t *testing.T) {
	ep := comparisonEpisode()
	// Disk queue was never collected; disk latency is missing around the mark.
	for i := range ep.Samples {
		ep.Samples[i].DiskQueue = nil
	}
	d := SummarizeDigest(ep)
	if d.Kind != DigestKindChanges {
		t.Fatalf("kind = %q, want changes", d.Kind)
	}
	queue, _ := digestMetric(d, "disk_queue")
	if !queue.Missing || queue.Before != "—" || queue.Around != "—" || queue.After != "—" || queue.Delta != "—" || queue.Change != "—" {
		t.Errorf("missing queue = %+v", queue)
	}
	cpu, _ := digestMetric(d, "cpu")
	if cpu.Missing || cpu.Delta == "—" {
		t.Errorf("present cpu = %+v", cpu)
	}
	raw, _ := json.Marshal(d)
	if strings.Contains(string(raw), "NaN") || strings.Contains(string(raw), "+Inf") {
		t.Fatal("digest JSON contains NaN/Inf")
	}

	// A metric with no valid around samples must be "—", not zero.
	ep2 := comparisonEpisode()
	for i := range ep2.Samples {
		off := ep2.Samples[i].Time.Sub(ep2.TriggeredAt)
		if off >= -15*time.Second && off < 15*time.Second {
			ep2.Samples[i].DiskLatencyMs = nil
		}
	}
	d2 := SummarizeDigest(ep2)
	disk, _ := digestMetric(d2, "disk_latency")
	if !disk.Missing || disk.Around != "—" || disk.Delta != "—" {
		t.Errorf("disk latency without around samples = %+v", disk)
	}
	if disk.Before == "—" || disk.After == "—" {
		t.Errorf("existing before/after values should remain: %+v", disk)
	}
}

func TestDigestEnglishNoCyrillic(t *testing.T) {
	t.Setenv("DIAGNORIUM_LANG", "en")
	d := SummarizeDigest(DemoEpisode())
	if d.Kind != DigestKindChanges {
		t.Fatalf("kind = %q", d.Kind)
	}
	if d.Title != "Higher load around the mark: processor, disk" {
		// CPU + disk latency + disk queue collapse to two names.
		if d.Title != "Higher load around the mark: processor and disk" {
			t.Errorf("EN title = %q", d.Title)
		}
	}
	cpu, _ := digestMetric(d, "cpu")
	if cpu.Label != "Processor" || cpu.Change != "24% → 87%" || cpu.Delta != "+63 p.p." {
		t.Errorf("EN cpu = %+v", cpu)
	}
	disk, _ := digestMetric(d, "disk_latency")
	if disk.Label != "Disk latency" || disk.Change != "3 → 31 ms" || disk.Delta != "+28 ms" {
		t.Errorf("EN disk = %+v", disk)
	}
	queue, _ := digestMetric(d, "disk_queue")
	if queue.Label != "Disk queue" || queue.Change != "0.2 → 1.6" || queue.Delta != "+1.4" {
		t.Errorf("EN queue = %+v", queue)
	}
	raw, _ := json.Marshal(d)
	assertWatchNoCyrillic(t, "EN digest", string(raw))

	flat := SummarizeDigest(flatEpisode())
	if flat.Title != "No notable changes found" {
		t.Errorf("EN flat title = %q", flat.Title)
	}
	if strings.Contains(strings.ToLower(flat.Summary+flat.Action), "no changes needed") {
		t.Error("EN digest must not say no changes needed")
	}
	fraw, _ := json.Marshal(flat)
	assertWatchNoCyrillic(t, "EN flat digest", string(fraw))

	high := SummarizeDigest(highLoadEpisode())
	if high.Title != "High load around the mark" || high.Kind != DigestKindHighLoad {
		t.Errorf("EN high load = %q / %q", high.Kind, high.Title)
	}
	hraw, _ := json.Marshal(high)
	assertWatchNoCyrillic(t, "EN high-load digest", string(hraw))

	short := Episode{ID: "watch-short", TriggeredAt: time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC), IntervalSeconds: 1}
	short.Samples = []Sample{{Time: short.TriggeredAt, CPUPercent: fp(95)}}
	ins := SummarizeDigest(short)
	if ins.Title != "Not enough data to compare" {
		t.Errorf("EN insufficient title = %q", ins.Title)
	}
	iraw, _ := json.Marshal(ins)
	assertWatchNoCyrillic(t, "EN insufficient digest", string(iraw))
}

func TestLatestAndLoadEpisode(t *testing.T) {
	dir := t.TempDir()
	older := comparisonEpisode()
	older.ID = "watch-20261225-100000-aaaaaa"
	older.TriggeredAt = time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	newer := DemoEpisode()
	newer.ID = "watch-20261228-120000-bbbbbb"
	if _, _, err := SaveEpisode(dir, older); err != nil {
		t.Fatal(err)
	}
	if _, _, err := SaveEpisode(dir, newer); err != nil {
		t.Fatal(err)
	}
	// Make the newer file's mtime strictly later for deterministic selection.
	later := time.Now().Add(2 * time.Second)
	_ = os.Chtimes(dir+"/"+newer.ID+".json", later, later)

	got, path, err := LatestEpisode(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != newer.ID || !strings.HasSuffix(path, newer.ID+".json") {
		t.Fatalf("latest = %q (%s), want %q", got.ID, path, newer.ID)
	}
	d := SummarizeDigest(got)
	if d.EpisodeID != newer.ID || d.Kind != DigestKindChanges {
		t.Errorf("latest digest = %+v", d)
	}

	loaded, lpath, err := LoadEpisode(dir, older.ID)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.ID != older.ID || loaded.TriggeredAt != older.TriggeredAt || !strings.HasSuffix(lpath, older.ID+".json") {
		t.Errorf("LoadEpisode = %+v (%s)", loaded, lpath)
	}
	if _, _, err := LoadEpisode(dir, "../secret"); err == nil {
		t.Error("LoadEpisode must reject path traversal ids")
	}

	// A broken newest JSON is skipped, and the valid older episode is returned.
	brokenID := "watch-20261229-000000-cccccc"
	if err := os.WriteFile(dir+"/"+brokenID+".json", []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(10 * time.Second)
	_ = os.Chtimes(dir+"/"+brokenID+".json", future, future)
	got2, _, err := LatestEpisode(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got2.ID != newer.ID {
		t.Errorf("broken newest file hid a valid episode: got %q", got2.ID)
	}

	emptyDir := t.TempDir()
	if _, _, err := LatestEpisode(emptyDir); err == nil {
		t.Error("LatestEpisode on an empty dir should return an error")
	}
}

func TestDemoEpisodeValuesAreDeterministic(t *testing.T) {
	a, b := DemoEpisode(), DemoEpisode()
	if a.ID != b.ID || len(a.Samples) != len(b.Samples) || !a.TriggeredAt.Equal(b.TriggeredAt) {
		t.Fatal("DemoEpisode must be deterministic")
	}
	if a.ID != "watch-20261228-120000-a1b2c3" || !strings.HasPrefix(a.ID, "watch-") {
		t.Errorf("demo ID format changed: %q", a.ID)
	}
	cmp := SummarizeEpisode(a)
	if !cmp.Comparable {
		t.Fatalf("demo episode should be comparable: %s", cmp.Reason)
	}
	byKey := map[string]MetricComparison{}
	for _, m := range cmp.Metrics {
		byKey[m.Key] = m
	}
	checks := []struct {
		key                         string
		earlier, around, after, max float64
	}{
		{"cpu", 24, 87, 31, 94},
		{"disk_latency", 3, 31, 4, 48},
		{"memory_load", 62, 64, 63, 65},
		{"disk_queue", 0.2, 1.6, 0.3, 2.2},
		{"pages", 12, 80, 18, 120},
	}
	for _, c := range checks {
		m := byKey[c.key]
		close := func(a, b float64) bool { return math.Abs(a-b) < 1e-9 }
		if !close(m.Earlier.Mean, c.earlier) || !close(m.Around.Mean, c.around) || !close(m.Later.Mean, c.after) || !close(m.Around.Max, c.max) {
			t.Errorf("%s demo windows = %v/%v/%v max %v, want %v/%v/%v max %v", c.key, m.Earlier.Mean, m.Around.Mean, m.Later.Mean, m.Around.Max, c.earlier, c.around, c.after, c.max)
		}
	}
	procs := aggregateTopProcesses(a)
	if len(procs) < 3 || procs[0].Name != "example-app.exe" {
		t.Fatalf("demo top processes = %+v", procs)
	}
	if avg := procs[0].Sum / float64(len(a.Samples)); fmtNum(avg, 1) != "42,4" {
		t.Errorf("example-app.exe average = %s, want 42,4", fmtNum(avg, 1))
	}
	// Other processes must stay below the top-process threshold and not add a
	// finding; the demo is documented as CPU + disk growth.
	d := SummarizeDigest(a)
	if d.Kind != DigestKindChanges || d.Title != "Выросла нагрузка на процессор и диск" {
		t.Errorf("demo digest = %q: %q", d.Kind, d.Title)
	}
}

func TestRenderDemoHTMLMarksDemoData(t *testing.T) {
	ep := DemoEpisode()
	out, err := RenderDemoHTML(ep)
	if err != nil {
		t.Fatal(err)
	}
	h := string(out)
	for _, want := range []string{
		"ДЕМО-ДАННЫЕ", "Это вымышленный пример", "имена процессов вымышлены", "пример, а не данные с вашего компьютера",
		"До отметки", "Около отметки", "После", "24%", "87%", "31%", "3 → 31 мс",
		"0,2 → 1,6", "Выросла нагрузка на процессор и диск", "example-app.exe",
		"Загрузка процессора", "Занятая физическая память", "Commit", "Обмен страниц", "Задержка диска", "Очередь диска",
		"spark-mark", "spark-line", "шкала 0–100%", "шкала 0–50 мс", "шкала 0–120 стр/с",
		"максимум 94%", "максимум 48 мс", "максимум 120 стр/с",
		"Что измерено", "Не измерялись", "Если торможение повторится",
	} {
		if !strings.Contains(h, want) {
			t.Errorf("demo report missing %q", want)
		}
	}
	// html/template escapes "+" in text as &#43;; the browser renders "+63 п.п.".
	for _, want := range []string{"63 п.п.", "28 мс", "1,4"} {
		if !strings.Contains(h, "+"+want) && !strings.Contains(h, "&#43;"+want) {
			t.Errorf("demo report missing signed delta %q", "+"+want)
		}
	}
	if strings.Contains(h, "Ничего менять не нужно") {
		t.Error("demo report still contains the retired no-changes-needed phrase")
	}
	if strings.Contains(h, "NaN") || strings.Contains(h, "+Inf") {
		t.Error("demo report contains NaN/Inf")
	}

	t.Setenv("DIAGNORIUM_LANG", "en")
	enOut, err := RenderDemoHTML(ep)
	if err != nil {
		t.Fatal(err)
	}
	eh := string(enOut)
	for _, want := range []string{
		"DEMO DATA", "process names are fictional", "Capture a slowdown",
		"Before the mark", "Around the mark", "After", "24%", "87%", "31%", "3 → 31 ms",
		"0.2 → 1.6", "Higher load around the mark: processor and disk",
		"What was measured", "What was not measured", "If the slowdown happens again",
	} {
		if !strings.Contains(eh, want) {
			t.Errorf("EN demo report missing %q", want)
		}
	}
	for _, want := range []string{"63 p.p.", "28 ms", "1.4"} {
		if !strings.Contains(eh, "+"+want) && !strings.Contains(eh, "&#43;"+want) {
			t.Errorf("EN demo report missing signed delta %q", "+"+want)
		}
	}
	if strings.Contains(eh, "No changes needed") {
		t.Error("EN demo report still contains the retired no-changes-needed phrase")
	}
	assertWatchNoCyrillic(t, "EN demo report", eh)
}

func TestSparklineGapsNotConnected(t *testing.T) {
	ep := comparisonEpisode()
	// Remove CPU around the mark so the CPU sparkline must have at least two
	// separate path runs instead of one line through the gap.
	for i := range ep.Samples {
		off := ep.Samples[i].Time.Sub(ep.TriggeredAt)
		if off >= -10*time.Second && off <= 10*time.Second {
			ep.Samples[i].CPUPercent = nil
		}
	}
	sparks := buildSparklines(ep)
	var cpu, mem sparkView
	for _, s := range sparks {
		if s.Key == "cpu" {
			cpu = s
		}
		if s.Key == "memory_load" {
			mem = s
		}
	}
	if !cpu.HasData {
		t.Fatal("cpu sparkline should still have data before/after the gap")
	}
	if len(cpu.Paths) < 2 {
		t.Fatalf("CPU gap must break the line: paths=%v", cpu.Paths)
	}
	if !strings.Contains(cpu.GapsText, "5") {
		t.Errorf("CPU gap count = %q, want 5 missing samples", cpu.GapsText)
	}
	// No path may jump across the gap: each run must stay on its side.
	for _, p := range cpu.Paths {
		if strings.Contains(p, "M ") && strings.Count(p, "M ") > 1 {
			t.Errorf("path contains multiple subpaths: %s", p)
		}
	}
	if len(mem.Paths) != 1 {
		t.Errorf("memory with no gaps should be one uninterrupted path, got %v", mem.Paths)
	}
	// Missing metric entirely renders the explicit empty state, not a fake line.
	for i := range ep.Samples {
		ep.Samples[i].DiskQueue = nil
	}
	sparks = buildSparklines(ep)
	for _, s := range sparks {
		if s.Key == "disk_queue" && s.HasData {
			t.Error("disk queue without values must not draw a sparkline")
		}
	}
}

func TestReportNoChangesBlockAndHighLoad(t *testing.T) {
	out, err := RenderHTML(flatEpisode())
	if err != nil {
		t.Fatal(err)
	}
	h := string(out)
	for _, want := range []string{
		"Заметных изменений не обнаружено",
		"Около вашей отметки измеренные показатели существенно не изменились. Причину замедления установить не удалось.",
		"Что измерено", "Не измерялись", "Что проверить дальше",
		"Запишите ещё один эпизод непосредственно в момент замедления.",
		"Если торможение постоянное — выполните проверку компьютера.",
		"Если медленно работают сайты — проверьте интернет.",
		"Если зависает конкретная программа — обратите внимание на неё в следующем эпизоде.",
		"GPU, FPS, температура, сеть и дисковая активность отдельных процессов.",
	} {
		if !strings.Contains(h, want) {
			t.Errorf("flat report missing %q", want)
		}
	}
	if strings.Contains(h, "Ничего менять не нужно") || strings.Contains(h, "No changes needed") {
		t.Error("flat report still contains the retired no-changes-needed phrase")
	}
	if strings.Contains(h, "Как проверить результат") {
		t.Error("flat report must not show a finding's how-to-check block")
	}

	highOut, err := RenderHTML(highLoadEpisode())
	if err != nil {
		t.Fatal(err)
	}
	hh := string(highOut)
	if !strings.Contains(hh, "Высокая нагрузка около отметки") {
		t.Error("high-load report missing its own heading")
	}
	if strings.Contains(hh, "Заметных изменений не обнаружено") {
		t.Error("high-load report must not be presented as no notable changes")
	}
	if !strings.Contains(hh, "Пороги — эвристики") {
		t.Error("high-load report should state thresholds are heuristics")
	}
}
