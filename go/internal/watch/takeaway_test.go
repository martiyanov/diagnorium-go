package watch

import (
	"strings"
	"testing"
)

func TestReportHasTakeawayForFindings(t *testing.T) {
	ep := comparisonEpisode()
	for i := range ep.Samples {
		ep.Samples[i].TopCPU = []ProcessSample{{Name: "chrome.exe", CPUPercent: 40}}
	}
	out, err := RenderHTML(ep)
	if err != nil {
		t.Fatal(err)
	}
	h := string(out)
	if !strings.Contains(h, "Главное:") {
		t.Fatal("missing top takeaway")
	}
	if !strings.Contains(h, "Начните с") {
		t.Fatal("takeaway should name the first observation")
	}
	if !strings.Contains(h, "проверк") {
		t.Fatal("takeaway should point to the action/verification structure")
	}
}

func TestReportTakeawayNoChanges(t *testing.T) {
	ep := comparisonEpisode()
	for i := range ep.Samples {
		ep.Samples[i].CPUPercent = fp(20)
		ep.Samples[i].MemoryLoadPercent = fp(50)
		ep.Samples[i].CommitPercent = fp(30)
		ep.Samples[i].DiskLatencyMs = fp(2)
		ep.Samples[i].DiskQueue = fp(0.1)
		ep.Samples[i].PagesInputPerSec = fp(100)
	}
	out, err := RenderHTML(ep)
	if err != nil {
		t.Fatal(err)
	}
	h := string(out)
	if !strings.Contains(h, "Главное:") {
		t.Fatal("calm report must still have a takeaway")
	}
	if !strings.Contains(h, "Заметных изменений не обнаружено") && !strings.Contains(h, "существенно не изменились") {
		t.Fatalf("calm takeaway should be honest")
	}
}
