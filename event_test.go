package lanbridge

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"testing"
	"time"
)

func recvEvent(t *testing.T, ch <-chan Event) Event {
	t.Helper()
	select {
	case ev, ok := <-ch:
		if !ok {
			t.Fatal("events closed")
		}
		return ev
	case <-time.After(2 * time.Second):
		t.Fatal("timeout waiting event")
	}
	return Event{}
}

func TestSubscribeFanout(t *testing.T) {
	eng := New(testOptions(t))
	a, cancelA := eng.Subscribe()
	defer cancelA()
	b, cancelB := eng.Subscribe()
	defer cancelB()

	peer := netip.MustParseAddrPort("127.0.0.1:9")
	eng.emit(LevelInfo, SourcePeer, "ready", nil, peer)

	gotA := recvEvent(t, a)
	gotB := recvEvent(t, b)
	if gotA.Msg != "ready" || gotB.Msg != "ready" {
		t.Fatalf("events = %+v %+v", gotA, gotB)
	}
	if gotA.Peer != peer.String() {
		t.Fatalf("peer = %q", gotA.Peer)
	}
}

func TestUnsubscribeStopsDelivery(t *testing.T) {
	eng := New(testOptions(t))
	events, cancel := eng.Subscribe()
	cancel()

	eng.emit(LevelInfo, SourceEngine, "started", nil, netip.AddrPort{})

	select {
	case ev, ok := <-events:
		if ok {
			t.Fatalf("unexpected event after unsubscribe: %+v", ev)
		}
	case <-time.After(50 * time.Millisecond):
		t.Fatal("closed subscription should be readable")
	}
}

func TestSlowSubscriberDoesNotBlock(t *testing.T) {
	eng := New(testOptions(t))
	_, cancel := eng.Subscribe()
	defer cancel()

	start := time.Now()
	for i := 0; i < defaultEventBuffer+16; i++ {
		eng.emit(LevelWarn, SourceUDP, "drop", ErrPacketDrop, netip.AddrPort{})
	}
	if time.Since(start) > time.Second {
		t.Fatal("publish blocked on slow subscriber")
	}
	if eng.Status().EventDrops == 0 {
		t.Fatal("expected dropped events")
	}
}

func TestReadUDPInvalidPacketEmitsDrop(t *testing.T) {
	conn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatal(err)
	}

	eng := New(testOptions(t))
	events, cancel := eng.Subscribe()
	defer cancel()

	doneRead := make(chan struct{})
	go func() {
		_ = eng.readUDP(context.Background(), nil, conn, 1380)
		close(doneRead)
	}()

	client, err := net.DialUDP("udp", nil, conn.LocalAddr().(*net.UDPAddr))
	if err != nil {
		_ = conn.Close()
		t.Fatal(err)
	}
	if _, err := client.Write([]byte("ping")); err != nil {
		_ = client.Close()
		_ = conn.Close()
		t.Fatal(err)
	}
	_ = client.Close()

	ev := recvEvent(t, events)
	_ = conn.Close()
	<-doneRead

	if ev.Level != LevelWarn || ev.Source != SourceUDP || !errors.Is(ev.Err, ErrPacketDrop) {
		t.Fatalf("event = %+v", ev)
	}
	if eng.Status().Drops == 0 {
		t.Fatal("expected drop counter")
	}
}

func TestKeepaliveWriteErrorEmitsEvent(t *testing.T) {
	conn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatal(err)
	}

	eng := New(testOptions(t))
	events, cancel := eng.Subscribe()
	defer cancel()

	peer := netip.MustParseAddrPort("127.0.0.1:9")
	eng.addPeer(peer)
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}

	eng.sendKeepalive(context.Background(), conn)

	ev := recvEvent(t, events)
	if ev.Level != LevelError || !errors.Is(ev.Err, ErrUDPWrite) {
		t.Fatalf("event = %+v", ev)
	}
	if eng.Status().WriteErrors == 0 {
		t.Fatal("expected write error counter")
	}
}

func TestPeerTimeoutEmitsEvent(t *testing.T) {
	eng := New(testOptions(t))
	events, cancel := eng.Subscribe()
	defer cancel()

	addr := netip.MustParseAddrPort("127.0.0.1:9")
	eng.peerMu.Lock()
	eng.peers[addr] = &peer{
		endpoint: addr,
		lastSeen: time.Now().Add(-peerTimeout - time.Second),
		live:     true,
	}
	eng.peerMu.Unlock()

	eng.notePeerTimeout()

	ev := recvEvent(t, events)
	if ev.Level != LevelWarn || ev.Msg != "timeout" || !errors.Is(ev.Err, ErrPeerTimeout) {
		t.Fatalf("event = %+v", ev)
	}
	if eng.Status().PeerAlive {
		t.Fatal("peer should be timed out")
	}
}

func TestStartStopEmitsEvents(t *testing.T) {
	eng := New(testOptions(t))
	events, cancel := eng.Subscribe()
	defer cancel()

	startOrSkip(t, eng, context.Background())
	started := recvEvent(t, events)
	if started.Msg != "started" || started.Source != SourceEngine {
		t.Fatalf("event = %+v", started)
	}

	if err := eng.Stop(); err != nil {
		t.Fatal(err)
	}
	stopped := recvEvent(t, events)
	if stopped.Msg != "stopped" {
		t.Fatalf("event = %+v", stopped)
	}
}
