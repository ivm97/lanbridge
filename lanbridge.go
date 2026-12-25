package lanbridge

import (
	"context"
	"sync"
)

// Engine runs the virtual LAN runtime.
type Engine struct {
	mu      sync.Mutex
	opts    Options
	ctx     context.Context
	cancel  context.CancelFunc
	started bool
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
		return err
	}

	e.ctx, e.cancel = context.WithCancel(ctx)

	e.started = true

	return nil
}

func (e *Engine) Stop() error {
	e.mu.Lock()
	defer e.mu.Unlock()

	if !e.started {
		return ErrNotStarted
	}

	if e.cancel != nil {
		e.cancel()
	}

	e.started = false
	e.cancel, e.ctx = nil, nil

	return nil

}
