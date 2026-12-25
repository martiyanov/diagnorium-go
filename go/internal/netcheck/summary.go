package netcheck

import (
	"fmt"
	"strings"
)

// Summary returns 2–3 plain-language sentences for the top of the network
// report: is the internet working, what exactly is wrong (if anything), what
// it may affect and what to check. It never assigns a provider verdict.
func Summary(res Result) string {
	pingOK, pingTotal := 0, len(res.Ping)
	loss, avg := 0.0, 0.0
	havePing := false
	for _, p := range res.Ping {
		if p.Received > 0 {
			pingOK++
			if !havePing {
				avg, loss, havePing = p.AvgMs, p.LossPercent, true
			}
			if p.LossPercent > loss {
				loss = p.LossPercent
			}
		}
	}
	dnsOK, dnsTotal := 0, len(res.DNS)
	for _, d := range res.DNS {
		if d.Error == "" {
			dnsOK++
		}
	}
	tcpOK, tcpTotal := 0, len(res.TCP)
	for _, t := range res.TCP {
		if t.OK {
			tcpOK++
		}
	}
	hasDown := res.Speed.DownloadBytes > 0
	hasUp := res.Speed.UploadBytes > 0
	hasSpeed := hasDown || hasUp
	cancelled := false
	for _, p := range res.Problems {
		if strings.Contains(strings.ToLower(p), "прервана") {
			cancelled = true
		}
	}
	if cancelled {
		return "Проверка интернета прервана, поэтому вывод неполный. Запустите тест ещё раз, когда сможете не закрывать приложение."
	}
	if len(res.Connection.Links) == 4 {
		if s := chainSummary(res); s != "" {
			return s
		}
	}

	var problems, consequences, checks []string
	addProblem := func(p, c, chk string) {
		problems = append(problems, p)
		if c != "" {
			consequences = append(consequences, c)
		}
		if chk != "" {
			checks = append(checks, chk)
		}
	}
	if dnsTotal > 0 && dnsOK < dnsTotal {
		addProblem("не все адреса DNS открылись", "сайты могут не загружаться", "проверьте VPN, DNS и роутер")
	}
	if tcpTotal > 0 && tcpOK < tcpTotal {
		addProblem("не все TCP-подключения на порт 443 прошли", "часть сайтов и сервисов может быть недоступна", "проверьте VPN, прокси и фильтрацию")
	}
	icmpBlocked := pingTotal > 0 && pingOK == 0 && (dnsOK > 0 || tcpOK > 0)
	if pingTotal > 0 && pingOK == 0 && !icmpBlocked {
		addProblem("ICMP, DNS и TCP не ответили", "интернет, судя по этим адресам, недоступен", "проверьте кабель или Wi‑Fi, роутер и VPN")
	}
	if havePing && loss >= 5 {
		addProblem("потери пакетов "+fmtN(loss, 0)+"%", "звонки и игры могут прерываться", "проверьте Wi‑Fi, роутер и загрузку канала")
	}
	if havePing && avg > 200 {
		addProblem("высокая задержка "+fmtN(avg, 0)+" мс", "сайты и звонки будут отзываться медленно", "проверьте Wi‑Fi, VPN и роутер")
	}
	if hasDown && res.Speed.DownloadMbps > 0 && res.Speed.DownloadMbps < 10 {
		addProblem("низкая скорость скачивания "+fmtN(res.Speed.DownloadMbps, 1)+" Мбит/с", "загрузки и обновления будут идти медленно", "проверьте Wi‑Fi, VPN, фоновые загрузки и тариф")
	}
	bloatHigh := res.Bufferbloat.Sufficient && maxBloat(res) >= 50
	if bloatHigh {
		addProblem("задержка сильно растёт под нагрузкой (до "+fmtN(maxBloat(res), 0)+" мс)", "во время скачивания могут лагать звонки и игры", "проверьте Wi‑Fi и роутер; ограничьте фоновые загрузки")
	}

	var facts []string
	if hasSpeed {
		if hasDown && hasUp {
			facts = append(facts, "скачивание "+fmtN(res.Speed.DownloadMbps, 1)+" Мбит/с", "отдача "+fmtN(res.Speed.UploadMbps, 1)+" Мбит/с")
		} else if hasDown {
			facts = append(facts, "скачивание "+fmtN(res.Speed.DownloadMbps, 1)+" Мбит/с")
		} else {
			facts = append(facts, "отдача "+fmtN(res.Speed.UploadMbps, 1)+" Мбит/с")
		}
	}
	if havePing {
		facts = append(facts, "задержка "+fmtN(avg, 0)+" мс", "потери "+fmtN(loss, 0)+"%")
	}

	// Sentence 1 — overall state and the measured facts, in one sentence.
	var first string
	if len(problems) > 0 {
		first = "Есть проблемы с интернетом: " + strings.Join(problems, "; ")
		if len(facts) > 0 {
			first += "; при этом " + strings.Join(facts, ", ")
		}
		first += "."
	} else if !hasSpeed && (havePing || dnsTotal > 0 || tcpTotal > 0) {
		first = "Интернет отвечает, но скорость измерить не удалось"
		if len(facts) > 0 {
			first += ": " + strings.Join(facts, ", ")
		}
		first += "."
	} else if len(facts) > 0 {
		first = "Интернет работает хорошо: " + strings.Join(facts, ", ") + "."
	} else {
		first = "Данных для уверенного вывода мало."
	}

	// Sentence 2 — what it means for the user, or a calm explanation.
	second := ""
	if len(consequences) > 0 {
		second = "Из-за этого " + strings.Join(consequences, "; ") + "."
	} else if icmpBlocked {
		second = "ICMP не ответил, но DNS и TCP работают — это часто блокировка ICMP, а не потеря интернета."
	} else if len(problems) == 0 {
		var good []string
		if dnsTotal > 0 && dnsOK == dnsTotal && tcpTotal > 0 && tcpOK == tcpTotal {
			good = append(good, "DNS и TCP отвечают")
		}
		if havePing && avg <= 60 && loss == 0 {
			good = append(good, "задержка невысокая")
		}
		if res.Bufferbloat.Sufficient && !bloatHigh {
			if maxBloat(res) < 15 {
				good = append(good, "задержка под нагрузкой почти не растёт")
			} else {
				good = append(good, "под нагрузкой задержка растёт заметно")
			}
		}
		if len(good) > 0 {
			second = capitalize(good[0]) + strings.Join(good[1:], ", ") + "."
			if len(good) > 1 {
				second = capitalize(good[0]) + ", " + strings.Join(good[1:], ", ") + "."
			}
		} else {
			second = "Заметных проблем не видно."
		}
	}

	// Sentence 3 — what to check. Do not invent a problem when everything is fine.
	third := ""
	if len(checks) > 0 {
		third = "Что проверить: " + strings.Join(uniqueStrings(checks), "; ") + "."
	} else if len(problems) == 0 {
		third = "Если жалуетесь на звонки или игры, проверьте Wi‑Fi, VPN и фоновые загрузки: это ориентир, а не заключение о качестве услуги."
	} else {
		third = "Проверьте Wi‑Fi, VPN и роутер: это ориентир, а не приговор провайдеру."
	}
	msg := strings.TrimSpace(first + " " + second + " " + third)
	// The gateway can stay silent while the internet works (ICMP and ports
	// blocked on the router). Say so instead of leaving a failed chain link
	// unexplained next to a positive summary.
	if len(res.Connection.Links) == 4 &&
		stateOf(res.Connection.Links, LinkRouter) == LinkFail &&
		stateOf(res.Connection.Links, LinkExternal) != LinkFail &&
		stateOf(res.Connection.Links, LinkExternal) != LinkUnknown &&
		stateOf(res.Connection.Links, LinkDNS) != LinkFail {
		msg += " Шлюз не ответил на проверки, но внешняя сеть доступна — возможно, роутер не отвечает на ICMP и закрытые порты, а не обрыв."
	}
	return msg
}

// chainSummary turns a failed connection-chain link into 2–3 plain-language
// sentences. It returns "" when the usual measurement summary should be used
// (all links answered, or only the router missed while the internet works).
func chainSummary(res Result) string {
	links := res.Connection.Links
	comp := stateOf(links, LinkComputer)
	router := stateOf(links, LinkRouter)
	ext := stateOf(links, LinkExternal)
	dns := stateOf(links, LinkDNS)
	compLink := linkOf(links, LinkComputer)
	caveat := "Локальные измерения не всегда точно определяют место обрыва: это наблюдение, а не вывод о виновном."

	switch {
	case comp == LinkFail:
		if strings.Contains(compLink.Summary, "маршрута") {
			return "Сетевой адаптер подключён, но маршрут по умолчанию не найден, поэтому проверка внешней сети, DNS и скорости не выполнялась. Проверьте IP-адрес и шлюз в параметрах сети и повторите проверку. " + caveat
		}
		return "Сетевой адаптер не подключён, поэтому проверка внешней сети, DNS и скорости не выполнялась. Проверьте, включён ли Wi‑Fi или вставлен кабель, и запустите проверку снова. " + caveat
	case ext == LinkFail:
		prefix := "Адаптер подключён и шлюз отвечает, но контрольные внешние адреса и DNS недоступны."
		check := "Проверьте подключение роутера к интернету и перезагрузите его; если проблема сохраняется, обратитесь к провайдеру."
		if router == LinkFail {
			prefix = "Адаптер подключён, но шлюз не ответил, а контрольные внешние адреса и DNS недоступны."
			check = "Проверьте, включён ли роутер и подключён ли он к интернету; перезагрузите его и повторите проверку."
		}
		return prefix + " " + check + " " + caveat
	case dns == LinkFail:
		prefix := "Внешние адреса доступны"
		if ext == LinkPartial {
			prefix = "Внешние адреса доступны частично"
		}
		return prefix + ", но DNS не подтвердил работу: контрольные имена не разрешились. Проверьте DNS, VPN и прокси и повторите проверку. " + caveat
	case dns == LinkPartial:
		ok, total := countDNS(res.DNS)
		return fmt.Sprintf("Внешние адреса доступны, но DNS подтвердил работу частично: разрешилось %d из %d контрольных имён. Проверьте DNS, VPN и прокси: часть сайтов может не открываться.", ok, total)
	}
	return ""
}

func maxBloat(res Result) float64 {
	max := 0.0
	if res.Bufferbloat.DownloadDeltaMs != nil && *res.Bufferbloat.DownloadDeltaMs > max {
		max = *res.Bufferbloat.DownloadDeltaMs
	}
	if res.Bufferbloat.UploadDeltaMs != nil && *res.Bufferbloat.UploadDeltaMs > max {
		max = *res.Bufferbloat.UploadDeltaMs
	}
	return max
}

func capitalize(s string) string {
	if s == "" {
		return s
	}
	r := []rune(s)
	if r[0] >= 'а' && r[0] <= 'я' {
		r[0] -= 32
	}
	return string(r)
}

func uniqueStrings(in []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}
