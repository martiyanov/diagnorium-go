//go:build windows

package netcheck

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

// platformNetworkInfo reads the active adapters from iphlpapi and picks the
// best one that has an IPv4 address and (if the routing table is available)
// a default gateway. Read-only, no administrator rights.
func platformNetworkInfo() (NetworkInfo, error) {
	const flags = windows.GAA_FLAG_INCLUDE_GATEWAYS | windows.GAA_FLAG_SKIP_ANYCAST |
		windows.GAA_FLAG_SKIP_MULTICAST | windows.GAA_FLAG_SKIP_DNS_SERVER

	size := uint32(16 * 1024)
	for attempt := 0; attempt < 4; attempt++ {
		buf := make([]byte, size)
		head := (*windows.IpAdapterAddresses)(unsafe.Pointer(&buf[0]))
		err := windows.GetAdaptersAddresses(windows.AF_UNSPEC, flags, 0, head, &size)
		if err == nil {
			return pickActiveAdapter(head), nil
		}
		if err == windows.ERROR_BUFFER_OVERFLOW && size > 0 {
			continue
		}
		return NetworkInfo{}, err
	}
	return NetworkInfo{}, fmt.Errorf("%s", tr("GetAdaptersAddresses: не удалось выделить буфер", "GetAdaptersAddresses: could not allocate the buffer"))
}

func adapterTypeName(t uint32) string {
	switch t {
	case windows.IF_TYPE_ETHERNET_CSMACD:
		return "Ethernet"
	case windows.IF_TYPE_IEEE80211:
		return "Wi‑Fi"
	case windows.IF_TYPE_PPP:
		return "PPP"
	case windows.IF_TYPE_TUNNEL:
		return tr("VPN / туннель", "VPN / tunnel")
	case windows.IF_TYPE_IEEE1394:
		return "FireWire"
	default:
		return tr("Сетевой адаптер", "Network adapter")
	}
}

type adapterCandidate struct {
	info  NetworkInfo
	score int
}

// pickActiveAdapter prefers an up Ethernet/Wi‑Fi adapter with an IPv4 address
// and a default gateway. If none has a gateway, an up adapter is still
// reported as connected but without a route (HasGateway=false, RouteKnown=true).
func pickActiveAdapter(head *windows.IpAdapterAddresses) NetworkInfo {
	var best *adapterCandidate
	var upNoGateway *NetworkInfo

	for a := head; a != nil; a = a.Next {
		if a.OperStatus != windows.IfOperStatusUp {
			continue
		}
		if a.IfType == windows.IF_TYPE_SOFTWARE_LOOPBACK {
			continue
		}
		ip := ""
		for u := a.FirstUnicastAddress; u != nil; u = u.Next {
			v4 := u.Address.IP().To4()
			if v4 == nil || v4.IsLoopback() || v4.IsLinkLocalUnicast() || v4.IsUnspecified() {
				continue
			}
			ip = v4.String()
			break
		}
		if ip == "" {
			continue
		}
		gw := ""
		for g := a.FirstGatewayAddress; g != nil; g = g.Next {
			v4 := g.Address.IP().To4()
			if v4 == nil || v4.IsUnspecified() || v4.IsLoopback() {
				continue
			}
			gw = v4.String()
			break
		}
		name := windows.UTF16PtrToString(a.FriendlyName)
		if name == "" {
			name = windows.UTF16PtrToString(a.Description)
		}
		info := NetworkInfo{
			AdapterUp:   true,
			AdapterName: name,
			AdapterType: adapterTypeName(a.IfType),
			IP:          ip,
			Gateway:     gw,
			HasGateway:  gw != "",
			RouteKnown:  true,
		}
		if gw == "" {
			if upNoGateway == nil {
				tmp := info
				upNoGateway = &tmp
			}
			continue
		}
		score := 1
		switch a.IfType {
		case windows.IF_TYPE_ETHERNET_CSMACD, windows.IF_TYPE_IEEE80211:
			score = 3
		case windows.IF_TYPE_PPP:
			score = 2
		}
		if best == nil || score > best.score {
			best = &adapterCandidate{info: info, score: score}
		}
	}
	if best != nil {
		return best.info
	}
	if upNoGateway != nil {
		return *upNoGateway
	}
	return NetworkInfo{}
}
