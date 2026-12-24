package thermal

import (
	"strings"
	"testing"
)

func TestMockScenarioMatrix(t *testing.T) {
	cases := []struct {
		name     string
		profile  Profile
		want     Verdict
		throttle bool
	}{
		{"cpu good paste", goodCPUProfile(), OK, false},
		{"cpu dried paste or bad mount", driedPasteCPUProfile(), Overheat, true},
		{"cpu loose cooler", looseMountCPUProfile(), Overheat, true},
		{"cpu dust or weak fan", dustyCoolerCPUProfile(), Watch, false},
		{"cpu fan failure", fanFailureCPUProfile(), Overheat, true},
		{"gpu good paste", goodGPUProfile(), OK, false},
		{"gpu dust or weak fan", dustyCoolerGPUProfile(), Watch, false},
		{"gpu dried paste or bad mount", driedPasteGPUProfile(), Overheat, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := Analyze(tc.profile)
			if a.Verdict != tc.want {
				t.Fatalf("verdict = %s, want %s; analysis=%+v", a.Verdict, tc.want, a)
			}
			if a.ThrottleDetected != tc.throttle {
				t.Fatalf("throttle = %v, want %v", a.ThrottleDetected, tc.throttle)
			}
			if a.PeakC <= a.IdleC || a.DeltaC <= 0 {
				t.Fatalf("temperature metrics not filled: %+v", a)
			}
		})
	}
}

func TestMockScenariosCaveatNeverDiagnosesPaste(t *testing.T) {
	for _, p := range []Profile{driedPasteCPUProfile(), dustyCoolerGPUProfile(), fanFailureCPUProfile()} {
		a := Analyze(p)
		if len(a.Caveats) == 0 {
			t.Fatalf("%s: caveats missing", p.ID)
		}
		joined := strings.Join(a.Caveats, " ")
		if !strings.Contains(joined, "термопаст") || !strings.Contains(joined, "не диагноз") {
			t.Fatalf("%s: caveat must limit the claim: %q", p.ID, joined)
		}
	}
}

func TestNoisyAndMissingSensors(t *testing.T) {
	if a := Analyze(noisySensorProfile()); a.Verdict != Insufficient || !a.SensorSuspect {
		t.Fatalf("noisy sensor must be insufficient/suspect, got %+v", a)
	}
	if a := Analyze(missingSensorProfile()); a.Verdict != Insufficient {
		t.Fatalf("missing sensor must be insufficient, got %+v", a)
	}
}

func TestUnknownLimitDoesNotClaimOK(t *testing.T) {
	p := goodCPUProfile()
	p.LimitC = 0
	a := Analyze(p)
	if a.Verdict == OK {
		t.Fatalf("unknown temperature limit must not produce a clean OK: %+v", a)
	}
}
