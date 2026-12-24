// Package reporthtml builds a self-contained HTML report from a Diagnorium JSON
// report. The browser report (CSS, JS, analyzer, fonts, logo) is embedded in
// the Go binary; the generated file never loads network resources.
package reporthtml

import (
	"bytes"
	"embed"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io/fs"
	"regexp"
	"strings"
)

//go:embed assets
var embedded embed.FS

var (
	reportTemplate = mustRead("assets/report.html")
	reportCSS      = mustRead("assets/report.css")
	reportJS       = mustRead("assets/report.js")
	analyzerJS     = mustRead("assets/analyzer.js")
	fontsCSS       = mustRead("assets/fonts/fonts.css")
	logo           = mustRead("assets/logo.svg")

	reImport   = regexp.MustCompile(`(?m)^import[^\n]*\n`)
	reExport   = regexp.MustCompile(`(?m)^export `)
	reImportCS = regexp.MustCompile(`(?m)^@import[^\n]*\n`)
	reFontURL  = regexp.MustCompile(`url\(\./([^)]+)\)`)
)

func mustRead(name string) string {
	b, err := embedded.ReadFile(name)
	if err != nil {
		panic("reporthtml: " + err.Error())
	}
	return string(b)
}

// Generate returns a standalone HTML document containing the report data,
// inline CSS/JS and local fonts. The JSON is kept inside the file in a
// <script id="diagnorium-data"> tag; no external resource is requested.
func Generate(reportJSON []byte) ([]byte, error) {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(reportJSON, &obj); err != nil {
		return nil, fmt.Errorf("report JSON: %w", err)
	}
	if obj == nil {
		return nil, fmt.Errorf("report JSON must be an object")
	}
	var compact bytes.Buffer
	if err := json.Compact(&compact, reportJSON); err != nil {
		return nil, fmt.Errorf("compact report JSON: %w", err)
	}
	// Prevent the data block from closing its own <script> element and from
	// containing raw line separators that some old engines mishandle.
	data := strings.ReplaceAll(compact.String(), "<", `\u003c`)
	data = strings.ReplaceAll(data, "\u2028", `\u2028`)
	data = strings.ReplaceAll(data, "\u2029", `\u2029`)

	css := inlineFontsCSS() + "\n" + reImportCS.ReplaceAllString(reportCSS, "")
	cssURI := "data:text/css;base64," + base64.StdEncoding.EncodeToString([]byte(css)) + "#report.css"
	logoURI := "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte(logo))

	html := reportTemplate
	csp := `<meta http-equiv="Content-Security-Policy" content="default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline' data:; img-src data: blob:; font-src data:; connect-src data:; base-uri 'none'; form-action 'none'; object-src 'none'; media-src 'none'">`
	html = strings.Replace(html, "<head>", "<head>\n"+csp, 1)
	html = stripTag(html, `<script src="/assets/metrica.js" defer></script>`)
	html = regexp.MustCompile(`(?s)<noscript><div class="metrika-pixel".*?</noscript>\s*`).ReplaceAllString(html, "")
	html = stripTag(html, `<script type="module" src="report.js?v=269748386e59"></script>`)
	html = regexp.MustCompile(`(?s)<script type="module" src="report\.js\?v=[^"]+"></script>\s*`).ReplaceAllString(html, "")
	html = regexp.MustCompile(`(?s)<script src="\.\./assets/audit-form\.js\?v=[^"]+" defer></script>\s*`).ReplaceAllString(html, "")
	html = regexp.MustCompile(`(?s)<link rel="(?:icon|apple-touch-icon|manifest)"[^>]*>\s*`).ReplaceAllString(html, "")
	html = regexp.MustCompile(`href="report\.css\?v=[^"]+"`).ReplaceAllString(html, `href="`+cssURI+`"`)
	html = strings.ReplaceAll(html, "../assets/logo.svg", logoURI)
	// A standalone report does not need site navigation or the site footer.
	html = regexp.MustCompile(`(?s)<header class="top">.*?</header>\s*`).ReplaceAllString(html, "")
	html = regexp.MustCompile(`(?s)<footer class="footer">.*?</footer>\s*`).ReplaceAllString(html, "")

	analyzer := reExport.ReplaceAllString(analyzerJS, "")
	report := reImport.ReplaceAllString(reportJS, "")
	bundle := "const analyze = (() => {\n" + analyzer + "\nreturn analyze;\n})();\n\n" + report
	bundle = strings.ReplaceAll(bundle, "</script", `<\/script`)

	injection := `<script type="application/json" id="diagnorium-data">` + data + "</script>\n" +
		"<script type=\"module\">\n" + bundle + "\n</script>\n"
	if !strings.Contains(html, "</body>") {
		return nil, fmt.Errorf("report template has no body close tag")
	}
	html = strings.Replace(html, "</body>", injection+"</body>", 1)
	return []byte(html), nil
}

func stripTag(s, tag string) string {
	return strings.ReplaceAll(s, tag, "")
}

// inlineFontsCSS turns url(./font.woff2) into data: URLs so the report keeps
// IBM Plex Sans, Literata and IBM Plex Mono offline.
func inlineFontsCSS() string {
	return reFontURL.ReplaceAllStringFunc(fontsCSS, func(m string) string {
		name := reFontURL.FindStringSubmatch(m)[1]
		b, err := fs.ReadFile(embedded, "assets/fonts/"+name)
		if err != nil {
			return m
		}
		return "url(data:font/woff2;base64," + base64.StdEncoding.EncodeToString(b) + ")"
	})
}
