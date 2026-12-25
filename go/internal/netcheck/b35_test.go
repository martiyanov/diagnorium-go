package netcheck

import (
	"strings"
	"testing"
	"time"
)

// problemResult is a deliberately imperfect measurement used to check that
// every finding carries an action and a measurable criterion for a repeat test.
func problemResult() Result {
	return Result{
		Ping:  []PingTarget{{Host: "1.5.4.1", Sent: 8, Received: 7, AvgMs: 250, LossPercent: 12.5}},
		DNS:   []DNSCheck{{Host: "ya.ru", Error: "lookup failed"}, {Host: "google.com", Addresses: []string{"1.2.3.4"}}},
		TCP:   []TCPCheck{{Target: "ya.ru:443", OK: true}, {Target: "8.8.8.8:443", Error: "timeout"}},
		Speed: SpeedResult{DownloadBytes: 1, UploadBytes: 1, DownloadMbps: 4.5, UploadMbps: 2},
		Bufferbloat: Bufferbloat{
			Sufficient: true, DownloadDeltaMs: ptr(120), UploadDeltaMs: ptr(10),
		},
	}
}

func TestB35SummaryProblemHasActionAndCheck(t *testing.T) {
	s := Summary(problemResult())
	for _, want := range []string{
		"Есть проблемы с интернетом",
		"Что проверить: ",
		"Как проверить результат: ",
		"все контрольные имена DNS должны разрешиться (сейчас — 1 из 2)",
		"все TCP-подключения на порт 443 должны пройти (сейчас — 1 из 2)",
		"потери должны стать ниже 5% (сейчас — 12%)",
		"средняя задержка должна снизиться (сейчас — 250 мс)",
		"скорость должна вырасти (сейчас — 4,5 Мбит/с)",
		"рост задержки под нагрузкой должен уменьшиться (сейчас — до 120 мс)",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("problem summary missing %q: %s", want, s)
		}
	}
	for _, banned := range []string{"виноват", "виновата провайдер", "ничего менять не нужно"} {
		if strings.Contains(strings.ToLower(s), banned) {
			t.Errorf("problem summary must not contain %q: %s", banned, s)
		}
	}
}

func TestB35SummaryGoodSaysNoChangesNeeded(t *testing.T) {
	// RU.
	good := Result{
		Ping:        []PingTarget{{Host: "1.5.4.1", Sent: 8, Received: 8, AvgMs: 25, LossPercent: 0}},
		DNS:         []DNSCheck{{Host: "ya.ru", Addresses: []string{"1.2.3.4"}}},
		TCP:         []TCPCheck{{Target: "ya.ru:443", OK: true}},
		Speed:       SpeedResult{DownloadBytes: 1, UploadBytes: 1, DownloadMbps: 55.2, UploadMbps: 18.1},
		Bufferbloat: Bufferbloat{Sufficient: true, DownloadDeltaMs: ptr(5), UploadDeltaMs: ptr(8)},
	}
	s := Summary(good)
	for _, want := range []string{"Ничего менять не нужно", "повторите тест", "показатели должны остаться такими же"} {
		if !strings.Contains(s, want) {
			t.Errorf("good summary missing %q: %s", want, s)
		}
	}
	if strings.Contains(strings.ToLower(s), "виноват") {
		t.Errorf("good summary blames someone: %s", s)
	}

	// EN.
	t.Setenv("DIAGNORIUM_LANG", "en")
	en := Summary(good)
	for _, want := range []string{"No changes needed", "repeat the test", "should stay the same"} {
		if !strings.Contains(en, want) {
			t.Errorf("EN good summary missing %q: %s", want, en)
		}
	}
	assertNoCyrillic(t, "EN B35 good summary", en)
}

func TestB35SummaryInsufficientDataDoesNotClaimNoChanges(t *testing.T) {
	// No measurements at all: do not give a "nothing to change" verdict.
	s := Summary(Result{})
	for _, want := range []string{"Данных для уверенного вывода мало", "По имеющимся данным нельзя сказать", "Повторите проверку"} {
		if !strings.Contains(s, want) {
			t.Errorf("empty summary missing %q: %s", want, s)
		}
	}
	if strings.Contains(s, "Ничего менять не нужно") {
		t.Errorf("empty summary must not say no changes are needed: %s", s)
	}

	// Ping/DNS/TCP answered but speed was not measured: qualify the conclusion.
	noSpeed := Result{
		Ping: []PingTarget{{Host: "1.5.4.1", Sent: 8, Received: 8, AvgMs: 30}},
		DNS:  []DNSCheck{{Host: "ya.ru", Addresses: []string{"1.2.3.4"}}},
		TCP:  []TCPCheck{{Target: "ya.ru:443", OK: true}},
	}
	s = Summary(noSpeed)
	if !strings.Contains(s, "Ничего менять не нужно по измеренным показателям") {
		t.Errorf("no-speed summary should qualify the no-change conclusion: %s", s)
	}
	if !strings.Contains(s, "скорость должна измериться") {
		t.Errorf("no-speed summary should say how to check speed: %s", s)
	}

	t.Setenv("DIAGNORIUM_LANG", "en")
	en := Summary(Result{})
	for _, want := range []string{"too little data", "Repeat the check"} {
		if !strings.Contains(en, want) {
			t.Errorf("EN empty summary missing %q: %s", want, en)
		}
	}
	if strings.Contains(en, "No changes needed") {
		t.Errorf("EN empty summary must not say no changes are needed: %s", en)
	}
	assertNoCyrillic(t, "EN B35 empty summary", en)
}

func TestB35EveryChainPathHasVerification(t *testing.T) {
	adapter := chainAdapter()
	goodPing := []PingTarget{{Host: "1.5.4.1", Sent: 3, Received: 3, AvgMs: 20}}
	goodDNS := []DNSCheck{{Host: "ya.ru", Addresses: []string{"1.2.3.4"}}}
	goodTCP := []TCPCheck{{Target: "1.5.4.1:443", OK: true}}

	cases := []struct {
		name             string
		in               ChainInput
		wantInSummary    bool
		wantNoChangesTxt bool
	}{
		{
			name: "adapter off",
			in: ChainInput{
				Info: NetworkInfo{AdapterUp: false, RouteKnown: true}, SkipReason: "сетевой адаптер не подключён",
			},
			wantInSummary: true,
		},
		{
			name: "no default route",
			in: ChainInput{
				Info: NetworkInfo{AdapterUp: true, AdapterName: "Ethernet", IP: "169.254.10.20", RouteKnown: true}, SkipReason: "нет маршрута по умолчанию",
			},
			wantInSummary: true,
		},
		{
			name: "gateway and external unreachable",
			in: ChainInput{
				Info: adapter, Gateway: GatewayProbeResult{OK: false}, GatewayChecked: true,
				PreflightFailed: true, SkipReason: "внешняя сеть недоступна",
			},
			wantInSummary: true,
		},
		{
			name: "external unreachable",
			in: ChainInput{
				Info: adapter, Gateway: GatewayProbeResult{OK: true, Method: "ICMP"}, GatewayChecked: true,
				PreflightFailed: true, SkipReason: "внешняя сеть недоступна",
			},
			wantInSummary: true,
		},
		{
			name: "DNS failure",
			in: ChainInput{
				Info: adapter, Gateway: GatewayProbeResult{OK: true, Method: "ICMP"}, GatewayChecked: true,
				ChecksRan: true, Ping: goodPing, DNS: []DNSCheck{{Host: "ya.ru", Error: "lookup failed"}}, TCP: goodTCP,
			},
			wantInSummary: true,
		},
		{
			name: "DNS partial",
			in: ChainInput{
				Info: adapter, Gateway: GatewayProbeResult{OK: true, Method: "ICMP"}, GatewayChecked: true,
				ChecksRan: true, Ping: goodPing,
				DNS: []DNSCheck{{Host: "ya.ru", Addresses: []string{"1.2.3.4"}}, {Host: "google.com", Error: "timeout"}},
				TCP: goodTCP,
			},
			wantInSummary: true,
		},
		{
			name: "external partial",
			in: ChainInput{
				Info: adapter, Gateway: GatewayProbeResult{OK: true, Method: "ICMP"}, GatewayChecked: true,
				ChecksRan: true, Ping: goodPing, DNS: goodDNS,
				TCP: []TCPCheck{{Target: "1.5.4.1:443", OK: true}, {Target: "8.8.8.8:443", Error: "timeout"}},
			},
		},
		{
			name: "router silent but internet works",
			in: ChainInput{
				Info: adapter, Gateway: GatewayProbeResult{OK: false}, GatewayChecked: true,
				ChecksRan: true, Ping: goodPing, DNS: goodDNS, TCP: goodTCP,
			},
			wantNoChangesTxt: true,
		},
		{
			name: "all links OK",
			in: ChainInput{
				Info: adapter, Gateway: GatewayProbeResult{OK: true, Method: "ICMP"}, GatewayChecked: true,
				ChecksRan: true, Ping: goodPing, DNS: goodDNS, TCP: goodTCP,
			},
			wantNoChangesTxt: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			conn := ClassifyChain(tc.in)
			if len(conn.WhatToDo) == 0 {
				t.Fatalf("what_to_do is empty: %+v", conn)
			}
			if len(conn.HowToCheck) == 0 {
				t.Fatalf("how_to_check is empty: %+v", conn)
			}
			for _, h := range conn.HowToCheck {
				if !strings.Contains(strings.ToLower(h), "повторите") {
					t.Errorf("how_to_check should ask for a repeat check: %q", h)
				}
			}
			joined := strings.ToLower(conn.Observation + " " + strings.Join(conn.WhatToDo, " ") + " " + strings.Join(conn.HowToCheck, " "))
			for _, banned := range []string{"виноват", "виновата", "виноват провайдер"} {
				if strings.Contains(joined, banned) {
					t.Errorf("chain text must not blame anyone (%q): %s", banned, joined)
				}
			}
			if tc.wantInSummary {
				s := Summary(Result{Connection: conn})
				if !strings.Contains(s, "Как проверить результат:") {
					t.Errorf("summary lacks how-to-check for %s: %s", tc.name, s)
				}
			}
			if tc.wantNoChangesTxt {
				if got := strings.Join(conn.WhatToDo, " "); !strings.Contains(got, "Ничего менять не нужно") {
					t.Errorf("working connection should say no changes needed: %q", got)
				}
				if s := Summary(Result{Connection: conn, Ping: goodPing, DNS: goodDNS, TCP: goodTCP}); !strings.Contains(s, "Ничего менять не нужно") {
					t.Errorf("summary for working connection should say no changes needed: %s", s)
				}
			}
		})
	}
}

func TestB35ReportShowsHowToCheckRUandEN(t *testing.T) {
	adapter := chainAdapter()
	ping := []PingTarget{{Host: "1.5.4.1", Sent: 8, Received: 8, AvgMs: 25, MinMs: 20, MaxMs: 30, JitterMs: 1.5, LossPercent: 0}}
	dns := []DNSCheck{{Host: "ya.ru", DurationMs: 12, Addresses: []string{"1.2.3.4"}}}
	tcp := []TCPCheck{{Target: "ya.ru:443", OK: true, DurationMs: 15}}
	// The classification and tr() are evaluated for the current language, so
	// build a fresh Result for each locale.
	makeResult := func() Result {
		res := Result{
			Version: "test", StartedAt: time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC), DurationSeconds: 12.3,
			Ping: ping, DNS: dns, TCP: tcp,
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
		return res
	}

	ru, err := RenderHTML(makeResult(), "test")
	if err != nil {
		t.Fatal(err)
	}
	h := string(ru)
	for _, want := range []string{"Как проверить результат", "Повторите проверку в обычных условиях", "все четыре звена должны снова ответить", "Ничего менять не нужно"} {
		if !strings.Contains(h, want) {
			t.Errorf("RU report missing %q", want)
		}
	}

	t.Setenv("DIAGNORIUM_LANG", "en")
	en, err := RenderHTML(makeResult(), "test")
	if err != nil {
		t.Fatal(err)
	}
	eh := string(en)
	for _, want := range []string{"How to check the result", "Repeat the check under normal conditions", "all four links should answer again", "No changes needed"} {
		if !strings.Contains(eh, want) {
			t.Errorf("EN report missing %q", want)
		}
	}
	assertNoCyrillic(t, "EN B35 report", eh)
}

func TestB35ReportProblemShowsCheckInEN(t *testing.T) {
	t.Setenv("DIAGNORIUM_LANG", "en")
	res := problemResult()
	res.StartedAt = time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	out, err := RenderHTML(res, "test")
	if err != nil {
		t.Fatal(err)
	}
	h := string(out)
	for _, want := range []string{
		"What to check:", "How to check the result:",
		"all control DNS names should resolve (now 1 of 2)",
		"the speed should increase (now 4.5 Mbit/s)",
		"loss should drop below 5%",
	} {
		if !strings.Contains(h, want) {
			t.Errorf("EN problem report missing %q", want)
		}
	}
	// The report's own notes explicitly reject the phrase “the provider is at
	// fault”, so only unambiguous verdicts are banned here.
	for _, banned := range []string{"is guilty", "the provider is to blame", "No changes needed"} {
		if strings.Contains(strings.ToLower(h), strings.ToLower(banned)) {
			t.Errorf("EN problem report must not contain %q", banned)
		}
	}
	assertNoCyrillic(t, "EN B35 problem report", h)
}
