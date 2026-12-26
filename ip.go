package lanbridge

import (
	"encoding/binary"
	"net"
)

func ipDst(pkt []byte) (net.IP, bool) {
	if len(pkt) < 1 {
		return nil, false
	}

	switch pkt[0] >> 4 {
	case 4:
		return ipv4Dst(pkt)
	case 6:
		return ipv6Dst(pkt)
	default:
		return nil, false
	}
}

func ipv4Dst(pkt []byte) (net.IP, bool) {
	if len(pkt) < 20 {
		return nil, false
	}

	ihl := int(pkt[0]&0x0f) * 4
	if ihl < 20 || len(pkt) < ihl {
		return nil, false
	}

	total := int(binary.BigEndian.Uint16(pkt[2:4]))
	if total < ihl || total > len(pkt) {
		return nil, false
	}

	return net.IP(pkt[16:20]), true
}

func ipv6Dst(pkt []byte) (net.IP, bool) {
	if len(pkt) < 40 {
		return nil, false
	}

	total := 40 + int(binary.BigEndian.Uint16(pkt[4:6]))
	if total > len(pkt) {
		return nil, false
	}

	return net.IP(pkt[24:40]), true
}
