package lanbridge

import "time"

// Status is a live snapshot. Failure history belongs on the event bus.
type Status struct {
	Started     bool
	Interface   string
	Address     string
	ListenPort  int
	Peer        string
	PeerReady   bool
	PeerAlive   bool
	LastSeen    time.Time
	PacketsIn   uint64
	PacketsOut  uint64
	Drops       uint64
	WriteErrors uint64
	EventDrops  uint64 // events dropped because a subscriber was not reading
}

func (e *Engine) Status() Status {
	e.mu.Lock()
	opts := e.opts.withDefaults()
	st := Status{
		Started:    e.started,
		Interface:  e.iface,
		Address:    opts.Address,
		ListenPort: opts.ListenPort,
	}
	if st.Interface == "" {
		st.Interface = opts.Interface
	}
	e.mu.Unlock()

	peer, lastSeen := e.peerState()
	if peer.IsValid() {
		st.Peer = peer.String()
		st.PeerReady = true
		st.LastSeen = lastSeen
		st.PeerAlive = !lastSeen.IsZero() && time.Since(lastSeen) <= peerTimeout
	}

	st.PacketsIn = e.packetsIn.Load()
	st.PacketsOut = e.packetsOut.Load()
	st.Drops = e.drops.Load()
	st.WriteErrors = e.writeErrors.Load()
	if e.bus != nil {
		st.EventDrops = e.bus.dropped.Load()
	}
	return st
}
