package netcheck

import (
	"context"
	"strings"
	"testing"
)

func TestSummaryGood(t *testing.T) {
	res := Result{
		Ping:        []PingTarget{{Host: "1.5.4.1", Sent: 8, Received: 8, AvgMs: 25, LossPercent: 0}},
		DNS:         []DNSCheck{{Host: "ya.ru", DurationMs: 20, Addresses: []string{"1.2.3.4"}}},
		TCP:         []TCPCheck{{Target: "ya.ru:443", OK: true}},
		Speed:       SpeedResult{DownloadBytes: 1, UploadBytes: 1, DownloadMbps: 55.2, UploadMbps: 18.1},
		Bufferbloat: Bufferbloat{Sufficient: true, DownloadDeltaMs: ptr(5), UploadDeltaMs: ptr(8)},
	}
	s := Summary(res)
	for _, want := range []string{"Интернет работает хорошо", "скачивание 55,2 Мбит/с", "DNS и TCP отвечают", "не растёт"} {
		if !strings.Contains(s, want) {
			t.Errorf("summary missing %q: %s", want, s)
		}
	}
	for _, ban := range []string{"уверен", "виноват провайдер", "плохой интернет"} {
		if strings.Contains(strings.ToLower(s), ban) {
			t.Errorf("summary contains %q: %s", ban, s)
		}
	}
	if got := strings.Count(s, "."); got != 3 {
		t.Errorf("expected 3 sentences (3 periods), got %d: %s", got, s)
	}
}

func TestSummaryDNSProblem(t *testing.T) {
	res := Result{
		Ping:  []PingTarget{{Host: "1.5.4.1", Sent: 8, Received: 8, AvgMs: 25}},
		DNS:   []DNSCheck{{Host: "ya.ru", Error: "lookup failed"}, {Host: "google.com", Addresses: []string{"1.2.3.4"}}},
		TCP:   []TCPCheck{{Target: "ya.ru:443", OK: true}},
		Speed: SpeedResult{DownloadBytes: 1, DownloadMbps: 40},
	}
	s := Summary(res)
	for _, want := range []string{"Есть проблемы с интернетом", "не все адреса DNS открылись", "сайты могут не загружаться", "Что проверить"} {
		if !strings.Contains(s, want) {
			t.Errorf("summary missing %q: %s", want, s)
		}
	}
	if strings.Contains(s, "работает хорошо") {
		t.Errorf("must not claim good internet: %s", s)
	}
}

func TestSummaryICMPBlockedIsNotBad(t *testing.T) {
	res := Result{
		Ping:  []PingTarget{{Host: "1.5.4.1", Sent: 8, Received: 0, LossPercent: 100}},
		DNS:   []DNSCheck{{Host: "ya.ru", Addresses: []string{"1.2.3.4"}}},
		TCP:   []TCPCheck{{Target: "ya.ru:443", OK: true}},
		Speed: SpeedResult{DownloadBytes: 1, UploadBytes: 1, DownloadMbps: 30, UploadMbps: 10},
	}
	s := Summary(res)
	for _, want := range []string{"работает хорошо", "ICMP не ответил", "не потеря интернета"} {
		if !strings.Contains(s, want) {
			t.Errorf("summary missing %q: %s", want, s)
		}
	}
	for _, ban := range []string{"потери пакетов", "Есть проблемы"} {
		if strings.Contains(s, ban) {
			t.Errorf("ICMP block must not be reported as loss/problem: %s", s)
		}
	}
}

func TestSummaryBloat(t *testing.T) {
	res := Result{
		DNS:         []DNSCheck{{Host: "ya.ru", Addresses: []string{"1.2.3.4"}}},
		TCP:         []TCPCheck{{Target: "ya.ru:443", OK: true}},
		Speed:       SpeedResult{DownloadBytes: 1, DownloadMbps: 50},
		Bufferbloat: Bufferbloat{Sufficient: true, DownloadDeltaMs: ptr(120), UploadDeltaMs: ptr(10)},
	}
	s := Summary(res)
	for _, want := range []string{"Есть проблемы", "задержка сильно растёт", "могут лагать звонки и игры", "ограничьте фоновые загрузки"} {
		if !strings.Contains(s, want) {
			t.Errorf("summary missing %q: %s", want, s)
		}
	}
}

func TestSummaryCancelled(t *testing.T) {
	s := Summary(Result{Problems: []string{"Проверка прервана или превысила общий тайм-аут; часть результатов недоступна."}})
	if !strings.Contains(s, "прервана") || !strings.Contains(s, "неполный") {
		t.Errorf("cancelled summary: %s", s)
	}
}

func TestSummaryNoSpeed(t *testing.T) {
	res := Result{
		Ping: []PingTarget{{Host: "1.5.4.1", Sent: 8, Received: 8, AvgMs: 30}},
		DNS:  []DNSCheck{{Host: "ya.ru", Addresses: []string{"1.2.3.4"}}},
		TCP:  []TCPCheck{{Target: "ya.ru:443", OK: true}},
	}
	s := Summary(res)
	for _, want := range []string{"скорость измерить не удалось", "DNS и TCP отвечают"} {
		if !strings.Contains(s, want) {
			t.Errorf("summary missing %q: %s", want, s)
		}
	}
}

func ptr(f float64) *float64 { return &f }

func TestRunProgressStages(t *testing.T) {
	srv, _, _ := localSpeedServer(t, false)
	defer srv.Close()
	cfg := localConfig(srv.URL)
	seen := map[string]bool{}
	var stages []string
	var sawLatency, sawDownload, sawUpload bool
	cfg.OnProgress = func(p Progress) {
		if p.Total != 6 || p.Done < 0 || p.Done > 6 || p.Label == "" {
			t.Errorf("bad progress event: %+v", p)
		}
		if !seen[p.Stage] {
			seen[p.Stage] = true
			stages = append(stages, p.Stage)
		}
		if p.Metrics != nil {
			if p.Metrics.LatencyMs != nil {
				sawLatency = true
			}
			if p.Metrics.DownloadMbps != nil {
				sawDownload = true
			}
			if p.Metrics.UploadMbps != nil {
				sawUpload = true
			}
		}
	}
	Run(context.Background(), cfg)
	for _, want := range []string{"ping", "dns", "tcp", "idle", "download", "upload", "done"} {
		if !seen[want] {
			t.Errorf("missing progress stage %q (got %v)", want, stages)
		}
	}
	// The UI reads structured live values; none of them may be derived from
	// display text. Latency comes from the ping/idle phases, and both speeds
	// from their own measured phases.
	if !sawLatency || !sawDownload || !sawUpload {
		t.Errorf("progress metrics missing: latency=%v download=%v upload=%v", sawLatency, sawDownload, sawUpload)
	}
}
