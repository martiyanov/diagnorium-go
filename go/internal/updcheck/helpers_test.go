package updcheck

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

const (
	testCurrentVersion = "1.6.0"
	testLatestVersion  = "1.7.0"
	testReleaseDate    = "2026-12-28"
	testMinOSBuild     = 19045
)

func testSHA(ch string) string {
	return strings.Repeat(ch, 64)
}

// validManifestMap returns a fresh, valid manifest as a generic JSON map so
// tests can mutate one field without affecting other cases.
func validManifestMap() map[string]any {
	return map[string]any{
		"schema_version": 1,
		"version":        testLatestVersion,
		"release_date":   testReleaseDate,
		"channel":        "stable",
		"status":         "active",
		"min_os_build":   testMinOSBuild,
		"architecture":   "amd64",
		"download_page":  "https://diagnorium.ru/download/",
		"notes_url":      "https://github.com/martiyanov/diagnorium-go/releases/tag/v1.7.0",
		"artifacts": map[string]any{
			"exe": map[string]any{
				"url":    "https://diagnorium.ru/download/Diagnorium.exe",
				"size":   int64(13_315_072),
				"sha256": testSHA("a"),
			},
			"zip": map[string]any{
				"url":    "https://diagnorium.ru/download/Diagnorium-1.7.0-win-x64.zip",
				"size":   int64(5_379_577),
				"sha256": testSHA("b"),
			},
			"cli": map[string]any{
				"url":    "https://github.com/martiyanov/diagnorium-go/releases/download/v1.7.0/diagnorium-cli-1.7.0-win-x64.exe",
				"size":   int64(10_129_920),
				"sha256": testSHA("c"),
			},
		},
		"revoked_versions": []string{},
	}
}

func manifestJSON(t *testing.T, mutate func(map[string]any)) []byte {
	t.Helper()
	m := validManifestMap()
	if mutate != nil {
		mutate(m)
	}
	data, err := json.Marshal(m)
	if err != nil {
		t.Fatalf("marshal test manifest: %v", err)
	}
	return data
}

func setArtifact(m map[string]any, name, field string, value any) {
	arts := m["artifacts"].(map[string]any)
	art := arts[name].(map[string]any)
	art[field] = value
}

func deleteArtifactField(m map[string]any, name, field string) {
	arts := m["artifacts"].(map[string]any)
	art := arts[name].(map[string]any)
	delete(art, field)
}

func setRevoked(m map[string]any, versions ...string) {
	m["revoked_versions"] = versions
}

// roundTripFunc adapts a function to http.RoundTripper; tests never touch the
// real network.
type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

// staticTransport counts requests and delegates to fn.
type staticTransport struct {
	calls int
	reqs  []*http.Request
	fn    func(*http.Request) (*http.Response, error)
}

func (s *staticTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	s.calls++
	s.reqs = append(s.reqs, r)
	return s.fn(r)
}

// trackingBody records how many bytes were read and whether Close was called.
type trackingBody struct {
	data   []byte
	offset int
	read   int
	closed bool
}

func (b *trackingBody) Read(p []byte) (int, error) {
	if b.offset >= len(b.data) {
		return 0, io.EOF
	}
	n := copy(p, b.data[b.offset:])
	b.offset += n
	b.read += n
	return n, nil
}

func (b *trackingBody) Close() error {
	b.closed = true
	return nil
}

func newFakeResponse(req *http.Request, statusCode int, body io.ReadCloser, contentLength int64) *http.Response {
	return &http.Response{
		StatusCode:    statusCode,
		Status:        fmt.Sprintf("%d %s", statusCode, http.StatusText(statusCode)),
		Header:        make(http.Header),
		Body:          body,
		ContentLength: contentLength,
		Request:       req,
	}
}

func fakeResponse(req *http.Request, status int, body string) *http.Response {
	return newFakeResponse(req, status, io.NopCloser(strings.NewReader(body)), int64(len(body)))
}

// checkBody runs Check with a fake transport that answers 200 with data and
// records requests. Callers' client settings (timeouts) are preserved.
func checkBody(t *testing.T, opts Options, data []byte) (Result, int, []*http.Request) {
	t.Helper()
	tr := &staticTransport{fn: func(r *http.Request) (*http.Response, error) {
		return fakeResponse(r, http.StatusOK, string(data)), nil
	}}
	if opts.Client == nil {
		opts.Client = &http.Client{Transport: tr}
	} else {
		clone := *opts.Client
		clone.Transport = tr
		opts.Client = &clone
	}
	res := Check(context.Background(), opts)
	return res, tr.calls, tr.reqs
}

// checkValid runs Check against a valid active manifest with the given
// mutations and options.
func checkValid(t *testing.T, mutate func(map[string]any), opts Options) (Result, int, []*http.Request) {
	t.Helper()
	return checkBody(t, opts, manifestJSON(t, mutate))
}
