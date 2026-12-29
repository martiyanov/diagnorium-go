package concisehtml

import (
	"strings"
	"testing"
)

// B123: every Quick Scan tile that can carry a finding gets a linkable
// summary item and, when there is an action, a next step with the same area.
func TestB123SummaryAndNextStepsExposeTileAreas(t *testing.T) {
	r := baseReport()
	mem, cpu := 92.0, 95.0
	r.Memory.LoadPercent = &mem
	r.CPU.LoadPercent = &cpu
	r.Startup.Count = 14
	r.Events.Bugchecks = []map[string]any{{"code": "0x9F"}}

	var summaryAreas, stepAreas = map[string]bool{}, map[string]bool{}
	for _, it := range SummaryFor(r) {
		if it.Area != "" {
			summaryAreas[it.Area] = true
		}
	}
	for _, st := range NextStepsFor(r) {
		if st.Area != "" {
			stepAreas[st.Area] = true
		}
		if st.Title == "" || st.Text == "" {
			t.Errorf("next step must carry title and text: %+v", st)
		}
		if st.Area != "" && st.How == "" {
			t.Errorf("tile-linked next step must say how to verify: %+v", st)
		}
	}
	for _, area := range []string{"cpu", "memory", "stability"} {
		if !summaryAreas[area] {
			t.Errorf("summary is missing area %q; got %v", area, summaryAreas)
		}
	}
	for _, area := range []string{"cpu", "memory", "startup", "stability"} {
		if !stepAreas[area] {
			t.Errorf("next steps are missing area %q; got %v", area, stepAreas)
		}
	}
	if got := tileAreaFor("startup"); got != "startup" {
		t.Errorf("startup must map to its tile, got %q", got)
	}
}

// The event-log step must be honest, actionable and localized both ways.
func TestB123EventLogNextStep(t *testing.T) {
	r := baseReport()
	r.Events.Bugchecks = []map[string]any{{"code": "0x9F"}}
	found := false
	for _, st := range NextStepsFor(r) {
		if st.Area == "stability" {
			found = true
			if !strings.Contains(st.Title, "журнале Windows") {
				t.Errorf("unexpected event-log step title: %q", st.Title)
			}
			if !strings.Contains(st.Text, "обновления") || st.How == "" {
				t.Errorf("event-log step must say what to do and how to verify: %+v", st)
			}
			for _, bad := range []string{"виновник", "приговор", "ускорит", "вылечит"} {
				if strings.Contains(st.Title+st.Text+st.How, bad) {
					t.Errorf("event-log step uses forbidden wording %q", bad)
				}
			}
		}
	}
	if !found {
		t.Fatal("bugchecks must produce a stability next step")
	}
	// The same trigger must also mark the summary item so the tile can show it.
	var summaryHasStability bool
	for _, it := range SummaryFor(r) {
		if it.Area == "stability" {
			summaryHasStability = true
		}
	}
	if !summaryHasStability {
		t.Fatal("bugchecks must produce a stability summary area")
	}

	t.Setenv("DIAGNORIUM_LANG", "en")
	found = false
	for _, st := range NextStepsFor(r) {
		if st.Area == "stability" {
			found = true
			if containsCyrillic(st.Title + st.Text + st.How) {
				t.Errorf("English event-log step contains Cyrillic: %+v", st)
			}
		}
	}
	if !found {
		t.Fatal("English bugchecks must produce a stability next step")
	}
}

// Findings without a matching tile must not be attached to a number.
func TestB123PagefileAndGPUHaveNoTileArea(t *testing.T) {
	if got := tileAreaFor("pagefile"); got != "" {
		t.Errorf("pagefile must not map to a tile, got %q", got)
	}
	if got := tileAreaFor("gpu"); got != "" {
		t.Errorf("gpu must not map to a tile, got %q", got)
	}
	if got := tileAreaFor("bios"); got != "" {
		t.Errorf("bios must not map to a tile, got %q", got)
	}
	if got := tileAreaFor("events"); got != "stability" {
		t.Errorf("events must map to stability, got %q", got)
	}
}

func containsCyrillic(s string) bool {
	for _, r := range s {
		if (r >= 'а' && r <= 'я') || (r >= 'А' && r <= 'Я') || r == 'ё' || r == 'Ё' {
			return true
		}
	}
	return false
}
