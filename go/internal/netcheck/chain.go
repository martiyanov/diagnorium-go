package netcheck

import (
	"context"
	"fmt"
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
		return "Компьютер"
	case LinkRouter:
		return "Роутер"
	case LinkExternal:
		return "Внешняя сеть"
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
		return typ + " «" + name + "»"
	case name != "":
		return name
	case typ != "":
		return typ
	default:
		return "сетевой адаптер"
	}
}

func computerLink(info NetworkInfo, infoErr string) ChainLink {
	l := ChainLink{Key: LinkComputer, Title: linkTitle(LinkComputer)}
	if infoErr != "" {
		l.State = LinkUnknown
		l.Summary = "Не удалось проверить сетевой адаптер"
		l.Detail = infoErr
		return l
	}
	if !info.AdapterUp {
		l.State = LinkFail
		l.Summary = "Сетевой адаптер не подключён"
		l.Detail = "Нет активного интерфейса с адресом и маршрутом по умолчанию."
		return l
	}
	if info.RouteKnown && !info.HasGateway {
		l.State = LinkFail
		l.Summary = "Нет маршрута по умолчанию"
		parts := []string{"Адаптер " + adapterLabel(info) + " подключён"}
		if info.IP != "" {
			parts = append(parts, info.IP)
		}
		l.Detail = strings.Join(parts, " · ") + ", но шлюз по умолчанию не найден."
		return l
	}
	l.State = LinkOK
	l.Summary = "Сетевой адаптер подключён"
	parts := []string{adapterLabel(info)}
	if info.IP != "" {
		parts = append(parts, info.IP)
	}
	if info.HasGateway {
		parts = append(parts, "шлюз "+info.Gateway)
	}
	l.Detail = strings.Join(parts, " · ")
	return l
}

func routerLink(info NetworkInfo, infoErr string, gw GatewayProbeResult, checked bool) ChainLink {
	l := ChainLink{Key: LinkRouter, Title: linkTitle(LinkRouter)}
	if infoErr != "" {
		l.State = LinkUnknown
		l.Summary = "Шлюз не проверялся"
		l.Detail = "Не удалось получить сведения о сетевом адаптере."
		return l
	}
	if !info.AdapterUp {
		l.State = LinkSkipped
		l.Summary = "Не проверялось"
		l.Detail = "Сетевой адаптер не подключён."
		return l
	}
	if info.RouteKnown && !info.HasGateway {
		l.State = LinkFail
		l.Summary = "Шлюз не определён"
		l.Detail = "В таблице маршрутов нет шлюза по умолчанию."
		return l
	}
	if !info.HasGateway {
		l.State = LinkUnknown
		l.Summary = "Шлюз не определён"
		l.Detail = "Не удалось определить шлюз по умолчанию; проверка роутера недоступна."
		return l
	}
	if !checked {
		l.State = LinkUnknown
		l.Summary = "Шлюз не проверялся"
		l.Detail = info.Gateway
		return l
	}
	if gw.OK {
		l.State = LinkOK
		l.Summary = "Шлюз отвечает"
		l.Detail = info.Gateway
		if gw.Method != "" {
			l.Detail += " · " + gw.Method
		}
		return l
	}
	l.State = LinkFail
	l.Summary = "Шлюз не отвечает"
	l.Detail = info.Gateway + " не ответил на ICMP и TCP 53/80/443."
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
		parts = append(parts, fmt.Sprintf("ICMP — %d из %d узлов", pingOK, pingTotal))
	}
	if tcpTotal > 0 {
		parts = append(parts, fmt.Sprintf("TCP :443 — %d из %d", tcpOK, tcpTotal))
	}
	// DNS is its own link; show it here only when there are no ICMP/TCP
	// controls, otherwise the row would look partial while DNS alone failed.
	if dnsTotal > 0 && len(parts) == 0 {
		parts = append(parts, fmt.Sprintf("DNS — %d из %d имён", dnsOK, dnsTotal))
	}
	l.Detail = strings.Join(parts, " · ")

	if !reachable {
		l.State = LinkFail
		l.Summary = "Контрольные адреса недоступны"
		if l.Detail == "" {
			l.Detail = "ICMP, TCP :443 и DNS не ответили."
		}
		return l
	}
	switch {
	case tcpTotal == 0, tcpOK == tcpTotal:
		l.State = LinkOK
		l.Summary = "Контрольные адреса доступны"
	case tcpOK > 0:
		l.State = LinkPartial
		l.Summary = "Контрольные адреса доступны частично"
	default:
		// ICMP or DNS answered while every TCP :443 check failed.
		l.State = LinkPartial
		l.Summary = "TCP :443 недоступен, но ICMP или DNS отвечают"
	}
	return l
}

func dnsLink(rows []DNSCheck, preflightFailed bool) ChainLink {
	l := ChainLink{Key: LinkDNS, Title: linkTitle(LinkDNS)}
	ok, total := countDNS(rows)
	if preflightFailed {
		l.State = LinkFail
		l.Summary = "DNS не подтвердил работу"
		l.Detail = "Предварительная проверка: ни одно контрольное имя не разрешилось."
		return l
	}
	if total == 0 {
		l.State = LinkUnknown
		l.Summary = "DNS не проверялся"
		l.Detail = "Нет результатов разрешения имён."
		return l
	}
	l.Detail = fmt.Sprintf("Разрешилось %d из %d контрольных имён.", ok, total)
	switch {
	case ok == total:
		l.State = LinkOK
		l.Summary = "DNS подтвердил работу"
	case ok == 0:
		l.State = LinkFail
		l.Summary = "DNS не подтвердил работу"
	default:
		l.State = LinkPartial
		l.Summary = "DNS подтвердил работу частично"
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
				ext = ChainLink{Key: LinkExternal, Title: linkTitle(LinkExternal), State: LinkUnknown, Summary: "Не проверялось до конца", Detail: "Проверка прервана."}
			}
			if dns.State != LinkOK && dns.State != LinkPartial {
				dns = ChainLink{Key: LinkDNS, Title: linkTitle(LinkDNS), State: LinkUnknown, Summary: "Не проверялось до конца", Detail: "Проверка прервана."}
			}
		}
	case in.PreflightFailed:
		ext = ChainLink{
			Key: LinkExternal, Title: linkTitle(LinkExternal),
			State: LinkFail, Summary: "Контрольные адреса недоступны",
			Detail: "Предварительная проверка: ICMP, TCP :443 и DNS не ответили.",
		}
		dns = dnsLink(nil, true)
	default:
		detail := humanSkipReason(in.SkipReason)
		ext = ChainLink{Key: LinkExternal, Title: linkTitle(LinkExternal), State: LinkSkipped, Summary: "Не проверялось", Detail: detail}
		dns = ChainLink{Key: LinkDNS, Title: linkTitle(LinkDNS), State: LinkSkipped, Summary: "Не проверялось", Detail: detail}
	}
	links := []ChainLink{comp, router, ext, dns}
	conn := Connection{Links: links}
	conn.Observation, conn.WhatToDo = describeChain(links, in)

	// The speed test is bound to the own endpoint by hostname. It is skipped
	// when the connection chain shows there is nothing to measure; the long
	// download/upload/bufferbloat scenario is never started in that case.
	if in.ChecksRan {
		switch {
		case ext.State == LinkFail:
			conn.SpeedSkipped = true
			conn.SkipReason = "внешняя сеть недоступна"
		case in.Cancelled:
			conn.SpeedSkipped = true
			conn.SkipReason = "проверка прервана"
		}
	} else {
		conn.SpeedSkipped = true
		switch {
		case ext.State == LinkFail:
			conn.SkipReason = "внешняя сеть недоступна"
		case in.SkipReason != "":
			conn.SkipReason = in.SkipReason
		default:
			conn.SkipReason = "проверка прервана"
		}
	}
	return conn
}

func humanSkipReason(reason string) string {
	switch reason {
	case "сетевой адаптер не подключён":
		return "Сетевой адаптер не подключён."
	case "нет маршрута по умолчанию":
		return "Нет маршрута по умолчанию."
	case "внешняя сеть недоступна":
		return "Внешняя сеть недоступна."
	case "проверка прервана":
		return "Проверка прервана."
	default:
		return "Проверка не выполнялась."
	}
}

func describeChain(links []ChainLink, in ChainInput) (string, []string) {
	comp := stateOf(links, LinkComputer)
	router := stateOf(links, LinkRouter)
	ext := stateOf(links, LinkExternal)
	dns := stateOf(links, LinkDNS)
	compLink := linkOf(links, LinkComputer)

	switch {
	case comp == LinkFail:
		if strings.Contains(compLink.Summary, "маршрута") {
			return "Сетевой адаптер подключён, но маршрут по умолчанию не найден, поэтому проверка дальше не выполнялась. Это наблюдение локальной проверки, а не вывод о причине.",
				[]string{
					"Проверьте, что компьютер подключён к сети роутера, а не только к адаптеру.",
					"Откройте «Параметры → Сеть и Интернет» и проверьте IP-адрес и шлюз.",
					"Если используется VPN или PPPoE, подключите его и повторите проверку.",
				}
		}
		return "Сетевой адаптер не подключён, поэтому связь с роутером, внешней сетью и DNS не проверялась. Это наблюдение локальной проверки, а не вывод о причине.",
			[]string{
				"Проверьте, включён ли Wi‑Fi или вставлен кабель сетевого адаптера.",
				"Откройте «Параметры → Сеть и Интернет» и проверьте состояние адаптера.",
				"После подключения к сети запустите проверку ещё раз.",
			}

	case ext == LinkFail:
		if router == LinkFail {
			return "Адаптер подключён, но шлюз не ответил, а контрольные внешние адреса и DNS недоступны. По локальным измерениям нельзя точно определить, где обрыв: у роутера, на линии провайдера или дальше.",
				[]string{
					"Проверьте, включён ли роутер и подключён ли он к интернету: кабель провайдера и индикаторы.",
					"Перезагрузите роутер и повторите проверку.",
					"Если проблема сохраняется, обратитесь к провайдеру. Но локальные измерения не доказывают, что причина на его стороне.",
				}
		}
		return "Адаптер подключён и шлюз отвечает, но контрольные внешние адреса (ICMP и TCP :443) и DNS недоступны. По локальным измерениям нельзя точно определить, где обрыв: у роутера, на линии провайдера или дальше.",
			[]string{
				"Проверьте подключение роутера к интернету: кабель провайдера и индикаторы на роутере.",
				"Перезагрузите роутер и повторите проверку.",
				"Если проблема сохраняется, обратитесь к провайдеру. Но локальные измерения не доказывают, что причина на его стороне.",
			}

	case dns == LinkFail:
		extWord := "Внешние адреса доступны"
		if ext == LinkPartial {
			extWord = "Внешние адреса доступны частично"
		}
		return extWord + ", но DNS не подтвердил работу: контрольные имена не разрешились. Сайты по именам могут не открываться, хотя подключение по IP отвечает.",
			[]string{
				"Проверьте настройки DNS в «Параметрах → Сеть и Интернет» или на роутере.",
				"Если включены VPN или прокси, временно отключите их и повторите проверку.",
				"Попробуйте перезагрузить роутер; если не поможет — укажите другой DNS-сервер.",
			}

	case dns == LinkPartial:
		ok, total := countDNS(in.DNS)
		return fmt.Sprintf("Внешние адреса доступны, но DNS подтвердил работу частично: разрешилось %d из %d контрольных имён. Часть сайтов может не открываться.", ok, total),
			[]string{
				"Проверьте настройки DNS в «Параметрах → Сеть и Интернет» или на роутере.",
				"Если включены VPN или прокси, временно отключите их и повторите проверку.",
				"Попробуйте перезагрузить роутер; если не поможет — укажите другой DNS-сервер.",
			}

	case ext == LinkPartial:
		return "Контрольные внешние адреса ответили частично: часть проверок недоступна, часть работает. Это может быть блокировка отдельных адресов или сервисов, а не полный обрыв.",
			[]string{
				"Если конкретные сайты или сервисы не открываются, проверьте VPN, прокси и фильтрацию.",
				"Повторите проверку позже: результат зависит от того, какие контрольные адреса доступны.",
			}

	case router == LinkFail:
		return "Шлюз не ответил на ICMP и TCP 53/80/443, но внешняя сеть и DNS доступны. Возможно, роутер просто не отвечает на такие проверки, а не обрыв.",
			[]string{
				"Если интернет работает, это может быть особенность роутера или блокировка ICMP и портов.",
				"Если сайты не открываются, проверьте VPN и прокси и повторите проверку.",
			}

	case comp == LinkUnknown:
		return "Не удалось проверить сетевой адаптер, поэтому цепочка определена не полностью. Если интернет при этом работает, проблема может быть в опросе адаптера; повторите проверку.",
			[]string{
				"Откройте «Параметры → Сеть и Интернет» и проверьте состояние адаптера.",
				"Повторите проверку подключения целиком.",
			}

	case ext == LinkSkipped || ext == LinkUnknown || dns == LinkSkipped || dns == LinkUnknown:
		if ext == LinkOK {
			return "Внешние адреса доступны, но DNS проверить не удалось: часть звеньев осталась без данных. Повторите проверку.",
				[]string{
					"Повторите проверку подключения целиком.",
					"Проверьте настройки DNS в «Параметрах → Сеть и Интернет».",
				}
		}
		return "Проверка цепочки не завершена: внешняя сеть или DNS не проверялись до конца. Запустите проверку ещё раз и дождитесь её окончания.",
			[]string{
				"Запустите проверку интернета ещё раз и дождитесь её окончания.",
				"Если проверка прерывается, проверьте подключение к сети и повторите её.",
			}
	}

	// All measured links answered.
	obs := "Все звенья цепи ответили: адаптер подключён, шлюз отвечает, внешние адреса доступны, DNS работает."
	if router == LinkUnknown {
		obs = "Адаптер подключён, внешние адреса и DNS отвечают. Шлюз по умолчанию определить не удалось, поэтому проверка роутера не выполнялась."
	}
	return obs, []string{
		"Соединение работает — дополнительных действий не требуется.",
		"Если сайты всё равно не открываются, проверьте VPN, прокси и настройки даты и времени.",
	}
}

func interimChain(info NetworkInfo, infoErr string, gw GatewayProbeResult, checked bool) []ChainLink {
	return []ChainLink{
		computerLink(info, infoErr),
		routerLink(info, infoErr, gw, checked),
		{Key: LinkExternal, Title: linkTitle(LinkExternal), State: LinkUnknown, Summary: "Проверяется", Detail: "Контрольные адреса: ICMP и TCP :443"},
		{Key: LinkDNS, Title: linkTitle(LinkDNS), State: LinkUnknown, Summary: "Проверяется", Detail: "Разрешение контрольных имён"},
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
	return strings.Join(parts, " · ") + ". Проверяем внешнюю сеть и DNS…"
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
		return GatewayProbeResult{Error: "ICMP и TCP 53/80/443 не ответили"}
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
		facts = append(facts, "Сетевой адаптер: не удалось получить сведения ("+infoErr+").")
	case !info.AdapterUp:
		facts = append(facts, "Сетевой адаптер: активный интерфейс и маршрут по умолчанию не найдены.")
	default:
		f := "Сетевой адаптер: " + adapterLabel(info)
		if info.IP != "" {
			f += " · IP " + info.IP
		}
		if info.HasGateway {
			f += " · шлюз " + info.Gateway
		}
		facts = append(facts, f+".")
	}
	switch {
	case checked && gw.OK:
		method := gw.Method
		if method == "" {
			method = "ответ"
		}
		facts = append(facts, "Шлюз "+info.Gateway+": ответил ("+method+").")
	case checked:
		facts = append(facts, "Шлюз "+info.Gateway+": не ответил на ICMP и TCP 53/80/443.")
	case info.HasGateway:
		facts = append(facts, "Шлюз "+info.Gateway+": не проверялся.")
	default:
		facts = append(facts, "Шлюз: не определён.")
	}
	if checksRan {
		var parts []string
		if ok, total := countPing(res.Ping); total > 0 {
			parts = append(parts, fmt.Sprintf("ICMP — %d из %d узлов", ok, total))
		}
		if ok, total := countTCP(res.TCP); total > 0 {
			parts = append(parts, fmt.Sprintf("TCP :443 — %d из %d", ok, total))
		}
		if ok, total := countDNS(res.DNS); total > 0 {
			parts = append(parts, fmt.Sprintf("DNS — %d из %d имён", ok, total))
		}
		if len(parts) > 0 {
			facts = append(facts, "Проверки: "+strings.Join(parts, " · ")+".")
		}
	}
	if res.Speed.Skipped {
		reason := res.Speed.SkipReason
		if reason == "" {
			reason = res.Connection.SkipReason
		}
		if reason == "" {
			reason = "измерение скорости пропущено"
		}
		facts = append(facts, "Скорость и bufferbloat не измерялись: "+reason+".")
	}
	return facts
}
