package netcheck

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Run executes the bounded network test in the foreground. It never runs in
// the background and never sends results anywhere. When ctx is cancelled or
// times out, it returns the partial Result with explicit error fields.
func Run(ctx context.Context, cfg Config) Result {
	cfg = cfg.withDefaults()
	if cfg.Probe == nil {
		cfg.Probe = platformProbe()
	}
	started := time.Now()
	res := Result{Version: cfg.Version, StartedAt: started.UTC()}
	const netTotal = 6
	progress := func(done int, stage, detail string) {
		if cfg.OnProgress != nil {
			cfg.OnProgress(Progress{Stage: stage, Label: netStageLabel(stage), Detail: detail, Done: done, Total: netTotal})
		}
	}
	progress(0, "ping", "")

	for _, host := range cfg.PingTargets {
		if ctx.Err() != nil {
			break
		}
		res.Ping = append(res.Ping, measurePing(ctx, cfg, host))
	}
	progress(1, "dns", pingDetail(res.Ping))
	for _, host := range cfg.DNSTargets {
		if ctx.Err() != nil {
			break
		}
		res.DNS = append(res.DNS, measureDNS(ctx, cfg, host))
	}
	progress(2, "tcp", dnsDetail(res.DNS))
	for _, target := range cfg.TCPTargets {
		if ctx.Err() != nil {
			break
		}
		res.TCP = append(res.TCP, measureTCP(ctx, cfg, target))
	}

	progress(3, "idle", tcpDetail(res.TCP))
	if cfg.SkipSpeed {
		res.Speed = SpeedResult{
			Server: "diagnorium.ru (собственный endpoint)", Endpoint: cfg.SpeedBaseURL,
			Skipped: true,
		}
		res.Bufferbloat = Bufferbloat{ProbeTarget: cfg.ProbeTarget, Note: "Измерение скорости пропущено — bufferbloat не измерялся."}
	} else {
		res.Speed, res.Bufferbloat = measureSpeed(ctx, cfg)
	}
	progress(6, "done", speedDetail(res.Speed))

	if ctx.Err() != nil {
		res.Problems = append(res.Problems, "Проверка прервана или превысила общий тайм-аут; часть результатов недоступна.")
	}
	allPingFailed := len(res.Ping) > 0
	for _, p := range res.Ping {
		if p.Received > 0 {
			allPingFailed = false
		}
	}
	if allPingFailed {
		res.Problems = append(res.Problems, "ICMP не получил ответа ни от одного узла. Провайдер или сеть может блокировать ICMP; смотрите DNS/TCP.")
	}
	allTCPFailed := len(res.TCP) > 0
	for _, t := range res.TCP {
		if t.OK {
			allTCPFailed = false
		}
	}
	if allTCPFailed {
		res.Problems = append(res.Problems, "Ни одно TCP-подключение к порту 443 не удалось; проверьте соединение, DNS и VPN.")
	}
	res.DurationSeconds = time.Since(started).Seconds()
	return res
}

func measurePing(ctx context.Context, cfg Config, host string) PingTarget {
	t := PingTarget{Host: host}
	var prev float64
	var jitterSum float64
	var jitterN int
	var lastErr error
	for i := 0; i < cfg.PingCount; i++ {
		if ctx.Err() != nil {
			break
		}
		pctx, cancel := context.WithTimeout(ctx, cfg.ProbeTimeout)
		d, err := cfg.Probe(pctx, host, cfg.ProbeTimeout)
		cancel()
		t.Sent++
		if err != nil {
			lastErr = err
			prev = 0
		} else {
			ms := float64(d) / float64(time.Millisecond)
			t.Received++
			if t.MinMs == 0 || ms < t.MinMs {
				t.MinMs = ms
			}
			if ms > t.MaxMs {
				t.MaxMs = ms
			}
			t.AvgMs += ms
			if prev > 0 {
				jitterSum += math.Abs(ms - prev)
				jitterN++
			}
			prev = ms
		}
		if i < cfg.PingCount-1 {
			select {
			case <-ctx.Done():
			case <-time.After(cfg.PingInterval):
			}
		}
	}
	if t.Sent == 0 {
		t.Error = "проверка не выполнена"
		return t
	}
	t.LossPercent = 100 * float64(t.Sent-t.Received) / float64(t.Sent)
	if t.Received > 0 {
		t.AvgMs /= float64(t.Received)
		if jitterN > 0 {
			t.JitterMs = jitterSum / float64(jitterN)
		}
	} else if lastErr != nil {
		t.Error = lastErr.Error()
	}
	return t
}

func measureDNS(ctx context.Context, cfg Config, host string) DNSCheck {
	c := DNSCheck{Host: host}
	lctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	start := time.Now()
	addrs, err := cfg.Resolver.LookupHost(lctx, host)
	c.DurationMs = float64(time.Since(start)) / float64(time.Millisecond)
	if err != nil {
		c.Error = err.Error()
		return c
	}
	seen := map[string]bool{}
	for _, a := range addrs {
		if !seen[a] {
			seen[a] = true
			c.Addresses = append(c.Addresses, a)
		}
	}
	sort.Strings(c.Addresses)
	if len(c.Addresses) > 4 {
		c.Addresses = c.Addresses[:4]
	}
	return c
}

func measureTCP(ctx context.Context, cfg Config, target string) TCPCheck {
	c := TCPCheck{Target: target}
	d := net.Dialer{Timeout: cfg.TCPTimeout}
	start := time.Now()
	conn, err := d.DialContext(ctx, "tcp", target)
	c.DurationMs = float64(time.Since(start)) / float64(time.Millisecond)
	if err != nil {
		c.Error = err.Error()
		return c
	}
	_ = conn.Close()
	c.OK = true
	return c
}

func tcpProbeTarget(ctx context.Context, host string, timeout time.Duration) (time.Duration, error) {
	if timeout <= 0 {
		timeout = time.Second
	}
	target := host
	if !strings.Contains(target, ":") {
		target = net.JoinHostPort(target, "443")
	}
	d := net.Dialer{Timeout: timeout}
	start := time.Now()
	c, err := d.DialContext(ctx, "tcp", target)
	if err != nil {
		return 0, err
	}
	_ = c.Close()
	return time.Since(start), nil
}

func snapshotProbes(vals []float64) LatencyStats {
	st := LatencyStats{Count: len(vals)}
	if len(vals) == 0 {
		return st
	}
	s := append([]float64(nil), vals...)
	sort.Float64s(s)
	st.MinMs, st.MaxMs = s[0], s[len(s)-1]
	if len(s)%2 == 1 {
		st.MedianMs = s[len(s)/2]
	} else {
		st.MedianMs = (s[len(s)/2-1] + s[len(s)/2]) / 2
	}
	idx := int(math.Ceil(0.95*float64(len(s)))) - 1
	if idx < 0 {
		idx = 0
	}
	if idx >= len(s) {
		idx = len(s) - 1
	}
	st.P95Ms = s[idx]
	return st
}

func probeSeries(ctx context.Context, probe ProbeFunc, target string, count int, interval, timeout time.Duration) []float64 {
	var out []float64
	for i := 0; i < count; i++ {
		if ctx.Err() != nil {
			break
		}
		pctx, cancel := context.WithTimeout(ctx, timeout)
		d, err := probe(pctx, target, timeout)
		cancel()
		if err == nil {
			out = append(out, float64(d)/float64(time.Millisecond))
		}
		if i < count-1 {
			select {
			case <-ctx.Done():
			case <-time.After(interval):
			}
		}
	}
	return out
}

// probeDuring sends one probe immediately and then every interval until stop
// is called. This gives at least one loaded sample even for short transfers.
func probeDuring(ctx context.Context, probe ProbeFunc, target string, interval, timeout time.Duration) func() []float64 {
	stopCh := make(chan struct{})
	resCh := make(chan []float64, 1)
	go func() {
		t := time.NewTicker(interval)
		defer t.Stop()
		var out []float64
		doProbe := func() {
			pctx, cancel := context.WithTimeout(ctx, timeout)
			d, err := probe(pctx, target, timeout)
			cancel()
			if err == nil {
				out = append(out, float64(d)/float64(time.Millisecond))
			}
		}
		doProbe()
		for {
			select {
			case <-ctx.Done():
				resCh <- out
				return
			case <-stopCh:
				resCh <- out
				return
			case <-t.C:
				doProbe()
			}
		}
	}()
	var once sync.Once
	return func() []float64 {
		once.Do(func() { close(stopCh) })
		return <-resCh
	}
}

func measureSpeed(ctx context.Context, cfg Config) (SpeedResult, Bufferbloat) {
	sr := SpeedResult{Server: "diagnorium.ru (собственный endpoint)", Endpoint: cfg.SpeedBaseURL}
	bq := Bufferbloat{ProbeTarget: cfg.ProbeTarget}
	probe := cfg.Probe
	protocol := "ICMP"
	if _, err := probe(ctx, cfg.ProbeTarget, cfg.ProbeTimeout); err != nil {
		// ICMP may be blocked by policy/provider. Use TCP to port 443 for all
		// bufferbloat phases, so latency stays comparable across phases.
		if _, err2 := tcpProbeTarget(ctx, cfg.ProbeTarget, cfg.ProbeTimeout); err2 == nil {
			probe = tcpProbeTarget
			protocol = "TCP 443"
		} else {
			protocol = "ICMP (недоступен)"
		}
	}
	bq.ProbeProtocol = protocol
	if cfg.OnProgress != nil {
		cfg.OnProgress(Progress{Stage: "idle", Label: netStageLabel("idle"), Detail: "Задержка без нагрузки…", Done: 3, Total: 6})
	}

	idleVals := probeSeries(ctx, probe, cfg.ProbeTarget, cfg.IdleCount, cfg.ProbeInterval, cfg.ProbeTimeout)
	bq.Idle = snapshotProbes(idleVals)

	if cfg.OnProgress != nil {
		cfg.OnProgress(Progress{Stage: "download", Label: netStageLabel("download"), Detail: "Задержка без нагрузки: " + fmtN(bq.Idle.MedianMs, 1) + " мс", Done: 4, Total: 6})
	}
	// ---- download phase ----
	stopDown := probeDuring(ctx, probe, cfg.ProbeTarget, cfg.ProbeInterval, cfg.ProbeTimeout)
	dlBytes, dlSecs, dlErr := downloadPhase(ctx, cfg)
	downVals := stopDown()
	bq.DuringDownload = snapshotProbes(downVals)
	sr.DownloadBytes = dlBytes
	sr.DownloadSeconds = dlSecs
	if dlBytes > 0 && dlSecs > 0 {
		sr.DownloadMbps = float64(dlBytes) * 8 / dlSecs / 1_000_000
	}
	if dlErr != nil {
		sr.DownloadError = dlErr.Error()
	}

	select {
	case <-ctx.Done():
	case <-time.After(cfg.RecoveryTime):
	}

	if cfg.OnProgress != nil {
		dl := "Скачивание: " + fmtN(sr.DownloadMbps, 1) + " Мбит/с"
		if sr.DownloadError != "" {
			dl = "Скачивание не измерилось: " + shortNetError(sr.DownloadError)
		}
		cfg.OnProgress(Progress{Stage: "upload", Label: netStageLabel("upload"), Detail: dl, Done: 5, Total: 6})
	}
	// ---- upload phase ----
	stopUp := probeDuring(ctx, probe, cfg.ProbeTarget, cfg.ProbeInterval, cfg.ProbeTimeout)
	upBytes, upSecs, upErr := uploadPhase(ctx, cfg)
	upVals := stopUp()
	bq.DuringUpload = snapshotProbes(upVals)
	sr.UploadBytes = upBytes
	sr.UploadSeconds = upSecs
	if upBytes > 0 && upSecs > 0 {
		sr.UploadMbps = float64(upBytes) * 8 / upSecs / 1_000_000
	}
	if upErr != nil {
		sr.UploadError = upErr.Error()
	}

	if bq.Idle.Count > 0 && bq.DuringDownload.Count > 0 {
		d := bq.DuringDownload.MedianMs - bq.Idle.MedianMs
		bq.DownloadDeltaMs = &d
	}
	if bq.Idle.Count > 0 && bq.DuringUpload.Count > 0 {
		d := bq.DuringUpload.MedianMs - bq.Idle.MedianMs
		bq.UploadDeltaMs = &d
	}
	bq.Sufficient = bq.Idle.Count >= 3 && bq.DuringDownload.Count >= 3 && bq.DuringUpload.Count >= 3
	if !bq.Sufficient {
		bq.Note = "Недостаточно данных для оценки bufferbloat: нужно не менее 3 валидных проб в каждой фазе."
	}
	return sr, bq
}

func speedURL(base, path string) string {
	return strings.TrimRight(base, "/") + path
}

func downloadOnce(ctx context.Context, cfg Config, n int64) (int64, float64, error) {
	rctx, cancel := context.WithTimeout(ctx, cfg.DownloadRequestTimeout)
	defer cancel()
	u := speedURL(cfg.SpeedBaseURL, "/down?bytes="+strconv.FormatInt(n, 10))
	req, err := http.NewRequestWithContext(rctx, http.MethodGet, u, nil)
	if err != nil {
		return 0, 0, err
	}
	req.Header.Set("User-Agent", "Diagnorium-netcheck/"+cfg.Version)
	start := time.Now()
	resp, err := cfg.HTTPClient.Do(req)
	if err != nil {
		return 0, time.Since(start).Seconds(), err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 0, time.Since(start).Seconds(), fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	written, rerr := io.Copy(io.Discard, io.LimitReader(resp.Body, n))
	return written, time.Since(start).Seconds(), rerr
}

func uploadOnce(ctx context.Context, cfg Config, payload []byte) (int64, float64, error) {
	rctx, cancel := context.WithTimeout(ctx, cfg.UploadRequestTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(rctx, http.MethodPost, speedURL(cfg.SpeedBaseURL, "/up"), bytes.NewReader(payload))
	if err != nil {
		return 0, 0, err
	}
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("User-Agent", "Diagnorium-netcheck/"+cfg.Version)
	start := time.Now()
	resp, err := cfg.HTTPClient.Do(req)
	if err != nil {
		return 0, time.Since(start).Seconds(), err
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	_ = resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return 0, time.Since(start).Seconds(), fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return int64(len(payload)), time.Since(start).Seconds(), nil
}

func downloadPhase(ctx context.Context, cfg Config) (int64, float64, error) {
	start := time.Now()
	var total int64
	var lastErr error
	for {
		elapsed := time.Since(start)
		if total > 0 && elapsed >= cfg.DownloadMinDuration {
			break
		}
		if total >= cfg.DownloadMaxBytes {
			break
		}
		if ctx.Err() != nil {
			lastErr = ctx.Err()
			break
		}
		n := cfg.DownloadChunkBytes
		if left := cfg.DownloadMaxBytes - total; n > left {
			n = left
		}
		b, _, err := downloadOnce(ctx, cfg, n)
		total += b
		if err != nil {
			lastErr = err
			break
		}
		if b == 0 {
			lastErr = fmt.Errorf("сервер не вернул данных")
			break
		}
	}
	return total, time.Since(start).Seconds(), lastErr
}

func uploadPhase(ctx context.Context, cfg Config) (int64, float64, error) {
	start := time.Now()
	chunk := cfg.UploadChunkBytes
	if chunk > cfg.UploadMaxBytes {
		chunk = cfg.UploadMaxBytes
	}
	if chunk <= 0 {
		chunk = 1 << 20
	}
	var payload []byte
	var total int64
	var lastErr error
	for {
		elapsed := time.Since(start)
		if total > 0 && elapsed >= cfg.UploadMinDuration {
			break
		}
		if total >= cfg.UploadMaxBytes {
			break
		}
		if ctx.Err() != nil {
			lastErr = ctx.Err()
			break
		}
		n := chunk
		if left := cfg.UploadMaxBytes - total; n > left {
			n = left
		}
		if len(payload) < int(n) {
			payload = make([]byte, n)
		}
		b, _, err := uploadOnce(ctx, cfg, payload[:n])
		total += b
		if err != nil {
			lastErr = err
			break
		}
		if b == 0 {
			lastErr = fmt.Errorf("сервер не принял данные")
			break
		}
	}
	return total, time.Since(start).Seconds(), lastErr
}

// BufferbloatLabel returns a factual qualitative bucket for a latency delta.
func BufferbloatLabel(deltaMs float64) string {
	switch {
	case deltaMs <= 0:
		return "роста нет"
	case deltaMs <= 15:
		return "небольшой рост"
	case deltaMs <= 50:
		return "заметный рост"
	case deltaMs <= 100:
		return "значительный рост"
	default:
		return "сильный рост"
	}
}
