package updcheck

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"strings"
	"testing"
	"time"
)

// TestConstantsMatchContract pins the public constants the GUI and the
// release tooling rely on.
func TestConstantsMatchContract(t *testing.T) {
	if DefaultManifestURL != "https://diagnorium.ru/updates/stable.json" {
		t.Errorf("DefaultManifestURL = %q", DefaultManifestURL)
	}
	if MaxManifestBytes != 64<<10 {
		t.Errorf("MaxManifestBytes = %d, want %d", MaxManifestBytes, 64<<10)
	}
	if DefaultTimeout != 8*time.Second {
		t.Errorf("DefaultTimeout = %v, want 8s", DefaultTimeout)
	}
	states := map[string]string{
		StateAvailable:   "available",
		StateUpToDate:    "up_to_date",
		StateRevoked:     "revoked",
		StateWithdrawn:   "withdrawn",
		StateUnsupported: "unsupported",
		StateOffline:     "offline",
		StateError:       "error",
	}
	for got, want := range states {
		if got != want {
			t.Errorf("state constant = %q, want %q", got, want)
		}
	}
	if StatusActive != "active" || StatusYanked != "yanked" {
		t.Errorf("status constants = %q/%q, want active/yanked", StatusActive, StatusYanked)
	}
}

// TestNoEnvironmentOrCLIOverrides guards the build-time rule that the package
// itself never reads environment variables, command-line flags or settings and
// never executes anything. It mirrors the spirit of quickrun's
// network-isolation test: the only production manifest address is the constant
// in constants.go, and a test build may replace it only through
// Options.ManifestURL on the same official host.
func TestNoEnvironmentOrCLIOverrides(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("read package directory: %v", err)
	}
	forbiddenImports := map[string]bool{
		"os":        true,
		"flag":      true,
		"os/exec":   true,
		"os/user":   true,
		"os/signal": true,
		"plugin":    true,
	}
	// Selector names that would indicate reading process state or spawning a
	// process even if a forbidden package were reached through a dot import or
	// another wrapper. Comments are not part of the AST walk, so explanatory
	// text cannot trip this check.
	forbiddenSelectors := map[string]bool{
		"Getenv":       true,
		"LookupEnv":    true,
		"Environ":      true,
		"Setenv":       true,
		"Command":      true,
		"StartProcess": true,
	}

	fset := token.NewFileSet()
	files := 0
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		files++
		src, err := os.ReadFile(name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		f, err := parser.ParseFile(fset, name, src, parser.ParseComments)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		for _, imp := range f.Imports {
			path := strings.Trim(imp.Path.Value, `"`)
			if forbiddenImports[path] {
				t.Errorf("%s imports %q; the package must not read environment, flags or spawn processes", name, path)
			}
			if imp.Name != nil && imp.Name.Name == "." {
				t.Errorf("%s uses a dot import of %q; imports must be explicit", name, path)
			}
		}
		ast.Inspect(f, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if ok && forbiddenSelectors[sel.Sel.Name] {
				t.Errorf("%s references %q; the package must not read process state or run commands", name, sel.Sel.Name)
			}
			return true
		})
		// No init functions: importing the package must not perform any work
		// (and certainly no network request).
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if ok && fn.Recv == nil && fn.Name.Name == "init" {
				t.Errorf("%s declares init(); importing updcheck must have no side effects", name)
			}
		}
	}
	if files == 0 {
		t.Fatal("no non-test Go files found in package directory")
	}
}
