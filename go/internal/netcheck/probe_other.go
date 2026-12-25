//go:build !windows

package netcheck

import (
	"context"
	"net"
	"time"
)

// On non-Windows builds (tests/dev) the platform probe is a TCP connect to
// host:443. The Windows build uses ICMP; a TCP fallback also exists there.
func platformProbe() ProbeFunc {
	return func(ctx context.Context, host string, timeout time.Duration) (time.Duration, error) {
		return tcpProbeHost(ctx, host, timeout)
	}
}

// platformProbeMethod is the human label of the default latency probe used
// by the gateway check.
const platformProbeMethod = "TCP 443"

func tcpProbeHost(ctx context.Context, host string, timeout time.Duration) (time.Duration, error) {
	if timeout <= 0 {
		timeout = time.Second
	}
	d := net.Dialer{Timeout: timeout}
	start := time.Now()
	c, err := d.DialContext(ctx, "tcp", net.JoinHostPort(host, "443"))
	if err != nil {
		return 0, err
	}
	defer c.Close()
	return time.Since(start), nil
}
