package thermal

import (
	"strings"
	"testing"
)

// B35 final audit: a thermal profile is not a diagnosis and must not order a
// repair (thermal paste, cooler purchase) from a single measurement.
func TestB35ThermalTextIsNotCategorical(t *testing.T) {
	for _, name := range []string{"ok", "watch", "overheat"} {
		p, ok := NamedMocks()[name]
		if !ok {
			continue
		}
		a := Analyze(p)
		text := strings.ToLower(a.Headline + " " + a.Reason + " " + strings.Join(a.Caveats, " "))
		for _, bad := range []string{"замените термопасту", "нужно заменить термопасту", "купите кулер", "точно перегревается", "диагноз: термопаста"} {
			if strings.Contains(text, bad) {
				t.Errorf("%s: categorical wording %q in %q", name, bad, text)
			}
		}
	}
	p, _ := NamedMocks()["overheat"]
	a := Analyze(p)
	joined := strings.Join(a.Caveats, " ")
	if !strings.Contains(joined, "не диагноз") {
		t.Errorf("overheat must carry non-diagnosis caveat: %q", joined)
	}
}
