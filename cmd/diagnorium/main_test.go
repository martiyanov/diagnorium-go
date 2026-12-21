package main

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReportFragmentRoundTripAndLimit(t *testing.T) {
	dir := t.TempDir()
	data := []byte(`{"schema_version":"0.2","note":"` + strings.Repeat("некоторые данные отчёта ", 1000) + `"}`)
	path := filepath.Join(dir, "report.json")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	frag := reportFragment(path)
	if !strings.HasPrefix(frag, "#reportz=") {
		t.Fatalf("expected compressed fragment, got %q", frag[:min(len(frag), 30)])
	}
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(frag, "#reportz="))
	if err != nil {
		t.Fatal(err)
	}
	zr, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if _, err := out.ReadFrom(zr); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(out.Bytes(), data) {
		t.Fatal("round trip did not restore the report")
	}

	// Incompressible data beyond the URL budget must fall back to the plain page.
	big := make([]byte, 40000)
	rng := rand.New(rand.NewSource(1))
	for i := range big {
		big[i] = byte(rng.Intn(256))
	}
	bigPath := filepath.Join(dir, "big.json")
	if err := os.WriteFile(bigPath, big, 0o600); err != nil {
		t.Fatal(err)
	}
	if frag := reportFragment(bigPath); frag != "" {
		t.Fatalf("oversize report must not be put into URL, got %d chars", len(frag))
	}
}
