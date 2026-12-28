package updcheck

import (
	"errors"
	"strings"
	"testing"
)

func TestParseAndValidateValidManifest(t *testing.T) {
	m, err := ParseAndValidate(manifestJSON(t, nil))
	if err != nil {
		t.Fatalf("ParseAndValidate(valid) returned error: %v", err)
	}
	if m.SchemaVersion != 1 {
		t.Errorf("SchemaVersion = %d, want 1", m.SchemaVersion)
	}
	if m.Version != testLatestVersion {
		t.Errorf("Version = %q, want %q", m.Version, testLatestVersion)
	}
	if m.ReleaseDate != testReleaseDate {
		t.Errorf("ReleaseDate = %q, want %q", m.ReleaseDate, testReleaseDate)
	}
	if m.Channel != "stable" {
		t.Errorf("Channel = %q, want stable", m.Channel)
	}
	if m.Status != StatusActive {
		t.Errorf("Status = %q, want %q", m.Status, StatusActive)
	}
	if m.MinOSBuild != testMinOSBuild {
		t.Errorf("MinOSBuild = %d, want %d", m.MinOSBuild, testMinOSBuild)
	}
	if m.Architecture != "amd64" {
		t.Errorf("Architecture = %q, want amd64", m.Architecture)
	}
	if m.DownloadPage != "https://diagnorium.ru/download/" {
		t.Errorf("DownloadPage = %q", m.DownloadPage)
	}
	if m.NotesURL != "https://github.com/martiyanov/diagnorium-go/releases/tag/v1.7.0" {
		t.Errorf("NotesURL = %q", m.NotesURL)
	}
	if m.RevokedVersions == nil || len(m.RevokedVersions) != 0 {
		t.Errorf("RevokedVersions = %#v, want empty non-nil slice", m.RevokedVersions)
	}
	if len(m.Artifacts) != 3 {
		t.Fatalf("len(Artifacts) = %d, want 3", len(m.Artifacts))
	}
	want := map[string]Artifact{
		ArtifactEXE: {
			URL:    "https://diagnorium.ru/download/Diagnorium.exe",
			Size:   13_315_072,
			SHA256: testSHA("a"),
		},
		ArtifactZIP: {
			URL:    "https://diagnorium.ru/download/Diagnorium-1.7.0-win-x64.zip",
			Size:   5_379_577,
			SHA256: testSHA("b"),
		},
		ArtifactCLI: {
			URL:    "https://github.com/martiyanov/diagnorium-go/releases/download/v1.7.0/diagnorium-cli-1.7.0-win-x64.exe",
			Size:   10_129_920,
			SHA256: testSHA("c"),
		},
	}
	for name, w := range want {
		got, ok := m.Artifacts[name]
		if !ok {
			t.Errorf("missing artifact %q", name)
			continue
		}
		if got != w {
			t.Errorf("artifact %q = %+v, want %+v", name, got, w)
		}
	}
}

func TestParseAndValidateAcceptsForwardCompatibleManifest(t *testing.T) {
	m := validManifestMap()
	// Unknown top-level fields, including nested data, are ignored.
	m["future_field"] = map[string]any{"nested": []any{1, 2, 3}, "enabled": true}
	m["published_at"] = "2026-12-28T12:00:00Z"
	m["release_notes_format"] = "markdown"
	m["revoked_versions"] = []string{"1.6.0", "1.6.0", "1.5.4"}
	arts := m["artifacts"].(map[string]any)
	// An unknown artifact key is dropped, not validated and not exposed.
	arts["msi"] = map[string]any{"url": "https://evil.example/x.msi", "size": -1, "sha256": "nope"}
	// Unknown fields inside a known artifact are ignored; uppercase SHA-256 is
	// accepted and normalized to lowercase.
	exe := arts["exe"].(map[string]any)
	exe["label"] = "portable"
	exe["sha256"] = strings.ToUpper(testSHA("a"))

	got, err := ParseAndValidate(manifestJSON(t, func(target map[string]any) {
		for k, v := range m {
			target[k] = v
		}
	}))
	if err != nil {
		t.Fatalf("ParseAndValidate(forward-compatible) returned error: %v", err)
	}
	if len(got.Artifacts) != 3 {
		t.Errorf("len(Artifacts) = %d, want 3 (unknown artifact keys must be dropped)", len(got.Artifacts))
	}
	if _, ok := got.Artifacts["msi"]; ok {
		t.Error("unknown artifact msi must not be exposed")
	}
	if got.Artifacts[ArtifactEXE].SHA256 != testSHA("a") {
		t.Errorf("exe sha256 = %q, want normalized lowercase %q", got.Artifacts[ArtifactEXE].SHA256, testSHA("a"))
	}
	if len(got.RevokedVersions) != 3 {
		t.Errorf("RevokedVersions = %#v, want 3 entries (duplicates kept)", got.RevokedVersions)
	}
}

func TestParseAndValidateAcceptsOfficialURLHosts(t *testing.T) {
	cases := []struct {
		name     string
		pageURL  string
		notesURL string
		exeURL   string
	}{
		{
			name:     "diagnorium.com download page",
			pageURL:  "https://diagnorium.com/download/",
			notesURL: "https://github.com/martiyanov/diagnorium-go/releases/tag/v1.7.0",
			exeURL:   "https://diagnorium.com/download/Diagnorium.exe",
		},
		{
			name:     "github repo root variant",
			pageURL:  "https://github.com/martiyanov/diagnorium-go",
			notesURL: "https://github.com/martiyanov/diagnorium-go/releases/tag/v1.7.0",
			exeURL:   "https://diagnorium.ru/download/Diagnorium.exe",
		},
		{
			name:     "query string on official host",
			pageURL:  "https://diagnorium.ru/download/?utm_source=app",
			notesURL: "https://github.com/martiyanov/diagnorium-go/releases/tag/v1.7.0?foo=bar",
			exeURL:   "https://diagnorium.ru/download/Diagnorium.exe",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ParseAndValidate(manifestJSON(t, func(m map[string]any) {
				m["download_page"] = tc.pageURL
				m["notes_url"] = tc.notesURL
				setArtifact(m, ArtifactEXE, "url", tc.exeURL)
			}))
			if err != nil {
				t.Fatalf("ParseAndValidate returned error: %v", err)
			}
		})
	}
}

func TestParseAndValidateAcceptsEdgeValues(t *testing.T) {
	validDates := []string{"2026-12-28", "2028-02-29", "2000-01-01", "2999-12-31"}
	for _, date := range validDates {
		_, err := ParseAndValidate(manifestJSON(t, func(m map[string]any) {
			m["release_date"] = date
		}))
		if err != nil {
			t.Errorf("release_date %q rejected: %v", date, err)
		}
	}

	for _, minBuild := range []int{0, 1, 19045, 999999} {
		_, err := ParseAndValidate(manifestJSON(t, func(m map[string]any) {
			m["min_os_build"] = minBuild
		}))
		if err != nil {
			t.Errorf("min_os_build %d rejected: %v", minBuild, err)
		}
	}

	_, err := ParseAndValidate(manifestJSON(t, func(m map[string]any) {
		m["status"] = StatusYanked
		m["revoked_versions"] = []string{"1.6.0", "1.6.1"}
	}))
	if err != nil {
		t.Fatalf("yanked manifest with revoked versions rejected: %v", err)
	}
}

var requiredManifestFields = []string{
	"schema_version", "version", "release_date", "channel", "status",
	"min_os_build", "architecture", "download_page", "notes_url",
	"artifacts", "revoked_versions",
}

func TestParseAndValidateRejectsMissingAndNullFields(t *testing.T) {
	for _, field := range requiredManifestFields {
		t.Run("missing "+field, func(t *testing.T) {
			_, err := ParseAndValidate(manifestJSON(t, func(m map[string]any) {
				delete(m, field)
			}))
			if err == nil {
				t.Fatalf("missing %q accepted, want error", field)
			}
			if !errors.Is(err, ErrInvalidManifest) {
				t.Errorf("error %v does not wrap ErrInvalidManifest", err)
			}
		})
		t.Run("null "+field, func(t *testing.T) {
			_, err := ParseAndValidate(manifestJSON(t, func(m map[string]any) {
				m[field] = nil
			}))
			if err == nil {
				t.Fatalf("null %q accepted, want error", field)
			}
			if !errors.Is(err, ErrInvalidManifest) {
				t.Errorf("error %v does not wrap ErrInvalidManifest", err)
			}
		})
	}
}

func TestParseAndValidateRejectsInvalidScalars(t *testing.T) {
	cases := []struct {
		name  string
		field string
		value any
	}{
		// schema_version
		{"schema 0", "schema_version", 0},
		{"schema 2", "schema_version", 2},
		{"schema -1", "schema_version", -1},
		{"schema string", "schema_version", "1"},
		{"schema fraction", "schema_version", 1.5},
		{"schema bool", "schema_version", true},
		// version (manifest requires stable X.Y.Z)
		{"version empty", "version", ""},
		{"version leading v", "version", "v1.7.0"},
		{"version missing patch", "version", "1.7"},
		{"version four parts", "version", "1.7.0.0"},
		{"version prerelease", "version", "1.7.0-rc.1"},
		{"version build metadata", "version", "1.7.0+build"},
		{"version leading zero major", "version", "01.7.0"},
		{"version leading zero minor", "version", "1.07.0"},
		{"version trailing space", "version", "1.7.0 "},
		{"version leading space", "version", " 1.7.0"},
		{"version non-numeric", "version", "1.7.x"},
		{"version number", "version", 17},
		{"version bool", "version", true},
		{"version array", "version", []string{"1.7.0"}},
		// release_date
		{"date empty", "release_date", ""},
		{"date whitespace", "release_date", " "},
		{"date dotted", "release_date", "28.12.2026"},
		{"date with time", "release_date", "2026-12-28T00:00:00Z"},
		{"date short parts", "release_date", "2026-2-3"},
		{"date month 13", "release_date", "2026-13-01"},
		{"date month 00", "release_date", "2026-00-10"},
		{"date day 32", "release_date", "2026-12-32"},
		{"date non-leap feb 29", "release_date", "2026-02-29"},
		{"date trailing space", "release_date", "2026-12-28 "},
		{"date number", "release_date", 20261228},
		{"date bool", "release_date", true},
		// channel
		{"channel empty", "channel", ""},
		{"channel beta", "channel", "beta"},
		{"channel capital", "channel", "Stable"},
		{"channel nightly", "channel", "nightly"},
		{"channel number", "channel", 1},
		// status
		{"status empty", "status", ""},
		{"status capital", "status", "Active"},
		{"status deprecated", "status", "deprecated"},
		{"status withdrawn", "status", "withdrawn"},
		{"status revoked", "status", "revoked"},
		{"status bool", "status", true},
		// min_os_build
		{"min build -1", "min_os_build", -1},
		{"min build string", "min_os_build", "19045"},
		{"min build float", "min_os_build", 19045.5},
		{"min build bool", "min_os_build", true},
		{"min build array", "min_os_build", []int{19045}},
		// architecture
		{"arch empty", "architecture", ""},
		{"arch arm64", "architecture", "arm64"},
		{"arch x64", "architecture", "x64"},
		{"arch upper", "architecture", "AMD64"},
		{"arch trailing space", "architecture", "amd64 "},
		{"arch number", "architecture", 64},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ParseAndValidate(manifestJSON(t, func(m map[string]any) {
				m[tc.field] = tc.value
			}))
			if err == nil {
				t.Fatalf("%s=%v accepted, want error", tc.field, tc.value)
			}
			if !errors.Is(err, ErrInvalidManifest) {
				t.Errorf("error %v does not wrap ErrInvalidManifest", err)
			}
		})
	}
}

func TestParseAndValidateRejectsUnsafeURLs(t *testing.T) {
	unsafe := []string{
		"",
		"http://diagnorium.ru/download/",
		"https://evil.example/download/",
		"https://diagnorium.ru.evil.example/download/",
		"https://diagnorium.com.evil.example/download/",
		"https://user:pass@diagnorium.ru/download/",
		"https://diagnorium.ru:8443/download/",
		"https://diagnorium.ru/download/#fragment",
		"https://github.com/other/diagnorium-go/releases/tag/v1.7.0",
		"https://github.com/martiyanov/diagnorium-go-evil/releases/tag/v1.7.0",
		"https://raw.githubusercontent.com/martiyanov/diagnorium-go/main/stable.json",
		"javascript:alert(1)",
		"data:text/html,<script>alert(1)</script>",
		"//diagnorium.ru/download/",
		"https://diagnorium.ru/download/../admin/",
	}
	fields := []string{"download_page", "notes_url"}
	for _, field := range fields {
		for _, raw := range unsafe {
			t.Run(field+" "+raw, func(t *testing.T) {
				_, err := ParseAndValidate(manifestJSON(t, func(m map[string]any) {
					m[field] = raw
				}))
				if err == nil {
					t.Fatalf("%s=%q accepted, want error", field, raw)
				}
				if !errors.Is(err, ErrInvalidManifest) || !errors.Is(err, ErrUnsafeURL) {
					t.Errorf("error %v must wrap both ErrInvalidManifest and ErrUnsafeURL", err)
				}
			})
		}
	}
	for _, name := range []string{ArtifactEXE, ArtifactZIP, ArtifactCLI} {
		for _, raw := range unsafe {
			t.Run("artifact "+name+" "+raw, func(t *testing.T) {
				_, err := ParseAndValidate(manifestJSON(t, func(m map[string]any) {
					setArtifact(m, name, "url", raw)
				}))
				if err == nil {
					t.Fatalf("artifacts.%s.url=%q accepted, want error", name, raw)
				}
				if !errors.Is(err, ErrInvalidManifest) || !errors.Is(err, ErrUnsafeURL) {
					t.Errorf("error %v must wrap both ErrInvalidManifest and ErrUnsafeURL", err)
				}
			})
		}
	}
}

func TestParseAndValidateRejectsBadArtifacts(t *testing.T) {
	t.Run("artifacts not an object", func(t *testing.T) {
		for _, value := range []any{[]any{}, "artifacts", 1, true} {
			_, err := ParseAndValidate(manifestJSON(t, func(m map[string]any) {
				m["artifacts"] = value
			}))
			if err == nil {
				t.Errorf("artifacts=%v accepted, want error", value)
			}
		}
	})
	t.Run("artifacts empty", func(t *testing.T) {
		_, err := ParseAndValidate(manifestJSON(t, func(m map[string]any) {
			m["artifacts"] = map[string]any{}
		}))
		if err == nil || !errors.Is(err, ErrInvalidManifest) {
			t.Fatalf("empty artifacts: err = %v, want ErrInvalidManifest", err)
		}
	})
	for _, name := range []string{ArtifactEXE, ArtifactZIP, ArtifactCLI} {
		t.Run("missing "+name, func(t *testing.T) {
			_, err := ParseAndValidate(manifestJSON(t, func(m map[string]any) {
				delete(m["artifacts"].(map[string]any), name)
			}))
			if err == nil || !errors.Is(err, ErrInvalidManifest) {
				t.Fatalf("missing artifact %q: err = %v, want ErrInvalidManifest", name, err)
			}
		})
		t.Run("null "+name, func(t *testing.T) {
			_, err := ParseAndValidate(manifestJSON(t, func(m map[string]any) {
				m["artifacts"].(map[string]any)[name] = nil
			}))
			if err == nil || !errors.Is(err, ErrInvalidManifest) {
				t.Fatalf("null artifact %q: err = %v, want ErrInvalidManifest", name, err)
			}
		})
		t.Run("non-object "+name, func(t *testing.T) {
			for _, value := range []any{"x", []any{}, 1, true} {
				_, err := ParseAndValidate(manifestJSON(t, func(m map[string]any) {
					m["artifacts"].(map[string]any)[name] = value
				}))
				if err == nil {
					t.Errorf("artifact %q=%v accepted, want error", name, value)
				}
			}
		})
		for _, field := range []string{"url", "size", "sha256"} {
			t.Run("missing "+name+"."+field, func(t *testing.T) {
				_, err := ParseAndValidate(manifestJSON(t, func(m map[string]any) {
					deleteArtifactField(m, name, field)
				}))
				if err == nil || !errors.Is(err, ErrInvalidManifest) {
					t.Fatalf("missing artifacts.%s.%s: err = %v, want ErrInvalidManifest", name, field, err)
				}
			})
			t.Run("null "+name+"."+field, func(t *testing.T) {
				_, err := ParseAndValidate(manifestJSON(t, func(m map[string]any) {
					setArtifact(m, name, field, nil)
				}))
				if err == nil || !errors.Is(err, ErrInvalidManifest) {
					t.Fatalf("null artifacts.%s.%s: err = %v, want ErrInvalidManifest", name, field, err)
				}
			})
		}
		t.Run("bad size "+name, func(t *testing.T) {
			for _, value := range []any{int64(0), int64(-1), "123", 1.5, true, []any{1}} {
				_, err := ParseAndValidate(manifestJSON(t, func(m map[string]any) {
					setArtifact(m, name, "size", value)
				}))
				if err == nil {
					t.Errorf("artifacts.%s.size=%v accepted, want error", name, value)
				}
			}
		})
		t.Run("bad sha "+name, func(t *testing.T) {
			bad := []any{
				"",
				strings.Repeat("a", 63),
				strings.Repeat("a", 65),
				strings.Repeat("g", 64),
				" " + strings.Repeat("a", 63),
				strings.Repeat("a", 63) + " ",
				strings.Repeat("a", 32) + "-" + strings.Repeat("a", 31),
				123,
				true,
			}
			for _, value := range bad {
				_, err := ParseAndValidate(manifestJSON(t, func(m map[string]any) {
					setArtifact(m, name, "sha256", value)
				}))
				if err == nil {
					t.Errorf("artifacts.%s.sha256=%v accepted, want error", name, value)
				}
			}
		})
	}

	t.Run("bad artifact URL type", func(t *testing.T) {
		_, err := ParseAndValidate(manifestJSON(t, func(m map[string]any) {
			setArtifact(m, ArtifactEXE, "url", 123)
		}))
		if err == nil || !errors.Is(err, ErrInvalidManifest) {
			t.Fatalf("non-string artifact URL: err = %v, want ErrInvalidManifest", err)
		}
	})

	t.Run("valid size boundary", func(t *testing.T) {
		for _, size := range []int64{1, 13_315_072, 1 << 40} {
			_, err := ParseAndValidate(manifestJSON(t, func(m map[string]any) {
				setArtifact(m, ArtifactZIP, "size", size)
			}))
			if err != nil {
				t.Errorf("size %d rejected: %v", size, err)
			}
		}
	})
}

func TestParseAndValidateRejectsBadRevokedVersions(t *testing.T) {
	bad := []struct {
		name  string
		value any
	}{
		{"string", "1.6.0"},
		{"object", map[string]any{}},
		{"number", 1},
		{"bool", true},
		{"short version", []string{"1.6"}},
		{"leading v", []string{"v1.6.0"}},
		{"prerelease", []string{"1.6.0-rc.1"}},
		{"build metadata", []string{"1.6.0+build"}},
		{"leading zero", []string{"01.6.0"}},
		{"empty entry", []string{"1.6.0", ""}},
		{"null entry", []any{"1.6.0", nil}},
		{"number entry", []any{1}},
		{"bool entry", []any{true}},
		{"nested array entry", []any{[]string{"1.6.0"}}},
	}
	for _, tc := range bad {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ParseAndValidate(manifestJSON(t, func(m map[string]any) {
				m["revoked_versions"] = tc.value
			}))
			if err == nil {
				t.Fatalf("revoked_versions=%v accepted, want error", tc.value)
			}
			if !errors.Is(err, ErrInvalidManifest) {
				t.Errorf("error %v does not wrap ErrInvalidManifest", err)
			}
		})
	}

	t.Run("duplicates accepted", func(t *testing.T) {
		m, err := ParseAndValidate(manifestJSON(t, func(m map[string]any) {
			m["revoked_versions"] = []string{"1.6.0", "1.6.0", "1.6.1", "1.6.0"}
		}))
		if err != nil {
			t.Fatalf("duplicate revoked versions rejected: %v", err)
		}
		if len(m.RevokedVersions) != 4 {
			t.Errorf("len(RevokedVersions) = %d, want 4", len(m.RevokedVersions))
		}
	})
}

func TestParseAndValidateRejectsMalformedBodies(t *testing.T) {
	rawCases := []struct {
		name string
		raw  string
	}{
		{"empty", ""},
		{"whitespace only", "   \n\t "},
		{"open brace", "{"},
		{"trailing comma", `{"schema_version":1,}`},
		{"trailing garbage", string(manifestJSON(t, nil)) + " trailing"},
		{"concatenated objects", string(manifestJSON(t, nil)) + "{}"},
		{"html", "<html><body><script>alert(1)</script></body></html>"},
		{"json null", "null"},
		{"json array", "[]"},
		{"json string", `"manifest"`},
		{"json number", "123"},
		{"json bool", "true"},
		{"utf8 bom", "\ufeff" + string(manifestJSON(t, nil))},
		{"empty object", "{}"},
	}
	for _, tc := range rawCases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ParseAndValidate([]byte(tc.raw))
			if err == nil {
				t.Fatalf("ParseAndValidate(%q) succeeded, want error", tc.name)
			}
			if !errors.Is(err, ErrInvalidManifest) {
				t.Errorf("error %v does not wrap ErrInvalidManifest", err)
			}
		})
	}

	t.Run("duplicate top-level keys use the last value", func(t *testing.T) {
		base := string(manifestJSON(t, nil))
		dup := strings.Replace(base, `"schema_version":1`, `"schema_version":1,"schema_version":1`, 1)
		if dup == base {
			t.Fatal("test setup: schema_version not found in marshalled manifest")
		}
		if _, err := ParseAndValidate([]byte(dup)); err != nil {
			t.Errorf("duplicate identical schema_version rejected: %v", err)
		}
		bad := strings.Replace(base, `"version":"1.7.0"`, `"version":"1.7.0","version":"not-a-version"`, 1)
		if bad == base {
			t.Fatal("test setup: version not found in marshalled manifest")
		}
		if _, err := ParseAndValidate([]byte(bad)); err == nil {
			t.Error("duplicate version with invalid last value accepted, want error")
		}
	})
}

// TestParseAndValidateRejectsNonIntegerNumbers checks JSON numbers written in
// float or exponent form. Go's json.Marshal writes whole float64 values
// without a decimal point, so these cases use raw JSON.
func TestParseAndValidateRejectsNonIntegerNumbers(t *testing.T) {
	base := string(manifestJSON(t, nil))
	cases := []struct {
		name     string
		old, new string
	}{
		{"schema_version 1.0", `"schema_version":1`, `"schema_version":1.0`},
		{"schema_version 1e0", `"schema_version":1`, `"schema_version":1e0`},
		{"min_os_build 19045.0", `"min_os_build":19045`, `"min_os_build":19045.0`},
		{"min_os_build exponent", `"min_os_build":19045`, `"min_os_build":1.9045e4`},
		{"artifact size 13315072.0", `"size":13315072`, `"size":13315072.0`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw := strings.Replace(base, tc.old, tc.new, 1)
			if raw == base {
				t.Fatalf("test setup: %q not found in marshalled manifest", tc.old)
			}
			if _, err := ParseAndValidate([]byte(raw)); err == nil {
				t.Fatalf("manifest with %s accepted, want error", tc.new)
			} else if !errors.Is(err, ErrInvalidManifest) {
				t.Errorf("error %v does not wrap ErrInvalidManifest", err)
			}
		})
	}
}

func TestParseAndValidateDoesNotModifyInput(t *testing.T) {
	data := manifestJSON(t, nil)
	original := string(data)
	if _, err := ParseAndValidate(data); err != nil {
		t.Fatalf("ParseAndValidate returned error: %v", err)
	}
	if string(data) != original {
		t.Error("ParseAndValidate modified the input slice")
	}
}
