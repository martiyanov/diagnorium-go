//go:build windows

package edge

import "testing"

func TestTrustedBridgeSourceAfterDataHTML(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want bool
	}{
		{"initial SetHtml data URL", dataHTMLPrefix + "PGh0bWw+", true},
		{"about:blank", "about:blank", true},
		{"empty", "", false},
		{"about:srcdoc not trusted for bridge", "about:srcdoc", false},
		{"plain data URL without exact prefix", "data:text/html,<script>1</script>", false},
		{"http", "http://example.com/", false},
		{"https", "https://example.com/", false},
		{"file", "file:///C:/Windows/win.ini", false},
		{"javascript", "javascript:alert(1)", false},
	}
	for _, tc := range cases {
		if got := isTrustedBridgeSource(tc.src); got != tc.want {
			t.Errorf("%s: isTrustedBridgeSource(%q)=%v, want %v", tc.name, tc.src, got, tc.want)
		}
	}
}

func TestAllowedNavigationAfterDataHTML(t *testing.T) {
	cases := []struct {
		name string
		uri  string
		want bool
	}{
		{"initial SetHtml data URL", dataHTMLPrefix + "PGh0bWw+", true},
		{"about:blank", "about:blank", true},
		{"about:srcdoc", "about:srcdoc", true},
		{"http", "http://example.com/", false},
		{"https", "https://example.com/", false},
		{"file", "file:///C:/Windows/win.ini", false},
		{"javascript", "javascript:alert(1)", false},
		{"plain data URL", "data:text/html,<script>1</script>", false},
		{"remote data html via redirect-like host", "https://example.com/data:text/html;charset=utf-8;base64,PGh0bWw+", false},
	}
	for _, tc := range cases {
		if got := isAllowedNavigationSource(tc.uri); got != tc.want {
			t.Errorf("%s: isAllowedNavigationSource(%q)=%v, want %v", tc.name, tc.uri, got, tc.want)
		}
	}
}
