package main

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
	"unicode"
)

// B45 WebView2 language guard. The Windows GUI files are not compiled by
// `go test` on macOS/Linux, so ui.html and main_windows.go are checked as
// text/AST: the EN dictionary must cover every static and dynamic key, the
// static Russian text must be translated through data-i18n, and the Windows
// bridge must expose the language setting methods.

func webviewHasCyrillic(s string) bool {
	for _, r := range s {
		if unicode.Is(unicode.Cyrillic, r) {
			return true
		}
	}
	return false
}

func webviewReadUI(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile("ui.html")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// webviewI18N decodes the embedded JSON dictionary (RU/EN) from ui.html.
func webviewI18N(t *testing.T, html string) map[string]map[string]string {
	t.Helper()
	const marker = "const I18N = "
	i := strings.Index(html, marker)
	if i < 0 {
		t.Fatal("ui.html: embedded I18N dictionary not found")
	}
	rest := html[i+len(marker):]
	dec := json.NewDecoder(strings.NewReader(rest))
	var dict map[string]map[string]string
	if err := dec.Decode(&dict); err != nil {
		t.Fatalf("ui.html: I18N is not valid JSON: %v", err)
	}
	if len(dict["ru"]) == 0 || len(dict["en"]) == 0 {
		t.Fatalf("ui.html: I18N has no ru/en tables (ru=%d en=%d)", len(dict["ru"]), len(dict["en"]))
	}
	if !strings.Contains(html, "\n  };\n\n  const UI_LANG = (() => {") {
		t.Error("ui.html: unexpected text after the I18N object (a stray `};` breaks the whole script)")
	}
	return dict
}

func webviewSortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// TestWebviewI18NDictionary checks both language tables are complete, have
// the same keys, keep placeholders in sync and that EN has no Russian text
// except the intentional endonyms (the "Русский" option and the bilingual
// "Язык / Language" heading).
func TestWebviewI18NDictionary(t *testing.T) {
	html := webviewReadUI(t)
	dict := webviewI18N(t, html)
	ru, en := dict["ru"], dict["en"]
	if len(ru) < 200 {
		t.Fatalf("expected a substantial dictionary, got %d keys", len(ru))
	}
	for _, k := range webviewSortedKeys(ru) {
		if _, ok := en[k]; !ok {
			t.Errorf("EN dictionary is missing key %q", k)
		}
	}
	for _, k := range webviewSortedKeys(en) {
		if _, ok := ru[k]; !ok {
			t.Errorf("RU dictionary is missing key %q", k)
		}
	}
	allowCyrillicEN := map[string]bool{
		"lang.title":    true, // "Язык / Language" is meant to read the same in both languages
		"lang.ru":       true, // language endonyms are shown natively
		"home.language": true, // the home link is bilingual by design: "Language / Язык"
	}
	placeholder := regexp.MustCompile(`\{(\w+)\}`)
	enCyrillic := 0
	for _, k := range webviewSortedKeys(ru) {
		rv, ev := ru[k], en[k]
		if strings.TrimSpace(rv) == "" {
			t.Errorf("empty RU text for %q", k)
		}
		if strings.TrimSpace(ev) == "" {
			t.Errorf("empty EN text for %q", k)
		}
		if webviewHasCyrillic(ev) && !allowCyrillicEN[k] {
			enCyrillic++
			t.Errorf("EN text for %q contains Cyrillic: %q", k, ev)
		}
		rvars := placeholder.FindAllStringSubmatch(rv, -1)
		evars := placeholder.FindAllStringSubmatch(ev, -1)
		rs, es := map[string]bool{}, map[string]bool{}
		for _, m := range rvars {
			rs[m[1]] = true
		}
		for _, m := range evars {
			es[m[1]] = true
		}
		if len(rs) != len(es) {
			t.Errorf("placeholder mismatch for %q: ru=%v en=%v", k, rs, es)
			continue
		}
		for name := range rs {
			if !es[name] {
				t.Errorf("placeholder {%s} missing in EN for %q", name, k)
			}
		}
	}
	if enCyrillic > 0 {
		t.Logf("EN Cyrillic entries: %d (only the allowed endonyms may remain)", enCyrillic)
	}

	// The language block and B45 surfaces must have both branches.
	for key, want := range map[string][2]string{
		"meta.title":        {"Diagnorium — проверка компьютера", "Diagnorium — PC check"},
		"lang.title":        {"Язык / Language", "Язык / Language"},
		"lang.auto":         {"Автоматически (язык Windows)", "System default"},
		"lang.ru":           {"Русский", "Русский"},
		"lang.en":           {"English", "English"},
		"lang.restart":      {"Чтобы применить язык, закройте Diagnorium и откройте снова. Наблюдение продолжит работать в трее.", "To apply the language, close and reopen Diagnorium. Capture a slowdown keeps running in the tray."},
		"a11y.homeLanguage": {"Language / Язык — перейти к выбору языка в разделе «О программе»", "Language — go to the language setting in About"},
		"watch.offTitle":    {"Наблюдение выключено", "Watch is off"},
		"watch.start":       {"Начать наблюдение →", "Start Watch →"},
		"watch.mark":        {"Сейчас тормозит", "It’s slow now"},
	} {
		if ru[key] != want[0] {
			t.Errorf("RU %q = %q, want %q", key, ru[key], want[0])
		}
		if en[key] != want[1] {
			t.Errorf("EN %q = %q, want %q", key, en[key], want[1])
		}
	}
}

// TestWebviewStaticMarkupIsLocalized checks every Russian text node and
// aria-label in the static markup is wired to the dictionary, so switching
// the dictionary to EN cannot leave Russian text behind. Every data-i18n
// target must be a leaf element: applyStaticLanguage() sets textContent.
func TestWebviewStaticMarkupIsLocalized(t *testing.T) {
	html := webviewReadUI(t)
	dict := webviewI18N(t, html)

	bodyStart := strings.Index(html, "<body>")
	bodyEnd := strings.Index(html, "<script>")
	if bodyStart < 0 || bodyEnd < bodyStart {
		t.Fatal("ui.html: body/script boundaries not found")
	}
	body := html[bodyStart:bodyEnd]

	// All data-i18n keys are in both tables.
	var i18nRE = regexp.MustCompile(`\sdata-i18n="([^"]+)"`)
	keys := map[string]bool{}
	for _, m := range i18nRE.FindAllStringSubmatch(body, -1) {
		keys[m[1]] = true
		if strings.TrimSpace(dict["ru"][m[1]]) == "" || strings.TrimSpace(dict["en"][m[1]]) == "" {
			t.Errorf("data-i18n key %q is missing from the dictionary", m[1])
		}
	}
	if len(keys) < 150 {
		t.Fatalf("expected static data-i18n keys, got %d", len(keys))
	}

	// data-i18n elements must not contain child markup: textContent would
	// delete it. Check each mapped opening tag is immediately followed by text
	// and its own closing tag.
	openRE := regexp.MustCompile(`<(\w+)[^>]*\sdata-i18n="[^"]+"[^>]*>`)
	mapped := openRE.FindAllStringSubmatchIndex(body, -1)
	allCount := len(i18nRE.FindAllString(body, -1))
	if len(mapped) != allCount {
		t.Errorf("data-i18n is used on %d elements but only %d could be checked as leaf elements", allCount, len(mapped))
	}
	for _, m := range mapped {
		name := body[m[2]:m[3]]
		after := body[m[1]:]
		next := strings.Index(after, "<")
		if next < 0 || !strings.HasPrefix(after[next:], "</"+name+">") {
			t.Errorf("data-i18n element <%s> is not a leaf; wrap its text in a span", name)
		}
	}

	// aria-label with Russian text needs a data-i18n-aria-label mapping.
	ariaRE := regexp.MustCompile(`<[^>]*\saria-label="([^"]*)"[^>]*>`)
	for _, m := range ariaRE.FindAllStringSubmatch(body, -1) {
		if !webviewHasCyrillic(m[1]) {
			continue
		}
		if !strings.Contains(m[0], "data-i18n-aria-label=") {
			t.Errorf("Russian aria-label is not translated via data-i18n-aria-label: %s", m[0])
		}
	}

	// Walk text nodes: Cyrillic may only appear inside a data-i18n element.
	tagRE := regexp.MustCompile(`<[^>]+>`)
	locs := tagRE.FindAllStringIndex(body, -1)
	voidTags := map[string]bool{
		"area": true, "base": true, "br": true, "col": true, "embed": true,
		"hr": true, "img": true, "input": true, "link": true, "meta": true,
		"param": true, "source": true, "track": true, "wbr": true,
	}
	var stack []bool
	translated := func() bool {
		for _, v := range stack {
			if v {
				return true
			}
		}
		return false
	}
	checkText := func(s string) {
		if webviewHasCyrillic(s) && !translated() {
			t.Errorf("untranslated Russian text node: %q", strings.TrimSpace(s))
		}
	}
	prev := 0
	for _, loc := range locs {
		checkText(body[prev:loc[0]])
		tag := body[loc[0]:loc[1]]
		prev = loc[1]
		if strings.HasPrefix(tag, "</") {
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
			continue
		}
		if strings.HasPrefix(tag, "<!") {
			continue
		}
		name := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(tag), "<"))
		if i := strings.IndexAny(name, " \t\n\r/>"); i >= 0 {
			name = name[:i]
		}
		selfClosed := strings.HasSuffix(strings.TrimSpace(tag), "/>") || voidTags[name]
		if !selfClosed {
			stack = append(stack, strings.Contains(tag, ` data-i18n="`))
		}
	}
	checkText(body[prev:])

	// ARIA labels wired to the dictionary must also exist.
	for _, m := range regexp.MustCompile(`\sdata-i18n-aria-label="([^"]+)"`).FindAllStringSubmatch(body, -1) {
		if dict["ru"][m[1]] == "" || dict["en"][m[1]] == "" {
			t.Errorf("data-i18n-aria-label key %q is missing from the dictionary", m[1])
		}
	}
}

// TestWebviewDynamicKeys checks every literal t("key") used by the script is
// in the dictionary and that keys assembled from stage names exist too.
func TestWebviewDynamicKeys(t *testing.T) {
	html := webviewReadUI(t)
	dict := webviewI18N(t, html)
	scriptStart := strings.Index(html, "<script>")
	scriptEnd := strings.LastIndex(html, "</script>")
	if scriptStart < 0 || scriptEnd < scriptStart {
		t.Fatal("ui.html: script not found")
	}
	script := html[scriptStart:scriptEnd]

	callRE := regexp.MustCompile(`(?:^|[^\w.$])t\(\s*"([A-Za-z0-9_.]+)"`)
	seen := map[string]bool{}
	for _, m := range callRE.FindAllStringSubmatch(script, -1) {
		key := m[1]
		if key == "key" || strings.HasSuffix(key, ".") {
			continue // comment example and the "net.stage." + s concatenation
		}
		seen[key] = true
		if dict["ru"][key] == "" || dict["en"][key] == "" {
			t.Errorf("t(%q) is missing from the dictionary", key)
		}
	}
	if len(seen) < 50 {
		t.Fatalf("expected dynamic t() keys, got %d", len(seen))
	}
	for _, stage := range []string{"connection", "ping", "dns", "tcp", "idle", "download", "upload"} {
		key := "net.stage." + stage
		if dict["ru"][key] == "" || dict["en"][key] == "" {
			t.Errorf("stage label %q is missing from the dictionary", key)
		}
	}
	// Every dictionary key should be used somewhere (static, dynamic or stage).
	used := map[string]bool{}
	for k := range seen {
		used[k] = true
	}
	for _, m := range regexp.MustCompile(`\sdata-i18n(?:-aria-label|-title)?="([^"]+)"`).FindAllStringSubmatch(html, -1) {
		used[m[1]] = true
	}
	for _, stage := range []string{"connection", "ping", "dns", "tcp", "idle", "download", "upload"} {
		used["net.stage."+stage] = true
	}
	for k := range dict["ru"] {
		if !used[k] {
			t.Errorf("dictionary key %q is not used by ui.html", k)
		}
	}
}

// TestWebviewLanguageBlockAndBridge checks the "About" language block, the
// home-screen "Language / Язык" link and the Go bridge that persists the
// choice through applang.SetSetting (shared with Watch).
func TestWebviewLanguageBlockAndBridge(t *testing.T) {
	html := webviewReadUI(t)
	for _, want := range []string{
		`id="language"`,
		`id="language"` + ` tabindex="-1"`,
		`id="lang-title"`,
		`id="home-language"`,
		`data-i18n-aria-label="a11y.homeLanguage"`,
		`name="ui-language" value="auto"`,
		`name="ui-language" value="ru"`,
		`name="ui-language" value="en"`,
		`role="radiogroup"`,
		`id="lang-restart"`,
		`id="lang-status"`,
		`id="lang-error"`,
		`typeof win.getLanguageSetting === "function"`,
		`typeof win.setLanguageSetting === "function"`,
		`await win.getLanguageSetting()`,
		`await win.setLanguageSetting(value)`,
		`setTab("useful")`,
		`$("language")`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("ui.html is missing %q", want)
		}
	}
	radioCount := len(regexp.MustCompile(`<input[^>]*name="ui-language"`).FindAllString(html[:strings.Index(html, "<script>")], -1))
	if radioCount != 3 {
		t.Error("language block must have exactly three radio options")
	}
	for _, want := range []string{"data-i18n=\"lang.title\"", "data-i18n=\"lang.auto\"", "data-i18n=\"lang.ru\"", "data-i18n=\"lang.en\"", "data-i18n=\"lang.restart\""} {
		if !strings.Contains(html, want) {
			t.Errorf("ui.html is missing %s", want)
		}
	}

	src, err := os.ReadFile("main_windows.go")
	if err != nil {
		t.Fatal(err)
	}
	goSrc := string(src)
	for _, want := range []string{
		`"github.com/martiyanov/diagnorium-go/internal/applang"`,
		`"getLanguageSetting"`,
		`"setLanguageSetting"`,
		`func (g *gui) getLanguageSetting()`,
		`func (g *gui) setLanguageSetting(setting string) error`,
		`applang.ReadSetting()`,
		`applang.SetSetting(s)`,
		`applang.Current()`,
		`strings.ReplaceAll(html, "{{LANG}}"`,
		`strings.ReplaceAll(html, "{{LANG_SETTING}}"`,
		`strings.ReplaceAll(html, "{{TITLE}}"`,
	} {
		if !strings.Contains(goSrc, want) {
			t.Errorf("main_windows.go is missing %q", want)
		}
	}
	if !regexp.MustCompile(`Title:\s+mainWindowTitle\(\),`).MatchString(goSrc) {
		t.Error("main_windows.go: WindowOptions.Title must use the shared mainWindowTitle()")
	}
	// The language block must not stop or restart Watch: it only saves the
	// setting file.
	for _, forbidden := range []string{"stopWatch", "restartWatch", "watch.Stop", "taskkill"} {
		if strings.Contains(html, forbidden) {
			t.Errorf("ui.html must not stop or restart Watch (%q)", forbidden)
		}
	}
}

// TestWebviewPlaceholdersAndIDs guards the B45 placeholders ({{LOGO}},
// {{FONT_*}}, {{LANG}}, {{LANG_SETTING}}, {{TITLE}}) and all $("id") hooks.
func TestWebviewPlaceholdersAndIDs(t *testing.T) {
	html := webviewReadUI(t)
	if !strings.Contains(html, `<html lang="{{LANG}}" data-lang-setting="{{LANG_SETTING}}">`) {
		t.Error("ui.html: <html> must carry {{LANG}} and data-lang-setting=\"{{LANG_SETTING}}\"")
	}
	if !strings.Contains(html, `<title>{{TITLE}}</title>`) {
		t.Error("ui.html: <title> must use the localized {{TITLE}} placeholder")
	}
	for _, ph := range []string{
		"{{LOGO}}", "{{FONT_SANS_CYR}}", "{{FONT_SANS_LAT}}", "{{FONT_MONO_CYR}}", "{{FONT_MONO_LAT}}",
		"{{LANG}}", "{{LANG_SETTING}}", "{{TITLE}}",
	} {
		if !strings.Contains(html, ph) {
			t.Errorf("ui.html lost the %s placeholder", ph)
		}
	}
	placeholders := map[string]bool{
		"{{LOGO}}": true, "{{FONT_SANS_CYR}}": true, "{{FONT_SANS_LAT}}": true,
		"{{FONT_MONO_CYR}}": true, "{{FONT_MONO_LAT}}": true, "{{FONT_SERIF_CYR}}": true,
		"{{FONT_SERIF_LAT}}": true, "{{LANG}}": true, "{{LANG_SETTING}}": true, "{{TITLE}}": true,
	}
	for _, m := range regexp.MustCompile(`\{\{[A-Z_]+\}\}`).FindAllString(html, -1) {
		if !placeholders[m] {
			t.Errorf("unexpected placeholder %s in ui.html (renderUIHTML would leave it literal)", m)
		}
	}

	// Every literal $("id") / getElementById("id") must exist in the markup.
	ids := map[string]bool{}
	idRE := regexp.MustCompile(`\sid="([^"]+)"`)
	idList := idRE.FindAllStringSubmatch(html, -1)
	if len(idList) < 100 {
		t.Fatalf("expected UI ids, got %d", len(idList))
	}
	for _, m := range idList {
		if ids[m[1]] {
			t.Errorf("duplicate id=%q in ui.html", m[1])
		}
		ids[m[1]] = true
	}
	script := html[strings.Index(html, "<script>"):]
	refRE := regexp.MustCompile(`(?:\$|getElementById)\(\s*"([A-Za-z0-9_-]+)"\s*\)`)
	refs := 0
	for _, m := range refRE.FindAllStringSubmatch(script, -1) {
		refs++
		if !ids[m[1]] {
			t.Errorf("script references missing id %q", m[1])
		}
	}
	if refs < 50 {
		t.Fatalf("expected many $(\"id\") references, got %d", refs)
	}

	// The live bridge state hooks must stay intact.
	for _, want := range []string{
		"window.__diagProgress", "window.__diagDone", "window.__diagFail",
		"window.__netProgress", "window.__netDone",
		"window.__secProgress", "window.__secDone", "window.__secFail",
		"renderNetChain", "netHeadline", "finishNetStages",
		"p.chain", "r.connection", "r.openError",
		"window.__diagProgress =", "window.__netProgress =", "window.__secProgress =",
	} {
		if strings.Count(html, want) == 0 {
			t.Errorf("ui.html lost live hook %q", want)
		}
	}
}

// TestWebviewGoMessagesUseApplangT checks every Russian string literal in the
// WebView2 Go file is the first argument of applang.T and that the English
// branch has no Cyrillic. This mirrors the native guard and covers bridge
// errors, MessageBox text, the window title helper use and report-save errors.
func TestWebviewGoMessagesUseApplangT(t *testing.T) {
	src, err := os.ReadFile("main_windows.go")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "main_windows.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	allowed := map[*ast.BasicLit]bool{}
	tCalls := 0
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
		tCalls++
		if len(call.Args) != 2 {
			t.Errorf("%s: applang.T must have 2 arguments", fset.Position(call.Pos()))
			return true
		}
		ruText := ""
		ast.Inspect(call.Args[0], func(m ast.Node) bool {
			if lit, ok := m.(*ast.BasicLit); ok && lit.Kind == token.STRING {
				allowed[lit] = true
				v, _ := strconv.Unquote(lit.Value)
				ruText += v
			}
			return true
		})
		if !webviewHasCyrillic(ruText) {
			t.Errorf("%s: applang.T first argument has no Russian text", fset.Position(call.Pos()))
		}
		enText := ""
		ast.Inspect(call.Args[1], func(m ast.Node) bool {
			if lit, ok := m.(*ast.BasicLit); ok && lit.Kind == token.STRING {
				v, _ := strconv.Unquote(lit.Value)
				enText += v
			}
			return true
		})
		if strings.TrimSpace(enText) == "" {
			t.Errorf("%s: applang.T English argument is empty", fset.Position(call.Pos()))
		}
		if webviewHasCyrillic(enText) {
			t.Errorf("%s: applang.T English text contains Cyrillic: %q", fset.Position(call.Pos()), enText)
		}
		return true
	})
	if tCalls < 15 {
		t.Fatalf("expected the WebView2 Go branch to be localized via applang.T, got %d calls", tCalls)
	}
	ast.Inspect(f, func(n ast.Node) bool {
		lit, ok := n.(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			return true
		}
		v, err := strconv.Unquote(lit.Value)
		if err != nil {
			return true
		}
		if webviewHasCyrillic(v) && !allowed[lit] {
			t.Errorf("%s: Russian user text is not wrapped in applang.T: %q", fset.Position(lit.Pos()), v)
		}
		return true
	})
}
