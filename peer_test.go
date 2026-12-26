package lanbridge

import (
	"context"
	"net"
	"net/netip"
	"testing"
	"time"
)

func TestHubLearnsTwoPeers(t *testing.T) {
	conn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatal(err)
	}

	eng := New(hostOptions(t))
	doneRead := make(chan struct{})
	go func() {
		_ = eng.readUDP(context.Background(), nil, conn, 1380)
		close(doneRead)
	}()

	a := mustListenUDP(t)
	b := mustListenUDP(t)
	defer a.Close()
	defer b.Close()

	sendKeepalive(t, a, conn)
	sendKeepalive(t, b, conn)

	wantA := a.LocalAddr().(*net.UDPAddr).AddrPort()
	wantB := b.LocalAddr().(*net.UDPAddr).AddrPort()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if eng.hasPeer(wantA) && eng.hasPeer(wantB) {
			_ = conn.Close()
			<-doneRead
			return
		}
		time.Sleep(10 * time.Millisecond)
	}

	_ = conn.Close()
	<-doneRead
	t.Fatalf("peers = %v", eng.peerSnapshots())
}

func TestHubForwardsUnicastToPeer(t *testing.T) {
	hub, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatal(err)
	}

	eng := New(hostOptions(t))
	eng.local = net.IPv4(10, 77, 0, 1)
	eng.prefix = netip.MustParsePrefix("10.77.0.0/16")

	doneRead := make(chan struct{})
	go func() {
		_ = eng.readUDP(context.Background(), nil, hub, 1380)
		close(doneRead)
	}()

	a := mustListenUDP(t)
	b := mustListenUDP(t)
	defer a.Close()
	defer b.Close()

	sendData(t, a, hub, ipv4Packet(net.IPv4(10, 77, 0, 2), net.IPv4(10, 77, 0, 1)))
	sendData(t, b, hub, ipv4Packet(net.IPv4(10, 77, 0, 3), net.IPv4(10, 77, 0, 1)))
	waitVIP(t, eng, netip.MustParseAddr("10.77.0.2"))
	waitVIP(t, eng, netip.MustParseAddr("10.77.0.3"))

	pkt := ipv4Packet(net.IPv4(10, 77, 0, 2), net.IPv4(10, 77, 0, 3))
	sendData(t, a, hub, pkt)

	_ = b.SetReadDeadline(time.Now().Add(2 * time.Second))
	buf := make([]byte, 2048)
	n, _, err := b.ReadFromUDP(buf)
	_ = hub.Close()
	<-doneRead
	if err != nil {
		t.Fatal(err)
	}
	if n < 2 || buf[0] != frameData {
		t.Fatalf("frame = %v", buf[:n])
	}
}

func TestClientRejectsUnknownPeer(t *testing.T) {
	conn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatal(err)
	}

	eng := New(testOptions(t))
	eng.uplink = netip.MustParseAddrPort("127.0.0.1:9")
	eng.addPeer(eng.uplink)

	doneRead := make(chan struct{})
	go func() {
		_ = eng.readUDP(context.Background(), nil, conn, 1380)
		close(doneRead)
	}()

	client := mustListenUDP(t)
	defer client.Close()
	sendKeepalive(t, client, conn)
	time.Sleep(50 * time.Millisecond)

	if eng.hasPeer(client.LocalAddr().(*net.UDPAddr).AddrPort()) {
		_ = conn.Close()
		<-doneRead
		t.Fatal("client learned unexpected peer")
	}

	_ = conn.Close()
	<-doneRead
}

func mustListenUDP(t *testing.T) *net.UDPConn {
	t.Helper()
	conn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatal(err)
	}
	return conn
}

func sendKeepalive(t *testing.T, from, to *net.UDPConn) {
	t.Helper()
	if _, err := from.WriteToUDP([]byte{frameKeepalive}, to.LocalAddr().(*net.UDPAddr)); err != nil {
		t.Fatal(err)
	}
}

func sendData(t *testing.T, from, to *net.UDPConn, pkt []byte) {
	t.Helper()
	frame := append([]byte{frameData}, pkt...)
	if _, err := from.WriteToUDP(frame, to.LocalAddr().(*net.UDPAddr)); err != nil {
		t.Fatal(err)
	}
}

func waitVIP(t *testing.T, eng *Engine, vip netip.Addr) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if eng.peerByVIP(vip).IsValid() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("vip %v not learned: %v", vip, eng.peerSnapshots())
}
