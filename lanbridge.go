package lanbridge

import (
	"context"
	"net"
	"net/netip"
	"sync"
	"time"

	"github.com/ivm97/lanbridge/internal/tun"
	"golang.org/x/sync/errgroup"
)

// Engine runs the virtual LAN runtime.
type Engine struct {
	mu       sync.Mutex
	peerMu   sync.Mutex
	opts     Options
	ctx      context.Context
	cancel   context.CancelFunc
	group    *errgroup.Group
	done     chan struct{}
	started  bool
	dev      *tun.Device
	conn     *net.UDPConn
	peer     netip.AddrPort
	lastSeen time.Time
	local    net.IP
	iface    string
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

	e.opts = e.opts.withDefaults()
	if err := e.opts.validate(); err != nil {
		return err
	}

	if err := e.open(ctx); err != nil {
		return err
	}

	e.started = true
	go e.supervise(e.ctx)
	return nil
}

func (e *Engine) Stop() error {
	return e.shutdown(true)
}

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
