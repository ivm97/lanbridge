package lanbridge

import (
	"context"
	"errors"
	"testing"
)

func testOptions(t *testing.T) Options {
	t.Helper()
	return NewOptions(
		WithDataDir(t.TempDir()),
		WithAddress("10.77.0.1/16"),
	)
}

func TestStartRejectsMissingDataDir(t *testing.T) {
	eng := New(Options{Address: "10.77.0.1/16"})
	err := eng.Start(context.Background())
	if !errors.Is(err, ErrMissingDataDir) {
		t.Fatalf("got %v, want %v", err, ErrMissingDataDir)
	}
}

func TestStartRejectsInvalidAddress(t *testing.T) {
	eng := New(Options{
		DataDir: t.TempDir(),
		Address: "not-a-cidr",
	})
	err := eng.Start(context.Background())
	if !errors.Is(err, ErrInvalidAddress) {
		t.Fatalf("got %v, want %v", err, ErrInvalidAddress)
	}
}

func TestStartStop(t *testing.T) {
	eng := New(testOptions(t))
	if err := eng.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := eng.Stop(); err != nil {
		t.Fatal(err)
	}
}

func TestStartAlreadyStarted(t *testing.T) {
	eng := New(testOptions(t))
	if err := eng.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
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
	if err := eng.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := eng.Stop(); err != nil {
		t.Fatal(err)
	}
	if err := eng.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := eng.Stop(); err != nil {
		t.Fatal(err)
	}
}

func TestStartCancelStopsRuntimeContext(t *testing.T) {
	eng := New(testOptions(t))
	ctx, cancel := context.WithCancel(context.Background())
	if err := eng.Start(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = eng.Stop() })

	cancel()
	if eng.ctx == nil || eng.ctx.Err() == nil {
		t.Fatal("runtime context was not canceled")
	}
}
