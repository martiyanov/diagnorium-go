package updcheck

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"time"
)

// Check performs one synchronous update check. The GUI is expected to call it
// from a goroutine so the window stays responsive; Check itself never starts
// background work, retries, follows redirects or reads configuration from the
// environment, command line or settings.
//
// The order of the decision is fixed:
//
//  1. the installed version is listed in revoked_versions -> "revoked"
//     (even if it equals the published version; never "up_to_date");
//  2. status is "yanked" or the published version is revoked -> "withdrawn";
//  3. OSBuild > 0 and min_os_build > OSBuild -> "unsupported";
//  4. SemVer: published > installed -> "available"; otherwise "up_to_date"
//     (a published version older than the installed one is not an error and
//     never offers a downgrade).
//
// Transport failures (DNS, TCP, TLS, timeout, cancellation, body read errors)
// produce "offline". Invalid input, a non-200 HTTP status, an oversized body,
// broken JSON or an invalid manifest produce "error".
func Check(ctx context.Context, opts Options) Result {
	if ctx == nil {
		ctx = context.Background()
	}
	res := Result{InstalledVersion: opts.CurrentVersion}

	manifestURL := opts.ManifestURL
	if manifestURL == "" {
		manifestURL = DefaultManifestURL
	}
	if err := ValidateManifestURL(manifestURL); err != nil {
		return fail(res, StateError, err)
	}
	if _, err := parseSemver(opts.CurrentVersion); err != nil {
		return fail(res, StateError, fmt.Errorf("invalid installed version: %w", err))
	}
	if err := ctx.Err(); err != nil {
		return fail(res, StateOffline, fmt.Errorf("check canceled before the request: %w", err))
	}

	client := newHTTPClient(opts.Client)
	reqCtx, cancel := context.WithTimeout(ctx, requestTimeout(opts.Client))
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, manifestURL, nil)
	if err != nil {
		return fail(res, StateError, fmt.Errorf("cannot build request: %w", err))
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "Diagnorium/"+opts.CurrentVersion)

	resp, err := client.Do(req)
	if err != nil {
		return fail(res, StateOffline, fmt.Errorf("request failed: %w", err))
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fail(res, StateError, fmt.Errorf("unexpected HTTP status %d", resp.StatusCode))
	}
	if resp.ContentLength > MaxManifestBytes {
		return fail(res, StateError, fmt.Errorf("%w: Content-Length %d is larger than %d bytes", ErrManifestTooLarge, resp.ContentLength, MaxManifestBytes))
	}
	// Read at most MaxManifestBytes+1 bytes: enough to detect an oversized
	// body without consuming more than the limit from the network.
	body, err := io.ReadAll(io.LimitReader(resp.Body, MaxManifestBytes+1))
	if err != nil {
		return fail(res, StateOffline, fmt.Errorf("reading manifest failed: %w", err))
	}
	if len(body) > MaxManifestBytes {
		return fail(res, StateError, fmt.Errorf("%w: body is larger than %d bytes", ErrManifestTooLarge, MaxManifestBytes))
	}

	manifest, err := ParseAndValidate(body)
	if err != nil {
		return fail(res, StateError, err)
	}
	return evaluate(manifest, opts, res)
}

// fail fills the error/offline fields of res.
func fail(res Result, state string, err error) Result {
	res.State = state
	res.Message = err.Error()
	return res
}

// newHTTPClient returns a private copy of base with redirect following
// disabled. base is never modified.
func newHTTPClient(base *http.Client) *http.Client {
	var client http.Client
	if base != nil {
		client = *base
	}
	// The total duration is enforced by the request context below; clearing
	// the client timeout keeps a copied client untouched and avoids relying on
	// two independent timers.
	client.Timeout = 0
	// Never follow redirects, even if the caller supplied a custom policy.
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		return http.ErrUseLastResponse
	}
	return &client
}

// requestTimeout returns the overall budget for one check: DefaultTimeout,
// unless the caller's client already has a smaller positive timeout.
func requestTimeout(base *http.Client) time.Duration {
	if base != nil && base.Timeout > 0 && base.Timeout < DefaultTimeout {
		return base.Timeout
	}
	return DefaultTimeout
}

func evaluate(m Manifest, opts Options, res Result) Result {
	res.LatestVersion = m.Version
	res.ReleaseDate = m.ReleaseDate
	res.MinOSBuild = m.MinOSBuild

	// 1. The installed version is revoked. This must come before any version
	// comparison, otherwise an equal or older revoked version would be
	// reported as "up_to_date".
	for _, revoked := range m.RevokedVersions {
		if versionsEqual(opts.CurrentVersion, revoked) {
			res.State = StateRevoked
			res.Message = fmt.Sprintf("installed version %s is revoked", opts.CurrentVersion)
			return res
		}
	}

	// 2. The published release is withdrawn: either the manifest is marked
	// yanked or its version is listed in revoked_versions.
	latestRevoked := false
	for _, revoked := range m.RevokedVersions {
		if versionsEqual(m.Version, revoked) {
			latestRevoked = true
			break
		}
	}
	if m.Status == StatusYanked || latestRevoked {
		res.State = StateWithdrawn
		switch {
		case m.Status == StatusYanked && latestRevoked:
			res.Message = fmt.Sprintf("release %s is withdrawn: status is %s and the version is revoked", m.Version, StatusYanked)
		case m.Status == StatusYanked:
			res.Message = fmt.Sprintf("release %s is withdrawn: status is %s", m.Version, StatusYanked)
		default:
			res.Message = fmt.Sprintf("release %s is withdrawn: the version is revoked", m.Version)
		}
		return res
	}

	// 3. The installed Windows build is known and below min_os_build.
	if opts.OSBuild > 0 && m.MinOSBuild > opts.OSBuild {
		res.State = StateUnsupported
		res.Message = fmt.Sprintf("Windows build %d is below the minimum supported build %d", opts.OSBuild, m.MinOSBuild)
		return res
	}

	// 4. Compare the published version with the installed one. A newer
	// installed version is never offered a downgrade.
	cmp, err := CompareVersions(m.Version, opts.CurrentVersion)
	if err != nil {
		// Both versions were validated before, so this is unreachable in
		// practice; report it as an error instead of guessing.
		res.State = StateError
		res.Message = err.Error()
		return res
	}
	switch {
	case cmp > 0:
		res.State = StateAvailable
		res.Message = fmt.Sprintf("version %s is available; installed version is %s", m.Version, opts.CurrentVersion)
	case cmp == 0:
		res.State = StateUpToDate
		res.Message = fmt.Sprintf("installed version %s is up to date", opts.CurrentVersion)
	default:
		res.State = StateUpToDate
		res.Message = fmt.Sprintf("installed version %s is newer than published version %s; no downgrade is offered", opts.CurrentVersion, m.Version)
	}
	return res
}

// versionsEqual compares two already validated SemVer versions by precedence;
// build metadata is ignored, so 1.7.0+build matches 1.7.0.
func versionsEqual(a, b string) bool {
	c, err := CompareVersions(a, b)
	return err == nil && c == 0
}
