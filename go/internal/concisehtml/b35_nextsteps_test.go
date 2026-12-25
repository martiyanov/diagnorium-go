package concisehtml

import (
	"strings"
	"testing"
)

func TestNextStepsNoProblems(t *testing.T) {
	steps := NextStepsFor(baseReport())
	found := false
	for _, s := range steps {
		if strings.Contains(s.Title, "Ничего менять не нужно") {
			found = true
		}
	}
	if !found {
		t.Fatal("calm report must say no changes are needed")
	}
}

func TestNextStepsMemoryIsMeasured(t *testing.T) {
	r := baseReport()
	load := 90.0
	r.Memory.LoadPercent = &load
	steps := NextStepsFor(r)
	found := false
	for _, s := range steps {
		if strings.Contains(s.Title, "Освободите оперативную память") {
			found = true
			if s.How == "" {
				t.Fatal("action must say how to verify the result")
			}
			if !strings.Contains(s.Text, "бесплатно") {
				t.Fatal("free action must be labelled as free")
			}
		}
	}
	if !found {
		t.Fatal("high memory load must produce a free-memory action")
	}
}

func TestNextStepsEnglish(t *testing.T) {
	t.Setenv("DIAGNORIUM_LANG", "en")
	r := baseReport()
	load := 90.0
	r.Memory.LoadPercent = &load
	steps := NextStepsFor(r)
	if len(steps) == 0 {
		t.Fatal("expected steps")
	}
	for _, s := range steps {
		all := s.Title + s.Text + s.How
		if strings.ContainsAny(all, "абвгдеёжзийклмнопрстуфхцчшщъыьэюяАБВГДЕЁЖЗИЙКЛМНОПРСТУФХЦЧШЩЪЫЬЭЮЯ") {
			t.Fatalf("English next step contains Cyrillic: %q", all)
		}
	}
	if !strings.Contains(steps[0].Title, "Free up memory") {
		t.Fatalf("unexpected first step: %+v", steps[0])
	}
}

func TestNextStepsLowDiskAndStartup(t *testing.T) {
	r := baseReport()
	freePct, freeGB := 4.0, 3.0
	r.Volumes[0].FreePercent, r.Volumes[0].FreeGB = &freePct, &freeGB
	r.Startup.Count = 14
	steps := NextStepsFor(r)
	want := map[string]bool{"Освободите место на системном диске": false, "Проверьте автозагрузку": false}
	for _, s := range steps {
		if _, ok := want[s.Title]; ok {
			want[s.Title] = true
		}
	}
	for k, ok := range want {
		if !ok {
			t.Errorf("missing next step %q", k)
		}
	}
	for _, s := range steps {
		if s.Title == "Ничего менять не нужно" {
			t.Error("must not say no changes when measured problems exist")
		}
	}
}

func TestNextStepsCPU(t *testing.T) {
	r := baseReport()
	load := 95.0
	r.CPU.LoadPercent = &load
	steps := NextStepsFor(r)
	for _, s := range steps {
		if s.Title == "Проверьте, что нагружает процессор" {
			return
		}
	}
	t.Fatal("high CPU load must produce a next step")
}
