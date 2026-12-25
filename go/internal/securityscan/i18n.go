package securityscan

import (
	"fmt"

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

// secCount picks the Russian plural form or the English one/other form.
func secCount(n int, ruOne, ruFew, ruMany, enOne, enMany string) string {
	if applang.IsEN() {
		if n == 1 {
			return enOne
		}
		return enMany
	}
	return secPlural(n, ruOne, ruFew, ruMany)
}
