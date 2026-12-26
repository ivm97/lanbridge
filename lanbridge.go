package lanbridge

import (
	"context"
	"net"
	"net/netip"
	"sync"
	"sync/atomic"

	"github.com/ivm97/lanbridge/internal/tun"
	"golang.org/x/sync/errgroup"
)

// Engine runs the virtual LAN runtime.
type Engine struct {
	mu        sync.Mutex
	peerMu    sync.Mutex
	opts      Options
	ctx       context.Context
	cancel    context.CancelFunc
	group     *errgroup.Group // stops workers if one of them dies
	done      chan struct{}
	started   bool
	dev       *tun.Device
	conn      *net.UDPConn
	uplink    netip.AddrPort
	peers     map[netip.AddrPort]*peer
	vips      map[netip.Addr]netip.AddrPort
	local     net.IP
	prefix    netip.Prefix
	iface     string
	bus       *eventBus // runtime errors and diagnostics for GUI/logs; not a stop switch
	ready     chan struct{}
	readyOnce sync.Once

	packetsIn   atomic.Uint64
	packetsOut  atomic.Uint64
	drops       atomic.Uint64
	writeErrors atomic.Uint64
}

// New creates an Engine with the given options.
func New(opts Options) *Engine {
	return &Engine{
		opts:  opts,
		bus:   newEventBus(defaultEventBuffer),
		peers: make(map[netip.AddrPort]*peer),
		vips:  make(map[netip.Addr]netip.AddrPort),
	}
}

func (e *Engine) Start(ctx context.Context) error {
	e.mu.Lock()
	if e.started {
		e.mu.Unlock()
		return ErrAlreadyStarted
	}

	e.opts = e.opts.withDefaults()
	if err := e.opts.validate(); err != nil {
		e.mu.Unlock()
		return err
	}

	if err := e.open(ctx); err != nil {
		e.mu.Unlock()
		return err
	}

	e.started = true
	runCtx := e.ctx
	conn := e.conn
	e.mu.Unlock()

	e.tuneUDP(conn)
	e.releaseReady()
	go e.supervise(runCtx)
	e.emit(LevelInfo, SourceEngine, "started", nil, netip.AddrPort{})
	return nil
}

func (e *Engine) releaseReady() {
	e.mu.Lock()
	ready := e.ready
	e.mu.Unlock()
	if ready == nil {
		return
	}
	e.readyOnce.Do(func() { close(ready) })
}

func (e *Engine) waitReady(ctx context.Context) bool {
	e.mu.Lock()
	ready := e.ready
	e.mu.Unlock()
	if ready == nil {
		return ctx == nil || ctx.Err() == nil
	}
	select {
	case <-ctx.Done():
		return false
	case <-ready:
		return true
	}
}

func (e *Engine) tuneUDP(conn *net.UDPConn) {
	if conn == nil {
		return
	}
	if err := conn.SetReadBuffer(1 << 20); err != nil {
		e.emit(LevelWarn, SourceUDP, "read buffer", err, netip.AddrPort{})
	}
	if err := conn.SetWriteBuffer(1 << 20); err != nil {
		e.emit(LevelWarn, SourceUDP, "write buffer", err, netip.AddrPort{})
	}
}

func (e *Engine) Stop() error {
	return e.shutdown(true)
}

// Done is closed when the runtime stops. It does not carry the error.
func (e *Engine) Done() <-chan struct{} {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.done == nil {
		ch := make(chan struct{})
		close(ch)
		return ch
	}
	return e.done
}

// Wait blocks until the runtime stops and returns the group's fatal error, if any.
func (e *Engine) Wait() error {
	e.mu.Lock()
	done := e.done
	group := e.group
	started := e.started
	e.mu.Unlock()

	if done == nil || group == nil {
		if started {
			return nil
		}
		return ErrNotStarted
	}

	<-done
	return group.Wait()
}
