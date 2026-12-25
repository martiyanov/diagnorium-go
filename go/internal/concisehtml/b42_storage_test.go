package concisehtml

import (
	"strings"
	"testing"
)

func TestB42HighWearFindingAndNextStep(t *testing.T) {
	r := baseReport()
	wear := 85.0
	r.Disks[0].Wear = &wear
	r.Disks[0].SmartCountersAvailable = true
	out, err := Generate(r)
	if err != nil {
		t.Fatal(err)
	}
	h := string(out)
	if !strings.Contains(h, "Износ накопителя высокий") {
		t.Error("high wear finding missing")
	}
	steps := NextStepsFor(r)
	found := false
	for _, s := range steps {
		if strings.Contains(s.Title, "Сохраните важные файлы") {
			found = true
		}
	}
	if !found {
		t.Error("high wear must produce a backup/check next step")
	}
	if strings.Contains(h, "Windows не сообщил счётчики самодиагностики") {
		t.Error("counters available must not be reported as unavailable")
	}
}

func TestB42NoWearNoFinding(t *testing.T) {
	r := baseReport()
	out, _ := Generate(r)
	if strings.Contains(string(out), "Износ накопителя высокий") {
		t.Error("no wear must not produce a high-wear finding")
	}
}

func TestB42UncorrectedErrorNextStep(t *testing.T) {
	r := baseReport()
	e := 2.0
	r.Disks[0].ReadErrorsUncorrected = &e
	found := false
	for _, s := range NextStepsFor(r) {
		if strings.Contains(s.Title, "Сохраните важные файлы") {
			found = true
		}
	}
	if !found {
		t.Error("uncorrected errors must produce a backup/check next step")
	}
}
