package updcheck

import (
	"errors"
	"testing"
)

func TestCompareVersionsOrdering(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"1.7.0", "1.6.0", 1},
		{"1.6.0", "1.7.0", -1},
		{"1.7.0", "1.7.0", 0},
		{"1.7.1", "1.7.0", 1},
		{"1.8.0", "1.7.9", 1},
		{"2.0.0", "1.99.99", 1},
		{"1.10.0", "1.9.9", 1},
		{"0.0.0", "0.0.1", -1},
		{"10.20.30", "10.20.29", 1},
		{"1.7.0", "0.9.9", 1},
		// Pre-release precedence per SemVer 2.0.0.
		{"1.7.0-rc.1", "1.7.0", -1},
		{"1.7.0", "1.7.0-rc.1", 1},
		{"1.7.0-alpha", "1.7.0-alpha.1", -1},
		{"1.7.0-alpha.1", "1.7.0-alpha.beta", -1},
		{"1.7.0-alpha.beta", "1.7.0-beta", -1},
		{"1.7.0-beta", "1.7.0-beta.2", -1},
		{"1.7.0-beta.2", "1.7.0-beta.11", -1},
		{"1.7.0-beta.11", "1.7.0-rc.1", -1},
		{"1.7.0-rc.1", "1.7.0-rc.1", 0},
		{"1.7.0-1", "1.7.0-alpha", -1},
		{"1.7.0-alpha", "1.7.0-1", 1},
		{"1.7.0-2", "1.7.0-10", -1},
		{"1.7.0-a", "1.7.0-b", -1},
		{"1.7.0-rc.1", "1.7.0-rc.2", -1},
		{"1.7.1-alpha", "1.7.0", 1},
		// Build metadata does not affect precedence.
		{"1.7.0+a", "1.7.0", 0},
		{"1.7.0", "1.7.0+b", 0},
		{"1.7.0+a", "1.7.0+b", 0},
		{"1.7.0-alpha+1", "1.7.0-alpha+2", 0},
		{"1.7.0-alpha", "1.7.0-alpha+1", 0},
		// Numeric identifiers are compared numerically, not as strings.
		{"1.999999999999999999999.0", "1.999999999999999999998.0", 1},
		{"999999999999999999999999.0.0", "999999999999999999999998.0.0", 1},
		{"1.0.0", "1.0.0-999999999999999999999", 1},
		{"1.7.0-rc.999999999999999999999", "1.7.0-rc.1000000000000000000000", -1},
	}
	for _, tc := range cases {
		got, err := CompareVersions(tc.a, tc.b)
		if err != nil {
			t.Errorf("CompareVersions(%q, %q) returned error: %v", tc.a, tc.b, err)
			continue
		}
		if got != tc.want {
			t.Errorf("CompareVersions(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
		// The comparison must be antisymmetric.
		rev, err := CompareVersions(tc.b, tc.a)
		if err != nil {
			t.Errorf("CompareVersions(%q, %q) returned error: %v", tc.b, tc.a, err)
			continue
		}
		if rev != -tc.want {
			t.Errorf("CompareVersions(%q, %q) = %d, want %d", tc.b, tc.a, rev, -tc.want)
		}
	}
}

func TestCompareVersionsAcceptsValidSemVerForms(t *testing.T) {
	valid := []string{
		"0.0.0",
		"1.0.0",
		"1.7.0",
		"10.20.30",
		"999999999999999999999.1.2",
		"1.7.0-0",
		"1.7.0-0.3.7",
		"1.7.0-x.7.z.92",
		"1.7.0-01a",
		"1.7.0--",
		"1.7.0+001",
		"1.7.0+20130313144700",
		"1.7.0-beta+exp.sha.5114f85",
	}
	for _, v := range valid {
		got, err := CompareVersions(v, v)
		if err != nil {
			t.Errorf("CompareVersions(%q, %q) returned error: %v", v, v, err)
			continue
		}
		if got != 0 {
			t.Errorf("CompareVersions(%q, %q) = %d, want 0", v, v, got)
		}
	}
}

func TestCompareVersionsRejectsInvalid(t *testing.T) {
	invalid := []string{
		"",
		" ",
		"1.7.0 ",
		" 1.7.0",
		"1.7.0\n",
		"v1.7.0",
		"V1.7.0",
		"1",
		"1.7",
		"1.7.0.0",
		"01.7.0",
		"1.07.0",
		"1.7.00",
		"1.7.x",
		"-1.7.0",
		"1.7.0-",
		"1.7.0+",
		"1.7.0-+",
		"1.7.0-.",
		"1.7.0-.alpha",
		"1.7.0-alpha.",
		"1.7.0-alpha..1",
		"1.7.0-01",
		"1.7.0-rc.01",
		"1.7.0+build..1",
		"1.7.0+build+more",
		"1.7.0+build_1",
		"1.7.0_1",
		"1.7.0-rc/1",
		"1.7.0-α",
		"１２.0.0",
	}
	for _, v := range invalid {
		if got, err := CompareVersions(v, "1.0.0"); err == nil {
			t.Errorf("CompareVersions(%q, %q) = %d, want error", v, "1.0.0", got)
		} else if !errors.Is(err, ErrInvalidVersion) {
			t.Errorf("CompareVersions(%q, %q) error %v does not wrap ErrInvalidVersion", v, "1.0.0", err)
		}
		if got, err := CompareVersions("1.0.0", v); err == nil {
			t.Errorf("CompareVersions(%q, %q) = %d, want error", "1.0.0", v, got)
		} else if !errors.Is(err, ErrInvalidVersion) {
			t.Errorf("CompareVersions(%q, %q) error %v does not wrap ErrInvalidVersion", "1.0.0", v, err)
		}
	}
}

func TestParseStableSemver(t *testing.T) {
	valid := []string{"0.0.0", "1.7.0", "10.20.30", "999999999999999999999.1.2"}
	for _, v := range valid {
		if _, err := parseStableSemver(v); err != nil {
			t.Errorf("parseStableSemver(%q) returned error: %v", v, err)
		}
	}
	invalid := []string{
		"", "v1.7.0", "1.7", "1.7.0.0", "01.7.0", "1.7.0-rc.1", "1.7.0+build",
		"1.7.0-0", "1.7.0 ", " 1.7.0",
	}
	for _, v := range invalid {
		if _, err := parseStableSemver(v); err == nil {
			t.Errorf("parseStableSemver(%q) succeeded, want error", v)
		}
	}
}
