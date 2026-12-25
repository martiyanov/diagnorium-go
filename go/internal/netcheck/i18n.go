package netcheck

import (
	"fmt"
	"strings"

	"github.com/martiyanov/diagnorium-go/internal/applang"
)

// tr picks the Russian or English variant of an interface string. The language
// is fixed when the report is generated, so saved reports are never rewritten.
func tr(ru, en string) string {
	if applang.IsEN() {
		return en
	}
	return ru
}

// trf is tr for format strings with arguments.
func trf(ru, en string, args ...any) string {
	if applang.IsEN() {
		return fmt.Sprintf(en, args...)
	}
	return fmt.Sprintf(ru, args...)
}

// skipReasonText turns an internal skip key into visible text.
func skipReasonText(reason string) string {
	switch reason {
	case "сетевой адаптер не подключён":
		return tr("сетевой адаптер не подключён", "network adapter is not connected")
	case "нет маршрута по умолчанию":
		return tr("нет маршрута по умолчанию", "no default route")
	case "внешняя сеть недоступна":
		return tr("внешняя сеть недоступна", "external network is unreachable")
	case "проверка прервана":
		return tr("проверка прервана", "check interrupted")
	case "измерение скорости отключено":
		return tr("измерение скорости отключено", "speed test disabled")
	case "":
		return tr("измерение скорости пропущено", "speed measurement skipped")
	default:
		if applang.IsEN() {
			// Unknown reasons are already human-readable text; pass them through.
			return reason
		}
		return reason
	}
}

// isInterruptedText reports whether a problem text says the check was
// interrupted. It accepts both the RU and EN wording because Result.Problems
// may come from a saved report generated in either language.
func isInterruptedText(s string) bool {
	s = strings.ToLower(s)
	return strings.Contains(s, "прервана") || strings.Contains(s, "interrupted") || strings.Contains(s, "cancelled") || strings.Contains(s, "canceled") || strings.Contains(s, "timed out") || strings.Contains(s, "тайм-аут")
}

func hasDefaultRouteText(s string) bool {
	s = strings.ToLower(s)
	return strings.Contains(s, "маршрута") || strings.Contains(s, "default route")
}

// speedServerLabel is the visible name of the speed-test endpoint.
func speedServerLabel() string {
	return tr("diagnorium.ru (собственный endpoint)", "diagnorium.ru (own endpoint)")
}
