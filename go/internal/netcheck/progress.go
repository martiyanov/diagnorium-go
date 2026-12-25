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
