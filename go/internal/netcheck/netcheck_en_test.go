package netcheck

import (
	"context"
	"regexp"
	"strings"
	"testing"
	"time"
)

var netCyrillicRe = regexp.MustCompile(`[А-Яа-яЁё]`)

func assertNoCyrillic(t *testing.T, label, text string) {
	t.Helper()
	if m := netCyrillicRe.FindString(text); m != "" {
		idx := strings.Index(text, m)
		start := idx - 70
		if start < 0 {
			start = 0
		}
		end := idx + 70
		if end > len(text) {
			end = len(text)
		}
		t.Errorf("%s contains Cyrillic %q near %q", label, m, text[start:end])
	}
}

func TestSummaryEnglish(t *testing.T) {
	t.Setenv("DIAGNORIUM_LANG", "en")
	good := Result{
		Ping:        []PingTarget{{Host: "1.3.0.1", Sent: 8, Received: 8, AvgMs: 25, LossPercent: 0}},
		DNS:         []DNSCheck{{Host: "ya.ru", DurationMs: 20, Addresses: []string{"1.2.3.4"}}},
		TCP:         []TCPCheck{{Target: "ya.ru:443", OK: true}},
		Speed:       SpeedResult{DownloadBytes: 1, UploadBytes: 1, DownloadMbps: 55.2, UploadMbps: 18.1},
		Bufferbloat: Bufferbloat{Sufficient: true, DownloadDeltaMs: ptr(5), UploadDeltaMs: ptr(8)},
	}
	s := Summary(good)
	for _, want := range []string{"The internet works well", "download 55.2 Mbit/s", "DNS and TCP respond", "barely rises"} {
		if !strings.Contains(s, want) {
			t.Errorf("EN summary missing %q: %s", want, s)
		}
	}
	assertNoCyrillic(t, "EN good summary", s)

	dnsProblem := Result{
		Ping:  []PingTarget{{Host: "1.3.0.1", Sent: 8, Received: 8, AvgMs: 25}},
		DNS:   []DNSCheck{{Host: "ya.ru", Error: "lookup failed"}, {Host: "google.com", Addresses: []string{"1.2.3.4"}}},
		TCP:   []TCPCheck{{Target: "ya.ru:443", OK: true}},
		Speed: SpeedResult{DownloadBytes: 1, DownloadMbps: 40},
	}
	s = Summary(dnsProblem)
	for _, want := range []string{"Problems with the internet", "not all DNS names resolved", "some sites may fail to load", "What to check"} {
		if !strings.Contains(s, want) {
			t.Errorf("EN problem summary missing %q: %s", want, s)
		}
	}
	assertNoCyrillic(t, "EN problem summary", s)

	icmpBlocked := Result{
		Ping:  []PingTarget{{Host: "1.3.0.1", Sent: 8, Received: 0, LossPercent: 100}},
		DNS:   []DNSCheck{{Host: "ya.ru", Addresses: []string{"1.2.3.4"}}},
		TCP:   []TCPCheck{{Target: "ya.ru:443", OK: true}},
		Speed: SpeedResult{DownloadBytes: 1, UploadBytes: 1, DownloadMbps: 30, UploadMbps: 10},
	}
	s = Summary(icmpBlocked)
	for _, want := range []string{"The internet works well", "ICMP did not answer", "not a loss of internet"} {
		if !strings.Contains(s, want) {
			t.Errorf("EN ICMP-blocked summary missing %q: %s", want, s)
		}
	}
	assertNoCyrillic(t, "EN ICMP-blocked summary", s)

	bloat := Result{
		DNS:         []DNSCheck{{Host: "ya.ru", Addresses: []string{"1.2.3.4"}}},
		TCP:         []TCPCheck{{Target: "ya.ru:443", OK: true}},
		Speed:       SpeedResult{DownloadBytes: 1, DownloadMbps: 50},
		Bufferbloat: Bufferbloat{Sufficient: true, DownloadDeltaMs: ptr(120), UploadDeltaMs: ptr(10)},
	}
	s = Summary(bloat)
	for _, want := range []string{"Problems with the internet", "latency rises sharply under load", "calls and games may lag during downloads", "limit background downloads"} {
		if !strings.Contains(s, want) {
			t.Errorf("EN bloat summary missing %q: %s", want, s)
		}
	}
	assertNoCyrillic(t, "EN bloat summary", s)

	s = Summary(Result{Problems: []string{"The check was interrupted or exceeded the overall timeout; some results are unavailable."}})
	if !strings.Contains(s, "interrupted") || !strings.Contains(s, "incomplete") {
		t.Errorf("EN cancelled summary: %s", s)
	}
	assertNoCyrillic(t, "EN cancelled summary", s)

	noSpeed := Result{
		Ping: []PingTarget{{Host: "1.3.0.1", Sent: 8, Received: 8, AvgMs: 30}},
		DNS:  []DNSCheck{{Host: "ya.ru", Addresses: []string{"1.2.3.4"}}},
		TCP:  []TCPCheck{{Target: "ya.ru:443", OK: true}},
	}
	s = Summary(noSpeed)
	for _, want := range []string{"speed could not be measured", "DNS and TCP respond"} {
		if !strings.Contains(s, want) {
			t.Errorf("EN no-speed summary missing %q: %s", want, s)
		}
	}
	assertNoCyrillic(t, "EN no-speed summary", s)
}

func TestChainEnglish(t *testing.T) {
	t.Setenv("DIAGNORIUM_LANG", "en")
	adapter := chainAdapter()

	// Adapter off.
	off := ClassifyChain(ChainInput{Info: NetworkInfo{AdapterUp: false, RouteKnown: true}, SkipReason: "сетевой адаптер не подключён"})
	for _, l := range off.Links {
		if netCyrillicRe.MatchString(l.Title + l.Summary + l.Detail) {
			t.Errorf("EN adapter-off link contains Cyrillic: %+v", l)
		}
	}
	if !strings.Contains(off.Links[0].Summary, "not connected") {
		t.Errorf("EN adapter-off summary: %q", off.Links[0].Summary)
	}
	if s := Summary(Result{Connection: off}); !strings.Contains(s, "not connected") {
		t.Errorf("EN adapter-off summary text: %s", s)
	} else {
		assertNoCyrillic(t, "EN adapter-off summary", s)
	}

	// External network unreachable.
	offlineIn := ChainInput{
		Info:    adapter,
		Gateway: GatewayProbeResult{OK: true, Method: "ICMP"}, GatewayChecked: true,
		PreflightFailed: true, SkipReason: "внешняя сеть недоступна",
	}
	offline := ClassifyChain(offlineIn)
	for _, l := range offline.Links {
		if netCyrillicRe.MatchString(l.Title + l.Summary + l.Detail) {
			t.Errorf("EN offline link contains Cyrillic: %+v", l)
		}
	}
	if len(offline.WhatToDo) == 0 || !strings.Contains(strings.Join(offline.WhatToDo, " "), "router") {
		t.Errorf("EN offline what-to-do: %+v", offline.WhatToDo)
	}
	assertNoCyrillic(t, "EN offline observation", offline.Observation)
	assertNoCyrillic(t, "EN offline what-to-do", strings.Join(offline.WhatToDo, " "))
	assertNoCyrillic(t, "EN offline skip reason", offline.SkipReason)
	if s := Summary(Result{Connection: offline}); netCyrillicRe.MatchString(s) {
		t.Errorf("EN offline summary contains Cyrillic: %s", s)
	}

	// Router silent, everything else works.
	goodPing := []PingTarget{{Host: "1.3.0.1", Sent: 3, Received: 3, AvgMs: 20}}
	goodDNS := []DNSCheck{{Host: "ya.ru", Addresses: []string{"1.2.3.4"}}}
	goodTCP := []TCPCheck{{Target: "1.3.0.1:443", OK: true}}
	routerSilent := ClassifyChain(ChainInput{
		Info: adapter, Gateway: GatewayProbeResult{OK: false}, GatewayChecked: true,
		ChecksRan: true, Ping: goodPing, DNS: goodDNS, TCP: goodTCP,
	})
	assertNoCyrillic(t, "EN router-silent observation", routerSilent.Observation)
	assertNoCyrillic(t, "EN router-silent what-to-do", strings.Join(routerSilent.WhatToDo, " "))
	if s := Summary(Result{Connection: routerSilent, Ping: goodPing, DNS: goodDNS, TCP: goodTCP}); netCyrillicRe.MatchString(s) {
		t.Errorf("EN router-silent summary contains Cyrillic: %s", s)
	}

	// All links OK.
	allOK := ClassifyChain(ChainInput{
		Info: adapter, Gateway: GatewayProbeResult{OK: true, Method: "ICMP"}, GatewayChecked: true,
		ChecksRan: true, Ping: goodPing, DNS: goodDNS, TCP: goodTCP,
	})
	assertNoCyrillic(t, "EN all-OK observation", allOK.Observation)
	assertNoCyrillic(t, "EN all-OK what-to-do", strings.Join(allOK.WhatToDo, " "))
}

func TestRenderHTMLEnglish(t *testing.T) {
	t.Setenv("DIAGNORIUM_LANG", "en")
	adapter := chainAdapter()
	ping := []PingTarget{{Host: "1.3.0.1", Sent: 8, Received: 8, AvgMs: 25, MinMs: 20, MaxMs: 30, JitterMs: 1.5, LossPercent: 0}}
	dns := []DNSCheck{{Host: "ya.ru", DurationMs: 12, Addresses: []string{"1.2.3.4"}}}
	tcp := []TCPCheck{{Target: "ya.ru:443", OK: true, DurationMs: 15}}
	res := Result{
		Version: "test", StartedAt: time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC),
		DurationSeconds: 12.3,
		Ping:            ping, DNS: dns, TCP: tcp,
		Speed: SpeedResult{
			Server: speedServerLabel(), Endpoint: "https://diagnorium.ru/netcheck",
			DownloadBytes: 1 << 20, DownloadSeconds: 1.0, DownloadMbps: 55.2,
			UploadBytes: 1 << 20, UploadSeconds: 1.0, UploadMbps: 18.1,
		},
		Bufferbloat: Bufferbloat{
			ProbeProtocol: "ICMP", Sufficient: true,
			Idle:            LatencyStats{Count: 5, MedianMs: 20, P95Ms: 25},
			DuringDownload:  LatencyStats{Count: 5, MedianMs: 25, P95Ms: 30},
			DuringUpload:    LatencyStats{Count: 5, MedianMs: 28, P95Ms: 33},
			DownloadDeltaMs: ptr(5), UploadDeltaMs: ptr(8),
		},
	}
	res.Connection = ClassifyChain(ChainInput{
		Info: adapter, Gateway: GatewayProbeResult{OK: true, Method: "ICMP"}, GatewayChecked: true,
		ChecksRan: true, Ping: ping, DNS: dns, TCP: tcp,
	})
	res.Connection.Facts = connectionFacts(adapter, "", GatewayProbeResult{OK: true, Method: "ICMP"}, true, res, true)

	out, err := RenderHTML(res, "test")
	if err != nil {
		t.Fatal(err)
	}
	h := string(out)
	for _, want := range []string{
		`<html lang="en">`, "<title>Diagnorium — network check</title>",
		"What is going on with the internet", "Connection", "What to do", "Facts",
		"Computer", "Router", "External network", "What is important to know",
		"Latency and loss (ICMP)", "DNS and TCP availability", "Speed",
		"Bufferbloat: latency under load", "All links answered", "Summary",
		"55.2 Mbit/s", "12.3 s", "ms (median)", "small increase",
	} {
		if !strings.Contains(h, want) {
			t.Errorf("EN netcheck report missing %q", want)
		}
	}
	assertNoCyrillic(t, "EN netcheck report", h)
}

func TestRenderHTMLEnglishOffline(t *testing.T) {
	t.Setenv("DIAGNORIUM_LANG", "en")
	adapter := chainAdapter()
	conn := ClassifyChain(ChainInput{
		Info: adapter, Gateway: GatewayProbeResult{OK: true, Method: "ICMP"}, GatewayChecked: true,
		PreflightFailed: true, SkipReason: "внешняя сеть недоступна",
	})
	res := Result{
		Version: "test", StartedAt: time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC),
		DurationSeconds: 2.0,
		Connection:      conn,
		Speed:           SpeedResult{Server: speedServerLabel(), Skipped: true, SkipReason: skipReasonText("внешняя сеть недоступна")},
		Bufferbloat:     Bufferbloat{Note: tr("Тест скорости и bufferbloat не запускались: ", "Speed and bufferbloat tests did not run: ") + skipReasonText("внешняя сеть недоступна") + "."},
		Problems:        []string{skipProblem("внешняя сеть недоступна")},
	}
	res.Connection.Facts = connectionFacts(adapter, "", GatewayProbeResult{OK: true, Method: "ICMP"}, true, res, false)
	out, err := RenderHTML(res, "test")
	if err != nil {
		t.Fatal(err)
	}
	h := string(out)
	for _, want := range []string{
		"The control addresses are unreachable", "Speed and bufferbloat tests did not run",
		"not checked", "The external network is unreachable", "What to do",
	} {
		if !strings.Contains(h, want) {
			t.Errorf("EN offline report missing %q", want)
		}
	}
	assertNoCyrillic(t, "EN offline report", h)
}

func TestRunEnglishLocal(t *testing.T) {
	t.Setenv("DIAGNORIUM_LANG", "en")
	srv, _, _ := localSpeedServer(t, false)
	defer srv.Close()
	res := Run(context.Background(), localConfig(srv.URL))
	if res.Speed.Skipped || res.Speed.DownloadBytes <= 0 || res.Speed.UploadBytes <= 0 {
		t.Fatalf("EN local run did not measure speed: %+v", res.Speed)
	}
	if s := Summary(res); netCyrillicRe.MatchString(s) {
		t.Errorf("EN local run summary contains Cyrillic: %s", s)
	}
	out, err := RenderHTML(res, "test")
	if err != nil {
		t.Fatal(err)
	}
	assertNoCyrillic(t, "EN local run report", string(out))
	h := string(out)
	for _, want := range []string{"The internet works well", "download", "upload", "Summary"} {
		if !strings.Contains(h, want) {
			t.Errorf("EN local run report missing %q", want)
		}
	}
}
