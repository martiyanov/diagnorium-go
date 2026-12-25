//go:build windows

package netcheck

import (
	"context"
	"encoding/binary"
	"fmt"
	"net"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	modIphlpapi         = windows.NewLazySystemDLL("iphlpapi.dll")
	procIcmpCreateFile  = modIphlpapi.NewProc("IcmpCreateFile")
	procIcmpCloseHandle = modIphlpapi.NewProc("IcmpCloseHandle")
	procIcmpSendEcho    = modIphlpapi.NewProc("IcmpSendEcho")
)

type ipOptionInformation struct {
	Ttl         uint8
	Tos         uint8
	Flags       uint8
	OptionsSize uint8
	OptionsData uintptr
}

// icmpEchoReply mirrors the x64 ICMP_ECHO_REPLY layout.
type icmpEchoReply struct {
	Address       uint32
	Status        uint32
	RoundTripTime uint32
	DataSize      uint16
	Reserved      uint16
	Data          uintptr
	Options       ipOptionInformation
}

func platformProbe() ProbeFunc { return icmpProbe }

// platformProbeMethod is the human label of the default latency probe used
// by the gateway check.
const platformProbeMethod = "ICMP"

// icmpProbe sends one IPv4 ICMP echo through iphlpapi.dll. This works without
// raw sockets and without administrator rights; Windows may still block ICMP
// by policy, in which case Run can fall back to a TCP latency probe.
func icmpProbe(ctx context.Context, host string, timeout time.Duration) (time.Duration, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if timeout <= 0 {
		timeout = time.Second
	}
	var ip net.IP
	if p := net.ParseIP(host); p != nil {
		ip = p.To4()
	} else {
		ips, err := net.DefaultResolver.LookupIP(ctx, "ip4", host)
		if err != nil || len(ips) == 0 {
			if err == nil {
				err = fmt.Errorf("%s", tr("нет IPv4-адреса", "no IPv4 address"))
			}
			return 0, err
		}
		ip = ips[0].To4()
	}
	if ip == nil {
		return 0, fmt.Errorf("%s", tr("нужен IPv4-адрес", "an IPv4 address is required"))
	}
	// IN_ADDR is stored in network byte order; as a little-endian ULONG this
	// is exactly what inet_addr() returns and what IcmpSendEcho expects.
	dest := binary.LittleEndian.Uint32(ip)
	handle, _, _ := procIcmpCreateFile.Call()
	if handle == 0 || handle == ^uintptr(0) {
		return 0, fmt.Errorf("IcmpCreateFile failed")
	}
	defer procIcmpCloseHandle.Call(handle)

	payload := []byte("diagnorium")
	const replySize = 256
	var reply [replySize]byte
	start := time.Now()
	r, _, callErr := procIcmpSendEcho.Call(
		handle,
		uintptr(dest),
		uintptr(unsafe.Pointer(&payload[0])),
		uintptr(len(payload)),
		0,
		uintptr(unsafe.Pointer(&reply[0])),
		uintptr(replySize),
		uintptr(timeout.Milliseconds()),
	)
	if r == 0 {
		// IcmpSendEcho returns 0 and sets LastError (e.g. 11010 timeout, or
		// IP_NO_RESOURCES when the network blocks ICMP). Keep the public
		// message understandable; the separate TCP/DNS checks still work.
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		_ = callErr
		return 0, fmt.Errorf("%s", tr("ICMP: нет ответа (сеть или провайдер могут блокировать ICMP)", "ICMP: no response (the network or provider may be blocking ICMP)"))
	}
	if ctx.Err() != nil {
		return 0, ctx.Err()
	}
	rep := (*icmpEchoReply)(unsafe.Pointer(&reply[0]))
	if rep.Status != 0 {
		return 0, fmt.Errorf("ICMP status %d", rep.Status)
	}
	rtt := time.Duration(rep.RoundTripTime) * time.Millisecond
	if rtt <= 0 {
		// IcmpSendEcho rounds to milliseconds; on loopback/LAN it can be 0.
		rtt = time.Since(start)
		if rtt < time.Microsecond {
			rtt = time.Microsecond
		}
	}
	return rtt, nil
}
