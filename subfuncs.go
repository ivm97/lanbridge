package lanbridge

import (
	"context"
	"fmt"
	"net"
	"net/netip"

	"github.com/ivm97/lanbridge/internal/tun"
)

const maxUDPDatagram = 65535

func (e *Engine) shutdown(fromStop bool) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	if !e.started {
		if fromStop {
			return ErrNotStarted
		}
		return nil
	}

	err := e.close()
	if err != nil {
		e.lastErr = err
	}
	return err
}

func (e *Engine) close() error {
	if e.cancel != nil {
		e.cancel()
	}

	e.started = false
	e.cancel, e.ctx = nil, nil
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

	e.wg.Wait()
	return closeErr
}

func (e *Engine) open(ctx context.Context) error {
	e.ctx, e.cancel = context.WithCancel(ctx)

	if e.opts.Peer != "" {
		peer, err := resolvePeer(e.opts.Peer)
		if err != nil {
			e.cancel()
			e.cancel, e.ctx = nil, nil
			return fmt.Errorf("%w: %w", ErrPeerResolve, err)
		}
		e.setPeer(peer)
	}

	ip, _, err := net.ParseCIDR(e.opts.Address)
	if err != nil {
		e.cancel()
		e.cancel, e.ctx = nil, nil
		return ErrInvalidAddress
	}
	e.local = ip

	dev, err := tun.Open(e.opts.Interface, e.opts.MTU)
	if err != nil {
		e.cancel()
		e.cancel, e.ctx = nil, nil
		e.setPeer(netip.AddrPort{})
		e.local = nil
		return fmt.Errorf("%w: %w", ErrTUNOpen, err)
	}

	if err := dev.Configurate(e.opts.Address); err != nil {
		_ = dev.Close()
		e.cancel()
		e.cancel, e.ctx = nil, nil
		e.setPeer(netip.AddrPort{})
		e.local = nil
		return fmt.Errorf("%w: %w", ErrTUNConfig, err)
	}

	e.dev = dev

	name, err := dev.Name()
	if err != nil {
		_ = e.close()
		return fmt.Errorf("%w: %w", ErrTUNConfig, err)
	}
	e.iface = name

	conn, err := net.ListenUDP("udp", &net.UDPAddr{Port: e.opts.ListenPort})
	if err != nil {
		_ = e.close()
		return fmt.Errorf("%w: %w", ErrUDPListen, err)
	}
	e.conn = conn
	_ = conn.SetReadBuffer(1 << 20)
	_ = conn.SetWriteBuffer(1 << 20)

	e.wg.Add(2)
	go func(dev *tun.Device, conn *net.UDPConn, local net.IP, mtu int) {
		defer e.wg.Done()
		e.readTUN(dev, conn, local, mtu)
	}(dev, conn, e.local, e.opts.MTU)
	go func(dev *tun.Device, conn *net.UDPConn, mtu int) {
		defer e.wg.Done()
		e.readUDP(dev, conn, mtu)
	}(dev, conn, e.opts.MTU)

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
	e.peerMu.Lock()
	defer e.peerMu.Unlock()
	return e.peer
}

func (e *Engine) setPeer(addr netip.AddrPort) {
	e.peerMu.Lock()
	e.peer = addr
	e.peerMu.Unlock()
}

func (e *Engine) readTUN(dev *tun.Device, conn *net.UDPConn, local net.IP, mtu int) {
	if dev == nil || conn == nil {
		return
	}

	rb := newTUNReadBuf(dev.BatchSize(), mtu)
	send := make([]byte, mtu)

	for {
		n, err := dev.Read(rb.bufs, rb.sizes, rb.offset)
		if err != nil {
			return
		}

		for i := 0; i < n; i++ {
			pkt := rb.packet(i)
			if pkt == nil {
				continue
			}

			dst, ok := ipDst(pkt)
			if !ok {
				continue
			}
			if local != nil && dst.Equal(local) {
				continue
			}
			if len(pkt) > len(send) {
				continue
			}

			peer := e.peerAddr()
			if !peer.IsValid() {
				continue
			}

			copied := copy(send, pkt)
			_, _ = conn.WriteToUDPAddrPort(send[:copied], peer)
		}
	}
}

func (e *Engine) readUDP(dev *tun.Device, conn *net.UDPConn, mtu int) {
	if conn == nil {
		return
	}

	buf := make([]byte, maxUDPDatagram)
	out := make([]byte, tunReadOffset+mtu)

	for {
		n, addr, err := conn.ReadFromUDPAddrPort(buf)
		if err != nil {
			return
		}
		if n <= 0 || n > mtu || n > len(buf) {
			continue
		}

		pkt := buf[:n]
		if _, ok := ipDst(pkt); !ok {
			continue
		}
		e.setPeer(addr)
		if dev == nil {
			continue
		}

		copy(out[tunReadOffset:], pkt)
		_, _ = dev.Write([][]byte{out[:tunReadOffset+n]}, tunReadOffset)
	}
}
