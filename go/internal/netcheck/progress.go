package netcheck

import "strings"

func netStageLabel(stage string) string {
	switch stage {
	case "connection":
		return tr("Проверяем подключение", "Checking the connection")
	case "ping":
		return tr("Проверяем задержку и потери (ICMP)", "Checking latency and loss (ICMP)")
	case "dns":
		return tr("Проверяем DNS", "Checking DNS")
	case "tcp":
		return tr("Проверяем TCP :443", "Checking TCP :443")
	case "idle":
		return tr("Проверяем задержку без нагрузки", "Checking latency without load")
	case "download":
		return tr("Измеряем скорость скачивания и задержку под нагрузкой", "Measuring download speed and latency under load")
	case "upload":
		return tr("Измеряем скорость отдачи и задержку под нагрузкой", "Measuring upload speed and latency under load")
	case "done":
		return tr("Проверка завершена", "Check complete")
	default:
		return tr("Проверяем интернет", "Checking the internet")
	}
}

func pingDetail(rows []PingTarget) string {
	for _, p := range rows {
		if p.Received > 0 {
			return trf("ICMP %s: %s мс, потери %s%%", "ICMP %s: %s ms, loss %s%%", p.Host, fmtN(p.AvgMs, 0), fmtN(p.LossPercent, 0))
		}
	}
	if len(rows) > 0 {
		return tr("ICMP не ответил — проверяем DNS и TCP", "ICMP did not answer — checking DNS and TCP")
	}
	return ""
}

func dnsDetail(rows []DNSCheck) string {
	ok := 0
	for _, d := range rows {
		if d.Error == "" {
			ok++
		}
	}
	return trf("DNS: %s из %s имён", "DNS: %s of %s names", fmtN(float64(ok), 0), fmtN(float64(len(rows)), 0))
}

func tcpDetail(rows []TCPCheck) string {
	ok := 0
	for _, t := range rows {
		if t.OK {
			ok++
		}
	}
	return trf("TCP :443: %s из %s соединений", "TCP :443: %s of %s connections", fmtN(float64(ok), 0), fmtN(float64(len(rows)), 0))
}

func speedDetail(s SpeedResult) string {
	parts := []string{}
	if s.DownloadBytes > 0 {
		parts = append(parts, trf("скачивание %s Мбит/с", "download %s Mbit/s", fmtN(s.DownloadMbps, 1)))
	}
	if s.UploadBytes > 0 {
		parts = append(parts, trf("отдача %s Мбит/с", "upload %s Mbit/s", fmtN(s.UploadMbps, 1)))
	}
	if len(parts) == 0 {
		return tr("Скорость измерить не удалось", "Could not measure speed")
	}
	return strings.Join(parts, ", ")
}

func shortNetError(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return tr("ошибка", "error")
	}
	if len([]rune(s)) > 60 {
		return string([]rune(s)[:60]) + "…"
	}
	return s
}

func f64ptr(v float64) *float64 { return &v }

// pingMetrics summarizes the ping targets for the live UI. A target that did
// not answer contributes loss only; absence of valid replies leaves latency nil.
func pingMetrics(rows []PingTarget) *ProgressMetrics {
	if len(rows) == 0 {
		return nil
	}
	var sum float64
	var n int
	var maxLoss float64
	var haveLoss bool
	for _, p := range rows {
		if p.Received > 0 {
			sum += p.AvgMs
			n++
		}
		if p.Sent > 0 {
			haveLoss = true
			if p.LossPercent > maxLoss {
				maxLoss = p.LossPercent
			}
		}
	}
	m := &ProgressMetrics{}
	if n > 0 {
		m.LatencyMs = f64ptr(sum / float64(n))
	}
	if haveLoss {
		m.LossPercent = f64ptr(maxLoss)
	}
	if m.LatencyMs == nil && m.LossPercent == nil {
		return nil
	}
	return m
}

// latencyOf returns the latest available median latency: upload phase first,
// then download, then idle. Absent phases are skipped rather than reported as 0.
func latencyOf(stats ...LatencyStats) *float64 {
	for i := len(stats) - 1; i >= 0; i-- {
		if stats[i].Count > 0 {
			return f64ptr(stats[i].MedianMs)
		}
	}
	return nil
}

// speedProgressMetrics builds the live values sent with download/upload stage
// updates. Only measured values are included: a failed or skipped speed stays
// nil so the UI can keep showing "—" instead of 0 Mbit/s.
func speedProgressMetrics(sr SpeedResult, bq Bufferbloat) *ProgressMetrics {
	m := &ProgressMetrics{}
	if sr.DownloadMbps > 0 && sr.DownloadError == "" {
		m.DownloadMbps = f64ptr(sr.DownloadMbps)
	}
	if sr.UploadMbps > 0 && sr.UploadError == "" {
		m.UploadMbps = f64ptr(sr.UploadMbps)
	}
	m.LatencyMs = latencyOf(bq.DuringUpload, bq.DuringDownload, bq.Idle)
	if m.DownloadMbps == nil && m.UploadMbps == nil && m.LatencyMs == nil {
		return nil
	}
	return m
}
