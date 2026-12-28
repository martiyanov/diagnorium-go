package updcheck

import (
	"fmt"
	"net/url"
	"strings"
	"unicode"
)

const (
	officialHostRU     = "diagnorium.ru"
	officialHostCOM    = "diagnorium.com"
	officialHostGitHub = "github.com"
	officialGitHubRepo = "/martiyanov/diagnorium-go"
)

// ValidateManifestURL reports whether raw may be used as the manifest URL.
//
// The rules are deliberately narrow: HTTPS only, host exactly diagnorium.ru,
// no credentials, no explicit port, no fragment, no whitespace or control
// characters and no "." or ".." path segments. Any path on the official host
// is allowed so a test build can point at /updates/gate.json; the production
// address stays fixed in DefaultManifestURL and this package never reads an
// environment variable, command-line flag or setting to change it.
func ValidateManifestURL(raw string) error {
	u, err := parseHTTPSURL(raw)
	if err != nil {
		return err
	}
	if strings.ToLower(u.Host) != officialHostRU {
		return fmt.Errorf("%w: manifest host must be exactly %s", ErrUnsafeURL, officialHostRU)
	}
	return nil
}

// validateOfficialURL accepts only HTTPS URLs on the official hosts:
// diagnorium.ru, diagnorium.com, or github.com under /martiyanov/diagnorium-go.
// It is used for manifest links and artifact URLs; callers never execute,
// fetch or render anything from the manifest.
func validateOfficialURL(raw string) error {
	u, err := parseHTTPSURL(raw)
	if err != nil {
		return err
	}
	host := strings.ToLower(u.Host)
	switch host {
	case officialHostRU, officialHostCOM:
		return nil
	case officialHostGitHub:
		// Check the escaped path so percent-encoded characters cannot sneak
		// a different GitHub repository past the prefix test.
		p := u.EscapedPath()
		if p != officialGitHubRepo && !strings.HasPrefix(p, officialGitHubRepo+"/") {
			return fmt.Errorf("%w: github.com URLs must point to %s", ErrUnsafeURL, officialGitHubRepo)
		}
		return nil
	default:
		return fmt.Errorf("%w: host %q is not an official Diagnorium host", ErrUnsafeURL, host)
	}
}

// parseHTTPSURL performs the shared URL hardening: HTTPS scheme, no opaque
// form, no credentials, no fragment, no explicit port, no whitespace/control
// characters and no dot segments.
func parseHTTPSURL(raw string) (*url.URL, error) {
	if raw == "" {
		return nil, fmt.Errorf("%w: URL is empty", ErrUnsafeURL)
	}
	if strings.IndexFunc(raw, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) >= 0 {
		return nil, fmt.Errorf("%w: URL must not contain whitespace or control characters", ErrUnsafeURL)
	}
	u, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("%w: malformed URL", ErrUnsafeURL)
	}
	if u.Scheme != "https" {
		return nil, fmt.Errorf("%w: scheme must be https", ErrUnsafeURL)
	}
	if u.Opaque != "" {
		return nil, fmt.Errorf("%w: opaque URLs are not allowed", ErrUnsafeURL)
	}
	if u.User != nil {
		return nil, fmt.Errorf("%w: credentials are not allowed in URLs", ErrUnsafeURL)
	}
	// url.Parse leaves Fragment empty for a trailing "#", so check the raw
	// string as well.
	if u.Fragment != "" || strings.Contains(raw, "#") {
		return nil, fmt.Errorf("%w: fragments are not allowed in URLs", ErrUnsafeURL)
	}
	if u.Host == "" {
		return nil, fmt.Errorf("%w: host is missing", ErrUnsafeURL)
	}
	// The allowed hosts are plain DNS names without a port. Comparing Host
	// with Hostname rejects "host:443", "host:" and IPv6 literals.
	if !strings.EqualFold(u.Host, u.Hostname()) {
		return nil, fmt.Errorf("%w: explicit ports are not allowed", ErrUnsafeURL)
	}
	for _, seg := range strings.Split(u.Path, "/") {
		if seg == "." || seg == ".." {
			return nil, fmt.Errorf("%w: dot segments are not allowed in the path", ErrUnsafeURL)
		}
	}
	for i := 0; i < len(u.Path); i++ {
		if u.Path[i] < 0x20 || u.Path[i] == 0x7f {
			return nil, fmt.Errorf("%w: control characters are not allowed in the path", ErrUnsafeURL)
		}
	}
	return u, nil
}
