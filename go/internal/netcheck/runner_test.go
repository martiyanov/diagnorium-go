package netcheck

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func localSpeedServer(t *testing.T, fail bool) (*httptest.Server, *int64, *int64) {
	t.Helper()
	var downReqs, upReqs int64
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/down":
			atomic.AddInt64(&downReqs, 1)
			if fail {
				http.Error(w, "nope", 500)
				return
			}
			n, _ := strconv.Atoi(r.URL.Query().Get("bytes"))
			if n <= 0 || n > 4<<20 {
				n = 64 << 10
			}
			w.Header().Set("Content-Type", "application/octet-stream")
			w.WriteHeader(200)
			_, _ = w.Write(make([]byte, n))
		case "/up":
			atomic.AddInt64(&upReqs, 1)
			if fail {
				http.Error(w, "nope", 500)
				return
			}
			_, _ = io.Copy(io.Discard, r.Body)
			w.WriteHeader(204)
		case "/ping":
			w.WriteHeader(204)
		default:
			http.NotFound(w, r)
		}
	}))
	return s, &downReqs, &upReqs
}

func localConfig(base string) Config {
	return Config{
		Version:                "test",
		PingTargets:            []string{"1.3.0.1"},
		PingCount:              3,
		PingInterval:           1 * time.Millisecond,
		ProbeTimeout:           500 * time.Millisecond,
		DNSTargets:             []string{"localhost"},
		TCPTargets:             []string{strings.TrimPrefix(base, "http://")},
		TCPTimeout:             3 * time.Second,
		SpeedBaseURL:           base,
		DownloadChunkBytes:     8 << 10,
		DownloadMinDuration:    150 * time.Millisecond,
		DownloadMaxBytes:       2 << 20,
		DownloadRequestTimeout: 3 * time.Second,
		UploadChunkBytes:       8 << 10,
		UploadMinDuration:      150 * time.Millisecond,
		UploadMaxBytes:         2 << 20,
		UploadRequestTimeout:   3 * time.Second,
		RecoveryTime:           5 * time.Millisecond,
		IdleCount:              4,
		ProbeInterval:          5 * time.Millisecond,
		ProbeTarget:            "1.3.0.1",
		Probe: func(ctx context.Context, host string, timeout time.Duration) (time.Duration, error) {
			return 20 * time.Millisecond, nil
		},
		NetworkInfo: func() (NetworkInfo, error) {
			return NetworkInfo{
				AdapterUp: true, AdapterName: "test0", AdapterType: "Ethernet",
				IP: "192.0.2.10", Gateway: "192.0.2.1", HasGateway: true, RouteKnown: true,
			}, nil
		},
		GatewayProbe: func(ctx context.Context, gateway string, timeout time.Duration) GatewayProbeResult {
			return GatewayProbeResult{OK: true, Method: "ICMP"}
		},
	}
}

func TestRunLocal(t *testing.T) {
	srv, downReqs, upReqs := localSpeedServer(t, false)
	defer srv.Close()
	res := Run(context.Background(), localConfig(srv.URL))
	if len(res.Ping) != 1 || res.Ping[0].Received != 3 || res.Ping[0].Sent != 3 {
		t.Fatalf("ping: %+v", res.Ping)
	}
	if res.Ping[0].AvgMs != 20 || res.Ping[0].LossPercent != 0 {
		t.Fatalf("ping stats: %+v", res.Ping[0])
	}
	if len(res.DNS) != 1 || res.DNS[0].Error != "" || len(res.DNS[0].Addresses) == 0 {
		t.Fatalf("dns: %+v", res.DNS)
	}
	if len(res.TCP) != 1 || !res.TCP[0].OK {
		t.Fatalf("tcp: %+v", res.TCP)
	}
	if res.Speed.DownloadBytes <= 0 || res.Speed.DownloadMbps <= 0 {
		t.Fatalf("download not measured: %+v", res.Speed)
	}
	if res.Speed.UploadBytes <= 0 || res.Speed.UploadMbps <= 0 {
		t.Fatalf("upload not measured: %+v", res.Speed)
	}
	if atomic.LoadInt64(downReqs) == 0 || atomic.LoadInt64(upReqs) == 0 {
		t.Fatalf("server was not hit: down=%d up=%d", *downReqs, *upReqs)
	}
	if !res.Bufferbloat.Sufficient {
		t.Fatalf("bufferbloat should be sufficient: %+v", res.Bufferbloat)
	}
	if res.Bufferbloat.Idle.Count < 3 || res.Bufferbloat.DuringDownload.Count < 3 || res.Bufferbloat.DuringUpload.Count < 3 {
		t.Fatalf("bufferbloat samples too small: %+v", res.Bufferbloat)
	}
	if res.DurationSeconds <= 0 {
		t.Fatalf("duration not set")
	}
	html, err := RenderHTML(res, "test")
	if err != nil {
		t.Fatal(err)
	}
	h := string(html)
	for _, want := range []string{"Что происходит с интернетом", "Bufferbloat", "Оценка A–F не используется", "не является заключением", "own", "1.3.0.1"} {
		if want == "own" {
			continue // no server-name assertion for httptest
		}
		if !strings.Contains(h, want) {
			t.Errorf("HTML missing %q", want)
		}
	}
	if strings.Contains(h, "NaN") || strings.Contains(h, "<script>") {
		t.Fatal("bad HTML content")
	}
}

func TestRunEndpointErrors(t *testing.T) {
	srv, _, _ := localSpeedServer(t, true)
	defer srv.Close()
	cfg := localConfig(srv.URL)
	cfg.PingTargets = []string{"127.0.0.1"}
	cfg.PingCount = 1
	cfg.PingInterval = 1 * time.Millisecond
	cfg.ProbeTimeout = 50 * time.Millisecond
	cfg.DNSTargets = []string{"invalid.invalid"}
	cfg.TCPTargets = []string{"127.0.0.1:1"}
	res := Run(context.Background(), cfg)
	if res.Speed.DownloadBytes != 0 || res.Speed.DownloadError == "" {
		t.Fatalf("download error not recorded: %+v", res.Speed)
	}
	if res.Speed.UploadBytes != 0 || res.Speed.UploadError == "" {
		t.Fatalf("upload error not recorded: %+v", res.Speed)
	}
	if res.Speed.DownloadMbps != 0 || res.Speed.UploadMbps != 0 {
		t.Fatalf("failed speed must not look like a measured 0 Mbps: %+v", res.Speed)
	}
	html, err := RenderHTML(res, "test")
	if err != nil {
		t.Fatal(err)
	}
	h := string(html)
	if !strings.Contains(h, "Скорость измерена не полностью") || !strings.Contains(h, "HTTP 500") {
		t.Fatal("report should expose endpoint error")
	}
	if !strings.Contains(h, "Недостаточно данных для оценки bufferbloat") {
		t.Fatal("report should not claim bufferbloat when phases have no probes")
	}
}

func TestRunCanceledReturnsPartial(t *testing.T) {
	srv, _, _ := localSpeedServer(t, false)
	defer srv.Close()
	cfg := localConfig(srv.URL)
	cfg.PingTargets = []string{"a", "b", "c"}
	cfg.PingCount = 5
	cfg.PingInterval = 50 * time.Millisecond
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
	defer cancel()
	start := time.Now()
	res := Run(ctx, cfg)
	if time.Since(start) > 2*time.Second {
		t.Fatalf("Run ignored cancellation for too long: %v", time.Since(start))
	}
	if len(res.Problems) == 0 || !strings.Contains(res.Problems[0], "прервана") {
		t.Fatalf("cancellation problem missing: %v", res.Problems)
	}
}

func TestBufferbloatLabels(t *testing.T) {
	cases := []struct {
		d    float64
		want string
	}{
		{-5, "роста нет"}, {0, "роста нет"}, {5, "небольшой рост"},
		{15, "небольшой рост"}, {16, "заметный рост"}, {50, "заметный рост"},
		{51, "значительный рост"}, {100, "значительный рост"}, {101, "сильный рост"},
	}
	for _, c := range cases {
		if got := BufferbloatLabel(c.d); got != c.want {
			t.Errorf("BufferbloatLabel(%v)=%q, want %q", c.d, got, c.want)
		}
	}
}
