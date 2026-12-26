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
	e.clearPeers()
	e.uplink = netip.AddrPort{}
	e.local = nil
	e.prefix = netip.Prefix{}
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
		e.uplink = peer
		e.addPeer(peer)
	}

	ip, ipNet, err := net.ParseCIDR(e.opts.Address)
	if err != nil {
		e.cancel()
		e.cancel, e.ctx, e.group, e.done, e.ready = nil, nil, nil, nil, nil
		return ErrInvalidAddress
	}
	e.local = ip
	if prefix, err := netip.ParsePrefix(e.opts.Address); err == nil {
		e.prefix = prefix
	} else if ipNet != nil {
		ones, _ := ipNet.Mask.Size()
		if addr, ok := netip.AddrFromSlice(ip.To16()); ok {
			e.prefix = netip.PrefixFrom(addr.Unmap(), ones)
		}
	}

	dev, err := tun.Open(e.opts.Interface, e.opts.MTU)
	if err != nil {
		e.cancel()
		e.cancel, e.ctx, e.group, e.done, e.ready = nil, nil, nil, nil, nil
		e.clearPeers()
		e.uplink = netip.AddrPort{}
		e.local = nil
		e.prefix = netip.Prefix{}
		return fmt.Errorf("%w: %w", ErrTUNOpen, err)
	}

	if err := dev.Configurate(e.opts.Address); err != nil {
		closeErr := dev.Close()
		e.cancel()
		e.cancel, e.ctx, e.group, e.done, e.ready = nil, nil, nil, nil, nil
		e.clearPeers()
		e.uplink = netip.AddrPort{}
		e.local = nil
		e.prefix = netip.Prefix{}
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
	for _, peer := range e.peerList() {
		if _, err := conn.WriteToUDPAddrPort([]byte{frameKeepalive}, peer); err != nil {
			e.noteWriteError(ctx, SourceUDP, "keepalive", err, peer)
		}
	}
}

func (e *Engine) sendPacket(ctx context.Context, conn *net.UDPConn, peer netip.AddrPort, pkt []byte, buf []byte) bool {
	if !peer.IsValid() || len(pkt) == 0 {
		return false
	}
	if len(buf) < 1+len(pkt) {
		buf = make([]byte, 1+len(pkt))
	}
	buf[0] = frameData
	copy(buf[1:], pkt)
	if _, err := conn.WriteToUDPAddrPort(buf[:1+len(pkt)], peer); err != nil {
		e.noteWriteError(ctx, SourceUDP, "write", err, peer)
		return false
	}
	e.packetsOut.Add(1)
	return true
}

func (e *Engine) writeTUN(ctx context.Context, dev *tun.Device, pkt []byte, out []byte, from netip.AddrPort) {
	if dev == nil {
		return
	}
	copy(out[tunReadOffset:], pkt)
	if _, err := dev.Write([][]byte{out[:tunReadOffset+len(pkt)]}, tunReadOffset); err != nil {
		e.noteWriteError(ctx, SourceTUN, "write", err, from)
		return
	}
	e.packetsIn.Add(1)
}

func (e *Engine) forwardPacket(ctx context.Context, conn *net.UDPConn, pkt []byte, from netip.AddrPort) {
	dstIP, ok := ipDst(pkt)
	if !ok {
		return
	}
	dst, _ := netip.AddrFromSlice(dstIP)
	dst = dst.Unmap()

	if lanBroadcast(dstIP, e.prefix) {
		for _, peer := range e.peerList() {
			if peer == from {
				continue
			}
			e.sendPacket(ctx, conn, peer, pkt, nil)
		}
		return
	}

	peer := e.peerByVIP(dst)
	if !peer.IsValid() || peer == from {
		e.drop(SourceUDP, "unknown destination", from)
		return
	}
	e.sendPacket(ctx, conn, peer, pkt, nil)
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

			if e.hub() {
				if lanBroadcast(dst, e.prefix) {
					peers := e.peerList()
					if len(peers) == 0 {
						e.drops.Add(1)
						continue
					}
					for _, peer := range peers {
						e.sendPacket(ctx, conn, peer, pkt, send)
					}
					continue
				}
				vip, _ := netip.AddrFromSlice(dst)
				peer := e.peerByVIP(vip.Unmap())
				if !peer.IsValid() {
					e.drops.Add(1)
					continue
				}
				e.sendPacket(ctx, conn, peer, pkt, send)
				continue
			}

			if !e.uplink.IsValid() {
				e.drops.Add(1)
				continue
			}
			e.sendPacket(ctx, conn, e.uplink, pkt, send)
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
			e.touchPeer(addr, netip.Addr{})
		case frameData:
			pkt := buf[1:n]
			if len(pkt) == 0 || len(pkt) > mtu {
				e.drop(SourceUDP, "invalid packet", addr)
				continue
			}
			srcIP, dstIP, ok := ipSrcDst(pkt)
			if !ok {
				e.drop(SourceUDP, "invalid packet", addr)
				continue
			}
			src, _ := netip.AddrFromSlice(srcIP)
			if !e.touchPeer(addr, src.Unmap()) {
				continue
			}

			local := e.local != nil && dstIP.Equal(e.local)
			bcast := lanBroadcast(dstIP, e.prefix)
			if local || bcast || !e.hub() {
				e.writeTUN(ctx, dev, pkt, out, addr)
			}
			if e.hub() && (bcast || !local) {
				e.forwardPacket(ctx, conn, pkt, addr)
			}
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
