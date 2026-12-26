package lanbridge

import (
	"context"
	"net"
	"net/netip"
	"sync"

	"github.com/ivm97/lanbridge/internal/tun"
)

// Engine runs the virtual LAN runtime.
type Engine struct {
	mu      sync.Mutex
	peerMu  sync.Mutex
	wg      sync.WaitGroup
	opts    Options
	ctx     context.Context
	cancel  context.CancelFunc
	started bool
	dev     *tun.Device
	conn    *net.UDPConn
	peer    netip.AddrPort
	local   net.IP
	iface   string
	lastErr error
}

// New creates an Engine with the given options.
func New(opts Options) *Engine {
	return &Engine{opts: opts}
}

func (e *Engine) Start(ctx context.Context) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	if e.started {
		return ErrAlreadyStarted
	}

	//Options check.
	e.opts = e.opts.withDefaults()
	if err := e.opts.validate(); err != nil {
		e.lastErr = err
		return err
	}

	if err := e.open(ctx); err != nil {
		e.lastErr = err
		return err
	}

	e.started = true
	e.lastErr = nil
	context.AfterFunc(e.ctx, func() {
		_ = e.shutdown(false)
	})
	return nil
}

func (e *Engine) Stop() error {
	return e.shutdown(true)
}
