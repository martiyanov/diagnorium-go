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
//
// The run starts with the connection chain "Компьютер → Роутер → Внешняя
// сеть → DNS". When the adapter is off, there is no default route, or the
// external reachability preflight gets no answer, the chain is reported right
// away and the ping/DNS/TCP/speed scenario is not started: there is nothing
// to measure and waiting for its timeouts would only delay the report.
func Run(ctx context.Context, cfg Config) Result {
	cfg = cfg.withDefaults()
	if cfg.Probe == nil {
		cfg.Probe = platformProbe()
	}
	if cfg.GatewayProbe == nil {
		cfg.GatewayProbe = defaultGatewayProbe(cfg)
	}
	started := time.Now()
	res := Result{Version: cfg.Version, StartedAt: started.UTC()}
	const netTotal = 6
	progress := func(done int, stage, detail string) {
		if cfg.OnProgress != nil {
			cfg.OnProgress(Progress{Stage: stage, Label: netStageLabel(stage), Detail: detail, Done: done, Total: netTotal})
		}
	}
	progressChain := func(done int, stage, detail string, chain []ChainLink) {
		if cfg.OnProgress != nil {
			cfg.OnProgress(Progress{Stage: stage, Label: netStageLabel(stage), Detail: detail, Done: done, Total: netTotal, Chain: chain})
		}
	}
	progressWithMetrics := func(done int, stage, detail string, m *ProgressMetrics) {
		if cfg.OnProgress != nil {
			cfg.OnProgress(Progress{Stage: stage, Label: netStageLabel(stage), Detail: detail, Done: done, Total: netTotal, Metrics: m})
		}
	}
	addCancelProblem := func() {
		res.Problems = append(res.Problems, tr("Проверка прервана или превысила общий тайм-аут; часть результатов недоступна.", "The check was interrupted or exceeded the overall timeout; some results are unavailable."))
	}

	// ---- connection chain: Компьютер → Роутер → Внешняя сеть → DNS ----
	progressChain(0, "connection", tr("Проверяем сетевой адаптер и шлюз…", "Checking the network adapter and gateway…"), nil)

	info, infoErr := cfg.NetworkInfo()
	infoErrStr := ""
	if infoErr != nil {
		infoErrStr = infoErr.Error()
	}
	gateway := GatewayProbeResult{}
	gatewayChecked := false
	if infoErr == nil && info.AdapterUp && info.HasGateway {
		gatewayChecked = true
		gateway = cfg.GatewayProbe(ctx, info.Gateway, cfg.GatewayTimeout)
	}
	progressChain(0, "connection", interimDetail(info, infoErrStr, gateway, gatewayChecked), interimChain(info, infoErrStr, gateway, gatewayChecked))

	skipReason := ""
	switch {
	case infoErr == nil && !info.AdapterUp:
		skipReason = "сетевой адаптер не подключён"
	case infoErr == nil && info.AdapterUp && info.RouteKnown && !info.HasGateway:
		skipReason = "нет маршрута по умолчанию"
	}
	if skipReason == "" {
		switch {
		case ctx.Err() != nil:
			skipReason = "проверка прервана"
		case !preflightReachable(ctx, cfg):
			if ctx.Err() != nil {
				skipReason = "проверка прервана"
			} else {
				skipReason = "внешняя сеть недоступна"
			}
		}
	}

	if skipReason != "" {
		// Nothing outside answered (or there is no adapter/route): report the
		// chain at once and do not start the long ping/DNS/TCP/speed scenario.
		if ctx.Err() != nil {
			addCancelProblem()
		}
		res.Connection = ClassifyChain(ChainInput{
			Info:            info,
			InfoErr:         infoErrStr,
			Gateway:         gateway,
			GatewayChecked:  gatewayChecked,
			PreflightFailed: skipReason == "внешняя сеть недоступна",
			SkipReason:      skipReason,
		})
		reason := skipReason
		if ctx.Err() != nil {
			reason = "проверка прервана"
		}
		reasonText := skipReasonText(reason)
		res.Speed = SpeedResult{
			Server: speedServerLabel(), Endpoint: cfg.SpeedBaseURL,
			Skipped: true, SkipReason: reasonText,
		}
		res.Bufferbloat = Bufferbloat{ProbeTarget: cfg.ProbeTarget, Note: tr("Тест скорости и bufferbloat не запускались: ", "Speed and bufferbloat tests did not run: ") + reasonText + "."}
		if ctx.Err() == nil {
			res.Problems = append(res.Problems, skipProblem(skipReason))
		}
		res.Connection.SpeedSkipped = true
		res.Connection.SkipReason = reasonText
		res.Connection.Facts = connectionFacts(info, infoErrStr, gateway, gatewayChecked, res, false)
		res.DurationSeconds = time.Since(started).Seconds()
		progressChain(0, "done", tr("Проверка завершена: тест скорости и bufferbloat не запускались (", "Check finished: speed and bufferbloat tests did not run (")+reasonText+")", res.Connection.Links)
		return res
	}

	progress(0, "ping", "")

	for _, host := range cfg.PingTargets {
		if ctx.Err() != nil {
			break
		}
		res.Ping = append(res.Ping, measurePing(ctx, cfg, host))
	}
	progressWithMetrics(1, "dns", pingDetail(res.Ping), pingMetrics(res.Ping))
	for _, host := range cfg.DNSTargets {
		if ctx.Err() != nil {
			break
		}
		res.DNS = append(res.DNS, measureDNS(ctx, cfg, host))
	}
	progressWithMetrics(2, "tcp", dnsDetail(res.DNS), pingMetrics(res.Ping))
	for _, target := range cfg.TCPTargets {
		if ctx.Err() != nil {
			break
		}
		res.TCP = append(res.TCP, measureTCP(ctx, cfg, target))
	}

	res.Connection = ClassifyChain(ChainInput{
		Info: info, InfoErr: infoErrStr,
		Gateway: gateway, GatewayChecked: gatewayChecked,
		ChecksRan: true,
		Cancelled: ctx.Err() != nil,
		Ping:      res.Ping, DNS: res.DNS, TCP: res.TCP,
	})
	progressChain(3, "idle", tcpDetail(res.TCP), res.Connection.Links)

	if cfg.SkipSpeed {
		res.Speed = SpeedResult{
			Server: speedServerLabel(), Endpoint: cfg.SpeedBaseURL,
			Skipped: true, SkipReason: tr("измерение скорости отключено", "speed test disabled"),
		}
		res.Bufferbloat = Bufferbloat{ProbeTarget: cfg.ProbeTarget, Note: tr("Измерение скорости пропущено — bufferbloat не измерялся.", "Speed measurement skipped — bufferbloat was not measured.")}
		res.Connection.SpeedSkipped = true
		if res.Connection.SkipReason == "" {
			res.Connection.SkipReason = tr("измерение скорости отключено", "speed test disabled")
		}
	} else if res.Connection.SpeedSkipped {
		reason := res.Connection.SkipReason
		if reason == "" {
			reason = tr("внешняя сеть недоступна", "external network is unreachable")
		}
		res.Speed = SpeedResult{
			Server: speedServerLabel(), Endpoint: cfg.SpeedBaseURL,
			Skipped: true, SkipReason: reason,
		}
		res.Bufferbloat = Bufferbloat{ProbeTarget: cfg.ProbeTarget, Note: tr("Тест скорости и bufferbloat не запускались: ", "Speed and bufferbloat tests did not run: ") + skipReasonText(reason) + "."}
	} else {
		res.Speed, res.Bufferbloat = measureSpeed(ctx, cfg)
	}

	doneDetail := speedDetail(res.Speed)
	if res.Speed.Skipped {
		doneDetail = tr("Тест скорости не запускался: ", "Speed test did not run: ") + res.Speed.SkipReason
	}
	progressChain(6, "done", doneDetail, res.Connection.Links)

	if ctx.Err() != nil {
		addCancelProblem()
	}
	allPingFailed := len(res.Ping) > 0
	for _, p := range res.Ping {
		if p.Received > 0 {
			allPingFailed = false
		}
	}
	if allPingFailed {
		res.Problems = append(res.Problems, tr("ICMP не получил ответа ни от одного узла. Провайдер или сеть может блокировать ICMP; смотрите DNS/TCP.", "ICMP got no response from any host. The provider or network may be blocking ICMP; see DNS/TCP."))
	}
	allTCPFailed := len(res.TCP) > 0
	for _, t := range res.TCP {
		if t.OK {
			allTCPFailed = false
		}
	}
	if allTCPFailed {
		res.Problems = append(res.Problems, tr("Ни одно TCP-подключение к порту 443 не удалось; проверьте соединение, DNS и VPN.", "No TCP connection to port 443 succeeded; check the connection, DNS and VPN."))
	}
	res.Connection.Facts = connectionFacts(info, infoErrStr, gateway, gatewayChecked, res, true)
	res.DurationSeconds = time.Since(started).Seconds()
	return res
}

func skipProblem(reason string) string {
	switch reason {
	case "сетевой адаптер не подключён":
		return tr("Сетевой адаптер не подключён: проверка внешней сети, DNS и скорости не выполнялась.", "The network adapter is not connected: the external network, DNS and speed checks were not run.")
	case "нет маршрута по умолчанию":
		return tr("Маршрут по умолчанию не найден: проверка внешней сети, DNS и скорости не выполнялась.", "No default route was found: the external network, DNS and speed checks were not run.")
	case "внешняя сеть недоступна":
		return tr("Внешняя сеть недоступна: контрольные адреса не ответили. DNS и скорость не проверялись.", "The external network is unreachable: the control addresses did not respond. DNS and speed were not checked.")
	case "проверка прервана":
		return tr("Проверка прервана до начала измерений.", "The check was interrupted before measurements started.")
	default:
		return tr("Проверка цепочки подключения не выполнена.", "The connection chain check was not run.")
	}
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
		t.Error = tr("проверка не выполнена", "check not run")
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
	sr := SpeedResult{Server: speedServerLabel(), Endpoint: cfg.SpeedBaseURL}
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
			protocol = tr("ICMP (недоступен)", "ICMP (unavailable)")
		}
	}
	bq.ProbeProtocol = protocol
	if cfg.OnProgress != nil {
		cfg.OnProgress(Progress{Stage: "idle", Label: netStageLabel("idle"), Detail: tr("Задержка без нагрузки…", "Latency without load…"), Done: 3, Total: 6})
	}

	idleVals := probeSeries(ctx, probe, cfg.ProbeTarget, cfg.IdleCount, cfg.ProbeInterval, cfg.ProbeTimeout)
	bq.Idle = snapshotProbes(idleVals)

	if cfg.OnProgress != nil {
		cfg.OnProgress(Progress{Stage: "download", Label: netStageLabel("download"), Detail: tr("Задержка без нагрузки: ", "Latency without load: ") + fmtN(bq.Idle.MedianMs, 1) + tr(" мс", " ms"), Done: 4, Total: 6, Metrics: speedProgressMetrics(sr, bq)})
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
		dl := tr("Скачивание: ", "Download: ") + fmtN(sr.DownloadMbps, 1) + tr(" Мбит/с", " Mbit/s")
		if sr.DownloadError != "" {
			dl = tr("Скачивание не измерилось: ", "Download not measured: ") + shortNetError(sr.DownloadError)
		}
		cfg.OnProgress(Progress{Stage: "upload", Label: netStageLabel("upload"), Detail: dl, Done: 5, Total: 6, Metrics: speedProgressMetrics(sr, bq)})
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
		bq.Note = tr("Недостаточно данных для оценки bufferbloat: нужно не менее 3 валидных проб в каждой фазе.", "Not enough data to assess bufferbloat: at least 3 valid probes are needed in each phase.")
	}
	// One more live update after the upload phase so the UI can show the
	// measured upload speed even though the final "done" event follows.
	if cfg.OnProgress != nil {
		up := tr("Отдача: ", "Upload: ") + fmtN(sr.UploadMbps, 1) + tr(" Мбит/с", " Mbit/s")
		if sr.UploadError != "" {
			up = tr("Отдача не измерилась: ", "Upload not measured: ") + shortNetError(sr.UploadError)
		}
		cfg.OnProgress(Progress{Stage: "upload", Label: netStageLabel("upload"), Detail: up, Done: 5, Total: 6, Metrics: speedProgressMetrics(sr, bq)})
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
			lastErr = fmt.Errorf("%s", tr("сервер не вернул данных", "the server returned no data"))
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
			lastErr = fmt.Errorf("%s", tr("сервер не принял данные", "the server did not accept the data"))
			break
		}
	}
	return total, time.Since(start).Seconds(), lastErr
}

// BufferbloatLabel returns a factual qualitative bucket for a latency delta.
func BufferbloatLabel(deltaMs float64) string {
	switch {
	case deltaMs <= 0:
		return tr("роста нет", "no increase")
	case deltaMs <= 15:
		return tr("небольшой рост", "small increase")
	case deltaMs <= 50:
		return tr("заметный рост", "noticeable increase")
	case deltaMs <= 100:
		return tr("значительный рост", "significant increase")
	default:
		return tr("сильный рост", "large increase")
	}
}
