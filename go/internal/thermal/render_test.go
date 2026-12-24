package thermal

import (
	"strings"
	"testing"
)

func TestRenderHTMLContainsGraphAndMockBadge(t *testing.T) {
	p := driedPasteCPUProfile()
	h := string(RenderHTML(p, Analyze(p)))
	for _, want := range []string{"MOCK-данные", "<svg", "<polyline", "Температура", "Загрузка", "Есть признаки перегрева", "не диагноз"} {
		if !strings.Contains(h, want) {
			t.Errorf("rendered thermal report missing %q", want)
		}
	}
}

func TestRenderHTMLNoSensor(t *testing.T) {
	p := missingSensorProfile()
	h := string(RenderHTML(p, Analyze(p)))
	if !strings.Contains(h, "Данных о температуре недостаточно") {
		t.Errorf("missing insufficient headline: %s", h)
	}
}
