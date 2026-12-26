package lanbridge

import (
	"context"
	"fmt"
	"net"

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

	return e.close()
}

func (e *Engine) close() error {
	if e.cancel != nil {
		e.cancel()
	}

	e.started = false
	e.cancel, e.ctx = nil, nil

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

	dev, err := tun.Open(e.opts.Interface, e.opts.MTU)
	if err != nil {
		e.cancel()
		e.cancel, e.ctx = nil, nil
		return fmt.Errorf("%w: %w", ErrTUNOpen, err)
	}

	if err := dev.Configurate(e.opts.Address); err != nil {
		_ = dev.Close()
		e.cancel()
		e.cancel, e.ctx = nil, nil
		return fmt.Errorf("%w: %w", ErrTUNConfig, err)
	}

	e.dev = dev

	conn, err := net.ListenUDP("udp", &net.UDPAddr{Port: e.opts.ListenPort})
	if err != nil {
		_ = e.close()
		return fmt.Errorf("%w: %w", ErrUDPListen, err)
	}
	e.conn = conn
	_ = conn.SetReadBuffer(1 << 20)
	_ = conn.SetWriteBuffer(1 << 20)

	e.wg.Add(2)
	go func(dev *tun.Device) {
		defer e.wg.Done()
		e.readTUN(dev)
	}(dev)
	go func(conn *net.UDPConn) {
		defer e.wg.Done()
		e.readUDP(conn)
	}(conn)

	return nil
}

func (e *Engine) readTUN(dev *tun.Device) {
	rb := newTUNReadBuf(dev.BatchSize(), e.opts.MTU)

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
			_ = dst
		}
	}
}

func (e *Engine) readUDP(conn *net.UDPConn) {
	if conn == nil {
		return
	}

	buf := make([]byte, maxUDPDatagram)
	for {
		n, _, err := conn.ReadFromUDPAddrPort(buf)
		if err != nil {
			return
		}
		if n <= 0 || n > len(buf) {
			continue
		}
		pkt := buf[:n]
		_ = pkt
	}
}
