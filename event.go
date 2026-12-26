package lanbridge

import (
	"net/netip"
	"sync"
	"sync/atomic"
	"time"
)

// Level is how bad the event is. Fatal means the runtime is going down.
type Level int

const (
	LevelDebug Level = iota
	LevelInfo
	LevelWarn
	LevelError
	LevelFatal
)

const (
	SourceEngine = "engine"
	SourceTUN    = "tun"
	SourceUDP    = "udp"
	SourcePeer   = "peer"
)

const defaultEventBuffer = 64

// Event is one bus record: what happened, where, and with which peer.
// The client decides whether to show it in the GUI or write it to a log.
type Event struct {
	Time   time.Time
	Level  Level
	Source string
	Msg    string
	Err    error
	Peer   string
}

// eventBus fans events out to every subscriber.
// A slow reader drops events instead of stalling the packet loop.
type eventBus struct {
	mu      sync.Mutex
	next    uint64
	buf     int
	subs    map[uint64]chan Event
	dropped atomic.Uint64
}

func newEventBus(buf int) *eventBus {
	if buf < 1 {
		buf = defaultEventBuffer
	}
	return &eventBus{
		buf:  buf,
		subs: make(map[uint64]chan Event),
	}
}

// Subscribe attaches a consumer to the event bus.
// Call it more than once: GUI, logger, and tests each get their own copy.
// cancel unsubscribes and closes the channel.
func (e *Engine) Subscribe() (<-chan Event, func()) {
	if e.bus == nil {
		ch := make(chan Event)
		close(ch)
		return ch, func() {}
	}
	return e.bus.subscribe()
}

func (b *eventBus) subscribe() (<-chan Event, func()) {
	ch := make(chan Event, b.buf)

	b.mu.Lock()
	id := b.next
	b.next++
	b.subs[id] = ch
	b.mu.Unlock()

	var once sync.Once
	cancel := func() {
		once.Do(func() {
			b.mu.Lock()
			if cur, ok := b.subs[id]; ok {
				delete(b.subs, id)
				close(cur)
			}
			b.mu.Unlock()
		})
	}
	return ch, cancel
}

func (b *eventBus) publish(ev Event) {
	if b == nil {
		return
	}

	b.mu.Lock()
	defer b.mu.Unlock()
	for _, ch := range b.subs {
		select {
		case ch <- ev:
		default:
			b.dropped.Add(1)
		}
	}
}

// emit publishes a runtime event. Failures are not swallowed silently.
func (e *Engine) emit(level Level, source, msg string, err error, peer netip.AddrPort) {
	if e.bus == nil {
		return
	}

	ev := Event{
		Time:   time.Now(),
		Level:  level,
		Source: source,
		Msg:    msg,
		Err:    err,
	}
	if peer.IsValid() {
		ev.Peer = peer.String()
	}
	e.bus.publish(ev)
}

func (e *Engine) drop(source, msg string, peer netip.AddrPort) {
	e.drops.Add(1)
	e.emit(LevelWarn, source, msg, ErrPacketDrop, peer)
}
