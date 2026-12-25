package concisehtml

import (
	"strings"
	"testing"
)

func TestB35WearAndTemperatureWording(t *testing.T) {
	r := baseReport()
	wear := 90.0
	r.Disks[0].Wear = &wear
	r.Disks[0].SmartCountersAvailable = true
	r.Thermal.ACPI = []float64{62.5}
	out, err := Generate(r)
	if err != nil {
		t.Fatal(err)
	}
	h := strings.ToLower(string(out))
	for _, bad := range []string{"замените термопасту", "купите новый диск", "диск неисправен", "заражено"} {
		if strings.Contains(h, bad) {
			t.Errorf("categorical wording %q in report", bad)
		}
	}
	for _, s := range NextStepsFor(r) {
		if strings.Contains(s.Title, "Сохраните важные файлы") {
			if !strings.Contains(s.Text, "не повод покупать") {
				t.Errorf("wear step must explicitly reject purchase without checking: %q", s.Text)
			}
			return
		}
	}
	t.Fatal("high wear step missing")
}
