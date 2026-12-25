package netcheck

import (
	"context"
	"net"
	"strings"
	"sync"
	"time"
)

// ChainInput is the evidence used to classify the connection chain
// "Компьютер → Роутер → Внешняя сеть → DNS". It is built by Run and can be
// built directly in tests, so classification does not depend on live network.
type ChainInput struct {
	Info           NetworkInfo
	InfoErr        string
	Gateway        GatewayProbeResult
	GatewayChecked bool
	// ChecksRan is true when ICMP, DNS and TCP were measured and Ping/DNS/TCP
	// contain the full results.
	ChecksRan bool
	// PreflightFailed is true when a short reachability preflight tried ICMP,
	// TCP :443 and DNS and none of them answered (the long checks were skipped).
	PreflightFailed bool
	// Cancelled is true when the run was stopped before the checks finished.
	// Incomplete failures are then reported as unknown, not as a gap.
	Cancelled bool
	// SkipReason explains why the external checks were not run at all.
	SkipReason string
	Ping       []PingTarget
	DNS        []DNSCheck
	TCP        []TCPCheck
}

func linkTitle(key string) string {
	switch key {
	case LinkComputer:
		return tr("Компьютер", "Computer")
	case LinkRouter:
		return tr("Роутер", "Router")
	case LinkExternal:
		return tr("Внешняя сеть", "External network")
	case LinkDNS:
		return "DNS"
	default:
		return key
	}
}

func stateOf(links []ChainLink, key string) LinkState {
	for _, l := range links {
		if l.Key == key {
			return l.State
		}
	}
	return LinkUnknown
}

func linkOf(links []ChainLink, key string) ChainLink {
	for _, l := range links {
		if l.Key == key {
			return l
		}
	}
	return ChainLink{Key: key, Title: linkTitle(key), State: LinkUnknown}
}

func adapterLabel(info NetworkInfo) string {
	name := strings.TrimSpace(info.AdapterName)
	typ := strings.TrimSpace(info.AdapterType)
	switch {
	case name != "" && typ != "" && !strings.EqualFold(name, typ):
		return trf("%s «%s»", "%s “%s”", typ, name)
	case name != "":
		return name
	case typ != "":
		return typ
	default:
		return tr("сетевой адаптер", "network adapter")
	}
}

func computerLink(info NetworkInfo, infoErr string) ChainLink {
	l := ChainLink{Key: LinkComputer, Title: linkTitle(LinkComputer)}
	if infoErr != "" {
		l.State = LinkUnknown
		l.Summary = tr("Не удалось проверить сетевой адаптер", "Could not check the network adapter")
		l.Detail = infoErr
		return l
	}
	if !info.AdapterUp {
		l.State = LinkFail
		l.Summary = tr("Сетевой адаптер не подключён", "The network adapter is not connected")
		l.Detail = tr("Нет активного интерфейса с адресом и маршрутом по умолчанию.", "No active interface with an address and a default route.")
		return l
	}
	if info.RouteKnown && !info.HasGateway {
		l.State = LinkFail
		l.Summary = tr("Нет маршрута по умолчанию", "No default route")
		parts := []string{trf("Адаптер %s подключён", "Adapter %s is connected", adapterLabel(info))}
		if info.IP != "" {
			parts = append(parts, info.IP)
		}
		l.Detail = strings.Join(parts, " · ") + tr(", но шлюз по умолчанию не найден.", ", but no default gateway was found.")
		return l
	}
	l.State = LinkOK
	l.Summary = tr("Сетевой адаптер подключён", "The network adapter is connected")
	parts := []string{adapterLabel(info)}
	if info.IP != "" {
		parts = append(parts, info.IP)
	}
	if info.HasGateway {
		parts = append(parts, tr("шлюз ", "gateway ")+info.Gateway)
	}
	l.Detail = strings.Join(parts, " · ")
	return l
}

func routerLink(info NetworkInfo, infoErr string, gw GatewayProbeResult, checked bool) ChainLink {
	l := ChainLink{Key: LinkRouter, Title: linkTitle(LinkRouter)}
	if infoErr != "" {
		l.State = LinkUnknown
		l.Summary = tr("Шлюз не проверялся", "The gateway was not checked")
		l.Detail = tr("Не удалось получить сведения о сетевом адаптере.", "Could not get network adapter information.")
		return l
	}
	if !info.AdapterUp {
		l.State = LinkSkipped
		l.Summary = tr("Не проверялось", "Not checked")
		l.Detail = tr("Сетевой адаптер не подключён.", "The network adapter is not connected.")
		return l
	}
	if info.RouteKnown && !info.HasGateway {
		l.State = LinkFail
		l.Summary = tr("Шлюз не определён", "The gateway was not determined")
		l.Detail = tr("В таблице маршрутов нет шлюза по умолчанию.", "The routing table has no default gateway.")
		return l
	}
	if !info.HasGateway {
		l.State = LinkUnknown
		l.Summary = tr("Шлюз не определён", "The gateway was not determined")
		l.Detail = tr("Не удалось определить шлюз по умолчанию; проверка роутера недоступна.", "Could not determine the default gateway; the router check is unavailable.")
		return l
	}
	if !checked {
		l.State = LinkUnknown
		l.Summary = tr("Шлюз не проверялся", "The gateway was not checked")
		l.Detail = info.Gateway
		return l
	}
	if gw.OK {
		l.State = LinkOK
		l.Summary = tr("Шлюз отвечает", "The gateway responds")
		l.Detail = info.Gateway
		if gw.Method != "" {
			l.Detail += " · " + gw.Method
		}
		return l
	}
	l.State = LinkFail
	l.Summary = tr("Шлюз не отвечает", "The gateway does not respond")
	l.Detail = trf("%s не ответил на ICMP и TCP 53/80/443.", "%s did not respond to ICMP or TCP 53/80/443.", info.Gateway)
	return l
}

func externalLink(ping []PingTarget, dns []DNSCheck, tcp []TCPCheck) ChainLink {
	l := ChainLink{Key: LinkExternal, Title: linkTitle(LinkExternal)}
	pingOK, pingTotal := 0, len(ping)
	for _, p := range ping {
		if p.Received > 0 {
			pingOK++
		}
	}
	dnsOK, dnsTotal := countDNS(dns)
	tcpOK, tcpTotal := countTCP(tcp)
	// A hostname TCP control fails when DNS is broken, which would blur
	// "external network" with "DNS". When DNS confirmed nothing, judge the
	// external network by IP-literal controls only (if there are any).
	if dnsTotal > 0 && dnsOK == 0 {
		if ipOK, ipTotal := countIPTCP(tcp); ipTotal > 0 {
			tcpOK, tcpTotal = ipOK, ipTotal
		}
	}
	reachable := pingOK > 0 || dnsOK > 0 || tcpOK > 0

	var parts []string
	if pingTotal > 0 {
		parts = append(parts, trf("ICMP — %d из %d узлов", "ICMP — %d of %d hosts", pingOK, pingTotal))
	}
	if tcpTotal > 0 {
		parts = append(parts, trf("TCP :443 — %d из %d", "TCP :443 — %d of %d", tcpOK, tcpTotal))
	}
	// DNS is its own link; show it here only when there are no ICMP/TCP
	// controls, otherwise the row would look partial while DNS alone failed.
	if dnsTotal > 0 && len(parts) == 0 {
		parts = append(parts, trf("DNS — %d из %d имён", "DNS — %d of %d names", dnsOK, dnsTotal))
	}
	l.Detail = strings.Join(parts, " · ")

	if !reachable {
		l.State = LinkFail
		l.Summary = tr("Контрольные адреса недоступны", "The control addresses are unreachable")
		if l.Detail == "" {
			l.Detail = tr("ICMP, TCP :443 и DNS не ответили.", "ICMP, TCP :443 and DNS did not respond.")
		}
		return l
	}
	switch {
	case tcpTotal == 0, tcpOK == tcpTotal:
		l.State = LinkOK
		l.Summary = tr("Контрольные адреса доступны", "The control addresses are reachable")
	case tcpOK > 0:
		l.State = LinkPartial
		l.Summary = tr("Контрольные адреса доступны частично", "The control addresses are partially reachable")
	default:
		// ICMP or DNS answered while every TCP :443 check failed.
		l.State = LinkPartial
		l.Summary = tr("TCP :443 недоступен, но ICMP или DNS отвечают", "TCP :443 is unreachable, but ICMP or DNS responds")
	}
	return l
}

func dnsLink(rows []DNSCheck, preflightFailed bool) ChainLink {
	l := ChainLink{Key: LinkDNS, Title: linkTitle(LinkDNS)}
	ok, total := countDNS(rows)
	if preflightFailed {
		l.State = LinkFail
		l.Summary = tr("DNS не подтвердил работу", "DNS did not confirm")
		l.Detail = tr("Предварительная проверка: ни одно контрольное имя не разрешилось.", "Preflight: no control name resolved.")
		return l
	}
	if total == 0 {
		l.State = LinkUnknown
		l.Summary = tr("DNS не проверялся", "DNS was not checked")
		l.Detail = tr("Нет результатов разрешения имён.", "No name resolution results.")
		return l
	}
	l.Detail = trf("Разрешилось %d из %d контрольных имён.", "%d of %d control names resolved.", ok, total)
	switch {
	case ok == total:
		l.State = LinkOK
		l.Summary = tr("DNS подтвердил работу", "DNS confirmed")
	case ok == 0:
		l.State = LinkFail
		l.Summary = tr("DNS не подтвердил работу", "DNS did not confirm")
	default:
		l.State = LinkPartial
		l.Summary = tr("DNS подтвердил работу частично", "DNS partially confirmed")
	}
	return l
}

func countDNS(rows []DNSCheck) (ok, total int) {
	total = len(rows)
	for _, d := range rows {
		if d.Error == "" && len(d.Addresses) > 0 {
			ok++
		}
	}
	return ok, total
}

func countTCP(rows []TCPCheck) (ok, total int) {
	total = len(rows)
	for _, t := range rows {
		if t.OK {
			ok++
		}
	}
	return ok, total
}

func countIPTCP(rows []TCPCheck) (ok, total int) {
	for _, t := range rows {
		host := t.Target
		if h, _, err := net.SplitHostPort(t.Target); err == nil {
			host = h
		}
		if net.ParseIP(host) == nil {
			continue
		}
		total++
		if t.OK {
			ok++
		}
	}
	return ok, total
}

func countPing(rows []PingTarget) (ok, total int) {
	total = len(rows)
	for _, p := range rows {
		if p.Received > 0 {
			ok++
		}
	}
	return ok, total
}

// ClassifyChain turns the measured evidence into the four chain links, the
// observation, the suggested next steps and the speed-test skip decision.
// It never names a culprit: the wording describes what answered locally.
func ClassifyChain(in ChainInput) Connection {
	comp := computerLink(in.Info, in.InfoErr)
	router := routerLink(in.Info, in.InfoErr, in.Gateway, in.GatewayChecked)
	var ext, dns ChainLink
	switch {
	case in.ChecksRan:
		ext = externalLink(in.Ping, in.DNS, in.TCP)
		dns = dnsLink(in.DNS, false)
		if in.Cancelled {
			if ext.State != LinkOK && ext.State != LinkPartial {
				ext = ChainLink{Key: LinkExternal, Title: linkTitle(LinkExternal), State: LinkUnknown, Summary: tr("Не проверялось до конца", "Not checked to completion"), Detail: tr("Проверка прервана.", "The check was interrupted.")}
			}
			if dns.State != LinkOK && dns.State != LinkPartial {
				dns = ChainLink{Key: LinkDNS, Title: linkTitle(LinkDNS), State: LinkUnknown, Summary: tr("Не проверялось до конца", "Not checked to completion"), Detail: tr("Проверка прервана.", "The check was interrupted.")}
			}
		}
	case in.PreflightFailed:
		ext = ChainLink{
			Key: LinkExternal, Title: linkTitle(LinkExternal),
			State: LinkFail, Summary: tr("Контрольные адреса недоступны", "The control addresses are unreachable"),
			Detail: tr("Предварительная проверка: ICMP, TCP :443 и DNS не ответили.", "Preflight: ICMP, TCP :443 and DNS did not respond."),
		}
		dns = dnsLink(nil, true)
	default:
		detail := humanSkipReason(in.SkipReason)
		ext = ChainLink{Key: LinkExternal, Title: linkTitle(LinkExternal), State: LinkSkipped, Summary: tr("Не проверялось", "Not checked"), Detail: detail}
		dns = ChainLink{Key: LinkDNS, Title: linkTitle(LinkDNS), State: LinkSkipped, Summary: tr("Не проверялось", "Not checked"), Detail: detail}
	}
	links := []ChainLink{comp, router, ext, dns}
	conn := Connection{Links: links}
	conn.Observation, conn.WhatToDo, conn.HowToCheck = describeChain(links, in)

	// The speed test is bound to the own endpoint by hostname. It is skipped
	// when the connection chain shows there is nothing to measure; the long
	// download/upload/bufferbloat scenario is never started in that case.
	if in.ChecksRan {
		switch {
		case ext.State == LinkFail:
			conn.SpeedSkipped = true
			conn.SkipReason = skipReasonText("внешняя сеть недоступна")
		case in.Cancelled:
			conn.SpeedSkipped = true
			conn.SkipReason = skipReasonText("проверка прервана")
		}
	} else {
		conn.SpeedSkipped = true
		switch {
		case ext.State == LinkFail:
			conn.SkipReason = skipReasonText("внешняя сеть недоступна")
		case in.SkipReason != "":
			conn.SkipReason = skipReasonText(in.SkipReason)
		default:
			conn.SkipReason = skipReasonText("проверка прервана")
		}
	}
	return conn
}

func humanSkipReason(reason string) string {
	switch reason {
	case "сетевой адаптер не подключён":
		return tr("Сетевой адаптер не подключён.", "The network adapter is not connected.")
	case "нет маршрута по умолчанию":
		return tr("Нет маршрута по умолчанию.", "No default route.")
	case "внешняя сеть недоступна":
		return tr("Внешняя сеть недоступна.", "The external network is unreachable.")
	case "проверка прервана":
		return tr("Проверка прервана.", "The check was interrupted.")
	default:
		return tr("Проверка не выполнялась.", "The check was not run.")
	}
}

func describeChain(links []ChainLink, in ChainInput) (string, []string, []string) {
	comp := stateOf(links, LinkComputer)
	router := stateOf(links, LinkRouter)
	ext := stateOf(links, LinkExternal)
	dns := stateOf(links, LinkDNS)
	compLink := linkOf(links, LinkComputer)

	switch {
	case comp == LinkFail:
		if hasDefaultRouteText(compLink.Summary) {
			return tr("Сетевой адаптер подключён, но маршрут по умолчанию не найден, поэтому проверка дальше не выполнялась. Это наблюдение локальной проверки, а не вывод о причине.",
					"The network adapter is connected, but no default route was found, so the check did not continue. This is an observation from the local check, not a conclusion about the cause."),
				[]string{
					tr("Проверьте, что компьютер подключён к сети роутера, а не только к адаптеру.", "Check that the computer is connected to the router's network, not just to the adapter."),
					tr("Откройте «Параметры → Сеть и Интернет» и проверьте IP-адрес и шлюз.", "Open Settings → Network & Internet and check the IP address and gateway."),
					tr("Если используется VPN или PPPoE, подключите его и повторите проверку.", "If you use a VPN or PPPoE, connect it and repeat the check."),
				},
				[]string{
					tr("После настройки IP-адреса и шлюза повторите проверку: маршрут по умолчанию и шлюз должны определиться.", "After setting the IP address and gateway, repeat the check: the default route and gateway should be determined."),
				}
		}
		return tr("Сетевой адаптер не подключён, поэтому связь с роутером, внешней сетью и DNS не проверялась. Это наблюдение локальной проверки, а не вывод о причине.",
				"The network adapter is not connected, so the connection to the router, external network and DNS was not checked. This is an observation from the local check, not a conclusion about the cause."),
			[]string{
				tr("Проверьте, включён ли Wi‑Fi или вставлен кабель сетевого адаптера.", "Check whether Wi‑Fi is on or the network cable is plugged in."),
				tr("Откройте «Параметры → Сеть и Интернет» и проверьте состояние адаптера.", "Open Settings → Network & Internet and check the adapter state."),
				tr("После подключения к сети запустите проверку ещё раз.", "After connecting to the network, run the check again."),
			},
			[]string{
				tr("После подключения к сети повторите проверку: адаптер, шлюз, внешние адреса и DNS должны ответить.", "After connecting to the network, repeat the check: the adapter, gateway, external addresses and DNS should answer."),
			}

	case ext == LinkFail:
		if router == LinkFail {
			return tr("Адаптер подключён, но шлюз не ответил, а контрольные внешние адреса и DNS недоступны. По локальным измерениям нельзя точно определить, где обрыв: у роутера, на линии провайдера или дальше.",
					"The adapter is connected, but the gateway did not respond and the external control addresses and DNS are unreachable. Local measurements cannot pinpoint where the break is: at the router, on the provider's line or beyond."),
				[]string{
					tr("Проверьте, включён ли роутер и подключён ли он к интернету: кабель провайдера и индикаторы.", "Check that the router is on and connected to the internet: the provider's cable and the indicator lights."),
					tr("Перезагрузите роутер и повторите проверку.", "Reboot the router and repeat the check."),
					tr("Если проблема сохраняется, обратитесь к провайдеру. Но локальные измерения не доказывают, что причина на его стороне.", "If the problem persists, contact your provider. But local measurements do not prove that the cause is on their side."),
				},
				[]string{
					tr("После перезагрузки роутера повторите проверку: шлюз, внешние адреса и DNS должны ответить.", "After rebooting the router, repeat the check: the gateway, external addresses and DNS should answer."),
				}
		}
		return tr("Адаптер подключён и шлюз отвечает, но контрольные внешние адреса (ICMP и TCP :443) и DNS недоступны. По локальным измерениям нельзя точно определить, где обрыв: у роутера, на линии провайдера или дальше.",
				"The adapter is connected and the gateway responds, but the external control addresses (ICMP and TCP :443) and DNS are unreachable. Local measurements cannot pinpoint where the break is: at the router, on the provider's line or beyond."),
			[]string{
				tr("Проверьте подключение роутера к интернету: кабель провайдера и индикаторы на роутере.", "Check the router's connection to the internet: the provider's cable and the lights on the router."),
				tr("Перезагрузите роутер и повторите проверку.", "Reboot the router and repeat the check."),
				tr("Если проблема сохраняется, обратитесь к провайдеру. Но локальные измерения не доказывают, что причина на его стороне.", "If the problem persists, contact your provider. But local measurements do not prove that the cause is on their side."),
			},
			[]string{
				tr("После перезагрузки роутера повторите проверку: внешние адреса и DNS должны ответить.", "After rebooting the router, repeat the check: the external addresses and DNS should answer."),
			}

	case dns == LinkFail:
		extWord := tr("Внешние адреса доступны", "External addresses are reachable")
		if ext == LinkPartial {
			extWord = tr("Внешние адреса доступны частично", "External addresses are partially reachable")
		}
		return extWord + tr(", но DNS не подтвердил работу: контрольные имена не разрешились. Сайты по именам могут не открываться, хотя подключение по IP отвечает.", ", but DNS did not confirm: the control names did not resolve. Sites may fail to open by name even though connections by IP work."),
			[]string{
				tr("Проверьте настройки DNS в «Параметрах → Сеть и Интернет» или на роутере.", "Check the DNS settings in Settings → Network & Internet or on the router."),
				tr("Если включены VPN или прокси, временно отключите их и повторите проверку.", "If VPN or a proxy is enabled, temporarily disable it and repeat the check."),
				tr("Попробуйте перезагрузить роутер; если не поможет — укажите другой DNS-сервер.", "Try rebooting the router; if that does not help, specify a different DNS server."),
			},
			[]string{dnsCheckText(in.DNS)}

	case dns == LinkPartial:
		ok, total := countDNS(in.DNS)
		return trf("Внешние адреса доступны, но DNS подтвердил работу частично: разрешилось %d из %d контрольных имён. Часть сайтов может не открываться.", "External addresses are reachable, but DNS partially confirmed: %d of %d control names resolved. Some sites may fail to open.", ok, total),
			[]string{
				tr("Проверьте настройки DNS в «Параметрах → Сеть и Интернет» или на роутере.", "Check the DNS settings in Settings → Network & Internet or on the router."),
				tr("Если включены VPN или прокси, временно отключите их и повторите проверку.", "If VPN or a proxy is enabled, temporarily disable it and repeat the check."),
				tr("Попробуйте перезагрузить роутер; если не поможет — укажите другой DNS-сервер.", "Try rebooting the router; if that does not help, specify a different DNS server."),
			},
			[]string{dnsCheckText(in.DNS)}

	case ext == LinkPartial:
		return tr("Контрольные внешние адреса ответили частично: часть проверок недоступна, часть работает. Это может быть блокировка отдельных адресов или сервисов, а не полный обрыв.",
				"The external control addresses answered partially: some checks are unreachable, some work. This may be blocking of individual addresses or services, not a full outage."),
			[]string{
				tr("Если конкретные сайты или сервисы не открываются, проверьте VPN, прокси и фильтрацию.", "If specific sites or services do not open, check VPN, proxy and filtering."),
				tr("Повторите проверку позже: результат зависит от того, какие контрольные адреса доступны.", "Repeat the check later: the result depends on which control addresses are reachable."),
			},
			[]string{
				tr("Повторите проверку позже: все контрольные адреса и TCP :443 должны ответить.", "Repeat the check later: all control addresses and TCP :443 should answer."),
			}

	case router == LinkFail:
		return tr("Шлюз не ответил на ICMP и TCP 53/80/443, но внешняя сеть и DNS доступны. Возможно, роутер просто не отвечает на такие проверки, а не обрыв.",
				"The gateway did not respond to ICMP or TCP 53/80/443, but the external network and DNS are reachable. The router may simply not answer such checks rather than being disconnected."),
			[]string{
				tr("Ничего менять не нужно, если интернет работает: это может быть особенность роутера или блокировка ICMP и портов.", "No changes needed if the internet works: this may be a router quirk or blocking of ICMP and ports."),
				tr("Если сайты не открываются, проверьте VPN и прокси и повторите проверку.", "If sites do not open, check VPN and proxy and repeat the check."),
			},
			[]string{
				tr("Ничего менять не нужно, если сайты открываются. Повторите проверку, если проблемы появятся.", "No changes needed if sites open. Repeat the check if problems appear."),
			}

	case comp == LinkUnknown:
		return tr("Не удалось проверить сетевой адаптер, поэтому цепочка определена не полностью. Если интернет при этом работает, проблема может быть в опросе адаптера; повторите проверку.",
				"Could not check the network adapter, so the chain is not fully determined. If the internet works, the problem may be in querying the adapter; repeat the check."),
			[]string{
				tr("Откройте «Параметры → Сеть и Интернет» и проверьте состояние адаптера.", "Open Settings → Network & Internet and check the adapter state."),
				tr("Повторите проверку подключения целиком.", "Repeat the whole connection check."),
			},
			[]string{
				tr("Повторите проверку: состояние адаптера должно определиться.", "Repeat the check: the adapter state should be determined."),
			}

	case ext == LinkSkipped || ext == LinkUnknown || dns == LinkSkipped || dns == LinkUnknown:
		if ext == LinkOK {
			return tr("Внешние адреса доступны, но DNS проверить не удалось: часть звеньев осталась без данных. Повторите проверку.",
					"External addresses are reachable, but DNS could not be checked: some links have no data. Repeat the check."),
				[]string{
					tr("Повторите проверку подключения целиком.", "Repeat the whole connection check."),
					tr("Проверьте настройки DNS в «Параметрах → Сеть и Интернет».", "Check the DNS settings in Settings → Network & Internet."),
				},
				[]string{
					tr("Повторите проверку: DNS должен подтвердить все контрольные имена.", "Repeat the check: DNS should confirm all control names."),
				}
		}
		return tr("Проверка цепочки не завершена: внешняя сеть или DNS не проверялись до конца. Запустите проверку ещё раз и дождитесь её окончания.",
				"The chain check did not complete: the external network or DNS was not checked to the end. Run the check again and wait for it to finish."),
			[]string{
				tr("Запустите проверку интернета ещё раз и дождитесь её окончания.", "Run the internet check again and wait for it to finish."),
				tr("Если проверка прерывается, проверьте подключение к сети и повторите её.", "If the check is interrupted, check your network connection and repeat it."),
			},
			[]string{
				tr("Повторите проверку и дождитесь её окончания: все звенья должны получить данные.", "Repeat the check and wait for it to finish: all links should get data."),
			}
	}

	// All measured links answered.
	obs := tr("Все звенья цепи ответили: адаптер подключён, шлюз отвечает, внешние адреса доступны, DNS работает.", "All links answered: the adapter is connected, the gateway responds, external addresses are reachable and DNS works.")
	if router == LinkUnknown {
		obs = tr("Адаптер подключён, внешние адреса и DNS отвечают. Шлюз по умолчанию определить не удалось, поэтому проверка роутера не выполнялась.", "The adapter is connected, external addresses and DNS respond. The default gateway could not be determined, so the router was not checked.")
	}
	return obs, []string{
		tr("Ничего менять не нужно — соединение работает, дополнительных действий не требуется.", "No changes needed — the connection works, no further action is required."),
		tr("Если сайты всё равно не открываются, проверьте VPN, прокси и настройки даты и времени.", "If sites still do not open, check VPN, proxy and the date and time settings."),
	}, []string{
		tr("Повторите проверку в обычных условиях: все четыре звена должны снова ответить.", "Repeat the check under normal conditions: all four links should answer again."),
	}
}

// dnsCheckText is the expected outcome of a repeat check after DNS/VPN
// changes. It includes the measured count when there are results, so the
// verification has a concrete criterion.
func dnsCheckText(rows []DNSCheck) string {
	ok, total := countDNS(rows)
	if total > 0 {
		return trf("После смены DNS или отключения VPN повторите проверку: все контрольные имена DNS должны разрешиться (сейчас — %d из %d).", "After changing DNS or disabling VPN, repeat the check: all control DNS names should resolve (now %d of %d).", ok, total)
	}
	return tr("После смены DNS или отключения VPN повторите проверку: все контрольные имена DNS должны разрешиться.", "After changing DNS or disabling VPN, repeat the check: all control DNS names should resolve.")
}

func interimChain(info NetworkInfo, infoErr string, gw GatewayProbeResult, checked bool) []ChainLink {
	return []ChainLink{
		computerLink(info, infoErr),
		routerLink(info, infoErr, gw, checked),
		{Key: LinkExternal, Title: linkTitle(LinkExternal), State: LinkUnknown, Summary: tr("Проверяется", "Checking"), Detail: tr("Контрольные адреса: ICMP и TCP :443", "Control addresses: ICMP and TCP :443")},
		{Key: LinkDNS, Title: linkTitle(LinkDNS), State: LinkUnknown, Summary: tr("Проверяется", "Checking"), Detail: tr("Разрешение контрольных имён", "Resolving control names")},
	}
}

func interimDetail(info NetworkInfo, infoErr string, gw GatewayProbeResult, checked bool) string {
	c := computerLink(info, infoErr)
	if c.State == LinkFail {
		return c.Summary + "."
	}
	r := routerLink(info, infoErr, gw, checked)
	parts := []string{c.Summary}
	if r.State != LinkSkipped {
		parts = append(parts, r.Summary)
	}
	return strings.Join(parts, " · ") + tr(". Проверяем внешнюю сеть и DNS…", ". Checking the external network and DNS…")
}

// defaultGatewayProbe checks the gateway with ICMP first and falls back to
// TCP 53/80/443 when ICMP is blocked. All ports are tried in parallel.
func defaultGatewayProbe(cfg Config) GatewayProbeFunc {
	return func(ctx context.Context, gateway string, timeout time.Duration) GatewayProbeResult {
		if timeout <= 0 {
			timeout = 1500 * time.Millisecond
		}
		if ctx.Err() != nil {
			return GatewayProbeResult{Error: ctx.Err().Error()}
		}
		pctx, cancel := context.WithTimeout(ctx, timeout)
		_, err := cfg.Probe(pctx, gateway, timeout)
		cancel()
		if err == nil {
			return GatewayProbeResult{OK: true, Method: platformProbeMethod}
		}

		ports := []string{"53", "80", "443"}
		type attempt struct {
			port string
			err  error
		}
		ch := make(chan attempt, len(ports))
		d := net.Dialer{Timeout: timeout}
		for _, port := range ports {
			port := port
			go func() {
				c, derr := d.DialContext(ctx, "tcp", net.JoinHostPort(gateway, port))
				if derr == nil {
					_ = c.Close()
				}
				ch <- attempt{port: port, err: derr}
			}()
		}
		for i := 0; i < len(ports); i++ {
			select {
			case <-ctx.Done():
				return GatewayProbeResult{Error: ctx.Err().Error()}
			case r := <-ch:
				if r.err == nil {
					return GatewayProbeResult{OK: true, Method: "TCP " + r.port}
				}
			}
		}
		return GatewayProbeResult{Error: tr("ICMP и TCP 53/80/443 не ответили", "ICMP and TCP 53/80/443 did not respond")}
	}
}

// preflightReachable is a fast, bounded reachability check before the long
// ping/DNS/TCP/speed scenario. It runs the configured ICMP, DNS and TCP probes
// in parallel and reports success on the first answer. When nothing answers,
// Run stops early instead of waiting for every timeout in the full scenario.
func preflightReachable(ctx context.Context, cfg Config) bool {
	pctx, cancel := context.WithCancel(ctx)
	defer cancel()

	found := make(chan struct{}, 1)
	mark := func() {
		select {
		case found <- struct{}{}:
		default:
		}
	}
	var wg sync.WaitGroup
	start := func(fn func()) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			fn()
		}()
	}

	for _, target := range cfg.TCPTargets {
		target := target
		start(func() {
			d := net.Dialer{Timeout: cfg.TCPTimeout}
			c, err := d.DialContext(pctx, "tcp", target)
			if err != nil {
				return
			}
			_ = c.Close()
			mark()
			cancel()
		})
	}
	for _, host := range cfg.DNSTargets {
		host := host
		start(func() {
			lctx, lcancel := context.WithTimeout(pctx, 4*time.Second)
			defer lcancel()
			addrs, err := cfg.Resolver.LookupHost(lctx, host)
			if err == nil && len(addrs) > 0 {
				mark()
				cancel()
			}
		})
	}
	for _, host := range cfg.PingTargets {
		host := host
		start(func() {
			if _, err := cfg.Probe(pctx, host, cfg.ProbeTimeout); err == nil {
				mark()
				cancel()
			}
		})
	}

	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()
	select {
	case <-found:
		return true
	case <-ctx.Done():
		return false
	case <-done:
		select {
		case <-found:
			return true
		default:
			return false
		}
	}
}

// connectionFacts lists the measured facts behind the chain for the UI/report.
func connectionFacts(info NetworkInfo, infoErr string, gw GatewayProbeResult, checked bool, res Result, checksRan bool) []string {
	var facts []string
	switch {
	case infoErr != "":
		facts = append(facts, trf("Сетевой адаптер: не удалось получить сведения (%s).", "Network adapter: could not get information (%s).", infoErr))
	case !info.AdapterUp:
		facts = append(facts, tr("Сетевой адаптер: активный интерфейс и маршрут по умолчанию не найдены.", "Network adapter: no active interface or default route found."))
	default:
		f := tr("Сетевой адаптер: ", "Network adapter: ") + adapterLabel(info)
		if info.IP != "" {
			f += " · IP " + info.IP
		}
		if info.HasGateway {
			f += tr(" · шлюз ", " · gateway ") + info.Gateway
		}
		facts = append(facts, f+".")
	}
	switch {
	case checked && gw.OK:
		method := gw.Method
		if method == "" {
			method = tr("ответ", "response")
		}
		facts = append(facts, trf("Шлюз %s: ответил (%s).", "Gateway %s: responded (%s).", info.Gateway, method))
	case checked:
		facts = append(facts, trf("Шлюз %s: не ответил на ICMP и TCP 53/80/443.", "Gateway %s: did not respond to ICMP or TCP 53/80/443.", info.Gateway))
	case info.HasGateway:
		facts = append(facts, trf("Шлюз %s: не проверялся.", "Gateway %s: not checked.", info.Gateway))
	default:
		facts = append(facts, tr("Шлюз: не определён.", "Gateway: not determined."))
	}
	if checksRan {
		var parts []string
		if ok, total := countPing(res.Ping); total > 0 {
			parts = append(parts, trf("ICMP — %d из %d узлов", "ICMP — %d of %d hosts", ok, total))
		}
		if ok, total := countTCP(res.TCP); total > 0 {
			parts = append(parts, trf("TCP :443 — %d из %d", "TCP :443 — %d of %d", ok, total))
		}
		if ok, total := countDNS(res.DNS); total > 0 {
			parts = append(parts, trf("DNS — %d из %d имён", "DNS — %d of %d names", ok, total))
		}
		if len(parts) > 0 {
			facts = append(facts, tr("Проверки: ", "Checks: ")+strings.Join(parts, " · ")+".")
		}
	}
	if res.Speed.Skipped {
		reason := res.Speed.SkipReason
		if reason == "" {
			reason = res.Connection.SkipReason
		}
		if reason == "" {
			reason = skipReasonText("")
		}
		facts = append(facts, tr("Скорость и bufferbloat не измерялись: ", "Speed and bufferbloat were not measured: ")+reason+".")
	}
	return facts
}
