package wincollect

import "testing"

func TestTopProcessCPUAggregatesByNameAndNormalizes(t *testing.T) {
	before := []processCPUSample{
		{PID: 1, Name: "chrome.exe", CPUSeconds: 10},
		{PID: 2, Name: "chrome.exe", CPUSeconds: 5},
		{PID: 3, Name: "notepad.exe", CPUSeconds: 1},
	}
	after := []processCPUSample{
		{PID: 1, Name: "chrome.exe", CPUSeconds: 14},   // +4s
		{PID: 2, Name: "chrome.exe", CPUSeconds: 7},    // +2s
		{PID: 3, Name: "notepad.exe", CPUSeconds: 1.5}, // +0.5s
		{PID: 4, Name: "started-later.exe", CPUSeconds: 50},
	}
	got := topProcessCPU(before, after, 10, 4, 5)
	if len(got) != 2 {
		t.Fatalf("want 2 process groups, got %d: %+v", len(got), got)
	}
	if got[0].Name != "chrome.exe" || got[0].PID != 1 {
		t.Fatalf("first group = %+v", got[0])
	}
	if got[0].CPUPercentRaw == nil || *got[0].CPUPercentRaw != 60 {
		t.Fatalf("chrome raw = %v, want 60", got[0].CPUPercentRaw)
	}
	if got[0].CPUPercentNormalized == nil || *got[0].CPUPercentNormalized != 15 {
		t.Fatalf("chrome normalized = %v, want 15", got[0].CPUPercentNormalized)
	}
	if got[1].Name != "notepad.exe" || *got[1].CPUPercentRaw != 5 {
		t.Fatalf("second group = %+v", got[1])
	}
}

func TestTopProcessCPULimitAndEmpty(t *testing.T) {
	if got := topProcessCPU(nil, nil, 15, 4, 5); len(got) != 0 {
		t.Fatalf("empty snapshots produced %+v", got)
	}
	before := []processCPUSample{{PID: 1, Name: "a.exe", CPUSeconds: 0}, {PID: 2, Name: "b.exe", CPUSeconds: 0}, {PID: 3, Name: "c.exe", CPUSeconds: 0}}
	after := []processCPUSample{{PID: 1, Name: "a.exe", CPUSeconds: 3}, {PID: 2, Name: "b.exe", CPUSeconds: 2}, {PID: 3, Name: "c.exe", CPUSeconds: 1}}
	got := topProcessCPU(before, after, 15, 2, 2)
	if len(got) != 2 || got[0].Name != "a.exe" || got[1].Name != "b.exe" {
		t.Fatalf("limit/sort wrong: %+v", got)
	}
}
