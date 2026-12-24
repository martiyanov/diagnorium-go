package reporthtml

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestGenerateStandaloneReport(t *testing.T) {
	raw, err := os.ReadFile("testdata/demo.json")
	if err != nil {
		t.Fatal(err)
	}
	out, err := Generate(raw)
	if err != nil {
		t.Fatal(err)
	}
	html := string(out)
	for _, want := range []string{
		`id="diagnorium-data"`,
		`<script type="module">`,
		`data:text/css;base64,`,
		`loadEmbeddedReport`,
		`http-equiv="Content-Security-Policy"`,
		`connect-src data:`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("generated report does not contain %q", want)
		}
	}
	for _, unwanted := range []string{
		`src="/assets/metrica.js"`,
		`src="../assets/audit-form.js`,
		`src="report.js`,
		`href="report.css`,
		`../assets/logo.svg`,
		`url(./ibm-`,
	} {
		if strings.Contains(html, unwanted) {
			t.Errorf("generated report still contains external asset reference %q", unwanted)
		}
	}
	if !strings.Contains(inlineFontsCSS(), "data:font/woff2;base64,") {
		t.Error("fonts were not inlined")
	}
	// The embedded data must round-trip and must not break out of its script tag.
	start := strings.Index(html, `<script type="application/json" id="diagnorium-data">`)
	if start < 0 {
		t.Fatal("missing data tag")
	}
	start += len(`<script type="application/json" id="diagnorium-data">`)
	end := strings.Index(html[start:], "</script>")
	if end < 0 {
		t.Fatal("unterminated data tag")
	}
	data := html[start : start+end]
	var decoded any
	if err := json.Unmarshal([]byte(data), &decoded); err != nil {
		t.Fatalf("embedded data is not JSON: %v", err)
	}
	if bytes.Contains([]byte(data), []byte("</script")) {
		t.Fatal("data can close script tag")
	}
}

func TestGenerateEscapesUntrustedReportStrings(t *testing.T) {
	raw, err := os.ReadFile("testdata/demo.json")
	if err != nil {
		t.Fatal(err)
	}
	var data map[string]any
	if err := json.Unmarshal(raw, &data); err != nil {
		t.Fatal(err)
	}
	payload := `</script><img src=x onerror=alert(1)><script>alert(2)</script>`
	if sys, ok := data["system"].(map[string]any); ok {
		sys["model"] = payload
	}
	if osData, ok := data["os"].(map[string]any); ok {
		osData["caption"] = payload
	}
	mutated, err := json.Marshal(data)
	if err != nil {
		t.Fatal(err)
	}
	out, err := Generate(mutated)
	if err != nil {
		t.Fatal(err)
	}
	html := string(out)
	if strings.Contains(html, `</script><img src=x`) {
		t.Fatal("untrusted payload broke out of the embedded data script")
	}
	if !strings.Contains(html, `\u003c/script\u003e`) {
		t.Fatal("the < character in embedded data was not escaped")
	}
	if strings.Contains(html, `<img src=x onerror=`) {
		t.Fatal("untrusted HTML appeared raw in the generated report")
	}
}

func TestGenerateRejectsInvalidJSON(t *testing.T) {
	for _, raw := range []string{``, `{`, `null`, `[]`} {
		if _, err := Generate([]byte(raw)); err == nil {
			t.Errorf("Generate(%q) succeeded, want error", raw)
		}
	}
}
