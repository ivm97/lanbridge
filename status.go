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
	Peers       []PeerStatus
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

	st.Peers = e.peerSnapshots()
	if len(st.Peers) > 0 {
		st.Peer = st.Peers[0].Endpoint
		st.PeerReady = true
		st.LastSeen = st.Peers[0].LastSeen
		for _, p := range st.Peers {
			if p.Alive {
				st.PeerAlive = true
			}
			if p.LastSeen.After(st.LastSeen) {
				st.LastSeen = p.LastSeen
			}
		}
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
