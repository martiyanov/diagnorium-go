package netcheck

import "strings"

func netStageLabel(stage string) string {
	switch stage {
	case "connection":
		return "Проверяем подключение"
	case "ping":
		return "Проверяем задержку и потери (ICMP)"
	case "dns":
		return "Проверяем DNS"
	case "tcp":
		return "Проверяем TCP :443"
	case "idle":
		return "Проверяем задержку без нагрузки"
	case "download":
		return "Измеряем скорость скачивания и задержку под нагрузкой"
	case "upload":
		return "Измеряем скорость отдачи и задержку под нагрузкой"
	case "done":
		return "Проверка завершена"
	default:
		return "Проверяем интернет"
	}
}

func pingDetail(rows []PingTarget) string {
	for _, p := range rows {
		if p.Received > 0 {
			return "ICMP " + p.Host + ": " + fmtN(p.AvgMs, 0) + " мс, потери " + fmtN(p.LossPercent, 0) + "%"
		}
	}
	if len(rows) > 0 {
		return "ICMP не ответил — проверяем DNS и TCP"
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
	return "DNS: " + fmtN(float64(ok), 0) + " из " + fmtN(float64(len(rows)), 0) + " имён"
}

func tcpDetail(rows []TCPCheck) string {
	ok := 0
	for _, t := range rows {
		if t.OK {
			ok++
		}
	}
	return "TCP :443: " + fmtN(float64(ok), 0) + " из " + fmtN(float64(len(rows)), 0) + " соединений"
}

func speedDetail(s SpeedResult) string {
	parts := []string{}
	if s.DownloadBytes > 0 {
		parts = append(parts, "скачивание "+fmtN(s.DownloadMbps, 1)+" Мбит/с")
	}
	if s.UploadBytes > 0 {
		parts = append(parts, "отдача "+fmtN(s.UploadMbps, 1)+" Мбит/с")
	}
	if len(parts) == 0 {
		return "Скорость измерить не удалось"
	}
	return strings.Join(parts, ", ")
}

func shortNetError(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return "ошибка"
	}
	if len([]rune(s)) > 60 {
		return string([]rune(s)[:60]) + "…"
	}
	return s
}
