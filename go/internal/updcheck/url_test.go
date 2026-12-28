package updcheck

import (
	"errors"
	"testing"
)

func TestValidateManifestURLValid(t *testing.T) {
	valid := []string{
		DefaultManifestURL,
		"https://diagnorium.ru/updates/stable.json",
		"https://diagnorium.ru/updates/gate.json",
		"https://diagnorium.ru/",
		"https://diagnorium.ru",
		"https://diagnorium.ru/updates/gate.json?build=42",
		"https://DIAGNORIUM.RU/updates/stable.json",
		"HTTPS://diagnorium.ru/updates/stable.json",
	}
	for _, raw := range valid {
		if err := ValidateManifestURL(raw); err != nil {
			t.Errorf("ValidateManifestURL(%q) returned error: %v", raw, err)
		}
	}
}

func TestValidateManifestURLRejectsUnsafe(t *testing.T) {
	invalid := []string{
		"",
		" ",
		"https://diagnorium.ru/updates/stable.json ",
		" https://diagnorium.ru/updates/stable.json",
		"https://diagnorium.ru/updates/stable\n.json",
		"http://diagnorium.ru/updates/stable.json",
		"ftp://diagnorium.ru/updates/stable.json",
		"//diagnorium.ru/updates/stable.json",
		"diagnorium.ru/updates/stable.json",
		"https:diagnorium.ru/updates/stable.json",
		"javascript:alert(1)",
		"data:text/plain,hello",
		"https://diagnorium.com/updates/stable.json",
		"https://github.com/martiyanov/diagnorium-go/releases/tag/v1.7.0",
		"https://sub.diagnorium.ru/updates/stable.json",
		"https://diagnorium.ru.evil.example/updates/stable.json",
		"https://evil.example/updates/stable.json",
		"https://diagnorium.ru@evil.example/updates/stable.json",
		"https://user:pass@diagnorium.ru/updates/stable.json",
		"https://diagnorium.ru:8443/updates/stable.json",
		"https://diagnorium.ru:443/updates/stable.json",
		"https://diagnorium.ru:/updates/stable.json",
		"https://diagnorium.ru./updates/stable.json",
		"https://127.0.0.1/updates/stable.json",
		"https://[::1]/updates/stable.json",
		"https://diagnorium.ru/updates/stable.json#fragment",
		"https://diagnorium.ru/updates/stable.json#",
		"https://diagnorium.ru/updates/../secret.json",
		"https://diagnorium.ru/updates/%2e%2e/secret.json",
		"https://diagnorium.ru/updates/stable.json%00",
		"https://diagnorium.ru\\@evil.example/updates/stable.json",
		"https://evil.example\\@diagnorium.ru/updates/stable.json",
	}
	for _, raw := range invalid {
		err := ValidateManifestURL(raw)
		if err == nil {
			t.Errorf("ValidateManifestURL(%q) succeeded, want error", raw)
			continue
		}
		if !errors.Is(err, ErrUnsafeURL) {
			t.Errorf("ValidateManifestURL(%q) error %v does not wrap ErrUnsafeURL", raw, err)
		}
	}
}

func TestValidateOfficialURL(t *testing.T) {
	valid := []string{
		"https://diagnorium.ru/download/",
		"https://diagnorium.ru/download/Diagnorium.exe",
		"https://diagnorium.ru/download/Diagnorium-1.7.0-win-x64.zip",
		"https://diagnorium.ru/download/?x=1",
		"https://diagnorium.com/download/",
		"https://github.com/martiyanov/diagnorium-go",
		"https://github.com/martiyanov/diagnorium-go/",
		"https://github.com/martiyanov/diagnorium-go/releases/tag/v1.7.0",
		"https://github.com/martiyanov/diagnorium-go/releases/download/v1.7.0/diagnorium-cli-1.7.0-win-x64.exe",
	}
	for _, raw := range valid {
		if err := validateOfficialURL(raw); err != nil {
			t.Errorf("validateOfficialURL(%q) returned error: %v", raw, err)
		}
	}

	invalid := []string{
		"",
		"http://diagnorium.ru/download/",
		"https://diagnorium.com.evil.example/download/",
		"https://diagnorium.ru.evil.example/download/",
		"https://evil.example/download/",
		"https://raw.githubusercontent.com/martiyanov/diagnorium-go/main/x",
		"https://github.com/other/diagnorium-go/releases/tag/v1.7.0",
		"https://github.com/martiyanov/diagnorium-go-evil/releases/tag/v1.7.0",
		"https://github.com/martiyanov/diagnorium-go.git",
		"https://github.com/martiyanov/diagnorium-go%2F..%2Fevil",
		"https://github.com/martiyanov/diagnorium-go/../evil",
		"https://github.com/martiyanov",
		"https://github.com/",
		"https://diagnorium.ru/download/#frag",
		"https://user@diagnorium.ru/download/",
		"https://diagnorium.ru:443/download/",
		"https://diagnorium.ru/download/../admin/",
		"javascript:alert(1)",
	}
	for _, raw := range invalid {
		err := validateOfficialURL(raw)
		if err == nil {
			t.Errorf("validateOfficialURL(%q) succeeded, want error", raw)
			continue
		}
		if !errors.Is(err, ErrUnsafeURL) {
			t.Errorf("validateOfficialURL(%q) error %v does not wrap ErrUnsafeURL", raw, err)
		}
	}
}

func TestDefaultManifestURLIsValid(t *testing.T) {
	if err := ValidateManifestURL(DefaultManifestURL); err != nil {
		t.Fatalf("DefaultManifestURL is not valid: %v", err)
	}
}
