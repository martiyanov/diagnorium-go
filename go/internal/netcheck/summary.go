package netcheck

import (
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
		if isInterruptedText(p) {
			cancelled = true
		}
	}
	if cancelled {
		return tr("Проверка интернета прервана, поэтому вывод неполный. Запустите тест ещё раз, когда сможете не закрывать приложение.", "The internet check was interrupted, so the conclusion is incomplete. Run the test again when you can leave the app open.")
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
		addProblem(tr("не все адреса DNS открылись", "not all DNS names resolved"), tr("сайты могут не загружаться", "some sites may fail to load"), tr("проверьте VPN, DNS и роутер", "check VPN, DNS and the router"))
	}
	if tcpTotal > 0 && tcpOK < tcpTotal {
		addProblem(tr("не все TCP-подключения на порт 443 прошли", "not all TCP connections to port 443 succeeded"), tr("часть сайтов и сервисов может быть недоступна", "some sites and services may be unavailable"), tr("проверьте VPN, прокси и фильтрацию", "check VPN, proxy and filtering"))
	}
	icmpBlocked := pingTotal > 0 && pingOK == 0 && (dnsOK > 0 || tcpOK > 0)
	if pingTotal > 0 && pingOK == 0 && !icmpBlocked {
		addProblem(tr("ICMP, DNS и TCP не ответили", "ICMP, DNS and TCP did not answer"), tr("интернет, судя по этим адресам, недоступен", "the internet appears unreachable by these addresses"), tr("проверьте кабель или Wi‑Fi, роутер и VPN", "check the cable or Wi‑Fi, the router and VPN"))
	}
	if havePing && loss >= 5 {
		addProblem(trf("потери пакетов %s%%", "packet loss %s%%", fmtN(loss, 0)), tr("звонки и игры могут прерываться", "calls and games may stutter"), tr("проверьте Wi‑Fi, роутер и загрузку канала", "check Wi‑Fi, the router and channel load"))
	}
	if havePing && avg > 200 {
		addProblem(trf("высокая задержка %s мс", "high latency %s ms", fmtN(avg, 0)), tr("сайты и звонки будут отзываться медленно", "sites and calls will respond slowly"), tr("проверьте Wi‑Fi, VPN и роутер", "check Wi‑Fi, VPN and the router"))
	}
	if hasDown && res.Speed.DownloadMbps > 0 && res.Speed.DownloadMbps < 10 {
		addProblem(trf("низкая скорость скачивания %s Мбит/с", "low download speed %s Mbit/s", fmtN(res.Speed.DownloadMbps, 1)), tr("загрузки и обновления будут идти медленно", "downloads and updates will be slow"), tr("проверьте Wi‑Fi, VPN, фоновые загрузки и тариф", "check Wi‑Fi, VPN, background downloads and your plan"))
	}
	bloatHigh := res.Bufferbloat.Sufficient && maxBloat(res) >= 50
	if bloatHigh {
		addProblem(trf("задержка сильно растёт под нагрузкой (до %s мс)", "latency rises sharply under load (up to %s ms)", fmtN(maxBloat(res), 0)), tr("во время скачивания могут лагать звонки и игры", "calls and games may lag during downloads"), tr("проверьте Wi‑Fi и роутер; ограничьте фоновые загрузки", "check Wi‑Fi and the router; limit background downloads"))
	}

	var facts []string
	if hasSpeed {
		if hasDown && hasUp {
			facts = append(facts, trf("скачивание %s Мбит/с", "download %s Mbit/s", fmtN(res.Speed.DownloadMbps, 1)), trf("отдача %s Мбит/с", "upload %s Mbit/s", fmtN(res.Speed.UploadMbps, 1)))
		} else if hasDown {
			facts = append(facts, trf("скачивание %s Мбит/с", "download %s Mbit/s", fmtN(res.Speed.DownloadMbps, 1)))
		} else {
			facts = append(facts, trf("отдача %s Мбит/с", "upload %s Mbit/s", fmtN(res.Speed.UploadMbps, 1)))
		}
	}
	if havePing {
		facts = append(facts, trf("задержка %s мс", "latency %s ms", fmtN(avg, 0)), trf("потери %s%%", "loss %s%%", fmtN(loss, 0)))
	}

	// Sentence 1 — overall state and the measured facts, in one sentence.
	var first string
	if len(problems) > 0 {
		first = tr("Есть проблемы с интернетом: ", "Problems with the internet: ") + strings.Join(problems, "; ")
		if len(facts) > 0 {
			first += tr("; при этом ", "; meanwhile ") + strings.Join(facts, ", ")
		}
		first += "."
	} else if !hasSpeed && (havePing || dnsTotal > 0 || tcpTotal > 0) {
		first = tr("Интернет отвечает, но скорость измерить не удалось", "The internet responds, but speed could not be measured")
		if len(facts) > 0 {
			first += ": " + strings.Join(facts, ", ")
		}
		first += "."
	} else if len(facts) > 0 {
		first = tr("Интернет работает хорошо: ", "The internet works well: ") + strings.Join(facts, ", ") + "."
	} else {
		first = tr("Данных для уверенного вывода мало.", "There is too little data for a confident conclusion.")
	}

	// Sentence 2 — what it means for the user, or a calm explanation.
	second := ""
	if len(consequences) > 0 {
		second = tr("Из-за этого ", "Because of this, ") + strings.Join(consequences, "; ") + "."
	} else if icmpBlocked {
		second = tr("ICMP не ответил, но DNS и TCP работают — это часто блокировка ICMP, а не потеря интернета.", "ICMP did not answer, but DNS and TCP work — this is often ICMP filtering, not a loss of internet.")
	} else if len(problems) == 0 {
		var good []string
		if dnsTotal > 0 && dnsOK == dnsTotal && tcpTotal > 0 && tcpOK == tcpTotal {
			good = append(good, tr("DNS и TCP отвечают", "DNS and TCP respond"))
		}
		if havePing && avg <= 60 && loss == 0 {
			good = append(good, tr("задержка невысокая", "latency is low"))
		}
		if res.Bufferbloat.Sufficient && !bloatHigh {
			if maxBloat(res) < 15 {
				good = append(good, tr("задержка под нагрузкой почти не растёт", "latency barely rises under load"))
			} else {
				good = append(good, tr("под нагрузкой задержка растёт заметно", "latency rises noticeably under load"))
			}
		}
		if len(good) > 0 {
			second = capitalize(good[0]) + strings.Join(good[1:], ", ") + "."
			if len(good) > 1 {
				second = capitalize(good[0]) + ", " + strings.Join(good[1:], ", ") + "."
			}
		} else {
			second = tr("Заметных проблем не видно.", "No notable problems are visible.")
		}
	}

	// Sentence 3 — what to check. Do not invent a problem when everything is fine.
	third := ""
	if len(checks) > 0 {
		third = tr("Что проверить: ", "What to check: ") + strings.Join(uniqueStrings(checks), "; ") + "."
	} else if len(problems) == 0 {
		third = tr("Если жалуетесь на звонки или игры, проверьте Wi‑Fi, VPN и фоновые загрузки: это ориентир, а не заключение о качестве услуги.", "If you have issues with calls or games, check Wi‑Fi, VPN and background downloads: this is a guide, not a verdict on the quality of your service.")
	} else {
		third = tr("Проверьте Wi‑Fi, VPN и роутер: это ориентир, а не приговор провайдеру.", "Check Wi‑Fi, VPN and the router: this is a guide, not a verdict against your provider.")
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
		msg += tr(" Шлюз не ответил на проверки, но внешняя сеть доступна — возможно, роутер не отвечает на ICMP и закрытые порты, а не обрыв.", " The gateway did not answer the checks, but the external network is reachable — the router may simply ignore ICMP and closed ports rather than being disconnected.")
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
	caveat := tr("Локальные измерения не всегда точно определяют место обрыва: это наблюдение, а не вывод о виновном.", "Local measurements do not always pinpoint where the connection breaks: this is an observation, not a verdict on who is responsible.")

	switch {
	case comp == LinkFail:
		if hasDefaultRouteText(compLink.Summary) {
			return tr("Сетевой адаптер подключён, но маршрут по умолчанию не найден, поэтому проверка внешней сети, DNS и скорости не выполнялась. Проверьте IP-адрес и шлюз в параметрах сети и повторите проверку. ", "The network adapter is connected, but no default route was found, so the external network, DNS and speed checks were not run. Check the IP address and gateway in the network settings and repeat the check. ") + caveat
		}
		return tr("Сетевой адаптер не подключён, поэтому проверка внешней сети, DNS и скорости не выполнялась. Проверьте, включён ли Wi‑Fi или вставлен кабель, и запустите проверку снова. ", "The network adapter is not connected, so the external network, DNS and speed checks were not run. Check whether Wi‑Fi is on or the cable is plugged in, and run the check again. ") + caveat
	case ext == LinkFail:
		prefix := tr("Адаптер подключён и шлюз отвечает, но контрольные внешние адреса и DNS недоступны.", "The adapter is connected and the gateway responds, but the external control addresses and DNS are unreachable.")
		check := tr("Проверьте подключение роутера к интернету и перезагрузите его; если проблема сохраняется, обратитесь к провайдеру.", "Check the router's connection to the internet and reboot it; if the problem persists, contact your provider.")
		if router == LinkFail {
			prefix = tr("Адаптер подключён, но шлюз не ответил, а контрольные внешние адреса и DNS недоступны.", "The adapter is connected, but the gateway did not respond and the external control addresses and DNS are unreachable.")
			check = tr("Проверьте, включён ли роутер и подключён ли он к интернету; перезагрузите его и повторите проверку.", "Check that the router is on and connected to the internet; reboot it and repeat the check.")
		}
		return prefix + " " + check + " " + caveat
	case dns == LinkFail:
		prefix := tr("Внешние адреса доступны", "External addresses are reachable")
		if ext == LinkPartial {
			prefix = tr("Внешние адреса доступны частично", "External addresses are partially reachable")
		}
		return prefix + tr(", но DNS не подтвердил работу: контрольные имена не разрешились. Проверьте DNS, VPN и прокси и повторите проверку. ", ", but DNS did not confirm: the control names did not resolve. Check DNS, VPN and proxy and repeat the check. ") + caveat
	case dns == LinkPartial:
		ok, total := countDNS(res.DNS)
		return trf("Внешние адреса доступны, но DNS подтвердил работу частично: разрешилось %d из %d контрольных имён. Проверьте DNS, VPN и прокси: часть сайтов может не открываться.", "External addresses are reachable, but DNS partially confirmed: %d of %d control names resolved. Check DNS, VPN and proxy: some sites may fail to open.", ok, total)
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
	if (r[0] >= 'а' && r[0] <= 'я') || (r[0] >= 'a' && r[0] <= 'z') {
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
