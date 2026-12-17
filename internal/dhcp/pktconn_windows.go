//go:build windows

package dhcp

import (
	"fmt"
	"net"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Windows WSACMSGHDR + IP_PKTINFO (ws2ipdef.h).
// golang.org/x/net/ipv4 ControlMessage is still unimplemented on Windows.
const ipPktinfo = 19 // IP_PKTINFO

type wsaCmsghdr struct {
	Len   uintptr
	Level int32
	Type  int32
}

type inPktinfo struct {
	Addr    [4]byte
	IfIndex uint32
}

func enableNativePktinfo(udp *net.UDPConn) (bool, error) {
	raw, err := udp.SyscallConn()
	if err != nil {
		return false, err
	}
	var sockErr error
	if err := raw.Control(func(fd uintptr) {
		sockErr = windows.SetsockoptInt(windows.Handle(fd), windows.IPPROTO_IP, ipPktinfo, 1)
	}); err != nil {
		return false, err
	}
	if sockErr != nil {
		return false, fmt.Errorf("Setsockopt IP_PKTINFO: %w", sockErr)
	}
	return true, nil
}

func readFromWithPktinfo(udp *net.UDPConn, b []byte) (n, ifIndex int, src net.Addr, err error) {
	oob := make([]byte, 128)
	n, oobn, _, addr, err := udp.ReadMsgUDP(b, oob)
	if err != nil {
		return 0, 0, nil, err
	}
	return n, parseInPktinfo(oob[:oobn]), addr, nil
}

func writeToWithPktinfo(udp *net.UDPConn, b []byte, addr net.Addr, ifIndex int) (int, error) {
	ua, ok := addr.(*net.UDPAddr)
	if !ok || ua == nil {
		return udp.WriteTo(b, addr)
	}
	// Windows requires a concrete source address with IfIndex.
	srcIP := net.IPv4zero.To4()
	if la, ok := udp.LocalAddr().(*net.UDPAddr); ok && la != nil {
		if v4 := la.IP.To4(); v4 != nil && !v4.Equal(net.IPv4zero) {
			srcIP = v4
		}
	}
	oob := marshalInPktinfo(srcIP, ifIndex)
	n, _, err := udp.WriteMsgUDP(b, oob, ua)
	return n, err
}

func parseInPktinfo(oob []byte) int {
	hdrSize := int(unsafe.Sizeof(wsaCmsghdr{}))
	align := int(unsafe.Sizeof(uintptr(0)))
	for len(oob) >= hdrSize {
		hdr := (*wsaCmsghdr)(unsafe.Pointer(&oob[0]))
		msgLen := int(hdr.Len)
		if msgLen < hdrSize || msgLen > len(oob) {
			break
		}
		if hdr.Level == int32(windows.IPPROTO_IP) && hdr.Type == ipPktinfo {
			data := oob[hdrSize:msgLen]
			if len(data) >= int(unsafe.Sizeof(inPktinfo{})) {
				pi := (*inPktinfo)(unsafe.Pointer(&data[0]))
				return int(pi.IfIndex)
			}
		}
		next := (msgLen + align - 1) & ^(align - 1)
		if next <= 0 || next > len(oob) {
			break
		}
		oob = oob[next:]
	}
	return 0
}

func marshalInPktinfo(src net.IP, ifIndex int) []byte {
	hdrSize := int(unsafe.Sizeof(wsaCmsghdr{}))
	dataSize := int(unsafe.Sizeof(inPktinfo{}))
	total := hdrSize + dataSize
	oob := make([]byte, total)

	hdr := (*wsaCmsghdr)(unsafe.Pointer(&oob[0]))
	hdr.Len = uintptr(total)
	hdr.Level = int32(windows.IPPROTO_IP)
	hdr.Type = ipPktinfo

	v4 := src.To4()
	if v4 == nil {
		v4 = net.IPv4zero
	}
	pi := (*inPktinfo)(unsafe.Pointer(&oob[hdrSize]))
	copy(pi.Addr[:], v4)
	pi.IfIndex = uint32(ifIndex)
	return oob
}
