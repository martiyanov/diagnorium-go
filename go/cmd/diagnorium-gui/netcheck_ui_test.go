package main

import (
	"os"
	"strings"
	"testing"
)

// TestNetcheckChainUIMarkup is a static regression for the B68 connection
// chain: the existing "Интернет" screen must keep the four chain rows, the
// what-to-do/facts outcome, and the live bridge fields. The HTML is embedded
// into the Windows GUI, so a missing id or handler would break it silently
// until the manual Windows gate.
func TestNetcheckChainUIMarkup(t *testing.T) {
	ui, err := os.ReadFile("ui.html")
	if err != nil {
		t.Fatal(err)
	}
	html := string(ui)
	for _, want := range []string{
		`id="netcheck-chain"`, `id="netcheck-outcome"`, `id="netcheck-todo"`, `id="netcheck-facts"`,
		`data-link="computer"`, `data-link="router"`, `data-link="external"`, `data-link="dns"`,
		`id="netlink-computer-state"`, `id="netlink-router-state"`, `id="netlink-external-state"`, `id="netlink-dns-state"`,
		`id="netcheck-result-title"`, `id="netcheck-observation"`,
		`p.chain`, `r.connection`, `renderNetChain`, `netHeadline`, `finishNetStages`,
		`is-skipped`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("ui.html is missing %q", want)
		}
	}
	if strings.Count(html, `data-link="computer"`) != 1 || strings.Count(html, `id="netcheck-chain"`) != 1 {
		t.Error("chain block must appear exactly once (no duplicate screen)")
	}
	// Existing internet screen must remain inside the home panel; no new main
	// menu item is introduced for the chain.
	if strings.Contains(html, "data-chaincheck") {
		t.Error("connection chain must not add a separate main-menu button")
	}
}

func TestNetcheckChainWindowsBridge(t *testing.T) {
	src, err := os.ReadFile("main_windows.go")
	if err != nil {
		t.Fatal(err)
	}
	s := string(src)
	for _, want := range []string{
		"[]netcheck.ChainLink",
		"netcheck.Connection",
		"Chain: p.Chain",
		"Connection: res.Connection",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("main_windows.go bridge is missing %q", want)
		}
	}
}
