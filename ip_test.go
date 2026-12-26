package lanbridge

import (
	"net"
	"net/netip"
	"testing"
)

func TestIPDstIPv4(t *testing.T) {
	pkt := ipv4Packet(net.IPv4(10, 77, 0, 1), net.IPv4(10, 77, 0, 2))
	dst, ok := ipDst(pkt)
	if !ok {
		t.Fatal("expected ipv4 packet")
	}
	if !dst.Equal(net.IPv4(10, 77, 0, 2)) {
		t.Fatalf("dst = %v", dst)
	}
}

func TestIPDstIPv4Options(t *testing.T) {
	pkt := ipv4Packet(net.IPv4(10, 77, 0, 1), net.IPv4(10, 77, 0, 9))
	pkt = append(pkt[:20], append([]byte{0, 0, 0, 0}, pkt[20:]...)...)
	pkt[0] = 0x46
	pkt[2], pkt[3] = 0, byte(len(pkt))

	dst, ok := ipDst(pkt)
	if !ok {
		t.Fatal("expected ipv4 packet with options")
	}
	if !dst.Equal(net.IPv4(10, 77, 0, 9)) {
		t.Fatalf("dst = %v", dst)
	}
}

func TestIPDstIPv6(t *testing.T) {
	src := net.ParseIP("fd77::1")
	want := net.ParseIP("fd77::2")
	pkt := ipv6Packet(src, want)

	dst, ok := ipDst(pkt)
	if !ok {
		t.Fatal("expected ipv6 packet")
	}
	if !dst.Equal(want) {
		t.Fatalf("dst = %v", dst)
	}
}

func TestLANBroadcast(t *testing.T) {
	prefix := netip.MustParsePrefix("10.77.0.0/16")
	if !lanBroadcast(net.IPv4bcast, prefix) {
		t.Fatal("expected limited broadcast")
	}
	if !lanBroadcast(net.IPv4(10, 77, 255, 255), prefix) {
		t.Fatal("expected directed broadcast")
	}
	if !lanBroadcast(net.IPv4(239, 1, 2, 3), prefix) {
		t.Fatal("expected multicast")
	}
	if lanBroadcast(net.IPv4(10, 77, 0, 2), prefix) {
		t.Fatal("unicast treated as broadcast")
	}
}

func TestIPDstRejectsBadPackets(t *testing.T) {
	cases := [][]byte{
		nil,
		{},
		{0x45},
		make([]byte, 19),
		append([]byte{0x60}, make([]byte, 38)...),
		{0x00, 0x00, 0x00, 0x14},
	}

	short4 := ipv4Packet(net.IPv4(10, 0, 0, 1), net.IPv4(10, 0, 0, 2))
	short4[2], short4[3] = 0, 40
	cases = append(cases, short4)

	badIHL := ipv4Packet(net.IPv4(10, 0, 0, 1), net.IPv4(10, 0, 0, 2))
	badIHL[0] = 0x44
	cases = append(cases, badIHL)

	short6 := ipv6Packet(net.ParseIP("fd77::1"), net.ParseIP("fd77::2"))
	short6[4], short6[5] = 0, 8
	short6 = short6[:40]
	cases = append(cases, short6)

	for i, pkt := range cases {
		if dst, ok := ipDst(pkt); ok {
			t.Fatalf("case %d: got dst %v", i, dst)
		}
	}
}

func ipv4Packet(src, dst net.IP) []byte {
	pkt := make([]byte, 20)
	pkt[0] = 0x45
	pkt[2], pkt[3] = 0, 20
	copy(pkt[12:16], src.To4())
	copy(pkt[16:20], dst.To4())
	return pkt
}

func ipv6Packet(src, dst net.IP) []byte {
	pkt := make([]byte, 40)
	pkt[0] = 0x60
	copy(pkt[8:24], src.To16())
	copy(pkt[24:40], dst.To16())
	return pkt
}
