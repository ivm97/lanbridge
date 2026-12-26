package lanbridge

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"
)

func testOptions(t *testing.T) Options {
	t.Helper()
	return NewOptions(
		WithDataDir(t.TempDir()),
		WithAddress("10.77.0.1/16"),
		WithPeer("127.0.0.1:9"),
	)
}

func hostOptions(t *testing.T) Options {
	t.Helper()
	return NewOptions(
		WithDataDir(t.TempDir()),
		WithAddress("10.77.0.1/16"),
	)
}

func startOrSkip(t *testing.T, eng *Engine, ctx context.Context) {
	t.Helper()
	err := eng.Start(ctx)
	if err == nil {
		return
	}
	if errors.Is(err, ErrTUNOpen) || errors.Is(err, ErrTUNConfig) {
		t.Skip("TUN requires privileges")
	}
	t.Fatal(err)
}

func TestStartRejectsMissingDataDir(t *testing.T) {
	eng := New(Options{Address: "10.77.0.1/16", Peer: "127.0.0.1:9"})
	err := eng.Start(context.Background())
	if !errors.Is(err, ErrMissingDataDir) {
		t.Fatalf("got %v, want %v", err, ErrMissingDataDir)
	}
}

func TestStartAllowsMissingPeer(t *testing.T) {
	eng := New(NewOptions(
		WithDataDir(t.TempDir()),
		WithAddress("10.77.0.1/16"),
	))
	startOrSkip(t, eng, context.Background())
	if err := eng.Stop(); err != nil {
		t.Fatal(err)
	}
}

func TestStartRejectsInvalidPeer(t *testing.T) {
	eng := New(Options{
		DataDir: t.TempDir(),
		Address: "10.77.0.1/16",
		Peer:    "not-a-peer",
	})
	err := eng.Start(context.Background())
	if !errors.Is(err, ErrInvalidPeer) {
		t.Fatalf("got %v, want %v", err, ErrInvalidPeer)
	}
}

func TestStartRejectsInvalidAddress(t *testing.T) {
	eng := New(Options{
		DataDir: t.TempDir(),
		Address: "not-a-cidr",
		Peer:    "127.0.0.1:9",
	})
	err := eng.Start(context.Background())
	if !errors.Is(err, ErrInvalidAddress) {
		t.Fatalf("got %v, want %v", err, ErrInvalidAddress)
	}
}

func TestStartStop(t *testing.T) {
	eng := New(testOptions(t))
	startOrSkip(t, eng, context.Background())
	if err := eng.Stop(); err != nil {
		t.Fatal(err)
	}
}

func TestStartAlreadyStarted(t *testing.T) {
	eng := New(testOptions(t))
	startOrSkip(t, eng, context.Background())
	t.Cleanup(func() { _ = eng.Stop() })

	err := eng.Start(context.Background())
	if !errors.Is(err, ErrAlreadyStarted) {
		t.Fatalf("got %v, want %v", err, ErrAlreadyStarted)
	}
}

func TestStopNotStarted(t *testing.T) {
	eng := New(testOptions(t))
	err := eng.Stop()
	if !errors.Is(err, ErrNotStarted) {
		t.Fatalf("got %v, want %v", err, ErrNotStarted)
	}
}

func TestStartAfterStop(t *testing.T) {
	eng := New(testOptions(t))
	startOrSkip(t, eng, context.Background())
	if err := eng.Stop(); err != nil {
		t.Fatal(err)
	}
	startOrSkip(t, eng, context.Background())
	if err := eng.Stop(); err != nil {
		t.Fatal(err)
	}
}

func TestStartRejectsBusyUDPPort(t *testing.T) {
	hold, err := net.ListenUDP("udp", &net.UDPAddr{Port: 0})
	if err != nil {
		t.Fatal(err)
	}
	defer hold.Close()

	port := hold.LocalAddr().(*net.UDPAddr).Port
	eng := New(NewOptions(
		WithDataDir(t.TempDir()),
		WithAddress("10.77.0.1/16"),
		WithListenPort(port),
		WithPeer("127.0.0.1:9"),
	))

	err = eng.Start(context.Background())
	if errors.Is(err, ErrTUNOpen) || errors.Is(err, ErrTUNConfig) {
		t.Skip("TUN requires privileges")
	}
	if !errors.Is(err, ErrUDPListen) {
		t.Fatalf("got %v, want %v", err, ErrUDPListen)
	}
}

func TestStartStopReleasesUDPPort(t *testing.T) {
	hold, err := net.ListenUDP("udp", &net.UDPAddr{Port: 0})
	if err != nil {
		t.Fatal(err)
	}
	port := hold.LocalAddr().(*net.UDPAddr).Port
	if err := hold.Close(); err != nil {
		t.Fatal(err)
	}

	opts := NewOptions(
		WithDataDir(t.TempDir()),
		WithAddress("10.77.0.1/16"),
		WithListenPort(port),
		WithPeer("127.0.0.1:9"),
	)

	eng := New(opts)
	startOrSkip(t, eng, context.Background())
	if err := eng.Stop(); err != nil {
		t.Fatal(err)
	}

	eng = New(opts)
	startOrSkip(t, eng, context.Background())
	if err := eng.Stop(); err != nil {
		t.Fatal(err)
	}
}

func TestReadUDPStopsOnClose(t *testing.T) {
	conn, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatal(err)
	}

	eng := New(testOptions(t))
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

	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}

	done := make(chan struct{})
	go func() {
		<-doneRead
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("readUDP did not stop after close")
	}
}

func TestReadUDPNilConn(t *testing.T) {
	eng := New(testOptions(t))
	_ = eng.readUDP(context.Background(), nil, nil, 1380)
}

func TestReadUDPLearnsPeer(t *testing.T) {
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

	client, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		_ = conn.Close()
		t.Fatal(err)
	}
	defer client.Close()

	pkt := append([]byte{frameData}, ipv4Packet(net.IPv4(10, 77, 0, 2), net.IPv4(10, 77, 0, 1))...)
	if _, err := client.WriteToUDP(pkt, conn.LocalAddr().(*net.UDPAddr)); err != nil {
		_ = conn.Close()
		t.Fatal(err)
	}

	want := client.LocalAddr().(*net.UDPAddr).AddrPort()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if eng.hasPeer(want) {
			_ = conn.Close()
			<-doneRead
			return
		}
		time.Sleep(10 * time.Millisecond)
	}

	_ = conn.Close()
	<-doneRead
	t.Fatalf("peer not learned: %v", eng.peerSnapshots())
}

func TestReadUDPIgnoresInvalidPacketForPeer(t *testing.T) {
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

	select {
	case ev := <-events:
		if !errors.Is(ev.Err, ErrPacketDrop) {
			_ = conn.Close()
			<-doneRead
			t.Fatalf("event = %+v", ev)
		}
	case <-time.After(2 * time.Second):
		_ = conn.Close()
		<-doneRead
		t.Fatal("expected drop event")
	}

	if len(eng.peerSnapshots()) != 0 {
		_ = conn.Close()
		<-doneRead
		t.Fatalf("peer learned from invalid packet: %v", eng.peerSnapshots())
	}

	_ = conn.Close()
	<-doneRead
}

func TestStatusBeforeStart(t *testing.T) {
	eng := New(testOptions(t))
	st := eng.Status()
	if st.Started {
		t.Fatal("expected stopped status")
	}
	if st.Address != "10.77.0.1/16" {
		t.Fatalf("address = %q", st.Address)
	}
	if st.ListenPort != defaultListenPort {
		t.Fatalf("port = %d", st.ListenPort)
	}
	if st.PeerReady {
		t.Fatal("peer should not be ready")
	}
}

func TestStatusAfterStartStop(t *testing.T) {
	eng := New(testOptions(t))
	startOrSkip(t, eng, context.Background())

	st := eng.Status()
	if !st.Started {
		t.Fatal("expected started status")
	}
	if st.Interface == "" {
		t.Fatal("expected interface name")
	}
	if st.Address != "10.77.0.1/16" {
		t.Fatalf("address = %q", st.Address)
	}
	if !st.PeerReady || st.Peer == "" {
		t.Fatal("expected configured peer")
	}
	if st.PeerAlive {
		t.Fatal("peer should not be alive before traffic")
	}

	if err := eng.Stop(); err != nil {
		t.Fatal(err)
	}
	st = eng.Status()
	if st.Started {
		t.Fatal("expected stopped status")
	}
	if st.PeerReady {
		t.Fatal("peer should be cleared")
	}
}

func TestReadUDPLearnsPeerFromKeepalive(t *testing.T) {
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

	client, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		_ = conn.Close()
		t.Fatal(err)
	}
	defer client.Close()

	if _, err := client.WriteToUDP([]byte{frameKeepalive}, conn.LocalAddr().(*net.UDPAddr)); err != nil {
		_ = conn.Close()
		t.Fatal(err)
	}

	want := client.LocalAddr().(*net.UDPAddr).AddrPort()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if eng.hasPeer(want) {
			st := eng.Status()
			if !st.PeerAlive {
				_ = conn.Close()
				<-doneRead
				t.Fatal("expected alive peer")
			}
			_ = conn.Close()
			<-doneRead
			return
		}
		time.Sleep(10 * time.Millisecond)
	}

	_ = conn.Close()
	<-doneRead
	t.Fatalf("peer not learned: %v", eng.peerSnapshots())
}

func TestWaitAfterStop(t *testing.T) {
	eng := New(testOptions(t))
	startOrSkip(t, eng, context.Background())
	if err := eng.Stop(); err != nil {
		t.Fatal(err)
	}
	if err := eng.Wait(); !errors.Is(err, ErrNotStarted) {
		t.Fatalf("got %v, want %v", err, ErrNotStarted)
	}
}

func TestStartCancelStopsEngine(t *testing.T) {
	eng := New(testOptions(t))
	ctx, cancel := context.WithCancel(context.Background())
	startOrSkip(t, eng, ctx)
	t.Cleanup(func() { _ = eng.Stop() })

	cancel()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		err := eng.Start(context.Background())
		if err == nil {
			if stopErr := eng.Stop(); stopErr != nil {
				t.Fatal(stopErr)
			}
			return
		}
		if !errors.Is(err, ErrAlreadyStarted) {
			t.Fatal(err)
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("engine did not stop after context cancel")
}
