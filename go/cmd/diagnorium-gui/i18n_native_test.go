package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"strconv"
	"strings"
	"testing"
	"unicode"
)

// nativeTextFiles are the Windows-only native fallback, tray/Watch, save
// dialogs and the shared main-window title. They are parsed as text because
// the package's Windows files are not compiled by `go test` on macOS/Linux.
var nativeTextFiles = []string{
	"fallback_windows.go",
	"watch_windows.go",
	"watch_live_windows.go",
	"saveas_windows.go",
	"aisave_windows.go",
	"clipboard_windows.go",
	"netcheck_windows.go",
	"shell_windows.go",
	"texts_i18n.go",
}

func nativeTextHasCyrillic(s string) bool {
	for _, r := range s {
		if unicode.Is(unicode.Cyrillic, r) {
			return true
		}
	}
	return false
}

func nativeStringLiteralValue(t *testing.T, lit *ast.BasicLit) string {
	t.Helper()
	v, err := strconv.Unquote(lit.Value)
	if err != nil {
		t.Fatalf("unquote %s: %v", lit.Value, err)
	}
	return v
}

// TestNativeTextsUseApplangT is the B45 guard for the native surfaces: every
// Russian string literal in the fallback, Watch tray/notifications, save
// dialogs and shared title must be the first argument of an applang.T call,
// so the English branch exists and is picked at runtime. The English (second)
// argument must not contain Cyrillic: in EN mode no own Russian text leaks.
func TestNativeTextsUseApplangT(t *testing.T) {
	fset := token.NewFileSet()
	en := map[string]bool{}
	ruCount := 0
	for _, name := range nativeTextFiles {
		src, err := os.ReadFile(name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		f, err := parser.ParseFile(fset, name, src, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		allowedRU := map[*ast.BasicLit]bool{}
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			pkg, ok := sel.X.(*ast.Ident)
			if !ok || pkg.Name != "applang" || sel.Sel.Name != "T" {
				return true
			}
			if len(call.Args) != 2 {
				t.Errorf("%s: applang.T must have exactly 2 arguments", fset.Position(call.Pos()))
				return true
			}
			ruValue := ""
			ast.Inspect(call.Args[0], func(m ast.Node) bool {
				if lit, ok := m.(*ast.BasicLit); ok && lit.Kind == token.STRING {
					allowedRU[lit] = true
					ruCount++
					ruValue += nativeStringLiteralValue(t, lit)
				}
				return true
			})
			if strings.TrimSpace(ruValue) == "" {
				t.Errorf("%s: empty Russian applang.T text", fset.Position(call.Pos()))
			}
			var enLits []*ast.BasicLit
			ast.Inspect(call.Args[1], func(m ast.Node) bool {
				if lit, ok := m.(*ast.BasicLit); ok && lit.Kind == token.STRING {
					enLits = append(enLits, lit)
				}
				return true
			})
			if len(enLits) == 0 {
				t.Errorf("%s: applang.T English argument is not a string literal", fset.Position(call.Pos()))
				return true
			}
			value := ""
			for _, lit := range enLits {
				v := nativeStringLiteralValue(t, lit)
				value += v
				if nativeTextHasCyrillic(v) {
					t.Errorf("%s: English applang.T text contains Cyrillic: %q", fset.Position(lit.Pos()), v)
				}
			}
			if strings.TrimSpace(value) == "" {
				t.Errorf("%s: empty English applang.T text", fset.Position(call.Pos()))
			}
			if value != "" {
				en[value] = true
			}
			return true
		})
		ast.Inspect(f, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			v := nativeStringLiteralValue(t, lit)
			if nativeTextHasCyrillic(v) && !allowedRU[lit] {
				t.Errorf("%s: Russian user text is not wrapped in applang.T: %q", fset.Position(lit.Pos()), v)
			}
			return true
		})
	}
	if ruCount == 0 || len(en) < 50 {
		t.Fatalf("expected the localized native text table to be substantial, got ru=%d en=%d", ruCount, len(en))
	}
	// Spot-check the B45 surfaces (tray menu, notifications, fallback screens,
	// Watch states, save dialog, shared title) have their English branch.
	for _, want := range []string{
		// tray menu
		"It’s slow now — record an episode", "Open Diagnorium", "Pause recording", "Resume recording",
		"Start with Windows", "Delete recording history…", "Exit",
		// notifications and tray statuses
		"Diagnorium Capture a slowdown", "Recording is paused", "Capture a slowdown: ready to record", "Capture a slowdown: collecting data…",
		"Capture a slowdown: recording an episode…", "No reports yet. Choose “It’s slow now” when the PC slows down.",
		"Recording is paused. Choose “Resume recording” in the menu.",
		"Could not save the episode: ", "Episode saved. Opening the report in your browser.",
		"Could not start Diagnorium Capture a slowdown: ", "Capture a slowdown is already running",
		"Capture a slowdown is not running", "Ready to record", "Recording an episode", "Paused", "Collecting data",
		"Episode saved. The summary is in the Diagnorium window.",
		"Could not open the report: ", "The episode was saved, but the report could not be opened: ",
		// fallback screens and states
		"Diagnorium — PC check", "What would you like to check?", "Capture a slowdown is off", "Start Watch  →",
		"Report ready", "Save as…", "Open Windows Security  →", "Open report  →",
		"Cancel check", "Repeat", "Could not run the check. Try again.", "Could not open the report. Try again.",
		"Could not save the report. Check that the folder is writable, then try again.", "Diagnorium — internet check",
		"Services, drivers and connections", "Check services and connections  →", "Checking your computer",
		// save dialog and its errors
		"Save report", "HTML report (*.html)|*.html|JSON report (*.json)|*.json",
		"The report is not ready yet.", "report not found", "could not save the report",
		"the Downloads folder was not found",
		// internet check dialogs and shell errors shown by the fallback
		"Could not save the network report: ", "The network report is saved: ",
		". But the browser did not open: ", "empty path", "code",
	} {
		if !en[want] {
			t.Errorf("missing English text %q", want)
		}
	}
}

// TestMainWindowTitle checks the shared RU/EN title used by the WebView2
// window, the native fallback and Watch's Open Diagnorium window lookup.
func TestMainWindowTitle(t *testing.T) {
	t.Setenv("DIAGNORIUM_LANG", "ru")
	if got := mainWindowTitle(); got != "Diagnorium — проверка компьютера" {
		t.Errorf("RU title = %q", got)
	}
	t.Setenv("DIAGNORIUM_LANG", "en")
	if got := mainWindowTitle(); got != "Diagnorium — PC check" {
		t.Errorf("EN title = %q", got)
	}
}
