//go:build !windows

package netcheck

import (
	"net"
	"strings"
)

// platformNetworkInfo is the non-Windows fallback used by tests and the CLI
// on developer machines. It finds an up, non-loopback interface with an IPv4
// address. Route inspection is not available, so RouteKnown stays false and
// the router link is reported as unknown instead of failed.
func platformNetworkInfo() (NetworkInfo, error) {
	ifaces, err := net.Interfaces()
	if err != nil {
		return NetworkInfo{}, err
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		ip := ""
		for _, addr := range addrs {
			var v4 net.IP
			switch v := addr.(type) {
			case *net.IPNet:
				v4 = v.IP.To4()
			case *net.IPAddr:
				v4 = v.IP.To4()
			}
			if v4 == nil || v4.IsLoopback() || v4.IsLinkLocalUnicast() || v4.IsUnspecified() {
				continue
			}
			ip = v4.String()
			break
		}
		if ip == "" {
			continue
		}
		return NetworkInfo{
			AdapterUp:   true,
			AdapterName: iface.Name,
			AdapterType: fallbackAdapterType(iface.Name),
			IP:          ip,
		}, nil
	}
	return NetworkInfo{}, nil
}

func fallbackAdapterType(name string) string {
	n := strings.ToLower(name)
	switch {
	case strings.HasPrefix(n, "utun"), strings.HasPrefix(n, "tun"), strings.HasPrefix(n, "tap"), strings.HasPrefix(n, "wg"), strings.HasPrefix(n, "ipsec"):
		return tr("VPN / туннель", "VPN / tunnel")
	case strings.HasPrefix(n, "en"), strings.HasPrefix(n, "eth"), strings.HasPrefix(n, "wl"), strings.HasPrefix(n, "wlan"):
		return "Ethernet / Wi‑Fi"
	default:
		return tr("Сеть", "Network")
	}
}
