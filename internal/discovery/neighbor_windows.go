//go:build windows

package discovery

import (
	"encoding/binary"
	"fmt"
	"net"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	modIphlpapi      = windows.NewLazySystemDLL("iphlpapi.dll")
	procGetIpNetTable = modIphlpapi.NewProc("GetIpNetTable")
)

// mibIPNetRow matches MIB_IPNETROW from iphlpapi.h (24 bytes).
type mibIPNetRow struct {
	Index       uint32
	PhysAddrLen uint32
	PhysAddr    [8]byte
	Addr        uint32
	Type        uint32
}

func listNeighbors(ifIndex int) ([]neighborEntry, error) {
	var size uint32
	r0, _, _ := procGetIpNetTable.Call(0, uintptr(unsafe.Pointer(&size)), 0)
	// ERROR_INSUFFICIENT_BUFFER = 122
	if r0 != 0 && r0 != uintptr(windows.ERROR_INSUFFICIENT_BUFFER) && size == 0 {
		return nil, fmt.Errorf("GetIpNetTable 失败: %s", windows.Errno(r0).Error())
	}
	if size < 4 {
		size = 64 * 1024
	}
	buf := make([]byte, size)
	r0, _, _ = procGetIpNetTable.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)), 0)
	if r0 != 0 {
		return nil, fmt.Errorf("GetIpNetTable 失败: %s", windows.Errno(r0).Error())
	}
	if size < 4 {
		return nil, nil
	}
	num := binary.LittleEndian.Uint32(buf[:4])
	const rowSize = 24
	out := make([]neighborEntry, 0, num)
	offset := 4
	for i := uint32(0); i < num; i++ {
		if offset+rowSize > int(size) || offset+rowSize > len(buf) {
			break
		}
		row := (*mibIPNetRow)(unsafe.Pointer(&buf[offset]))
		offset += rowSize
		if ifIndex > 0 && int(row.Index) != ifIndex {
			continue
		}
		// MIB_IPNET_TYPE_INVALID = 2
		if row.Type == 2 {
			continue
		}
		ipBytes := make([]byte, 4)
		binary.LittleEndian.PutUint32(ipBytes, row.Addr)
		ip := net.IP(ipBytes).String()
		mac := ""
		if row.PhysAddrLen >= 6 {
			mac = net.HardwareAddr(row.PhysAddr[:6]).String()
		}
		out = append(out, neighborEntry{IP: ip, MAC: mac, Index: int(row.Index)})
	}
	return out, nil
}
