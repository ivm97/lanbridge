package lanbridge

import (
	"encoding/binary"
	"net"
	"net/netip"
)

func ipDst(pkt []byte) (net.IP, bool) {
	_, dst, ok := ipSrcDst(pkt)
	return dst, ok
}

func ipSrcDst(pkt []byte) (net.IP, net.IP, bool) {
	if len(pkt) < 1 {
		return nil, nil, false
	}

	switch pkt[0] >> 4 {
	case 4:
		return ipv4SrcDst(pkt)
	case 6:
		return ipv6SrcDst(pkt)
	default:
		return nil, nil, false
	}
}

func ipv4SrcDst(pkt []byte) (net.IP, net.IP, bool) {
	dst, ok := ipv4Dst(pkt)
	if !ok {
		return nil, nil, false
	}
	return net.IP(pkt[12:16]), dst, true
}

func ipv6SrcDst(pkt []byte) (net.IP, net.IP, bool) {
	dst, ok := ipv6Dst(pkt)
	if !ok {
		return nil, nil, false
	}
	return net.IP(pkt[8:24]), dst, true
}

func lanBroadcast(dst net.IP, prefix netip.Prefix) bool {
	if dst == nil {
		return false
	}
	if ip4 := dst.To4(); ip4 != nil {
		if ip4.Equal(net.IPv4bcast) || (ip4[0] >= 224 && ip4[0] <= 239) {
			return true
		}
		if prefix.IsValid() && prefix.Addr().Is4() {
			return directedBroadcast4(ip4, prefix)
		}
		return false
	}
	return dst.IsMulticast()
}

func directedBroadcast4(dst net.IP, prefix netip.Prefix) bool {
	addr := prefix.Masked().Addr().As4()
	bits := prefix.Bits()
	if bits < 0 || bits > 32 {
		return false
	}
	var mask [4]byte
	for i := 0; i < 4; i++ {
		remain := bits - i*8
		switch {
		case remain >= 8:
			mask[i] = 0xff
		case remain <= 0:
			mask[i] = 0
		default:
			mask[i] = byte(0xff << (8 - remain))
		}
	}
	for i := 0; i < 4; i++ {
		if dst[i] != addr[i]|^mask[i] {
			return false
		}
	}
	return true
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
