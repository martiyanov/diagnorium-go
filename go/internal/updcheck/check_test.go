package updcheck

import (
	"bytes"
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"testing/iotest"
	"time"
)

func TestCheckStates(t *testing.T) {
	cases := []struct {
		name       string
		current    string
		osBuild    int
		mutate     func(map[string]any)
		wantState  string
		wantLatest string
		wantDate   string
		wantMinOS  int
		wantMsg    string
	}{
		{
			name: "newer version available", current: "1.6.0",
			wantState: StateAvailable, wantLatest: "1.7.0", wantDate: testReleaseDate, wantMinOS: testMinOSBuild, wantMsg: "available",
		},
		{
			name: "newer patch available", current: "1.7.0",
			mutate:    func(m map[string]any) { m["version"] = "1.7.1" },
			wantState: StateAvailable, wantLatest: "1.7.1", wantDate: testReleaseDate, wantMinOS: testMinOSBuild, wantMsg: "available",
		},
		{
			name: "newer major available", current: "1.7.0",
			mutate:    func(m map[string]any) { m["version"] = "2.0.0" },
			wantState: StateAvailable, wantLatest: "2.0.0", wantDate: testReleaseDate, wantMinOS: testMinOSBuild, wantMsg: "available",
		},
		{
			name: "pre-release installed, stable published", current: "1.7.0-rc.1",
			wantState: StateAvailable, wantLatest: "1.7.0", wantDate: testReleaseDate, wantMinOS: testMinOSBuild, wantMsg: "available",
		},
		{
			name: "installed equals latest", current: "1.7.0",
			wantState: StateUpToDate, wantLatest: "1.7.0", wantDate: testReleaseDate, wantMinOS: testMinOSBuild, wantMsg: "up to date",
		},
		{
			name: "installed newer, no downgrade", current: "1.8.0",
			wantState: StateUpToDate, wantLatest: "1.7.0", wantDate: testReleaseDate, wantMinOS: testMinOSBuild, wantMsg: "no downgrade",
		},
		{
			name: "installed equals latest with build metadata", current: "1.7.0+build.5",
			wantState: StateUpToDate, wantLatest: "1.7.0", wantDate: testReleaseDate, wantMinOS: testMinOSBuild, wantMsg: "up to date",
		},
		{
			name: "os build equal to minimum", current: "1.6.0", osBuild: 19045,
			wantState: StateAvailable, wantLatest: "1.7.0", wantDate: testReleaseDate, wantMinOS: testMinOSBuild, wantMsg: "available",
		},
		{
			name: "os build newer than minimum", current: "1.6.0", osBuild: 22631,
			wantState: StateAvailable, wantLatest: "1.7.0", wantDate: testReleaseDate, wantMinOS: testMinOSBuild, wantMsg: "available",
		},
		{
			name: "unknown os build skips minimum check", current: "1.6.0", osBuild: 0,
			wantState: StateAvailable, wantLatest: "1.7.0", wantDate: testReleaseDate, wantMinOS: testMinOSBuild, wantMsg: "available",
		},
		{
			name: "negative os build skips minimum check", current: "1.6.0", osBuild: -1,
			wantState: StateAvailable, wantLatest: "1.7.0", wantDate: testReleaseDate, wantMinOS: testMinOSBuild, wantMsg: "available",
		},
		{
			name: "zero minimum build", current: "1.6.0", osBuild: 10240,
			mutate:    func(m map[string]any) { m["min_os_build"] = 0 },
			wantState: StateAvailable, wantLatest: "1.7.0", wantDate: testReleaseDate, wantMinOS: 0, wantMsg: "available",
		},
		{
			name: "os below minimum", current: "1.6.0", osBuild: 19044,
			wantState: StateUnsupported, wantLatest: "1.7.0", wantDate: testReleaseDate, wantMinOS: testMinOSBuild, wantMsg: "minimum",
		},
		{
			name: "os below minimum even when installed equals latest", current: "1.7.0", osBuild: 19044,
			wantState: StateUnsupported, wantLatest: "1.7.0", wantDate: testReleaseDate, wantMinOS: testMinOSBuild, wantMsg: "minimum",
		},
		{
			name: "os below minimum even when installed is newer", current: "2.0.0", osBuild: 19041,
			wantState: StateUnsupported, wantLatest: "1.7.0", wantDate: testReleaseDate, wantMinOS: testMinOSBuild, wantMsg: "minimum",
		},
		{
			name: "installed version revoked while newer exists", current: "1.6.0",
			mutate:    func(m map[string]any) { setRevoked(m, "1.6.0") },
			wantState: StateRevoked, wantLatest: "1.7.0", wantDate: testReleaseDate, wantMinOS: testMinOSBuild, wantMsg: "revoked",
		},
		{
			name: "installed version revoked and equal to latest", current: "1.6.0",
			mutate: func(m map[string]any) {
				m["version"] = "1.6.0"
				setRevoked(m, "1.6.0")
			},
			wantState: StateRevoked, wantLatest: "1.6.0", wantDate: testReleaseDate, wantMinOS: testMinOSBuild, wantMsg: "revoked",
		},
		{
			name: "installed version revoked while newer than latest", current: "1.8.0",
			mutate:    func(m map[string]any) { setRevoked(m, "1.8.0") },
			wantState: StateRevoked, wantLatest: "1.7.0", wantDate: testReleaseDate, wantMinOS: testMinOSBuild, wantMsg: "revoked",
		},
		{
			name: "revocation matches ignoring build metadata", current: "1.6.0+build.7",
			mutate:    func(m map[string]any) { setRevoked(m, "1.6.0") },
			wantState: StateRevoked, wantLatest: "1.7.0", wantDate: testReleaseDate, wantMinOS: testMinOSBuild, wantMsg: "revoked",
		},
		{
			name: "revocation wins over yanked release", current: "1.6.0",
			mutate: func(m map[string]any) {
				m["status"] = StatusYanked
				setRevoked(m, "1.6.0")
			},
			wantState: StateRevoked, wantLatest: "1.7.0", wantDate: testReleaseDate, wantMinOS: testMinOSBuild, wantMsg: "revoked",
		},
		{
			name: "revocation wins over unsupported os", current: "1.6.0", osBuild: 19041,
			mutate:    func(m map[string]any) { setRevoked(m, "1.6.0") },
			wantState: StateRevoked, wantLatest: "1.7.0", wantDate: testReleaseDate, wantMinOS: testMinOSBuild, wantMsg: "revoked",
		},
		{
			name: "yanked release", current: "1.6.0",
			mutate:    func(m map[string]any) { m["status"] = StatusYanked },
			wantState: StateWithdrawn, wantLatest: "1.7.0", wantDate: testReleaseDate, wantMinOS: testMinOSBuild, wantMsg: "withdrawn",
		},
		{
			name: "yanked release when installed equals latest", current: "1.7.0",
			mutate:    func(m map[string]any) { m["status"] = StatusYanked },
			wantState: StateWithdrawn, wantLatest: "1.7.0", wantDate: testReleaseDate, wantMinOS: testMinOSBuild, wantMsg: "withdrawn",
		},
		{
			name: "yanked release when installed is newer", current: "1.8.0",
			mutate:    func(m map[string]any) { m["status"] = StatusYanked },
			wantState: StateWithdrawn, wantLatest: "1.7.0", wantDate: testReleaseDate, wantMinOS: testMinOSBuild, wantMsg: "withdrawn",
		},
		{
			name: "yanked release wins over unsupported os", current: "1.6.0", osBuild: 19041,
			mutate:    func(m map[string]any) { m["status"] = StatusYanked },
			wantState: StateWithdrawn, wantLatest: "1.7.0", wantDate: testReleaseDate, wantMinOS: testMinOSBuild, wantMsg: "withdrawn",
		},
		{
			name: "published version revoked", current: "1.6.0",
			mutate:    func(m map[string]any) { setRevoked(m, "1.7.0") },
			wantState: StateWithdrawn, wantLatest: "1.7.0", wantDate: testReleaseDate, wantMinOS: testMinOSBuild, wantMsg: "withdrawn",
		},
		{
			// When the installed version equals the revoked published version,
			// the installed version itself is revoked; revocation is checked
			// first, so the state is "revoked", not "withdrawn" or "up_to_date".
			name: "published version revoked while installed equals it", current: "1.7.0",
			mutate:    func(m map[string]any) { setRevoked(m, "1.7.0") },
			wantState: StateRevoked, wantLatest: "1.7.0", wantDate: testReleaseDate, wantMinOS: testMinOSBuild, wantMsg: "revoked",
		},
		{
			name: "published version revoked when installed is newer", current: "1.8.0",
			mutate:    func(m map[string]any) { setRevoked(m, "1.7.0") },
			wantState: StateWithdrawn, wantLatest: "1.7.0", wantDate: testReleaseDate, wantMinOS: testMinOSBuild, wantMsg: "withdrawn",
		},
		{
			name: "yanked and published version revoked", current: "1.6.0",
			mutate: func(m map[string]any) {
				m["status"] = StatusYanked
				setRevoked(m, "1.7.0")
			},
			wantState: StateWithdrawn, wantLatest: "1.7.0", wantDate: testReleaseDate, wantMinOS: testMinOSBuild, wantMsg: "withdrawn",
		},
		{
			name: "installed revoked and published revoked", current: "1.6.0",
			mutate:    func(m map[string]any) { setRevoked(m, "1.6.0", "1.7.0") },
			wantState: StateRevoked, wantLatest: "1.7.0", wantDate: testReleaseDate, wantMinOS: testMinOSBuild, wantMsg: "revoked",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := Options{CurrentVersion: tc.current, OSBuild: tc.osBuild}
			res, calls, reqs := checkValid(t, tc.mutate, opts)
			if calls != 1 || len(reqs) != 1 {
				t.Fatalf("requests made = %d, want exactly 1", calls)
			}
			if res.State != tc.wantState {
				t.Errorf("State = %q, want %q (message: %s)", res.State, tc.wantState, res.Message)
			}
			if res.InstalledVersion != tc.current {
				t.Errorf("InstalledVersion = %q, want %q", res.InstalledVersion, tc.current)
			}
			if res.LatestVersion != tc.wantLatest {
				t.Errorf("LatestVersion = %q, want %q", res.LatestVersion, tc.wantLatest)
			}
			if res.ReleaseDate != tc.wantDate {
				t.Errorf("ReleaseDate = %q, want %q", res.ReleaseDate, tc.wantDate)
			}
			if res.MinOSBuild != tc.wantMinOS {
				t.Errorf("MinOSBuild = %d, want %d", res.MinOSBuild, tc.wantMinOS)
			}
			if res.Message == "" {
				t.Error("Message is empty, want a short technical reason")
			}
			if tc.wantMsg != "" && !strings.Contains(res.Message, tc.wantMsg) {
				t.Errorf("Message = %q, want it to contain %q", res.Message, tc.wantMsg)
			}
		})
	}
}

func TestCheckRequestShape(t *testing.T) {
	t.Run("default manifest URL and headers", func(t *testing.T) {
		data := manifestJSON(t, nil)
		res, calls, reqs := checkBody(t, Options{CurrentVersion: "1.6.0"}, data)
		if res.State != StateAvailable {
			t.Fatalf("State = %q, want %q (message: %s)", res.State, StateAvailable, res.Message)
		}
		if calls != 1 || len(reqs) != 1 {
			t.Fatalf("requests made = %d, want exactly 1", calls)
		}
		req := reqs[0]
		if req.Method != http.MethodGet {
			t.Errorf("Method = %q, want GET", req.Method)
		}
		if req.URL.String() != DefaultManifestURL {
			t.Errorf("URL = %q, want %q", req.URL.String(), DefaultManifestURL)
		}
		if req.URL.Scheme != "https" || req.URL.Host != "diagnorium.ru" {
			t.Errorf("URL scheme/host = %q/%q, want https/diagnorium.ru", req.URL.Scheme, req.URL.Host)
		}
		if got := req.Header.Get("Accept"); got != "application/json" {
			t.Errorf("Accept = %q, want application/json", got)
		}
		if got := req.Header.Get("User-Agent"); got != "Diagnorium/1.6.0" {
			t.Errorf("User-Agent = %q, want Diagnorium/1.6.0", got)
		}
		if req.Body != nil {
			t.Error("request body must be nil")
		}
	})

	t.Run("custom path on the official host", func(t *testing.T) {
		const gateURL = "https://diagnorium.ru/updates/gate.json"
		data := manifestJSON(t, nil)
		res, calls, reqs := checkBody(t, Options{ManifestURL: gateURL, CurrentVersion: "1.7.0-rc.1"}, data)
		if res.State != StateAvailable {
			t.Fatalf("State = %q, want %q (message: %s)", res.State, StateAvailable, res.Message)
		}
		if calls != 1 || len(reqs) != 1 {
			t.Fatalf("requests made = %d, want exactly 1", calls)
		}
		if reqs[0].URL.String() != gateURL {
			t.Errorf("URL = %q, want %q", reqs[0].URL.String(), gateURL)
		}
		if got := reqs[0].Header.Get("User-Agent"); got != "Diagnorium/1.7.0-rc.1" {
			t.Errorf("User-Agent = %q, want Diagnorium/1.7.0-rc.1", got)
		}
	})
}

func TestCheckOfflineOnTransportErrors(t *testing.T) {
	cases := []struct {
		name string
		err  error
	}{
		{"dial error", errors.New("dial tcp 203.0.113.1:443: connect: connection refused")},
		{"dns error", &net.DNSError{Err: "no such host", Name: "diagnorium.ru", IsNotFound: true}},
		{"tls error", x509.UnknownAuthorityError{}},
		{"deadline exceeded", context.DeadlineExceeded},
		{"context canceled", context.Canceled},
		{"url error wrapper", &url.Error{Op: "Get", URL: DefaultManifestURL, Err: errors.New("EOF")}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tr := &staticTransport{fn: func(r *http.Request) (*http.Response, error) {
				return nil, tc.err
			}}
			res := Check(context.Background(), Options{
				CurrentVersion: testCurrentVersion,
				Client:         &http.Client{Transport: tr},
			})
			if res.State != StateOffline {
				t.Fatalf("State = %q, want %q (message: %s)", res.State, StateOffline, res.Message)
			}
			if tr.calls != 1 {
				t.Errorf("requests made = %d, want 1", tr.calls)
			}
			if res.InstalledVersion != testCurrentVersion {
				t.Errorf("InstalledVersion = %q, want %q", res.InstalledVersion, testCurrentVersion)
			}
			if res.LatestVersion != "" || res.ReleaseDate != "" || res.MinOSBuild != 0 {
				t.Errorf("manifest fields must stay empty on offline: %+v", res)
			}
			if res.Message == "" {
				t.Error("Message is empty, want the transport error")
			}
		})
	}
}

type errReadBody struct {
	reader io.Reader
	closed bool
}

func (b *errReadBody) Read(p []byte) (int, error) {
	return b.reader.Read(p)
}

func (b *errReadBody) Close() error {
	b.closed = true
	return nil
}

func TestCheckOfflineOnBodyReadError(t *testing.T) {
	cases := []struct {
		name string
		err  error
	}{
		{"connection reset", errors.New("connection reset by peer")},
		{"deadline while reading", context.DeadlineExceeded},
		{"canceled while reading", context.Canceled},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			body := &errReadBody{reader: io.MultiReader(
				strings.NewReader(`{"schema_version":1,`),
				iotest.ErrReader(tc.err),
			)}
			tr := &staticTransport{fn: func(r *http.Request) (*http.Response, error) {
				return newFakeResponse(r, http.StatusOK, body, -1), nil
			}}
			res := Check(context.Background(), Options{
				CurrentVersion: testCurrentVersion,
				Client:         &http.Client{Transport: tr},
			})
			if res.State != StateOffline {
				t.Fatalf("State = %q, want %q (message: %s)", res.State, StateOffline, res.Message)
			}
			if tr.calls != 1 {
				t.Errorf("requests made = %d, want 1", tr.calls)
			}
			if !body.closed {
				t.Error("response body was not closed")
			}
			if res.LatestVersion != "" {
				t.Errorf("LatestVersion = %q, want empty on offline", res.LatestVersion)
			}
			if res.Message == "" {
				t.Error("Message is empty, want the read error")
			}
		})
	}
}

func TestCheckErrorOnHTTPStatus(t *testing.T) {
	statuses := []int{
		http.StatusMovedPermanently,
		http.StatusFound,
		http.StatusSeeOther,
		http.StatusTemporaryRedirect,
		http.StatusPermanentRedirect,
		http.StatusNoContent,
		http.StatusBadRequest,
		http.StatusForbidden,
		http.StatusNotFound,
		http.StatusInternalServerError,
		http.StatusServiceUnavailable,
	}
	for _, status := range statuses {
		t.Run(fmt.Sprintf("status %d", status), func(t *testing.T) {
			body := &trackingBody{data: []byte("server answer")}
			tr := &staticTransport{fn: func(r *http.Request) (*http.Response, error) {
				resp := newFakeResponse(r, status, body, int64(len(body.data)))
				if status >= 300 && status < 400 {
					resp.Header.Set("Location", "https://diagnorium.ru/updates/other.json")
				}
				return resp, nil
			}}
			res := Check(context.Background(), Options{
				CurrentVersion: testCurrentVersion,
				Client:         &http.Client{Transport: tr},
			})
			if res.State != StateError {
				t.Fatalf("State = %q, want %q (message: %s)", res.State, StateError, res.Message)
			}
			if tr.calls != 1 {
				t.Errorf("requests made = %d, want exactly 1 (redirects must not be followed)", tr.calls)
			}
			if !body.closed {
				t.Error("response body was not closed")
			}
			if !strings.Contains(res.Message, fmt.Sprint(status)) {
				t.Errorf("Message = %q, want it to contain the status %d", res.Message, status)
			}
			if res.LatestVersion != "" {
				t.Errorf("LatestVersion = %q, want empty on error", res.LatestVersion)
			}
		})
	}
}

func TestCheckDoesNotFollowRedirects(t *testing.T) {
	data := manifestJSON(t, nil)
	var firstURL string
	tr := &staticTransport{}
	tr.fn = func(r *http.Request) (*http.Response, error) {
		if tr.calls == 1 {
			firstURL = r.URL.String()
			resp := fakeResponse(r, http.StatusFound, "moved")
			resp.Header.Set("Location", "https://diagnorium.ru/updates/other.json")
			return resp, nil
		}
		// A second request would only happen if the redirect were followed.
		return fakeResponse(r, http.StatusOK, string(data)), nil
	}
	followed := false
	base := &http.Client{
		Transport: tr,
		Timeout:   2 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			followed = true
			return nil
		},
	}
	res := Check(context.Background(), Options{CurrentVersion: testCurrentVersion, Client: base})
	if res.State != StateError {
		t.Fatalf("State = %q, want %q (message: %s)", res.State, StateError, res.Message)
	}
	if tr.calls != 1 {
		t.Fatalf("requests made = %d, want exactly 1", tr.calls)
	}
	if followed {
		t.Error("caller's CheckRedirect was called; redirects must be disabled")
	}
	if firstURL != DefaultManifestURL {
		t.Errorf("first request URL = %q, want %q", firstURL, DefaultManifestURL)
	}
	if !strings.Contains(res.Message, "302") {
		t.Errorf("Message = %q, want it to mention HTTP 302", res.Message)
	}
	if base.CheckRedirect == nil || base.Timeout != 2*time.Second {
		t.Error("caller's http.Client was mutated by Check")
	}
	if err := base.CheckRedirect(nil, nil); err != nil {
		t.Errorf("caller's CheckRedirect was replaced by Check: %v", err)
	}
}

func TestCheckErrorOnBadBodies(t *testing.T) {
	cases := []struct {
		name string
		body []byte
	}{
		{"empty body", []byte("")},
		{"whitespace body", []byte("  \n\t ")},
		{"not json", []byte("not json at all")},
		{"html body", []byte("<html><body><script>alert(1)</script></body></html>")},
		{"json array", []byte("[]")},
		{"empty object", []byte("{}")},
		{"schema version 2", manifestJSON(t, func(m map[string]any) { m["schema_version"] = 2 })},
		{"invalid version", manifestJSON(t, func(m map[string]any) { m["version"] = "v1.7.0" })},
		{"unsafe download page", manifestJSON(t, func(m map[string]any) { m["download_page"] = "http://evil.example/" })},
		{"bad artifact hash", manifestJSON(t, func(m map[string]any) { setArtifact(m, ArtifactEXE, "sha256", "nope") })},
		{"invalid revoked version", manifestJSON(t, func(m map[string]any) { m["revoked_versions"] = []string{"1.6"} })},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res, calls, _ := checkBody(t, Options{CurrentVersion: testCurrentVersion}, tc.body)
			if res.State != StateError {
				t.Fatalf("State = %q, want %q (message: %s)", res.State, StateError, res.Message)
			}
			if calls != 1 {
				t.Errorf("requests made = %d, want 1", calls)
			}
			if res.LatestVersion != "" || res.ReleaseDate != "" || res.MinOSBuild != 0 {
				t.Errorf("manifest fields must stay empty on error: %+v", res)
			}
			if res.Message == "" {
				t.Error("Message is empty, want the validation/HTTP reason")
			}
		})
	}
}

func TestCheckRejectsUnsafeManifestURLWithoutRequest(t *testing.T) {
	unsafe := []string{
		"http://diagnorium.ru/updates/stable.json",
		"https://diagnorium.com/updates/stable.json",
		"https://github.com/martiyanov/diagnorium-go/releases/tag/v1.7.0",
		"https://evil.example/updates/stable.json",
		"https://diagnorium.ru.evil.example/updates/stable.json",
		"https://user:pass@diagnorium.ru/updates/stable.json",
		"https://diagnorium.ru:8443/updates/stable.json",
		"https://diagnorium.ru/updates/stable.json#fragment",
		"//diagnorium.ru/updates/stable.json",
		"diagnorium.ru/updates/stable.json",
	}
	for _, rawURL := range unsafe {
		t.Run(rawURL, func(t *testing.T) {
			tr := &staticTransport{fn: func(r *http.Request) (*http.Response, error) {
				return fakeResponse(r, http.StatusOK, string(manifestJSON(t, nil))), nil
			}}
			res := Check(context.Background(), Options{
				ManifestURL:    rawURL,
				CurrentVersion: testCurrentVersion,
				Client:         &http.Client{Transport: tr},
			})
			if res.State != StateError {
				t.Fatalf("State = %q, want %q (message: %s)", res.State, StateError, res.Message)
			}
			if tr.calls != 0 {
				t.Errorf("requests made = %d, want 0 for a rejected URL", tr.calls)
			}
			if res.Message == "" {
				t.Error("Message is empty, want the URL validation reason")
			}
			if res.InstalledVersion != testCurrentVersion {
				t.Errorf("InstalledVersion = %q, want %q", res.InstalledVersion, testCurrentVersion)
			}
			if res.LatestVersion != "" {
				t.Errorf("LatestVersion = %q, want empty", res.LatestVersion)
			}
		})
	}
}

func TestCheckRejectsInvalidCurrentVersionWithoutRequest(t *testing.T) {
	invalid := []string{
		"",
		"dev",
		"latest",
		"v1.7.0",
		"1.7",
		"1.7.0.0",
		"01.7.0",
		"1.7.0-",
		" 1.7.0",
		"1.7.0 ",
	}
	for _, version := range invalid {
		t.Run(fmt.Sprintf("version %q", version), func(t *testing.T) {
			tr := &staticTransport{fn: func(r *http.Request) (*http.Response, error) {
				return fakeResponse(r, http.StatusOK, string(manifestJSON(t, nil))), nil
			}}
			res := Check(context.Background(), Options{
				CurrentVersion: version,
				Client:         &http.Client{Transport: tr},
			})
			if res.State != StateError {
				t.Fatalf("State = %q, want %q (message: %s)", res.State, StateError, res.Message)
			}
			if tr.calls != 0 {
				t.Errorf("requests made = %d, want 0 for an invalid current version", tr.calls)
			}
			if res.InstalledVersion != version {
				t.Errorf("InstalledVersion = %q, want the raw input %q", res.InstalledVersion, version)
			}
			if res.LatestVersion != "" {
				t.Errorf("LatestVersion = %q, want empty", res.LatestVersion)
			}
			if res.Message == "" {
				t.Error("Message is empty, want the version validation reason")
			}
		})
	}
}

func TestCheckOfflineWhenContextDoneBeforeRequest(t *testing.T) {
	canceledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	expiredCtx, cancelExpired := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancelExpired()

	cases := []struct {
		name string
		ctx  context.Context
	}{
		{"canceled", canceledCtx},
		{"expired deadline", expiredCtx},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tr := &staticTransport{fn: func(r *http.Request) (*http.Response, error) {
				return fakeResponse(r, http.StatusOK, string(manifestJSON(t, nil))), nil
			}}
			res := Check(tc.ctx, Options{
				CurrentVersion: testCurrentVersion,
				Client:         &http.Client{Transport: tr},
			})
			if res.State != StateOffline {
				t.Fatalf("State = %q, want %q (message: %s)", res.State, StateOffline, res.Message)
			}
			if tr.calls != 0 {
				t.Errorf("requests made = %d, want 0 for an already finished context", tr.calls)
			}
			if res.LatestVersion != "" {
				t.Errorf("LatestVersion = %q, want empty on offline", res.LatestVersion)
			}
			if res.Message == "" {
				t.Error("Message is empty, want the context reason")
			}
		})
	}
}

func TestRequestTimeout(t *testing.T) {
	cases := []struct {
		name   string
		client *http.Client
		want   time.Duration
	}{
		{"nil client", nil, DefaultTimeout},
		{"zero timeout", &http.Client{}, DefaultTimeout},
		{"negative timeout", &http.Client{Timeout: -time.Second}, DefaultTimeout},
		{"smaller 2s", &http.Client{Timeout: 2 * time.Second}, 2 * time.Second},
		{"smaller 100ms", &http.Client{Timeout: 100 * time.Millisecond}, 100 * time.Millisecond},
		{"equal 8s", &http.Client{Timeout: 8 * time.Second}, 8 * time.Second},
		{"larger 30s", &http.Client{Timeout: 30 * time.Second}, DefaultTimeout},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := requestTimeout(tc.client); got != tc.want {
				t.Errorf("requestTimeout() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestCheckDefaultTimeoutAndDeadline(t *testing.T) {
	t.Run("default request deadline is 8 seconds", func(t *testing.T) {
		var deadline time.Time
		var hasDeadline bool
		data := manifestJSON(t, nil)
		tr := &staticTransport{fn: func(r *http.Request) (*http.Response, error) {
			deadline, hasDeadline = r.Context().Deadline()
			return fakeResponse(r, http.StatusOK, string(data)), nil
		}}
		res := Check(context.Background(), Options{
			CurrentVersion: testCurrentVersion,
			Client:         &http.Client{Transport: tr},
		})
		if res.State != StateAvailable {
			t.Fatalf("State = %q, want %q (message: %s)", res.State, StateAvailable, res.Message)
		}
		if !hasDeadline {
			t.Fatal("request context has no deadline; want the overall timeout")
		}
		remaining := time.Until(deadline)
		if remaining <= 5*time.Second || remaining > DefaultTimeout+500*time.Millisecond {
			t.Errorf("remaining deadline = %v, want within (5s, 8s]", remaining)
		}
	})

	t.Run("caller client timeout larger than default is capped", func(t *testing.T) {
		var deadline time.Time
		data := manifestJSON(t, nil)
		tr := &staticTransport{fn: func(r *http.Request) (*http.Response, error) {
			deadline, _ = r.Context().Deadline()
			return fakeResponse(r, http.StatusOK, string(data)), nil
		}}
		res := Check(context.Background(), Options{
			CurrentVersion: testCurrentVersion,
			Client:         &http.Client{Timeout: 30 * time.Second, Transport: tr},
		})
		if res.State != StateAvailable {
			t.Fatalf("State = %q, want %q (message: %s)", res.State, StateAvailable, res.Message)
		}
		remaining := time.Until(deadline)
		if remaining > DefaultTimeout+500*time.Millisecond {
			t.Errorf("remaining deadline = %v, want it capped at %v", remaining, DefaultTimeout)
		}
	})

	t.Run("caller client smaller timeout is respected", func(t *testing.T) {
		var deadline time.Time
		tr := &staticTransport{fn: func(r *http.Request) (*http.Response, error) {
			deadline, _ = r.Context().Deadline()
			<-r.Context().Done()
			return nil, r.Context().Err()
		}}
		start := time.Now()
		res := Check(context.Background(), Options{
			CurrentVersion: testCurrentVersion,
			Client:         &http.Client{Timeout: 40 * time.Millisecond, Transport: tr},
		})
		elapsed := time.Since(start)
		if res.State != StateOffline {
			t.Fatalf("State = %q, want %q (message: %s)", res.State, StateOffline, res.Message)
		}
		if tr.calls != 1 {
			t.Errorf("requests made = %d, want 1", tr.calls)
		}
		if elapsed > 2*time.Second {
			t.Errorf("check took %v; the client's 40ms timeout was not respected", elapsed)
		}
		if remaining := time.Until(deadline); remaining > 500*time.Millisecond {
			t.Errorf("remaining deadline = %v, want the smaller client timeout (~40ms)", remaining)
		}
	})

	t.Run("parent context deadline shorter than default", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
		defer cancel()
		tr := &staticTransport{fn: func(r *http.Request) (*http.Response, error) {
			<-r.Context().Done()
			return nil, r.Context().Err()
		}}
		start := time.Now()
		res := Check(ctx, Options{
			CurrentVersion: testCurrentVersion,
			Client:         &http.Client{Transport: tr},
		})
		elapsed := time.Since(start)
		if res.State != StateOffline {
			t.Fatalf("State = %q, want %q (message: %s)", res.State, StateOffline, res.Message)
		}
		if elapsed > 2*time.Second {
			t.Errorf("check took %v; the parent context deadline was not respected", elapsed)
		}
		if tr.calls != 1 {
			t.Errorf("requests made = %d, want 1", tr.calls)
		}
	})

	t.Run("in-flight cancellation", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		started := make(chan struct{})
		tr := &staticTransport{fn: func(r *http.Request) (*http.Response, error) {
			close(started)
			<-r.Context().Done()
			return nil, r.Context().Err()
		}}
		go func() {
			<-started
			cancel()
		}()
		start := time.Now()
		res := Check(ctx, Options{
			CurrentVersion: testCurrentVersion,
			Client:         &http.Client{Transport: tr},
		})
		elapsed := time.Since(start)
		if res.State != StateOffline {
			t.Fatalf("State = %q, want %q (message: %s)", res.State, StateOffline, res.Message)
		}
		if elapsed > 2*time.Second {
			t.Errorf("check took %v after cancellation; want a prompt offline result", elapsed)
		}
		if tr.calls != 1 {
			t.Errorf("requests made = %d, want 1", tr.calls)
		}
	})
}

func TestCheckDoesNotMutateCallerClient(t *testing.T) {
	tr := &staticTransport{fn: func(r *http.Request) (*http.Response, error) {
		return fakeResponse(r, http.StatusOK, string(manifestJSON(t, nil))), nil
	}}
	originalRedirect := func(req *http.Request, via []*http.Request) error { return nil }
	base := &http.Client{
		Transport:     tr,
		Timeout:       2 * time.Second,
		CheckRedirect: originalRedirect,
	}
	res := Check(context.Background(), Options{CurrentVersion: testCurrentVersion, Client: base})
	if res.State != StateAvailable {
		t.Fatalf("State = %q, want %q (message: %s)", res.State, StateAvailable, res.Message)
	}
	if tr.calls != 1 {
		t.Errorf("requests made = %d, want 1", tr.calls)
	}
	if base.Timeout != 2*time.Second {
		t.Errorf("caller's Timeout changed to %v", base.Timeout)
	}
	if base.Transport != tr {
		t.Error("caller's Transport was replaced")
	}
	if base.CheckRedirect == nil {
		t.Fatal("caller's CheckRedirect was cleared")
	}
	if err := base.CheckRedirect(nil, nil); err != nil {
		t.Errorf("caller's CheckRedirect was replaced: %v", err)
	}
}

func TestCheckClosesBodyAndEnforcesSizeLimit(t *testing.T) {
	valid := manifestJSON(t, nil)
	if len(valid) >= MaxManifestBytes {
		t.Fatalf("test setup: valid manifest is %d bytes, must be below %d", len(valid), MaxManifestBytes)
	}

	t.Run("valid body is read fully and closed", func(t *testing.T) {
		body := &trackingBody{data: valid}
		tr := &staticTransport{fn: func(r *http.Request) (*http.Response, error) {
			return newFakeResponse(r, http.StatusOK, body, int64(len(valid))), nil
		}}
		res := Check(context.Background(), Options{CurrentVersion: testCurrentVersion, Client: &http.Client{Transport: tr}})
		if res.State != StateAvailable {
			t.Fatalf("State = %q, want %q (message: %s)", res.State, StateAvailable, res.Message)
		}
		if body.read != len(valid) {
			t.Errorf("bytes read = %d, want %d", body.read, len(valid))
		}
		if !body.closed {
			t.Error("response body was not closed")
		}
	})

	t.Run("body of exactly MaxManifestBytes is accepted", func(t *testing.T) {
		padded := bytes.Clone(valid)
		padded = append(padded, bytes.Repeat([]byte(" "), MaxManifestBytes-len(padded))...)
		if len(padded) != MaxManifestBytes {
			t.Fatalf("test setup: padded body is %d bytes, want %d", len(padded), MaxManifestBytes)
		}
		body := &trackingBody{data: padded}
		tr := &staticTransport{fn: func(r *http.Request) (*http.Response, error) {
			return newFakeResponse(r, http.StatusOK, body, int64(len(padded))), nil
		}}
		res := Check(context.Background(), Options{CurrentVersion: testCurrentVersion, Client: &http.Client{Transport: tr}})
		if res.State != StateAvailable {
			t.Fatalf("State = %q, want %q (message: %s)", res.State, StateAvailable, res.Message)
		}
		if body.read != MaxManifestBytes {
			t.Errorf("bytes read = %d, want %d", body.read, MaxManifestBytes)
		}
		if !body.closed {
			t.Error("response body was not closed")
		}
	})

	t.Run("chunked oversized body is rejected after reading the limit", func(t *testing.T) {
		huge := bytes.Repeat([]byte(" "), MaxManifestBytes+100)
		body := &trackingBody{data: huge}
		tr := &staticTransport{fn: func(r *http.Request) (*http.Response, error) {
			return newFakeResponse(r, http.StatusOK, body, -1), nil
		}}
		res := Check(context.Background(), Options{CurrentVersion: testCurrentVersion, Client: &http.Client{Transport: tr}})
		if res.State != StateError {
			t.Fatalf("State = %q, want %q (message: %s)", res.State, StateError, res.Message)
		}
		if body.read > MaxManifestBytes+1 {
			t.Errorf("bytes read = %d; must not read more than %d", body.read, MaxManifestBytes+1)
		}
		if body.read != MaxManifestBytes+1 {
			t.Errorf("bytes read = %d, want %d (limit + 1 to detect overflow)", body.read, MaxManifestBytes+1)
		}
		if !body.closed {
			t.Error("response body was not closed")
		}
		if !strings.Contains(res.Message, "exceeds") {
			t.Errorf("Message = %q, want it to mention the size limit", res.Message)
		}
	})

	t.Run("oversized body with zero ContentLength still rejected", func(t *testing.T) {
		huge := bytes.Repeat([]byte("x"), MaxManifestBytes+1024)
		body := &trackingBody{data: huge}
		tr := &staticTransport{fn: func(r *http.Request) (*http.Response, error) {
			return newFakeResponse(r, http.StatusOK, body, 0), nil
		}}
		res := Check(context.Background(), Options{CurrentVersion: testCurrentVersion, Client: &http.Client{Transport: tr}})
		if res.State != StateError {
			t.Fatalf("State = %q, want %q (message: %s)", res.State, StateError, res.Message)
		}
		if body.read > MaxManifestBytes+1 {
			t.Errorf("bytes read = %d; must not read more than %d", body.read, MaxManifestBytes+1)
		}
		if !body.closed {
			t.Error("response body was not closed")
		}
	})

	t.Run("declared ContentLength above limit is rejected without reading", func(t *testing.T) {
		body := &trackingBody{data: valid}
		tr := &staticTransport{fn: func(r *http.Request) (*http.Response, error) {
			return newFakeResponse(r, http.StatusOK, body, MaxManifestBytes+1), nil
		}}
		res := Check(context.Background(), Options{CurrentVersion: testCurrentVersion, Client: &http.Client{Transport: tr}})
		if res.State != StateError {
			t.Fatalf("State = %q, want %q (message: %s)", res.State, StateError, res.Message)
		}
		if body.read != 0 {
			t.Errorf("bytes read = %d, want 0 when Content-Length already exceeds the limit", body.read)
		}
		if !body.closed {
			t.Error("response body was not closed")
		}
		if !strings.Contains(res.Message, "exceeds") {
			t.Errorf("Message = %q, want it to mention the size limit", res.Message)
		}
	})

	t.Run("non-200 body is closed", func(t *testing.T) {
		body := &trackingBody{data: []byte("not found")}
		tr := &staticTransport{fn: func(r *http.Request) (*http.Response, error) {
			return newFakeResponse(r, http.StatusNotFound, body, int64(len(body.data))), nil
		}}
		res := Check(context.Background(), Options{CurrentVersion: testCurrentVersion, Client: &http.Client{Transport: tr}})
		if res.State != StateError {
			t.Fatalf("State = %q, want %q (message: %s)", res.State, StateError, res.Message)
		}
		if !body.closed {
			t.Error("response body was not closed")
		}
	})
}

func TestCheckNilContext(t *testing.T) {
	data := manifestJSON(t, nil)
	tr := &staticTransport{fn: func(r *http.Request) (*http.Response, error) {
		return fakeResponse(r, http.StatusOK, string(data)), nil
	}}
	var nilCtx context.Context
	res := Check(nilCtx, Options{CurrentVersion: testCurrentVersion, Client: &http.Client{Transport: tr}})
	if res.State != StateAvailable {
		t.Fatalf("State = %q, want %q (message: %s)", res.State, StateAvailable, res.Message)
	}
	if tr.calls != 1 {
		t.Errorf("requests made = %d, want 1", tr.calls)
	}
}
