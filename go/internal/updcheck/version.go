package updcheck

import (
	"fmt"
	"strings"
)

// semver is a parsed SemVer 2.0.0 version. Numeric identifiers are kept as
// canonical decimal strings (no leading zeros), so arbitrarily large numbers
// compare without integer overflow.
type semver struct {
	major, minor, patch string
	prerelease          []string // nil for a stable release
	build               string   // validated, but ignored for precedence
}

// CompareVersions compares two strict SemVer 2.0.0 versions and returns -1 if
// a < b, 0 if a == b and +1 if a > b.
//
// A leading "v", surrounding whitespace, missing components and leading zeros
// in numeric identifiers are rejected. Pre-release versions are understood and
// follow SemVer precedence (1.7.0-rc.1 < 1.7.0); build metadata is ignored
// (1.7.0+a == 1.7.0). The manifest itself only accepts stable X.Y.Z versions;
// CompareVersions is a little wider so an installed pre-release build can be
// compared with the published stable release.
func CompareVersions(a, b string) (int, error) {
	va, err := parseSemver(a)
	if err != nil {
		return 0, fmt.Errorf("%w: %v", ErrInvalidVersion, err)
	}
	vb, err := parseSemver(b)
	if err != nil {
		return 0, fmt.Errorf("%w: %v", ErrInvalidVersion, err)
	}
	return compareSemver(va, vb), nil
}

// parseStableSemver parses a release version: strict X.Y.Z with no pre-release
// or build metadata. Manifest versions and revoked_versions entries use this
// form because the stable channel only publishes final releases.
func parseStableSemver(s string) (semver, error) {
	v, err := parseSemver(s)
	if err != nil {
		return semver{}, err
	}
	if len(v.prerelease) > 0 || v.build != "" {
		return semver{}, fmt.Errorf("version %q must be a stable X.Y.Z release", s)
	}
	return v, nil
}

// parseSemver parses strict SemVer 2.0.0:
//
//	<major>.<minor>.<patch>[-<prerelease>][+<build>]
func parseSemver(version string) (semver, error) {
	var v semver
	if version == "" {
		return v, fmt.Errorf("version is empty")
	}
	s := version

	// Build metadata starts at the first '+'. Identifiers allow [0-9A-Za-z-],
	// so a second '+' is invalid.
	if i := strings.IndexByte(s, '+'); i >= 0 {
		build := s[i+1:]
		s = s[:i]
		if build == "" {
			return semver{}, fmt.Errorf("version %q has empty build metadata", version)
		}
		if strings.Contains(build, "+") {
			return semver{}, fmt.Errorf("version %q has malformed build metadata", version)
		}
		for _, id := range strings.Split(build, ".") {
			if !validSemverIdentifier(id) {
				return semver{}, fmt.Errorf("version %q has an invalid build metadata identifier", version)
			}
		}
		v.build = build
	}

	// Pre-release starts at the first '-' (after build metadata was removed).
	if i := strings.IndexByte(s, '-'); i >= 0 {
		pre := s[i+1:]
		s = s[:i]
		if pre == "" {
			return semver{}, fmt.Errorf("version %q has an empty pre-release section", version)
		}
		for _, id := range strings.Split(pre, ".") {
			if !validSemverIdentifier(id) {
				return semver{}, fmt.Errorf("version %q has an invalid pre-release identifier", version)
			}
			// Numeric pre-release identifiers must not have leading zeros.
			if isNumericIdentifier(id) && len(id) > 1 && id[0] == '0' {
				return semver{}, fmt.Errorf("version %q has a numeric pre-release identifier with a leading zero", version)
			}
			v.prerelease = append(v.prerelease, id)
		}
	}

	core := strings.Split(s, ".")
	if len(core) != 3 {
		return semver{}, fmt.Errorf("version %q must have the form MAJOR.MINOR.PATCH", version)
	}
	for _, part := range core {
		if !isNumericIdentifier(part) {
			return semver{}, fmt.Errorf("version %q must contain only numeric major.minor.patch components", version)
		}
		if len(part) > 1 && part[0] == '0' {
			return semver{}, fmt.Errorf("version %q has a leading zero in a numeric component", version)
		}
	}
	v.major, v.minor, v.patch = core[0], core[1], core[2]
	return v, nil
}

// isNumericIdentifier reports whether s is a non-empty string of ASCII digits.
func isNumericIdentifier(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// validSemverIdentifier reports whether s is a non-empty SemVer identifier:
// ASCII letters, digits and hyphens only.
func validSemverIdentifier(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= '0' && c <= '9':
		case c >= 'A' && c <= 'Z':
		case c >= 'a' && c <= 'z':
		case c == '-':
		default:
			return false
		}
	}
	return true
}

func compareSemver(a, b semver) int {
	if c := compareNumericIdentifiers(a.major, b.major); c != 0 {
		return c
	}
	if c := compareNumericIdentifiers(a.minor, b.minor); c != 0 {
		return c
	}
	if c := compareNumericIdentifiers(a.patch, b.patch); c != 0 {
		return c
	}
	return comparePrerelease(a.prerelease, b.prerelease)
}

// compareNumericIdentifiers compares canonical decimal strings (no leading
// zeros) of arbitrary length.
func compareNumericIdentifiers(a, b string) int {
	if len(a) != len(b) {
		if len(a) < len(b) {
			return -1
		}
		return 1
	}
	return strings.Compare(a, b)
}

func comparePrerelease(a, b []string) int {
	// A version without pre-release has higher precedence than one with it.
	if len(a) == 0 && len(b) == 0 {
		return 0
	}
	if len(a) == 0 {
		return 1
	}
	if len(b) == 0 {
		return -1
	}
	for i := 0; i < len(a) && i < len(b); i++ {
		an, bn := isNumericIdentifier(a[i]), isNumericIdentifier(b[i])
		switch {
		case an && bn:
			if c := compareNumericIdentifiers(a[i], b[i]); c != 0 {
				return c
			}
		case an:
			// Numeric identifiers always have lower precedence than
			// alphanumeric identifiers.
			return -1
		case bn:
			return 1
		default:
			if c := strings.Compare(a[i], b[i]); c != 0 {
				return c
			}
		}
	}
	switch {
	case len(a) < len(b):
		return -1
	case len(a) > len(b):
		return 1
	}
	return 0
}
