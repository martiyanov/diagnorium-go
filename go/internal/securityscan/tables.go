package securityscan

import (
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"strconv"
)

// parseTCPTable decodes a GetExtendedTcpTable result for
// TCP_TABLE_OWNER_PID_ALL (IPv4 or IPv6). It is kept separate from the
// Windows API call so it can be tested with synthetic rows on any platform.
func parseTCPTable(data []byte, ipv6 bool) ([]Endpoint, error) {
	if len(data) < 4 {
		return nil, errors.New("TCP table is shorter than its count header")
	}
	count := int(binary.LittleEndian.Uint32(data[:4]))
	rowSize := 24
	family := "IPv4"
	if ipv6 {
		rowSize = 56
		family = "IPv6"
	}
	if count < 0 || count > 100000 {
		return nil, fmt.Errorf("implausible TCP table count: %d", count)
	}
	if len(data) < 4+count*rowSize {
		return nil, fmt.Errorf("TCP table is truncated: %d rows need %d bytes, have %d", count, 4+count*rowSize, len(data))
	}
	out := make([]Endpoint, 0, count)
	for i := 0; i < count; i++ {
		r := data[4+i*rowSize : 4+(i+1)*rowSize]
		ep := Endpoint{Protocol: "TCP", Family: family}
		if ipv6 {
			ep.State = tcpStateName(binary.LittleEndian.Uint32(r[48:52]))
			ep.LocalAddress = ipv6Addr(r[0:16], binary.BigEndian.Uint32(r[16:20]))
			ep.LocalPort = binary.BigEndian.Uint16(r[20:22])
			ep.RemoteAddress = ipv6Addr(r[24:40], binary.BigEndian.Uint32(r[40:44]))
			ep.RemotePort = binary.BigEndian.Uint16(r[44:46])
			ep.PID = binary.LittleEndian.Uint32(r[52:56])
		} else {
			ep.State = tcpStateName(binary.LittleEndian.Uint32(r[0:4]))
			ep.LocalAddress = net.IP(r[4:8]).String()
			ep.LocalPort = binary.BigEndian.Uint16(r[8:10])
			ep.RemoteAddress = net.IP(r[12:16]).String()
			ep.RemotePort = binary.BigEndian.Uint16(r[16:18])
			ep.PID = binary.LittleEndian.Uint32(r[20:24])
		}
		if ep.State == "LISTENING" {
			ep.RemoteAddress = ""
			ep.RemotePort = 0
		}
		out = append(out, ep)
	}
	return out, nil
}

// parseUDPTable decodes GetExtendedUdpTable with UDP_TABLE_OWNER_PID.
func parseUDPTable(data []byte, ipv6 bool) ([]Endpoint, error) {
	if len(data) < 4 {
		return nil, errors.New("UDP table is shorter than its count header")
	}
	count := int(binary.LittleEndian.Uint32(data[:4]))
	rowSize := 12
	family := "IPv4"
	if ipv6 {
		rowSize = 28
		family = "IPv6"
	}
	if count < 0 || count > 100000 {
		return nil, fmt.Errorf("implausible UDP table count: %d", count)
	}
	if len(data) < 4+count*rowSize {
		return nil, fmt.Errorf("UDP table is truncated: %d rows need %d bytes, have %d", count, 4+count*rowSize, len(data))
	}
	out := make([]Endpoint, 0, count)
	for i := 0; i < count; i++ {
		r := data[4+i*rowSize : 4+(i+1)*rowSize]
		ep := Endpoint{Protocol: "UDP", Family: family, State: "UDP"}
		if ipv6 {
			ep.LocalAddress = ipv6Addr(r[0:16], binary.BigEndian.Uint32(r[16:20]))
			ep.LocalPort = binary.BigEndian.Uint16(r[20:22])
			ep.PID = binary.LittleEndian.Uint32(r[24:28])
		} else {
			ep.LocalAddress = net.IP(r[0:4]).String()
			ep.LocalPort = binary.BigEndian.Uint16(r[4:6])
			ep.PID = binary.LittleEndian.Uint32(r[8:12])
		}
		out = append(out, ep)
	}
	return out, nil
}

func ipv6Addr(raw []byte, scope uint32) string {
	ip := net.IP(raw).String()
	if scope != 0 {
		ip += "%" + strconv.FormatUint(uint64(scope), 10)
	}
	return ip
}

func tcpStateName(v uint32) string {
	// Windows MIB_TCP_STATE (iprtrmib.h). This is NOT the Linux/IPv4
	// /proc/net/tcp numbering: 1=CLOSED, 2=LISTEN, 3=SYN_SENT, 4=SYN_RCVD,
	// 5=ESTABLISHED, 6=FIN_WAIT1, 7=FIN_WAIT2, 8=CLOSE_WAIT, 9=CLOSING,
	// 10=LAST_ACK, 11=TIME_WAIT, 12=DELETE_TCB.
	switch v {
	case 1:
		return "CLOSED"
	case 2:
		return "LISTENING"
	case 3:
		return "SYN_SENT"
	case 4:
		return "SYN_RCVD"
	case 5:
		return "ESTABLISHED"
	case 6:
		return "FIN_WAIT1"
	case 7:
		return "FIN_WAIT2"
	case 8:
		return "CLOSE_WAIT"
	case 9:
		return "CLOSING"
	case 10:
		return "LAST_ACK"
	case 11:
		return "TIME_WAIT"
	case 12:
		return "DELETE_TCB"
	default:
		return fmt.Sprintf("STATE_%d", v)
	}
}
