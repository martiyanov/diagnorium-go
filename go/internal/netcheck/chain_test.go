package netcheck

import (
	"context"
	"fmt"
	"net"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func chainStates(conn Connection) map[string]LinkState {
	out := map[string]LinkState{}
	for _, l := range conn.Links {
		out[l.Key] = l.State
	}
	return out
}

func wantStates(t *testing.T, conn Connection, want map[string]LinkState) {
	t.Helper()
	got := chainStates(conn)
	for k, w := range want {
		if got[k] != w {
			t.Errorf("link %s = %q, want %q (links: %+v)", k, got[k], w, conn.Links)
		}
	}
	if len(conn.Links) != 4 {
		t.Errorf("expected 4 chain links, got %d", len(conn.Links))
	}
	if conn.Observation == "" {
		t.Error("observation is empty")
	}
	if len(conn.WhatToDo) == 0 {
		t.Error("what_to_do is empty")
	}
	if strings.Contains(strings.ToLower(conn.Observation), "виноват провайдер") {
		t.Errorf("observation must not blame the provider: %s", conn.Observation)
	}
}

func TestClassifyChainStates(t *testing.T) {
	adapter := NetworkInfo{
		AdapterUp: true, AdapterName: "WLAN", AdapterType: "Wi‑Fi",
		IP: "192.168.1.42", Gateway: "192.168.1.1", HasGateway: true, RouteKnown: true,
	}
	goodPing := []PingTarget{{Host: "1.1.4.1", Sent: 3, Received: 3, AvgMs: 20}}
	goodDNS := []DNSCheck{{Host: "ya.ru", Addresses: []string{"1.2.3.4"}}}
	goodTCP := []TCPCheck{{Target: "1.1.4.1:443", OK: true}}
	badDNS := []DNSCheck{{Host: "ya.ru", Error: "lookup failed"}}

	tests := []struct {
		name     string
		in       ChainInput
		want     map[string]LinkState
		wantSkip bool
	}{
		{
			name: "adapter off",
			in: ChainInput{
				Info:       NetworkInfo{AdapterUp: false, RouteKnown: true},
				SkipReason: "сетевой адаптер не подключён",
			},
			want:     map[string]LinkState{LinkComputer: LinkFail, LinkRouter: LinkSkipped, LinkExternal: LinkSkipped, LinkDNS: LinkSkipped},
			wantSkip: true,
		},
		{
			name: "adapter up but no default route",
			in: ChainInput{
				Info:       NetworkInfo{AdapterUp: true, AdapterName: "Ethernet", IP: "169.254.10.20", RouteKnown: true},
				SkipReason: "нет маршрута по умолчанию",
			},
			want:     map[string]LinkState{LinkComputer: LinkFail, LinkRouter: LinkFail, LinkExternal: LinkSkipped, LinkDNS: LinkSkipped},
			wantSkip: true,
		},
		{
			name: "gateway unreachable, preflight got no answer",
			in: ChainInput{
				Info:            adapter,
				Gateway:         GatewayProbeResult{OK: false},
				GatewayChecked:  true,
				PreflightFailed: true,
				SkipReason:      "внешняя сеть недоступна",
			},
			want:     map[string]LinkState{LinkComputer: LinkOK, LinkRouter: LinkFail, LinkExternal: LinkFail, LinkDNS: LinkFail},
			wantSkip: true,
		},
		{
			name: "external network unavailable",
			in: ChainInput{
				Info:            adapter,
				Gateway:         GatewayProbeResult{OK: true, Method: "ICMP"},
				GatewayChecked:  true,
				PreflightFailed: true,
				SkipReason:      "внешняя сеть недоступна",
			},
			want:     map[string]LinkState{LinkComputer: LinkOK, LinkRouter: LinkOK, LinkExternal: LinkFail, LinkDNS: LinkFail},
			wantSkip: true,
		},
		{
			name: "DNS failure while IP works",
			in: ChainInput{
				Info:           adapter,
				Gateway:        GatewayProbeResult{OK: true, Method: "ICMP"},
				GatewayChecked: true,
				ChecksRan:      true,
				Ping:           goodPing,
				DNS:            badDNS,
				TCP:            goodTCP,
			},
			want:     map[string]LinkState{LinkComputer: LinkOK, LinkRouter: LinkOK, LinkExternal: LinkOK, LinkDNS: LinkFail},
			wantSkip: false,
		},
		{
			name: "all ok",
			in: ChainInput{
				Info:           adapter,
				Gateway:        GatewayProbeResult{OK: true, Method: "TCP 443"},
				GatewayChecked: true,
				ChecksRan:      true,
				Ping:           goodPing,
				DNS:            goodDNS,
				TCP:            goodTCP,
			},
			want:     map[string]LinkState{LinkComputer: LinkOK, LinkRouter: LinkOK, LinkExternal: LinkOK, LinkDNS: LinkOK},
			wantSkip: false,
		},
		{
			name: "DNS failure with a hostname TCP control must not look like a broken external network",
			in: ChainInput{
				Info:           adapter,
				Gateway:        GatewayProbeResult{OK: true, Method: "ICMP"},
				GatewayChecked: true,
				ChecksRan:      true,
				Ping:           []PingTarget{{Host: "1.1.4.1", Sent: 3, Received: 0, LossPercent: 100}},
				DNS:            badDNS,
				TCP: []TCPCheck{
					{Target: "1.1.4.1:443", OK: true},
					{Target: "ya.ru:443", Error: "lookup failed"},
				},
			},
			want:     map[string]LinkState{LinkComputer: LinkOK, LinkRouter: LinkOK, LinkExternal: LinkOK, LinkDNS: LinkFail},
			wantSkip: false,
		},
		{
			name: "gateway blocked but internet works",
			in: ChainInput{
				Info:           adapter,
				Gateway:        GatewayProbeResult{OK: false},
				GatewayChecked: true,
				ChecksRan:      true,
				Ping:           goodPing,
				DNS:            goodDNS,
				TCP:            goodTCP,
			},
			want:     map[string]LinkState{LinkComputer: LinkOK, LinkRouter: LinkFail, LinkExternal: LinkOK, LinkDNS: LinkOK},
			wantSkip: false,
		},
		{
			name: "different public controls disagree",
			in: ChainInput{
				Info:           adapter,
				Gateway:        GatewayProbeResult{OK: true, Method: "ICMP"},
				GatewayChecked: true,
				ChecksRan:      true,
				Ping:           []PingTarget{{Host: "1.1.4.1", Sent: 3, Received: 0, LossPercent: 100}},
				DNS:            goodDNS,
				TCP:            []TCPCheck{{Target: "1.1.4.1:443", OK: true}, {Target: "8.8.8.8:443", Error: "timeout"}},
			},
			want:     map[string]LinkState{LinkComputer: LinkOK, LinkRouter: LinkOK, LinkExternal: LinkPartial, LinkDNS: LinkOK},
			wantSkip: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			conn := ClassifyChain(tc.in)
			wantStates(t, conn, tc.want)
			if conn.SpeedSkipped != tc.wantSkip {
				t.Errorf("SpeedSkipped = %v, want %v", conn.SpeedSkipped, tc.wantSkip)
			}
			if tc.wantSkip && conn.SkipReason == "" {
				t.Error("skipped speed must carry a reason")
			}
		})
	}
}

func TestChainSummary(t *testing.T) {
	adapter := NetworkInfo{
		AdapterUp: true, AdapterName: "WLAN", AdapterType: "Wi‑Fi",
		IP: "192.168.1.42", Gateway: "192.168.1.1", HasGateway: true, RouteKnown: true,
	}
	off := ClassifyChain(ChainInput{
		Info: NetworkInfo{AdapterUp: false, RouteKnown: true}, SkipReason: "сетевой адаптер не подключён",
	})
	s := Summary(Result{Connection: off})
	for _, want := range []string{"Сетевой адаптер не подключён", "Wi‑Fi", "не вывод о виновном"} {
		if !strings.Contains(s, want) {
			t.Errorf("adapter-off summary missing %q: %s", want, s)
		}
	}
	if strings.Contains(s, "работает хорошо") || strings.Contains(strings.ToLower(s), "виноват провайдер") {
		t.Errorf("adapter-off summary must not claim working internet or blame: %s", s)
	}

	noExt := ClassifyChain(ChainInput{
		Info: adapter, Gateway: GatewayProbeResult{OK: true}, GatewayChecked: true,
		PreflightFailed: true, SkipReason: "внешняя сеть недоступна",
	})
	s = Summary(Result{Connection: noExt})
	for _, want := range []string{"внешние адреса и DNS недоступны", "обратитесь к провайдеру", "наблюдение"} {
		if !strings.Contains(s, want) {
			t.Errorf("external-fail summary missing %q: %s", want, s)
		}
	}
	if strings.Contains(strings.ToLower(s), "виноват провайдер") {
		t.Errorf("external-fail summary blames provider: %s", s)
	}

	dns := ClassifyChain(ChainInput{
		Info: adapter, Gateway: GatewayProbeResult{OK: true}, GatewayChecked: true, ChecksRan: true,
		Ping: []PingTarget{{Host: "1.1.4.1", Sent: 3, Received: 3, AvgMs: 20}},
		DNS:  []DNSCheck{{Host: "ya.ru", Error: "lookup failed"}},
		TCP:  []TCPCheck{{Target: "1.1.4.1:443", OK: true}},
	})
	s = Summary(Result{Connection: dns})
	for _, want := range []string{"DNS не подтвердил работу", "Проверьте DNS"} {
		if !strings.Contains(s, want) {
			t.Errorf("dns-fail summary missing %q: %s", want, s)
		}
	}

	partial := ClassifyChain(ChainInput{
		Info: adapter, Gateway: GatewayProbeResult{OK: true}, GatewayChecked: true, ChecksRan: true,
		Ping: []PingTarget{{Host: "1.1.4.1", Sent: 3, Received: 2, LossPercent: 33}},
		DNS:  []DNSCheck{{Host: "ya.ru", Addresses: []string{"1.2.3.4"}}},
		TCP:  []TCPCheck{{Target: "1.1.4.1:443", OK: true}, {Target: "8.8.8.8:443", Error: "timeout"}},
	})
	if !strings.Contains(partial.Observation, "частично") {
		t.Errorf("partial external observation: %s", partial.Observation)
	}
	if strings.Contains(strings.Join(partial.WhatToDo, " "), "дополнительных действий не требуется") {
		t.Errorf("partial external must not say no action is needed: %v", partial.WhatToDo)
	}
}

func failingResolver() *net.Resolver {
	return &net.Resolver{
		PreferGo: true,
		Dial: func(ctx context.Context, network, address string) (net.Conn, error) {
			return nil, fmt.Errorf("DNS отключён в тесте")
		},
	}
}

func chainAdapter() NetworkInfo {
	return NetworkInfo{
		AdapterUp: true, AdapterName: "WLAN", AdapterType: "Wi‑Fi",
		IP: "192.168.1.42", Gateway: "192.168.1.1", HasGateway: true, RouteKnown: true,
	}
}

// chainOfflineConfig builds a config where no external target can answer:
// the probe fails, TCP goes to a closed local port and DNS uses a resolver
// that always errors. All checks are bounded by tiny timeouts.
func chainOfflineConfig() Config {
	return Config{
		Version:                "test",
		PingTargets:            []string{"192.0.2.1"},
		PingCount:              2,
		PingInterval:           time.Millisecond,
		ProbeTimeout:           30 * time.Millisecond,
		DNSTargets:             []string{"ya.ru"},
		TCPTargets:             []string{"127.0.0.1:1"},
		TCPTimeout:             100 * time.Millisecond,
		SpeedBaseURL:           "http://127.0.0.1:1",
		DownloadChunkBytes:     8 << 10,
		DownloadMinDuration:    50 * time.Millisecond,
		DownloadMaxBytes:       64 << 10,
		DownloadRequestTimeout: 100 * time.Millisecond,
		UploadChunkBytes:       8 << 10,
		UploadMinDuration:      50 * time.Millisecond,
		UploadMaxBytes:         64 << 10,
		UploadRequestTimeout:   100 * time.Millisecond,
		RecoveryTime:           time.Millisecond,
		IdleCount:              2,
		ProbeInterval:          time.Millisecond,
		ProbeTarget:            "192.0.2.1",
		Resolver:               failingResolver(),
		NetworkInfo:            func() (NetworkInfo, error) { return chainAdapter(), nil },
		GatewayProbe: func(ctx context.Context, gateway string, timeout time.Duration) GatewayProbeResult {
			return GatewayProbeResult{OK: true, Method: "ICMP"}
		},
		Probe: func(ctx context.Context, host string, timeout time.Duration) (time.Duration, error) {
			return 0, fmt.Errorf("ICMP не ответил")
		},
	}
}

func TestRunAdapterOffSkipsEverything(t *testing.T) {
	var probeCalls, gatewayCalls int64
	cfg := localConfig("http://127.0.0.1:1")
	cfg.NetworkInfo = func() (NetworkInfo, error) {
		return NetworkInfo{AdapterUp: false, RouteKnown: true}, nil
	}
	cfg.GatewayProbe = func(ctx context.Context, gateway string, timeout time.Duration) GatewayProbeResult {
		atomic.AddInt64(&gatewayCalls, 1)
		return GatewayProbeResult{OK: true}
	}
	cfg.Probe = func(ctx context.Context, host string, timeout time.Duration) (time.Duration, error) {
		atomic.AddInt64(&probeCalls, 1)
		return 0, fmt.Errorf("must not be called")
	}
	start := time.Now()
	res := Run(context.Background(), cfg)
	if time.Since(start) > 2*time.Second {
		t.Fatalf("adapter-off run waited too long: %v", time.Since(start))
	}
	if atomic.LoadInt64(&probeCalls) != 0 || atomic.LoadInt64(&gatewayCalls) != 0 {
		t.Fatalf("no probes should run when the adapter is off: probe=%d gateway=%d", probeCalls, gatewayCalls)
	}
	if len(res.Ping) != 0 || len(res.DNS) != 0 || len(res.TCP) != 0 {
		t.Fatalf("measurement stages should be skipped: ping=%d dns=%d tcp=%d", len(res.Ping), len(res.DNS), len(res.TCP))
	}
	if !res.Speed.Skipped || res.Speed.DownloadBytes != 0 || res.Speed.UploadBytes != 0 {
		t.Fatalf("speed must be skipped, not measured: %+v", res.Speed)
	}
	wantStates(t, res.Connection, map[string]LinkState{
		LinkComputer: LinkFail, LinkRouter: LinkSkipped, LinkExternal: LinkSkipped, LinkDNS: LinkSkipped,
	})
	if !res.Connection.SpeedSkipped {
		t.Error("connection must record the speed skip")
	}
	if s := Summary(res); !strings.Contains(s, "Сетевой адаптер не подключён") {
		t.Errorf("summary: %s", s)
	}
}

func TestRunExternalUnavailableSkipsSpeed(t *testing.T) {
	var probeCalls int64
	cfg := chainOfflineConfig()
	cfg.Probe = func(ctx context.Context, host string, timeout time.Duration) (time.Duration, error) {
		atomic.AddInt64(&probeCalls, 1)
		return 0, fmt.Errorf("ICMP не ответил")
	}
	start := time.Now()
	res := Run(context.Background(), cfg)
	if time.Since(start) > 3*time.Second {
		t.Fatalf("offline run waited too long: %v", time.Since(start))
	}
	if got := atomic.LoadInt64(&probeCalls); got != 1 {
		t.Fatalf("preflight should probe once per target, then stop; got %d probe calls", got)
	}
	if len(res.Ping) != 0 || len(res.DNS) != 0 || len(res.TCP) != 0 {
		t.Fatalf("full stages should not run after a failed preflight")
	}
	if !res.Speed.Skipped || res.Speed.DownloadBytes != 0 || res.Speed.UploadBytes != 0 {
		t.Fatalf("speed must be skipped: %+v", res.Speed)
	}
	wantStates(t, res.Connection, map[string]LinkState{
		LinkComputer: LinkOK, LinkRouter: LinkOK, LinkExternal: LinkFail, LinkDNS: LinkFail,
	})
	if s := Summary(res); !strings.Contains(s, "внешние адреса и DNS недоступны") {
		t.Errorf("summary should describe the external gap: %s", s)
	}
	// The report still renders a complete chain + what to do + facts.
	html, err := RenderHTML(res, "test")
	if err != nil {
		t.Fatal(err)
	}
	h := string(html)
	for _, want := range []string{"Подключение", "Компьютер", "Роутер", "Внешняя сеть", "DNS", "Что делать", "Факты", "не запускались", "не доказывают"} {
		if !strings.Contains(h, want) {
			t.Errorf("offline report missing %q", want)
		}
	}
}

func TestRunGatewayUnreachableSkipsSpeed(t *testing.T) {
	cfg := chainOfflineConfig()
	cfg.GatewayProbe = func(ctx context.Context, gateway string, timeout time.Duration) GatewayProbeResult {
		return GatewayProbeResult{OK: false}
	}
	res := Run(context.Background(), cfg)
	if !res.Speed.Skipped {
		t.Fatalf("speed must be skipped: %+v", res.Speed)
	}
	wantStates(t, res.Connection, map[string]LinkState{
		LinkComputer: LinkOK, LinkRouter: LinkFail, LinkExternal: LinkFail, LinkDNS: LinkFail,
	})
	if s := Summary(res); !strings.Contains(s, "шлюз не ответил") {
		t.Errorf("summary should mention the gateway: %s", s)
	}
}

func TestRunDNSFailureStillChecksSpeed(t *testing.T) {
	srv, _, _ := localSpeedServer(t, false)
	defer srv.Close()
	cfg := localConfig(srv.URL)
	cfg.Resolver = failingResolver()
	cfg.DNSTargets = []string{"ya.ru", "diagnorium.ru"}
	cfg.NetworkInfo = func() (NetworkInfo, error) { return chainAdapter(), nil }
	cfg.GatewayProbe = func(ctx context.Context, gateway string, timeout time.Duration) GatewayProbeResult {
		return GatewayProbeResult{OK: true, Method: "ICMP"}
	}
	res := Run(context.Background(), cfg)
	wantStates(t, res.Connection, map[string]LinkState{
		LinkComputer: LinkOK, LinkRouter: LinkOK, LinkExternal: LinkOK, LinkDNS: LinkFail,
	})
	if res.Speed.Skipped {
		t.Fatalf("speed should still be measured when only DNS failed: %+v", res.Speed)
	}
	if res.Speed.DownloadBytes <= 0 || res.Speed.UploadBytes <= 0 {
		t.Fatalf("speed was not measured: %+v", res.Speed)
	}
	if s := Summary(res); !strings.Contains(s, "DNS не подтвердил работу") {
		t.Errorf("summary: %s", s)
	}
	html, err := RenderHTML(res, "test")
	if err != nil {
		t.Fatal(err)
	}
	h := string(html)
	for _, want := range []string{"DNS не подтвердил работу", "Проверьте настройки DNS", "Что делать"} {
		if !strings.Contains(h, want) {
			t.Errorf("report missing %q", want)
		}
	}
}

func TestRunAllOKChainAndReport(t *testing.T) {
	srv, _, _ := localSpeedServer(t, false)
	defer srv.Close()
	cfg := localConfig(srv.URL)
	cfg.NetworkInfo = func() (NetworkInfo, error) { return chainAdapter(), nil }
	cfg.GatewayProbe = func(ctx context.Context, gateway string, timeout time.Duration) GatewayProbeResult {
		return GatewayProbeResult{OK: true, Method: "ICMP"}
	}
	res := Run(context.Background(), cfg)
	wantStates(t, res.Connection, map[string]LinkState{
		LinkComputer: LinkOK, LinkRouter: LinkOK, LinkExternal: LinkOK, LinkDNS: LinkOK,
	})
	if res.Connection.SpeedSkipped || res.Speed.Skipped {
		t.Fatalf("speed must run when the chain is OK: %+v", res.Speed)
	}
	if res.Speed.DownloadBytes <= 0 || res.Speed.UploadBytes <= 0 {
		t.Fatalf("speed was not measured: %+v", res.Speed)
	}
	if s := Summary(res); !strings.Contains(s, "Интернет работает хорошо") {
		t.Errorf("summary for the good case should stay as before: %s", s)
	}
	html, err := RenderHTML(res, "test")
	if err != nil {
		t.Fatal(err)
	}
	h := string(html)
	for _, want := range []string{"Подключение", "Компьютер", "Роутер", "Внешняя сеть", "DNS", "Все звенья цепи ответили", "Что делать", "Факты"} {
		if !strings.Contains(h, want) {
			t.Errorf("good report missing %q", want)
		}
	}
	if strings.Contains(h, "Тест скорости и bufferbloat не запускались") {
		t.Error("good report must not claim that speed was skipped")
	}
}

func TestRunCancelledChainDoesNotClaimGap(t *testing.T) {
	srv, _, _ := localSpeedServer(t, false)
	defer srv.Close()
	cfg := localConfig(srv.URL)
	cfg.PingTargets = []string{"a", "b", "c"}
	cfg.PingCount = 5
	cfg.PingInterval = 50 * time.Millisecond
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
	defer cancel()
	res := Run(ctx, cfg)
	states := chainStates(res.Connection)
	if states[LinkExternal] == LinkFail || states[LinkDNS] == LinkFail {
		t.Errorf("cancelled run must not report a gap as fact: %+v", res.Connection.Links)
	}
	if !res.Speed.Skipped {
		t.Errorf("cancelled run should not start the speed scenario: %+v", res.Speed)
	}
	if s := Summary(res); !strings.Contains(s, "прервана") {
		t.Errorf("cancelled summary: %s", s)
	}
}
