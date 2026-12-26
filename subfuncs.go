package lanbridge

import (
	"context"
	"fmt"

	"github.com/ivm97/lanbridge/internal/tun"
)

func (e *Engine) close() error {
	if e.cancel != nil {
		e.cancel()
	}

	e.started = false
	e.cancel, e.ctx = nil, nil

	if err := e.dev.Close(); err != nil {
		return err
	}

	return nil
}

func (e *Engine) open(ctx context.Context) error {
	e.ctx, e.cancel = context.WithCancel(ctx)

	//Open tunnel.
	dev, err := tun.Open(e.opts.Interface, e.opts.MTU)
	if err != nil {
		e.cancel()
		e.cancel, e.ctx = nil, nil
		return fmt.Errorf("%w: %w", ErrTUNOpen, err)
	}

	if err := dev.Configurate(e.opts.Address); err != nil {
		_ = dev.Close() //Close interface
		e.cancel()
		e.cancel, e.ctx = nil, nil
		return fmt.Errorf("%w: %w", ErrTUNConfig, err)
	}

	//Hehe boi...
	e.dev = dev

	return nil
}
