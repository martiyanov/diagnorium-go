package updcheck

import (
	"bytes"
	"encoding/json"
	"fmt"
	"time"
)

// ParseAndValidate strictly validates a release manifest and returns it in
// canonical form.
//
// Validation rules:
//   - the body must be a JSON object and a valid manifest for schema_version 1;
//   - version is a stable SemVer X.Y.Z (no leading "v", no pre-release or build
//     metadata);
//   - release_date is a non-empty real calendar date in YYYY-MM-DD form;
//   - channel is "stable"; status is "active" or "yanked";
//   - min_os_build >= 0; architecture is "amd64";
//   - download_page and notes_url are HTTPS URLs on an official host
//     (diagnorium.ru, diagnorium.com, or github.com/martiyanov/diagnorium-go);
//   - artifacts contains exe, zip and cli; each has an official HTTPS URL,
//     size > 0 and a 64-character hex SHA-256 (normalized to lowercase);
//   - revoked_versions is an array of stable SemVer X.Y.Z strings; duplicate
//     entries are allowed.
//
// Unknown fields are ignored for forward compatibility and unknown artifact
// keys are dropped. Required fields must be present and non-null. The function
// executes nothing and interprets no field as HTML, script or a command.
// Errors wrap ErrInvalidManifest (and, for URL fields, ErrUnsafeURL).
func ParseAndValidate(data []byte) (Manifest, error) {
	var m Manifest
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return m, fmt.Errorf("%w: body is empty", ErrInvalidManifest)
	}
	if trimmed[0] != '{' {
		return m, fmt.Errorf("%w: top-level JSON value must be an object", ErrInvalidManifest)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &fields); err != nil {
		return m, fmt.Errorf("%w: malformed JSON", ErrInvalidManifest)
	}
	if fields == nil {
		return m, fmt.Errorf("%w: top-level JSON value must be an object", ErrInvalidManifest)
	}

	raw, err := requiredField(fields, "schema_version", "schema_version")
	if err != nil {
		return m, err
	}
	schemaVersion, err := decodeInt(raw, "schema_version")
	if err != nil {
		return m, err
	}
	if schemaVersion != ManifestSchemaVersion {
		return m, fmt.Errorf("%w: schema_version must be %d, got %d", ErrInvalidManifest, ManifestSchemaVersion, schemaVersion)
	}

	raw, err = requiredField(fields, "version", "version")
	if err != nil {
		return m, err
	}
	version, err := decodeString(raw, "version")
	if err != nil {
		return m, err
	}
	if _, err := parseStableSemver(version); err != nil {
		return m, fmt.Errorf("%w: version: %w", ErrInvalidManifest, err)
	}

	raw, err = requiredField(fields, "release_date", "release_date")
	if err != nil {
		return m, err
	}
	releaseDate, err := decodeString(raw, "release_date")
	if err != nil {
		return m, err
	}
	if err := validateReleaseDate(releaseDate); err != nil {
		return m, fmt.Errorf("%w: %v", ErrInvalidManifest, err)
	}

	raw, err = requiredField(fields, "channel", "channel")
	if err != nil {
		return m, err
	}
	channel, err := decodeString(raw, "channel")
	if err != nil {
		return m, err
	}
	if channel != ManifestChannel {
		return m, fmt.Errorf("%w: channel must be %q, got %q", ErrInvalidManifest, ManifestChannel, channel)
	}

	raw, err = requiredField(fields, "status", "status")
	if err != nil {
		return m, err
	}
	status, err := decodeString(raw, "status")
	if err != nil {
		return m, err
	}
	if status != StatusActive && status != StatusYanked {
		return m, fmt.Errorf("%w: status must be %q or %q, got %q", ErrInvalidManifest, StatusActive, StatusYanked, status)
	}

	raw, err = requiredField(fields, "min_os_build", "min_os_build")
	if err != nil {
		return m, err
	}
	minOSBuild, err := decodeInt(raw, "min_os_build")
	if err != nil {
		return m, err
	}
	if minOSBuild < 0 {
		return m, fmt.Errorf("%w: min_os_build must not be negative", ErrInvalidManifest)
	}

	raw, err = requiredField(fields, "architecture", "architecture")
	if err != nil {
		return m, err
	}
	architecture, err := decodeString(raw, "architecture")
	if err != nil {
		return m, err
	}
	if architecture != "amd64" {
		return m, fmt.Errorf("%w: architecture must be %q, got %q", ErrInvalidManifest, "amd64", architecture)
	}

	raw, err = requiredField(fields, "download_page", "download_page")
	if err != nil {
		return m, err
	}
	downloadPage, err := decodeString(raw, "download_page")
	if err != nil {
		return m, err
	}
	if err := validateOfficialURL(downloadPage); err != nil {
		return m, fmt.Errorf("%w: download_page: %w", ErrInvalidManifest, err)
	}

	raw, err = requiredField(fields, "notes_url", "notes_url")
	if err != nil {
		return m, err
	}
	notesURL, err := decodeString(raw, "notes_url")
	if err != nil {
		return m, err
	}
	if err := validateOfficialURL(notesURL); err != nil {
		return m, fmt.Errorf("%w: notes_url: %w", ErrInvalidManifest, err)
	}

	raw, err = requiredField(fields, "artifacts", "artifacts")
	if err != nil {
		return m, err
	}
	artifactFields, err := decodeObject(raw, "artifacts")
	if err != nil {
		return m, err
	}
	artifacts := make(map[string]Artifact, 3)
	for _, name := range []string{ArtifactEXE, ArtifactZIP, ArtifactCLI} {
		artifactRaw, ok := artifactFields[name]
		if !ok {
			return m, fmt.Errorf("%w: artifacts.%s is required", ErrInvalidManifest, name)
		}
		if isJSONNull(artifactRaw) {
			return m, fmt.Errorf("%w: artifacts.%s must not be null", ErrInvalidManifest, name)
		}
		entry, err := decodeObject(artifactRaw, "artifacts."+name)
		if err != nil {
			return m, err
		}
		artifact, err := parseArtifact(entry, name)
		if err != nil {
			return m, err
		}
		artifacts[name] = artifact
	}

	raw, err = requiredField(fields, "revoked_versions", "revoked_versions")
	if err != nil {
		return m, err
	}
	revoked, err := decodeStringSlice(raw, "revoked_versions")
	if err != nil {
		return m, err
	}
	for i, entry := range revoked {
		if _, err := parseStableSemver(entry); err != nil {
			return m, fmt.Errorf("%w: revoked_versions[%d]: %w", ErrInvalidManifest, i, err)
		}
	}
	if revoked == nil {
		revoked = []string{}
	}

	m = Manifest{
		SchemaVersion:   schemaVersion,
		Version:         version,
		ReleaseDate:     releaseDate,
		Channel:         channel,
		Status:          status,
		MinOSBuild:      minOSBuild,
		Architecture:    architecture,
		DownloadPage:    downloadPage,
		NotesURL:        notesURL,
		Artifacts:       artifacts,
		RevokedVersions: revoked,
	}
	return m, nil
}

func parseArtifact(fields map[string]json.RawMessage, name string) (Artifact, error) {
	var a Artifact
	prefix := "artifacts." + name

	raw, err := requiredField(fields, "url", prefix+".url")
	if err != nil {
		return a, err
	}
	a.URL, err = decodeString(raw, prefix+".url")
	if err != nil {
		return a, err
	}
	if err := validateOfficialURL(a.URL); err != nil {
		return Artifact{}, fmt.Errorf("%w: %s.url: %w", ErrInvalidManifest, prefix, err)
	}

	raw, err = requiredField(fields, "size", prefix+".size")
	if err != nil {
		return a, err
	}
	a.Size, err = decodeInt64(raw, prefix+".size")
	if err != nil {
		return a, err
	}
	if a.Size <= 0 {
		return Artifact{}, fmt.Errorf("%w: %s.size must be greater than zero", ErrInvalidManifest, prefix)
	}

	raw, err = requiredField(fields, "sha256", prefix+".sha256")
	if err != nil {
		return a, err
	}
	sha, err := decodeString(raw, prefix+".sha256")
	if err != nil {
		return a, err
	}
	normalized, ok := normalizeSHA256(sha)
	if !ok {
		return Artifact{}, fmt.Errorf("%w: %s.sha256 must be 64 hexadecimal characters", ErrInvalidManifest, prefix)
	}
	a.SHA256 = normalized
	return a, nil
}

func validateReleaseDate(s string) error {
	if s == "" {
		return fmt.Errorf("release_date must not be empty")
	}
	if len(s) != 10 || s[4] != '-' || s[7] != '-' {
		return fmt.Errorf("release_date %q must be YYYY-MM-DD", s)
	}
	for i := 0; i < len(s); i++ {
		if i == 4 || i == 7 {
			continue
		}
		if s[i] < '0' || s[i] > '9' {
			return fmt.Errorf("release_date %q must be YYYY-MM-DD", s)
		}
	}
	if _, err := time.Parse("2006-01-02", s); err != nil {
		return fmt.Errorf("release_date %q is not a valid calendar date", s)
	}
	return nil
}

// normalizeSHA256 validates that s is exactly 64 hex characters and returns
// the lowercase form. Uppercase input is accepted and normalized.
func normalizeSHA256(s string) (string, bool) {
	if len(s) != 64 {
		return "", false
	}
	b := make([]byte, 64)
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= '0' && c <= '9':
			b[i] = c
		case c >= 'a' && c <= 'f':
			b[i] = c
		case c >= 'A' && c <= 'F':
			b[i] = c + ('a' - 'A')
		default:
			return "", false
		}
	}
	return string(b), true
}

func isJSONNull(raw json.RawMessage) bool {
	return string(bytes.TrimSpace(raw)) == "null"
}

func requiredField(fields map[string]json.RawMessage, key, path string) (json.RawMessage, error) {
	raw, ok := fields[key]
	if !ok {
		return nil, fmt.Errorf("%w: missing required field %q", ErrInvalidManifest, path)
	}
	if isJSONNull(raw) {
		return nil, fmt.Errorf("%w: field %q must not be null", ErrInvalidManifest, path)
	}
	return raw, nil
}

func decodeString(raw json.RawMessage, path string) (string, error) {
	var v string
	if err := json.Unmarshal(raw, &v); err != nil {
		return "", fmt.Errorf("%w: field %q must be a string", ErrInvalidManifest, path)
	}
	return v, nil
}

func decodeInt(raw json.RawMessage, path string) (int, error) {
	var v int
	if err := json.Unmarshal(raw, &v); err != nil {
		return 0, fmt.Errorf("%w: field %q must be an integer", ErrInvalidManifest, path)
	}
	return v, nil
}

func decodeInt64(raw json.RawMessage, path string) (int64, error) {
	var v int64
	if err := json.Unmarshal(raw, &v); err != nil {
		return 0, fmt.Errorf("%w: field %q must be an integer", ErrInvalidManifest, path)
	}
	return v, nil
}

func decodeObject(raw json.RawMessage, path string) (map[string]json.RawMessage, error) {
	var v map[string]json.RawMessage
	if err := json.Unmarshal(raw, &v); err != nil || v == nil {
		return nil, fmt.Errorf("%w: field %q must be an object", ErrInvalidManifest, path)
	}
	return v, nil
}

func decodeStringSlice(raw json.RawMessage, path string) ([]string, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '[' {
		return nil, fmt.Errorf("%w: field %q must be an array of strings", ErrInvalidManifest, path)
	}
	var v []string
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil, fmt.Errorf("%w: field %q must be an array of strings", ErrInvalidManifest, path)
	}
	return v, nil
}
