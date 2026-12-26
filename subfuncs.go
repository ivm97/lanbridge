package lanbridge

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"sync"
	"time"

	"github.com/ivm97/lanbridge/internal/tun"
	"golang.org/x/sync/errgroup"
)

const maxUDPDatagram = 65535

func (e *Engine) shutdown(fromStop bool) error {
	e.mu.Lock()
	if !e.started {
		e.mu.Unlock()
		if fromStop {
			return ErrNotStarted
		}
		return nil
	}

	err := e.close()
	e.mu.Unlock()
	e.emit(LevelInfo, SourceEngine, "stopped", err, netip.AddrPort{})
	return err
}

// supervise waits for runtime cancel and shuts the engine down.
func (e *Engine) supervise(ctx context.Context) {
	if ctx == nil {
		return
	}
	<-ctx.Done()
	_ = e.shutdown(false)
}

func (e *Engine) close() error {
	if e.cancel != nil {
		e.cancel()
	}

	e.started = false
	e.cancel = nil
	e.setPeer(netip.AddrPort{})
	e.local = nil
	e.iface = ""

	var closeErr error
	if e.dev != nil {
		closeErr = e.dev.Close()
		e.dev = nil
	}
	if e.conn != nil {
		if err := e.conn.Close(); err != nil && closeErr == nil {
			closeErr = err
		}
		e.conn = nil
	}

	if e.group != nil {
		if err := e.group.Wait(); err != nil && closeErr == nil && !isClosedErr(err) {
			closeErr = err
		}
		e.group = nil
	}
	e.ctx = nil

	if e.done != nil {
		close(e.done)
		e.done = nil
	}
	e.ready = nil

	return closeErr
}

func (e *Engine) open(ctx context.Context) error {
	runCtx, cancel := context.WithCancel(ctx)
	group, groupCtx := errgroup.WithContext(runCtx)
	e.ctx = groupCtx
	e.cancel = cancel
	e.group = group
	e.done = make(chan struct{})
	e.ready = make(chan struct{})
	e.readyOnce = sync.Once{}

	if e.opts.Peer != "" {
		peer, err := resolvePeer(e.opts.Peer)
		if err != nil {
			e.cancel()
			e.cancel, e.ctx, e.group, e.done, e.ready = nil, nil, nil, nil, nil
			return fmt.Errorf("%w: %w", ErrPeerResolve, err)
		}
		e.setPeer(peer)
	}

	ip, _, err := net.ParseCIDR(e.opts.Address)
	if err != nil {
		e.cancel()
		e.cancel, e.ctx, e.group, e.done, e.ready = nil, nil, nil, nil, nil
		return ErrInvalidAddress
	}
	e.local = ip

	dev, err := tun.Open(e.opts.Interface, e.opts.MTU)
	if err != nil {
		e.cancel()
		e.cancel, e.ctx, e.group, e.done, e.ready = nil, nil, nil, nil, nil
		e.setPeer(netip.AddrPort{})
		e.local = nil
		return fmt.Errorf("%w: %w", ErrTUNOpen, err)
	}

	if err := dev.Configurate(e.opts.Address); err != nil {
		closeErr := dev.Close()
		e.cancel()
		e.cancel, e.ctx, e.group, e.done, e.ready = nil, nil, nil, nil, nil
		e.setPeer(netip.AddrPort{})
		e.local = nil
		if closeErr != nil {
			err = errors.Join(err, closeErr)
		}
		return fmt.Errorf("%w: %w", ErrTUNConfig, err)
	}

	e.dev = dev

	name, err := dev.Name()
	if err != nil {
		if closeErr := e.close(); closeErr != nil {
			err = errors.Join(err, closeErr)
		}
		return fmt.Errorf("%w: %w", ErrTUNConfig, err)
	}
	e.iface = name

	conn, err := net.ListenUDP("udp", &net.UDPAddr{Port: e.opts.ListenPort})
	if err != nil {
		if closeErr := e.close(); closeErr != nil {
			err = errors.Join(err, closeErr)
		}
		return fmt.Errorf("%w: %w", ErrUDPListen, err)
	}
	e.conn = conn

	group.Go(func() error {
		return e.readTUN(groupCtx, dev, conn, e.local, e.opts.MTU)
	})
	group.Go(func() error {
		return e.readUDP(groupCtx, dev, conn, e.opts.MTU)
	})
	group.Go(func() error {
		return e.keepAlive(groupCtx, conn)
	})

	return nil
}

func resolvePeer(peer string) (netip.AddrPort, error) {
	addr, err := net.ResolveUDPAddr("udp", peer)
	if err != nil {
		return netip.AddrPort{}, err
	}
	return addr.AddrPort(), nil
}

func (e *Engine) peerAddr() netip.AddrPort {
	peer, _ := e.peerState()
	return peer
}

func (e *Engine) peerState() (netip.AddrPort, time.Time) {
	e.peerMu.Lock()
	defer e.peerMu.Unlock()
	return e.peer, e.lastSeen
}

func (e *Engine) setPeer(addr netip.AddrPort) {
	e.peerMu.Lock()
	e.peer = addr
	if !addr.IsValid() {
		e.lastSeen = time.Time{}
		e.peerLive = false
	}
	e.peerMu.Unlock()
}

func (e *Engine) touchPeer(addr netip.AddrPort) {
	if !addr.IsValid() {
		return
	}

	e.peerMu.Lock()
	prev := e.peer
	wasLive := e.peerLive
	e.peer = addr
	e.lastSeen = time.Now()
	e.peerLive = true
	e.peerMu.Unlock()

	if !prev.IsValid() || prev != addr {
		e.emit(LevelInfo, SourcePeer, "ready", nil, addr)
		return
	}
	if !wasLive {
		e.emit(LevelInfo, SourcePeer, "alive", nil, addr)
	}
}

// notePeerTimeout reports a silent peer on the bus. The engine keeps running.
func (e *Engine) notePeerTimeout() {
	e.peerMu.Lock()
	if !e.peerLive || e.lastSeen.IsZero() || time.Since(e.lastSeen) <= peerTimeout {
		e.peerMu.Unlock()
		return
	}
	peer := e.peer
	e.peerLive = false
	e.peerMu.Unlock()

	e.emit(LevelWarn, SourcePeer, "timeout", ErrPeerTimeout, peer)
}

func (e *Engine) keepAlive(ctx context.Context, conn *net.UDPConn) error {
	if conn == nil || ctx == nil {
		return nil
	}
	if !e.waitReady(ctx) {
		return nil
	}

	e.sendKeepalive(ctx, conn)

	t := time.NewTicker(keepaliveEvery)
	defer t.Stop()

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-t.C:
			e.sendKeepalive(ctx, conn)
			e.notePeerTimeout()
		}
	}
}

func (e *Engine) sendKeepalive(ctx context.Context, conn *net.UDPConn) {
	peer := e.peerAddr()
	if !peer.IsValid() {
		return
	}
	if _, err := conn.WriteToUDPAddrPort([]byte{frameKeepalive}, peer); err != nil {
		e.noteWriteError(ctx, SourceUDP, "keepalive", err, peer)
	}
}

func (e *Engine) noteWriteError(ctx context.Context, source, msg string, err error, peer netip.AddrPort) {
	if err == nil || (ctx != nil && ctx.Err() != nil) {
		return
	}
	e.writeErrors.Add(1)
	e.emit(LevelError, source, msg, fmt.Errorf("%w: %w", writeSentinel(source), err), peer)
}

func writeSentinel(source string) error {
	if source == SourceTUN {
		return ErrTUNWrite
	}
	return ErrUDPWrite
}

func (e *Engine) readTUN(ctx context.Context, dev *tun.Device, conn *net.UDPConn, local net.IP, mtu int) error {
	if dev == nil || conn == nil {
		return nil
	}
	if ctx != nil && !e.waitReady(ctx) {
		return nil
	}

	rb := newTUNReadBuf(dev.BatchSize(), mtu)
	send := make([]byte, 1+mtu)

	for {
		n, err := dev.Read(rb.bufs, rb.sizes, rb.offset)
		if err != nil {
			if ctx.Err() != nil || isClosedErr(err) {
				return nil
			}
			err = fmt.Errorf("%w: %w", ErrTUNRead, err)
			e.emit(LevelFatal, SourceTUN, "read", err, netip.AddrPort{})
			return err
		}

		for i := 0; i < n; i++ {
			pkt := rb.packet(i)
			if pkt == nil {
				continue
			}

			dst, ok := ipDst(pkt)
			if !ok {
				e.drop(SourceTUN, "invalid packet", netip.AddrPort{})
				continue
			}
			if local != nil && dst.Equal(local) {
				continue
			}
			if len(pkt) > mtu {
				e.drop(SourceTUN, "oversize packet", netip.AddrPort{})
				continue
			}

			peer := e.peerAddr()
			if !peer.IsValid() {
				e.drops.Add(1)
				continue
			}

			send[0] = frameData
			copied := copy(send[1:], pkt)
			if _, err := conn.WriteToUDPAddrPort(send[:1+copied], peer); err != nil {
				e.noteWriteError(ctx, SourceUDP, "write", err, peer)
				continue
			}
			e.packetsOut.Add(1)
		}
	}
}

func (e *Engine) readUDP(ctx context.Context, dev *tun.Device, conn *net.UDPConn, mtu int) error {
	if conn == nil {
		return nil
	}
	if ctx != nil && !e.waitReady(ctx) {
		return nil
	}

	buf := make([]byte, maxUDPDatagram)
	out := make([]byte, tunReadOffset+mtu)

	for {
		n, addr, err := conn.ReadFromUDPAddrPort(buf)
		if err != nil {
			if ctx == nil || ctx.Err() != nil || isClosedErr(err) {
				return nil
			}
			err = fmt.Errorf("%w: %w", ErrUDPRead, err)
			e.emit(LevelFatal, SourceUDP, "read", err, netip.AddrPort{})
			return err
		}
		if n <= 0 || n > len(buf) {
			e.drop(SourceUDP, "invalid datagram", addr)
			continue
		}

		switch buf[0] {
		case frameKeepalive:
			if n != 1 {
				e.drop(SourceUDP, "invalid keepalive", addr)
				continue
			}
			e.touchPeer(addr)
		case frameData:
			pkt := buf[1:n]
			if len(pkt) == 0 || len(pkt) > mtu {
				e.drop(SourceUDP, "invalid packet", addr)
				continue
			}
			if _, ok := ipDst(pkt); !ok {
				e.drop(SourceUDP, "invalid packet", addr)
				continue
			}
			e.touchPeer(addr)
			if dev == nil {
				continue
			}
			copy(out[tunReadOffset:], pkt)
			if _, err := dev.Write([][]byte{out[:tunReadOffset+len(pkt)]}, tunReadOffset); err != nil {
				e.noteWriteError(ctx, SourceTUN, "write", err, addr)
				continue
			}
			e.packetsIn.Add(1)
		default:
			e.drop(SourceUDP, "unknown frame", addr)
		}
	}
}

func isClosedErr(err error) bool {
	return errors.Is(err, net.ErrClosed) ||
		errors.Is(err, os.ErrClosed) ||
		errors.Is(err, context.Canceled)
}
