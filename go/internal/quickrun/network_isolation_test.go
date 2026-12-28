package quickrun

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// quickScanPackages are the packages the Quick Scan imports (directly or
// transitively through internal packages). The scan must stay local: the only
// network activity in Diagnorium is the separate, explicitly started internet
// check. A test guards against a network client sneaking into this dependency
// closure.
func quickScanPackages() []string {
	return []string{
		".",
		"../applang",
		"../concisehtml",
		"../reportmodel",
		"../reportstyle",
		"../scheduler",
		"../wincollect",
	}
}

// isNetworkImport reports whether a package can open connections or send data.
func isNetworkImport(path string) bool {
	if path == "net" || path == "net/http" || path == "golang.org/x/net" {
		return true
	}
	return strings.HasPrefix(path, "net/") || strings.HasPrefix(path, "golang.org/x/net/")
}

func TestQuickScanDoesNotImportNetworkPackages(t *testing.T) {
	for _, dir := range quickScanPackages() {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatalf("read %s: %v", dir, err)
		}
		fset := token.NewFileSet()
		for _, e := range entries {
			name := e.Name()
			if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				continue
			}
			f, err := parser.ParseFile(fset, filepath.Join(dir, name), nil, parser.ImportsOnly)
			if err != nil {
				t.Fatalf("parse %s: %v", filepath.Join(dir, name), err)
			}
			for _, imp := range f.Imports {
				p := strings.Trim(imp.Path.Value, `"`)
				if isNetworkImport(p) {
					t.Errorf("%s imports network package %q; Quick Scan must stay local", filepath.Join(dir, name), p)
				}
			}
		}
	}
}
