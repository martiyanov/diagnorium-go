package netcheck

// netMeasure is the aggregated picture of one Result shared by the summary and
// the recommendation list. It is computed once so the wording and the measured
// numbers behind it cannot drift apart.
type netMeasure struct {
	pingOK, pingTotal int
	dnsOK, dnsTotal   int
	tcpOK, tcpTotal   int
	loss, avg         float64
	havePing          bool
	hasDown, hasUp    bool
	hasSpeed          bool
	icmpBlocked       bool
	bloatHigh         bool
}

func measureResult(res Result) netMeasure {
	m := netMeasure{pingTotal: len(res.Ping), dnsTotal: len(res.DNS), tcpTotal: len(res.TCP)}
	for _, p := range res.Ping {
		if p.Received > 0 {
			m.pingOK++
			if !m.havePing {
				m.avg, m.loss, m.havePing = p.AvgMs, p.LossPercent, true
			}
			if p.LossPercent > m.loss {
				m.loss = p.LossPercent
			}
		}
	}
	for _, d := range res.DNS {
		if d.Error == "" {
			m.dnsOK++
		}
	}
	for _, t := range res.TCP {
		if t.OK {
			m.tcpOK++
		}
	}
	m.hasDown = res.Speed.DownloadBytes > 0
	m.hasUp = res.Speed.UploadBytes > 0
	m.hasSpeed = m.hasDown || m.hasUp
	m.icmpBlocked = m.pingTotal > 0 && m.pingOK == 0 && (m.dnsOK > 0 || m.tcpOK > 0)
	m.bloatHigh = res.Bufferbloat.Sufficient && maxBloat(res) >= 50
	return m
}

// netAdvice is one measurement-linked recommendation: what was found, what it
// may mean, what to do and how to check the result. The wording describes the
// measurement and never names a culprit.
type netAdvice struct {
	Finding string
	Meaning string
	Action  string
	Verify  string
}

// networkAdvice turns the non-chain measurements (speed, loss, latency,
// bufferbloat, DNS and TCP availability) into recommendations. Each item keeps
// the measured number in its verification text so a repeat test has a clear
// criterion. It never promises that the provider is at fault.
func networkAdvice(res Result, m netMeasure) []netAdvice {
	var out []netAdvice
	add := func(finding, meaning, action, verify string) {
		out = append(out, netAdvice{Finding: finding, Meaning: meaning, Action: action, Verify: verify})
	}
	if m.dnsTotal > 0 && m.dnsOK < m.dnsTotal {
		add(
			tr("не все адреса DNS открылись", "not all DNS names resolved"),
			tr("сайты могут не загружаться", "some sites may fail to load"),
			tr("проверьте VPN, DNS и роутер", "check VPN, DNS and the router"),
			trf("Повторите проверку: все контрольные имена DNS должны разрешиться (сейчас — %d из %d)", "Repeat the check: all control DNS names should resolve (now %d of %d)", m.dnsOK, m.dnsTotal),
		)
	}
	if m.tcpTotal > 0 && m.tcpOK < m.tcpTotal {
		add(
			tr("не все TCP-подключения на порт 443 прошли", "not all TCP connections to port 443 succeeded"),
			tr("часть сайтов и сервисов может быть недоступна", "some sites and services may be unavailable"),
			tr("проверьте VPN, прокси и фильтрацию", "check VPN, proxy and filtering"),
			trf("Повторите проверку: все TCP-подключения на порт 443 должны пройти (сейчас — %d из %d)", "Repeat the check: all TCP connections to port 443 should succeed (now %d of %d)", m.tcpOK, m.tcpTotal),
		)
	}
	if m.pingTotal > 0 && m.pingOK == 0 && !m.icmpBlocked {
		add(
			tr("ICMP, DNS и TCP не ответили", "ICMP, DNS and TCP did not answer"),
			tr("интернет, судя по этим адресам, недоступен", "the internet appears unreachable by these addresses"),
			tr("проверьте кабель или Wi‑Fi, роутер и VPN", "check the cable or Wi‑Fi, the router and VPN"),
			tr("Повторите проверку: контрольные адреса, DNS и TCP должны ответить", "Repeat the check: the control addresses, DNS and TCP should answer"),
		)
	}
	if m.havePing && m.loss >= 5 {
		add(
			trf("потери пакетов %s%%", "packet loss %s%%", fmtN(m.loss, 0)),
			tr("звонки и игры могут прерываться", "calls and games may stutter"),
			tr("проверьте Wi‑Fi, роутер и загрузку канала", "check Wi‑Fi, the router and channel load"),
			trf("Повторите тест: потери должны стать ниже 5%% (сейчас — %s%%)", "Repeat the test: loss should drop below 5%% (now %s%%)", fmtN(m.loss, 0)),
		)
	}
	if m.havePing && m.avg > 200 {
		add(
			trf("высокая задержка %s мс", "high latency %s ms", fmtN(m.avg, 0)),
			tr("сайты и звонки будут отзываться медленно", "sites and calls will respond slowly"),
			tr("проверьте Wi‑Fi, VPN и роутер", "check Wi‑Fi, VPN and the router"),
			trf("Повторите тест: средняя задержка должна снизиться (сейчас — %s мс)", "Repeat the test: the average latency should drop (now %s ms)", fmtN(m.avg, 0)),
		)
	}
	if m.hasDown && res.Speed.DownloadMbps > 0 && res.Speed.DownloadMbps < 10 {
		add(
			trf("низкая скорость скачивания %s Мбит/с", "low download speed %s Mbit/s", fmtN(res.Speed.DownloadMbps, 1)),
			tr("загрузки и обновления будут идти медленно", "downloads and updates will be slow"),
			tr("проверьте Wi‑Fi, VPN, фоновые загрузки и тариф", "check Wi‑Fi, VPN, background downloads and your plan"),
			trf("Повторите тест без фоновых загрузок и по возможности по кабелю: скорость должна вырасти (сейчас — %s Мбит/с)", "Repeat the test without background downloads and over a cable if possible: the speed should increase (now %s Mbit/s)", fmtN(res.Speed.DownloadMbps, 1)),
		)
	}
	if m.bloatHigh {
		add(
			trf("задержка сильно растёт под нагрузкой (до %s мс)", "latency rises sharply under load (up to %s ms)", fmtN(maxBloat(res), 0)),
			tr("во время скачивания могут лагать звонки и игры", "calls and games may lag during downloads"),
			tr("проверьте Wi‑Fi и роутер; ограничьте фоновые загрузки", "check Wi‑Fi and the router; limit background downloads"),
			trf("Повторите тест после ограничения фоновых загрузок: рост задержки под нагрузкой должен уменьшиться (сейчас — до %s мс)", "Repeat the test after limiting background downloads: the latency rise under load should decrease (now up to %s ms)", fmtN(maxBloat(res), 0)),
		)
	}
	return out
}
