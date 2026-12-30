package concisehtml

import (
	"fmt"

	"github.com/martiyanov/diagnorium-go/internal/applang"
)

// tr picks the Russian or English variant of an interface string. Russian is
// the default; the language is fixed when the report is generated, so an old
// saved report is never rewritten.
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

// countWord picks the Russian plural form or the English one/other form.
func countWord(n int, ruOne, ruFew, ruMany, enOne, enMany string) string {
	if applang.IsEN() {
		if n == 1 {
			return enOne
		}
		return enMany
	}
	return plural(n, ruOne, ruFew, ruMany)
}

// enModuleNames holds the English names of the Quick Scan modules.
var enModuleNames = map[string]string{
	"system.model":        "Computer model",
	"bios.summary":        "BIOS",
	"os.summary":          "Operating system",
	"cpu.summary":         "Processor",
	"memory.usage":        "Memory",
	"gpu.summary":         "Graphics card",
	"volumes.summary":     "Disks and free space",
	"storage.health":      "Disk health",
	"startup.inventory":   "Startup apps",
	"processes.snapshot":  "Running programs",
	"events.summary":      "Event log",
	"drivers.display_net": "Drivers",
	"security.antivirus":  "Virus protection",
	"thermal.acpi":        "Temperature sensor",
	"battery.health":      "Battery",
	"cleanup.sizes":       "Temporary file size",
}

// localModuleName is ModuleName with a fallback for unknown collector IDs.
func localModuleName(id string) string {
	if name, ok := moduleNames[id]; ok {
		return tr(name, enModuleNames[id])
	}
	return tr("Одна из проверок", "One of the checks")
}
