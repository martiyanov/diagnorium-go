package netcheck

import (
	"strings"
)

// Summary returns a short plain-language conclusion for the top of the network
// report: is the internet working, what exactly is wrong (if anything), what
// it may affect, what to do and how to verify the result. It never assigns a
// provider verdict, and a working connection says that no changes are needed.
func Summary(res Result) string {
	m := measureResult(res)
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

	// Every recommendation carries what was found, what it may mean, what to
	// do and how to verify the result on a repeat measurement.
	advice := networkAdvice(res, m)
	var problems, consequences, checks, verifies []string
	for _, a := range advice {
		problems = append(problems, a.Finding)
		if a.Meaning != "" {
			consequences = append(consequences, a.Meaning)
		}
		if a.Action != "" {
			checks = append(checks, a.Action)
		}
		if a.Verify != "" {
			verifies = append(verifies, a.Verify)
		}
	}

	var facts []string
	if m.hasSpeed {
		if m.hasDown && m.hasUp {
			facts = append(facts, trf("скачивание %s Мбит/с", "download %s Mbit/s", fmtN(res.Speed.DownloadMbps, 1)), trf("отдача %s Мбит/с", "upload %s Mbit/s", fmtN(res.Speed.UploadMbps, 1)))
		} else if m.hasDown {
			facts = append(facts, trf("скачивание %s Мбит/с", "download %s Mbit/s", fmtN(res.Speed.DownloadMbps, 1)))
		} else {
			facts = append(facts, trf("отдача %s Мбит/с", "upload %s Mbit/s", fmtN(res.Speed.UploadMbps, 1)))
		}
	}
	if m.havePing {
		facts = append(facts, trf("задержка %s мс", "latency %s ms", fmtN(m.avg, 0)), trf("потери %s%%", "loss %s%%", fmtN(m.loss, 0)))
	}
	hasData := m.havePing || m.dnsTotal > 0 || m.tcpTotal > 0 || m.hasSpeed

	// Sentence 1 — overall state and the measured facts, in one sentence.
	var first string
	if len(problems) > 0 {
		first = tr("Есть проблемы с интернетом: ", "Problems with the internet: ") + strings.Join(problems, "; ")
		if len(facts) > 0 {
			first += tr("; при этом ", "; meanwhile ") + strings.Join(facts, ", ")
		}
		first += "."
	} else if !m.hasSpeed && (m.havePing || m.dnsTotal > 0 || m.tcpTotal > 0) {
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
	} else if m.icmpBlocked {
		second = tr("ICMP не ответил, но DNS и TCP работают — это часто блокировка ICMP, а не потеря интернета.", "ICMP did not answer, but DNS and TCP work — this is often ICMP filtering, not a loss of internet.")
	} else if len(problems) == 0 {
		if !hasData {
			second = tr("По имеющимся данным нельзя сказать, всё ли в порядке.", "The available data is not enough to say whether everything is fine.")
		}
		var good []string
		if m.dnsTotal > 0 && m.dnsOK == m.dnsTotal && m.tcpTotal > 0 && m.tcpOK == m.tcpTotal {
			good = append(good, tr("DNS и TCP отвечают", "DNS and TCP respond"))
		}
		if m.havePing && m.avg <= 60 && m.loss == 0 {
			good = append(good, tr("задержка невысокая", "latency is low"))
		}
		if res.Bufferbloat.Sufficient && !m.bloatHigh {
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
		} else if hasData {
			second = tr("Заметных проблем не видно.", "No notable problems are visible.")
		}
	}

	// Sentence 3 — what to do and how to verify the result. Do not invent a
	// problem or a change when everything is fine; when there is too little
	// data, ask for a repeat check instead of a verdict.
	third := ""
	if len(advice) > 0 {
		third = tr("Что проверить: ", "What to check: ") + strings.Join(uniqueStrings(checks), "; ") + "."
		if len(verifies) > 0 {
			third += tr(" Как проверить результат: ", " How to check the result: ") + strings.Join(uniqueStrings(verifies), "; ") + "."
		}
	} else if hasData {
		if m.hasSpeed {
			third = tr("Ничего менять не нужно; чтобы убедиться, повторите тест в обычных условиях — показатели должны остаться такими же.", "No changes needed; to be sure, repeat the test under normal conditions — the readings should stay the same.")
		} else {
			third = tr("Ничего менять не нужно по измеренным показателям; чтобы проверить результат, повторите тест, когда соединение стабильно, — скорость должна измериться.", "No changes are needed based on the measured readings; to check the result, repeat the test when the connection is stable — speed should be measured.")
		}
	} else {
		third = tr("Повторите проверку, когда соединение будет доступно: без измерений нельзя сказать, всё ли в порядке.", "Repeat the check when the connection is available: without measurements it is impossible to say whether everything is fine.")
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
	// The expected outcome of a repeat check comes from the same classification
	// that drives WhatToDo, so the summary cannot drift from the report.
	how := ""
	if len(res.Connection.HowToCheck) > 0 {
		how = " " + tr("Как проверить результат: ", "How to check the result: ") + strings.Join(res.Connection.HowToCheck, " ")
	}

	switch {
	case comp == LinkFail:
		if hasDefaultRouteText(compLink.Summary) {
			return tr("Сетевой адаптер подключён, но маршрут по умолчанию не найден, поэтому проверка внешней сети, DNS и скорости не выполнялась. Проверьте IP-адрес и шлюз в параметрах сети и повторите проверку.", "The network adapter is connected, but no default route was found, so the external network, DNS and speed checks were not run. Check the IP address and gateway in the network settings and repeat the check.") + how + " " + caveat
		}
		return tr("Сетевой адаптер не подключён, поэтому проверка внешней сети, DNS и скорости не выполнялась. Проверьте, включён ли Wi‑Fi или вставлен кабель, и запустите проверку снова.", "The network adapter is not connected, so the external network, DNS and speed checks were not run. Check whether Wi‑Fi is on or the cable is plugged in, and run the check again.") + how + " " + caveat
	case ext == LinkFail:
		prefix := tr("Адаптер подключён и шлюз отвечает, но контрольные внешние адреса и DNS недоступны.", "The adapter is connected and the gateway responds, but the external control addresses and DNS are unreachable.")
		check := tr("Проверьте подключение роутера к интернету и перезагрузите его; если проблема сохраняется, обратитесь к провайдеру.", "Check the router's connection to the internet and reboot it; if the problem persists, contact your provider.")
		if router == LinkFail {
			prefix = tr("Адаптер подключён, но шлюз не ответил, а контрольные внешние адреса и DNS недоступны.", "The adapter is connected, but the gateway did not respond and the external control addresses and DNS are unreachable.")
			check = tr("Проверьте, включён ли роутер и подключён ли он к интернету; перезагрузите его и повторите проверку.", "Check that the router is on and connected to the internet; reboot it and repeat the check.")
		}
		return prefix + " " + check + how + " " + caveat
	case dns == LinkFail:
		prefix := tr("Внешние адреса доступны", "External addresses are reachable")
		if ext == LinkPartial {
			prefix = tr("Внешние адреса доступны частично", "External addresses are partially reachable")
		}
		return prefix + tr(", но DNS не подтвердил работу: контрольные имена не разрешились. Проверьте DNS, VPN и прокси и повторите проверку.", ", but DNS did not confirm: the control names did not resolve. Check DNS, VPN and proxy and repeat the check.") + how + " " + caveat
	case dns == LinkPartial:
		ok, total := countDNS(res.DNS)
		return trf("Внешние адреса доступны, но DNS подтвердил работу частично: разрешилось %d из %d контрольных имён. Проверьте DNS, VPN и прокси: часть сайтов может не открываться.", "External addresses are reachable, but DNS partially confirmed: %d of %d control names resolved. Check DNS, VPN and proxy: some sites may fail to open.", ok, total) + how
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
