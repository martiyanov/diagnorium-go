package thermal

import (
	"strings"
	"testing"
)

const hwinfoFixture = `Date,Time,"CPU Package [°C]","CPU Core #1 [°C]","CPU Total Usage [%]","Core #1 Clock [MHz]","CPU Package Power [W]"
24.12.2026,20:00:00,45.0,44.0,3.0,3400,45.0
24.12.2026,20:00:01,45.2,44.2,4.0,3400,46.0
24.12.2026,20:00:02,45.3,44.1,3.0,3400,45.0
24.12.2026,20:00:03,45.1,44.0,3.0,3400,45.0
24.12.2026,20:00:04,45.0,44.0,3.0,3400,45.0
24.12.2026,20:00:05,45.0,44.0,3.0,3400,45.0
24.12.2026,20:00:06,92.0,91.0,100.0,3400,65.0
24.12.2026,20:00:07,96.0,95.0,100.0,3400,65.0
24.12.2026,20:00:08,97.0,96.0,100.0,2500,48.0
24.12.2026,20:00:09,97.0,96.0,100.0,2500,48.0
24.12.2026,20:00:10,97.0,96.0,100.0,2500,48.0
24.12.2026,20:00:11,97.0,96.0,100.0,2500,48.0
24.12.2026,20:00:12,97.0,96.0,100.0,2500,48.0
24.12.2026,20:00:13,97.0,96.0,100.0,2500,48.0
24.12.2026,20:00:14,97.0,96.0,100.0,2500,48.0
24.12.2026,20:00:15,97.0,96.0,100.0,2500,48.0
24.12.2026,20:00:16,60.0,59.0,5.0,3400,46.0
24.12.2026,20:00:17,55.0,54.0,4.0,3400,45.0
24.12.2026,20:00:18,52.0,51.0,3.0,3400,45.0
`

func TestParseHWiNFOAndAnalyze(t *testing.T) {
	p, err := ParseHWiNFO([]byte(hwinfoFixture), "cpu", 100)
	if err != nil {
		t.Fatal(err)
	}
	if p.Kind != "cpu" || p.Mock || p.LimitC != 100 || len(p.Samples) != 19 {
		t.Fatalf("unexpected profile: kind=%s mock=%v limit=%v samples=%d", p.Kind, p.Mock, p.LimitC, len(p.Samples))
	}
	if p.Samples[0].Phase != "idle" || p.Samples[6].Phase != "load" || p.Samples[16].Phase != "cooldown" {
		t.Fatalf("phase inference wrong: %+v %+v %+v", p.Samples[0].Phase, p.Samples[6].Phase, p.Samples[16].Phase)
	}
	if p.Samples[8].FreqMHz == nil || *p.Samples[8].FreqMHz != 2500 {
		t.Fatalf("frequency not parsed: %+v", p.Samples[8])
	}
	a := Analyze(p)
	if a.Verdict != Overheat || !a.ThrottleDetected {
		t.Fatalf("want overheat with throttle, got %+v", a)
	}
}

func TestParseHWiNFOGPUAndErrors(t *testing.T) {
	csv := "Date;Time;GPU Temperature [°C];GPU Core Load [%];GPU Clock [MHz];GPU Hotspot Temperature [°C]\n" +
		"24.12.2026;20:00:00;40,0;5;1800;50,0\n" +
		"24.12.2026;20:00:01;40,1;5;1800;50,1\n" +
		"24.12.2026;20:00:02;40,2;5;1800;50,2\n" +
		"24.12.2026;20:00:03;40,3;5;1800;50,3\n" +
		"24.12.2026;20:00:04;40,4;5;1800;50,4\n" +
		"24.12.2026;20:00:05;40,5;5;1800;50,5\n" +
		"24.12.2026;20:00:06;70,0;100;1800;82,0\n" +
		"24.12.2026;20:00:07;72,0;100;1800;84,0\n" +
		"24.12.2026;20:00:08;73,0;100;1800;85,0\n" +
		"24.12.2026;20:00:09;73,5;100;1800;85,5\n" +
		"24.12.2026;20:00:10;73,5;100;1800;85,5\n" +
		"24.12.2026;20:00:11;73,5;100;1800;85,5\n" +
		"24.12.2026;20:00:12;73,5;100;1800;85,5\n" +
		"24.12.2026;20:00:13;73,5;100;1800;85,5\n" +
		"24.12.2026;20:00:14;73,5;100;1800;85,5\n" +
		"24.12.2026;20:00:15;73,5;100;1800;85,5\n" +
		"24.12.2026;20:00:16;60,0;5;1800;70,0\n"
	p, err := ParseHWiNFO([]byte(csv), "gpu", 95)
	if err != nil {
		t.Fatal(err)
	}
	if p.Kind != "gpu" || len(p.Samples) != 17 || p.Samples[6].HotspotC == nil || *p.Samples[6].HotspotC != 82 {
		var hot any
		if p.Samples[6].HotspotC != nil {
			hot = *p.Samples[6].HotspotC
		}
		t.Fatalf("unexpected GPU profile: kind=%s n=%d hotspot=%v", p.Kind, len(p.Samples), hot)
	}
	if a := Analyze(p); a.Verdict != OK {
		t.Fatalf("good GPU profile should be ok, got %+v", a)
	}
	for _, bad := range []string{"", "a,b\n1,2\n", "Date,Time,Foo [°C]\n1,2,3\n3,4,5\n"} {
		if _, err := ParseHWiNFO([]byte(bad), "cpu", 100); err == nil {
			t.Errorf("expected error for %q", bad)
		}
	}
}

func TestMockProfilesAreMarkedMock(t *testing.T) {
	for name, p := range NamedMocks() {
		if !p.Mock || !strings.HasPrefix(p.ID, "cpu-") && !strings.HasPrefix(p.ID, "gpu-") {
			t.Errorf("%s: mock profile not marked or id unexpected: %q", name, p.ID)
		}
	}
}
